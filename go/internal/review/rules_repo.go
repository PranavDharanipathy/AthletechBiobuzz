package review

import (
	"regexp"
	"sort"
	"strings"
)

var j9Static = map[string]string{
	"List.of": "Arrays.asList", "Map.of": "a HashMap", "Set.of": "a HashSet", "Map.entry": "AbstractMap.SimpleEntry", "Map.ofEntries": "a HashMap", "List.copyOf": "new ArrayList", "Path.of": "Paths.get",
	"Files.readString": "Files.readAllBytes", "Files.writeString": "Files.write", "Objects.requireNonNullElse": "a ternary", "Objects.checkIndex": "an if", "Math.fma": "a * b + c", "Math.clamp": "MathUtil.clamp", "HexFormat.of": "String.format",
	"Optional.ofNullable": "", "Thread.onSpinWait": "a sleep", "Arrays.mismatch": "a loop", "Predicate.not": "a lambda", "Character.toString": "",
}
var j9String = map[string]bool{"isBlank": true, "strip": true, "repeat": true, "stripLeading": true, "stripTrailing": true, "lines": true, "formatted": true, "indent": true, "transform": true}
var j9List = map[string]bool{"getFirst": true, "getLast": true, "removeFirst": true, "removeLast": true, "addFirst": true, "addLast": true, "reversed": true}

// the Android build brings these along (r8's BackportedMethodList for API 24; String.join and ThreadLocal.withInitial too): against the rule, but they run
var patchedIn = map[string]bool{"List.of": true, "Map.of": true, "Set.of": true, "Map.entry": true, "Map.ofEntries": true, "List.copyOf": true, "Objects.requireNonNullElse": true, "Objects.checkIndex": true,
	"String.isBlank": true, "String.strip": true, "String.repeat": true, "String.stripLeading": true, "String.stripTrailing": true, "Optional.isEmpty": true, "Optional.orElseThrow": true}

func (r *rules) api(m *method, n *node) {
	recv, args := n.kids[0], n.kids[1:]
	if recv == nil {
		return
	}
	bad := func(what, use string) {
		s := "Every Java file here is Java 8 (AGENTS.md)"
		if use != "" {
			s += "; use " + use
		}
		if !patchedIn[what] {
			s += ". On the hub it is a NoSuchMethodError the first time it runs"
		}
		r.hit("java9", n.line, m, 95, what+" came after Java 8", s+".")
	}
	if recv.typ == nil && recv.ref == nil {
		if use, ok := j9Static[recv.s+"."+n.s]; ok && use != "" {
			bad(recv.s+"."+n.s, use)
		}
		return
	}
	switch r.typeName(recv) {
	case "String":
		if j9String[n.s] {
			bad("String."+n.s, "")
		}
	case "List", "ArrayList":
		if j9List[n.s] {
			bad("List."+n.s, "get(0) / get(size() - 1)")
		}
	case "Optional":
		if n.s == "isEmpty" || n.s == "orElseThrow" && len(args) == 0 {
			bad("Optional."+n.s, "isPresent / get")
		}
	case "InputStream", "FileInputStream":
		if n.s == "readAllBytes" || n.s == "readNBytes" || n.s == "transferTo" {
			bad(r.typeName(recv)+"."+n.s, "a read loop")
		}
	}
	if n.s == "toList" && len(args) == 0 && strings.Contains(r.text(recv), "tream(") {
		bad("Stream.toList", "collect(Collectors.toList())")
	}
}

func (r *rules) imports() {
	f := r.f
	names := make([]string, 0, len(f.impLine))
	for n := range f.impLine {
		names = append(names, n)
	}
	sort.Strings(names)
	used := map[string]int{}
	past := false
	for _, t := range f.toks {
		if t.k == tKey && (t.s == "class" || t.s == "interface" || t.s == "enum") {
			past = true
		}
		if t.k == tIdent {
			used[t.s]++
		}
	}
	if !past {
		return
	}
	for _, n := range names {
		full := f.imports[n]
		if full == "" {
			full = f.statics[n] + "." + n
		}
		if strings.HasPrefix(full, "java.nio.file.") || strings.HasPrefix(full, "java.time.") || full == "java.util.Base64" {
			r.hit("android-api", f.impLine[n], nil, 85, full+" needs Android 8", "The Control Hub runs Android 7 and nothing desugars it: NoClassDefFoundError the first time the class loads.")
		}
		if used[n] == 1 {
			r.hit("unused", f.impLine[n], nil, 95, "import "+full+" is never used", "Left over from a change; it hides what the class depends on.")
		}
	}
}

var monitored = map[string]bool{"DcMotor": true, "DcMotorEx": true, "Servo": true, "CRServo": true, "IMU": true, "AnalogInput": true, "DigitalChannel": true, "TouchSensor": true, "DistanceSensor": true, "ColorSensor": true}
var mapField = map[string]string{"dcMotor": "DcMotor", "servo": "Servo", "crservo": "CRServo", "analogInput": "AnalogInput", "digitalChannel": "DigitalChannel"}

func (r *rules) rawHardware(m *method, n *node) {
	if n.s != "get" || n.kids[0] == nil || r.f.inDir("Utility/Hardware") || r.f.inDir("Testing") {
		return
	}
	recv := n.kids[0]
	typ := ""
	if len(n.kids) == 3 && n.kids[1].k == kClassLit && strings.HasSuffix(strings.ToLower(recv.s), "hardwaremap") {
		typ = n.kids[1].kids[0].s
	} else if recv.k == kField && mapField[recv.s] != "" && strings.HasSuffix(strings.ToLower(recv.kids[0].s), "hardwaremap") {
		typ = mapField[recv.s]
	}
	if !monitored[typ] {
		return
	}
	for p := r.par[n]; p != nil; p = r.par[p] {
		if p.k == kNew && strings.HasPrefix(p.t.name, "Monitored") {
			return
		}
	}
	r.hit("raw-hardware", n.line, m, 75, r.text(n)+" skips Monitored"+typ, "The device is missing from HardwareMonitor and the temporal log, so its reads, writes and current can't be looked at after a match.")
}

func (r *rules) class(c *class) {
	r.config(c)
	r.unusedMembers(c)
	r.statics(c)
	r.supers(c)
	r.hubReset(c)
	r.dangling(c)
	r.shared(c)
	r.opModeLoop(c)
	for _, m := range c.methods {
		if m.body != nil {
			r.nanPass(m)
			r.leaks(m)
			r.halfPair(c)
		}
	}
	r.unread(c)
	r.commands(c)
	r.telemetryFull(c)
	r.deadParams(c)
}

func (r *rules) config(c *class) {
	if !c.has("Config") {
		return
	}
	for _, f := range c.fields {
		if f.t == nil || f.t.dims > 0 || !prims[f.t.name] {
			continue
		}
		if f.mods.public && f.mods.static && f.mods.final {
			r.hit("config-final", f.line, nil, 80, f.name+" is final in a @Config class", "The dashboard doesn't show it, so changing it live isn't possible.")
		} else if f.mods.public && !f.mods.static && !f.mods.final && f.init != nil && f.init.k == kLit && strings.ToUpper(f.name) == f.name {
			r.hit("config-final", f.line, nil, 80, f.name+" isn't static in a @Config class", "The dashboard only shows public static fields: it never appears.")
		}
	}
}

func (r *rules) words(name string) int {
	n := 0
	for i := range r.f.toks {
		if t := &r.f.toks[i]; t.k == tIdent && t.s == name {
			n++
		}
	}
	return n
}

func (r *rules) unusedMembers(c *class) {
	if c.anon {
		return
	}
	for _, m := range c.methods {
		if m.mods.private && m.name != "<init>" && m.uses == 0 && r.words(m.name) == 1 {
			r.hit("unused", m.line, m, 95, "private "+m.name+"() is never called", "Dead code, or the call that should be there is missing.")
		}
	}
	for _, f := range c.fields {
		if !f.mods.private || f.name == "serialVersionUID" {
			continue
		}
		if f.mods.static && f.mods.final && strings.ToUpper(f.name) == f.name && sameLine(c, f) > 2 {
			continue //a list of codes
		}
		if f.reads == 0 && f.writes == 0 && r.words(f.name) == 1 {
			r.hit("unused", f.line, nil, 95, "private "+f.name+" is never used", "Dead code, or the line that should use it is missing.")
		} else if f.reads == 0 && f.writes > 0 && r.words(f.name) == int(f.writes)+1 {
			r.hit("unused", f.line, nil, 90, "private "+f.name+" is set but never read", "Whoever set it expected something to look at it.")
		}
	}
	for _, m := range c.methods {
		if m.body == nil {
			continue
		}
		walk(m.body, func(n *node) bool {
			if n.k == kLocal {
				for _, v := range n.kids {
					cnt := 0
					for i := v.a; i < m.body.b; i++ {
						if t := &r.f.toks[i]; t.k == tIdent && t.s == v.s {
							cnt++
						}
					}
					if cnt == 1 {
						r.hit("unused", v.line, m, 92, "local "+v.s+" is never used", "Dead code, or the next line uses the wrong variable.")
					}
				}
			}
			return true
		})
	}
}

func sameLine(c *class, f *field) (n int) {
	for _, g := range c.fields {
		if g.line == f.line {
			n++
		}
	}
	return
}

var startName = regexp.MustCompile(`(?i)^(<init>|\{\}|init|start|begin|open|reset|clear|take|create|build|stop|close|finish|run|main|use|set|switch|select|load|fresh|install)`)

func (r *rules) statics(c *class) {
	if r.f.inDir("Constants") || c.has("Config") || c.kind == "enum" && c.outer != nil {
		return
	}
	for _, f := range c.fields {
		if !f.mods.static || f.mods.final || f.writes == 0 {
			continue
		}
		if f.mods.public && strings.ToUpper(f.name) == f.name || f.t.dims > 0 || clockName(f.name) || f.compound+f.steps >= f.writes {
			continue
		}
		reset := false
		hot := ""
		for _, w := range f.writers {
			if startName.MatchString(w.name) || strings.HasPrefix(w.name, "<field") {
				reset = true
			}
			if w.hot {
				hot = w.id()
			}
			//kept with the time it was set: an old one can be told apart
			for _, g := range c.fields {
				if g != f && g.mods.static && clockName(g.name) {
					for _, o := range g.writers {
						reset = reset || o == w
					}
				}
			}
		}
		if !reset && hot != "" {
			r.hit("static-state", f.line, nil, 70, f.name+" is static, set while running ("+hot+") and never reset", "The RC app keeps statics between OpModes: the next one starts with the last one's value.")
		}
	}
}

func clockName(s string) bool {
	w := words(s)
	switch w[len(w)-1] {
	case "at", "ns", "time", "nanos", "ms", "seconds", "since", "until", "check", "cycle":
		return true
	}
	return false
}

// an override of ours that drops the base class's body
func (r *rules) supers(c *class) {
	if c.super == nil || !r.p.isOpMode(c) {
		return
	}
	for _, m := range c.methods {
		if m.body == nil || m.mods.static || m.name == "<init>" {
			continue
		}
		switch m.name {
		case "init", "init_loop", "start", "loop", "stop", "periodic":
		default:
			continue
		}
		for _, b := range r.p.findMethods(c.super, m.name) {
			if b.class.kind == "interface" || b.body == nil || len(b.body.kids) == 0 || len(b.params) != len(m.params) {
				continue
			}
			calls := false
			walk(m.body, func(n *node) bool {
				if n.k == kCall && n.kids[0] != nil && n.kids[0].k == kSuper && n.s == m.name {
					calls = true
				}
				return !calls
			})
			if !calls {
				r.hit("missing-super", m.line, m, 85, m.name+"() overrides "+b.class.name+"'s and never calls it", "What "+b.class.name+"."+m.name+" does (line "+itoa(int(b.line))+" there) doesn't happen in this class.")
			}
			break
		}
	}
}

// if (state == this.state) return; ...setPosition(): after a hub reset the servo stays limp
func (r *rules) hubReset(c *class) {
	for _, m := range c.methods {
		if m.body == nil || len(m.body.kids) == 0 || r.f.inDir("Testing") {
			continue
		}
		g := m.body.kids[0]
		if g.k != kIf || !leaves(g.kids[1]) || g.kids[0].k != kBinary && g.kids[0].k != kCall {
			continue
		}
		same := false
		walk(g.kids[0], func(n *node) bool {
			if n.k == kBinary && n.op == "==" && len(m.params) > 0 {
				a, b := n.kids[0], n.kids[1]
				if b.ref == any(m.params[0]) && a.field() != nil || a.ref == any(m.params[0]) && b.field() != nil {
					same = true
				}
			}
			return true
		})
		if !same || strings.Contains(r.text(g.kids[0]), "HubRecovery") || strings.Contains(r.text(g.kids[0]), "eset") {
			continue
		}
		var w *node
		walk(m.body, func(n *node) bool {
			if n.k == kCall && w == nil && (n.s == "setPosition" || n.s == "setPower") {
				w = n
			}
			return w == nil
		})
		if w != nil {
			r.hit("hub-reset", g.line, m, 82, m.name+" skips the write when nothing changed, and never after a hub reset", "A brownout resets the hub and it drops every output; "+r.text(w)+" isn't sent again until the state changes, so the mechanism stays limp. Compare HubRecovery.count too, as Blocker does.")
		}
	}
}

func (r *rules) opModeLoop(c *class) {
	if !r.p.isOpMode(c) || c.mods.abstract {
		return
	}
	var loop *method
	for _, m := range r.p.findMethods(c, "loop") {
		if m.body != nil && len(m.params) == 0 {
			loop = m
			break
		}
	}
	if loop == nil {
		return
	}
	reach := r.p.reach(loop)
	pads, info, caches, refresh := false, false, false, false
	for m := range reach {
		walk(m.body, func(n *node) bool {
			info = info || n.k == kCall && n.s == "getInformation"
			return !info
		})
		if m.class.name == "HardwareMonitor" && m.name == "update" || m.class.name == "HubReads" {
			refresh = true
		}
	}
	for k, n := c, 0; k != nil && n < 9; k, n = k.super, n+1 {
		for _, m := range k.methods {
			walk(m.body, func(n *node) bool {
				if n.k == kNew && n.t.name == "BetterGamepad" {
					pads = true
				}
				if n.k == kCall && n.s == "setBulkCachingMode" {
					caches = true
				}
				return true
			})
		}
	}
	if pads && !info {
		r.hit("missing-update", loop.line, loop, 85, c.name+" makes a BetterGamepad and its loop never calls getInformation()", "Every JustBeenPressed and stick value stays what it was at INIT.")
	} else {
		r.neverUpdated(c, loop, reach)
	}
	if caches && !refresh {
		text := r.p.fileText(loop)
		if !strings.Contains(text, "clearBulkCache") {
			r.hit("missing-update", loop.line, loop, 88, c.name+" uses MANUAL bulk caching and its loop never clears it", "Every encoder reads its first value forever: controllers push at full power.")
		}
	}
}

func (x *index) fileText(m *method) string { return m.class.file.src }

func (x *index) reach(m *method) map[*method]bool {
	seen := map[*method]bool{m: true}
	q := []*method{m}
	for len(q) > 0 {
		c := q[0]
		q = q[1:]
		for _, s := range c.calls {
			if !seen[s.to] {
				seen[s.to] = true
				q = append(q, s.to)
			}
		}
		for _, l := range x.children(c) {
			if !seen[l] {
				seen[l] = true
				q = append(q, l)
			}
		}
	}
	return seen
}

// a gate that says yes to NaN: if (x > limit) return false; return true;
func (r *rules) nanPass(m *method) {
	if !isBoolT(m.ret) || !gateName.MatchString(m.name) {
		return
	}
	var bad *node
	body := m.body.kids
	if len(body) < 2 {
		return
	}
	last := body[len(body)-1]
	if last.k != kReturn || last.kids[0] == nil || last.kids[0].k != kLit || last.kids[0].s != "true" {
		return
	}
	walk(m.body, func(n *node) bool {
		if n.k != kIf || !leaves(n.kids[1]) || !strings.Contains(r.text(n.kids[1]), "return false") {
			return true
		}
		walk(n.kids[0], func(k *node) bool {
			if k.k == kBinary && (k.op == ">" || k.op == "<" || k.op == ">=" || k.op == "<=") {
				for _, s := range k.kids {
					walk(s, func(v *node) bool {
						if f := v.field(); f != nil && f.nan && bad == nil && !r.nanChecked(m, f) {
							bad = v
						}
						return true
					})
				}
			}
			return true
		})
		return true
	})
	if bad != nil {
		r.hit("nan-pass", bad.line, m, 80, bad.s+" can be NaN and "+m.name+" then says true", "NaN > limit is false, so the check meant to stop it lets it through.")
	}
}

func (r *rules) nanChecked(m *method, f *field) bool {
	ok := false
	walk(m.body, func(n *node) bool {
		if n.k == kBinary && (n.op == "!=" || n.op == "==") && n.kids[0].ref == any(f) && n.kids[1].ref == any(f) {
			ok = true
		}
		if n.k == kCall && (n.s == "isNaN" || n.s == "isFinite") && len(n.kids) > 1 && n.kids[1].ref == any(f) {
			ok = true
		}
		return !ok
	})
	return ok
}

var closers = regexp.MustCompile(`^(File|Buffered|Data|Object|Print|GZIP)?(Output|Input)?(Stream|Writer|Reader)(Writer|Reader)?$|^FileOutputStream$|^FileInputStream$|^FileWriter$|^FileReader$|^RandomAccessFile$|^(Server)?Socket$`)

func (r *rules) leaks(m *method) {
	walk(m.body, func(n *node) bool {
		if n.k != kLocal || len(n.kids) != 1 {
			return true
		}
		v := n.kids[0]
		i := v.kids[0]
		if i == nil || i.k != kNew || !closers.MatchString(i.t.name) || r.par[n] != nil && r.par[n].k == kList {
			return true
		}
		closed, fin, escapes := false, false, false
		walk(m.body, func(k *node) bool {
			if k.k == kCall && k.kids[0] != nil && k.kids[0].ref == any(v) && k.s == "close" {
				closed = true
				for p := r.par[k]; p != nil; p = r.par[p] {
					if p.op == "finally" || p.k == kCatch {
						fin = true
					}
				}
			}
			if k.k == kName && k.ref == any(v) {
				if p := r.par[k]; p != nil && (p.k == kReturn || p.k == kAssign && p.kids[1] == k || p.k == kNew || p.k == kCall && p.kids[0] != k) {
					escapes = true
				}
			}
			return true
		})
		if !closed && !escapes {
			r.hit("leak", n.line, m, 85, v.s+" ("+i.t.name+") is never closed", "What was buffered may never reach the SD card, and each run leaves a file handle open.")
		} else if closed && !fin && !escapes {
			r.hit("leak", n.line, m, 60, v.s+" stays open if something throws before close()", "Each failure leaves a file handle open and the file half written; try (...) closes it.")
		}
		return true
	})
}

var gateName = regexp.MustCompile(`^(is|can|should|will|has|ready|allow|may|within|near|on[A-Z]|at[A-Z]|valid|ok|safe|good|shot|gate|open)`)

var pairWords = [][2]string{{"left", "right"}, {"Left", "Right"}, {"front", "back"}, {"Front", "Back"}, {"LEFT", "RIGHT"}, {"FRONT", "BACK"}, {"Red", "Blue"}, {"RED", "BLUE"}, {"red", "blue"}, {"min", "max"}, {"Min", "Max"}, {"MIN", "MAX"}, {"lower", "upper"}, {"open", "close"}, {"below", "above"}, {"Below", "Above"}, {"BELOW", "ABOVE"}}

func (r *rules) halfPair(c *class) {
	if c.outer != nil || r.f.inDir("Constants") || r.f.inDir("Utility") {
		return
	}
	dc := r.p.simple["DeviceConstants"]
	if len(dc) == 0 || r.done("halfPair"+c.name) {
		return
	}
	used := map[string]int32{}
	for i := range r.f.toks {
		if t := &r.f.toks[i]; t.k == tIdent && dc[0].fieldIdx[t.s] != nil {
			if used[t.s] == 0 {
				used[t.s] = t.line
			}
		}
	}
	names := make([]string, 0, len(used))
	for n := range used {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		o := partner(n, dc[0])
		if o != "" && used[o] == 0 {
			r.hit("half-pair", used[n], nil, 80, "uses "+n+" but never "+o, "The two sit on one mechanism: the other one is dragged along (or fights at its last power).")
		}
	}
}

func partner(n string, dc *class) string {
	for _, w := range [][2]string{{"left", "right"}, {"Left", "Right"}} {
		for i := range 2 {
			if strings.Contains(n, w[i]) {
				o := strings.Replace(n, w[i], w[1-i], 1)
				if dc.fieldIdx[o] != nil {
					return o
				}
			}
		}
	}
	for _, pair := range [][2]string{{"MotorDeviceName", "Motor2DeviceName"}, {"ServoDeviceName", "Servo2DeviceName"}} {
		for i := range 2 {
			if strings.HasSuffix(n, pair[i]) {
				if o := strings.TrimSuffix(n, pair[i]) + pair[1-i]; dc.fieldIdx[o] != nil {
					return o
				}
			}
		}
	}
	return ""
}

func (r *rules) done(k string) bool {
	if r.once == nil {
		r.once = map[string]bool{}
	}
	d := r.once[k]
	r.once[k] = true
	return d
}

// M10: RobotRecording.intakeMotor(r, x) with nothing calling x.update()
func (r *rules) unread(c *class) {
	for _, m := range c.methods {
		walk(m.body, func(n *node) bool {
			if n.k != kCall || n.s != "intakeMotor" || n.kids[0] == nil || n.kids[0].s != "RobotRecording" || len(n.kids) != 3 {
				return true
			}
			v := r.text(n.kids[2])
			if strings.Contains(r.f.comments[n.line], "read by:") || strings.HasSuffix(v, ".motor") || strings.Contains(r.f.src, v+".update()") || strings.Contains(r.f.src, "new Intake("+v) {
				return true
			}
			r.hit("unread-sensor", n.line, m, 95, "records "+v+" but never calls "+v+".update(), its only encoder read", "The log shows 0 for the whole run and a working encoder looks dead (MISTAKES M10).")
			return true
		})
	}
}

// setDone(() -> sensor) with no clock in it
func (r *rules) commands(c *class) {
	if !r.f.inDir("Autonomous") && !r.f.inDir("Systems/AthletechRobot") {
		return
	}
	for _, m := range c.methods {
		walk(m.body, func(n *node) bool {
			if n.k != kCall || n.s != "setDone" && n.s != "waitUntil" || len(n.kids) != 2 || n.kids[1].k != kLambda {
				return true
			}
			l := n.kids[1]
			t := r.text(l)
			//the whole builder chain and what the test reads: a time anywhere counts
			chain := n
			for r.par[chain] != nil && (r.par[chain].k == kCall || r.par[chain].k == kReturn) {
				chain = r.par[chain]
			}
			ct := r.text(chain)
			sensor := false
			walk(l, func(k *node) bool {
				if k.k == kCall && (strings.HasPrefix(k.s, "is") || strings.HasPrefix(k.s, "at") || strings.HasPrefix(k.s, "get")) {
					sensor = true
				}
				return true
			})
			for _, w := range []string{"seconds", "Seconds", "timeout", "Timeout", "now", "elapsed"} {
				if strings.Contains(t, w) || strings.Contains(ct, w) {
					return true
				}
			}
			if sensor {
				r.hit("no-timeout", n.line, m, 70, "done only when "+short(t[strings.Index(t, "->")+2:]), "A dead sensor or a stalled mechanism holds the auto here until its time runs out: no PARK.")
			}
			return true
		})
	}
}

// things that need all the files
func (r *rules) whole() {
	type use struct {
		c    *class
		line int32
	}
	names := map[string]use{}
	for _, c := range r.p.classes {
		if c.has("Disabled") {
			continue
		}
		for _, a := range c.annos {
			if a.name != "TeleOp" && a.name != "Autonomous" && a.name != "NextAutonomous" && a.name != "NextTeleOp" {
				continue
			}
			name := c.name
			for _, k := range a.args {
				if k.k == kAssign && k.kids[0].s == "name" && k.kids[1].k == kLit {
					name = strings.Trim(k.kids[1].s, `"`)
				}
			}
			if o, dup := names[name]; dup {
				r.f = c.file
				r.hit("opmode-name", c.line, nil, 95, c.name+" and "+o.c.name+" are both called \""+name+"\"", "The Driver Station shows one of them, and which one isn't up to you.")
			}
			names[name] = use{c, c.line}
		}
	}
	r.redBlue()
}
