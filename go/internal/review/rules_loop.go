package review

import (
	"regexp"
	"strings"
)

var inTelemetry = map[string]bool{"addData": true, "addLine": true, "note": true, "event": true, "log": true, "speak": true}

// is it an argument of telemetry / a recorder note, or thrown away with an exception
func (r *rules) forShow(n *node) bool {
	for p := r.par[n]; p != nil; p = r.par[p] {
		if p.k == kCall && (inTelemetry[p.s] || stepCall.MatchString(p.s) || p.s == "reject") || p.k == kThrow {
			return true
		}
		if p.k == kExpr || p.k == kLocal || p.k == kReturn {
			return false
		}
	}
	return false
}

func (r *rules) method(m *method) {
	hot := m.hot && !m.off
	updates := map[string]*node{}
	r.updateOrder(m)
	r.doubleRead(m)
	visit(m.body, ctx{}, func(n *node, c ctx) {
		loop := hot && !c.once
		switch n.k {
		case kNewArray, kNew:
			if loop && m.match && r.recordedPath(m) {
				r.alloc(m, n, c)
			}
			if n.k == kNew && n.t.name == "Thread" {
				r.thread(m, n, loop)
			}
		case kCall:
			r.call(m, n, c, loop)
			if loop && c.loop == 0 && len(n.kids) == 1 && n.kids[0] != nil && (n.s == "update" || n.s == "getInformation") && r.par[n] != nil && r.par[n].k == kExpr && r.straight(m, n) {
				t := r.text(n)
				if old := updates[t]; old != nil && !r.branchApart(old, n) {
					r.hit("double-update", n.line, m, 85, t+" runs twice in one loop (first on line "+itoa(int(old.line))+")", "Edges (justPressed) disappear on the second call and dt-based state sees a ~0 ms loop: missed buttons, derivative spikes.")
				}
				updates[t] = n
			}
		case kWhile, kDo, kFor:
			r.waitLoop(m, n, loop)
			r.lastIndex(m, n)
		case kBinary:
			r.binary(m, n, loop)
		case kAssign:
			r.assign(m, n, c, loop)
		case kCond, kIf:
			r.branch(m, n)
		case kSwitch:
			r.switchStmt(m, n)
		case kCatch:
			r.catch(m, n)
		case kIndex:
			r.index(m, n)
			r.pastEnd(m, n)
		case kBlock, kCase:
			r.overwritten(m, n)
		case kVar:
			r.localVar(m, n)
		case kReturn:
			r.ret(m, n)
		}
	})
}

// only code that a match can reach: a tuner's report may allocate
func (r *rules) recordedPath(m *method) bool {
	return !m.in("Tuners") && !m.in("Utility/TemporalLog") && !m.in("Testing") && !m.in("Utility/opmodes")
}

func (r *rules) straight(m *method, n *node) bool {
	for p := r.par[n]; p != nil && p != m.body; p = r.par[p] {
		switch p.k {
		case kFor, kForEach, kWhile, kDo, kLambda:
			return false
		}
	}
	return true
}

// in two arms of one if / switch, or after a return: never both
func (r *rules) branchApart(a, b *node) bool {
	above := map[*node]*node{}
	for c, p := a, r.par[a]; p != nil; c, p = p, r.par[p] {
		above[p] = c
		if p.k == kBlock || p.k == kCase {
			//after a's branch the method returns
			if leaves(p) {
				return true
			}
		}
	}
	for c, p := b, r.par[b]; p != nil; c, p = p, r.par[p] {
		if o, ok := above[p]; ok {
			return (p.k == kIf || p.k == kCond || p.k == kSwitch) && o != c
		}
	}
	return false
}

func (r *rules) alloc(m *method, n *node, c ctx) {
	if n.k == kNew {
		switch n.t.name {
		case "ArrayList", "HashMap", "LinkedHashMap", "HashSet", "LinkedList", "StringBuilder", "TreeMap", "ArrayDeque", "Random", "SimpleDateFormat", "Date":
		default:
			return
		}
	}
	if r.forShow(n) {
		return
	}
	what := "new " + n.t.String()
	if n.k == kNewArray && len(n.kids) == 1 && n.kids[0].k != kArrayInit {
		if v, ok := litVal(n.kids[0]); ok && v <= 8 && c.loop == 0 {
			return
		}
	}
	r.hit("hot-alloc", n.line, m, 70, what+" every loop (from "+m.hotFrom+")", "The hub's garbage collector pauses the loop thread for 20-150 ms to clean these up; keep one and reuse it.")
}

func (r *rules) thread(m *method, n *node, loop bool) {
	if loop {
		r.hit("hot-thread", n.line, m, 90, "new Thread every loop (from "+m.hotFrom+")", "33 threads a second on 4 slow cores: the loop time climbs until the hub drops the OpMode.")
		return
	}
	t := r.text(m.class.top().bodyText(r.f))
	if !strings.Contains(t, "setDaemon(true)") {
		r.hit("thread-setup", n.line, m, 80, "background thread is not a daemon", "It keeps the RC app's process alive and running after the OpMode is gone.")
	}
	if !strings.Contains(t, "MIN_PRIORITY") && !strings.Contains(t, "setPriority") {
		r.hit("thread-setup", n.line, m, 80, "background thread runs at normal priority", "It competes with the robot loop for the hub's 4 slow cores: loop spikes whenever it works.")
	}
}

func (c *class) bodyText(f *file) *node { return &node{a: 0, b: int32(len(f.toks))} }

func (r *rules) call(m *method, n *node, c ctx, loop bool) {
	recv := n.kids[0]
	args := n.kids[1:]
	hw, read, write := r.hwCall(n)
	ours := r.f.inDir("Utility/Hardware") || r.f.inDir("Utility/Monitoring")
	if hw != "" && m.off && (read || write) && !m.hot {
		r.hit("off-thread-hw", n.line, m, 85, r.text(n)+" runs on another thread ("+m.offFrom+")", "Hub transactions are serialized: the robot loop waits for this one's lock and gets a 5-20 ms spike, and the read cache is written from two threads.")
	}
	if loop && !ours && read && !r.sampled(m, n) {
		slow := n.s == "getCurrent" || n.s == "getVoltage" && hw == "VoltageSensor" || n.s == "getDistance" || strings.HasPrefix(n.s, "getRobot") || n.s == "isOverCurrent" || n.s == "getInputVoltage"
		if slow && r.recordedPath(m) {
			r.hit("slow-read", n.line, m, 75, r.text(n)+" every loop (from "+m.hotFrom+")", "It isn't in the bulk read: 2-7 ms of extra hub traffic per loop. Sample it every ~100 ms or use HardwareMonitor's cached value.")
		}
	}
	if loop && n.s == "sleep" && !(m.root != "" && !m.match) && (recv == nil || recv.s == "Thread" || recv.s == "SystemClock") {
		r.hit("loop-sleep", n.line, m, 90, r.text(n)+" in code that runs every loop (from "+m.hotFrom+")", "Everything else stops for that long: PIDs see one huge dt, the drive keeps its last power.")
	}
	if n.s == "parallelStream" || recv != nil && recv.s == "Executors" && (n.s == "newFixedThreadPool" || n.s == "newCachedThreadPool" || n.s == "newWorkStealingPool") {
		r.hit("hot-thread", n.line, m, 90, r.text(n)+": a pool of threads", "The hub has 4 slow cores shared with the RC app; a pool takes them from the robot loop.")
	}
	if loop && m.match && r.recordedPath(m) && !r.forShow(n) {
		if n.s == "format" && recv != nil && recv.s == "String" {
			r.hit("hot-alloc", n.line, m, 75, "String.format every loop (from "+m.matchFrom+" "+m.hotFrom+")", "~0.1-0.3 ms and a few KB of garbage per call on the hub, 33 times a second.")
		}
		if n.s == "stream" && len(args) <= 1 || recv != nil && recv.s == "Arrays" && n.s == "copyOf" {
			r.hit("hot-alloc", n.line, m, 70, r.text(n)+" every loop (from "+m.hotFrom+")", "Garbage every loop: collector pauses show up as loop spikes.")
		}
		if (n.s == "add" || n.s == "put") && r.boxes(n) {
			r.hit("hot-alloc", n.line, m, 60, "boxes a number into a collection every loop (from "+m.hotFrom+")", "One object per loop per call, and the collection grows until something empties it.")
		}
	}
	r.rawHardware(m, n)
	r.clampArgs(m, n)
	r.argUnits(m, n)
	r.api(m, n)
	if write && !ours {
		r.actuator(m, n, hw)
	}
	if t := r.typeName(recv); recv != nil && (t == "GoBildaPinpointDriver" && (n.s == "setPosition" || n.s == "resetPosAndIMU" || n.s == "setPosX" || n.s == "setPosY" || n.s == "setHeading")) && !r.f.inDir("Utility/SoftPose") {
		r.hit("pinpoint-write", n.line, m, 85, r.text(n)+" writes the Pinpoint's pose", "It is 3 unchecked I2C writes; one axis kept snapping back and the turret aimed off the field (MISTAKES M15). Move SoftPoseLocalizer's offset instead.")
	}
}

func (f *file) inDir(d string) bool { return strings.Contains(f.path, "/teamcode/"+d) }

func (r *rules) boxes(n *node) bool {
	recv := n.kids[0]
	if recv == nil || recv.typ == nil || len(recv.typ.args) == 0 {
		return false
	}
	last := n.kids[len(n.kids)-1]
	return isBoxed(recv.typ.args[len(recv.typ.args)-1]) && last.typ != nil && prims[last.typ.name]
}

// behind something that spaces it out in time
func (r *rules) sampled(m *method, n *node) bool {
	for c, p := n, r.par[n]; p != nil; c, p = p, r.par[p] {
		if (p.k == kIf || p.k == kCond) && p.kids[0] != c {
			t := strings.ToLower(r.text(p.kids[0]))
			for _, w := range []string{"sample", "period", "interval", "every", "due", "now", "time", "null", "enabled", "elapsed"} {
				if strings.Contains(t, w) {
					return true
				}
			}
		}
	}
	return false
}

func (r *rules) waitLoop(m *method, n *node, loop bool) {
	if n.k == kFor {
		if n.kids[1] != nil || n.kids[0] != nil {
			return
		}
	}
	var cond, body *node
	if n.k == kFor {
		cond, body = n.kids[1], n.kids[3]
	} else {
		cond, body = n.kids[0], n.kids[1]
	}
	ct, bt := r.text(cond), r.text(body)
	pauses := false
	for _, w := range []string{"sleep", "wait(", "idle(", "await", "poll(", "take(", "select(", "read(", "readLine", "accept(", "receive(", "park", "join(", "update()"} {
		if strings.Contains(bt, w) || strings.Contains(ct, w) {
			pauses = true
		}
	}
	timed := strings.Contains(ct, "nanoTime") || strings.Contains(ct, "Clock.seconds") || strings.Contains(ct, "seconds()") || strings.Contains(ct, "milliseconds()") || strings.Contains(ct, "currentTimeMillis")
	if timed && !pauses {
		r.hit("busy-wait", n.line, m, 90, "spins until "+ct+" is false", "A core at 100% and the loop stopped for the whole wait.")
		return
	}
	if r.p.isA(m.class, "LinearOpMode") && !m.off && !strings.Contains(ct, "opMode") && !strings.Contains(ct, "isStop") && !strings.Contains(ct, "isStarted") && !strings.Contains(bt, "opModeIsActive") && !strings.Contains(bt, "isStopRequested") {
		hwWait := false
		walk(cond, func(k *node) bool {
			if _, rd, _ := r.hwCall(k); rd {
				hwWait = true
			}
			if k.k == kName && (k.s == "gamepad1" || k.s == "gamepad2") {
				hwWait = true
			}
			return true
		})
		if hwWait {
			r.hit("unbounded-wait", n.line, m, 85, "waits on "+ct+" without checking opModeIsActive()", "The sensor never gets there or Stop is pressed: the OpMode hangs and the RC app force-restarts.")
		}
	}
	if m.off && ct == "true" && !pauses && !strings.Contains(bt, "break") && !strings.Contains(bt, "return") {
		r.hit("busy-wait", n.line, m, 80, "thread loop with no sleep or stop", "One of the hub's 4 cores is gone until the app restarts.")
	}
}

var dtName = regexp.MustCompile(`^(dt|deltaTime|deltaT|loopTime|dtSeconds|[a-z]+Dt)$`)

func isDt(n *node) bool { return (n.k == kName || n.k == kField) && dtName.MatchString(n.s) }

// "now - last": 0 on two calls in one tick
func (r *rules) isTimeDiff(n *node) bool {
	if n == nil {
		return false
	}
	if isDt(n) {
		return true
	}
	if o := n.origin(); o != nil && n.k == kName {
		n = o
	}
	if n.k != kBinary || n.op != "-" {
		return false
	}
	t := func(k *node) bool {
		s := strings.ToLower(k.s)
		return strings.Contains(s, "time") || s == "now" || strings.HasPrefix(s, "last") && strings.Contains(s, "at") || s == "seconds" || s == "nanotime"
	}
	return t(n.kids[0]) && t(n.kids[1])
}

func (r *rules) binary(m *method, n *node, loop bool) {
	a, b := n.kids[0], n.kids[1]
	switch n.op {
	case "/", "%":
		r.divide(m, n)
	case "+", "-", "<", ">", "<=", ">=", "==", "!=":
		r.unitClash(m, n)
	}
	switch n.op {
	case "==", "!=":
		r.equals(m, n)
	}
	switch n.op {
	case "&&", "||", "-", "<", ">", "<=", ">=", "/", "==", "!=", "&", "|", "^":
		if at, bt := r.text(a), r.text(b); at == bt && a.k != kLit && !hasSideEffect(a) {
			nan := (n.op == "==" || n.op == "!=") && (isFloatT(a.typ) || a.typ == nil)
			if !nan && !strings.Contains(at, "random") {
				r.hit("same-operands", n.line, m, 95, r.text(n)+": both sides are the same", "The result is always the same, so the check or difference it was meant to be never happens.")
			}
		}
	}
	if n.op == "&&" || n.op == "||" {
		//a && b && a
		seen := map[string]bool{}
		dup := ""
		var parts func(k *node)
		parts = func(k *node) {
			if k.k == kBinary && k.op == n.op {
				parts(k.kids[0])
				parts(k.kids[1])
				return
			}
			t := r.text(k)
			if seen[t] && !hasSideEffect(k) {
				dup = t
			}
			seen[t] = true
		}
		if p := r.par[n]; p == nil || p.k != kBinary || p.op != n.op {
			parts(n)
			r.always(m, n)
			if dup != "" && r.text(a) != r.text(b) {
				r.hit("same-operands", n.line, m, 90, dup+" is tested twice in one condition", "One of them was meant to test something else, and that isn't tested.")
			}
		}
	}
	if n.op == "-" {
		r.angle(m, n)
	}
}

func hasSideEffect(n *node) bool {
	s := false
	walk(n, func(k *node) bool {
		if k.isAssign() || k.k == kCall && (k.typ == nil || strings.HasPrefix(k.s, "next") || strings.HasPrefix(k.s, "poll") || strings.HasPrefix(k.s, "read") || k.s == "nanoTime") {
			s = true
		}
		return !s
	})
	return s
}

func (r *rules) divide(m *method, n *node) {
	a, b := n.kids[0], n.kids[1]
	if n.op == "/" && isIntT(a.typ) && isIntT(b.typ) {
		r.intDiv(m, n)
	}
	d := b
	for d.k == kCast || d.k == kUnary && d.op == "-" {
		d = d.kids[0]
	}
	if v, ok := litVal(d); ok {
		if v == 0 && isIntT(d.typ) && isIntT(a.typ) {
			r.hit("div-zero", n.line, m, 100, "divides by 0", "ArithmeticException, the OpMode stops.")
		}
		return
	}
	if r.isTested(m, d) || r.nonZero(d, 0) {
		return
	}
	if r.isTimeDiff(d) {
		//dt = first ? 0 : now - last: the first one is 0 whatever was tested to make it
		if o := d.origin(); o != nil && r.isTested(m, o) && !canBeZero(o) {
			return
		}
		r.hit("dt-guard", n.line, m, 85, r.text(n)+": "+r.text(d)+" can be 0", "Two calls in one tick (or the clock source not moving) give Infinity or NaN; it goes through every sum after it and the output sticks.")
		return
	}
	if isIntT(a.typ) && isIntT(d.typ) {
		if f := d.field(); f != nil && f.mods.final && f.init != nil {
			return
		}
		if d.k == kField && d.s == "length" || d.k == kCall && d.s == "size" {
			if t := r.text(d); strings.Contains(r.f.src, t+" == 0") || strings.Contains(r.f.src, t+" > 0") {
				return
			}
			r.hit("div-zero", n.line, m, 75, r.text(n)+": "+r.text(d)+" can be 0", "ArithmeticException when it's empty, the OpMode stops.")
		} else if d.k == kName || d.k == kField {
			if v, ok := d.ref.(*node); ok && v.op == "param" {
				return
			}
			r.hit("div-zero", n.line, m, 65, r.text(n)+": nothing checks that "+r.text(d)+" isn't 0", "Integer division by 0 throws and the OpMode stops.")
		}
		return
	}
	//a mean of nothing
	if d.k == kField && d.s == "length" || d.k == kCall && (d.s == "size" || d.s == "count") && len(d.kids) == 1 {
		if c := d.kids[0]; c != nil {
			if f, ok := c.ref.(*field); ok && f.mods.final && f.init != nil && f.init.k != kNew {
				return
			}
		}
		if r.isTested(m, d.kids[0]) {
			return
		}
		r.hit("div-zero", n.line, m, 65, r.text(n)+": 0/0 when "+r.text(d)+" is 0", "NaN, which passes every later > and < check as false.")
		return
	}
	if f := d.field(); f != nil && isConst(f) && !f.mods.final {
		if v, ok := r.constVal(f); ok && v == 0 {
			r.hit("div-zero", n.line, m, 85, r.text(n)+": "+f.name+" is 0 now", "Infinity or NaN reaches whatever uses this.")
		}
	}
	//x / (a - b): two readings that can be equal
	if d.k == kBinary && d.op == "-" && d.kids[0].field() != nil && d.kids[1].field() != nil && !isConst(d.kids[0].field()) && !isConst(d.kids[1].field()) && m.match {
		r.hit("div-zero", n.line, m, 55, r.text(n)+": 0 when "+r.text(d.kids[0])+" equals "+r.text(d.kids[1]), "Infinity or NaN on the loop where they meet.")
	}
}

func canBeZero(n *node) bool {
	if n.k != kCond {
		return false
	}
	for _, k := range n.kids[1:] {
		if v, ok := litVal(k); ok && v == 0 {
			return true
		}
	}
	return false
}

// can't be 0 by how it's made
func (r *rules) nonZero(n *node, depth int) bool {
	if n == nil || depth > 5 {
		return false
	}
	if v, ok := litVal(n); ok {
		return v != 0
	}
	switch n.k {
	case kCond:
		return r.nonZero(n.kids[1], depth+1) && r.nonZero(n.kids[2], depth+1)
	case kCast, kUnary:
		return n.op != "!" && r.nonZero(n.kids[0], depth+1)
	case kBinary:
		return n.op == "*" && r.nonZero(n.kids[0], depth+1) && r.nonZero(n.kids[1], depth+1)
	case kCall:
		if n.s == "max" && len(n.kids) == 3 {
			for _, k := range n.kids[1:] {
				if v, ok := litVal(k); ok && v > 0 {
					return true
				}
			}
		}
	case kName, kField:
		if n.k == kField && n.s == "length" {
			f := n.kids[0].field()
			return f != nil && f.mods.final && f.init != nil && (f.init.k != kCall && len(f.init.kids) > 0 || f.init.k == kCall && f.init.s == "values")
		}
		if o := n.origin(); o != nil {
			return r.nonZero(o, depth+1)
		}
		if f := n.field(); f != nil && f.mods.final && f.init != nil {
			return r.nonZero(f.init, depth+1)
		}
	}
	return false
}

func (r *rules) constVal(f *field) (float64, bool) {
	n := f.init
	for i := 0; i < 5; i++ {
		if v, ok := litVal(n); ok {
			return v, true
		}
		if n == nil || n.field() == nil {
			return 0, false
		}
		n = n.field().init
	}
	return 0, false
}

func (r *rules) intDiv(m *method, n *node) {
	va, oka := litVal(n.kids[0])
	vb, okb := litVal(n.kids[1])
	if oka && okb && vb != 0 && int64(va)%int64(vb) == 0 {
		return
	}
	//up through + - * and parens to where the value lands
	c, p := n, r.par[n]
	for p != nil {
		switch p.k {
		case kBinary:
			switch p.op {
			case "+", "-", "*", "/":
				o := p.kids[0]
				if o == c {
					o = p.kids[1]
				}
				if isFloatT(o.typ) {
					r.intHit(m, n, r.text(p))
					return
				}
				if o.typ == nil {
					return
				}
				c, p = p, r.par[p]
				continue
			}
			return
		case kUnary:
			c, p = p, r.par[p]
			continue
		case kVar:
			if isFloatT(p.t) {
				r.intHit(m, n, r.text(p))
			}
			return
		case kAssign:
			if p.kids[1] == c && isFloatT(p.kids[0].typ) {
				r.intHit(m, n, r.text(p))
			}
			return
		case kReturn:
			if m.lambda == nil && isFloatT(m.ret) {
				r.intHit(m, n, r.text(p))
			}
			return
		case kCall, kNew:
			to := p.method()
			for i, a := range callArgs(p) {
				if a != c {
					continue
				}
				if to != nil && i < len(to.params) && isFloatT(to.params[i].t) || p.kids[0] != nil && p.kids[0].s == "Math" && (p.s == "ceil" || p.s == "floor" || p.s == "round" || p.s == "sqrt" || p.s == "pow") {
					r.intHit(m, n, r.text(p))
				}
			}
			return
		default:
			return
		}
	}
}

func callArgs(n *node) []*node {
	if n.k == kNew {
		return n.kids
	}
	return n.kids[1:]
}

func (r *rules) intHit(m *method, n *node, where string) {
	//row = i / width next to column = i % width, or somebody already wrote that it's meant
	if strings.Contains(strings.ToLower(r.f.comments[n.line]), "integer division") {
		return
	}
	a, b, grid := r.text(n.kids[0]), r.text(n.kids[1]), false
	walk(r.owner(m).body, func(k *node) bool {
		grid = grid || k.k == kBinary && k.op == "%" && r.text(k.kids[0]) == a && r.text(k.kids[1]) == b
		return !grid
	})
	if grid {
		return
	}
	r.hit("int-div", n.line, m, 90, r.text(n)+" is integer division, used as a real number in "+short(where), "The fraction is cut off before the value becomes a double (1/2 = 0).")
}

func short(s string) string {
	if len(s) > 90 {
		return s[:87] + "..."
	}
	return s
}

func (r *rules) unitClash(m *method, n *node) {
	r.gearClash(m, n.line, n.kids[0], n.kids[1], r.text(n))
	a, b := r.unitOf(n.kids[0]), r.unitOf(n.kids[1])
	if a == nil || b == nil || a.eq(b) || a.pure() || b.pure() {
		return
	}
	//errorTicks < TICKS_PER_DEGREE: one degree's worth
	if n.op != "+" && n.op != "-" && (oneWorth(a, b) || oneWorth(b, a)) {
		return
	}
	r.hit("units", n.line, m, 85, short(r.text(n))+": "+a.String()+" "+n.op+" "+b.String(), "The numbers are off by the conversion factor, so the limit or sum is wrong by that much.")
}

func oneWorth(a, b unit) bool {
	q := a.mul(b, -1)
	return len(a) == 1 && len(b) == 2 && len(q) == 1
}

func (r *rules) argUnits(m *method, n *node) {
	to := n.method()
	args := n.kids[1:]
	recv := n.kids[0]
	if recv != nil && recv.typ == nil && recv.s == "Math" && len(args) > 0 {
		u := r.unitOf(args[0])
		if u == nil {
			return
		}
		switch n.s {
		case "sin", "cos", "tan", "toDegrees":
			if u["deg"] == 1 {
				r.hit("units", n.line, m, 92, r.text(n)+": the argument is in degrees", "Math works in radians: 90 deg reads as 5157 deg.")
			}
		case "toRadians":
			if u["rad"] == 1 {
				r.hit("units", n.line, m, 92, r.text(n)+": the argument is already in radians", "The angle comes out 57 times too small.")
			}
		}
		return
	}
	if to == nil {
		return
	}
	for i, a := range args {
		if i >= len(to.params) {
			break
		}
		p := &node{k: kName, s: to.params[i].s, typ: to.params[i].t}
		r.gearClash(m, n.line, p, a, r.text(n))
		if rateName(p.s) {
			continue
		}
		pu, au := nameUnit(to.params[i].s), r.unitOf(a)
		if pu == nil || au == nil || pu.eq(au) || au.pure() {
			continue
		}
		r.hit("units", n.line, m, 88, short(r.text(n))+": passes "+r.text(a)+" ("+au.String()+") as "+to.params[i].s+" ("+pu.String()+")", "The callee is off by the conversion factor.")
	}
}

func (r *rules) assign(m *method, n *node, c ctx, loop bool) {
	l, v := n.kids[0], n.kids[1]
	if loop {
		r.toggle(m, n, c)
	}
	if n.op == "=" {
		r.gearClash(m, n.line, l, v, r.text(n))
		if r.text(l) == r.text(v) {
			r.hit("same-operands", n.line, m, 97, r.text(n)+" does nothing", "A field or parameter was meant (this.x = x): the value never gets stored.")
		}
		r.storeUnits(m, n, l.s, v, r.text(n))
	}
	if n.op == "+=" || n.op == "-=" {
		r.storeUnits(m, n, l.s, v, r.text(n))
		if loop {
			r.integral(m, n)
		}
	}
	if loop && m.every && c.loop == 0 {
		r.ema(m, n)
	}
}

func (r *rules) storeUnits(m *method, n *node, name string, v *node, text string) {
	if v == nil || isBoolT(v.typ) {
		return
	}
	a, b := nameUnit(name), r.unitOf(v)
	if a == nil || b == nil || a.eq(b) || b.pure() {
		return
	}
	if v.typ != nil && !isIntT(v.typ) && !isFloatT(v.typ) {
		return
	}
	r.hit("units", n.line, m, 88, short(text)+": "+b.String()+" stored in a "+a.String()+" variable", "Everything that reads it is off by the conversion factor.")
}

func isBoolT(t *typ) bool { return t != nil && t.name == "boolean" }

// integral += error * dt with a dt nobody bounds
func (r *rules) integral(m *method, n *node) {
	f := n.kids[0].field()
	if f == nil {
		return
	}
	name := strings.ToLower(f.name)
	if !strings.Contains(name, "integ") && !strings.HasSuffix(name, "sum") && name != "i" {
		return
	}
	var dt *node
	walk(n.kids[1], func(k *node) bool {
		if dt == nil && isDt(k) {
			dt = k
		}
		return true
	})
	if dt == nil || r.isTested(m, dt) {
		return
	}
	if v, ok := dt.ref.(*node); ok && v.op == "param" {
		return
	}
	r.hit("dt-spike", n.line, m, 70, r.text(n)+": nothing bounds "+dt.s, "A 0.3-0.6 s stall (hub reset, GC) goes into the integral in one step and kicks the output.")
}

// x += 0.2 * (y - x) every loop: its time constant is the loop rate
func (r *rules) ema(m *method, n *node) {
	f := n.kids[0].field()
	if f == nil || r.f.inDir("Utility/Monitoring") || r.f.inDir("Tuners") {
		return
	}
	v := n.kids[1]
	if n.op == "+=" && v.k == kBinary && v.op == "*" {
		k, d := v.kids[0], v.kids[1]
		if d.k == kLit {
			k, d = d, k
		}
		g, ok := litVal(k)
		if ok && g > 0 && g < 1 && d.k == kBinary && d.op == "-" && r.text(d.kids[1]) == r.text(n.kids[0]) {
			r.hit("fixed-rate", n.line, m, 60, r.text(n)+": the filter's speed depends on the loop rate", "At 30 ms loops it lags twice as much as at 15 ms, so what was tuned on a light OpMode is wrong in a match. Use 1 - exp(-dt / tau).")
		}
	}
}

func (r *rules) localVar(m *method, n *node) {
	if n.op != "" || n.kids[0] == nil {
		return
	}
	r.storeUnits(m, n, n.s, n.kids[0], r.text(n))
}

func (r *rules) ret(m *method, n *node) {
	v := n.kids[0]
	if v == nil || m.lambda != nil || m.name == "" || m.ret == nil || !isFloatT(m.ret) && !isIntT(m.ret) {
		return
	}
	if strings.HasPrefix(m.name, "to") || strings.Contains(m.name, "To") {
		return
	}
	a, b := nameUnit(m.name), r.unitOf(v)
	if a != nil && b != nil && !a.eq(b) && !b.pure() {
		r.hit("units", n.line, m, 85, m.name+" returns "+b.String()+", its name says "+a.String(), "Every caller is off by the conversion factor.")
	}
	if isBoxed(v.typ) {
		r.unboxes(m, v)
	}
}

func (r *rules) unboxes(m *method, v *node) {
	f := v.field()
	if f == nil || !f.nullable || r.isTested(m, v) {
		return
	}
	r.hit("null-unbox", v.line, m, 80, r.text(v)+" ("+f.t.name+") can be null here", "Unboxing null throws NullPointerException and the OpMode stops.")
}

// a - b of two headings used as is
func (r *rules) angle(m *method, n *node) {
	a, b := n.kids[0], n.kids[1]
	ang := func(k *node) bool {
		if k.k == kCall && k.s == "toDegrees" && len(k.kids) == 2 {
			k = k.kids[1]
		}
		if k.k == kCall && k.s == "heading" && len(k.kids) == 1 {
			return true
		}
		return k.k == kCall && k.s == "atan2"
	}
	if !ang(a) || !ang(b) || r.forShow(n) {
		return
	}
	c := n
	for p := r.par[n]; p != nil; c, p = p, r.par[p] {
		t := ""
		if p.k == kCall {
			t = strings.ToLower(p.s)
			if strings.Contains(t, "normal") || strings.Contains(t, "wrap") || t == "sin" || t == "cos" || t == "ieeeremainder" || strings.Contains(t, "difference") || strings.Contains(t, "shortest") {
				return
			}
		}
		if p.k == kVar || p.k == kAssign && p.kids[1] == c {
			//wrapped on a later line
			name := p.s
			if p.k == kAssign {
				name = p.kids[0].s
			}
			ok := false
			walk(m.body, func(k *node) bool {
				if k.k == kCall && (strings.Contains(strings.ToLower(k.s), "normal") || strings.Contains(strings.ToLower(k.s), "wrap") || k.s == "IEEEremainder" || k.s == "sin") && strings.Contains(r.text(k), name) {
					ok = true
				}
				if k.k == kWhile && strings.Contains(r.text(k.kids[0]), name) {
					ok = true
				}
				return !ok
			})
			if ok {
				return
			}
			break
		}
		if p.k == kExpr || p.k == kReturn {
			break
		}
	}
	r.hit("angle-wrap", n.line, m, 75, short(r.text(n))+" isn't wrapped to +-180", "Facing 179 and turning to -179 reads as a 358 deg turn: the robot spins the long way, or a tolerance check never passes.")
}
