package fieldgeometry

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"biobuzz/internal/repo"
)

// every .want, args.json and numbers.json is tools/field_geometry.py's own output on testdata/shooter.txt + field.txt

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "fieldgeometry")
	if err != nil {
		panic(err)
	}
	os.Setenv("BB_ROOT", dir)
	for name, from := range map[string]string{"ShooterConstants.java": "shooter.txt", "FieldConstants.java": "field.txt"} {
		text, err := os.ReadFile(filepath.Join("testdata", from))
		if err != nil {
			panic(err)
		}
		p := filepath.FromSlash(repo.Path(repo.TeamCode, "Constants", name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, text, 0o644); err != nil {
			panic(err)
		}
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func testModel(t testing.TB) *Model {
	t.Helper()
	m, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func testFlight(t testing.TB) *Flight {
	t.Helper()
	f, err := testModel(t).Flight(math.NaN(), math.NaN())
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func same(t *testing.T, what string, got float64, want *float64) {
	t.Helper()
	if want == nil {
		if !math.IsNaN(got) {
			t.Errorf("%s = %v, want NaN", what, got)
		}
		return
	}
	if !(math.Abs(got-*want) <= 1e-12*math.Abs(*want)) {
		t.Errorf("%s = %v, want %v", what, got, *want)
	}
}

func TestNumbers(t *testing.T) {
	var want struct {
		Windows      [][]any
		Flight       [][]*float64
		Slowest, Aim float64
	}
	if err := json.Unmarshal([]byte(golden(t, "numbers.json")), &want); err != nil {
		t.Fatal(err)
	}
	m, f := testModel(t), testFlight(t)
	same(t, "aim z", AimZ, &want.Aim)
	same(t, "slowest", f.slowest, &want.Slowest)
	for _, r := range want.Windows {
		c, err := m.Cell(r[0].(string))
		if err != nil {
			t.Fatal(err)
		}
		w, err := m.Window(c, r[1].(float64), r[2].(float64))
		if err != nil {
			t.Fatal(err)
		}
		for i, got := range []float64{w.Lo, w.Hi, w.Approach, w.Speed} {
			var v *float64
			if x, ok := r[3+i].(float64); ok {
				v = &x
			}
			same(t, r[0].(string)+" window", got, v)
		}
	}
	names := []string{"still speed", "time", "entry", "distance", "distance near", "exact speed", "x", "y", "t"}
	for _, r := range want.Flight {
		d, v := *r[0], *r[1]
		x, y, at, ok := f.ToHeight(v, 0.3, 12, -20, AimZ)
		if !ok {
			x, y, at = math.NaN(), math.NaN(), math.NaN()
		}
		for i, got := range []float64{f.StillSpeed(d), f.StillTime(d), f.StillEntry(d), f.StillDistance(v, math.NaN()), f.StillDistance(v, d),
			f.ExactSpeed(d, math.NaN()), x, y, at} {
			same(t, names[i], got, r[2+i])
		}
	}
}

func capture(t *testing.T, args []string) (rc int, out, err string) {
	t.Helper()
	so, se := os.Stdout, os.Stderr
	defer func() { os.Stdout, os.Stderr = so, se }()
	var files [2]*os.File
	for i := range files {
		f, e := os.Create(filepath.Join(t.TempDir(), "out"))
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		files[i] = f
	}
	os.Stdout, os.Stderr = files[0], files[1]
	rc = Run(args)
	a, _ := os.ReadFile(files[0].Name())
	b, _ := os.ReadFile(files[1].Name())
	return rc, string(a), string(b)
}

func golden(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func TestArguments(t *testing.T) {
	var cases []struct {
		Args     []string
		Rc       int
		Out, Err string
	}
	if err := json.Unmarshal([]byte(golden(t, "args.json")), &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		rc, out, err := capture(t, c.Args)
		if rc != c.Rc || out != c.Out || err != c.Err {
			t.Errorf("%q: %d %q %q\nwant %d %q %q", c.Args, rc, out, err, c.Rc, c.Out, c.Err)
		}
	}
}

func TestWindowCommand(t *testing.T) {
	var got strings.Builder
	want := golden(t, "window.want")
	for line := range strings.Lines(want) {
		if args, ok := strings.CutPrefix(line, "> "); ok {
			_, out, _ := capture(t, strings.Fields(args))
			got.WriteString(line + out)
		}
	}
	if got.String() != want {
		t.Errorf("got\n%s\nwant\n%s", got.String(), want)
	}
	if rc, _, err := capture(t, []string{"window", "1", "2", "--goal", "NOPE"}); rc != 1 || !strings.Contains(err, "NOPE") {
		t.Errorf("unknown goal: %d %q", rc, err)
	}
	if rc, _, _ := capture(t, []string{"window", "1", "2", "--angle", "inf"}); rc != 1 {
		t.Errorf("infinite angle: %d", rc)
	}
}

func TestFitAngleCommand(t *testing.T) {
	if _, out, _ := capture(t, []string{"fit-angle", "--min", "58", "--max", "62", "--step", "1"}); out != golden(t, "fit.want") {
		t.Errorf("got\n%s", out)
	}
	for _, bad := range [][]string{{"--step", "0"}, {"--wheel-radius", "0"}, {"--step", "nan"}, {"--step", "1e-9"}} {
		if rc, _, err := capture(t, append([]string{"fit-angle"}, bad...)); rc != 1 || err == "" {
			t.Errorf("%v: %d %q", bad, rc, err)
		}
	}
}

func TestMapIsTheSameEveryTime(t *testing.T) {
	var first []byte
	for i := range 3 {
		p := filepath.Join(t.TempDir(), "m a p.png")
		if rc, out, err := capture(t, []string{"map", "-o", p}); rc != 0 || strings.TrimSpace(out) != p {
			t.Fatalf("%d %q %q", rc, out, err)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = b
		} else if string(b) != string(first) {
			t.Fatal("two maps differ")
		}
	}
	if rc, _, err := capture(t, []string{"map", "-o", filepath.Join(t.TempDir(), "x.zzz")}); rc != 1 || err == "" {
		t.Errorf("unknown extension: %d %q", rc, err)
	}
}

func TestConstantsThatAreMissing(t *testing.T) {
	m := New("SHOT_LAUNCH_ANGLE_DEGREES = 59", "")
	if _, err := m.NewFlight(FlightOptions{Angle: 60, Exit: 11}); err == nil {
		t.Error("no SHOT_RISE_INCHES and no error")
	}
	if _, err := m.Cell("RED_SCORING"); err == nil {
		t.Error("no goals and no error")
	}
	if _, _, err := m.FlywheelTable(); err == nil {
		t.Error("no table and no error")
	}
	if v, err := m.Constant("SHOT_DRAG_COEFF", 0.5); v != 0.5 || err != nil {
		t.Error(v, err)
	}
}

func TestOneModelFromManyGoroutines(t *testing.T) {
	m := testModel(t)
	c := NewCell("", 59.25, 87.47)
	want, _ := testModel(t).Window(c, 40, 120)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if w, err := m.Window(c, 40, 120); err != nil || w != want {
				t.Error(w, err)
			}
		})
	}
	wg.Wait()
}
