package flywheelfit

import (
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"biobuzz/internal/robotlog"
	"biobuzz/internal/tools/flywheelfit/np"
)

const (
	gridStep     = 0.005
	sigmaCount   = 3.5
	sigmaReading = 9.0
)

// rows read in [a, b], a 5 ms grid around them and the model's speed on it from the real speed at the start
func (d *data) wheelGrid(m *model, late []float64, rows []int, a float64) (grid, out []float64) {
	grid = np.Arange(d.t[rows[0]]-0.09, d.t[rows[len(rows)-1]]+gridStep, gridStep)
	var first []float64
	for _, r := range rows {
		if d.t[r] < a+0.3 {
			first = append(first, d.raw[r])
		}
	}
	w := d.raw[rows[0]]
	if len(first) > 0 {
		w = np.Mean(first)
	}
	out = make([]float64, len(grid))
	for i, g := range grid {
		j := max(np.Right(late, g)-1, 0)
		out[i] = w
		w = np.PyMax(0, w+float64(gridStep*m.acceleration(w, d.p[j], d.v[j])))
	}
	return grid, out
}

// count and 50 ms reading taken by one unit of speed lost at tau
func lost(tr []float64, tau, decay float64) []float64 {
	const onWheel = 0.02
	gone := func(x float64) float64 {
		x = max(x, 0)
		return -(1 - math.Exp(-decay*x)) / decay
	}
	count := func(x float64) float64 { return (gone(x) + gone(x-onWheel)) / 2 }
	n := len(tr)
	out := make([]float64, 2*n)
	for i, t := range tr {
		out[i] = count(t-tau) / sigmaCount
		out[n+i] = (count(t-0.004-tau) - count(t-0.054-tau)) / 0.05 / sigmaReading
	}
	return out
}

type solution struct {
	s, e, weight []float64
	c            float64
}

type burst struct {
	base  [][]float64
	y, tr []float64
	decay float64
}

// ball times with their columns of the design matrix
type guess struct {
	taus []float64
	cols [][]float64
}

func (b *burst) guess(taus []float64) guess {
	g := guess{taus: taus}
	for _, t := range taus {
		g.cols = append(g.cols, lost(b.tr, t, b.decay))
	}
	return g
}

func (b *burst) solve(g guess, weight []float64) solution {
	x := append(slices.Clone(b.base), g.cols...)
	rows := len(b.y)
	cols := make([][]float64, len(x))
	flat := make([]float64, len(x)*(rows+1))
	for k, c := range x {
		w := flat[k*(rows+1) : (k+1)*(rows+1)]
		for i, v := range c {
			w[i] = v * weight[i]
		}
		if k == 2 {
			w[rows] = 1 / 60.0
		}
		cols[k] = w
	}
	right := make([]float64, rows+1)
	for i, v := range b.y {
		right[i] = v * weight[i]
	}
	s := np.Lstsq(cols, right)
	e := make([]float64, rows)
	for k, c := range x {
		for i, v := range c {
			e[i] += float64(v * s[k])
		}
	}
	huber := right[:rows]
	for i := range e {
		e[i] = b.y[i] - e[i]
		if a := math.Abs(e[i]); a < 2 {
			huber[i] = e[i] * e[i]
		} else {
			huber[i] = float64(4*a) - 4
		}
	}
	return solution{s: s, e: e, c: np.Sum(huber), weight: weight}
}

// reweighted 4 times; the weight returned is the one after the last solve
func (b *burst) robust(g guess) solution {
	weight := make([]float64, len(b.y))
	for i := range weight {
		weight[i] = 1
	}
	var out solution
	for range 4 {
		out = b.solve(g, weight)
		weight = make([]float64, len(b.y))
		for i, e := range out.e {
			weight[i] = math.Sqrt(min(1, 2/max(math.Abs(e), 1e-9)))
		}
	}
	out.weight = weight
	return out
}

func dot(a, b []float64) float64 {
	s := 0.0
	for i, v := range a {
		s += float64(v * b[i])
	}
	return s
}

// v minus its projection on the orthonormal columns q
func reject(v []float64, q [][]float64) []float64 {
	out := slices.Clone(v)
	for _, c := range q {
		k := dot(c, v)
		for i, x := range c {
			out[i] -= float64(x * k)
		}
	}
	return out
}

// ball times and speed drops in [a, b]; false = that stretch can't be read
func (d *data) fitBurst(m *model, late []float64, a, b, low, high float64) (taus, drops []float64, ok bool) {
	const most, threshold = 6, 15.0
	var rows []int
	for i, t := range d.t {
		if t >= a && t <= b {
			rows = append(rows, i)
		}
	}
	if len(rows) == 0 {
		return nil, nil, false
	}
	grid, w := d.wheelGrid(m, late, rows, a)
	n := len(rows)
	if n < 15 {
		return nil, nil, false
	}
	for k, r := range rows {
		if d.raw[r] < 900 || k > 0 && d.t[r]-d.t[rows[k-1]] > 0.15 {
			return nil, nil, false
		}
	}
	pos := make([]float64, len(w))
	sum := 0.0
	for i := 1; i < len(w); i++ {
		sum += (w[i] + w[i-1]) / 2
		pos[i] = sum * gridStep
	}
	tr := make([]float64, n)
	y := make([]float64, 2*n)
	base := [][]float64{make([]float64, 2*n), make([]float64, 2*n), make([]float64, 2*n)}
	start := 0.0
	for i, r := range rows {
		t := d.t[r]
		tr[i] = t
		count := np.Interp(t, grid, pos)
		if i == 0 {
			start = count
		}
		reading := (np.Interp(t-0.004, grid, pos) - np.Interp(t-0.054, grid, pos)) / 0.05
		y[i] = (d.pos[r] - d.pos[rows[0]] - (count - start)) / sigmaCount
		y[n+i] = (d.raw[r] - reading) / sigmaReading
		x := t - d.t[rows[0]]
		base[0][i] = 1 / sigmaCount
		base[1][i], base[1][n+i] = x/sigmaCount, 1/sigmaReading
		base[2][i], base[2][n+i] = x*x/2/sigmaCount, max(x-0.029, 0)/sigmaReading
	}
	bu := &burst{base: base, y: y, tr: tr, decay: max(0.05, m.accel*m.kv)}
	gridTau := np.Arange(low, high, 0.01)
	if len(gridTau) == 0 {
		return nil, nil, false
	}
	candidates := make([][]float64, len(gridTau))
	for k, g := range gridTau {
		candidates[k] = lost(tr, g, bu.decay)
	}
	var now guess
	best := bu.robust(now)
	s, c, weight := best.s, best.c, best.weight
	for len(now.taus) < most {
		x := append(slices.Clone(base), now.cols...)
		wx := make([][]float64, len(x))
		for k, col := range x {
			wx[k] = make([]float64, len(col))
			for i, v := range col {
				wx[k][i] = v * weight[i]
			}
		}
		q := np.Q(wx)
		yw := make([]float64, len(y))
		for i, v := range y {
			yw[i] = v * weight[i]
		}
		yq := reject(yw, q)
		top, at := math.Inf(-1), 0
		cw := make([]float64, len(y))
		for k, col := range candidates {
			for i, v := range col {
				cw[i] = v * weight[i]
			}
			cp := reject(cw, q)
			size := dot(cp, cp)
			amount := dot(cp, yq) / max(size, 1e-9)
			gain := 0.0
			if amount > 0 && size > 1e-3 {
				gain = amount * amount * size
			}
			for _, g := range now.taus {
				if math.Abs(gridTau[k]-g) < 0.05 {
					gain = 0
				}
			}
			if gain > top {
				top, at = gain, k
			}
		}
		if top < threshold*0.5 {
			break
		}
		times := append(slices.Clone(now.taus), gridTau[at])
		slices.Sort(times)
		next := bu.guess(times)
		found := bu.robust(next)
		for _, step := range []float64{0.02, 0.01, 0.005} {
			for range 2 {
				for j := range next.taus {
					for _, move := range []float64{-step, step} {
						t := next.taus[j] + move
						if !(low <= t && t <= high+0.02) || crowded(next.taus, j, t) {
							continue
						}
						z := guess{slices.Clone(next.taus), slices.Clone(next.cols)}
						z.taus[j], z.cols[j] = t, lost(tr, t, bu.decay)
						if bu.solve(z, found.weight).c < found.c-1e-6 {
							next = z
							found = bu.robust(z)
						}
					}
				}
			}
		}
		if found.c > c-threshold || slices.ContainsFunc(found.s[3:], func(v float64) bool { return v < 12 }) {
			break
		}
		now = next
		s, c, weight = found.s, found.c, found.weight
	}
	return now.taus, s[3:], true
}

// ball j at t would be too near another one
func crowded(taus []float64, j int, t float64) bool {
	for k, other := range taus {
		if k != j && math.Abs(t-other) < 0.045 {
			return true
		}
	}
	return false
}

// feeding stretches, joined when under 0.7 s apart
func (d *data) openings() [][2]float64 {
	var up, down []float64
	for i := 1; i < len(d.feeding); i++ {
		if d.feeding[i] && !d.feeding[i-1] {
			up = append(up, d.tu[i])
		}
		if !d.feeding[i] && d.feeding[i-1] {
			down = append(down, d.tu[i])
		}
	}
	var out [][2]float64
	for _, u := range up {
		e := d.tu[len(d.tu)-1]
		for _, v := range down {
			if v > u {
				e = v
				break
			}
		}
		if len(out) > 0 && u-out[len(out)-1][1] < 0.7 {
			out[len(out)-1][1] = e
		} else {
			out = append(out, [2]float64{u, e})
		}
	}
	return out
}

// the named saved fit, this run's own fit if it can be trusted, else the newest trusted saved fit of the same shooter.
// A fit on a match with a bad wheel model gives bad ball sizes.
func (d *data) ballModel(wanted string) (model, string, error) {
	var saved []string
	for _, n := range robotlog.Names(outDir()) {
		if strings.HasSuffix(n, ".properties") && n != "plant.properties" {
			saved = append(saved, n)
		}
	}
	if wanted == "" {
		if segs, _ := d.fitSegments(false); len(segs) > 0 {
			if j := judge(d, segs); len(j.why) == 0 {
				return j.m, "this run's own fit", nil
			}
		}
	}
	which := "one_motor_old"
	if d.new {
		which = shooter
	}
	for _, name := range slices.Backward(saved) {
		p, err := properties(filepath.Join(outDir(), name))
		if err != nil {
			return model{}, "", err
		}
		kind, has := p["shooter"]
		if !strings.Contains(name, wanted) || !has || kind != which || wanted == "" && p["trusted"] != "true" {
			continue
		}
		var v [7]float64
		for i, n := range names {
			var ok bool
			if v[i], ok = number(p, n); !ok && n != "friction_f1" {
				return model{}, "", quit(name + " has no " + n)
			}
		}
		return fromValues(v), "saved fit " + strings.TrimSuffix(name, ".properties"), nil
	}
	return model{}, "", quit(d.title() + ": no wheel model to hold the balls against: run `fit` on an Autotuner run of this shooter first")
}

type ballRead struct {
	taus, drops []float64
	ok          bool
}

func (d *data) balls(m *model, bursts [][2]float64) []ballRead {
	got := make([]ballRead, len(bursts))
	late := make([]float64, len(d.tu))
	for i, t := range d.tu {
		late[i] = t + 0.004
	}
	np.Parallel(len(bursts), func(k int) {
		up, end := bursts[k][0], bursts[k][1]
		after, before := d.t[len(d.t)-1], d.t[0]
		if k+1 < len(bursts) {
			after = bursts[k+1][0]
		}
		if k > 0 {
			before = bursts[k-1][1] + 0.5
		}
		start := np.PyMax(up-0.5, before)
		stop := np.PyMin(end+0.9, after-0.02)
		if up-start < 0.2 || stop-end < 0.35 {
			return
		}
		r := &got[k]
		r.taus, r.drops, r.ok = d.fitBurst(m, late, start, stop, up+0.10, np.PyMin(end+0.45, stop-0.1))
	})
	return got
}

func ballsRun(name, wanted string) (string, error) {
	d, err := load(name)
	if err != nil {
		return "", err
	}
	m, what, err := d.ballModel(wanted)
	if err != nil {
		return "", err
	}
	out := np.Sprintf("%s: wheel from %s: %s\n", d.title(), what, describe(&m))
	bursts := d.openings()
	var drops, gaps []float64
	var counts []int
	for _, r := range d.balls(&m, bursts) {
		if !r.ok {
			continue
		}
		counts = append(counts, len(r.taus))
		drops = append(drops, r.drops...)
		for k := 1; k < len(r.taus); k++ {
			gaps = append(gaps, r.taus[k]-r.taus[k-1])
		}
	}
	if len(drops) == 0 {
		return out + np.Sprintf("  %d openings, %d usable, no balls seen\n", len(bursts), len(counts)), nil
	}
	times := map[int]int{}
	for _, n := range counts {
		times[n]++
	}
	var parts []string
	for _, n := range slices.Sorted(maps.Keys(times)) {
		parts = append(parts, np.Sprintf("%d x %d", times[n], n))
	}
	out += np.Sprintf("  %d openings, %d usable, %d balls; bursts by ball count: %s\n", len(bursts), len(counts), len(drops), strings.Join(parts, ", "))
	out += np.Sprintf("  per ball: median %.0f ticks/s (middle half %.0f-%.0f)\n", np.Median(drops), np.Percentile(drops, 25), np.Percentile(drops, 75))
	if len(gaps) > 0 {
		out += np.Sprintf("  apart: median %.0f ms (middle half %.0f-%.0f, %d gaps)\n", 1000*np.Median(gaps), 1000*np.Percentile(gaps, 25), 1000*np.Percentile(gaps, 75), len(gaps))
	}
	return out + "  balls under 60 ms apart read as one; one ball alone is only good to about 14 ticks/s\n", nil
}

func cmdBalls(runs []string, wanted string) error {
	texts := make([]string, len(runs))
	errs := make([]error, len(runs))
	np.Parallel(len(runs), func(i int) { texts[i], errs[i] = ballsRun(runs[i], wanted) })
	for i := range runs {
		if errs[i] != nil {
			return errs[i]
		}
		os.Stdout.WriteString(texts[i])
	}
	return nil
}
