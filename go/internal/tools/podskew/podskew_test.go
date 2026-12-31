package podskew

import (
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/robotlog"
)

// testdata/tree: thinned real runs and a made-up hang. *.txt: what tools/pod_skew.py said about them.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "podskew")
	if err == nil {
		err = os.CopyFS(dir, os.DirFS("testdata/tree"))
	}
	if err != nil {
		panic(err)
	}
	os.Setenv("BB_ROOT", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func command(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	files := [2]*os.File{}
	for i := range files {
		f, err := os.Create(filepath.Join(t.TempDir(), "out"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		files[i] = f
	}
	out, errs := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = files[0], files[1]
	code := run(args)
	os.Stdout, os.Stderr = out, errs
	var got [2]string
	for i, f := range files {
		f.Seek(0, io.SeekStart)
		raw, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		got[i] = string(raw)
	}
	return got[0], got[1], code
}

func TestMatchesPython(t *testing.T) {
	for _, c := range []struct {
		file string
		code int
		args []string
	}{
		{"all", 0, nil},
		{"real", 0, []string{"--to", "20280613"}},
		{"one", 0, []string{"--from=20280612", "--t", "20280612"}},
		{"still", 0, []string{"--from", "20280614"}},
		{"none", 1, []string{"--from", "2029"}},
	} {
		raw, err := os.ReadFile("testdata/" + c.file + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		want := logdirs.Universal(string(raw))
		for range 20 {
			if out, errs, code := command(t, c.args...); out != want || errs != "" || code != c.code {
				t.Fatalf("%s: exit %d %s\n%s\nPython:\n%s", c.file, code, errs, out, want)
			}
		}
	}
}

func TestArguments(t *testing.T) {
	for _, c := range []struct {
		code int
		err  string
		args []string
	}{
		{0, "", []string{"-h"}},
		{2, "unrecognized arguments: x", []string{"x"}},
		{2, "unrecognized arguments: --bogus", []string{"--bogus"}},
		{2, "argument --from: expected one argument", []string{"--from"}},
	} {
		if _, errs, code := command(t, c.args...); code != c.code || !strings.Contains(errs, c.err) {
			t.Errorf("%q: exit %d, %q", c.args, code, errs)
		}
	}
}

func TestBrokenRun(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "20280701-000000-RedTeleOp"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, err := report(dir, "20280611", "20991231"); code != 1 || err == nil {
		t.Errorf("an empty run folder: exit %d, %v", code, err)
	}
	if code, err := report(filepath.Join(dir, "nothere"), "2", "3"); code != 1 || err == nil {
		t.Errorf("no log folder: exit %d, %v", code, err)
	}
}

// a pose the Pinpoint lost: that interval is left out (the Python stopped with an SVD error)
func TestLostPose(t *testing.T) {
	r := &robotlog.Run{Index: map[string]int{}, N: 5}
	for k, n := range []string{"time.t", "shooter.relocalizations", "pose.x", "pose.y", "pose.heading"} {
		r.Index[n] = k
	}
	for i := range 90 {
		x := 130.0
		if i == 45 {
			x = math.NaN()
		}
		r.Data = append(r.Data, float64(i), float64((i+10)/30), x, 134, 90)
		r.Rows++
	}
	rows, err := intervals(r)
	if err != nil || len(rows) != 1 {
		t.Errorf("%d intervals, want 1 of 2: %v", len(rows), err)
	}
}

// a known leak comes back
func TestFindsLeak(t *testing.T) {
	const leak = 0.03
	var rows []interval
	for i := range 12 {
		a := float64(i)
		x, y := 300*math.Sin(a), 500+100*math.Cos(3*a)
		rows = append(rows, interval{err: [2]float64{leak * x, leak * y}, lf: [2]float64{x, 0}, fl: [2]float64{0, y}, path: 1000})
	}
	if s := fit(used{0.01, 0.002}, rows); !strings.Contains(s, "shared leak each way +0.0300 +- 0.0000") || !strings.Contains(s, "-> total 0.0720 (now 0.0120)\n") {
		t.Error(s)
	}
}
