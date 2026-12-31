package tuneloop

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"biobuzz/internal/repo"
	"biobuzz/internal/robotlog"
	. "biobuzz/internal/tools/matchreview/pyfmt"
)

var root string

// everything runs in a copy of the repo's Constants
func TestMain(m *testing.M) {
	for _, fake := range []func([]string) (int, bool){fakeTool, fakeADB} {
		if code, ok := fake(os.Args[1:]); ok {
			os.Exit(code)
		}
	}
	os.Exit(func() int {
		d, err := os.Getwd()
		for err == nil && !strings.HasSuffix(filepath.ToSlash(d), "/go") {
			d = filepath.Dir(d)
		}
		from := filepath.Join(filepath.Dir(d), filepath.FromSlash(repo.TeamCode), "Constants")
		if root, err = os.MkdirTemp("", "tuneloop"); err != nil {
			panic(err)
		}
		defer os.RemoveAll(root)
		os.Setenv("BB_ROOT", root)
		if err := os.CopyFS(Constants(""), os.DirFS(from)); err != nil {
			panic(err)
		}
		return m.Run()
	}())
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, path, text string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(text), 0o644))
}

func get(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	must(t, err)
	return string(b)
}

func TestFmt(t *testing.T) {
	for v, want := range map[float64]string{8: "8", -0.0: "0", 0.072: "0.072", 0.0000123: "1.23e-05", 1234567.891: "1.23457e+06", 112.50001: "112.5", 1e9: "1e+09", 0.1 + 0.2: "0.3"} {
		if got := Fmt(v); got != want {
			t.Errorf("%v: %s, not %s", v, got, want)
		}
	}
}

// each knob must be found in the robot's code as it is, and come back after a write
func TestEveryKnobIsInTheCode(t *testing.T) {
	c, err := loadCode()
	must(t, err)
	for _, k := range flywheelKnobs {
		if v := c.flywheelValue(k); math.IsNaN(v) {
			t.Errorf("no number for %s", k.name)
		}
	}
	for i, k := range flywheelKnobs {
		want := 0.5 + float64(i)
		must(t, c.setFlywheel(k.name, want))
		if got := c.flywheelValue(k); got != want {
			t.Errorf("%s: wrote %v, read %v", k.name, want, got)
		}
	}
	for _, k := range turretKnobs {
		if math.IsNaN(c.turretTuned(k)) {
			t.Errorf("no number for %s", k)
		}
	}
}

func TestCoefficientsWithComments(t *testing.T) {
	src := "FLYWHEEL_PIDVS_COEFFICIENTS = new FlywheelPIDVSCoefficients(1.5, //kpFar, not \u00e9 kpClose\n  TunedConstants.X ,3);"
	var got []string
	for _, s := range coefficientSpans(src) {
		got = append(got, s.text)
		if src[s.from:s.to] != s.text {
			t.Errorf("%q is at %q", s.text, src[s.from:s.to])
		}
	}
	if !slices.Equal(got, []string{"1.5", "TunedConstants.X", "3"}) {
		t.Errorf("%q", got)
	}
}

// numpy 2.4: default_rng(1).choice(np.arange(1, 8), 7) three times
func TestDrawsLikeNumpy(t *testing.T) {
	r := newPCG(1)
	for _, want := range []uint32{4, 4, 6, 7, 1, 2, 6, 7, 2, 3, 7, 3, 2, 6, 2, 3, 5, 4, 1, 1, 7} {
		if got := 1 + r.below(7); got != want {
			t.Fatalf("got %d, numpy %d", got, want)
		}
	}
	r = newPCG(1)
	for _, want := range []uint32{1535464873, 2851391088, 104557657, 2845948340, 935494355, 2607075741} {
		if got := r.below(3000000000); got != want {
			t.Fatalf("got %d, numpy %d", got, want)
		}
	}
}

// the SHT's clock and the log's are off by up to 3 s from lining up their first samples
func TestLinesUpTheTwoLogs(t *testing.T) {
	speed := func(s float64) float64 { return 1450 + 60*math.Sin(s*s/9) }
	for _, want := range []float64{-2.4, 0.13, 2.9} {
		var st, sv, lt, lv []float64
		for s := 5.0; s < 65; s += 0.031 {
			st, sv = append(st, s), append(sv, speed(s))
		}
		for s := 5.0; s < 63; s += 0.027 {
			lt, lv = append(lt, s), append(lv, speed(s-want))
		}
		sv[7], lv[900] = math.NaN(), math.NaN()
		if lag, corr, ok := shtToLog(st, sv, lt, lv); !ok || math.Abs(lag-want) > 0.011 || corr < 0.95 {
			t.Errorf("lag %v, not %v, correlation %v, %v", lag, want, corr, ok)
		}
	}
	if _, _, ok := shtToLog(make([]float64, 50), make([]float64, 50), nil, nil); ok {
		t.Error("lined up nothing")
	}
}

func spinRun(forward, left float64) *robotlog.Run {
	names := []string{"time.t", "pose.vx", "pose.vy", "pose.omega", "pose.heading", "drive.cmd_forward", "drive.cmd_strafe"}
	r := &robotlog.Run{Folder: "nowhere", Index: map[string]int{}, N: len(names)}
	for i, n := range names {
		r.Index[n] = i
	}
	heading := 0.0
	for i := range 900 {
		omega := 200.0
		if i/150%2 == 1 {
			omega = -200
		}
		cmd := 0.0
		if i%150 < 10 {
			cmd = 0.5
		}
		heading += omega * 0.03
		w, th := omega*math.Pi/180, heading*math.Pi/180
		noise := 0.05 * math.Sin(float64(i)*7.1)
		r.Data = append(r.Data, float64(i)*0.03, w*(forward*math.Cos(th)-left*math.Sin(th))+noise, w*(forward*math.Sin(th)+left*math.Cos(th))-noise, omega, heading, cmd, 0)
		r.Rows++
	}
	return r
}

func TestPodOffsetsFromTurnsInPlace(t *testing.T) {
	p, err := fitPods(spinRun(0.7, -0.4))
	must(t, err)
	if p.segments != 6 || math.Abs(p.forward-0.7) > 0.01 || math.Abs(p.left+0.4) > 0.01 || !(p.forwardSE < 0.05) || p.turned < 4000 {
		t.Errorf("%+v", p)
	}
}

func newLoop(t *testing.T, name string, items ...any) {
	t.Helper()
	l := loop{NewObj("name", name, "sht", "20280630-100000", "run", "r", "reviews", []any{"rev"}, "checkpoints", []any{}, "status", "analyzed")}
	must(t, l.save())
	put(t, loopPath(name, "plan.json"), Dumps(NewObj("sht", "20280630-100000", "items", items), 1, false))
}

func item(kind, key string, from, to any, ready bool) *Obj {
	return NewObj("kind", kind, "key", key, "from", from, "to", to, "ready", ready, "why", "")
}

func TestApply(t *testing.T) {
	c, err := loadCode()
	must(t, err)
	drive := get(t, Constants("DrivetrainConstants.java"))
	newLoop(t, "A", item("flywheel", "observer_lag", 0.035, 0.041, true), item("flywheel", "kp_far", 0.1, 0.123, true), item("flywheel", "max_p", 8.0, 9.0, false),
		item("turret", "turret_kp_far", 6.6, 7.2, true), item("pods", "xPodOffset,yPodOffset", []any{1.0, 2.0}, []any{1.5, -2.25}, true))
	//naming pods in --only isn't asking for them
	must(t, apply(Values{"name": "A", "only": "flywheel,turret,pods"}))
	if get(t, Constants("DrivetrainConstants.java")) != drive {
		t.Error("the pods were written without --pods")
	}
	flywheel, tuned := get(t, Constants("FlywheelConstants.java")), get(t, Constants("TunedConstants.java"))
	unscaled := "TURRET_KP_FAR = " + Fmt(7.2/c.kpScale) + ";"
	for _, want := range []string{"FLYWHEEL_OBSERVER_LAG = 0.041,"} {
		if !strings.Contains(flywheel, want) {
			t.Errorf("no %q", want)
		}
	}
	for _, want := range []string{"FLYWHEEL_KP_FAR = 0.123;", unscaled, `TUNE_LOOP_SHT = "20280630-100000";`} {
		if !strings.Contains(tuned, want) {
			t.Errorf("no %q", want)
		}
	}
	if a := get(t, filepath.Join(loops(), "accepted.csv")); !strings.HasPrefix(a, "loop,A\nsht_session,20280630-100000\n") || !strings.Contains(a, "\nTURRET_KP_FAR,"+Fmt(7.2/c.kpScale)+"\n") {
		t.Error(a)
	}
	must(t, apply(Values{"name": "A", "only": "none", "pods": true}))
	if d := get(t, Constants("DrivetrainConstants.java")); !strings.Contains(d, "xPodOffset.set(1.5)") || !strings.Contains(d, "yPodOffset.set(-2.25)") {
		t.Error("the pods weren't written with --pods")
	}
}

// a plan that can't be applied whole changes nothing
func TestApplyIsAllOrNothing(t *testing.T) {
	before := get(t, Constants("TunedConstants.java")) + get(t, Constants("FlywheelConstants.java"))
	for i, bad := range []*Obj{item("flywheel", "nope", 1.0, 2.0, true), item("turret", "turret_nope", 1.0, 2.0, true), item("turret", "turret_kd_far", 1.0, math.NaN(), true), item("pods", "x", 1.0, 2.0, true)} {
		name := fmt.Sprint("B", i)
		newLoop(t, name, item("turret", "turret_kd_close", 0.4, 0.9, true), item("flywheel", "kd", 1.0, 2.0, true), bad)
		if err := apply(Values{"name": name, "pods": true}); err == nil {
			t.Errorf("item %d went in", i)
		}
	}
	if get(t, Constants("TunedConstants.java"))+get(t, Constants("FlywheelConstants.java")) != before {
		t.Error("something was written")
	}
}

func TestPicksTheRunAndTheTemporalLog(t *testing.T) {
	for _, f := range []string{"RobotLog/20280515-002900-A/x", "RobotLog/20280515-002933-B/x", "RobotLog/20280515-002950-C/x", "RobotLog/notarun/x",
		"TemporalLog/20280515-001000/events.bin.gz", "TemporalLog/20280515-002930/events.bin.gz", "TemporalLog/20280515-002931/keys.tsv", "TemporalLog/20280515-003000/events.bin"} {
		put(t, filepath.Join(root, "logs", filepath.FromSlash(f)), "")
	}
	if r := pickRun("20280515-002941"); r != "20280515-002933-B" {
		t.Error(r)
	}
	if r := pickRun("20280515-010000"); r != "" {
		t.Error(r)
	}
	if s := pickTemporal("20280515-002933-B"); s != "20280515-002930" {
		t.Error(s)
	}
}

func TestTableOfNumbers(t *testing.T) {
	p := filepath.Join(root, "t.csv")
	put(t, p, "a, b ,c\r\n1,NaN,x\r\n\r\n2,3\r\n4,5,6e-1\r\n7,8,9,10\r\n7")
	v, err := readTable(p)
	must(t, err)
	if v.n != 2 || !v.has("a", "b", "c") || v.has("d") || v.cols["a"][1] != 4 || !math.IsNaN(v.cols["c"][0]) || v.cols["c"][1] != 0.6 {
		t.Errorf("%+v", v)
	}
}

// testdata/rows.json: texts and what Python's csv.reader made of them (blank lines left out)
func TestRowsLikePython(t *testing.T) {
	b, err := os.ReadFile("testdata/rows.json")
	must(t, err)
	v, err := Loads(string(b))
	must(t, err)
	for _, c := range v.([]any) {
		c := c.([]any)
		got := []any{}
		for _, r := range rows(c[0].(string)) {
			row := []any{}
			for _, x := range r {
				row = append(row, x)
			}
			got = append(got, row)
		}
		if g, want := Dumps(got, -1, false), Dumps(c[1], -1, false); g != want {
			t.Errorf("%q: %s, Python %s", c[0], g, want)
		}
	}
}
