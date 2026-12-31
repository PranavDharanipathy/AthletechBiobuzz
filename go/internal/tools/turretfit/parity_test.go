package turretfit

import (
	"compress/gzip"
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

// testdata/tree: cuts of real turret logs and made-up TeleOps for the export. The rest: what tools/turret_fit.py said about them.
func TestMain(m *testing.M) {
	if os.Getenv("TURRETFIT_REAL") != "" {
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "turretfit")
	if err == nil {
		err = os.CopyFS(dir, os.DirFS("testdata/tree"))
	}
	if err == nil {
		err = os.MkdirAll(filepath.Join(dir, "Sim", "out"), 0o755)
	}
	if err != nil {
		panic(err)
	}
	os.Setenv("BB_ROOT", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func close9(t *testing.T, what string, got, want float64) {
	t.Helper()
	if off := math.Abs(got-want) / math.Max(1e-3, math.Abs(want)); !(off <= 1e-9) {
		t.Errorf("%s: %.17g, Python %.17g", what, got, want)
	}
}

func text(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return logdirs.Universal(string(b))
}

func TestNumbersMatchPython(t *testing.T) {
	var want struct {
		Runs    [][2]any
		Windows int
		Speeds  []float64
		Order   [][2]any
		Cost    []float64
		Fits    [][2]any
	}
	if err := json.Unmarshal([]byte(text(t, "testdata/python.json")), &want); err != nil {
		t.Fatal(err)
	}
	rs, err := runs()
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != len(want.Runs) {
		t.Fatalf("%d runs, Python %d", len(rs), len(want.Runs))
	}
	for i, r := range rs {
		if r.name != want.Runs[i][0] || float64(len(r.t)) != want.Runs[i][1] {
			t.Errorf("run %s of %d, Python %v", r.name, len(r.t), want.Runs[i])
		}
	}
	w := windows(rs)
	if len(w) != want.Windows {
		t.Fatalf("%d windows, Python %d", len(w), want.Windows)
	}
	for i := range w {
		if w[i].v != want.Speeds[i] {
			t.Errorf("window %d starts at %v, Python %v", i, w[i].v, want.Speeds[i])
		}
	}
	shuffle(newPCG(1), w)
	var train []window
	for i := range w {
		if w[i].run != want.Order[i][0] || w[i].x[0] != want.Order[i][1] {
			t.Fatalf("shuffled window %d is %s %v, Python %v", i, w[i].run, w[i].x[0], want.Order[i])
		}
		if i%2 == 0 {
			train = append(train, w[i])
		}
	}
	d := pack(train)
	for i, s := range starts {
		close9(t, "cost "+s.label, cost(s.x, d), want.Cost[i])
		p, v := nelder(func(q vec) float64 { return cost(q, d) }, s.x, s.scale, 60)
		close9(t, "fitted cost "+s.label, v, want.Fits[i][1].(float64))
		for k, x := range want.Fits[i][0].([]any) {
			close9(t, s.label+" "+names[k], p[k], x.(float64))
		}
	}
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

func TestFitMatchesPython(t *testing.T) {
	file := filepath.Join(logdirs.Root(), "Sim", "out", "turret_fit.json")
	for range 20 {
		out, errs, code := command(t, "fit", "40")
		if want := text(t, "testdata/fit.txt"); out != want || errs != "" || code != 0 {
			t.Fatalf("exit %d %s\n%s\nPython:\n%s", code, errs, out, want)
		}
		var got, want map[string]any
		if err := json.Unmarshal([]byte(text(t, file)), &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(text(t, "testdata/turret_fit.json")), &want); err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) || got["model"] != want["model"] {
			t.Errorf("%v, Python %v", got, want)
		}
		for _, n := range names {
			close9(t, n, got[n].(float64), want[n].(float64))
		}
	}
	// layout of the file, digits aside
	shape := func(s string) string {
		return strings.Map(func(r rune) rune {
			if strings.ContainsRune("0123456789.", r) {
				return -1
			}
			return r
		}, s)
	}
	if got, want := text(t, file), text(t, "testdata/turret_fit.json"); shape(got) != shape(want) {
		t.Errorf("%q, Python %q", got, want)
	}
}

func TestExportMatchesPython(t *testing.T) {
	dir := filepath.Join(logdirs.Root(), "Sim", "out", "turret-traces")
	out, errs, code := command(t, "export")
	if want := text(t, "testdata/export.txt"); out != want || errs != "" || code != 0 {
		t.Fatalf("exit %d %s\n%s\nPython:\n%s", code, errs, out, want)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("%v, %v", files, err)
	}
	f, err := os.Open("testdata/RedTeleOp.csv.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	want, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, files[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	if np.Newline == "\n" {
		want = []byte(logdirs.Universal(string(want)))
	}
	if string(raw) != string(want) {
		t.Error("the trace differs from Python's")
	}
}

// a log the robot was switched off in the middle of ends with half a number
func TestExportCutLog(t *testing.T) {
	src := filepath.Join(logdirs.Runs(), "20280601-000000-RedTeleOp")
	raw, err := logdirs.ReadBytes(filepath.Join(src, "frames.bin"))
	if err != nil {
		t.Fatal(err)
	}
	channels, err := os.ReadFile(filepath.Join(src, "channels.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(raw []byte) {
		if err := os.WriteFile(filepath.Join(dir, "frames.bin"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "channels.tsv"), channels, 0o644); err != nil {
		t.Fatal(err)
	}
	var sizes [2]int64
	for i, b := range [][]byte{raw, raw[:len(raw)-3]} {
		write(b)
		to := filepath.Join(t.TempDir(), "x.csv")
		if ok, err := trace(dir, to); !ok || err != nil {
			t.Fatalf("%d bytes: %v %v", len(b), ok, err)
		}
		s, err := os.Stat(to)
		if err != nil {
			t.Fatal(err)
		}
		sizes[i] = s.Size()
	}
	if sizes[1] >= sizes[0] || sizes[1] < sizes[0]-100 {
		t.Errorf("%d bytes whole, %d cut", sizes[0], sizes[1])
	}
	write(nil)
	if ok, err := trace(dir, filepath.Join(t.TempDir(), "x.csv")); ok || err != nil {
		t.Errorf("an empty log: %v %v", ok, err)
	}
}

func TestArguments(t *testing.T) {
	out, errs, code := command(t, "fit", "abc")
	if code != 1 || !strings.Contains(out, "autotuner model, coast") || !strings.Contains(errs, "abc") {
		t.Errorf("fit abc: exit %d, %q %q", code, out, errs)
	}
	a, _, codeA := command(t, "fit", "0")
	b, _, codeB := command(t, "0")
	if codeA != 0 || codeB != 0 || a != b {
		t.Errorf("fit 0 (%d) and 0 (%d) differ", codeA, codeB)
	}
}

func TestNewerRuns(t *testing.T) {
	write := func(folder, scale string) source {
		dir := filepath.Join(t.TempDir(), folder)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for f, s := range map[string]string{"samples.csv": "t,stage,target,position,volts\n0,1,0,0,1.5\n0.03,1,0,2,-2\n", "result.csv": "name,value\r\nticks_per_degree," + scale + "\r\n"} {
			if err := os.WriteFile(filepath.Join(dir, f), []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return source{dir: dir, auto: true}
	}
	r, err := load(write("same", "68.27"))
	if err != nil || r.skipped != "" || len(r.u) != 2 || r.u[0] != 1.5 || r.u[1] != -2 {
		t.Errorf("%+v %v", r, err)
	}
	r, err = load(write("geared", "44.4444"))
	if err != nil || r.skipped != "skipped geared: 44.44 ticks/deg, this fit is in 68.27" {
		t.Errorf("%+v %v", r, err)
	}
}

func TestSortTies(t *testing.T) {
	// numpy's order of equal costs depends on the CPU; here it's always the older vertex first, so every PC gives the same fit
	f := func(q vec) float64 {
		if q[0] > 0.5 || q[1] > 0.5 || q[2] > 0.5 {
			return 1e18
		}
		s := 0.0
		for _, x := range q {
			s += (x - 0.3) * (x - 0.3)
		}
		return s
	}
	one := vec{1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
	p, v := nelder(f, vec{}, one, 400)
	if !(v < 0.05) {
		t.Errorf("%v at %v", v, p)
	}
	for range 20 {
		if q, _ := nelder(f, vec{}, one, 400); q != p {
			t.Fatal("two runs gave two fits")
		}
	}
}

// TURRETFIT_REAL=1 BB_ROOT=<tree>: on the real logs
func BenchmarkCost(b *testing.B) {
	rs, err := runs()
	if err != nil {
		b.Fatal(err)
	}
	d := pack(windows(rs))
	b.ResetTimer()
	for b.Loop() {
		cost(baseCoast, d)
	}
}

func BenchmarkRead(b *testing.B) {
	for b.Loop() {
		rs, err := runs()
		if err != nil {
			b.Fatal(err)
		}
		windows(rs)
	}
}
