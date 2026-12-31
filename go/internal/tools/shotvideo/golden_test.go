package shotvideo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var testRoot string
var treeSource fs.FS

// the tests run on a copy of testdata/tree: a robot repo with two small runs, a temporal log and a 9 s video
func TestMain(m *testing.M) {
	here, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	dir, err := os.MkdirTemp("", "shotvideo")
	if err != nil {
		panic(err)
	}
	if testRoot, err = filepath.EvalSymlinks(dir); err != nil {
		panic(err)
	}
	treeSource = os.DirFS(filepath.Join(here, "testdata", "tree"))
	if err := os.CopyFS(testRoot, treeSource); err != nil {
		panic(err)
	}
	os.Setenv("BB_ROOT", testRoot)
	code := m.Run()
	os.RemoveAll(testRoot)
	os.Exit(code)
}

var (
	rootRx = regexp.MustCompile("ROOT[^\\s\"`]*")
	madeRx = regexp.MustCompile(`"made": "[^"]*"`)
	dateRx = regexp.MustCompile(`(?m)^- \d{4}-\d\d-\d\d`)
)

func tidy(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	for _, r := range []string{strings.ReplaceAll(testRoot, `\`, `\\`), testRoot, filepath.ToSlash(testRoot)} {
		s = strings.ReplaceAll(s, r, "ROOT")
	}
	s = rootRx.ReplaceAllStringFunc(s, func(p string) string {
		return strings.ReplaceAll(strings.ReplaceAll(p, `\\`, "/"), `\`, "/")
	})
	return dateRx.ReplaceAllString(madeRx.ReplaceAllString(s, `"made": X`), "- DATE")
}

func treeFiles(t *testing.T) map[string]string {
	out := map[string]string{}
	add := func(path string) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(testRoot, path)
		out[filepath.ToSlash(rel)] = tidy(string(data))
	}
	err := filepath.WalkDir(filepath.Join(testRoot, "tuning-data"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !strings.HasSuffix(p, ".png") {
			add(p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	add(shooterPath())
	return out
}

func runTool(argv ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	stdout, stderr = &out, &errOut
	defer func() { stdout, stderr = os.Stdout, os.Stderr }()
	code := Run(argv)
	return code, tidy(out.String()), tidy(errOut.String())
}

func firstDiff(want, got string) string {
	a, b := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := range max(len(a), len(b)) {
		x, y := "(end)", "(end)"
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return fmt.Sprintf("line %d\n want %s\n got  %s", i+1, x, y)
		}
	}
	return ""
}

// golden.json is what tools/shot_video.py printed and wrote for the same commands, one after the other. The four `fit` steps are bb's own since
// 2026-12-30: the Python moved the whole table for balls at 46-51 in, through a curve the robot does not run (TEST_LEDGER)
func TestWholeReviewLikePython(t *testing.T) {
	for _, exe := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(exe); err != nil {
			t.Skip("no " + exe)
		}
	}
	// -count=2 starts from the same tree again
	if err := os.RemoveAll(filepath.Join(testRoot, "tuning-data")); err != nil {
		t.Fatal(err)
	}
	src, err := fs.ReadFile(treeSource, "TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Constants/ShooterConstants.java")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shooterPath(), src, 0o666); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("testdata", "golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	var steps []struct {
		Args     []string
		Code     int
		Out, Err string
		Files    map[string]string
	}
	if err := json.Unmarshal(data, &steps); err != nil {
		t.Fatal(err)
	}
	t.Chdir(testRoot)
	for _, s := range steps {
		code, out, errOut := runTool(s.Args...)
		s.Err = strings.ReplaceAll(s.Err, "shot_video.py", "bb shot-video")
		if code != s.Code {
			t.Fatalf("%q: exit %d, want %d\n%s", s.Args, code, s.Code, errOut)
		}
		if d := firstDiff(s.Out, out); d != "" {
			t.Errorf("%q stdout %s", s.Args, d)
		}
		if d := firstDiff(s.Err, errOut); d != "" {
			t.Errorf("%q stderr %s", s.Args, d)
		}
		if len(s.Files) == 0 {
			continue
		}
		have := treeFiles(t)
		for name, want := range s.Files {
			if d := firstDiff(want, have[name]); d != "" {
				t.Errorf("%q %s %s", s.Args, name, d)
			}
		}
	}
	for _, c := range []struct {
		args []string
		file string
		w, h int
	}{
		{[]string{"frame", "one", "2", "--width", "192"}, "frames/frame_0002.000.png", 192, 128},
		{[]string{"sheet", "one", "--from", "1", "--to", "2", "--cols", "3", "--width", "96"}, "frames/sheet_0001.00_0002.00.png", 288, 128},
		{[]string{"motion", "one", "--roi", "0,0,1,1", "--fps", "10"}, "motion.png", 1800, 160},
	} {
		if code, _, errOut := runTool(c.args...); code != 0 {
			t.Fatalf("%q: %s", c.args, errOut)
		}
		f, err := os.Open(inFolder("one", filepath.FromSlash(c.file)))
		if err != nil {
			t.Fatal(err)
		}
		im, err := png.Decode(f)
		f.Close()
		if err != nil || im.Bounds().Dx() != c.w || im.Bounds().Dy() != c.h {
			t.Errorf("%s: %v %v", c.file, err, im.Bounds())
		}
	}
}

// args.json: command lines and what Python's argparse made of them
func TestArgumentsLikeArgparse(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "args.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Argv []string
		Want string
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := parsed(c.Argv); got != c.Want {
			t.Errorf("%q\n want %s\n got  %s", c.Argv, c.Want, got)
		}
	}
}

func parsed(argv []string) string {
	fail := func(err error) string {
		var e exit
		if errors.As(err, &e) {
			return "ERR " + e.msg[strings.LastIndex(e.msg, "shot-video"):]
		}
		var h helpExit
		errors.As(err, &h)
		return "HELP " + h.cmd
	}
	top, rest, err := parse("", []pos{{name: "cmd", nargs: 'P'}}, nil, argv)
	if err != nil {
		return fail(err)
	}
	cmd := top.list[0]
	sp, ok := specs()[cmd]
	if !ok {
		return "CHOICE " + cmd
	}
	a, more, err := parse(cmd, sp.pos, sp.opts, top.list[1:])
	if err != nil {
		return fail(err)
	}
	if rest = append(rest, more...); len(rest) > 0 {
		return "EXTRA " + strings.Join(rest, " ")
	}
	var out []string
	add := func(name string, k kind) {
		v := "-"
		switch {
		case k == flag:
			v = fmt.Sprint(a.bools[name])
		case !a.has(name):
		case k == float:
			v = repr(a.float(name, 0))
		case k == integer:
			v = fmt.Sprint(a.int(name, 0))
		case k == floatList:
			f, _ := floats(a.str(name), 0, "")
			v = reprList(f)
		default:
			v = fmt.Sprintf("%q", a.str(name))
		}
		out = append(out, name+"="+v)
	}
	for _, p := range sp.pos {
		if p.nargs != 0 {
			out = append(out, fmt.Sprintf("%s=%q", p.name, a.list))
			continue
		}
		add(p.name, p.kind)
	}
	for _, o := range sp.opts {
		add(o.name, o.kind)
	}
	sort.Strings(out)
	return "OK " + cmd + " " + strings.Join(out, ";")
}
