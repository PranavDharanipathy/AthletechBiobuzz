package review

import (
	"sort"
	"strings"
)

type rules struct {
	p        *program
	f        *file
	out      []Finding
	depth    int
	assigned map[any]bool //locals written after their declaration
	conds    map[*method]map[any]bool
	par      map[*node]*node
	once     map[string]bool
}

type ruleInfo struct{ severity, what string }

var ruleList = map[string]ruleInfo{
	"syntax":            {"important", "doesn't parse"},
	"stale-call":        {"important", "calls something of ours that isn't there any more"},
	"java9":             {"important", "Java 9+ syntax or API (the robot is Java 8)"},
	"android-api":       {"important", "class or method Android 7 on the hub doesn't have"},
	"hot-alloc":         {"nit", "garbage every loop"},
	"hot-thread":        {"important", "starts a thread every loop, or a thread pool"},
	"thread-setup":      {"nit", "background thread not daemon / not low priority"},
	"off-thread-hw":     {"important", "hardware call from another thread"},
	"raw-hardware":      {"nit", "device taken without its Monitored wrapper"},
	"loop-sleep":        {"important", "sleep in code that runs every loop"},
	"busy-wait":         {"important", "waits by spinning"},
	"unbounded-wait":    {"important", "wait loop that Stop can't end"},
	"dt-guard":          {"important", "divides by a time step that can be 0"},
	"dt-spike":          {"nit", "a stalled loop's whole dt goes into an integral"},
	"fixed-rate":        {"nit", "filter or timer that assumes a loop rate"},
	"div-zero":          {"important", "divisor that can be 0"},
	"nan-literal":       {"important", "compares with NaN"},
	"nan-pass":          {"important", "a value that can be NaN goes through a comparison"},
	"int-div":           {"important", "integer division used as a real number"},
	"units":             {"important", "two different units added, compared or passed"},
	"angle-wrap":        {"important", "angle difference never wrapped"},
	"no-clamp":          {"nit", "unchecked sum sent to an actuator"},
	"slow-read":         {"nit", "slow hub read every loop"},
	"double-update":     {"important", "updated twice in one loop"},
	"missing-update":    {"important", "loop never refreshes what it reads"},
	"static-state":      {"important", "static state carried into the next OpMode"},
	"swallow":           {"nit", "exception thrown away"},
	"exact-equal":       {"important", "== on measured numbers"},
	"magic-number":      {"nit", "hardware number outside Constants"},
	"config-final":      {"nit", "@Config field the dashboard can't change"},
	"unused":            {"nit", "never used"},
	"same-operands":     {"important", "both sides are the same"},
	"same-branches":     {"important", "both branches do the same"},
	"dead-condition":    {"important", "condition already tested above"},
	"clamp-args":        {"important", "clamp bounds the wrong way round"},
	"empty-if":          {"important", "if with an empty body"},
	"string-equal":      {"important", "== on objects"},
	"fallthrough":       {"important", "case falls into the next one"},
	"negative-index":    {"important", "index can go negative"},
	"copy-paste":        {"important", "copied line changed in all places but one"},
	"red-blue":          {"important", "Red and Blue versions differ"},
	"half-pair":         {"important", "drives one device of a pair"},
	"hub-reset":         {"important", "command not resent after a hub reset"},
	"missing-super":     {"important", "override drops what the base class does"},
	"null-unbox":        {"important", "unboxes a value that can be null"},
	"leak":              {"nit", "file or stream not closed when something throws"},
	"opmode-name":       {"important", "two OpModes with one name"},
	"no-timeout":        {"important", "command that waits on the robot with no time limit"},
	"pinpoint-write":    {"important", "writes the Pinpoint's pose (M15)"},
	"unread-sensor":     {"important", "recorded but never read (M10)"},
	"constant-undoc":    {"nit", "robot constant changed, no doc says why"},
	"not-recorded":      {"nit", "new state the recorder doesn't log"},
	"dangling-constant": {"important", "dashboard constant copied once at class load"},
	"update-order":      {"important", "drive updated before the pose"},
	"double-read":       {"nit", "slow device read twice in one loop"},
	"overwritten":       {"important", "set twice in a row, the first value is lost"},
	"past-end":          {"important", "index past the end of the array"},
	"dead-limit":        {"important", "limit or timeout parameter that does nothing"},
	"telemetry-full":    {"important", "adds telemetry every loop with auto clear off"},
	"toggle-held":       {"important", "toggles every loop while a button is held"},
	"shared-field":      {"important", "plain field shared between two threads"},
}

func (r *rules) hit(rule string, line int32, m *method, confidence int, claim, scenario string) {
	info, ok := ruleList[rule]
	if !ok {
		panic("no rule " + rule)
	}
	c := r.f.comments[line]
	if strings.Contains(c, "review ok") {
		return
	}
	if (rule == "exact-equal" || rule == "div-zero") && strings.Contains(c, "exact ok") {
		return
	}
	code := ""
	if int(line) <= len(r.f.lines) && line > 0 {
		code = strings.TrimSpace(r.f.lines[line-1])
	}
	f := Finding{File: r.f.path, Line: int(line), Rule: rule, Claim: claim, Scenario: scenario, Severity: info.severity, Confidence: confidence, Code: code}
	if m != nil {
		f.Method = m.id()
	}
	r.out = append(r.out, f)
}

func check(p *program) []Finding {
	outs := make([][]Finding, len(p.files)+1)
	each(len(p.files)+1, func(i int) {
		r := &rules{p: p, assigned: map[any]bool{}, conds: map[*method]map[any]bool{}, par: map[*node]*node{}}
		if i == len(p.files) {
			r.whole()
			outs[i] = r.out
			return
		}
		r.f = p.files[i]
		r.file()
		outs[i] = r.out
	})
	var all []Finding
	for _, o := range outs {
		all = append(all, o...)
	}
	finish(all)
	return dedup(all)
}

func finish(fs []Finding) {
	sort.SliceStable(fs, func(a, b int) bool {
		if fs[a].File != fs[b].File {
			return fs[a].File < fs[b].File
		}
		if fs[a].Line != fs[b].Line {
			return fs[a].Line < fs[b].Line
		}
		if fs[a].Rule != fs[b].Rule {
			return fs[a].Rule < fs[b].Rule
		}
		return fs[a].Claim < fs[b].Claim
	})
	//the same line text in the same method counts up, so moving code around doesn't make a finding new
	seen := map[string]int{}
	for i := range fs {
		f := &fs[i]
		k := f.Rule + "|" + f.File + "|" + f.Method + "|" + strings.Join(strings.Fields(f.Code), " ")
		seen[k]++
		f.key = k + "|" + itoa(seen[k])
	}
}

func dedup(fs []Finding) []Finding {
	out := fs[:0]
	last := ""
	for _, f := range fs {
		k := f.File + "|" + itoa(f.Line) + "|" + f.Rule + "|" + f.Claim
		if k == last {
			continue
		}
		last = k
		out = append(out, f)
	}
	return out
}

func (r *rules) file() {
	f := r.f
	for _, e := range f.errs {
		r.hit("syntax", e.line, nil, 100, "Doesn't parse: "+e.msg, "The build stops here.")
	}
	for _, e := range f.java9 {
		r.hit("java9", e.line, nil, 100, e.msg+" needs a newer Java than 8", "TeamCode compiles at Java 8: the build stops here.")
	}
	if !r.p.broken {
		for _, m := range r.p.missing {
			if m.m.class.file == f {
				r.hit("stale-call", m.n.line, m.m, 95, m.what, "The signature changed and this caller didn't: the build stops here.")
			}
		}
	}
	if !strings.HasPrefix(f.path, srcRoot) {
		return
	}
	r.imports()
	for _, m := range r.p.methods {
		if m.class.file == f && r.p.parent[m] == nil && m.body != nil {
			r.parents(m.body)
			walk(m.body, func(n *node) bool {
				if n.isAssign() {
					if t := n.kids[0].target(); t != nil {
						r.assigned[t] = true
					}
				}
				return true
			})
		}
	}
	var in func(c *class)
	in = func(c *class) {
		r.class(c)
		for _, i := range c.inner {
			in(i)
		}
	}
	for _, c := range f.classes {
		in(c)
	}
	for _, m := range r.p.methods {
		if m.class.file == f && m.body != nil {
			r.method(m)
		}
	}
	r.pairs()
}

func (r *rules) parents(n *node) {
	for _, k := range n.kids {
		if k != nil {
			r.par[k] = n
			r.parents(k)
		}
	}
}

func (r *rules) text(n *node) string { return r.f.text(n) }

// the outermost method a lambda sits in
func (r *rules) owner(m *method) *method {
	for r.p.parent[m] != nil {
		m = r.p.parent[m]
	}
	return m
}

// variables some condition in the method looks at (or that a clamp / max / min touches)
func (r *rules) tested(m *method) map[any]bool {
	m = r.owner(m)
	if c := r.conds[m]; c != nil {
		return c
	}
	c := map[any]bool{}
	r.conds[m] = c
	add := func(n *node) {
		walk(n, func(k *node) bool {
			if (k.k == kName || k.k == kField || k.k == kCall) && k.ref != nil {
				c[k.ref] = true
			}
			if k.k == kCall && k.kids[0] != nil && k.kids[0].ref != nil {
				c[k.kids[0].ref] = true
			}
			return true
		})
	}
	walk(m.body, func(n *node) bool {
		switch n.k {
		case kIf, kWhile, kDo, kCond:
			add(n.kids[0])
		case kFor:
			add(n.kids[1])
		case kBinary:
			switch n.op {
			case "<", ">", "<=", ">=", "==", "!=", "&&", "||":
				add(n)
			}
		case kCall:
			if n.s == "max" || n.s == "min" || n.s == "clamp" || n.s == "clip" || strings.HasPrefix(n.s, "isFinite") || n.s == "isNaN" {
				for _, a := range n.kids[1:] {
					add(a)
				}
			}
		}
		return true
	})
	return c
}

func (r *rules) isTested(m *method, n *node) bool {
	c := r.tested(m)
	hit := false
	walk(n, func(k *node) bool {
		if k.ref != nil && c[k.ref] {
			if _, isClass := k.ref.(*class); !isClass {
				hit = true
			}
		}
		return !hit
	})
	return hit
}

// where a local's value came from
func (n *node) origin() *node {
	if v, ok := n.ref.(*node); ok && v.op == "" {
		return v.kids[0]
	}
	return nil
}

func isConst(f *field) bool {
	return strings.Contains(f.class.file.path, "/Constants/")
}

func (r *rules) typeName(n *node) string {
	if n == nil || n.typ == nil || n.typ.dims > 0 {
		return ""
	}
	return n.typ.name
}

var hwRead = map[string]bool{"getCurrentPosition": true, "getVelocity": true, "getCurrent": true, "getVoltage": true, "getDistance": true, "getState": true, "isPressed": true, "isBusy": true, "getRobotYawPitchRollAngles": true, "getRobotAngularVelocity": true, "getLatestResult": true, "isOverCurrent": true, "getBulkData": true, "clearBulkCache": true, "red": true, "green": true, "blue": true, "getInputVoltage": true}
var hwWrite = map[string]bool{"setPower": true, "setPosition": true, "setVelocity": true, "setMode": true, "setTargetPosition": true, "setPwmEnable": true, "setPwmDisable": true, "setZeroPowerBehavior": true, "setPWM": true}
var hwTypes = map[string]bool{}

func init() {
	for _, s := range strings.Fields(`DcMotor DcMotorEx DcMotorSimple Servo ServoImplEx CRServo CRServoImplEx IMU AnalogInput DigitalChannel VoltageSensor DistanceSensor ColorSensor NormalizedColorSensor TouchSensor GoBildaPinpointDriver Limelight3A LynxModule`) {
		hwTypes[s] = true
		hwTypes["Monitored"+s] = true
	}
}

func (r *rules) hwCall(n *node) (typ string, read, write bool) {
	if n.k != kCall || n.kids[0] == nil {
		return
	}
	t := r.typeName(n.kids[0])
	if !hwTypes[t] {
		return
	}
	return t, hwRead[n.s], hwWrite[n.s]
}
