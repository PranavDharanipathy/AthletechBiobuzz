package evolve

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type value struct {
	x     float64
	whole bool
	//a boolean or String
	text  string
	other bool
}

type evaluator struct {
	j    *javaCode
	d    *decl
	i    int
	read func(key string) (VarInfo, bool)
}

type cantEval struct{ why string }

var notArithmetic = cantEval{"it's more than arithmetic"}

// + - * / over numbers and other constants: enough for the constants that follow from another
func (j *javaCode) eval(d *decl, from, to int, read func(string) (VarInfo, bool)) (v value, err error) {
	part := *d
	part.Init = d.Init[:to]
	e := &evaluator{j, &part, from, read}
	defer func() {
		if r := recover(); r != nil {
			c, ours := r.(cantEval)
			if !ours {
				panic(r)
			}
			err = errors.New(c.why)
		}
	}()
	v = e.sum()
	if e.i != to {
		panic(notArithmetic)
	}
	return v, nil
}

func (e *evaluator) peek() string {
	if e.i < len(e.d.Init) {
		return e.d.Init[e.i].text
	}
	return ""
}

func (v value) number() value {
	if v.other {
		panic(notArithmetic)
	}
	return v
}

func (e *evaluator) sum() value {
	v := e.product()
	for e.peek() == "+" || e.peek() == "-" {
		op := e.peek()
		e.i++
		w := e.product().number()
		if op == "-" {
			w.x = -w.x
		}
		v = value{x: v.number().x + w.x, whole: v.whole && w.whole}
	}
	return v
}

func (e *evaluator) product() value {
	v := e.unit()
	for e.peek() == "*" || e.peek() == "/" {
		op := e.peek()
		e.i++
		w := e.unit().number()
		v.number()
		if op == "*" {
			v = value{x: v.x * w.x, whole: v.whole && w.whole}
			continue
		}
		if v.whole && w.whole {
			panic(cantEval{"it divides whole numbers"})
		}
		v = value{x: v.x / w.x}
	}
	return v
}

func (e *evaluator) unit() value {
	if e.i >= len(e.d.Init) {
		panic(notArithmetic)
	}
	t := e.d.Init[e.i]
	switch {
	case t.text == "-":
		e.i++
		v := e.unit().number()
		v.x = -v.x
		return v
	case t.text == "(":
		e.i++
		v := e.sum()
		if e.peek() != ")" {
			panic(notArithmetic)
		}
		e.i++
		return v
	case t.kind == 'n':
		e.i++
		s := strings.ReplaceAll(t.text, "_", "")
		if n, err := strconv.ParseInt(s, 10, 32); err == nil && (s == "0" || s[0] != '0') {
			return value{x: float64(n), whole: true}
		}
		x, err := strconv.ParseFloat(strings.TrimRight(s, "dD"), 64)
		if err != nil || strings.ContainsAny(s, "xXfF") {
			panic(cantEval{"it has " + t.text})
		}
		return value{x: x}
	case t.text == "true" || t.text == "false":
		e.i++
		return value{text: t.text, other: true}
	}
	k, n := e.j.ref(e.d, e.i)
	if k == "" {
		panic(cantEval{"it has " + t.text})
	}
	info, ok := e.read(k)
	if !ok {
		panic(cantEval{"it needs " + k})
	}
	e.i += n
	if info.Kind != "double" && info.Kind != "int" {
		return value{text: info.Value, other: true}
	}
	x, err := strconv.ParseFloat(info.Value, 64)
	if err != nil {
		panic(cantEval{err.Error()})
	}
	return value{x: x, whole: info.Kind == "int"}
}

func (v value) as(kind string) (string, error) {
	switch {
	case v.other && (kind == "boolean" || kind == "String"):
		return v.text, nil
	case !v.other && kind == "double":
		return formatValue(v.x), nil
	case !v.other && kind == "int" && v.whole && v.x == float64(int32(v.x)):
		return strconv.Itoa(int(v.x)), nil
	}
	return "", fmt.Errorf("it doesn't make a %s", kind)
}

// Java copies constants into others when the classes load, before BB_SET can set anything: what follows from a constant has to be
// set with it, or the change would never reach the code
type expander struct {
	java *javaCode
	vars map[string]VarInfo
	//files (under TeamCode) the sims run; nil: all
	used map[string]bool
}

func (x *expander) expand(set Set) (Set, error) {
	out := append(Set(nil), set...)
	var todo []string
	for _, s := range set {
		if _, ok := x.vars[s.Name]; !ok {
			return nil, x.unknown(s.Name)
		}
		todo = append(todo, s.Name)
	}
	read := func(k string) (VarInfo, bool) {
		v, ok := x.vars[k]
		if s, is := out.Get(k); is {
			v.Value = s
		}
		return v, ok
	}
	for steps := 0; len(todo) > 0; steps++ {
		if steps > 10000 {
			return nil, errors.New("constants that follow from each other in a ring")
		}
		name := todo[0]
		todo = todo[1:]
		for _, d := range x.java.feeds[name] {
			if x.used != nil && !x.used[d.File] {
				continue
			}
			if _, mine := set.Get(d.key()); mine {
				continue
			}
			changed, err := x.follow(d, name, read)
			if err != nil {
				return nil, fmt.Errorf("%s also makes %s (%s:%d), which can't be set in a running sim: %w. Change the Java in a copy and use bb evolve code", name, d.key(), d.File, d.Line, err)
			}
			for _, c := range changed {
				if was, ok := read(c.Name); ok && was.Value == c.Value {
					continue
				}
				if _, mine := set.Get(c.Name); mine {
					continue
				}
				out = out.With(c.Name, c.Value)
				todo = append(todo, c.Name)
			}
		}
	}
	return out, nil
}

func (x *expander) unknown(name string) error {
	if d := x.java.byKey[name]; d != nil {
		why := "a " + d.Type
		if d.Final {
			why = "final"
		}
		return fmt.Errorf("%s is %s (%s:%d), it can't be set from outside: bb evolve code can change it", name, why, d.File, d.Line)
	}
	k := Knobs{}
	for n := range x.vars {
		k[n] = Knob{}
	}
	return fmt.Errorf("no constant %s%s", name, k.Near(name))
}

func (x *expander) follow(d *decl, name string, read func(string) (VarInfo, bool)) ([]Setting, error) {
	if d.block {
		return nil, errors.New("it's a static block")
	}
	one := func(key, kind string, a, b int) (Setting, error) {
		v, err := x.java.eval(d, a, b, read)
		if err != nil {
			return Setting{}, err
		}
		s, err := v.as(kind)
		return Setting{Name: key, Value: s}, err
	}
	if info, ok := x.vars[d.key()]; ok {
		s, err := one(d.key(), info.Kind, 0, len(d.Init))
		return []Setting{s}, err
	}
	//an array's elements or a constructor's arguments, if the sims offer them as constants of their own
	open := 0
	array := len(d.Init) > 0 && d.Init[0].text == "{"
	if !array {
		if len(d.Init) < 3 || d.Init[0].text != "new" || d.Init[2].text != "(" {
			return nil, errors.New("it isn't a plain number")
		}
		open = 2
	}
	list := parts(d, open)
	label := func(i int) string { return fmt.Sprintf("%s[%d]", d.key(), i) }
	if !array {
		var names []string
		for _, c := range x.java.ctors[d.Init[1].text] {
			if len(c) == len(list) {
				names = c
			}
		}
		if names == nil {
			return nil, fmt.Errorf("no constructor of %s with %d arguments", d.Init[1].text, len(list))
		}
		label = func(i int) string { return d.key() + "." + names[i] }
	}
	var out []Setting
	for i, p := range list {
		hit := false
		for k := p[0]; k < p[1]; k++ {
			r, _ := x.java.ref(d, k)
			hit = hit || r == name
		}
		if !hit {
			continue
		}
		info, ok := x.vars[label(i)]
		if !ok {
			return nil, fmt.Errorf("the sims don't offer %s", label(i))
		}
		s, err := one(label(i), info.Kind, p[0], p[1])
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// what protects the hardware or says which way round it is: a sim that gains from moving these has found a hole in the sim
var safety = regexp.MustCompile(`(?:^|[._])(?:MAX_SPEED|HARD_LIMIT|MIN_TURRET|MAX_TURRET|FROZEN|JAM|DIRECTIONS?|SIGN|UNCOUNTED|END_DECEL|END_LAG|SERVO_WAKE|DEAD_(?:DROP|STILL|POWER|SECONDS|BACK|ENCODER)|ENCODER_CHECK|MIRRORED|REARM|NOMINAL_VOLTS|HUB_RESET|TICKS_PER)(?:_|$|\W)`)

var robotConstant = regexp.MustCompile(`\brobot\.([A-Z]\w*?)_([A-Z][A-Z0-9_]*)\b`)

// constants the world and the judge of a scorer read, found in their Go files
func judgeReads(dirs []string, types []string) (map[string]string, error) {
	out := map[string]string{}
	if len(types) == 0 {
		return out, nil
	}
	is := regexp.MustCompile(`(?m)^(?:type|func)\s+(?:` + strings.Join(types, "|") + `)(?:_\w+)?\b`)
	for _, dir := range dirs {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				return nil, err
			}
			if !is.Match(b) {
				continue
			}
			for _, m := range robotConstant.FindAllSubmatch(b, -1) {
				out[string(m[1])+"."+string(m[2])] = filepath.Base(f)
			}
		}
	}
	return out, nil
}
