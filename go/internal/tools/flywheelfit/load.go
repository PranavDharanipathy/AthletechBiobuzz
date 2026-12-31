package flywheelfit

import (
	"math"
	"path/filepath"

	"biobuzz/internal/robotlog"
	"biobuzz/internal/tools/flywheelfit/np"
)

type data struct {
	name, note       string
	auto, new        bool
	p, v, raw, stage []float64
	t, tu, pos       []float64
	feeding, good    []bool
	lowShare         float64
}

func (d *data) title() string {
	if d.note != "" {
		return d.name + " [" + d.note + "]"
	}
	return d.name
}

func nanNum(x float64) float64 {
	switch {
	case math.IsNaN(x):
		return 0
	case math.IsInf(x, 1):
		return math.MaxFloat64
	case math.IsInf(x, -1):
		return -math.MaxFloat64
	}
	return x
}

func nums(x []float64) []float64 {
	for i, v := range x {
		x[i] = nanNum(v)
	}
	return x
}

func diff(x []float64) []float64 {
	out := make([]float64, len(x))
	for i := range x {
		prev := x[0]
		if i > 0 {
			prev = x[i-1]
		}
		out[i] = x[i] - prev
	}
	return out
}

func cumsum(x []float64) []float64 {
	s := 0.0
	for i, v := range x {
		if i == 0 {
			s = v
		} else {
			s += v
		}
		x[i] = s
	}
	return x
}

// wheel ticks per sample from both encoders: their mean, or the one that is still turning
func increments(one, two []float64) ([]float64, string) {
	a, b := nums(diff(one)), nums(diff(two))
	abs := func(x []float64) float64 {
		y := make([]float64, len(x))
		for i, v := range x {
			y[i] = math.Abs(v)
		}
		return np.Sum(y)
	}
	ta, tb := abs(a), abs(b)
	if tb < 0.5*ta {
		return a, "encoder 2 is not counting: encoder 1 only"
	}
	if ta < 0.5*tb {
		return b, "encoder 1 is not counting: encoder 2 only"
	}
	mean := make([]float64, len(a))
	for i := range a {
		mean[i] = (a[i] + b[i]) / 2
		if math.Abs(a[i]) < 0.25 && math.Abs(b[i]) > 4 {
			mean[i] = b[i]
		}
		if math.Abs(b[i]) < 0.25 && math.Abs(a[i]) > 4 {
			mean[i] = a[i]
		}
	}
	return mean, ""
}

// a hub reseed or reset shows up as one absurd jump in the counts: put the reading there instead
func clean(step, t, raw []float64) []float64 {
	dt := diff(t)
	out := make([]float64, len(step))
	for i, s := range step {
		out[i] = s
		if math.Abs(s) > float64(5000*max(dt[i], 0))+20 || !np.Finite(s) {
			out[i] = raw[i] * min(max(dt[i], 0), 0.25)
		}
	}
	return out
}

func load(name string) (*data, error) {
	folder, err := robotlog.Find(name)
	if err != nil {
		return nil, quit(err.Error())
	}
	r, err := robotlog.Open(folder)
	if err != nil {
		return nil, err
	}
	label := filepath.Base(r.Folder)
	g := func(c string, fill float64) []float64 {
		if r.Has(c) {
			return r.Col(c)
		}
		out := make([]float64, r.Rows)
		for i := range out {
			out[i] = fill
		}
		return out
	}
	nan := math.NaN()
	if !r.Has("flywheel.power") || !r.Has("flywheel.volts") {
		return nil, quit(label + " has no flywheel channels")
	}
	if r.Rows == 0 {
		return nil, quit(label + " has no rows")
	}
	d := &data{name: label, auto: contains(label, "Autotuner"), new: r.Has("flywheel.count1") && r.Has("flywheel.count_time")}
	d.p = nums(g("flywheel.power", nan))
	d.v = g("flywheel.volts", nan)
	d.raw = nums(g("flywheel.raw_velocity", nan))
	d.stage = g("agent.stage", nan)
	battery := g("power.battery_v", nan)
	clear := nums(g("blocker.clear", nan))
	feeding := nums(g("flywheel.feeding", nan))
	var lowLimit float64
	if d.new {
		var step []float64
		step, d.note = increments(g("flywheel.count1", nan), g("flywheel.count2", 0))
		d.t = nums(g("flywheel.count_time", nan))
		d.tu = d.t
		d.pos = cumsum(clean(step, d.t, d.raw))
		lowLimit = 5.7
	} else {
		dt := g("flywheel.loop_dt", nan)
		for i, v := range dt {
			if !np.Finite(v) {
				dt[i] = 0
			}
		}
		clock := cumsum(append([]float64(nil), dt...))
		step := g("flywheel.estimate", nan)
		for i := range step {
			step[i] = math.RoundToEven(nanNum(step[i] * dt[i]))
		}
		d.pos = cumsum(clean(step, clock, d.raw))
		d.t, d.tu = clock, clock
		if !d.auto {
			// a TeleOp's count belongs to the bulk read, about the previous record
			rec := g("time.t", nan)
			read := make([]float64, r.Rows)
			off := make([]float64, r.Rows)
			for i := range read {
				if i == 0 {
					read[i] = rec[0] - 0.03
				} else {
					read[i] = rec[i-1]
				}
				read[i] += 0.002
				off[i] = read[i] - clock[i]
			}
			shift := np.Median(off)
			d.t = read
			d.tu = make([]float64, r.Rows)
			for i := range d.tu {
				d.tu[i] = clock[i] + shift + 0.010
			}
		}
		d.note = "OLD one-motor shooter"
		lowLimit = 8.2
	}
	hasFeeding := r.Has("flywheel.feeding")
	d.feeding = make([]bool, r.Rows)
	d.good = make([]bool, r.Rows)
	last, lows := -1e9, 0
	for i := range d.good {
		low := np.Finite(battery[i]) && battery[i] < lowLimit
		if low {
			lows++
			// the old code froze flywheel.volts under 8 V
			if !d.new {
				d.v[i] = battery[i]
			}
		}
		if clear[i] > 0.5 || feeding[i] > 0.5 {
			last = d.t[i]
		}
		ball := d.t[i]-last <= 0.6
		if hasFeeding {
			d.feeding[i] = feeding[i] > 0.5
		} else {
			d.feeding[i] = clear[i] > 0.5
		}
		d.good[i] = !ball && !low && np.Finite(d.v[i]) && np.Finite(d.pos[i]) && np.Finite(d.t[i])
	}
	d.lowShare = float64(lows) / float64(r.Rows)
	d.leaveOut()
	return d, nil
}

const wheelSteps, wheelCheck = 1, 3

// everyRow: the parity tests go on comparing the arithmetic with the Python, which used them all
var everyRow bool

// the Autotuner's first stage runs each motor alone: the same power with half the push. And a wheel that stands still for minutes
// after a run says nothing, but it was the "unseen" part a fit was judged on
func (d *data) leaveOut() {
	if !d.new || everyRow {
		return
	}
	still := 0.0
	for i := range d.good {
		if i > 0 && math.Abs(d.p[i]) < 0.01 && math.Abs(d.pos[i]-d.pos[i-1]) < 0.5 {
			still += max(0, d.t[i]-d.t[i-1])
		} else {
			still = 0
		}
		if still > 0.5 || d.auto && np.Finite(d.stage[i]) && !(d.stage[i] >= wheelSteps && d.stage[i] <= wheelCheck) {
			d.good[i] = false
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// wheel speed at row i from the counts around it (a parabola through up to 11 rows in [lo, hi))
func (d *data) speedAt(i, lo, hi int) float64 {
	a, b := max(lo, i-5), min(hi, i+6)
	if b-a < 3 {
		return d.raw[i]
	}
	cols := [][]float64{make([]float64, b-a), make([]float64, b-a), make([]float64, b-a)}
	y := make([]float64, b-a)
	for k := range y {
		t := d.t[a+k] - d.t[i]
		cols[0][k], cols[1][k], cols[2][k] = t*t, t, 1
		y[k] = d.pos[a+k] - d.pos[i]
	}
	var scale [3]float64
	for j, c := range cols {
		s := 0.0
		for _, x := range c {
			s += float64(x * x)
		}
		scale[j] = math.Sqrt(s)
		for k := range c {
			c[k] /= scale[j]
		}
	}
	slope := np.Lstsq(cols, y)[1] / scale[1]
	return np.PyMax(0, slope)
}

type span struct{ a, b int }

func stretches(mask []bool, t []float64, seconds float64) []span {
	var out []span
	start := -1
	n := len(t)
	for i := 0; i <= n; i++ {
		ok := i < n && mask[i] && (start < 0 || (0 < t[i]-t[i-1] && t[i]-t[i-1] < 0.25))
		if ok && start < 0 {
			start = i
		} else if !ok && start >= 0 {
			if t[i-1]-t[start] >= seconds {
				out = append(out, span{start, i})
			}
			start = -1
			if i < n && mask[i] {
				start = i
			}
		}
	}
	return out
}

type segment struct {
	t, p, v, pos []float64
	w0, w1       float64
	a, b         int
	regime       string
}

func (d *data) segment(a, b int) *segment {
	s := &segment{p: d.p[a:b], v: d.v[a:b], a: a, b: b, t: make([]float64, b-a), pos: make([]float64, b-a)}
	if !(d.pos[min(b-1, a+1)]-d.pos[a] < 1) {
		s.w0 = d.speedAt(a, a, b)
	}
	for i := range s.t {
		s.t[i] = d.t[a+i] - d.t[a]
		s.pos[i] = d.pos[a+i] - d.pos[a]
	}
	return s
}

// old Autotuner: first powered row to the end of IDENTIFY
func (d *data) identifyRows() (span, bool) {
	first := -1
	for i, p := range d.p {
		if math.Abs(p) > 0.05 {
			first = i
			break
		}
	}
	if d.new || !d.auto || first < 0 {
		return span{}, false
	}
	a, last := first, -1
	for i := a; i < len(d.stage); i++ {
		if d.stage[i] == 0 {
			last = i
		}
	}
	if last < 0 {
		return span{}, false
	}
	if a > 0 && d.raw[a-1] == 0 {
		a--
	}
	return span{a, last + 1}, true
}

// stretches of at least 1.5 s with the wheel powered
func (d *data) powered(mask []bool) []*segment {
	var out []*segment
	for _, s := range stretches(mask, d.t, 1.5) {
		big := 0.0
		for _, p := range d.p[s.a:s.b] {
			big = max(big, math.Abs(p))
		}
		if big > 0.05 {
			out = append(out, d.segment(s.a, s.b))
		}
	}
	return out
}

func (d *data) fitSegments(whole bool) ([]*segment, string) {
	if !whole {
		if rows, ok := d.identifyRows(); ok {
			return []*segment{d.segment(rows.a, rows.b)}, "IDENTIFY stage"
		}
	}
	return d.powered(d.good), "every ball-free stretch"
}
