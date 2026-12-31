package evolve

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"biobuzz/internal/repo"
)

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const tuned = `package x;
public class Tuned {
    //public static double GONE = 1;
    public static double KP = 10, KV = 0.0025; /* a = b; */
    public static String RUN = "a;b=c";
    public static final double FIXED = 3;
}`

const wheel = `package x;
@Config(value = "x")
public class Wheel {
    public static double SCALE = 0.6;
    @Old(1) public static double KP = SCALE * Tuned.KP, OTHER = 2.5;
    public static double[] LIST = {1, Tuned.KV, -Tuned.KP / 2};
    public static Gains GAINS = new Gains(
        Tuned.KP,
        0,
        Tuned.KV //why
    );
    public static int N = 3, TWICE = 2 * N;
    public static double kp() { return Tuned.KP; }
    static { double q = Tuned.FIXED; }
    enum Mode { A, B; static double Z = 1; }
    static class In { public static double DEEP = Wheel.OTHER + 1; }
}`

const gains = `class Gains { double a, b, c; Gains(double a, final double b, double c) { this.a = a; } Gains(double a) {} }`

const teleop = `class Tele { static final double COPY = a.b.Constants.Tuned.KV * Math.PI; }`

func testVars() map[string]VarInfo {
	d := func(s string) VarInfo { return VarInfo{"double", s} }
	return map[string]VarInfo{
		"Tuned.KP": d("10"), "Tuned.KV": d("0.0025"), "Wheel.SCALE": d("0.6"), "Wheel.KP": d("6"), "Wheel.OTHER": d("2.5"), "In.DEEP": d("3.5"),
		"Wheel.LIST[0]": d("1"), "Wheel.LIST[1]": d("0.0025"), "Wheel.LIST[2]": d("-5"),
		"Wheel.GAINS.a": d("10"), "Wheel.GAINS.b": d("0"), "Wheel.GAINS.c": d("0.0025"), "Wheel.N": {"int", "3"}, "Wheel.TWICE": {"int", "6"},
		"Tuned.RUN": {"String", "a;b=c"},
	}
}

func TestExpandFollowsConstants(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"Tuned.java": tuned, "Wheel.java": wheel, "Gains.java": gains, "Tele.java": teleop})
	j, err := readJava(dir)
	if err != nil {
		t.Fatal(err)
	}
	if j.byKey["Tuned.GONE"] != nil || j.byKey["Mode.Z"] == nil || !j.byKey["Tuned.FIXED"].Final || j.byKey["Tuned.KV"].Line != 4 {
		t.Fatalf("wrong constants: %v", j.byKey)
	}
	x := &expander{java: j, vars: testVars(), used: map[string]bool{"Tuned.java": true, "Wheel.java": true, "Gains.java": true}}
	for _, c := range []struct{ set, want string }{
		{"Tuned.KP=20", "Tuned.KP=20;Wheel.GAINS.a=20;Wheel.KP=12;Wheel.LIST[2]=-10"},
		{"Tuned.KV=0.003", "Tuned.KV=0.003;Wheel.GAINS.c=0.003;Wheel.LIST[1]=0.003"},
		//what's set by hand wins
		{"Tuned.KP=20;Wheel.KP=1", "Tuned.KP=20;Wheel.GAINS.a=20;Wheel.KP=1;Wheel.LIST[2]=-10"},
		{"Tuned.KP=20;Wheel.GAINS.a=1", "Tuned.KP=20;Wheel.GAINS.a=1;Wheel.KP=12;Wheel.LIST[2]=-10"},
		{"Tuned.KP=20;Wheel.SCALE=1", "Tuned.KP=20;Wheel.GAINS.a=20;Wheel.KP=20;Wheel.LIST[2]=-10;Wheel.SCALE=1"},
		{"Wheel.N=4", "Wheel.N=4;Wheel.TWICE=8"},
		{"Wheel.OTHER=5", "In.DEEP=6;Wheel.OTHER=5"},
	} {
		set, err := ParseSet(c.set)
		if err != nil {
			t.Fatal(err)
		}
		got, err := x.expand(set)
		if err != nil || got.String() != c.want {
			t.Errorf("%s -> %s %v, want %s", c.set, got, err, c.want)
		}
	}
	x.used = nil
	for set, want := range map[string]string{
		"Tuned.KV=1":    "Tele.COPY (Tele.java:1)",
		"Tuned.FIXED=1": "is final (Tuned.java:6)",
		"Tuned.NOPE=1":  "no constant Tuned.NOPE",
		"Gains.KP=1":    "did you mean Tuned.KP or Wheel.KP?",
		"Wheel.GAINS=1": "is a Gains",
	} {
		s, err := ParseSet(set)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := x.expand(s); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", set, err, want)
		}
	}
}

func TestSafetyNames(t *testing.T) {
	for _, n := range []string{"FlywheelConstants.FLYWHEEL_MAX_SPEED", "TurretConstants.TURRET_HARD_LIMIT_MARGIN_DEGREES", "ShooterConstants.MAX_TURRET_POSITION_IN_DEGREES", "TunedConstants.TURRET_ENCODER_SIGN", "TurretConstants.TURRET_FROZEN_ENCODER_SECONDS", "TurretConstants.TURRET_END_LAG_SECONDS", "FlywheelConstants.FLYWHEEL_DEAD_DROP", "TurretConstants.TURRET_PULSE_DEAD_ENCODER_PUSHES"} {
		if !safety.MatchString(n) {
			t.Errorf("%s isn't seen as safety", n)
		}
	}
	for _, n := range []string{"FlywheelConstants.FLYWHEEL_ACCEL_PER_VOLT", "TunedConstants.TURRET_KP_FAR", "FlywheelConstants.FEED_GATE_COMMIT", "TurretConstants.TURRET_FRICTION_DEADBAND_DEGREES", "TunedConstants.FLYWHEEL_KS"} {
		if safety.MatchString(n) {
			t.Errorf("%s is seen as safety", n)
		}
	}
}

func TestReadsTheRealConstants(t *testing.T) {
	j, err := readJava(repo.Path(repo.TeamCode))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(j.byKey); n < 500 {
		t.Fatalf("only %d static fields", n)
	}
	feeds := map[string]bool{}
	for _, d := range j.feeds["TunedConstants.FLYWHEEL_KP_FAR"] {
		feeds[d.key()] = true
	}
	if !feeds["FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS"] {
		t.Fatalf("FLYWHEEL_KP_FAR feeds %v", feeds)
	}
	c := j.ctors["FlywheelPIDVSCoefficients"]
	if len(c) == 0 || len(c[0]) != 17 || c[0][0] != "kpFar" || c[0][16] != "maxD" {
		t.Fatalf("constructors %v", c)
	}
	d := j.byKey["TurretConstants.TURRET_KP_FAR"]
	v, err := j.eval(d, 0, len(d.Init), func(k string) (VarInfo, bool) {
		return map[string]VarInfo{"TurretConstants.TURRET_KP_SCALE": {"double", "0.6"}, "TunedConstants.TURRET_KP_FAR": {"double", "10"}}[k], true
	})
	if err != nil || v.x != 6 {
		t.Fatalf("%v %v", v, err)
	}
	t.Logf("%d static fields, %d of them feed others", len(j.byKey), len(j.feeds))
}
