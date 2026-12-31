package review

import (
	"regexp"
	"strings"
)

func (n *node) method() *method { m, _ := n.ref.(*method); return m }
func (n *node) field() *field   { f, _ := n.ref.(*field); return f }

func (n *node) isAssign() bool {
	return n.k == kAssign || (n.k == kUnary || n.k == kPostfix) && (n.op == "++" || n.op == "--")
}

// the variable an expression names: a local, a field, or the array of an element
func (n *node) target() any {
	for n != nil && n.k == kIndex {
		n = n.kids[0]
	}
	if n == nil || n.k != kName && n.k != kField {
		return nil
	}
	return n.ref
}

var eventName = regexp.MustCompile(`JustBeen|[Cc]hanged|[Ff]irst|[Rr]eset|[Ww]oke|[Rr]equest|[Ff]ault|[Jj]ustC|[Ee]dge|[Pp]ressed|[Dd]one|[Ff]inished`)
var stepCall = regexp.MustCompile(`^(next|enter|start|begin|finish|fail|abort|stop|go|advance|transition|switchTo|save|load|open|close|init|rearm|reset)($|[A-Z])`)

// a branch that turns its own condition off, or needs an event: not every loop
func onceBranch(cond *node, body []*node) bool {
	if cond == nil {
		return false
	}
	watched := map[any]bool{}
	event := false
	walk(cond, func(n *node) bool {
		if n.k == kUnary && n.op == "!" {
			return walkOnly(n, watched)
		}
		if (n.k == kField || n.k == kName || n.k == kCall) && eventName.MatchString(n.s) {
			event = true
		}
		if n.k == kName || n.k == kField {
			if n.ref != nil {
				watched[n.ref] = true
			}
		}
		return true
	})
	if event {
		return true
	}
	hit := false
	for _, b := range body {
		walk(b, func(n *node) bool {
			if hit || n.k == kLambda || n.class != nil {
				return false
			}
			if n.isAssign() {
				t := n.kids[0].target()
				if t != nil && watched[t] {
					hit = true
				}
				if f, ok := t.(*field); ok && f.t != nil && !prims[f.t.name] && n.k == kAssign && isState(f) {
					hit = true
				}
			}
			if n.k == kCall && (n.kids[0] == nil || n.kids[0].k == kThis) && stepCall.MatchString(n.s) {
				hit = true
			}
			if n.k == kThrow {
				hit = true
			}
			return true
		})
	}
	return hit
}

func isState(f *field) bool {
	l := strings.ToLower(f.name)
	return strings.Contains(l, "state") || strings.Contains(l, "stage") || strings.Contains(l, "phase") || strings.Contains(l, "step") || strings.Contains(l, "mode")
}

func walkOnly(n *node, watched map[any]bool) bool {
	walk(n, func(k *node) bool {
		if (k.k == kName || k.k == kField) && k.ref != nil {
			watched[k.ref] = true
		}
		return true
	})
	return false
}

type ctx struct {
	once, thread bool
	loop         int //depth of for/while around it
	cond         bool
}

// every statement and expression of a method with what surrounds it. Lambdas and local classes are left out: they are methods of their own
func visit(n *node, c ctx, f func(*node, ctx)) {
	if n == nil {
		return
	}
	f(n, c)
	in := c
	switch n.k {
	case kLambda, kLocalClass:
		return
	case kNew:
		for _, k := range n.kids {
			visit(k, c, f)
		}
		return
	case kIf:
		visit(n.kids[0], c, f)
		in.cond = true
		other := in
		if onceBranch(n.kids[0], []*node{n.kids[1]}) {
			in.once = true
		}
		visit(n.kids[1], in, f)
		visit(n.kids[2], other, f)
		return
	case kCond:
		visit(n.kids[0], c, f)
		visit(n.kids[1], c, f)
		visit(n.kids[2], c, f)
		return
	case kFor, kForEach, kWhile, kDo:
		in.loop++
	case kBlock:
		for i, k := range n.kids {
			visit(k, in, f)
			//if (not time yet) return;  ...sets what it tested
			if k.k == kIf && k.kids[2] == nil && leaves(k.kids[1]) && !in.once {
				if onceBranch(k.kids[0], n.kids[i+1:]) && !mentionsFaultOnly(k.kids[0]) {
					in.once = true
				}
			}
		}
		return
	case kCatch:
		in.once = true
	}
	for _, k := range n.kids {
		visit(k, in, f)
	}
}

func mentionsFaultOnly(n *node) bool {
	s := ""
	walk(n, func(k *node) bool {
		if k.k == kName || k.k == kField || k.k == kCall {
			s = k.s
		}
		return true
	})
	return strings.Contains(strings.ToLower(s), "fault") || strings.Contains(strings.ToLower(s), "done") || strings.Contains(strings.ToLower(s), "finished")
}

func leaves(n *node) bool {
	if n == nil {
		return false
	}
	switch n.k {
	case kReturn, kThrow, kContinue, kBreak:
		return true
	case kBlock, kCase:
		return len(n.kids) > 0 && leaves(n.kids[len(n.kids)-1])
	case kIf:
		return n.kids[2] != nil && leaves(n.kids[1]) && leaves(n.kids[2])
	}
	return false
}

var perLoopCalls = map[string]string{"channel": "a recorder channel", "watch": "a recorder watch", "flag": "a recorder flag", "addData": "telemetry", "addLine": "telemetry", "setExecute": "a command's execute", "setDone": "a command's done test", "waitUntil": "waitUntil"}
var threadCalls = map[string]bool{"submit": true, "execute": true, "schedule": true, "scheduleWithFixedDelay": true, "scheduleAtFixedRate": true}

func (x *index) buildCalls() {
	for _, f := range x.files {
		for _, c := range f.classes {
			x.collect(c)
		}
	}
	for _, m := range x.methods {
		x.scan(m)
	}
	x.spread()
}

func (x *index) collect(c *class) {
	for _, m := range c.methods {
		if m.body != nil {
			x.methods = append(x.methods, m)
			x.lambdas(m, m.body, c)
			if x.isOpMode(c) {
				switch m.name {
				case "loop", "init_loop", "periodic":
					m.root = c.name + "." + m.name
				case "runOpMode":
					x.opLoops(m)
				}
			}
			if m.name == "periodic" && !x.isOpMode(c) {
				m.root = c.name + ".periodic"
			}
			if m.name == "run" && (x.isA(c, "Thread") || x.isA(c, "Runnable")) {
				m.root = "thread"
			}
		}
	}
	for _, m := range c.inits {
		x.methods = append(x.methods, m)
		x.lambdas(m, m.body, c)
	}
	for _, f := range c.fields {
		if f.init != nil {
			m := &method{name: "<field " + f.name + ">", class: c, line: f.line, end: f.line, mods: f.mods, body: f.init}
			x.methods = append(x.methods, m)
			x.lambdas(m, f.init, c)
		}
	}
	for _, i := range c.inner {
		x.collect(i)
	}
}

func (x *index) opLoops(m *method) {
	walk(m.body, func(n *node) bool {
		if n.k == kWhile && n.kids[1] != nil {
			t := m.class.file.text(n.kids[0])
			if strings.Contains(t, "opMode") || strings.Contains(t, "isStop") {
				p := &method{name: m.name + " loop", class: m.class, body: n.kids[1], line: n.line, end: m.end, ret: m.ret, root: m.class.name + " main loop"}
				x.methods = append(x.methods, p)
				x.parent[p] = m
				return false
			}
		}
		return n.k != kLambda
	})
}

// each lambda becomes a method of its own, with what runs it
func (x *index) lambdas(m *method, body *node, c *class) {
	var in func(n, call *node)
	in = func(n, call *node) {
		if n == nil {
			return
		}
		if n.k == kLambda {
			b := n.kids[len(n.kids)-1]
			l := &method{name: m.name, class: c, params: n.kids[:len(n.kids)-1], body: b, line: n.line, end: c.file.toks[n.b-1].line, lambda: n}
			x.methods = append(x.methods, l)
			x.parent[l] = m
			if call != nil {
				l.root = runner(call)
			}
			x.lambdas(l, b, c)
			return
		}
		next := (*node)(nil)
		if n.k == kCall || n.k == kNew {
			next = n
		}
		for _, k := range n.kids {
			in(k, next)
		}
	}
	in(body, nil)
}

func runner(call *node) string {
	if call.k == kNew {
		if call.t.name == "Thread" {
			return "thread"
		}
		return ""
	}
	if w := perLoopCalls[call.s]; w != "" {
		return w
	}
	if threadCalls[call.s] && call.kids[0] != nil {
		return "thread"
	}
	return ""
}

func (x *index) scan(m *method) {
	visit(m.body, ctx{}, func(n *node, c ctx) {
		switch n.k {
		case kCall, kNew:
			if to := n.method(); to != nil {
				m.calls = append(m.calls, callSite{n: n, to: to, once: c.once, cond: c.cond})
			}
			//virtual: an override in one of our own subclasses
		case kMethodRef:
			if to := n.method(); to != nil {
				m.calls = append(m.calls, callSite{n: n, to: to, once: true})
			}
		}
	})
	//method references handed to something that runs them
	walk(m.body, func(n *node) bool {
		if n.k == kLambda {
			return n == m.body
		}
		if n.k == kCall || n.k == kNew {
			for _, a := range n.kids {
				if a != nil && a.k == kMethodRef {
					if to := a.method(); to != nil && to.root == "" {
						to.root = runner(n)
					}
				}
			}
		}
		return true
	})
}

func (m *method) in(dir string) bool { return strings.Contains(m.class.file.path, "/teamcode/"+dir) }

func (x *index) spread() {
	over := map[*method][]*method{}
	for _, c := range x.classes {
		if c.super == nil && len(c.impl) == 0 {
			continue
		}
		for _, m := range c.methods {
			var ups []*method
			if c.super != nil {
				ups = x.findMethods(c.super, m.name)
			}
			for _, i := range x.ifaces(c) {
				ups = append(ups, x.findMethods(i, m.name)...)
			}
			for _, u := range ups {
				if len(u.params) == len(m.params) {
					over[u] = append(over[u], m)
				}
			}
		}
	}
	bfs := func(start []*method, seen func(*method) bool, mark func(*method, string), from func(*method) string, skipOnce bool) {
		q := start
		for len(q) > 0 {
			m := q[0]
			q = q[1:]
			visitTo := func(to *method) {
				if to == nil || seen(to) {
					return
				}
				mark(to, from(m))
				q = append(q, to)
			}
			for _, s := range m.calls {
				if skipOnce && s.once {
					continue
				}
				visitTo(s.to)
				for _, o := range over[s.to] {
					visitTo(o)
				}
			}
			//a lambda nobody special runs: with its parent
			for _, l := range x.children(m) {
				if l.root == "" {
					visitTo(l)
				}
			}
		}
	}
	order := func(m *method) int {
		switch {
		case m.in("TeleOp") || m.in("Autonomous") || m.in("Systems") || m.in("Utility/Recording"):
			return 0
		case m.in("Tuners"), m.in("Utility"):
			return 1
		}
		return 2
	}
	x.kidsOf = map[*method][]*method{}
	for _, m := range x.methods {
		if p := x.parent[m]; p != nil {
			x.kidsOf[p] = append(x.kidsOf[p], m)
		}
	}
	for pass := 0; pass < 3; pass++ {
		var roots []*method
		for _, m := range x.methods {
			if m.root != "" && m.root != "thread" && !m.hot && order(m) == pass && m.body != nil {
				m.hot, m.hotFrom, m.every = true, m.root, true
				m.match = pass == 0 && m.root != "telemetry" && m.name != "init_loop"
				if m.lambda != nil {
					m.hotFrom = m.class.name + ", " + m.root
				}
				roots = append(roots, m)
			}
		}
		bfs(roots, func(m *method) bool { return m.hot }, func(m *method, s string) { m.hot, m.hotFrom = true, s }, func(m *method) string { return m.hotFrom }, true)
	}
	//what a match runs every loop, and what runs on every single loop
	var match, every []*method
	for _, m := range x.methods {
		if m.match {
			match = append(match, m)
		}
		if m.every {
			every = append(every, m)
		}
	}
	bfs(match, func(m *method) bool { return m.match }, func(m *method, s string) { m.match, m.matchFrom = true, s }, func(m *method) string { return m.id() + " < " + m.matchFrom }, true)
	for len(every) > 0 {
		m := every[0]
		every = every[1:]
		for _, s := range m.calls {
			if !s.once && !s.cond && !s.to.every {
				s.to.every = true
				every = append(every, s.to)
			}
		}
	}
	var off []*method
	for _, m := range x.methods {
		if m.root == "thread" {
			m.off, m.offFrom = true, m.id()
			off = append(off, m)
		}
	}
	bfs(off, func(m *method) bool { return m.off }, func(m *method, s string) { m.off, m.offFrom = true, s }, func(m *method) string { return m.offFrom }, false)
}

func (x *index) children(m *method) []*method { return x.kidsOf[m] }
