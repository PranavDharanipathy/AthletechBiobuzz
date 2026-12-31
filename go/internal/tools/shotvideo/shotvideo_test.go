package shotvideo

import (
	"encoding/binary"
	"image/png"
	"math"
	"math/cmplx"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// numpy: default_rng(1).random(3)
func TestRNGIsNumpys(t *testing.T) {
	r := newRNG(1)
	for _, want := range []float64{0.5118216247002567, 0.9504636963259353, 0.14415961271963373} {
		if got := r.float(); got != want {
			t.Errorf("got %v want %v", got, want)
		}
	}
}

func TestOnsetsFindClicks(t *testing.T) {
	clicks := []float64{1.0, 2.5, 4.2}
	x := make([]float64, 6*rate)
	seed := uint32(1)
	for i := range x {
		seed = seed*1664525 + 1013904223
		x[i] = (float64(seed>>16)/65535 - 0.5) * 0.002
	}
	for _, at := range clicks {
		for i := 0; i < rate/20; i++ {
			x[int(at*rate)+i] += 0.5 * math.Exp(-float64(i)/(0.008*rate)) * math.Sin(2*math.Pi*300*float64(i)/rate)
		}
	}
	s, err := onsets(x)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range clicks {
		if !slices.ContainsFunc(s.peaks, func(p onsetPeak) bool { return math.Abs(p.t-at) < 0.005 }) {
			t.Errorf("no onset at %v in %v", at, s.peaks)
		}
	}
}

func TestMatchFindsTheOffset(t *testing.T) {
	log := []float64{10, 13.5, 21, 22, 40}
	video := []float64{15.01, 18.49, 26, 27.02, 90}
	best, _ := matchTimes(video, log, 0.12)
	if best == nil || best.n != 4 || math.Abs(best.off-5) > 0.03 {
		t.Fatalf("got %+v", best)
	}
}

// matchTimes against the plain three-loop vote it replaces
func TestMatchLikeTheSlowVote(t *testing.T) {
	slow := func(video, log []float64, tol float64) (best, other *match) {
		var tried []match
		for _, v := range video {
			for _, l := range log {
				used := map[int]bool{}
				m := match{}
				var diffs []float64
				for _, vv := range video {
					k, near := -1, math.Inf(1)
					for j, ll := range log {
						if d := math.Abs(vv - (ll + (v - l))); !used[j] && d < near {
							k, near = j, d
						}
					}
					if k >= 0 && near <= tol {
						used[k] = true
						m.pairs = append(m.pairs, [2]float64{vv, log[k]})
						diffs = append(diffs, vv-log[k])
					}
				}
				if m.n = len(m.pairs); m.n == 0 {
					continue
				}
				m.off = median(diffs)
				for i, d := range diffs {
					diffs[i] = (d - m.off) * (d - m.off)
				}
				m.negRMS = -math.Sqrt(pairwiseSum(diffs) / float64(m.n))
				tried = append(tried, m)
			}
		}
		for i := range tried {
			if best == nil || tried[i].beats(*best) {
				best = &tried[i]
			}
		}
		for i := range tried {
			if math.Abs(tried[i].off-best.off) > 3*tol && (other == nil || tried[i].beats(*other)) {
				other = &tried[i]
			}
		}
		return
	}
	r := rand.New(rand.NewSource(4))
	for range 400 {
		log, video := make([]float64, 1+r.Intn(12)), make([]float64, 1+r.Intn(14))
		for i := range log {
			log[i] = math.Round(r.Float64()*120) / 4
		}
		for i := range video {
			video[i] = log[r.Intn(len(log))] + 7 + math.Round(r.NormFloat64()*4)/100
		}
		tol := []float64{0.05, 0.12, 0.5}[r.Intn(3)]
		b1, o1 := slow(video, log, tol)
		b2, o2 := matchTimes(video, log, tol)
		if b1.n != b2.n || b1.off != b2.off || b1.negRMS != b2.negRMS || !slices.Equal(b1.pairs, b2.pairs) || (o1 == nil) != (o2 == nil) || o1 != nil && (o1.n != o2.n || o1.off != o2.off) {
			t.Fatalf("video %v log %v tol %v\n slow %+v %+v\n fast %+v %+v", video, log, tol, b1, o1, b2, o2)
		}
	}
}

// two sounds on one ball are one match
func TestABallCountsOnce(t *testing.T) {
	best, _ := matchTimes([]float64{5, 5.01, 5.02}, []float64{1}, 0.12)
	if best == nil || best.n != 1 {
		t.Fatalf("%+v", best)
	}
}

func TestMagnitudesAreTheSpectrum(t *testing.T) {
	const n = 64
	r := rand.New(rand.NewSource(2))
	x, win := make([]float64, n), make([]float64, n)
	for i := range x {
		x[i], win[i] = r.NormFloat64(), r.Float64()
	}
	band, turn := make([]int, n/2+1), make([]complex128, n/2+1)
	for k := range band {
		band[k], turn[k] = k, cmplx.Exp(complex(0, -2*math.Pi*float64(k)/n))
	}
	out := make([]float64, len(band))
	newFFT(n/2).magnitudes(x, win, band, make([]complex128, n/2), turn, out)
	for k, got := range out {
		var want complex128
		for i := range x {
			want += complex(x[i]*win[i], 0) * cmplx.Exp(complex(0, -2*math.Pi*float64(k*i)/n))
		}
		if math.Abs(cmplx.Abs(want)-got) > 1e-12 {
			t.Errorf("bin %d: %v want %v", k, got, cmplx.Abs(want))
		}
	}
}

// past 6.5 sigma phi is cut short: it must be the number the whole formula gives
func TestPhiTails(t *testing.T) {
	full := func(x float64) float64 {
		z := math.Abs(x / math.Sqrt2)
		u := 1 / (1 + 0.3275911*z)
		e := 1 - u*(0.254829592+u*(-0.284496736+u*(1.421413741+u*(-1.453152027+u*1.061405429))))*math.Exp(-z*z)
		return 0.5 * (1 + math.Copysign(e, x))
	}
	for x := -20.0; x <= 20; x += 0.001 {
		if phi(x) != full(x) {
			t.Fatalf("%v: %v want %v", x, phi(x), full(x))
		}
	}
	if phi(math.Inf(1)) != 1 || phi(math.Inf(-1)) != 0 || !math.IsNaN(phi(math.NaN())) {
		t.Fatal("ends")
	}
}

// a fit that comes out as not-a-number must never reach the robot's table
func TestNoAnswerWritesNothing(t *testing.T) {
	table := flyTable{distances: []float64{40, 50, 60}, velocities: []float64{1450, 1460, 1500}, degree: 2, tolerance: 4}
	line, err := table.poly()
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(shooterPath())
	var used []fitBall
	for i := range 10 {
		used = append(used, fitBall{d: 45 + float64(i), v: 1455, wt: 1, slow: 0.05, fast: 0.05, out: "score"})
	}
	used[3].wt = math.NaN()
	knobs := fitKnobs{w: 20, sigma: 10, spread: 12, trust: 10, priorOffset: 25, priorSlope: 1, maxStep: 25, minChange: 3}
	if err := fitTable(true, []string{"x"}, used, table, line, []float64{0.5, 1}, knobs); err == nil {
		t.Fatal("no error")
	}
	if after, _ := os.ReadFile(shooterPath()); string(after) != string(before) {
		t.Fatal("ShooterConstants.java changed")
	}
}

func TestReviewJSONLikePython(t *testing.T) {
	v, err := decodeJSON([]byte(`{"b": 1.50, "a": [NaN, -Infinity, 1E400, 1e3, -0, 12345678901234567890, "\u00e9\ud83d\ude00\n", {}, [], null, true], "b": 2e-7}`))
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "b": 2e-07,
  "a": [
    NaN,
    -Infinity,
    Infinity,
    1000.0,
    0,
    12345678901234567890,
    "\u00e9\ud83d\ude00\n",
    {},
    [],
    null,
    true
  ]
}`
	if got := dumps(v); got != want {
		t.Fatal(got)
	}
	for _, bad := range []string{"", "{", "[1,]", `{"a" 1}`, `{"a": 1} x`, `"a`, "01", "+1", "nul"} {
		if v, err := decodeJSON([]byte(bad)); err == nil {
			t.Errorf("%q read as %v", bad, v)
		}
	}
}

// a spreadsheet's BOM, bare \n and a short row
func TestShotsFromASpreadsheet(t *testing.T) {
	name := filepath.Join(t.TempDir(), "r")
	if err := os.MkdirAll(name, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shotsPath(name), []byte("\ufeffball,run,log_t\n\nR1B01,a,1.5\nR1B02,b\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	rows, err := readShots(name)
	if err != nil || len(rows) != 2 || rows[0]["ball"] != "R1B01" || rows[1]["log_t"] != "" {
		t.Fatalf("%v %v", rows, err)
	}
}

func TestPNGKeepsEveryPixel(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	for _, size := range [][2]int{{1, 1}, {7, 64}, {33, 65}, {120, 200}} {
		c := newCanvas(size[0], size[1], 9, 200, 30)
		for range size[0] * size[1] / 2 {
			c.set(r.Intn(c.w), r.Intn(c.h), rgb{byte(r.Int()), byte(r.Int()), byte(r.Int())})
		}
		path := filepath.Join(t.TempDir(), "a.png")
		if err := c.save(path); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		im, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(size, err)
		}
		for y := range c.h {
			for x := range c.w {
				a, b, d, _ := im.At(x, y).RGBA()
				i := (y*c.w + x) * 4
				if byte(a>>8) != c.pix[i] || byte(b>>8) != c.pix[i+1] || byte(d>>8) != c.pix[i+2] {
					t.Fatal(size, x, y)
				}
			}
		}
	}
}

// a dead encoder reads 0, not -0
func TestContactSpeedOfADeadEncoder(t *testing.T) {
	x, y := []float64{1, 1.03, 1.06, 1.09, 1.12}, make([]float64, 5)
	if got := ff(contactSpeed(x, y, 4), 0); got != "0" {
		t.Fatal(got)
	}
	for i := range y {
		y[i] = 1400 + 20*float64(i)
	}
	if got := contactSpeed(x, y, 4); math.Abs(got-1480) > 1e-9 {
		t.Fatal(got)
	}
}

// events out of order, two at the same instant, a record cut off at the end
func TestTemporalLogOrder(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "keys.tsv"), []byte("id\tkind\tname\tlabels\r\n7\tvar\ta.b\t0=OFF|1=ON\r\n+8\tvar\tx\t\r\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	for _, e := range []struct {
		ns  int64
		key uint32
		v   float64
	}{{3e9, 7, 1}, {1e9, 7, 2}, {2e9, 9, 3}, {1e9, 7, 4}} {
		raw = binary.LittleEndian.AppendUint64(raw, uint64(e.ns))
		raw = binary.LittleEndian.AppendUint32(raw, e.key)
		raw = binary.LittleEndian.AppendUint32(raw, 0)
		raw = binary.LittleEndian.AppendUint64(raw, math.Float64bits(e.v))
	}
	if err := os.WriteFile(filepath.Join(dir, "events.bin"), append(raw, 1, 2, 3), 0o666); err != nil {
		t.Fatal(err)
	}
	tl, err := openTemporal(dir)
	if err != nil {
		t.Fatal(err)
	}
	at, v := tl.series(7)
	if tl.n != 4 || !slices.Equal(at, []float64{1, 1, 3}) || !slices.Equal(v, []float64{2, 4, 1}) || len(tl.keys) != 1 || tl.keys[7].labels[1] != "ON" {
		t.Fatal(tl.n, at, v, tl.keys)
	}
}

func TestViewsMerge(t *testing.T) {
	view := func(review, outcome, conf string) row {
		return row{"run": "a", "log_t": "5.000", "review": review, "outcome": outcome, "conf": conf, "note": ""}
	}
	out, err := mergePovs([]row{view("x", "score", "0.5"), view("y", "score", "0.5"), view("z", "unknown", "1")})
	if err != nil || len(out) != 1 || out[0]["conf"] != "0.75" {
		t.Fatalf("%v %v", out, err)
	}
	// sure both ways: nothing left to say
	if out, _ = mergePovs([]row{view("x", "score", "1"), view("y", "short", "1")}); len(out) != 0 {
		t.Fatalf("%v", out)
	}
}

func TestCSVRoundTrip(t *testing.T) {
	recs := parseCSV("a,b\r\n\"x, \"\"y\"\"\",\"two\r\nlines\"\r\n,\r\n")
	want := [][]string{{"a", "b"}, {`x, "y"`, "two\r\nlines"}, {"", ""}}
	if !slices.EqualFunc(recs, want, slices.Equal[[]string]) {
		t.Fatalf("%q", recs)
	}
}

func TestPictureSaves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "frames", "a.png")
	if err := tile([]labeled{{"v 1.00", newCanvas(100, 60, 1, 2, 3)}}, 4, path); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	im, err := png.Decode(f)
	if err != nil || im.Bounds().Dx() != 400 || im.Bounds().Dy() != 60 {
		t.Fatal(err, im.Bounds())
	}
}
