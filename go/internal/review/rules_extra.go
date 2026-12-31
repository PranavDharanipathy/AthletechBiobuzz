package review

import (
	"regexp"
	"strings"
)

// x = a; x = b; or left.setPower(p); left.setPower(p): the second one was meant for something else
func (r *rules) overwritten(m *method, n *node) {
	for i := 1; i < len(n.kids); i++ {
		a, b := n.kids[i-1], n.kids[i]
		if a.k != kExpr || b.k != kExpr {
			continue
		}
		a, b = a.kids[0], b.kids[0]
		if a.k == kAssign && b.k == kAssign && a.op == "=" && b.op == "=" {
			t := r.text(b.kids[0])
			if t != r.text(a.kids[0]) || hasSideEffect(b.kids[0]) || hasSideEffect(a.kids[1]) || a.kids[1].k == kCall || r.mentions(b.kids[1], b.kids[0]) || r.callsOurs(b.kids[1]) {
				continue
			}
			r.hit("overwritten", b.line, m, 88, t+" is set twice in a row (line "+itoa(int(a.line))+" too)", "The first value is lost, and whatever this line was meant for never gets one.")
			continue
		}
		if a.k == kCall && b.k == kCall && a.s == b.s && a.kids[0] != nil && b.kids[0] != nil && r.text(a.kids[0]) == r.text(b.kids[0]) && len(a.kids) == 2 && len(b.kids) == 2 {
			_, _, write := r.hwCall(b)
			if !write && b.s != "setDirection" || b.s == "setMode" {
				continue
			}
			r.hit("overwritten", b.line, m, 88, r.text(b.kids[0])+"."+b.s+" is called twice in a row (line "+itoa(int(a.line))+" too)", "The first call does nothing, and the device this line was meant for never gets its command.")
		}
	}
}

// offset = 0; offset = -getCurrentPosition(): the call can read it
func (r *rules) callsOurs(n *node) bool {
	hit := false
	walk(n, func(k *node) bool {
		hit = hit || k.k == kCall && (k.kids[0] == nil || k.kids[0].k == kThis) && r.f.statics[k.s] == ""
		return !hit
	})
	return hit
}

func (r *rules) mentions(n, what *node) bool {
	t, hit := r.text(what), false
	walk(n, func(k *node) bool {
		hit = hit || k.k == what.k && r.text(k) == t || k.ref != nil && k.ref == what.ref && what.k != kIndex
		return !hit
	})
	return hit
}

// a < b && a > b, a == b || a != b
func (r *rules) always(m *method, n *node) {
	type test struct {
		l, r, op string
		n        *node
	}
	var ts []test
	var in func(k *node)
	in = func(k *node) {
		if k.k != kBinary {
			return
		}
		if k.op == n.op {
			in(k.kids[0])
			in(k.kids[1])
			return
		}
		switch k.op {
		case "<", ">", "<=", ">=", "==", "!=":
			if !hasSideEffect(k) {
				ts = append(ts, test{r.text(k.kids[0]), r.text(k.kids[1]), k.op, k})
			}
		}
	}
	in(n)
	never := map[string]string{"<": "> >= ==", ">": "< <= ==", "<=": ">", ">=": "<", "==": "!= < >", "!=": "=="}
	flip := map[string]string{"<": ">", ">": "<", "<=": ">=", ">=": "<=", "==": "==", "!=": "!="}
	for i, a := range ts {
		for _, b := range ts[:i] {
			op := b.op
			if b.l == a.r && b.r == a.l {
				op = flip[op]
			} else if b.l != a.l || b.r != a.r {
				continue
			}
			if a.l == a.r {
				continue
			}
			clash := false
			for _, o := range strings.Fields(never[a.op]) {
				clash = clash || o == op
			}
			if n.op == "&&" && clash {
				r.hit("dead-condition", a.n.line, m, 94, r.text(b.n)+" && "+r.text(a.n)+" is never true", "One of them was meant to test something else; what it guards never happens.")
				return
			}
			if n.op == "||" && (a.op == "==" && op == "!=" || a.op == "!=" && op == "==") {
				r.hit("dead-condition", a.n.line, m, 94, r.text(b.n)+" || "+r.text(a.n)+" is always true", "One of them was meant to test something else; the condition stops nothing.")
				return
			}
		}
	}
}

// for (i = 0; i <= x.length; i++) x[i]
func (r *rules) lastIndex(m *method, n *node) {
	if n.k != kFor || n.kids[1] == nil || n.kids[1].k != kBinary || n.kids[1].op != "<=" {
		return
	}
	c := n.kids[1]
	i, end := c.kids[0], c.kids[1]
	if i.k != kName || !(end.k == kField && end.s == "length" || end.k == kCall && (end.s == "size" || end.s == "length") && len(end.kids) == 1 && end.kids[0] != nil) {
		return
	}
	of, at := r.text(end.kids[0]), i.s
	hit := false
	walk(n.kids[3], func(k *node) bool {
		if k.k == kIndex && r.text(k.kids[0]) == of && r.text(k.kids[1]) == at || k.k == kCall && (k.s == "get" || k.s == "charAt") && len(k.kids) == 2 && k.kids[0] != nil && r.text(k.kids[0]) == of && r.text(k.kids[1]) == at {
			hit = true
		}
		return !hit
	})
	if hit {
		r.hit("past-end", n.line, m, 95, "the last round reads "+of+" at "+r.text(end), "One past the end: it throws and the OpMode stops.")
	}
}

// row[7] of a new double[7]
func (r *rules) pastEnd(m *method, n *node) {
	v, ok := litVal(n.kids[1])
	if !ok {
		return
	}
	var made *node
	a := n.kids[0]
	if f := a.field(); f != nil && f.mods.final {
		made = f.init
	} else if l, isLocal := a.ref.(*node); isLocal && l.op == "" && !r.assigned[l] {
		made = l.kids[0]
	}
	size := -1
	switch {
	case made == nil:
	case made.k == kArrayInit:
		size = len(made.kids)
	case made.k == kNewArray && len(made.kids) > 0:
		if made.kids[0].k == kArrayInit {
			size = len(made.kids[0].kids)
		} else if s, ok := litVal(made.kids[0]); ok {
			size = int(s)
		}
	}
	if size >= 0 && (int(v) >= size || v < 0) {
		r.hit("past-end", n.line, m, 95, r.text(n)+": "+r.text(a)+" has "+itoa(size)+" places", "ArrayIndexOutOfBounds the first time it runs, the OpMode stops.")
	}
}

var limitName = regexp.MustCompile(`^(max|min|limit|timeout|tolerance|deadband)([A-Z]|$)|(Timeout|Limit|Tolerance|Deadband)(Seconds|Ms|Inches|Degrees)?$`)

// creep(..., maxSeconds) that never looks at maxSeconds
func (r *rules) deadParams(c *class) {
	for _, m := range c.methods {
		if m.body == nil || len(m.body.kids) == 0 || len(m.params) == 0 {
			continue
		}
		over := c.super != nil && len(r.p.findMethods(c.super, m.name)) > 0 || c.extends != nil && c.super == nil
		for _, a := range m.annos {
			over = over || a.name == "Override"
		}
		for _, i := range r.p.ifaces(c) {
			over = over || len(r.p.findMethods(i, m.name)) > 0
		}
		if over {
			continue
		}
		for _, p := range m.params {
			if !limitName.MatchString(p.s) {
				continue
			}
			used := false
			for i := m.body.a; i < m.body.b && !used; i++ {
				used = r.f.toks[i].k == tIdent && r.f.toks[i].s == p.s
			}
			if !used {
				r.hit("dead-limit", m.line, m, 88, m.name+" never looks at "+p.s, "The caller sets a limit and nothing keeps to it: a stalled mechanism or a dead sensor is waited on for ever.")
			}
		}
	}
}

// things an OpMode hands around that only work when its loop calls them
func (r *rules) neverUpdated(c *class, loop *method, reach map[*method]bool) {
	refreshed := map[any]bool{}
	types, reads := map[string]bool{}, map[string]bool{}
	for m := range reach {
		walk(m.body, func(n *node) bool {
			if n.k != kCall || n.kids[0] == nil {
				return true
			}
			t := r.typeName(n.kids[0])
			if n.s == "update" || n.s == "getInformation" {
				types[t] = true
				if f := n.kids[0].field(); f != nil {
					refreshed[f] = true
				}
			} else if t == "Follower" && (n.s == "pose" || n.s == "velocity") {
				reads[t] = true
			}
			return true
		})
	}
	//what this OpMode's own init touches, not what the base class makes for everyone
	named := map[*field]bool{}
	drives := false
	for m := range r.p.reachFrom(r.p.findMethods(c, "init")) {
		walk(m.body, func(n *node) bool {
			if n.k == kCall || n.k == kNew {
				for _, a := range n.kids {
					if a != nil && a.field() != nil && m.class == c {
						named[a.field()] = true
					}
				}
			}
			return true
		})
	}
	for k := c; k != nil; k = k.super {
		for _, f := range k.fields {
			if f.t == nil || f.t.dims > 0 || f.writes == 0 && f.init == nil {
				continue
			}
			switch f.t.name {
			case "BetterGamepad":
				if named[f] && !refreshed[f] {
					r.hit("missing-update", loop.line, loop, 82, c.name+" uses "+f.name+" and its loop never calls "+f.name+".getInformation()", "That gamepad's sticks and JustBeenPressed stay what they were at INIT: its buttons are dead.")
				}
			case "Drivetrain":
				if k == c {
					drives = true
				}
			}
		}
	}
	if drives && !types["Drivetrain"] {
		r.hit("missing-update", loop.line, loop, 82, c.name+" makes a Drivetrain and its loop never calls update() on it", "The sticks do nothing, or the wheels keep their last power.")
	}
	if (reads["Follower"] || types["Drivetrain"]) && !types["Follower"] {
		r.hit("missing-update", loop.line, loop, 82, c.name+"'s loop uses the follower's pose and never calls follower.update()", "The pose stays where it was at INIT: the drive hold and the turret aim from there all run long.")
	}
}

func (x *index) reachFrom(ms []*method) map[*method]bool {
	out := map[*method]bool{}
	for _, m := range ms {
		for k := range x.reach(m) {
			out[k] = true
		}
	}
	return out
}

// setAutoClear(false) keeps every plain line: added each loop they pile up to 255, then nothing new shows
func (r *rules) telemetryFull(c *class) {
	if !r.p.isOpMode(c) || c.mods.abstract {
		return
	}
	off, on := false, false
	for m := range r.p.reachFrom(append(append(r.p.findMethods(c, "init"), r.p.findMethods(c, "init_loop")...), append(r.p.findMethods(c, "start"), r.p.findMethods(c, "loop")...)...)) {
		walk(m.body, func(n *node) bool {
			if n.k == kCall && n.s == "setAutoClear" && len(n.kids) == 2 {
				off = off || r.lit(n.kids[1], "false")
				on = on || r.lit(n.kids[1], "true")
			}
			if n.k == kCall && (n.s == "clear" || n.s == "clearAll") && n.kids[0] != nil && n.kids[0].s == "telemetry" {
				on = true
			}
			return true
		})
	}
	if !off || on {
		return
	}
	for _, m := range c.methods {
		if m.name != "loop" && m.name != "init_loop" || m.body == nil || len(m.params) > 0 {
			continue
		}
		var first *node
		n := 0
		visit(m.body, ctx{}, func(k *node, x ctx) {
			if k.k != kCall || x.once || k.kids[0] == nil || k.kids[0].s != "telemetry" || k.s != "addData" && k.s != "addLine" {
				return
			}
			for _, a := range k.kids[1:] {
				if a.k == kLambda || a.k == kMethodRef {
					return
				}
			}
			n++
			if first == nil {
				first = k
			}
		})
		if first != nil {
			r.hit("telemetry-full", first.line, m, 90, m.name+" adds "+itoa(n)+" telemetry lines every loop with auto clear off", "The Driver Station list fills to 255 lines in seconds, then every new one is dropped: it shows the first loops for the rest of the run. telemetry.setAutoClear(true) after init's lines keeps those made with () -> and clears the rest.")
		}
	}
}

func (r *rules) lit(n *node, s string) bool { return n.k == kLit && n.s == s }

// Red code that names Blue: BlueTeleOp with Alliance.RED, BluePark on RedParkConstants
func (r *rules) otherColor(c *class) {
	mine, other := []string{"Red", "RED", "red"}, []string{"Blue", "BLUE", "blue"}
	if strings.Contains(c.name, "Blue") {
		mine, other = other, mine
	}
	f := c.file
	have := map[string]bool{}
	for i := range f.toks {
		have[f.toks[i].s] = true
	}
	old := r.f
	r.f = f
	defer func() { r.f = old }()
	for i := range f.toks {
		t := &f.toks[i]
		if t.k != tIdent && t.k != tString {
			continue
		}
		for k, w := range other {
			at := strings.Index(t.s, w)
			if at < 0 || w == "red" && !hasWord(t.s, w) && t.s[at:] != t.s {
				continue
			}
			if w == "red" && (at+3 < len(t.s) && t.s[at+3] >= 'a' && t.s[at+3] <= 'z' || at > 0 && t.s[at-1] >= 'a' && t.s[at-1] <= 'z') {
				continue
			}
			//both colors on purpose
			if t.k == tIdent && have[strings.ReplaceAll(t.s, w, mine[k])] {
				continue
			}
			r.hit("red-blue", t.line, nil, 90, c.name+" uses "+t.s, "It runs with the other alliance's side: aims at their goal or drives their poses.")
		}
	}
}
