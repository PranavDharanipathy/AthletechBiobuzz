package tuneloop

import (
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"

	"biobuzz/internal/robotlog"
	"biobuzz/internal/tools/flywheelfit/np"
	. "biobuzz/internal/tools/matchreview/pyfmt"
)

const (
	podMinTurnDegrees = 720
	podMinChange      = 0.3
	podMaxChange      = 2.0
)

// how the logged center moves while the robot turns in place, in per radian: the pod offsets' error
type podFit struct {
	samples, segments int
	turned            float64
	forward, left     float64
	forwardSE, leftSE float64
	residual          float64
}

func (p *podFit) json() *Obj {
	return NewObj("samples", int64(p.samples), "segments", int64(p.segments), "turned_deg", p.turned, "forward_err", p.forward, "left_err", p.left,
		"forward_se", p.forwardSE, "left_se", p.leftSE, "resid_in_s", p.residual)
}

// nil: this run has no pose
func fitPods(r *robotlog.Run) (*podFit, error) {
	for _, c := range []string{"time.t", "pose.vx", "pose.vy", "pose.omega", "pose.heading"} {
		if !r.Has(c) {
			return nil, nil
		}
	}
	forward, strafe := "drive.cmd_forward", "drive.cmd_strafe"
	if !r.Has(forward) {
		forward, strafe = "gamepad1.left_y", "gamepad1.left_x"
	}
	if !r.Has(forward) || !r.Has(strafe) {
		return nil, errors.New("the run has no drive command or stick channels")
	}
	t, vx, vy, omega, heading := r.Col("time.t"), r.Col("pose.vx"), r.Col("pose.vy"), r.Col("pose.omega"), r.Col("pose.heading")
	fwd, str := r.Col(forward), r.Col(strafe)
	events, err := r.Events()
	if err != nil {
		return nil, err
	}
	var jumps []float64
	for _, e := range events {
		if strings.Contains(e.What, "relocaliz") {
			jumps = append(jumps, e.T)
		}
	}

	const radian = math.Pi / 180
	var idx, seg []int
	var turns []float64
	for i := range t {
		w := omega[i] * radian
		if !np.Finite(t[i]) || !np.Finite(vx[i]) || !np.Finite(vy[i]) || !np.Finite(w) || !np.Finite(heading[i]) || math.Abs(w) < 60*radian {
			continue
		}
		if !(math.Abs(fwd[i]) <= 0.05 && math.Abs(str[i]) <= 0.05 && math.Hypot(vx[i], vy[i]) < 40) {
			continue
		}
		if slices.ContainsFunc(jumps, func(at float64) bool { return math.Abs(t[i]-at) <= 0.5 }) {
			continue
		}
		switch {
		case len(idx) == 0:
			seg = append(seg, 1)
		case i-idx[len(idx)-1] > 1:
			seg = append(seg, seg[len(seg)-1]+1)
		default:
			seg = append(seg, seg[len(seg)-1])
		}
		idx = append(idx, i)
		dt := 0.0
		if i > 0 {
			dt = max(0, min(0.1, t[i]-t[i-1]))
		}
		turns = append(turns, math.Abs(w*dt))
	}
	if len(idx) < 30 {
		return &podFit{samples: len(idx)}, nil
	}
	n, segments := len(idx), seg[len(seg)-1]
	p := &podFit{samples: n, segments: segments, turned: np.Sum(turns) * (180 / math.Pi)}

	//two rows a sample: vx then vy
	a0, a1, y := make([]float64, 2*n), make([]float64, 2*n), make([]float64, 2*n)
	for k, i := range idx {
		w, th := omega[i]*radian, heading[i]*radian
		c, s := math.Cos(th), math.Sin(th)
		a0[k], a1[k], y[k] = w*c, -w*s, vx[i]
		a0[n+k], a1[n+k], y[n+k] = w*s, w*c, vy[i]
	}
	solve := func(rows []int) []float64 {
		c0, c1, b := make([]float64, len(rows)), make([]float64, len(rows)), make([]float64, len(rows))
		for k, r := range rows {
			c0[k], c1[k], b[k] = a0[r], a1[r], y[r]
		}
		return np.Lstsq([][]float64{c0, c1}, b)
	}
	keep := make([]int, 2*n)
	for r := range keep {
		keep[r] = r
	}
	res := make([]float64, 2*n)
	kept := func() []float64 {
		out := make([]float64, len(keep))
		for k, r := range keep {
			out[k] = res[r]
		}
		return out
	}
	for range 3 {
		e := solve(keep)
		p.forward, p.left = e[0], e[1]
		for r := range res {
			res[r] = y[r] - (float64(a0[r]*e[0]) + float64(a1[r]*e[1]))
		}
		off := kept()
		middle := np.Median(off)
		for k := range off {
			off[k] = math.Abs(off[k] - middle)
		}
		limit := 4 * 1.4826 * (np.Median(off) + 1e-9)
		keep = keep[:0]
		for r := range res {
			if math.Abs(res[r]) < limit {
				keep = append(keep, r)
			}
		}
	}
	p.residual = std(kept())

	//how sure: 200 refits on turns drawn again with replacement
	bySegment := make([][]int, segments+1)
	for _, r := range keep {
		g := seg[r%n]
		bySegment[g] = append(bySegment[g], r)
	}
	rng := newPCG(1)
	draws := make([][]int, 200)
	for b := range draws {
		for range segments {
			draws[b] = append(draws[b], bySegment[1+rng.below(uint32(segments))]...)
		}
	}
	fits := make([][]float64, len(draws))
	np.Parallel(len(draws), func(b int) {
		if len(draws[b]) > 10 {
			fits[b] = solve(draws[b])
		}
	})
	var f, l []float64
	for _, e := range fits {
		if e != nil {
			f, l = append(f, e[0]), append(l, e[1])
		}
	}
	p.forwardSE, p.leftSE = std(f), std(l)
	return p, nil
}

func std(v []float64) float64 {
	if len(v) == 0 {
		return math.NaN()
	}
	mean := np.Mean(v)
	d := make([]float64, len(v))
	for i, x := range v {
		d[i] = (x - mean) * (x - mean)
	}
	return math.Sqrt(np.Mean(d))
}

var podOffset = map[string]*regexp.Regexp{
	"x": regexp.MustCompile(`(xPodOffset\.set\()(-?[\d.]+)(\))`),
	"y": regexp.MustCompile(`(yPodOffset\.set\()(-?[\d.]+)(\))`),
}

func readPod(src, axis string) (float64, error) {
	if m := podOffset[axis].FindStringSubmatch(src); m != nil {
		if v := value(m[2]); np.Finite(v) {
			return v, nil
		}
	}
	return 0, errors.New("DrivetrainConstants has no " + axis + "PodOffset.set(number)")
}

func writePod(src, axis string, v float64) (string, error) {
	m := podOffset[axis].FindStringSubmatchIndex(src)
	if m == nil {
		return src, errors.New("DrivetrainConstants has no " + axis + "PodOffset.set(number)")
	}
	return src[:m[4]] + Fmt(v) + src[m[5]:], nil
}
