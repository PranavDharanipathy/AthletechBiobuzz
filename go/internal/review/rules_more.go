package review

import "strings"

// follower.update() has to come before whatever drives on its pose; a cache cleared halfway gives two different readings
func (r *rules) updateOrder(m *method) {
	if !m.hot || m.body.k != kBlock {
		return
	}
	drive := int32(0)
	for _, s := range m.body.kids {
		if s.k != kExpr || s.kids[0].k != kCall || s.kids[0].kids[0] == nil || s.kids[0].s != "update" {
			continue
		}
		who := strings.ToLower(r.text(s.kids[0].kids[0]))
		switch {
		case strings.HasSuffix(who, "drivetrain") || strings.HasSuffix(who, "drive"):
			drive = s.line
		case strings.HasSuffix(who, "follower") && drive > 0:
			r.hit("update-order", drive, m, 90, "the drive updates before follower.update() on line "+itoa(int(s.line)), "The pose hold steers on last loop's pose: ~30 ms more delay on a loop that already has 120, so it rings.")
		}
	}
}

var slowReads = map[string]bool{"getCurrent": true, "getDistance": true, "getRobotYawPitchRollAngles": true, "getRobotAngularVelocity": true, "getLatestResult": true, "getInputVoltage": true}

// the same slow device read twice on one path
func (r *rules) doubleRead(m *method) {
	if !m.match || !r.recordedPath(m) || r.f.inDir("Utility/Hardware") || r.f.inDir("Utility/Monitoring") {
		return
	}
	first := map[string]*node{}
	visit(m.body, ctx{}, func(n *node, c ctx) {
		t, read, _ := r.hwCall(n)
		if !read || c.once || c.loop > 0 || !slowReads[n.s] && !(n.s == "getVoltage" && strings.HasSuffix(t, "VoltageSensor")) {
			return
		}
		k := r.text(n)
		if o := first[k]; o == nil {
			first[k] = n
		} else if !r.branchApart(o, n) {
			r.hit("double-read", n.line, m, 80, k+" is read twice in one loop (first on line "+itoa(int(o.line))+")", "Each read is its own 2-7 ms hub or I2C transaction, and the two values differ, so the checks around them can disagree.")
		}
	})
}

// x = !x while a button is held: flips 33 times a second
func (r *rules) toggle(m *method, n *node, c ctx) {
	v := n.kids[1]
	if c.once || n.op != "=" || v.k != kUnary || v.op != "!" || r.text(v.kids[0]) != r.text(n.kids[0]) || n.kids[0].field() == nil {
		return
	}
	button := ""
	for k, p := n, r.par[n]; p != nil; k, p = p, r.par[p] {
		if p.k != kIf || p.kids[0] == k {
			continue
		}
		walk(p.kids[0], func(b *node) bool {
			t := r.typeName(b.kid(0))
			if b.k == kField && (t == "Gamepad" || t == "BetterGamepad" || strings.HasPrefix(b.kids[0].s, "gamepad")) {
				button = r.text(b)
			}
			return true
		})
	}
	if button != "" {
		r.hit("toggle-held", n.line, m, 88, r.text(n)+" flips every loop while "+button+" is held", "A 0.2 s press is ~7 loops: whether it ends on or off is luck. Use the JustBeenPressed edge.")
	}
}

// static final double KP = Some.TUNABLE: the dashboard's edits never get here
func (r *rules) dangling(c *class) {
	if r.f.inDir("Constants") {
		return
	}
	for _, f := range c.fields {
		if !f.mods.static || !f.mods.final || f.init == nil || f.t == nil || !prims[f.t.name] || f.t.dims > 0 {
			continue
		}
		walk(f.init, func(n *node) bool {
			if n.k == kLambda {
				return false
			}
			g := n.field()
			if g != nil && g.mods.static && !g.mods.final && g.class.has("Config") {
				r.hit("dangling-constant", f.line, nil, 82, f.name+" copies "+g.class.name+"."+g.name+" once, when the class loads", "Changing "+g.name+" on the dashboard does nothing here, not even after a new INIT, only after the app restarts.")
				return false
			}
			return true
		})
	}
}

// a plain field one thread writes and the other reads
func (r *rules) shared(c *class) {
	//statistics: a torn count there hurts nobody
	if r.f.inDir("Utility/Hardware") || r.f.inDir("Utility/Monitoring") {
		return
	}
	for _, f := range c.fields {
		if f.mods.volatile || f.mods.final || f.t == nil || f.t.dims > 0 || !prims[f.t.name] {
			continue
		}
		on, off := "", ""
		side := func(ms []*method) (loop, thread *method) {
			for _, m := range ms {
				if m.mods.sync || r.locked(m, f) {
					return nil, nil
				}
				if m.off && !m.hot {
					thread = m
				} else if m.hot && !m.off {
					loop = m
				}
			}
			return
		}
		wl, wt := side(f.writers)
		rl, rt := side(f.readers)
		switch {
		case wl != nil && rt != nil:
			on, off = wl.id()+" writes it", rt.id()+" reads it"
		case wt != nil && rl != nil:
			on, off = rl.id()+" reads it", wt.id()+" writes it"
		default:
			continue
		}
		r.hit("shared-field", f.line, nil, 72, f.name+" is shared between threads and isn't volatile: "+on+" on the loop, "+off+" on a thread", "The other thread may never see the change (a stop flag that never stops it) and a double or long can be read half written.")
	}
}

func (r *rules) locked(m *method, f *field) bool {
	hit := false
	walk(m.body, func(n *node) bool {
		if n.k == kSync {
			walk(n.kids[1], func(k *node) bool {
				hit = hit || k.ref == any(f)
				return !hit
			})
		}
		return !hit
	})
	return hit
}

// "motor" or "wheel" when a speed's name says which side of the gears it is on
func gearSide(n *node) string {
	if n == nil || n.k != kName && n.k != kField && !(n.k == kCall && len(n.kids) == 1) {
		return ""
	}
	side, speed := "", false
	for _, w := range words(n.s) {
		switch w {
		case "motor", "wheel":
			if side != "" {
				return ""
			}
			side = w
		case "speed", "velocity", "rpm", "ticks", "rps":
			speed = true
		case "to", "per", "max", "min":
			return ""
		}
	}
	if !speed {
		return ""
	}
	return side
}

func (r *rules) gearClash(m *method, line int32, a, b *node, text string) {
	x, y := gearSide(a), gearSide(b)
	if x != "" && y != "" && x != y && isNumber(a) && isNumber(b) {
		r.hit("units", line, m, 82, short(text)+": a "+x+" speed and a "+y+" speed", "Motor and wheel differ by the belt ratio (1:2), so this is off by a factor of 2.")
	}
}

func isNumber(n *node) bool { return isFloatT(n.typ) || isIntT(n.typ) }

// what unit a private field without one in its name holds: what everything stored in it says
func (r *rules) fieldUnit(f *field) unit {
	if !f.mods.private || f.class.file != r.f || r.depth > 4 {
		return nil
	}
	var u unit
	r.depth++
	defer func() { r.depth-- }()
	for _, v := range f.values {
		if _, lit := litVal(v); lit || isNaNLit(v) || v.k == kField && strings.HasSuffix(v.s, "_INFINITY") {
			continue
		}
		w := r.unitOf(v)
		if w == nil || u != nil && !u.eq(w) {
			return nil
		}
		u = w
	}
	return u
}
