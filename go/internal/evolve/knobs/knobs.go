// Package knobs sets the robot's constants by name. Apart from evolve, so the tests that need it aren't compiled again when evolve changes.
package knobs

import (
	"fmt"
	"math"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

type Setting struct{ Name, Value string }

// sorted by name, values written the shortest way
type Set []Setting

func (s Set) String() string {
	parts := make([]string, len(s))
	for i, x := range s {
		parts[i] = x.Name + "=" + x.Value
	}
	return strings.Join(parts, ";")
}

func (s Set) Get(name string) (string, bool) {
	for _, x := range s {
		if x.Name == name {
			return x.Value, true
		}
	}
	return "", false
}

func (s Set) With(name, value string) Set {
	out := make(Set, 0, len(s)+1)
	for _, x := range s {
		if x.Name != name {
			out = append(out, x)
		}
	}
	out = append(out, Setting{name, value})
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s Set) Without(name string) Set {
	out := make(Set, 0, len(s))
	for _, x := range s {
		if x.Name != name {
			out = append(out, x)
		}
	}
	return out
}

// "FlywheelConstants.X=1.2;ShooterConstants.Y=3"
func ParseSet(spec string) (Set, error) {
	var set Set
	for _, part := range strings.Split(spec, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, value, ok := strings.Cut(part, "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || name == "" {
			return nil, fmt.Errorf("%q isn't NAME=value", part)
		}
		if _, dup := set.Get(name); dup {
			return nil, fmt.Errorf("%s is set twice", name)
		}
		set = set.With(name, value)
	}
	return set, nil
}

// one constant, whatever shape the generated registry gives it
type Knob struct {
	Name string
	//double, float, long, int, short, boolean, String
	Kind string
	Get  func() any
	Set  func(any) error
}

func kindOf(v any) (string, bool) {
	switch v.(type) {
	case float64:
		return "double", true
	case float32:
		return "float", true
	case int64:
		return "long", true
	case int32:
		return "int", true
	case int16:
		return "short", true
	case bool:
		return "boolean", true
	case string:
		return "String", true
	}
	return "", false
}

func Parse(kind, text string) (any, error) {
	bad := func(err error) (any, error) {
		if err == nil {
			return nil, nil
		}
		return nil, fmt.Errorf("%q isn't a %s", text, kind)
	}
	switch kind {
	case "double":
		x, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsInf(x, 0) {
			return bad(strconv.ErrSyntax)
		}
		return x, nil
	case "float":
		x, err := strconv.ParseFloat(text, 32)
		if err != nil || math.IsInf(x, 0) {
			return bad(strconv.ErrSyntax)
		}
		return float32(x), nil
	case "long", "int", "short":
		size := map[string]int{"long": 64, "int": 32, "short": 16}[kind]
		x, err := strconv.ParseInt(text, 10, size)
		if err != nil {
			return bad(err)
		}
		if kind == "long" {
			return x, nil
		}
		if kind == "int" {
			return int32(x), nil
		}
		return int16(x), nil
	case "boolean":
		if text != "true" && text != "false" {
			return bad(strconv.ErrSyntax)
		}
		return text == "true", nil
	case "String":
		return text, nil
	}
	return nil, fmt.Errorf("can't set a %s", kind)
}

func Format(v any) string {
	switch x := v.(type) {
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32)
	}
	return fmt.Sprint(v)
}

func same(a, b any) bool {
	return a == b || Format(a) == Format(b)
}

type Knobs map[string]Knob

// any map[string]T whose T has Get and Set, as methods or func fields
func KnobsOf(vars any) (Knobs, error) {
	m := reflect.ValueOf(vars)
	if m.Kind() != reflect.Map || m.Type().Key().Kind() != reflect.String {
		return nil, fmt.Errorf("the constants' registry is a %T, not a map by name", vars)
	}
	out := Knobs{}
	for it := m.MapRange(); it.Next(); {
		name := it.Key().String()
		get, set := member(it.Value(), "Get"), member(it.Value(), "Set")
		if !get.IsValid() || !set.IsValid() || get.Type().NumIn() != 0 || get.Type().NumOut() != 1 || set.Type().NumIn() != 1 {
			return nil, fmt.Errorf("%s (%s) has no Get() and Set(value)", name, it.Value().Type())
		}
		read := func() any { return get.Call(nil)[0].Interface() }
		kind, ok := kindOf(read())
		if !ok {
			return nil, fmt.Errorf("%s is a %T", name, read())
		}
		write := func(v any) (err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("%s=%v: %v", name, v, r)
				}
			}()
			for _, r := range set.Call([]reflect.Value{reflect.ValueOf(v)}) {
				if e, is := r.Interface().(error); is && e != nil {
					return e
				}
			}
			return nil
		}
		if in := set.Type().In(0); in.Kind() == reflect.String && kind != "String" {
			inner := write
			write = func(v any) error { return inner(Format(v)) }
		}
		out[name] = Knob{name, kind, read, write}
	}
	for n, k := range offered {
		if _, dup := out[n]; dup {
			return nil, fmt.Errorf("two constants named %s", n)
		}
		out[n] = k
	}
	return out, nil
}

func member(v reflect.Value, name string) reflect.Value {
	if f := v.MethodByName(name); f.IsValid() {
		return f
	}
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return reflect.Value{}
		}
		v = v.Elem()
	}
	if v.Kind() == reflect.Struct {
		if f := v.FieldByName(name); f.IsValid() && f.Kind() == reflect.Func && !f.IsNil() {
			return f
		}
	}
	return reflect.Value{}
}

// sets every one or fails; what it set is read back
func (k Knobs) Apply(set Set) error {
	for _, s := range set {
		knob, ok := k[s.Name]
		if !ok {
			return fmt.Errorf("no constant %s%s", s.Name, k.Near(s.Name))
		}
		v, err := Parse(knob.Kind, s.Value)
		if err != nil {
			return fmt.Errorf("%s: %w", s.Name, err)
		}
		if err := knob.Set(v); err != nil {
			return fmt.Errorf("%s: %w", s.Name, err)
		}
		if got := knob.Get(); !same(got, v) {
			return fmt.Errorf("%s was set to %s but reads %s", s.Name, Format(v), Format(got))
		}
	}
	return nil
}

func (k Knobs) Near(name string) string {
	want := name[strings.LastIndexByte(name, '.')+1:]
	var hits []string
	for n := range k {
		if last := n[strings.LastIndexByte(n, '.')+1:]; strings.EqualFold(last, want) {
			hits = append(hits, n)
		}
	}
	if len(hits) == 0 {
		return ""
	}
	sort.Strings(hits)
	return " (did you mean " + strings.Join(hits, " or ") + "?)"
}

func (k Knobs) Snapshot() map[string]any {
	was := make(map[string]any, len(k))
	for n, x := range k {
		was[n] = x.Get()
	}
	return was
}

func (k Knobs) Restore(was map[string]any) error {
	for n, v := range was {
		if same(k[n].Get(), v) {
			continue
		}
		if err := k[n].Set(v); err != nil {
			return err
		}
		if !same(k[n].Get(), v) {
			return fmt.Errorf("%s doesn't go back to %s", n, Format(v))
		}
	}
	return nil
}

// "FlywheelConstants.X=1.2;ShooterConstants.Y=3" onto robot.Vars
func Apply(vars any, spec string) error {
	set, err := ParseSet(spec)
	if err != nil || len(set) == 0 {
		return err
	}
	knobs, err := KnobsOf(vars)
	if err != nil {
		return err
	}
	return knobs.Apply(set)
}

// BB_SET, before anything runs: a test's TestMain and the sims call it with robot.Vars. An empty one changes nothing; a wrong one must
// stop the process, or it would report on code nobody asked about
func ApplyEnv(vars any) error {
	if err := Apply(vars, os.Getenv("BB_SET")); err != nil {
		return fmt.Errorf("BB_SET: %w", err)
	}
	return nil
}
