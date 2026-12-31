// Package podskew is bb pod-skew: Pinpoint pod skew from the driver's own relocalizations.
package podskew

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"biobuzz/internal/cli"
	"biobuzz/internal/logdirs"
	"biobuzz/internal/robotlog"
	"biobuzz/internal/tools/flywheelfit/np"
)

const help = `usage: bb pod-skew [-h] [--from FIRST] [--to LAST]

Pinpoint pod skew from the driver's own relocalizations (GARDEN corner, ROBOT known there).

Between two relocalizations the pose only comes from the pods, so what a relocalization moves the pose is the pods' error.
Driving forward leaking into left (and left into forward) is what a pod mounted at a slight angle does.

  bb pod-skew [--from 20280611] [--to 20991231]

Prints the raw error, the fitted leak and the value for DrivetrainConstants.POD_LEFT_PER_FORWARD / POD_FORWARD_PER_LEFT.
Only the SUM of the two is well measured here (robots mostly face the same way); the split comes from driving straight at a wall.

options:
  -h, --help    show this help message and exit
  --from FIRST
  --to LAST`

const usage = "usage: bb pod-skew [-h] [--from FIRST] [--to LAST]"

// where the driver relocalizes (GARDEN corner)
var spots = [2][2]float64{{134.93, 134.47}, {144 - 134.93, 134.47}}

func init() {
	cli.Register("pod-skew", "[--from 20280611] [--to 20991231]: pod skew from the driver's relocalizations", run)
}

func run(args []string) int {
	p := &np.Parser{Prog: "bb pod-skew", Usage: usage, Help: help, Options: []np.Option{{Name: "--from", Value: true}, {Name: "--to", Value: true}}}
	got, code := p.Parse(args)
	if code >= 0 {
		return code
	}
	if extra := append(got.Extra, got.Rest...); len(extra) > 0 {
		return p.Fail("unrecognized arguments: " + strings.Join(extra, " "))
	}
	first, last := "20280611", "20991231"
	if v, ok := got.Flags["--from"]; ok {
		first = v
	}
	if v, ok := got.Flags["--to"]; ok {
		last = v
	}
	code, err := report(logdirs.Runs(), first, last)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pod-skew:", err)
		return 1
	}
	return code
}

// one stretch between two relocalizations: the pose error at its end and what a leak of 1 would have moved it
type interval struct {
	err, lf, fl [2]float64
	path        float64
}

type used struct{ leftPerForward, forwardPerLeft float64 }

type runRows struct {
	used used
	rows []interval
	err  error
}

func report(dir, first, last string) (int, error) {
	if !logdirs.IsDir(dir) {
		return 1, fmt.Errorf("no folder %s", dir)
	}
	var names []string
	for _, n := range robotlog.Names(dir) {
		day := []rune(n)
		d := string(day[:min(8, len(day))])
		if first <= d && d <= last {
			names = append(names, n)
		}
	}
	got := make([]runRows, len(names))
	np.Parallel(len(names), func(i int) { got[i] = read(filepath.Join(dir, names[i])) })
	var groups []runRows
	for _, g := range got {
		if g.err != nil {
			return 1, g.err
		}
		if len(g.rows) == 0 {
			continue
		}
		if i := slices.IndexFunc(groups, func(o runRows) bool { return o.used == g.used }); i >= 0 {
			groups[i].rows = append(groups[i].rows, g.rows...)
		} else {
			groups = append(groups, g)
		}
	}
	if len(groups) == 0 {
		fmt.Println("no run has two relocalizations with clean driving between them")
		return 1, nil
	}
	for _, g := range groups {
		os.Stdout.WriteString(fit(g.used, g.rows))
	}
	return 0, nil
}

func read(folder string) runRows {
	r, err := robotlog.Open(folder)
	if err != nil {
		return runRows{err: err}
	}
	rows, err := intervals(r)
	if err != nil || len(rows) == 0 {
		return runRows{err: err}
	}
	u, err := applied(r)
	return runRows{used: u, rows: rows, err: err}
}

// the correction already in the code that logged the run (0 before 2026-12-21)
func applied(r *robotlog.Run) (used, error) {
	m, err := r.Meta()
	if err != nil {
		return used{}, err
	}
	var lines []string
	for _, k := range m.Keys {
		lines = append(lines, strings.Split(k+"\t"+m.M[k], "\n")...)
	}
	find := func(name string) float64 {
		v := 0.0
		for _, line := range lines {
			if strings.Contains(line, name) {
				if x, err := robotlog.ParseFloat(line[strings.LastIndexByte(line, '\t')+1:]); err == nil {
					v = x
				}
			}
		}
		return v
	}
	return used{find("POD_LEFT_PER_FORWARD"), find("POD_FORWARD_PER_LEFT")}, nil
}

func intervals(r *robotlog.Run) ([]interval, error) {
	if !r.Has("shooter.relocalizations") {
		return nil, nil
	}
	for _, c := range []string{"time.t", "pose.x", "pose.y", "pose.heading"} {
		if !r.Has(c) {
			return nil, fmt.Errorf("%s: no channel %s", r.Folder, c)
		}
	}
	n := r.Col("shooter.relocalizations")
	t, x, y := r.Col("time.t"), r.Col("pose.x"), r.Col("pose.y")
	h := r.Col("pose.heading")
	for i := range h {
		h[i] *= math.Pi / 180
	}
	var ks []int
	for k := 1; k < r.Rows; k++ {
		if n[k] > n[k-1] {
			ks = append(ks, k)
		}
	}
	var out []interval
next:
	for i := 1; i < len(ks); i++ {
		a, b := ks[i-1], ks[i]
		if t[b]-t[a] < 15 {
			continue
		}
		s, e := a+4, b-1
		var path, fsin, fcos, lcos, lsin []float64
		for j := s; j < e; j++ {
			dx, dy, dt := x[j+1]-x[j], y[j+1]-y[j], t[j+1]-t[j]
			d := math.Hypot(dx, dy)
			if d > 4+float64(110*math.Max(dt, 0.02)) {
				continue next // a Pinpoint glitch or a pose write in between
			}
			m := (h[j+1] + h[j]) / 2
			sin, cos := math.Sin(m), math.Cos(m)
			f := float64(dx*cos) + float64(dy*sin)
			l := float64(-dx*sin) + float64(dy*cos)
			path = append(path, d)
			fsin = append(fsin, float64(f*sin))
			fcos = append(fcos, float64(f*cos))
			lcos = append(lcos, float64(l*cos))
			lsin = append(lsin, float64(l*sin))
		}
		after := min(r.Rows-1, b+2)
		spot := spots[0]
		if math.Hypot(x[after]-spots[1][0], y[after]-spots[1][1]) < math.Hypot(x[after]-spot[0], y[after]-spot[1]) {
			spot = spots[1]
		}
		if math.Hypot(x[after]-spot[0], y[after]-spot[1]) > 6 {
			continue
		}
		off := [2]float64{spot[0] - x[e], spot[1] - y[e]}
		if math.Hypot(off[0], off[1]) > 16 {
			continue
		}
		q := interval{
			err:  off,
			lf:   [2]float64{-np.Sum(fsin), np.Sum(fcos)},
			fl:   [2]float64{np.Sum(lcos), np.Sum(lsin)},
			path: np.Sum(path),
		}
		// one unreadable pose would make every number NaN
		if np.Finite(q.err[0] + q.err[1] + q.lf[0] + q.lf[1] + q.fl[0] + q.fl[1]) {
			out = append(out, q)
		}
	}
	return out, nil
}

func fit(u used, rows []interval) string {
	var e, ex, ey, path, sq []float64
	for _, q := range rows {
		e = append(e, q.err[0], q.err[1])
		ex = append(ex, q.err[0])
		ey = append(ey, q.err[1])
		path = append(path, q.path)
		sq = append(sq, q.err[0]*q.err[0], q.err[1]*q.err[1])
	}
	out := np.Sprintf("%d intervals, correction in the code then: left/forward %.4f, forward/left %.4f\n", len(rows), u.leftPerForward, u.forwardPerLeft)
	out += np.Sprintf("  pose error at the relocalization: rms %.2f in per axis, mean x %+.1f y %+.1f, after a median %.0f in driven\n",
		math.Sqrt(np.Mean(sq)), np.Mean(ex), np.Mean(ey), np.Median(path))
	if len(rows) < 6 {
		return out + "  too few to fit (6+)\n"
	}
	// one unknown, so least squares is a ratio of dot products
	both := make([]float64, 0, len(e))
	for _, q := range rows {
		for i := range 2 {
			both = append(both, q.lf[i]+q.fl[i])
		}
	}
	bb, be := 0.0, 0.0
	for i, b := range both {
		bb += float64(b * b)
		be += float64(b * e[i])
	}
	c := 0.0
	if bb > 0 {
		c = be / bb
	}
	res := make([]float64, len(e))
	rr := 0.0
	res2 := make([]float64, len(e))
	for i := range e {
		res[i] = e[i] - float64(both[i]*c)
		res2[i] = res[i] * res[i]
		rr += res2[i]
	}
	se := math.Sqrt(rr / float64(len(e)-1) / bb)
	per := make([]float64, len(rows))
	for i := range rows {
		per[i] = (res2[2*i] + res2[2*i+1]) / 2 / path[i]
	}
	slip := math.Sqrt(np.Mean(per))
	out += np.Sprintf("  shared leak each way %+.4f +- %.4f, leaves rms %.2f in; slip %.4f m per sqrt(m)\n", c, se, math.Sqrt(np.Mean(res2)), slip*math.Sqrt(0.0254))
	total := u.leftPerForward + u.forwardPerLeft
	note := ""
	if !(math.Abs(c) > 2*se) {
		note = ": within noise, leave it"
	}
	return out + np.Sprintf("  -> total %.4f (now %.4f)%s\n", total+2*c, total, note)
}
