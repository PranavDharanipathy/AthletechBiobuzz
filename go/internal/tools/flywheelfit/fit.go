package flywheelfit

import (
	"math"
	"os"
	"slices"
	"strings"

	"biobuzz/internal/tools/flywheelfit/np"
)

const (
	shooter = "two_motor_1_2"
	spanSec = 0.1
	sigma   = 12.0
)

type params = [7]float64

// ln accel/V, ln kv, ks, f0, f1, f2, softness: the bounds and priors of the robot's own FlywheelIdentifier.java
var (
	low    = params{math.Log(20), math.Log(0.0008), -0.3, 0, 0, 0, 0.4}
	high   = params{math.Log(500), math.Log(0.009), 3, 6, 8, 6, 1.8}
	prior  = params{0, 0, 0.6, 0.5, 0.2, 0.2, 1}
	spread = params{0, 0, 0.4, 1.2, 1, 0.5, 0.2}
	diffs  = params{0.01, 0.01, 0.02, 0.02, 0.02, 0.02, 0.03}
)

func unpack(q params) model {
	return fromValues([7]float64{math.Exp(q[0]), math.Exp(q[1]), q[2], q[3], q[4], q[5], q[6]})
}

func (s *segment) windows() []int {
	out := []int{0}
	for i := 1; i < len(s.t); i++ {
		if s.t[i]-s.t[out[len(out)-1]] >= spanSec {
			out = append(out, i)
		}
	}
	return out
}

type problem struct {
	segs  []*segment
	wins  [][]int
	first []int
	order []int // longest stretch first, so the last thread isn't left with it
	n     int
}

func newProblem(segs []*segment) *problem {
	p := &problem{segs: segs}
	for i, s := range segs {
		w := s.windows()
		p.wins = append(p.wins, w)
		p.first = append(p.first, p.n)
		p.order = append(p.order, i)
		p.n += len(w) - 1
	}
	slices.SortStableFunc(p.order, func(a, b int) int { return len(segs[b].t) - len(segs[a].t) })
	return p
}

// only the first n windows
func (p *problem) head(n int) *problem {
	var segs []*segment
	for k, s := range p.segs {
		left := n - p.first[k]
		if left <= 0 {
			break
		}
		short := *s
		if left < len(p.wins[k])-1 {
			rows := p.wins[k][left] + 1
			short.t, short.p, short.v, short.pos = s.t[:rows], s.p[:rows], s.v[:rows], s.pos[:rows]
		}
		segs = append(segs, &short)
	}
	return newProblem(segs)
}

// model minus measured mean speed between samples 0.1 s apart, for each of qs
func (p *problem) residuals(qs ...params) [][]float64 {
	out := make([][]float64, len(qs))
	models := make([]model, len(qs))
	for i, q := range qs {
		out[i], models[i] = make([]float64, p.n), unpack(q)
	}
	np.Parallel(len(qs)*len(p.segs), func(task int) {
		i, k := task%len(qs), p.order[task/len(qs)]
		s, j, r := p.segs[k], p.wins[k], out[i][p.first[k]:]
		x, _ := models[i].fly(s)
		for a := 0; a+1 < len(j); a++ {
			from, to := j[a], j[a+1]
			r[a] = ((x[to] - x[from]) - (s.pos[to] - s.pos[from])) / (s.t[to] - s.t[from])
		}
	})
	return out
}

// Huber, plus weak priors on ks, friction and softness
func (p *problem) cost(z, sd params, r []float64) float64 {
	h := make([]float64, len(r))
	for i, v := range r {
		e := math.Abs(v) / sigma
		if e < 4 {
			h[i] = 0.5 * e * e
		} else {
			h[i] = float64(4*e) - 8
		}
	}
	var t [5]float64
	for k := 2; k < 7; k++ {
		d := (z[k] - prior[k]) / sd[k]
		t[k-2] = 0.5 * (d * d)
	}
	return np.Sum(h) + np.PySum(t[:])
}

// Levenberg-Marquardt on count differences -> (parameters, residuals)
func (p *problem) fit(accel, kv float64, fixedSoftness bool) (params, []float64) {
	sd := spread
	if fixedSoftness {
		sd[6] = 1e-4
	}
	q := prior
	q[0], q[1] = math.Log(accel), math.Log(kv)
	r := p.residuals(q)[0]
	c := p.cost(q, sd, r)
	lam := 1e-2
	for range 15 {
		var steps params
		moved := make([]params, 7)
		for k := range moved {
			h := diffs[k]
			if !(q[k]+h <= high[k]) {
				h = -h
			}
			steps[k], moved[k] = h, q
			moved[k][k] += h
		}
		jac := p.residuals(moved...)
		for k, col := range jac {
			for i := range col {
				col[i] = (col[i] - r[i]) / steps[k]
			}
		}
		normal, grad := normalEquations(jac, r)
		for k := 2; k < 7; k++ {
			normal[k][k] += 1 / (sd[k] * sd[k])
			grad[k] += (q[k] - prior[k]) / (sd[k] * sd[k])
		}
		// the first damping that helps, of 6; the first nearly always does, so only then the others, all at once
		var tried []params
		var lams []float64
		l := lam
		for range 6 {
			step, ok := dampedStep(normal, grad, l)
			if !ok {
				l *= 10
				continue
			}
			var z params
			for k := range z {
				z[k] = np.PyMax(low[k], np.PyMin(high[k], q[k]+min(max(step[k], -0.7), 0.7)))
			}
			tried, lams = append(tried, z), append(lams, l)
			l *= 5
		}
		best := -1
		var bestR []float64
		var bestC float64
		for from, to := 0, 1; from < len(tried) && best < 0; from, to = to, len(tried) {
			for i, rz := range p.residuals(tried[from:to]...) {
				if cz := p.cost(tried[from+i], sd, rz); cz < c {
					best, bestR, bestC = from+i, rz, cz
					break
				}
			}
		}
		if best < 0 {
			break
		}
		far := 0.0
		for k := range q {
			far = max(far, math.Abs(tried[best][k]-q[k]))
		}
		small := far < 2e-3 || c-bestC < 1e-3*c
		q, r, c = tried[best], bestR, bestC
		lam = max(lams[best]/5, 1e-5)
		if small {
			break
		}
	}
	return q, r
}

func normalEquations(jac [][]float64, r []float64) ([7][7]float64, params) {
	var normal [7][7]float64
	var grad params
	weight := make([]float64, len(r))
	for i, v := range r {
		e := math.Abs(v) / sigma
		w := 1.0
		if !(e < 4) {
			w = 4 / max(e, 1e-9)
		}
		weight[i] = w / (sigma * sigma)
	}
	for a, x := range jac {
		for b := a; b < 7; b++ {
			y := jac[b]
			s := 0.0
			for i, w := range weight {
				s += float64(x[i] * (y[i] * w))
			}
			normal[a][b], normal[b][a] = s, s
		}
		s := 0.0
		for i, w := range weight {
			s += float64(x[i] * (w * r[i]))
		}
		grad[a] = s
	}
	return normal, grad
}

func dampedStep(normal [7][7]float64, grad params, lam float64) ([]float64, bool) {
	a := make([][]float64, 7)
	neg := make([]float64, 7)
	for k := range a {
		normal[k][k] += float64(lam * normal[k][k])
		a[k], neg[k] = normal[k][:], -grad[k]
	}
	return np.Solve(a, neg)
}

func rms(r []float64) float64 {
	if len(r) == 0 {
		return math.NaN()
	}
	s := make([]float64, len(r))
	for i, v := range r {
		s[i] = v * v
	}
	return math.Sqrt(np.Mean(s))
}

type judged struct {
	m         model
	rms, held float64
	why       []string
}

// study_plant.md section 3, 'Trust it only if'
func judge(d *data, segs []*segment) judged {
	p := newProblem(segs)
	var j judged
	var r, held []float64
	var other model
	cut := int(0.65 * float64(p.n))
	np.Parallel(3, func(k int) {
		var q params
		switch k {
		case 0:
			q, r = p.fit(100, 0.0021, false)
			j.m = unpack(q)
		case 1:
			q, _ = p.head(cut).fit(100, 0.0021, true)
			held = p.residuals(q)[0]
		case 2:
			q, _ = p.fit(200, 0.00105, false)
			other = unpack(q)
		}
	})
	j.rms, j.held = rms(r), rms(held[cut:])
	if !(j.rms <= 20) {
		j.why = append(j.why, np.Sprintf("fit rms %.1f ticks/s, over 20", j.rms))
	}
	if !(j.held <= 35) {
		j.why = append(j.why, np.Sprintf("rms on the part it did not see %.1f, over 35", j.held))
	}
	got, alt := j.m.values(), other.values()
	for i, n := range names[:2] {
		if np.PyMin(math.Abs(math.Log(got[i])-low[i]), math.Abs(math.Log(got[i])-high[i])) < 0.01 {
			j.why = append(j.why, n+" is stuck on its bound")
		}
		if math.Abs(alt[i]/got[i]-1) > 0.03 {
			j.why = append(j.why, np.Sprintf("a second starting point gives %s %.4g, not %.4g", n, alt[i], got[i]))
		}
	}
	peak := 0.0
	for k, s := range segs {
		best := d.speedAt(s.a, s.a, s.b)
		for i := s.a + 3; i < s.b; i += 3 {
			best = np.PyMax(best, d.speedAt(i, s.a, s.b))
		}
		if k == 0 {
			peak = best
		} else {
			peak = np.PyMax(peak, best)
		}
	}
	if peak <= 1200 {
		j.why = append(j.why, np.Sprintf("peak speed only %.0f ticks/s, needs over 1200", peak))
	}
	first := segs[0]
	rose := false
	for k, p := range first.p {
		if p > 0.05 {
			rose = !(first.pos[min(len(first.pos)-1, k+15)]-first.pos[k] < 20)
			break
		}
	}
	if !rose {
		j.why = append(j.why, "the counts did not rise on the first power step (encoder, or motor direction)")
	}
	return j
}

func say(format string, args ...any) { os.Stdout.WriteString(np.Sprintf(format, args...)) }

// load every run at once, keep the order and stop at the first bad one like a loop would
func loadAll(runs []string) ([]*data, []error) {
	out := make([]*data, len(runs))
	errs := make([]error, len(runs))
	np.Parallel(len(runs), func(i int) { out[i], errs[i] = load(runs[i]) })
	return out, errs
}

func cmdFit(runs []string, all, save bool) error {
	ds, errs := loadAll(runs)
	type result struct {
		segs []*segment
		what string
		j    judged
	}
	got := make([]result, len(ds))
	np.Parallel(len(ds), func(i int) {
		if errs[i] != nil {
			return
		}
		r := &got[i]
		if r.segs, r.what = ds[i].fitSegments(all); len(r.segs) > 0 {
			r.j = judge(ds[i], r.segs)
		}
	})
	var every []*segment
	for i, d := range ds {
		if errs[i] != nil {
			return errs[i]
		}
		r := got[i]
		if len(r.segs) == 0 {
			say("%s: no ball-free stretch of 1.5 s with the wheel powered, nothing to fit\n", d.title())
			continue
		}
		every = append(every, r.segs...)
		var long []float64
		for _, s := range r.segs {
			long = append(long, s.t[len(s.t)-1])
		}
		low := ""
		if d.lowShare > 0.01 {
			low = np.Sprintf(", battery too low to use %.0f%% of the run", 100*d.lowShare)
		}
		j := r.j
		say("%s: %s, %.0f s%s\n", d.title(), r.what, np.PySum(long), low)
		say("  %s\n", describe(&j.m))
		trust := "TRUST IT"
		if len(j.why) > 0 {
			trust = "DO NOT TRUST IT: " + strings.Join(j.why, "; ")
		}
		say("  rms %.1f ticks/s, on the last 35%% unseen %.1f: %s\n", j.rms, j.held, trust)
		if save {
			if err := os.MkdirAll(outDir(), 0o755); err != nil {
				return err
			}
			path := outDir() + string(os.PathSeparator) + d.name + ".properties"
			var f strings.Builder
			f.WriteString(np.Sprintf("# bb flywheel-fit, %s of %s\n", r.what, d.name))
			which := "one_motor_old"
			if d.new {
				which = shooter
			}
			f.WriteString("kind=fit\nshooter=" + which + "\n")
			for k, v := range j.m.values() {
				f.WriteString(np.Sprintf("%s=%.6g\n", names[k], v))
			}
			trusted := "true"
			if len(j.why) > 0 {
				trusted = "false"
			}
			f.WriteString(np.Sprintf("fit_rms=%.3g\nheld_out_rms=%.3g\ntrusted=%s\n", j.rms, j.held, trusted))
			if len(j.why) > 0 {
				f.WriteString("why_not=" + strings.Join(j.why, "; ") + "\n")
			}
			if err := os.WriteFile(path, []byte(f.String()), 0o644); err != nil {
				return err
			}
			say("  wrote %s\n", path)
		}
	}
	if len(runs) > 1 && len(every) > 0 {
		q, r := newProblem(every).fit(100, 0.0021, false)
		m := unpack(q)
		say("all %d runs together (not saved): %s; rms %.1f ticks/s\n", len(runs), describe(&m), rms(r))
	}
	return nil
}
