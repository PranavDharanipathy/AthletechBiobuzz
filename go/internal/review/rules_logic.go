package review

import (
	"regexp"
	"strings"
)

var sensorName = regexp.MustCompile(`(?i)(position|velocity|reading|measured|encoder|speed|heading|volts?|voltage|current$)`)

func (r *rules) equals(m *method, n *node) {
	a, b := n.kids[0], n.kids[1]
	if isNaNLit(a) || isNaNLit(b) {
		r.hit("nan-literal", n.line, m, 100, r.text(n)+": NaN equals nothing, not even itself", "== is always false and != always true. Use Double.isNaN or x != x.")
		return
	}
	at, bt := a.typ, b.typ
	if at != nil && bt != nil && at.name == "String" && bt.name == "String" && at.dims == 0 && bt.dims == 0 {
		r.hit("string-equal", n.line, m, 92, r.text(n)+" compares references, not text", "Two equal strings from different places are != : the branch depends on where the text came from.")
		return
	}
	if isBoxed(at) && isBoxed(bt) {
		r.hit("string-equal", n.line, m, 90, r.text(n)+" compares boxes, not numbers", "Equal numbers in two boxes are != (Integers past 127, every Double).")
		return
	}
	if r.f.inDir("Utility/Hardware") {
		return //did the command change
	}
	if !isFloatT(at) || !isFloatT(bt) || r.text(a) == r.text(b) || a.k == kCall && a.s == "signum" || b.k == kCall && b.s == "signum" {
		return
	}
	lit := func(k *node) bool {
		_, ok := litVal(k)
		return ok || k.k == kField && (k.s == "POSITIVE_INFINITY" || k.s == "NEGATIVE_INFINITY" || k.s == "MAX_VALUE" || k.s == "MIN_VALUE")
	}
	if lit(a) || lit(b) {
		return
	}
	//"did my own setting change": exact is what's meant
	if r.changeTest(m, n) {
		return
	}
	if sensorName.MatchString(r.text(n)) {
		r.hit("exact-equal", n.line, m, 80, r.text(n)+" on a measured value", "The encoder flickers +-1 count, so it is never equal while still (or is equal by luck while moving): a jammed turret was pushed 3 s (MISTAKES M1).")
	}
}

// if (last != x) { last = x; ... } on something we set ourselves
func (r *rules) changeTest(m *method, n *node) bool {
	sensor, ours := false, false
	walk(n, func(k *node) bool {
		if _, rd, _ := r.hwCall(k); rd {
			sensor = true
		}
		if k.k == kName || k.k == kField || k.k == kCall {
			for _, w := range words(k.s) {
				switch w {
				case "measured", "current", "reading", "encoder", "raw", "actual", "position", "velocity", "speed", "heading":
					sensor = true
				case "target", "goal", "desired", "command", "commanded", "wanted", "setpoint":
					ours = true
				}
			}
		}
		return true
	})
	if sensor && !ours {
		return false
	}
	a, b := r.text(n.kids[0]), r.text(n.kids[1])
	hit := false
	walk(m.body, func(k *node) bool {
		if k.k == kAssign && k.op == "=" {
			l, v := r.text(k.kids[0]), r.text(k.kids[1])
			if l == a && v == b || l == b && v == a {
				hit = true
			}
		}
		return !hit
	})
	return hit
}

func (r *rules) branch(m *method, n *node) {
	if n.k == kCond {
		if r.text(n.kids[1]) == r.text(n.kids[2]) {
			r.hit("same-branches", n.line, m, 95, short(r.text(n))+": both results are the same", "The condition changes nothing.")
		}
		return
	}
	if n.kids[1].k == kEmpty && n.kids[2] == nil {
		r.hit("empty-if", n.line, m, 95, "if ("+short(r.text(n.kids[0]))+"); ends right there", "The next statement runs every time, whatever the condition says.")
	}
	if n.kids[2] != nil && r.text(n.kids[1]) == r.text(n.kids[2]) {
		r.hit("same-branches", n.line, m, 95, "then and else do the same", "The condition changes nothing.")
	}
	//if (gone = (a == b)) is meant; = true or = other is a typo
	if a := n.kids[0]; a.k == kAssign && a.op == "=" && isBoolT(a.typ) && !a.parens && !a.kids[1].parens && (a.kids[1].k == kLit || a.kids[1].k == kName || a.kids[1].k == kField) {
		r.hit("dead-condition", n.line, m, 90, "if ("+r.text(a)+") assigns", "= instead of ==: it sets the variable and tests the new value.")
	}
	if p := r.par[n]; p != nil && p.k == kIf && p.kids[2] == n {
		return
	}
	seen := map[string]int32{}
	for e := n; e != nil && e.k == kIf; e = e.kids[2] {
		t := r.text(e.kids[0])
		if l, dup := seen[t]; dup && !hasSideEffect(e.kids[0]) {
			r.hit("dead-condition", e.line, m, 95, "else if ("+short(t)+") was already tested on line "+itoa(int(l)), "This branch can never run.")
		}
		seen[t] = e.line
	}
}

func (r *rules) switchStmt(m *method, n *node) {
	cases := n.kids[1:]
	for i, c := range cases {
		if len(c.kids) < 2 || i == len(cases)-1 {
			continue
		}
		last := c.kids[len(c.kids)-1]
		if leaves(last) || last.k == kWhile || last.k == kFor || last.k == kTry {
			continue
		}
		next := cases[i+1]
		noted := false
		for l := last.line; l <= next.line; l++ {
			if r.f.comments[l] != "" {
				noted = true
			}
		}
		for l := c.line; l < last.line; l++ {
			noted = noted || strings.Contains(strings.ToLower(r.f.comments[l]), "fall")
		}
		if !noted && c.b <= int32(len(r.f.toks)) && !r.arrowCase(c) {
			name := "default"
			if len(c.kids[0].kids) > 0 {
				name = "case " + r.text(c.kids[0].kids[0])
			}
			r.hit("fallthrough", c.line, m, 88, name+" has no break", "It also runs the next case.")
		}
	}
}

func (r *rules) arrowCase(c *node) bool {
	for i := c.a; i < c.b; i++ {
		if t := r.f.toks[i]; t.k == tOp && (t.s == "->" || t.s == ":") {
			return t.s == "->"
		}
	}
	return false
}

func (r *rules) catch(m *method, n *node) {
	v, b := n.kids[0], n.kids[1]
	if len(b.kids) > 0 {
		return
	}
	for l := n.line; l <= r.f.toks[n.b-1].line; l++ {
		if r.f.comments[l] != "" {
			return
		}
	}
	if v.t.name == "InterruptedException" || v.s == "ignored" || v.s == "ignore" || strings.HasPrefix(v.t.name, "NumberFormat") {
		return
	}
	r.hit("swallow", n.line, m, 70, "catch ("+v.t.name+") does nothing", "When this fails nobody finds out: no log line, no telemetry, the feature is silently off.")
}

func (r *rules) index(m *method, n *node) {
	i := n.kids[1]
	if i.k != kBinary || i.op != "%" {
		return
	}
	l := i.kids[0]
	if l.k == kBinary && l.op == "-" && !strings.Contains(r.text(l), "+") && !r.isTested(m, l.kids[0]) {
		r.hit("negative-index", n.line, m, 80, r.text(n)+": "+r.text(l)+" can be below 0", "Java's % keeps the sign: ArrayIndexOutOfBounds the first time round.")
	}
}

func (r *rules) clampArgs(m *method, n *node) {
	args := n.kids[1:]
	if (n.s == "clamp" || n.s == "clip") && len(args) == 3 {
		lo, ok1 := litVal(args[1])
		hi, ok2 := litVal(args[2])
		if ok1 && ok2 && lo > hi {
			r.hit("clamp-args", n.line, m, 97, short(r.text(n))+": the low bound is above the high one", "It returns one of the bounds whatever the input is.")
			return
		}
		if r.minusOf(args[2], args[1]) {
			r.hit("clamp-args", n.line, m, 90, short(r.text(n))+": the low bound is above the high one", "It returns one of the bounds whatever the input is; "+r.text(args[2])+" goes first.")
			return
		}
		side := func(k *node) int {
			w := words(k.s)
			for _, s := range w {
				if s == "min" || s == "low" || s == "lower" || s == "minimum" {
					return -1
				}
				if s == "max" || s == "high" || s == "upper" || s == "maximum" {
					return 1
				}
			}
			return 0
		}
		s0, s1, s2 := side(args[0]), side(args[1]), side(args[2])
		if (args[1].k == kName || args[1].k == kField) && (args[2].k == kName || args[2].k == kField) && s1 == 1 && s2 == -1 {
			r.hit("clamp-args", n.line, m, 90, short(r.text(n))+": max and min are swapped", "It returns one of the bounds whatever the input is.")
		} else if s0 == -1 && s2 == 1 && s1 == 0 && !ok1 {
			r.hit("clamp-args", n.line, m, 85, short(r.text(n))+": the value isn't the first argument", "clamp(value, min, max): this clamps the limit, not the value.")
		}
	}
	//max(hi, min(lo, x)) with the literals crossed
	if (n.s == "max" || n.s == "min") && len(args) == 2 {
		for i := range 2 {
			v, ok := litVal(args[i])
			in := args[1-i]
			if in.k != kCall || in.s == n.s || in.s != "max" && in.s != "min" || len(in.kids) != 3 {
				continue
			}
			for _, k := range in.kids[1:] {
				if !ok {
					if n.s == "max" && r.minusOf(k, args[i]) || n.s == "min" && r.minusOf(args[i], k) {
						r.hit("clamp-args", n.line, m, 90, short(r.text(n))+" is always "+r.text(args[i]), "min and max are the wrong way round, so the input never gets through.")
					}
					continue
				}
				if w, ok := litVal(k); ok && (n.s == "max" && v >= w || n.s == "min" && v <= w) {
					r.hit("clamp-args", n.line, m, 97, short(r.text(n))+" is always "+r.text(args[i]), "min and max are the wrong way round, so the input never gets through.")
				}
			}
		}
	}
}

// -MAX and MAX
func (r *rules) minusOf(neg, pos *node) bool {
	return neg.k == kUnary && neg.op == "-" && pos.k != kUnary && r.text(neg.kids[0]) == r.text(pos)
}

func (r *rules) actuator(m *method, n *node, hw string) {
	if len(n.kids) != 2 || n.s != "setPower" && n.s != "setPosition" {
		return
	}
	a := n.kids[1]
	if v, ok := litVal(a); ok {
		if v != 0 && v != 1 && v != -1 && (r.f.inDir("TeleOp") || r.f.inDir("Autonomous") || r.f.inDir("Systems")) {
			r.hit("magic-number", n.line, m, 80, r.text(n)+": the number belongs in Constants", "Nobody retuning the mechanism finds it, and the dashboard can't change it.")
		}
		if n.s == "setPosition" && (v < 0 || v > 1) || n.s == "setPower" && (v < -1 || v > 1) {
			r.hit("clamp-args", n.line, m, 95, r.text(n)+" is out of range", "The SDK clips it to the end of the range.")
		}
		return
	}
	src := a
	if v, ok := a.ref.(*node); ok && v.op == "" && v.kids[0] != nil && !r.assigned[v] {
		src = v.kids[0]
	}
	if n.s == "setPosition" && src.k == kBinary && (src.op == "+" || src.op == "-") && !strings.Contains(r.text(src), "clamp") && !r.isTested(m, a) && r.f.inDir("Systems") {
		r.hit("no-clamp", n.line, m, 72, r.text(n)+": nothing keeps "+r.text(a)+" inside the mechanism's travel", "The SDK only clips to 0..1: the servo stalls against the linkage's end and browns the hub out.")
		return
	}
	if n.s != "setPower" || !isFloatT(a.typ) || r.isTested(m, a) || r.f.inDir("Tuners") || r.f.inDir("Testing") {
		return
	}
	//a sum with a division in this method: p + i + d
	sum := src.k == kBinary && (src.op == "+" || src.op == "-") && !strings.Contains(r.text(src), "clamp")
	if !sum {
		return
	}
	div := false
	walk(m.body, func(k *node) bool {
		if k.k == kBinary && k.op == "/" && !r.isTested(m, k.kids[1]) && !r.nonZero(k.kids[1], 0) {
			div = true
		}
		return !div
	})
	if div {
		r.hit("no-clamp", n.line, m, 70, r.text(n)+": nothing clamps or checks "+r.text(a)+" for NaN", "One NaN (0/0 dt, a NaN target) is sent as the power, and the term that made it stays NaN.")
	}
}
