package flywheelfit

import (
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/tools/flywheelfit/np"
)

// testdata/tree: cuts of three real runs. python.json and *.txt: what tools/flywheel_fit.py said about them (with its 6 bounds for 7 terms put right).
// FLYWHEELFIT_GOLDEN + BB_ROOT check another set of runs the same way.
var golden = os.Getenv("FLYWHEELFIT_GOLDEN")

func TestMain(m *testing.M) {
	everyRow = true
	if golden == "" {
		golden = "testdata/python.json"
		dir, err := os.MkdirTemp("", "flywheelfit")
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
	os.Exit(m.Run())
}

type want struct {
	Run, Note, What string
	Low, Pos, Tu    float64
	Rows, Good      int
	Segs            [][3]float64
	Model, Code     []float64
	Rms, Held, Hold float64
	Why             []string
	Free            [][][5]any
	Errors          []map[string][]float64
	Open            [][2]float64
	Bursts          []*[2][]float64
}

type checker struct {
	*testing.T
	worst float64
}

func (c *checker) near(what string, got, want float64) {
	c.Helper()
	off := math.Abs(got-want) / math.Max(1e-3, math.Abs(want))
	c.worst = math.Max(c.worst, off)
	if !(off <= 1e-9) {
		c.Errorf("%s: %.17g, Python %.17g", what, got, want)
	}
}

func (c *checker) all(what string, got, want []float64) {
	c.Helper()
	if len(got) != len(want) {
		c.Errorf("%s: %d numbers, Python %d", what, len(got), len(want))
		return
	}
	for i := range got {
		c.near(what, got[i], want[i])
	}
}

// all to 1e-9 of themselves, but the five in volts to at least 1e-9 V:
// a last-digit change of the counts already moves Python's own friction terms by 7e-11..1.4e-9 V, a lot of a term that came out near 0
func (c *checker) model(got [7]float64, want []float64) {
	c.Helper()
	c.all("accel, kv", got[:2], want[:2])
	for i, v := range got[2:] {
		if off := math.Abs(v-want[2+i]) / math.Max(1, math.Abs(want[2+i])); !(off <= 1e-9) {
			c.Errorf("%s: %.17g, Python %.17g", names[2+i], v, want[2+i])
		}
	}
}

func TestNumbersMatchPython(t *testing.T) {
	raw, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	var runs []want
	if err := json.Unmarshal(raw, &runs); err != nil {
		t.Fatal(err)
	}
	for _, w := range runs {
		t.Run(w.Run, func(t *testing.T) {
			c := &checker{T: t}
			d, err := load(w.Run)
			if err != nil {
				t.Fatal(err)
			}
			good := 0
			for _, g := range d.good {
				if g {
					good++
				}
			}
			if d.note != w.Note || len(d.t) != w.Rows || good != w.Good {
				t.Errorf("%q %d rows %d good, Python %q %d %d", d.note, len(d.t), good, w.Note, w.Rows, w.Good)
			}
			c.near("low share", d.lowShare, w.Low)
			c.near("pos", d.pos[len(d.pos)-1], w.Pos)
			c.near("tu", d.tu[len(d.tu)-1], w.Tu)
			segs, what := d.fitSegments(false)
			if what != w.What || len(segs) != len(w.Segs) {
				t.Fatalf("%d segments of %s, Python %d of %s", len(segs), what, len(w.Segs), w.What)
			}
			for i, s := range segs {
				c.all("segment", []float64{float64(s.a), float64(s.b), s.w0}, w.Segs[i][:])
			}
			code, err := codeModel()
			if err != nil {
				t.Fatal(err)
			}
			v := code.m.values()
			c.all("code model", v[:], w.Code)
			use := code.m
			if w.Model != nil {
				j := judge(d, segs)
				v := j.m.values()
				c.model(v, w.Model)
				c.near("rms", j.rms, w.Rms)
				c.near("held out rms", j.held, w.Held)
				c.near("hold volts", holdVolts(&j.m, 1500), w.Hold)
				if strings.Join(j.why, "|") != strings.Join(w.Why, "|") {
					t.Errorf("why %q, Python %q", j.why, w.Why)
				}
				use = j.m
			}
			for h, horizon := range horizons {
				free := d.freeWindows(d.good, horizon)
				if len(free) != len(w.Free[h]) {
					t.Fatalf("%d windows of %g s, Python %d", len(free), horizon, len(w.Free[h]))
				}
				for i, s := range free {
					p := w.Free[h][i]
					c.all("window", []float64{float64(s.a), float64(s.b), s.w0, s.w1}, []float64{p[0].(float64), p[1].(float64), p[2].(float64), p[3].(float64)})
					if s.regime != p[4].(string) {
						t.Errorf("window %d is %s, Python %s", i, s.regime, p[4])
					}
				}
				by := windowErrors(&code.m, free)
				if len(by.keys) != len(w.Errors[h]) {
					t.Errorf("regimes %v, Python has %d", by.keys, len(w.Errors[h]))
				}
				for k, e := range w.Errors[h] {
					// a difference of two speeds, so against the speed
					for i := range e {
						if off := math.Abs(by.e[k][i] - e[i]); off > 1e-6 {
							t.Errorf("%s error %.17g, Python %.17g", k, by.e[k][i], e[i])
						}
					}
				}
			}
			bursts := d.openings()
			if len(bursts) != len(w.Open) {
				t.Fatalf("%d openings, Python %d", len(bursts), len(w.Open))
			}
			for i, b := range bursts {
				c.all("opening", b[:], w.Open[i][:])
			}
			for k, r := range d.balls(&use, bursts) {
				p := w.Bursts[k]
				if r.ok != (p != nil) {
					t.Errorf("burst %d read: %v, Python %v", k, r.ok, p != nil)
				}
				if r.ok && p != nil {
					c.all("ball times", r.taus, p[0])
					c.all("ball drops", r.drops, p[1])
				}
			}
			t.Logf("largest relative difference %.2g", c.worst)
		})
	}
}

// stdout, stderr and exit code of one command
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
	var text [2]string
	for i, f := range files {
		f.Seek(0, io.SeekStart)
		raw, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		s := strings.ReplaceAll(string(raw), logdirs.Root(), "<ROOT>")
		text[i] = strings.ReplaceAll(s, "\\", "/")
	}
	return text[0], text[1], code
}

func TestTextMatchesPython(t *testing.T) {
	if golden != "testdata/python.json" {
		t.Skip("only for the runs in testdata")
	}
	old, two, tele := "20280610-002815-FlywheelAutotuner", "20280629-175114-FlywheelAutotuner", "20280612-004738-BlueTeleOp"
	for _, c := range []struct {
		file string
		code int
		args []string
	}{
		{"fit", 0, []string{"fit", old, two}},
		{"fit-all", 0, []string{"fit", "--no-save", "--all", old}},
		{"compare", 0, []string{"compare", old, two, tele}},
		{"balls", 0, []string{"balls", "--model", "054720", tele}},
		{"balls-own", 0, []string{"balls", old, tele}},
		{"balls-none", 1, []string{"balls", two, tele}},
		{"missing", 1, []string{"fit", "--no-save", two, "nosuchrun", tele}},
	} {
		t.Run(c.file, func(t *testing.T) {
			raw, err := os.ReadFile("testdata/" + c.file + ".txt")
			if err != nil {
				t.Fatal(err)
			}
			want := logdirs.Universal(string(raw))
			for range 5 {
				out, errs, code := command(t, c.args...)
				if got := out + errs; got != want || code != c.code {
					t.Fatalf("exit %d\n%s\nPython, exit %d:\n%s", code, got, c.code, want)
				}
			}
		})
	}
	for _, run := range []string{old, two} {
		want, err := os.ReadFile("testdata/" + run + ".properties")
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(outDir(), run+".properties"))
		if err != nil || string(got) != logdirs.Universal(string(want)) {
			t.Errorf("%s.properties: %v\n%s\nPython:\n%s", run, err, got, want)
		}
	}
}

func TestArguments(t *testing.T) {
	for _, c := range []struct {
		code int
		err  string
		args []string
	}{
		{2, "the following arguments are required: cmd", nil},
		{2, "invalid choice: 'x'", []string{"x"}},
		{2, "the following arguments are required: runs", []string{"fit"}},
		{2, "the following arguments are required: runs", []string{"fit", "--all"}},
		{2, "unrecognized arguments: --bogus", []string{"fit", "a", "--bogus"}},
		{2, "unrecognized arguments: b", []string{"fit", "a", "--all", "b"}},
		{2, "argument --model: expected one argument", []string{"balls", "a", "--model"}},
		{2, "unrecognized arguments: --all --bogus", []string{"--all", "fit", "a", "--bogus"}},
		{1, "no run like '-9'", []string{"fit", "--no-save", "-9"}},
		{0, "", []string{"fit", "-h"}},
		{0, "", []string{"--help"}},
	} {
		_, errs, code := command(t, c.args...)
		if code != c.code || !strings.Contains(errs, c.err) {
			t.Errorf("%q: exit %d, %q; want %d, %q", c.args, code, errs, c.code, c.err)
		}
	}
}

// the same run in other clothes reads the same
func TestLogForms(t *testing.T) {
	const name = "20280610-002815-FlywheelAutotuner"
	src := filepath.Join(logdirs.Runs(), name)
	want, err := load(src)
	if err != nil {
		t.Fatal(err)
	}
	frames, err := logdirs.ReadBytes(filepath.Join(src, "frames.bin"))
	if err != nil {
		t.Fatal(err)
	}
	lines, err := logdirs.Lines(filepath.Join(src, "channels.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	write := func(folder, eol string, frames []byte) string {
		dir := filepath.Join(t.TempDir(), folder)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for f, b := range map[string][]byte{"channels.tsv": []byte(strings.Join(lines, eol) + eol), "frames.bin": frames} {
			if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	for what, dir := range map[string]string{
		"CRLF, plain, a space and é in the path": write("mein é log/"+name, "\r\n", frames),
		"half a row at the end":                  write("cut/"+name, "\n", append(append([]byte(nil), frames...), 1, 2, 3)),
		"a slash at the end":                     src + "/",
	} {
		d, err := load(dir)
		if err != nil {
			t.Errorf("%s: %v", what, err)
			continue
		}
		if d.name != want.name || d.auto != want.auto || len(d.t) != len(want.t) || d.pos[len(d.pos)-1] != want.pos[len(want.pos)-1] {
			t.Errorf("%s: reads differently: %s %v %d rows", what, d.name, d.auto, len(d.t))
		}
	}
	if _, err := load(write("empty/"+name, "\n", nil)); err == nil {
		t.Error("a run with no rows loaded")
	}
	if _, err := load(filepath.Join(t.TempDir())); err == nil {
		t.Error("an empty folder loaded")
	}
}

func TestSolvers(t *testing.T) {
	c := &checker{T: t}
	x, ok := np.Solve([][]float64{{0, 2, 1}, {1, -2, -3}, {-1, 1, 2}}, []float64{-8, 0, 3})
	if !ok {
		t.Fatal("singular")
	}
	c.all("solve", x, []float64{-4, -5, 2})
	if _, ok := np.Solve([][]float64{{1, 2}, {2, 4}}, []float64{1, 2}); ok {
		t.Error("a singular matrix was solved")
	}
	// two equal columns: the least-norm answer shares the weight
	c.all("lstsq", np.Lstsq([][]float64{{1, 1, 1}, {1, 1, 1}}, []float64{2, 2, 2}), []float64{1, 1})
	q := np.Q([][]float64{{3, 4, 0}, {1, 2, 5}})
	c.near("q length", q[1][0]*q[1][0]+q[1][1]*q[1][1]+q[1][2]*q[1][2], 1)
	c.near("q right angle", 1+q[0][0]*q[1][0]+q[0][1]*q[1][1]+q[0][2]*q[1][2], 1)
}
