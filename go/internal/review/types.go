package review

import "strings"

// what the SDK, Pedro and JDK methods we use return: "Type method:ret ..."
var libText = `
DcMotorSimple getPower:double getDirection:Direction
DcMotor getCurrentPosition:int getTargetPosition:int isBusy:boolean getPower:double getMode:RunMode getPortNumber:int
DcMotorEx getCurrentPosition:int getVelocity:double getCurrent:double isBusy:boolean getPower:double getTargetPosition:int isOverCurrent:boolean getMode:RunMode getPortNumber:int
Servo getPosition:double getPortNumber:int
CRServo getPower:double getPortNumber:int
AnalogInput getVoltage:double getMaxVoltage:double
DigitalChannel getState:boolean
TouchSensor isPressed:boolean getValue:double
VoltageSensor getVoltage:double
DistanceSensor getDistance:double
IMU getRobotYawPitchRollAngles:YawPitchRollAngles
ElapsedTime seconds:double milliseconds:double nanoseconds:long startTime:double time:double
Gamepad isRumbling:boolean atRest:boolean
Follower pose:Pose velocity:Velocity isBusy:boolean
Pose x:double y:double heading:double distance:double
String length:int charAt:char indexOf:int lastIndexOf:int isEmpty:boolean equals:boolean equalsIgnoreCase:boolean startsWith:boolean endsWith:boolean contains:boolean substring:String trim:String replace:String replaceAll:String toLowerCase:String toUpperCase:String split:String[] hashCode:int compareTo:int matches:boolean toCharArray:char[] getBytes:byte[] format:String valueOf:String join:String concat:String isBlank:boolean strip:String repeat:String
StringBuilder append:StringBuilder length:int toString:String charAt:char insert:StringBuilder
Math random:double sqrt:double sin:double cos:double tan:double asin:double acos:double atan:double atan2:double hypot:double exp:double expm1:double log:double log10:double log1p:double pow:double ceil:double floor:double rint:double toDegrees:double toRadians:double signum:double cbrt:double copySign:double ulp:double
System nanoTime:long currentTimeMillis:long identityHashCode:int getProperty:String
SystemClock elapsedRealtime:long uptimeMillis:long elapsedRealtimeNanos:long
Double parseDouble:double isNaN:boolean isInfinite:boolean isFinite:boolean compare:int doubleToLongBits:long doubleValue:double intValue:int valueOf:Double toString:String
Float parseFloat:float isNaN:boolean floatValue:float compare:int
Integer parseInt:int compare:int intValue:int valueOf:Integer toString:String bitCount:int
Long parseLong:long compare:int longValue:long toString:String
Boolean parseBoolean:boolean booleanValue:boolean
Range clip:double scale:double
List size:int isEmpty:boolean contains:boolean indexOf:int
ArrayList size:int isEmpty:boolean contains:boolean indexOf:int
Map size:int isEmpty:boolean containsKey:boolean
HashMap size:int isEmpty:boolean containsKey:boolean
LinkedHashMap size:int isEmpty:boolean containsKey:boolean
Set size:int isEmpty:boolean contains:boolean
ByteBuffer position:int remaining:int limit:int getInt:int getDouble:double getFloat:float getLong:long
File exists:boolean isDirectory:boolean isFile:boolean length:long lastModified:long getName:String getPath:String mkdirs:boolean delete:boolean getParentFile:File listFiles:File[]
DoubleSupplier getAsDouble:double
BooleanSupplier getAsBoolean:boolean
IntSupplier getAsInt:int
LongSupplier getAsLong:long
GoBildaPinpointDriver getPosX:double getPosY:double getHeading:double getVelX:double getVelY:double getHeadingVelocity:double getEncoderX:int getEncoderY:int getLoopTime:int getFrequency:double
AtomicBoolean get:boolean getAndSet:boolean compareAndSet:boolean
AtomicLong get:long incrementAndGet:long
AtomicInteger get:int incrementAndGet:int
Thread isAlive:boolean isInterrupted:boolean currentThread:Thread
`

var libRet = map[string]map[string]*typ{}

// fields of library types that are read as values
var libField = map[string]map[string]*typ{
	"Velocity": {"vx": tFloat64, "vy": tFloat64, "omega": tFloat64},
	"Gamepad":  {"left_stick_x": tFloat32, "left_stick_y": tFloat32, "right_stick_x": tFloat32, "right_stick_y": tFloat32, "left_trigger": tFloat32, "right_trigger": tFloat32},
}

func parseTyp(s string) *typ {
	t := &typ{}
	for strings.HasSuffix(s, "[]") {
		t.dims++
		s = s[:len(s)-2]
	}
	t.name, t.full = s, s
	return t
}

func init() {
	for _, l := range strings.Split(strings.TrimSpace(libText), "\n") {
		w := strings.Fields(l)
		m := map[string]*typ{}
		for _, p := range w[1:] {
			i := strings.IndexByte(p, ':')
			m[p[:i]] = parseTyp(p[i+1:])
		}
		libRet[w[0]] = m
	}
}

func unbox(t *typ) *typ {
	if t == nil || t.dims > 0 {
		return t
	}
	switch t.name {
	case "Double":
		return tFloat64
	case "Float":
		return tFloat32
	case "Integer":
		return tInt32
	case "Long":
		return tInt64
	case "Boolean":
		return tBool
	case "Character":
		return tCharT
	case "Short", "Byte":
		return tInt32
	}
	return t
}

func isBoxed(t *typ) bool { return t != nil && t.dims == 0 && unbox(t) != t }

func isFloatT(t *typ) bool {
	t = unbox(t)
	return t != nil && t.dims == 0 && (t.name == "double" || t.name == "float")
}

func isIntT(t *typ) bool {
	t = unbox(t)
	if t == nil || t.dims > 0 {
		return false
	}
	switch t.name {
	case "int", "long", "short", "byte", "char":
		return true
	}
	return false
}

func promote(a, b *typ) *typ {
	a, b = unbox(a), unbox(b)
	if a == nil || b == nil || a.dims > 0 || b.dims > 0 {
		return nil
	}
	for _, t := range []*typ{tFloat64, tFloat32, tInt64} {
		if a.name == t.name || b.name == t.name {
			return t
		}
	}
	if isIntT(a) && isIntT(b) {
		return tInt32
	}
	return nil
}

type missing struct {
	n    *node
	m    *method
	what string
}

type typer struct {
	x       *index
	c       *class
	m       *method
	vars    []*node
	missing []missing
}

func (x *index) typeClass(c *class) *typer {
	t := &typer{x: x, c: c}
	t.class(c)
	return t
}

func (t *typer) class(c *class) {
	oldC, oldM, mark := t.c, t.m, len(t.vars)
	t.c = c
	for _, f := range c.fields {
		if f.init != nil {
			t.m = &method{name: "<field>", class: c, line: f.line, end: f.line, mods: f.mods}
			t.expr(f.init, f.t)
		}
	}
	for _, m := range c.inits {
		t.m = m
		t.stmt(m.body)
	}
	for _, m := range c.methods {
		t.m = m
		mk := len(t.vars)
		t.vars = append(t.vars, m.params...)
		t.stmt(m.body)
		t.vars = t.vars[:mk]
	}
	for _, i := range c.inner {
		if !i.anon && !i.local {
			t.class(i)
		}
	}
	t.c, t.m, t.vars = oldC, oldM, t.vars[:mark]
}

func (t *typer) lookup(name string) *node {
	for i := len(t.vars) - 1; i >= 0; i-- {
		if t.vars[i].s == name {
			return t.vars[i]
		}
	}
	return nil
}

func (t *typer) stmts(ns []*node) {
	mark := len(t.vars)
	for _, n := range ns {
		t.stmt(n)
	}
	t.vars = t.vars[:mark]
}

func (t *typer) stmt(n *node) {
	if n == nil {
		return
	}
	switch n.k {
	case kBlock:
		t.stmts(n.kids)
	case kLocal:
		for _, v := range n.kids {
			vt := v.t
			it := t.expr(v.kids[0], vt)
			if vt != nil && vt.name == "var" {
				v.t = it
			}
			t.vars = append(t.vars, v)
		}
	case kFor, kForEach:
		mark := len(t.vars)
		if n.k == kFor {
			t.stmt(n.kids[0])
			t.expr(n.kids[1], nil)
			t.stmt(n.kids[2])
		} else {
			t.expr(n.kids[1], nil)
			t.vars = append(t.vars, n.kids[0])
		}
		t.stmt(n.kids[len(n.kids)-1])
		t.vars = t.vars[:mark]
	case kTry:
		mark := len(t.vars)
		for _, k := range n.kids {
			if k.k == kList {
				for _, r := range k.kids {
					t.stmt(r)
				}
			} else {
				t.stmt(k)
			}
		}
		t.vars = t.vars[:mark]
	case kCatch:
		mark := len(t.vars)
		t.vars = append(t.vars, n.kids[0])
		t.stmt(n.kids[1])
		t.vars = t.vars[:mark]
	case kSwitch:
		st := t.expr(n.kids[0], nil)
		mark := len(t.vars)
		for _, c := range n.kids[1:] {
			for i, k := range c.kids {
				if i == 0 {
					for _, l := range k.kids {
						if l.k == kName && st != nil {
							if ec := t.x.classOf(st, t.c); ec != nil {
								if f := ec.fieldIdx[l.s]; f != nil {
									l.ref, l.typ = f, st
									continue
								}
							}
						}
						t.expr(l, nil)
					}
				} else {
					t.stmt(k)
				}
			}
		}
		t.vars = t.vars[:mark]
	case kLocalClass:
		t.class(n.class)
	case kReturn:
		t.expr(n.kids[0], t.m.ret)
	case kIf, kWhile, kDo, kExpr, kThrow, kLabeled, kSync, kAssert, kList, kCase:
		for _, k := range n.kids {
			t.stmt(k)
		}
	default:
		t.expr(n, nil)
	}
}

func (t *typer) nameRef(n *node) {
	if v := t.lookup(n.s); v != nil {
		n.ref, n.typ = v, v.t
		return
	}
	for c, i := t.c, 0; c != nil && i < 20; c, i = c.outer, i+1 {
		if f := t.x.findField(c, n.s); f != nil {
			n.ref, n.typ = f, t.fieldType(f)
			return
		}
	}
	if full, ok := t.c.file.statics[n.s]; ok {
		if c := t.x.byFull(full); c != nil {
			if f := t.x.findField(c, n.s); f != nil {
				n.ref, n.typ = f, t.fieldType(f)
			}
		}
		return
	}
	for _, full := range t.c.file.starStat {
		if c := t.x.byFull(full); c != nil {
			if f := t.x.findField(c, n.s); f != nil {
				n.ref, n.typ = f, t.fieldType(f)
				return
			}
		}
	}
	if c := t.x.lookupClass(&typ{name: n.s, full: n.s}, t.c, t.c.file); c != nil {
		n.ref = c
	}
}

func (t *typer) fieldType(f *field) *typ {
	if f.t != nil && f.t.class == nil && f.t.dims == 0 && !prims[f.t.name] {
		if c := t.x.lookupClass(f.t, f.class, f.class.file); c != nil {
			ct := *f.t
			ct.class = c
			return &ct
		}
	}
	return f.t
}

func (x *index) byFull(full string) *class {
	for _, c := range x.simple[lastDot(full)] {
		if c.outer == nil && full == c.file.pkg+"."+c.name || c.outer != nil && strings.HasSuffix(full, "."+c.outer.name+"."+c.name) {
			return c
		}
	}
	return nil
}

func (t *typer) expr(n *node, want *typ) *typ {
	if n == nil {
		return nil
	}
	switch n.k {
	case kLit:
		switch n.op {
		case "int":
			n.typ = tInt32
		case "long":
			n.typ = tInt64
		case "float":
			n.typ = tFloat32
		case "double":
			n.typ = tFloat64
		case "char":
			n.typ = tCharT
		case "bool":
			n.typ = tBool
		case "null":
			n.typ = tNull
		default:
			n.typ = tStr
		}
	case kName:
		if n.t == nil {
			t.nameRef(n)
		}
	case kThis:
		c := t.c
		if n.s != "" {
			for o := t.c; o != nil; o = o.outer {
				if o.name == n.s {
					c = o
					break
				}
			}
		}
		n.typ = &typ{name: c.name, class: c}
		if c.anon && c.super == nil {
			n.typ = nil
		}
	case kSuper:
		if t.c.super != nil {
			n.typ = &typ{name: t.c.super.name, class: t.c.super}
		}
	case kField:
		t.field(n)
	case kCall:
		t.call(n)
	case kNew:
		for _, a := range n.kids {
			t.expr(a, nil)
		}
		n.typ = n.t
		c := t.x.classOf(n.t, t.c)
		if c != nil {
			ct := *n.t
			ct.class = c
			n.typ = &ct
			if n.class == nil && c.kind == "class" {
				ctors := c.methIdx["<init>"]
				if m := t.pick(ctors, n.kids); m != nil {
					n.ref = m
				} else if len(ctors) > 0 || len(n.kids) > 0 {
					t.missing = append(t.missing, missing{n, t.m, "no constructor " + c.name + " takes " + count(len(n.kids))})
				}
			}
		}
		if n.class != nil {
			t.class(n.class)
		}
	case kNewArray:
		for _, a := range n.kids {
			t.expr(a, n.t)
		}
		n.typ = n.t
	case kArrayInit:
		var el *typ
		if want != nil && want.dims > 0 {
			e := *want
			e.dims--
			el = &e
		}
		for _, a := range n.kids {
			t.expr(a, el)
		}
		n.typ = want
	case kIndex:
		at := t.expr(n.kids[0], nil)
		t.expr(n.kids[1], nil)
		if at != nil && at.dims > 0 {
			e := *at
			e.dims--
			n.typ = &e
		}
	case kUnary, kPostfix:
		a := unbox(t.expr(n.kids[0], nil))
		n.typ = a
		if n.op == "!" {
			n.typ = tBool
		} else if a != nil && (n.op == "-" || n.op == "+" || n.op == "~") && isIntT(a) && a.name != "long" {
			n.typ = tInt32
		}
	case kBinary:
		a, b := t.expr(n.kids[0], nil), t.expr(n.kids[1], nil)
		switch n.op {
		case "==", "!=", "<", ">", "<=", ">=", "&&", "||":
			n.typ = tBool
		case "<<", ">>", ">>>":
			n.typ = a
		default:
			if n.op == "+" && (a != nil && a.name == "String" && a.dims == 0 || b != nil && b.name == "String" && b.dims == 0) {
				n.typ = tStr
			} else if a != nil && a.name == "boolean" {
				n.typ = tBool
			} else {
				n.typ = promote(a, b)
			}
		}
	case kAssign:
		a := t.expr(n.kids[0], nil)
		t.expr(n.kids[1], a)
		n.typ = a
	case kCond:
		t.expr(n.kids[0], nil)
		a, b := t.expr(n.kids[1], want), t.expr(n.kids[2], want)
		switch {
		case a == tNull:
			n.typ = b
		case b == tNull:
			n.typ = a
		case a != nil && b != nil && a.name == b.name && a.dims == b.dims:
			n.typ = a
		default:
			n.typ = promote(a, b)
		}
	case kCast:
		t.expr(n.kids[0], nil)
		n.typ = n.t
		if c := t.x.classOf(n.t, t.c); c != nil {
			ct := *n.t
			ct.class = c
			n.typ = &ct
		}
	case kInstanceOf:
		t.expr(n.kids[0], nil)
		n.typ = tBool
	case kLambda:
		mark := len(t.vars)
		body := n.kids[len(n.kids)-1]
		t.vars = append(t.vars, n.kids[:len(n.kids)-1]...)
		old := t.m
		lm := *t.m
		lm.ret = nil
		t.m = &lm
		if body.k == kBlock {
			t.stmt(body)
		} else {
			t.expr(body, nil)
		}
		t.m = old
		t.vars = t.vars[:mark]
	case kMethodRef:
		rt := t.expr(n.kids[0], nil)
		c := t.x.classOf(rt, t.c)
		if k, ok := n.kids[0].ref.(*class); ok {
			c = k
		}
		if c != nil {
			if ms := t.x.findMethods(c, n.s); len(ms) > 0 {
				n.ref = ms[0]
			}
		}
	case kClassLit:
	case kSwitch:
		t.stmt(n)
	default:
		for _, k := range n.kids {
			t.expr(k, nil)
		}
	}
	return n.typ
}

func (t *typer) field(n *node) {
	r := n.kids[0]
	rt := t.expr(r, nil)
	if c, ok := r.ref.(*class); ok && rt == nil {
		if f := t.x.findField(c, n.s); f != nil {
			n.ref, n.typ = f, t.fieldType(f)
		} else if k := t.x.lookupClass(&typ{name: n.s, full: c.name + "." + n.s}, t.c, t.c.file); k != nil {
			n.ref = k
		} else if t.x.known(c) && !t.x.inner(c, n.s, 0) {
			t.missing = append(t.missing, missing{n, t.m, c.name + " has no " + n.s})
		}
		return
	}
	if rt == nil {
		//a package path: org.firstinspires....Class
		if r.ref == nil && (r.k == kName || r.k == kField) {
			if len(n.s) > 0 && n.s[0] >= 'A' && n.s[0] <= 'Z' {
				if c := t.x.byFull(t.c.file.text(n)); c != nil {
					n.ref = c
				}
			}
		}
		return
	}
	if rt.dims > 0 {
		if n.s == "length" {
			n.typ = tInt32
		}
		return
	}
	if c := t.x.classOf(rt, t.c); c != nil {
		if f := t.x.findField(c, n.s); f != nil {
			n.ref, n.typ = f, t.fieldType(f)
		} else if t.x.known(c) {
			t.missing = append(t.missing, missing{n, t.m, c.name + " has no field " + n.s})
		}
		return
	}
	n.typ = libField[rt.name][n.s]
}

// its own nested types and the ones it inherits
func (x *index) inner(c *class, name string, depth int) bool {
	if c == nil || depth > 20 {
		return false
	}
	for _, i := range c.inner {
		if i.name == name {
			return true
		}
	}
	for _, i := range x.ifaces(c) {
		if x.inner(i, name, depth+1) {
			return true
		}
	}
	return x.inner(c.super, name, depth+1)
}

func count(n int) string {
	switch n {
	case 0:
		return "no arguments"
	case 1:
		return "1 argument"
	}
	return itoa(n) + " arguments"
}

func (t *typer) call(n *node) {
	r := n.kids[0]
	args := n.kids[1:]
	var rt *typ
	if r != nil {
		rt = t.expr(r, nil)
	}
	for _, a := range args {
		t.expr(a, nil)
	}
	var cands []*method
	var c *class
	sure := true //no class in between that could have it from a library
	switch {
	case r == nil && n.s == "this":
		cands, c = t.c.methIdx["<init>"], t.c
	case r == nil && n.s == "super":
		if c = t.c.super; c != nil {
			cands = c.methIdx["<init>"]
			if len(cands) == 0 {
				return
			}
		}
	case r == nil:
		for o, i := t.c, 0; o != nil && i < 20; o, i = o.outer, i+1 {
			if cands = t.x.findMethods(o, n.s); len(cands) > 0 {
				c = o
				break
			}
			sure = sure && t.x.known(o)
		}
		if len(cands) == 0 {
			if full, ok := t.c.file.statics[n.s]; ok {
				if c = t.x.byFull(full); c != nil {
					cands = t.x.findMethods(c, n.s)
				}
			}
		}
		if len(cands) == 0 {
			known := true
			for o := t.c; o != nil; o = o.outer {
				known = known && t.x.known(o)
			}
			if known && t.c.file.statics[n.s] == "" && len(t.c.file.starStat) == 0 && !objectMethod(n.s) {
				t.missing = append(t.missing, missing{n, t.m, "no method " + n.s + " here"})
			}
			return
		}
	default:
		c, _ = r.ref.(*class)
		if rt != nil {
			c = t.x.classOf(rt, t.c)
		}
		if c == nil {
			t.libCall(n, r, rt, args)
			return
		}
		cands = t.x.findMethods(c, n.s)
	}
	if c == nil {
		return
	}
	m := t.pick(cands, args)
	if m == nil && !sure {
		return
	}
	if m == nil {
		if n.s == "valueOf" || n.s == "values" || objectMethod(n.s) || !t.x.known(c) {
			if n.s == "values" && c.kind == "enum" {
				n.typ = &typ{name: c.name, class: c, dims: 1}
			}
			return
		}
		if len(cands) == 0 {
			t.missing = append(t.missing, missing{n, t.m, c.name + " has no method " + n.s})
		} else {
			t.missing = append(t.missing, missing{n, t.m, "no " + c.name + "." + n.s + " takes " + count(len(args))})
		}
		return
	}
	n.ref = m
	if n.s == "this" || n.s == "super" || m.ret == nil {
		return
	}
	if len(m.typeParams) == 0 && !isTypeParam(m.class, m.ret.name) {
		n.typ = m.ret
		if k := t.x.lookupClass(m.ret, m.class, m.class.file); k != nil {
			ct := *m.ret
			ct.class = k
			n.typ = &ct
		}
	}
}

func isTypeParam(c *class, name string) bool {
	for ; c != nil; c = c.outer {
		for _, p := range c.typeParams {
			if p == name {
				return true
			}
		}
	}
	return false
}

func objectMethod(s string) bool {
	switch s {
	case "getClass", "hashCode", "equals", "toString", "notify", "notifyAll", "wait", "name", "ordinal", "compareTo", "getDeclaringClass", "clone":
		return true
	}
	return false
}

func (t *typer) libCall(n, r *node, rt *typ, args []*node) {
	name := ""
	if rt != nil {
		if rt.dims > 0 {
			return
		}
		name = rt.name
	} else if (r.k == kName || r.k == kField) && r.ref == nil {
		name = r.s
	}
	if name == "Math" {
		switch n.s {
		case "abs":
			if len(args) == 1 {
				n.typ = unbox(args[0].typ)
			}
			return
		case "max", "min", "floorDiv", "floorMod":
			if len(args) == 2 {
				n.typ = promote(args[0].typ, args[1].typ)
			}
			return
		case "round":
			if len(args) == 1 && args[0].typ != nil {
				n.typ = tInt64
				if args[0].typ.name == "float" {
					n.typ = tInt32
				}
			}
			return
		}
	}
	if m := libRet[name]; m != nil {
		n.typ = m[n.s]
		if n.typ != nil {
			return
		}
	}
	//hardwareMap.get(DcMotorEx.class, "name")
	if len(args) == 2 && args[0].k == kClassLit && (n.s == "get" || n.s == "tryGet") {
		n.typ = &typ{name: args[0].kids[0].s, full: args[0].kids[0].s}
		return
	}
	if rt != nil && len(rt.args) > 0 {
		switch n.s {
		case "get", "remove", "getOrDefault", "poll", "peek", "next", "accept", "take", "put":
			n.typ = rt.args[len(rt.args)-1]
		}
	}
}

func (t *typer) pick(cands []*method, args []*node) *method {
	var best *method
	bestScore := -1
	for _, m := range cands {
		if m.params == nil && m.name == "<init>" && len(args) == 0 {
			return m
		}
		ok := len(m.params) == len(args) || m.varargs && len(args) >= len(m.params)-1
		if !ok {
			continue
		}
		s := 0
		for i, a := range args {
			if i >= len(m.params) {
				break
			}
			s += fits(m.params[i].t, a.typ, a)
		}
		if s > bestScore {
			best, bestScore = m, s
		}
	}
	return best
}

func fits(p, a *typ, n *node) int {
	if a == nil || p == nil {
		if n.k == kLambda || n.k == kMethodRef {
			if p != nil && (prims[p.name] || p.name == "String" || p.dims > 0) {
				return 0
			}
		}
		return 1
	}
	if p.dims != a.dims {
		if a.name == "null" && p.dims > 0 {
			return 2
		}
		return 0
	}
	if p.name == a.name {
		return 4
	}
	if a.name == "null" {
		if prims[p.name] {
			return 0
		}
		return 2
	}
	pn, an := unbox(p), unbox(a)
	switch {
	case isFloatT(pn) && (isIntT(an) || isFloatT(an)):
		return 2
	case isIntT(pn) && isIntT(an):
		return 2
	case prims[pn.name] != prims[an.name]:
		return 0
	}
	return 1
}
