package review

import (
	"strings"
	"testing"
)

const tc = "TeamCode/src/main/java/org/firstinspires/ftc/teamcode/"

// one class body per case: put in a match TeleOp, a system or anywhere else, with what the rules must say about it
type sample struct {
	name, rule, at, src string
}

func hits(src, at string) map[string]int {
	if at == "" {
		at = "TeleOp/T.java"
	}
	pkg := "org.firstinspires.ftc.teamcode." + strings.ReplaceAll(at[:strings.LastIndexByte(at, '/')], "/", ".")
	if !strings.Contains(src, "class ") {
		src = "@TeleOp(name = \"T\") public class T extends OpMode {\n" + src + "\n}"
	}
	t := tree{tc + at: "package " + pkg + ";\n" + src}
	out := map[string]int{}
	for _, f := range check(load(t)) {
		out[f.Rule]++
	}
	return out
}

var bad = []sample{
	{"java9 var", "java9", "", `public void loop() { var x = 1; use(x); } void use(int x) {}`},
	{"java9 switch", "java9", "", `public void loop() { switch (k) { case 1 -> go(); default -> go(); } } int k; void go() { k = 2; }`},
	{"java9 text", "java9", "", "String s = \"\"\"\n  a\n  \"\"\"; public String get() { return s; }"},
	{"List.of", "java9", "", `public java.util.List<Integer> get() { return List.of(1, 2); }`},
	{"isBlank", "java9", "", `public boolean no(String s) { return s.isBlank(); }`},
	{"stale call", "stale-call", "", `public class T { public void a() { b(1, 2); } void b(int x) { c = x; } public int c; }`},
	{"stale field", "stale-call", "", `public class T { T o = this; public int a() { return o.gone; } }`},
	{"no brace", "syntax", "", `public void loop() { if (true) { }`},
	{"format in loop", "hot-alloc", "", `public void loop() { s = String.format("%d", 1); } public String s;`},
	{"list deep in loop", "hot-alloc", "", `public void loop() { a(); } void a() { b(); } void b() { l = new ArrayList<Integer>(); } public List<Integer> l;`},
	{"boxing", "hot-alloc", "", `List<Double> l = new ArrayList<>(); public void loop() { l.add(getRuntime()); double x = 2; l.add(x); }`},
	{"thread in loop", "hot-thread", "", `public void loop() { new Thread(() -> save()).start(); } void save() {}`},
	{"thread setup", "thread-setup", "", `public void init() { new Thread(() -> save()).start(); } void save() {}`},
	{"hardware off thread", "off-thread-hw", "", `DcMotorEx m; public void start() { Thread t = new Thread(() -> { m.setPower(1); }); t.setDaemon(true); t.setPriority(1); t.start(); }`},
	{"raw hardware", "raw-hardware", "", `DcMotorEx m; public void init() { m = hardwareMap.get(DcMotorEx.class, "a"); }`},
	{"raw hardware field", "raw-hardware", "", `Servo m; public void init() { m = hardwareMap.servo.get("a"); }`},
	{"sleep in loop", "loop-sleep", "", `public void loop() { a(); } void a() { Thread.sleep(20); }`},
	{"busy wait", "busy-wait", "", `public void init() { long t = System.nanoTime(); while (System.nanoTime() - t < 100000) { } }`},
	{"endless wait", "unbounded-wait", "", `public class T extends LinearOpMode { DcMotorEx m; public void runOpMode() { while (m.getCurrentPosition() < 100) { telemetry.update(); } } }`},
	{"dt 0", "dt-guard", "", `double last, e, le; public void loop() { double now = Clock.seconds(); double dt = now - last; last = now; d = (e - le) / dt; le = e; } public double d;`},
	{"dt field", "dt-guard", "", `public double dt, v, d; public void loop() { d = v / dt; }`},
	{"integral spike", "dt-spike", "", `double last, e, integral; public void loop() { double now = Clock.seconds(); double dt = now - last; last = now; integral += e * dt; out = integral; } public double out;`},
	{"fixed filter", "fixed-rate", "", `public double v, raw; public void loop() { v += 0.2 * (raw - v); }`},
	{"int zero", "div-zero", "", `int n; public int a; public void loop() { a = 100 / n; }`},
	{"mean of nothing", "div-zero", "", `List<Double> l; public double m(double s) { return s / l.size(); }`},
	{"NaN ==", "nan-literal", "", `public boolean a(double x) { return x == Double.NaN; }`},
	{"NaN gate", "nan-pass", "", `double miss = Double.NaN; public void set(double m) { miss = m; } public boolean isReady() { if (Math.abs(miss) > 3) return false; return true; }`},
	{"int div", "int-div", "", `static final int A = 1; public double half() { return A / 2; }`},
	{"int div times", "int-div", "", `public double a(int t, int n) { if (n == 0) return 0; double x = 2.0 * (t / n); return x; }`},
	{"sin deg", "units", "", `public double a(double angleDegrees) { return Math.sin(angleDegrees); }`},
	{"deg + rad", "units", "", `public double a(double aDegrees, double bRadians) { return aDegrees - bRadians; }`},
	{"ticks as deg", "units", "", `public double errorTicks; double limitDegrees = 3; public boolean a() { return Math.abs(errorTicks) < limitDegrees; }`},
	{"store ms", "units", "", `public double waitMs; public void a(double tSeconds) { waitMs = tSeconds; }`},
	{"pass inches", "units", "", `public void a(double xInches) { b(xInches); } void b(double millimeters) { c = millimeters; } public double c;`},
	{"motor as wheel", "units", "", `public double wheelSpeed, motorSpeed; public void a() { wheelSpeed = motorSpeed; }`},
	{"field without a unit", "units", "", `private double startedAt; public void a() { startedAt = System.nanoTime(); } public boolean b(double nowSeconds) { return nowSeconds > startedAt; }`},
	{"heading wrap", "angle-wrap", "", `Pose a, b; public boolean there() { return Math.abs(a.heading() - b.heading()) < 0.1; }`},
	{"no clamp", "no-clamp", "Systems/T.java", `public class T { DcMotorEx m; public void set(double p, double e, double x) { double k = e / x; double power = p + k; m.setPower(power); } }`},
	{"servo travel", "no-clamp", "Systems/T.java", `public class T { Servo s; public double offset; public void set(double p) { s.setPosition(p + offset); } }`},
	{"current every loop", "slow-read", "", `DcMotorEx m; public double a; public void loop() { a = m.getCurrent(CurrentUnit.AMPS); }`},
	{"current twice", "double-read", "", `DcMotorEx m; public double a, b; public void loop() { a = m.getCurrent(CurrentUnit.AMPS); b = m.getCurrent(CurrentUnit.AMPS); }`},
	{"pads twice", "double-update", "", `BetterGamepad c; public void loop() { c.getInformation(); a(); c.getInformation(); } void a() {}`},
	{"pads never", "missing-update", "", `BetterGamepad c; public void init() { c = new BetterGamepad(gamepad1); } public void loop() { a = c.a; } public boolean a;`},
	{"order", "update-order", "", `Object drivetrain, follower; public void loop() { drivetrain.update(); follower.update(); }`},
	{"static", "static-state", "", `private static double offset; public void loop() { offset = getRuntime(); telemetry.addData("a", offset); }`},
	{"swallow", "swallow", "", `public void a() { try { b(); } catch (Exception e) { } } void b() {}`},
	{"M1", "exact-equal", "", `double position, lastPosition; public boolean stuck() { boolean s = position == lastPosition; lastPosition = position; return s; }`},
	{"magic", "magic-number", "", `Servo s; public void start() { s.setPosition(0.35); }`},
	{"@Config final", "config-final", "Constants/C.java", `@Config public class C { public static final double KP = 0.1; }`},
	{"unused import", "unused", "", "import java.util.List;\npublic class T { }"},
	{"unused private", "unused", "", `private void gone() { }`},
	{"set never read", "unused", "", `private double last; public void loop() { last = getRuntime(); }`},
	{"same sides", "same-operands", "", `public boolean a(double x, double y) { return x > 0 && x > 0; }`},
	{"x = x", "same-operands", "", `public class T { private double kp; public T(double k) { kp = kp; } public double get() { return kp; } }`},
	{"x - x", "same-operands", "", `public double x; public double a() { return Math.hypot(x - x, 1); }`},
	{"same branches", "same-branches", "", `public double a(boolean b) { return b ? 1 : 1; }`},
	{"dead else", "dead-condition", "", `public int k; public void a(int s) { if (s == 1) k = 1; else if (s == 2) k = 2; else if (s == 1) k = 3; }`},
	{"if assigns", "dead-condition", "", `public boolean on; public int k; public void a() { if (on = true) k = 1; }`},
	{"clamp swapped", "clamp-args", "", `public double a(double x) { return MathUtil.clamp(x, 1, -1); }`},
	{"clamp names", "clamp-args", "", `double MAX_POSITION, MIN_POSITION; public double a(double x) { return MathUtil.clamp(x, MAX_POSITION, MIN_POSITION); }`},
	{"clamp order", "clamp-args", "", `public double a(double x) { return Math.min(-1, Math.max(1, x)); }`},
	{"out of range", "clamp-args", "Testing/T.java", `Servo s; public void start() { s.setPosition(1.4); }`},
	{"empty if", "empty-if", "", `public int k; public void a(boolean b) { if (b); k = 1; }`},
	{"string ==", "string-equal", "", `public boolean a(String x, String y) { return x == y; }`},
	{"box ==", "string-equal", "", `public boolean a(Double x, Double y) { return x == y; }`},
	{"fall", "fallthrough", "", `public int k; public void a(int s) { switch (s) { case 1: k = 1; case 2: k = 2; break; } }`},
	{"negative index", "negative-index", "", `double[] h = new double[8]; int i; public double a() { return h[(i - 1) % 8]; }`},
	{"copy", "copy-paste", "", `public double leftPower, rightPower; double leftIn, rightIn; public void a() { leftPower = Math.min(1, Math.max(-1, leftIn * 2)); rightPower = Math.min(1, Math.max(-1, leftIn * 2)); }`},
	{"hub reset", "hub-reset", "Systems/T.java", `public class T { Servo s; int state; public void setState(int state) { if (this.state == state) return; this.state = state; s.setPosition(state); } }`},
	{"null box", "null-unbox", "", `private Double first = null; public void a(double x) { first = x; } public double get() { return first; }`},
	{"leak", "leak", "", `public void a(File f) throws IOException { FileWriter w = new FileWriter(f); w.write("a"); }`},
	{"pinpoint", "pinpoint-write", "", `GoBildaPinpointDriver p; public void a(Pose2D x) { p.setPosition(x); }`},
	{"toggle", "toggle-held", "", `public boolean on; public void loop() { if (gamepad1.a) on = !on; }`},
	{"dashboard copy", "dangling-constant", "Systems/T.java", `@Config class K { public static double KP = 1; } public class T { static final double KP = K.KP; public double a() { return KP; } }`},
	{"set twice", "overwritten", "", `public double[] out = new double[4]; public void a(double x, double y) { out[0] = x; out[0] = y; }`},
	{"left twice", "overwritten", "", `DcMotorEx left, right; public void a(double p) { left.setPower(p); left.setPower(p); }`},
	{"one round too many", "past-end", "", `final double[] row = new double[7]; public void a() { for (int k = 0; k <= row.length; k++) row[k] = 1; }`},
	{"one place too far", "past-end", "", `final double[] row = new double[7]; public void a() { row[7] = 1; }`},
	{"timeout ignored", "dead-limit", "Systems/T.java", `public class T { public boolean done(double startedAt, double maxSeconds) { return startedAt > 3; } }`},
	{"telemetry piles up", "telemetry-full", "", `public void init() { telemetry.setAutoClear(false); } public void loop() { telemetry.addData("a", getRuntime()); telemetry.update(); }`},
	{"clamp -x", "clamp-args", "", `public double a(double x, double cap) { return MathUtil.clamp(x, cap, -cap); }`},
	{"clamp crossed", "clamp-args", "", `static double MAX = 2; public double a(double x) { return Math.max(MAX, Math.min(-MAX, x)); }`},
	{"never true", "dead-condition", "", `public boolean a(double x, double y) { return x < y && x > y; }`},
	{"always true", "dead-condition", "", `public boolean a(int x, int y) { return x == y || x != y; }`},
	{"dt 0 the first time", "dt-guard", "", `double last = Double.NaN, e, le; public double d; public void loop() { double now = Clock.seconds(); double dt = MathUtil.isFinite(last) ? now - last : 0; last = now; d = (e - le) / dt; le = e; }`},
	{"one pad never read", "missing-update", "", `BetterGamepad c, d; Object o; public void init() { c = new BetterGamepad(gamepad1); d = new BetterGamepad(gamepad2); o.use(c, d); } public void loop() { c.getInformation(); a = d.a; } public boolean a;`},
	{"drive never updated", "missing-update", "", `Drivetrain drivetrain; Follower follower; public void init() { drivetrain = new Drivetrain(); } public void loop() { follower.update(); }`},
	{"pose never updated", "missing-update", "", `Follower follower; public double x; public void init() { follower = make(); } Follower make() { return null; } public void loop() { x = follower.pose().x(); }`},
	{"shared flag", "shared-field", "", `private boolean stop; public void loop() { stop = getRuntime() > 3; } public void start() { Thread t = new Thread(() -> { while (!stop) Thread.sleep(5); }); t.setDaemon(true); t.setPriority(1); t.start(); }`},
}

// right code the rules must leave alone
var good = []sample{
	{"dt guarded", "dt-guard", "", `double last, e, le; public double d; public void loop() { double now = Clock.seconds(); double dt = now - last; last = now; if (dt > 0) d = (e - le) / dt; le = e; }`},
	{"dt max", "dt-guard", "", `double last; public double d; public void loop() { double now = Clock.seconds(); double dt = Math.max(now - last, 0.001); last = now; d = 1 / dt; }`},
	{"NaN test", "exact-equal", "", `public boolean nan(double position) { return position != position; }`},
	{"NaN same", "same-operands", "", `public boolean nan(double position) { return position != position; }`},
	{"exact ok", "exact-equal", "", "double position, lastPosition; public boolean a() {\n return position == lastPosition; //exact ok: counts\n}"},
	{"review ok", "magic-number", "", "Servo s; public void start() {\n s.setPosition(0.35); //review ok: bench only\n}"},
	{"int div whole", "int-div", "", `public int half(int a) { return a / 2; }`},
	{"degrees converted", "units", "", `public double a(double angleDegrees) { return Math.sin(Math.toRadians(angleDegrees)); }`},
	{"ticks converted", "units", "", `static double TICKS_PER_DEGREE = 44; public double a(double angleDegrees) { double ticks = angleDegrees * TICKS_PER_DEGREE; return ticks; }`},
	{"one degree's worth", "units", "", `static double TICKS_PER_DEGREE = 44; public boolean a(double errorTicks) { return errorTicks < TICKS_PER_DEGREE; }`},
	{"ns to s", "units", "", `public double a() { double seconds = System.nanoTime() * 1e-9; return seconds; }`},
	{"ms to s", "units", "", `public double a(double ms) { double seconds = ms / 1000; return seconds; }`},
	{"geared", "units", "", `public double wheelSpeed, motorSpeed, RATIO = 2; public void a() { wheelSpeed = motorSpeed * RATIO; }`},
	{"wrapped", "angle-wrap", "", `Pose a, b; public double e() { return Math.IEEEremainder(a.heading() - b.heading(), 2 * Math.PI); }`},
	{"wrapped later", "angle-wrap", "", `Pose a, b; public double e() { double d = a.heading() - b.heading(); return Math.atan2(Math.sin(d), Math.cos(d)); }`},
	{"alloc in init", "hot-alloc", "", `public void init() { l = new ArrayList<Integer>(); } public List<Integer> l;`},
	{"alloc on an edge", "hot-alloc", "", `BetterGamepad c; public void loop() { c.getInformation(); if (c.aHasJustBeenPressed) l = new ArrayList<Integer>(); } public List<Integer> l;`},
	{"telemetry format", "hot-alloc", "", `public void loop() { telemetry.addData("a", String.format("%d", 1)); }`},
	{"edge toggle", "toggle-held", "", `public boolean on; BetterGamepad c; public void loop() { c.getInformation(); if (c.aHasJustBeenPressed) on = !on; }`},
	{"try closes", "leak", "", `public void a(File f) throws IOException { try (FileWriter w = new FileWriter(f)) { w.write("a"); } }`},
	{"finally closes", "leak", "", `public void a(File f) throws IOException { FileWriter w = new FileWriter(f); try { w.write("a"); } finally { w.close(); } }`},
	{"returned", "leak", "", `public Writer a(File f) throws IOException { FileWriter w = new FileWriter(f); return w; }`},
	{"wrapper", "raw-hardware", "", `DcMotorEx m; public void init() { m = new MonitoredDcMotorEx(hardwareMap.get(DcMotorEx.class, "a"), "a", true); }`},
	{"cases return", "double-update", "", `public void loop() { switch (k) { case 1: telemetry.update(); return; } telemetry.update(); } int k;`},
	{"min max", "copy-paste", "", `public double minA, maxA; public void a(double minA, double maxA) { this.minA = Math.min(minA, maxA); this.maxA = Math.max(minA, maxA); }`},
	{"reset seen", "hub-reset", "Systems/T.java", `public class T { Servo s; int state, resets; public void setState(int state) { if (this.state == state && resets == HubRecovery.count) return; this.state = state; resets = HubRecovery.count; s.setPosition(state); } }`},
	{"static with its time", "static-state", "", `private static double miss; private static long missAt; public void loop() { miss = 1; missAt = System.nanoTime(); } public double a() { return System.nanoTime() - missAt < 1000 ? miss : 0; }`},
	{"index forward", "negative-index", "", `double[] h = new double[8]; int i; public double a() { return h[(i + 7) % 8]; }`},
	{"generics and casts", "syntax", "", `Map<String, List<? extends int[]>> m; public int a(Object o) { int x = (int) (double) 3.5 >> 1 >>> 2; Function<Integer, Integer> f = (Integer y) -> y + 1; return ((List<int[]>) o).get(0)[1] + x + (m.size() < x ? 1 : 2); }`},
	{"annotation arrays", "syntax", "", `public class T { @SuppressWarnings(value = {"unchecked", "rawtypes"}) public Object a(Object o) { return (List<Integer>) o; } @Deprecated() public Class<?> b() { return Map.Entry[].class; } double u = 0x1.0p-53 + 0x1.8p3f; class In { } class Sub extends In { Sub(T t) { t.super(); } } }`},
	{"kept on purpose", "dead-condition", "", `public boolean same; public int k; public void a(int x) { if (same = (x == 3)) k = 1; }`},
	{"nothing, else", "empty-if", "", `public int k; public void a(boolean b) { if (b) ; else k = 1; }`},
	{"row and column", "int-div", "", `public double a(int i, int n) { double y = 24.0 * (i / n); return y + i % n; }`},
	{"zeroed, then read", "overwritten", "", `public double offset; public void zero() { offset = 0; offset = -get(); } double get() { return getRuntime() + offset; }`},
	{"reset then run", "overwritten", "", `DcMotorEx m; public void init() { m.setMode(DcMotor.RunMode.STOP_AND_RESET_ENCODER); m.setMode(DcMotor.RunMode.RUN_WITHOUT_ENCODER); }`},
	{"NaN or not", "dead-condition", "", `public boolean a(double x, double y) { return x < y || x >= y; }`},
	{"live telemetry", "telemetry-full", "", `public void init() { telemetry.setAutoClear(false); telemetry.addData("a", () -> getRuntime()); } public void loop() { telemetry.update(); }`},
	{"cleared again", "telemetry-full", "", `public void init() { telemetry.setAutoClear(false); telemetry.addData("a", () -> getRuntime()); telemetry.setAutoClear(true); } public void loop() { telemetry.addData("b", 1); telemetry.update(); }`},
	{"pads both read", "missing-update", "", `BetterGamepad c, d; Object o; public void init() { c = new BetterGamepad(gamepad1); d = new BetterGamepad(gamepad2); o.use(c, d); } public void loop() { c.getInformation(); d.getInformation(); }`},
	{"String.join", "android-api", "", `public String a(List<String> l) { return String.join(",", l); }`},
	{"used through ++", "unused", "", `private int tries; public boolean a() { return ++tries < 3; }`},
}

func TestRulesFindTheBugs(t *testing.T) {
	covered := map[string]bool{}
	for _, s := range bad {
		covered[s.rule] = true
		if h := hits(s.src, s.at); h[s.rule] == 0 {
			t.Errorf("%s: no %s, got %v", s.name, s.rule, h)
		}
	}
	for r := range ruleList {
		switch r {
		//need more than one file or a diff: tested below, in diff_test.go
		case "red-blue", "half-pair", "opmode-name", "constant-undoc", "not-recorded", "missing-super", "unread-sensor", "no-timeout", "android-api":
			continue
		}
		if !covered[r] {
			t.Errorf("rule %s has no example", r)
		}
	}
}

func TestRulesLeaveGoodCodeAlone(t *testing.T) {
	for _, s := range good {
		if h := hits(s.src, s.at); h[s.rule] != 0 {
			t.Errorf("%s: %s fired", s.name, s.rule)
		}
	}
}

func ruleHits(t tree) map[string]int {
	out := map[string]int{}
	for _, f := range check(load(t)) {
		out[f.Rule]++
	}
	return out
}

func TestRulesAcrossFiles(t *testing.T) {
	in := func(at, src string) (string, string) {
		return tc + at, "package org.firstinspires.ftc.teamcode." + strings.ReplaceAll(at[:strings.LastIndexByte(at, '/')], "/", ".") + ";\n" + src
	}
	files := func(kv ...string) tree {
		out := tree{}
		for i := 0; i < len(kv); i += 2 {
			p, s := in(kv[i], kv[i+1])
			out[p] = s
		}
		return out
	}
	body := func(c, extra string) string {
		return "@TeleOp(name = \"" + c + "\")\npublic class " + c + " extends OpMode {\npublic int a;\npublic void init() {\na = 1;\n}\npublic void loop() {\na = a + 1;\nif (a > 3) {\na = 0;\n}\n" + extra + "}\npublic void stop() {\na = 2;\n}\n}"
	}
	cases := []struct {
		rule string
		want bool
		t    tree
	}{
		{"red-blue", false, files("TeleOp/RedT.java", body("RedT", ""), "TeleOp/BlueT.java", body("BlueT", ""))},
		{"red-blue", true, files("TeleOp/RedT.java", body("RedT", "a = 5;\n"), "TeleOp/BlueT.java", body("BlueT", ""))},
		{"red-blue", false, files("Constants/Autos/RedC.java", "public class RedC { public static double[] A = {10, 20, 90}; }", "Constants/Autos/BlueC.java", "public class BlueC { public static double[] A = {134, 124, -90}; }")},
		{"red-blue", true, files("Constants/Autos/RedC.java", "public class RedC { public static double[] A = {10, 20, 90}; }", "Constants/Autos/BlueC.java", "public class BlueC { public static double[] A = {134, 124, 90}; }")},
		{"red-blue", true, files("TeleOp/RedT.java", body("RedT", "go(Alliance.RED);\n"), "TeleOp/BlueT.java", body("BlueT", "go(Alliance.RED);\n"))},
		{"red-blue", false, files("TeleOp/RedT.java", body("RedT", "go(Alliance.RED);\n"), "TeleOp/BlueT.java", body("BlueT", "go(Alliance.BLUE);\n"))},
		{"red-blue", true, files("TeleOp/RedT.java", body("RedT", "say(\"Red\");\n"), "TeleOp/BlueT.java", body("BlueT", "say(\"Red\");\n"))},
		{"stale-call", false, files("Systems/S.java", "public class S { public enum Mode { A, B } }", "Systems/U.java", "public class U extends S { }", "TeleOp/A.java", "import org.firstinspires.ftc.teamcode.Systems.U;\npublic class A { public Object a() { return U.Mode.A; } }")},
		{"opmode-name", true, files("TeleOp/A.java", body("A", ""), "TeleOp/B.java", strings.Replace(body("B", ""), `"B"`, `"A"`, 1))},
		{"half-pair", true, files("Constants/DeviceConstants.java", `public class DeviceConstants { public static String leftArm = "a", rightArm = "b"; }`, "Systems/S.java", "import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;\npublic class S { public String a() { return DeviceConstants.leftArm; } }")},
		{"missing-super", true, files("TeleOp/Base.java", "public abstract class Base extends OpMode { public int n; public void stop() { n = 1; } }", "TeleOp/A.java", "public class A extends Base { public void stop() { n = 2; } public void loop() {} }")},
		{"unread-sensor", true, files("Testing/A.java", "public class A extends OpMode { IntakeMotor in; public void init() { RobotRecording.intakeMotor(r, in); } Object r; }")},
		{"unread-sensor", false, files("Testing/A.java", "public class A extends OpMode { IntakeMotor in; public void init() { RobotRecording.intakeMotor(r, in); } Object r; public void loop() { in.update(); } }")},
		{"no-timeout", true, files("Autonomous/A.java", "public class A { Object m; public Object wait2() { return new Command().setDone(() -> m.isThere()); } }")},
		{"android-api", true, files("Utility/A.java", "import java.time.Instant;\npublic class A { public Object a() { return Instant.now(); } }")},
		{"stale-call", true, files("Systems/S.java", "public class S { public void go(int a, int b) { } }", "TeleOp/A.java", "import org.firstinspires.ftc.teamcode.Systems.S;\npublic class A { S s; public void a() { s.go(1); } }")},
		{"stale-call", false, files("Systems/S.java", "public class S { public void go(int a, int b) { } }", "TeleOp/S.java", "public class S extends org.firstinspires.ftc.teamcode.Systems.S { public void a() { go(1, 2); } }")},
	}
	for i, c := range cases {
		if h := ruleHits(c.t); (h[c.rule] > 0) != c.want {
			t.Errorf("case %d: %s want %v, got %v", i, c.rule, c.want, h)
		}
	}
}
