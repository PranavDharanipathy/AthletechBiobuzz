package shottable

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"biobuzz/internal/repo"
)

// every .want, args.json and ShotLaunchGrid.txt is tools/shot_table.py's own output on fieldgeometry's testdata constants

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "shottable")
	if err != nil {
		panic(err)
	}
	os.Setenv("BB_ROOT", dir)
	put := func(from, to string) {
		text, err := os.ReadFile(from)
		if err != nil {
			panic(err)
		}
		os.MkdirAll(filepath.Dir(to), 0o755)
		if err := os.WriteFile(to, text, 0o644); err != nil {
			panic(err)
		}
	}
	put("../fieldgeometry/testdata/shooter.txt", repo.Path(repo.TeamCode, "Constants", "ShooterConstants.java"))
	put("../fieldgeometry/testdata/field.txt", repo.Path(repo.TeamCode, "Constants", "FieldConstants.java"))
	put("testdata/ShotLaunchGrid.txt", gridFile())
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func capture(t *testing.T, args ...string) (rc int, out, err string) {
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

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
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
	if err := json.Unmarshal([]byte(read(t, "testdata/args.json")), &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		rc, out, err := capture(t, c.Args...)
		if rc != c.Rc || out != c.Out || err != c.Err {
			t.Errorf("%q: %d %q %q\nwant %d %q %q", c.Args, rc, out, err, c.Rc, c.Out, c.Err)
		}
	}
}

func TestLikePython(t *testing.T) {
	counts := "testdata/counts.csv"
	for want, args := range map[string][]string{
		"fit": {"fit", counts}, "fitangle": {"fit", counts, "--angle", "60", "--angle-sd", "2"}, "next": {"next", counts, "50"},
		"table": {"table"}, "angle": {"table", "--angle", "66", "--angle-band", "2"},
	} {
		if rc, out, err := capture(t, args...); rc != 0 || err != "" || out != read(t, "testdata/"+want+".want") {
			t.Errorf("%v: %d %s\n%s", args, rc, err, out)
		}
	}
}

func TestGrid(t *testing.T) {
	rc, out, err := capture(t, "grid")
	if rc != 0 || err != "" || out != read(t, "testdata/grid.want")+"wrote "+gridFile()+"\n" {
		t.Errorf("%d %s\n%s", rc, err, out)
	}
	if read(t, gridFile()) != read(t, "testdata/ShotLaunchGrid.txt") {
		t.Error("ShotLaunchGrid.java isn't the Python's")
	}
}

func counted(t *testing.T, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "c ö unts.csv")
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCountsFiles(t *testing.T) {
	want := read(t, "testdata/fit.want")
	plain := read(t, "testdata/counts.csv")
	for name, text := range map[string]string{
		"crlf": strings.ReplaceAll(plain, "\n", "\r\n"), "cr": strings.ReplaceAll(plain, "\n", "\r"), "no last newline": strings.TrimSpace(plain),
		"bom": "\ufeff" + plain, "blank lines": strings.ReplaceAll(plain, "\n", "\n\n"), "more columns": strings.Replace(strings.ReplaceAll(plain, "\n", ",x\n"), ",x", ",note", 1),
	} {
		if rc, out, err := capture(t, "fit", counted(t, text)); rc != 0 || out != want {
			t.Errorf("%s: %d %s", name, rc, err)
		}
	}
	head := "distance,wheel,short,in,long\n"
	for text, want := range map[string]string{
		"distance,wheel\n45,1400\n":    "KeyError('short')",
		head + "45,1400,1\n":           "TypeError(\"float() argument must be a string or a real number, not 'NoneType'\")",
		head + "45,1400,1,x,1\n":       "ValueError(\"could not convert string to float: 'x'\")",
		head + "45,14'5,1,x,1\n":       `ValueError('could not convert string to float: "14\'5"')`,
		head + "20,1400,1,2,1\n":       "bad row: distance 20.0 wheel 1400.0 counts 1.0/2.0/1.0",
		head + "45,0,1,2,1\n":          "bad row",
		head + "45,1400,1,-2,1\n":      "bad row",
		head + "45,1400,1,nan,1\n":     "bad row",
		"distance;wheel;in\n45;1;2;\n": "KeyError('distance')",
	} {
		if rc, out, err := capture(t, "fit", counted(t, text)); rc != 1 || out != "" || !strings.Contains(err, want) {
			t.Errorf("%q: %d %q", text, rc, err)
		}
	}
	if rc, _, err := capture(t, "fit", "nofile.csv"); rc != 1 || !strings.Contains(err, "FileNotFoundError(2, 'No such file or directory')") {
		t.Error(rc, err)
	}
	if rc, _, err := capture(t, "fit", t.TempDir()); rc != 1 || !strings.Contains(err, "PermissionError(13, 'Permission denied')") {
		t.Error(rc, err)
	}
}

// a table with a hole never prints FLYWHEEL_ lines somebody could paste
func TestNoNaNForTheRobot(t *testing.T) {
	rc, out, err := capture(t, "table", "--angle", "40")
	if rc != 1 || !strings.Contains(out, "no shot goes in") || strings.Contains(out, "FLYWHEEL_") || !strings.Contains(err, "33 in") {
		t.Error(rc, out, err)
	}
	for _, args := range [][]string{{"table", "--angle", "66", "--eta", "0"}, {"table", "--angle", "66", "--eta-band", "0.485"},
		{"fit", "testdata/counts.csv", "--angle", "60", "--angle-sd", "0"}, {"next", "testdata/counts.csv", "nan"}} {
		if rc, out, err := capture(t, args...); rc != 1 || out != "" || err == "" {
			t.Error(args, rc, out, err)
		}
	}
}

func TestBrokenGrid(t *testing.T) {
	good := read(t, gridFile())
	defer os.WriteFile(gridFile(), []byte(good), 0o644)
	for _, text := range []string{"", good[:len(good)/2], strings.Replace(good, "}},", "}, {1.0}},", 1), strings.Replace(good, "LAUNCH", "x", 1)} {
		if err := os.WriteFile(gridFile(), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := NewFit(math.NaN(), cadSD); err == nil || !strings.Contains(err.Error(), "run grid again") {
			t.Error(len(text), err)
		}
	}
}
