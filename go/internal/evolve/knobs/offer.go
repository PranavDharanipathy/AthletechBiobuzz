package knobs

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// constants robot.Vars doesn't have: parts of an object, and ones in files the sims don't run. Offered in an init
var offered = Knobs{}

func offer(name string, get func() float64, set func(float64)) {
	if _, dup := offered[name]; dup {
		panic("two constants named " + name)
	}
	offered[name] = Knob{name, "double", func() any { return get() }, func(v any) error {
		x, ok := v.(float64)
		if !ok {
			return fmt.Errorf("%v isn't a double", v)
		}
		set(x)
		return nil
	}}
}

// the double fields of the object behind a constant as NAME.field. get is asked every time, so replacing the object is fine
func OfferFields(name string, get func() any) {
	t := reflect.TypeOf(get()).Elem()
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Type.Kind() != reflect.Float64 || !f.IsExported() {
			continue
		}
		field := func() reflect.Value { return reflect.ValueOf(get()).Elem().Field(i) }
		java := strings.ToLower(f.Name[:1]) + strings.TrimSuffix(f.Name[1:], "_")
		offer(name+"."+java, func() float64 { return field().Float() }, func(x float64) { field().SetFloat(x) })
	}
}

// constants as the Java had them when this was built, for code the translator leaves out
type JavaConstants map[string]*float64

func OfferJava(values map[string]string) JavaConstants {
	out := JavaConstants{}
	for n, text := range values {
		x, err := strconv.ParseFloat(text, 64)
		if err != nil {
			panic(n + ": " + err.Error())
		}
		p := &x
		out[n] = p
		offer(n, func() float64 { return *p }, func(v float64) { *p = v })
	}
	return out
}

func (j JavaConstants) Get(name string) float64 {
	p := j[name]
	if p == nil {
		panic("the Java has no plain number " + name)
	}
	return *p
}
