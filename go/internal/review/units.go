package review

import (
	"strconv"
	"strings"
	"unicode"
)

// powers of deg, rad, tick, in, s, ms, ns, us, V, A, mm, cm. Unknown = nil. Unknown spreads, so only two clearly named sides can clash
type unit map[string]int

var unitWords = map[string]string{
	"deg": "deg", "degree": "deg", "degrees": "deg",
	"rad": "rad", "radian": "rad", "radians": "rad",
	"tick": "tick", "ticks": "tick",
	"inch": "in", "inches": "in",
	"mm": "mm", "millimeters": "mm",
	"second": "s", "seconds": "s", "secs": "s",
	"ms": "ms", "millis": "ms", "milliseconds": "ms", "msec": "ms",
	"ns": "ns", "nanos": "ns", "nanoseconds": "ns", "nanotime": "ns",
	"us": "us", "micros": "us", "microseconds": "us",
	"volt": "V", "volts": "V", "voltage": "V",
	"amp": "A", "amps": "A",
	"rpm": "rpm",
}

func words(name string) (out []string) {
	if strings.Contains(name, "_") || strings.ToUpper(name) == name {
		for _, w := range strings.Split(name, "_") {
			if w != "" {
				out = append(out, strings.ToLower(w))
			}
		}
		return
	}
	start := 0
	rs := []rune(name)
	for i := 1; i <= len(rs); i++ {
		if i == len(rs) || unicode.IsUpper(rs[i]) && !unicode.IsUpper(rs[i-1]) {
			out = append(out, strings.ToLower(string(rs[start:i])))
			start = i
		}
	}
	return
}

// "TICKS_PER_DEGREE" = tick/deg, "aimErrorDegrees" = deg, "speedDegreesPerSecond" = deg/s
func nameUnit(name string) unit {
	w := words(name)
	if len(w) == 0 {
		return nil
	}
	if len(w) == 1 && len(w[0]) <= 3 && w[0] != "deg" && w[0] != "rad" {
		return nil
	}
	per := -1
	for i, s := range w {
		if s == "per" {
			per = i
			break
		}
	}
	if per < 0 {
		u, ok := unitWords[w[len(w)-1]]
		if !ok {
			return nil
		}
		//"TICKS" at the end of a count of loops, "MAX_SECONDS": fine
		return unit{u: 1}
	}
	if per == 0 || per == len(w)-1 {
		return nil
	}
	top, ok := unitWords[w[per-1]]
	if !ok {
		return nil
	}
	out := unit{top: 1}
	for i := per + 1; i < len(w); i++ {
		if w[i] == "per" {
			continue
		}
		n := 1
		s := w[i]
		if strings.HasSuffix(s, "2") {
			s, n = s[:len(s)-1], 2
		}
		b, ok := unitWords[s]
		if s == "s" {
			b, ok = "s", true
		}
		if !ok {
			return nil
		}
		out[b] -= n
	}
	return out
}

func (u unit) eq(v unit) bool {
	for k, n := range u {
		if v[k] != n {
			return false
		}
	}
	for k, n := range v {
		if u[k] != n {
			return false
		}
	}
	return true
}

func (u unit) mul(v unit, sign int) unit {
	if u == nil || v == nil {
		return nil
	}
	o := unit{}
	for k, n := range u {
		o[k] = n
	}
	for k, n := range v {
		o[k] += n * sign
		if o[k] == 0 {
			delete(o, k)
		}
	}
	return o
}

func (u unit) String() string {
	top, bot := []string{}, []string{}
	for _, k := range []string{"deg", "rad", "tick", "in", "mm", "V", "A", "rpm", "s", "ms", "us", "ns"} {
		n := u[k]
		for ; n > 0; n-- {
			top = append(top, k)
		}
		for ; n < 0; n++ {
			bot = append(bot, k)
		}
	}
	if len(top) == 0 {
		top = []string{"1"}
	}
	s := strings.Join(top, "*")
	if len(bot) > 0 {
		s += "/" + strings.Join(bot, "/")
	}
	return s
}

func (u unit) pure() bool { return u != nil && len(u) == 0 }

func litVal(n *node) (float64, bool) {
	if n == nil {
		return 0, false
	}
	if n.k == kUnary && n.op == "-" {
		v, ok := litVal(n.kids[0])
		return -v, ok
	}
	if n.k != kLit {
		return 0, false
	}
	switch n.op {
	case "int", "long", "float", "double":
		s := strings.ReplaceAll(n.s, "_", "")
		if n.op == "int" || n.op == "long" {
			v, err := strconv.ParseInt(strings.TrimRight(s, "lL"), 0, 64)
			return float64(v), err == nil
		}
		v, err := strconv.ParseFloat(strings.TrimRight(s, "fFdD"), 64)
		return v, err == nil
	}
	return 0, false
}

var timeScale = map[string]float64{"s": 1, "ms": 1e3, "us": 1e6, "ns": 1e9}

func rescale(u unit, f float64) (unit, bool) {
	for t, n := range timeScale {
		if u[t] != 1 {
			continue
		}
		for t2, n2 := range timeScale {
			if t != t2 && near(n2/n, f) {
				o := u.mul(unit{t: 1}, -1).mul(unit{t2: 1}, 1)
				return o, true
			}
		}
	}
	return u, false
}

// a plain number times a rate or a time is usually a coefficient with units of its own
func scaled(u unit, f float64) unit {
	v, ok := rescale(u, f)
	if ok || near(f, 1) {
		return v
	}
	if len(u) != 1 || u["s"] != 0 {
		return nil
	}
	return u
}

var rateWords = map[string]bool{"omega": true, "yaw": true, "rate": true, "speed": true, "velocity": true, "spin": true}

// "omegaRad", "maxYawDegrees": per second without saying so
func rateName(s string) bool {
	for _, w := range words(s) {
		if w == "per" {
			return false
		}
		if rateWords[w] {
			return true
		}
	}
	return false
}

func near(a, b float64) bool { d := a - b; return d < 1e-9*b && d > -1e-9*b }

func (r *rules) unitOf(n *node) unit {
	if n == nil {
		return nil
	}
	switch n.k {
	case kLit:
		return nil
	case kName, kField:
		if n.typ != nil && (n.typ.dims > 0 || !isIntT(n.typ) && !isFloatT(n.typ)) {
			return nil
		}
		if n.k == kField && n.s == "omega" {
			return unit{"rad": 1, "s": -1}
		}
		if rateName(n.s) {
			return nil
		}
		if u := nameUnit(n.s); u != nil {
			return u
		}
		//a local that is only ever its initializer
		if v, ok := n.ref.(*node); ok && v.op == "" && v.kids[0] != nil && r.depth < 6 && !r.reassigned(v) {
			r.depth++
			u := r.unitOf(v.kids[0])
			r.depth--
			return u
		}
		if f := n.field(); f != nil {
			return r.fieldUnit(f)
		}
	case kCall:
		args := n.kids[1:]
		recv := n.kids[0]
		if recv != nil && recv.s == "Math" && recv.typ == nil {
			switch n.s {
			case "toDegrees":
				return retag(r.unitOf(args[0]), "rad", "deg")
			case "toRadians":
				return retag(r.unitOf(args[0]), "deg", "rad")
			case "atan2", "atan", "asin", "acos":
				return unit{"rad": 1}
			case "abs", "round", "floor", "ceil", "rint":
				return r.unitOf(args[0])
			case "max", "min":
				if len(args) == 2 {
					a, b := r.unitOf(args[0]), r.unitOf(args[1])
					if a == nil {
						return b
					}
					return a
				}
			case "signum", "sin", "cos", "tan":
				return unit{}
			}
			return nil
		}
		if n.s == "clamp" || n.s == "clip" {
			if len(args) == 3 {
				return r.unitOf(args[0])
			}
			return nil
		}
		if n.s == "heading" && len(args) == 0 {
			return unit{"rad": 1}
		}
		if n.s == "nanoTime" {
			return unit{"ns": 1}
		}
		if n.s == "currentTimeMillis" {
			return unit{"ms": 1}
		}
		if n.typ != nil && (isIntT(n.typ) || isFloatT(n.typ)) && !strings.HasPrefix(n.s, "to") {
			return nameUnit(n.s)
		}
	case kUnary:
		if n.op == "-" || n.op == "+" {
			return r.unitOf(n.kids[0])
		}
	case kCast:
		if isIntT(n.t) || isFloatT(n.t) {
			return r.unitOf(n.kids[0])
		}
	case kCond:
		a, b := r.unitOf(n.kids[1]), r.unitOf(n.kids[2])
		if a == nil {
			return b
		}
		return a
	case kBinary:
		a, b := r.unitOf(n.kids[0]), r.unitOf(n.kids[1])
		switch n.op {
		case "+", "-":
			if a == nil {
				return b
			}
			return a
		case "*", "/":
			va, oka := litVal(n.kids[0])
			vb, okb := litVal(n.kids[1])
			sign := 1
			if n.op == "/" {
				sign = -1
				if okb && vb != 0 {
					vb = 1 / vb
				}
			}
			switch {
			case okb && a != nil:
				return scaled(a, vb)
			case oka && b != nil && sign > 0:
				return scaled(b, va)
			case oka && b != nil:
				if va == 1 {
					return unit{}.mul(b, -1)
				}
				return nil
			}
			return a.mul(b, sign)
		case "%":
			return a
		}
	}
	return nil
}

func retag(u unit, from, to string) unit {
	if u == nil || u[from] == 0 {
		return unit{to: 1}
	}
	return u.mul(unit{from: u[from]}, -1).mul(unit{to: u[from]}, 1)
}

func (r *rules) reassigned(v *node) bool {
	return r.assigned[v]
}
