package evolve

import (
	"fmt"
	"math"
	"strconv"
)

// what a constant is before anything runs, worked out from the Java text
func (j *javaCode) value(name string, depth int) (VarInfo, bool) {
	d := j.byKey[name]
	if d == nil || depth > 20 || len(d.Init) == 0 {
		return VarInfo{}, false
	}
	if d.Type != "double" && d.Type != "int" && d.Type != "boolean" {
		return VarInfo{}, false
	}
	v, err := j.eval(d, 0, len(d.Init), func(k string) (VarInfo, bool) { return j.value(k, depth+1) })
	if err != nil {
		return VarInfo{}, false
	}
	s, err := v.as(d.Type)
	return VarInfo{d.Type, s}, err == nil
}

// the doubles of these classes and the elements of their double arrays that are plain arithmetic
func (j *javaCode) values(classes ...string) map[string]string {
	out := map[string]string{}
	keep := func(name string, x float64) {
		if !math.IsNaN(x) && !math.IsInf(x, 0) {
			out[name] = formatValue(x)
		}
	}
	for _, d := range j.statics {
		for _, c := range classes {
			if d.Class != c || d.Final || d.block {
				continue
			}
			if d.Type == "double" {
				if v, ok := j.value(d.key(), 0); ok {
					x, _ := strconv.ParseFloat(v.Value, 64)
					keep(d.key(), x)
				}
			}
			if d.Type == "double[]" && len(d.Init) > 0 && d.Init[0].text == "{" {
				for i, p := range parts(d, 0) {
					v, err := j.eval(d, p[0], p[1], func(k string) (VarInfo, bool) { return j.value(k, 1) })
					if err == nil && !v.other {
						keep(fmt.Sprintf("%s[%d]", d.key(), i), v.x)
					}
				}
			}
		}
	}
	return out
}

// an array's elements or a call's arguments, from the bracket at open
func parts(d *decl, open int) [][2]int {
	stop := closing(d.Init, open) - 1
	out := [][2]int{{open + 1, stop}}
	for at := open + 1; at < stop; {
		if opens(d.Init[at].text) {
			at = closing(d.Init, at)
			continue
		}
		if d.Init[at].text == "," {
			out[len(out)-1][1] = at
			out = append(out, [2]int{at + 1, stop})
		}
		at++
	}
	//{1, 2,}
	if last := out[len(out)-1]; last[0] >= last[1] {
		out = out[:len(out)-1]
	}
	return out
}
