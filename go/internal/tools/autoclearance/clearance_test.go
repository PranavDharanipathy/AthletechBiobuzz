package autoclearance

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"biobuzz/internal/repo"
	"biobuzz/internal/tools/fieldgeometry/py"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "autoclearance")
	if err != nil {
		panic(err)
	}
	os.Setenv("BB_ROOT", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func put(t *testing.T, color, text string) {
	t.Helper()
	p := repo.Path(repo.TeamCode, "Constants", "Autos", color+"TwoTipGardenConstants.java")
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// .want = tools/auto_clearance.py on the .txt constants
func TestLikePython(t *testing.T) {
	for color, name := range map[string]string{"red": "Red", "blue": "Blue"} {
		for _, eol := range []string{"\n", "\r\n"} {
			put(t, name, strings.ReplaceAll(read(t, color+".txt"), "\n", eol))
			var out bytes.Buffer
			if bad, err := run(&out, color); bad != 0 || err != nil || out.String() != read(t, color+".want") {
				t.Errorf("%s: %d %v\n%s", color, bad, err, out.String())
			}
		}
	}
}

// a creep backs out in 0.25 in steps and the first 2.5 in don't count: an ulp in cos or sin moves where the check starts. want = the Python's
func TestStepsThatAddUpToTheCutoff(t *testing.T) {
	for _, c := range []struct {
		h, creep float64
		want     string
	}{
		{180, 5.0, "closest  3.08 in (wall at t 0.50)"},
		{180, 12.0, "closest -3.92 in (wall at t 0.21)"},
		{90, 5.0, "closest 11.40 in (wall at t 0.50)"},
		{90, 12.0, "closest 11.40 in (wall at t 0.21)"},
		{181.7, 5.0, "closest  3.11 in (wall at t 0.55)"},
		{181.7, 12.0, "closest -4.08 in (wall at t 0.21)"},
		{-88.3, 5.0, "closest 11.18 in (wall at t 1.00)"},
		{-88.3, 12.0, "closest 11.18 in (wall at t 1.00)"},
		{93.25, 5.0, "closest 10.52 in (wall at t 0.55)"},
		{93.25, 12.0, "closest 10.11 in (wall at t 0.21)"},
		{177.75, 5.0, "closest  2.92 in (wall at t 0.53)"},
		{177.75, 12.0, "closest -3.95 in (wall at t 0.23)"},
		{-1.6, 5.0, "closest  9.35 in (Red HIVE leg at t 0.50)"},
		{-1.6, 12.0, "closest  2.36 in (Red HIVE leg at t 0.21)"},
		{2.45, 5.0, "closest  9.80 in (Red HIVE leg at t 0.53)"},
		{2.45, 12.0, "closest  2.72 in (Red HIVE leg at t 0.21)"},
	} {
		stage := pose{20.47, 47, c.h}
		touch := pose{20.47 + float64(c.creep*py.Cos(py.Radians(c.h))), 47 + float64(c.creep*py.Sin(py.Radians(c.h))), c.h}
		var out bytes.Buffer
		check(&out, "back out", touch, nil, stage, fiarmDownReach, true, true, true, nil)
		if !strings.Contains(out.String(), c.want) {
			t.Errorf("%v %v: %s, want %s", c.h, c.creep, out.String(), c.want)
		}
	}
}

func TestHits(t *testing.T) {
	red := read(t, "red.txt")
	put(t, "Red", strings.Replace(red, "LANE_START = {", "LANE_START = {-9+", 1))
	if _, err := run(&bytes.Buffer{}, "red"); err == nil {
		t.Error("read a number that isn't one")
	}
	put(t, "Red", strings.Replace(red, "PARK = {17.15,", "PARK = {5,", 1))
	var out bytes.Buffer
	if bad, err := run(&out, "RED"); bad != 1 || err != nil || !strings.Contains(out.String(), "HIT") {
		t.Errorf("parked in the wall: %d %v\n%s", bad, err, out.String())
	}
	put(t, "Red", strings.ReplaceAll(red, "AUTO_LIMIT_SECONDS", "X"))
	if _, err := run(&bytes.Buffer{}, "red"); err == nil || !strings.Contains(err.Error(), "AUTO_LIMIT_SECONDS") {
		t.Errorf("missing constant: %v", err)
	}
	if _, err := run(&bytes.Buffer{}, "green"); err == nil {
		t.Error("green")
	}
}

func TestShapes(t *testing.T) {
	square := []point{{0, 0}, {2, 0}, {2, 2}, {0, 2}}
	for _, c := range []struct {
		poly []point
		want float64
	}{
		{[]point{{5, 0}, {6, 0}, {6, 2}, {5, 2}}, 3},
		{[]point{{5, 6}, {6, 6}, {6, 7}, {5, 7}}, 5},
		{[]point{{1, 1}, {6, 1}, {6, 7}, {1, 7}}, 0},
		{[]point{{-9, -9}, {9, -9}, {9, 9}, {-9, 9}}, 0},
	} {
		if d := clearance(square, c.poly); d != c.want {
			t.Errorf("%v: %v want %v", c.poly, d, c.want)
		}
	}
	for _, c := range [][3]float64{{-90, 0, 90}, {90, -90, -180}, {-90, 90, -180}, {170, -170, 20}, {0, 540, -180}, {10, 10, 0}} {
		if d := turn(c[0], c[1]); d != c[2] {
			t.Errorf("turn %v = %v", c, d)
		}
	}
}
