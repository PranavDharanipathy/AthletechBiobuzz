package tuneloop

import (
	"bytes"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"biobuzz/internal/logdirs"
	. "biobuzz/internal/tools/matchreview/pyfmt"
)

// testdata/loop: a small made SHT session, robot log and marked review, and everything the Python tune_loop.py wrote about them

// stands in for the two tools analyze and apply call
func cannedTool(args ...string) (string, bool, error) {
	if args[0] == "shot-video" {
		return "54.0 in: 12 balls\nproposed FLYWHEEL_VELOCITIES: 1440, 1475\n", true, nil
	}
	return "accel 111\nno softness\n", false, nil
}

// this test binary as one of bb's commands
func fakeTool(args []string) (code int, ok bool) {
	if len(args) == 0 || args[0] != "flywheel-fit" {
		return 0, false
	}
	os.Stderr.WriteString("no softness\r\n")
	os.Stdout.WriteString("accel 111\r\nin " + os.Getenv("BB_ROOT") + "\r\n")
	return 1, true
}

func TestCaptureIsStdoutThenStderr(t *testing.T) {
	text, ok, err := runCaptured("flywheel-fit", "x")
	if err != nil || ok || text != "accel 111\nin "+logdirs.Root()+"\nno softness\n" {
		t.Errorf("%q %v %v", text, ok, err)
	}
}

func stdout(t *testing.T, do func() error) string {
	t.Helper()
	r, w, err := os.Pipe()
	must(t, err)
	old := os.Stdout
	os.Stdout = w
	text := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		text <- string(b)
	}()
	err = do()
	os.Stdout = old
	w.Close()
	out := <-text
	must(t, err)
	return out
}

// the fixture in the test's root, the Constants that were there come back afterwards
func fixture(t *testing.T) {
	t.Helper()
	capture = cannedTool
	was := map[string][]byte{}
	must(t, filepath.WalkDir("testdata/loop/in", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel("testdata/loop/in", p)
		to := filepath.Join(root, rel)
		if name, ok := strings.CutPrefix(filepath.ToSlash(rel), "Constants/"); ok {
			to = Constants(name)
			if was[to], err = os.ReadFile(to); err != nil {
				return err
			}
		}
		put(t, to, get(t, p))
		return nil
	}))
	t.Cleanup(func() {
		capture = runCaptured
		for p, b := range was {
			must(t, os.WriteFile(p, b, 0o644))
		}
	})
}

var (
	moment  = regexp.MustCompile(`Analyzed 20\d\d-\d\d-\d\dT\d\d:\d\d`)
	today   = regexp.MustCompile(`(?m)^- 20\d\d-\d\d-\d\d,`)
	decimal = regexp.MustCompile(`-?\d+\.\d+(?:e[-+]?\d+)?`)
)

func like(t *testing.T, name, got string) {
	t.Helper()
	plain := func(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }
	got = today.ReplaceAllString(moment.ReplaceAllString(plain(got), "Analyzed NOW"), "- TODAY,")
	want := plain(get(t, filepath.Join("testdata/loop/want", name)))
	if name == "plan.json" {
		//numpy's SVD and this one differ in the last digits of the pod fit
		a, b := decimal.FindAllString(got, -1), decimal.FindAllString(want, -1)
		same := len(a) == len(b) && decimal.ReplaceAllString(got, "#") == decimal.ReplaceAllString(want, "#")
		for i := 0; same && i < len(a); i++ {
			x, _ := strconv.ParseFloat(a[i], 64)
			y, _ := strconv.ParseFloat(b[i], 64)
			same = math.Abs(x-y) <= 1e-9*math.Max(1, math.Abs(y))
		}
		if same {
			return
		}
	}
	if got != want {
		g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
		for i := range max(len(g), len(w)) {
			var x, y string
			if i < len(g) {
				x = g[i]
			}
			if i < len(w) {
				y = w[i]
			}
			if x != y {
				t.Errorf("%s line %d:\n  go     %q\n  python %q", name, i+1, x, y)
			}
		}
	}
}

func TestAnalyzeAndApplyLikePython(t *testing.T) {
	fixture(t)
	like(t, "analyze.out", stdout(t, func() error { return analyze("L") }))
	for _, f := range []string{"PLAN.md", "plan.json", "table-fit.txt", "flywheel-fit.txt"} {
		like(t, f, get(t, loopPath("L", f)))
	}
	like(t, "apply.out", stdout(t, func() error { return apply(Values{"name": "L", "pods": true}) }))
	for _, f := range []string{"TunedConstants.java", "FlywheelConstants.java", "DrivetrainConstants.java"} {
		got := get(t, Constants(f))
		like(t, f, got)
		if strings.Contains(got, "\r") {
			t.Errorf("%s has \\r", f)
		}
	}
	like(t, "accepted.csv", get(t, filepath.Join(loops(), "accepted.csv")))
	changes := strings.Split(strings.TrimSuffix(strings.ReplaceAll(get(t, filepath.Join(loops(), "CHANGES.md")), "\r\n", "\n"), "\n"), "\n")
	like(t, "CHANGES.md", changes[len(changes)-1]+"\n")
	like(t, "loop.json", get(t, loopPath("L", "loop.json")))
}

func TestAnalyzeIsTheSameEveryTime(t *testing.T) {
	fixture(t)
	first := ""
	for i := range 20 {
		out := moment.ReplaceAllString(stdout(t, func() error { return analyze("L") }), "") + get(t, loopPath("L", "plan.json"))
		if i == 0 {
			first = out
		} else if out != first {
			t.Fatalf("run %d differs", i)
		}
	}
}

// the SHT tunes kp with TURRET_KP_SCALE in it. The Python compared it with the code's kp without: every plan "moved" both kps
func TestScaledKpIsComparedAsTheRobotRunsIt(t *testing.T) {
	fixture(t)
	put(t, Constants("TurretConstants.java"), "double TURRET_KP_SCALE = 0.6;")
	src, ok := SetConstant(get(t, Constants("TunedConstants.java")), "TURRET_KP_FAR", "8.75333")
	src, ok2 := SetConstant(src, "TURRET_KP_CLOSE", "11")
	if !ok || !ok2 {
		t.Fatal("no kp")
	}
	put(t, Constants("TunedConstants.java"), src)
	out := stdout(t, func() error { return analyze("L") })
	for _, want := range []string{"| turret_kp_far | 5.252 | 5.252 | 5.252 | 5.252 | same |", "| turret_kp_close | 6.6 | 6.6 | 7.6 | **7.6** | SHT kept it |", "started from the code."} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	stdout(t, func() error { return apply(Values{"name": "L"}) })
	if s := get(t, Constants("TunedConstants.java")); !strings.Contains(s, "TURRET_KP_CLOSE = 12.6667;") || !strings.Contains(s, "TURRET_KP_FAR = 8.75333;") {
		t.Error(s)
	}
}

// the logger's 9 (under 1) or 6 decimals once made an untouched gain look like one the SHT kept
func TestLoggerRoundingIsNoChange(t *testing.T) {
	fixture(t)
	src, _ := SetConstant(get(t, Constants("TunedConstants.java")), "FLYWHEEL_ACCEL_PER_VOLT", "123.4567891")
	src, _ = SetConstant(src, "FLYWHEEL_KP_FAR", "0.12000000049")
	put(t, Constants("TunedConstants.java"), src)
	out := stdout(t, func() error { return analyze("L") })
	for _, want := range []string{"| accel_per_volt | 123.457 | 110 | 123.457 | 123.457 | same |", "| kp_far | 0.12 | 0.12 | 0.12 | 0.12 | same |"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

func TestVideoIsNamedFromHere(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a b.mp4"), "x")
	t.Chdir(dir)
	if got := fromHere("a b.mp4"); got != filepath.Join(dir, "a b.mp4") {
		t.Error(got)
	}
	put(t, filepath.Join(root, "a b.mp4"), "x")
	if got := fromHere("a b.mp4"); got != "a b.mp4" {
		t.Error(got)
	}
	if full := filepath.ToSlash(dir) + "/a b.mp4"; fromHere(full) != full {
		t.Error(fromHere(full))
	}
	if got := fromHere("gone.mp4"); got != "gone.mp4" {
		t.Error(got)
	}
}

func TestBrokenInputsAreErrorsNotCrashes(t *testing.T) {
	fixture(t)
	sht := func(f string) string { return shtPath("20280601-100005", f) }
	for _, c := range []struct{ path, text string }{
		{loopPath("L", "loop.json"), `{"name": "L"`},
		{loopPath("L", "loop.json"), `[]`},
		{loopPath("L", "loop.json"), `{"name": "L", "sht": 3}`},
		{sht("gains.csv"), ""},
		{sht("gains.csv"), "t,kp_close\n"},
		{sht("events.csv"), "t,tuner\n1,2\n"},
		{sht("loop.csv"), "t\n1\n"},
		{Constants("DrivetrainConstants.java"), "xPodOffset.set(x)"},
		{reviewPath("rev", "review.json"), "{"},
	} {
		old := get(t, c.path)
		put(t, c.path, c.text)
		var err error
		stdout(t, func() error { err = analyze("L"); return nil })
		if err == nil {
			t.Errorf("%s = %q went through", filepath.Base(c.path), c.text)
		}
		put(t, c.path, old)
	}
	//these are fine: nothing kept, nobody marked, no time in common
	for _, c := range []struct{ path, text, want string }{
		{sht("events.csv"), "", "11 bursts."},
		{reviewPath("rev", "shots.csv"), "", "0 balls logged, 0 marked: none."},
		{sht("loop.csv"), "t,fw_vel\n1,2\n", "SHT time -> log time: not found (flywheel speed cross-correlation 0.00)"},
		{sht("bursts.csv"), "a\n1\n", "Only 1 bursts (< 8)"},
	} {
		old := get(t, c.path)
		put(t, c.path, c.text)
		if out := stdout(t, func() error { return analyze("L") }); !strings.Contains(out, c.want) {
			t.Errorf("%s = %q: no %q in\n%s", filepath.Base(c.path), c.text, c.want, out)
		}
		put(t, c.path, old)
	}
	if b, err := os.ReadFile(loopPath("L", "plan.json")); err != nil || !bytes.HasPrefix(b, []byte("{")) {
		t.Error("no plan")
	}
}
