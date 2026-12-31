package robotlogcmd

import (
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
	"strings"

	"biobuzz/internal/logdirs/pycompat"
	"biobuzz/internal/robotlog"
)

// Flywheel Interpolation Tuner points (A records, X removes the last) as ShooterConstants lines, sorted
func interp(w io.Writer, run *robotlog.Run) error {
	events, err := run.Events()
	if err != nil {
		return err
	}
	type point struct{ d, v float64 }
	var pts []point
	for _, e := range events {
		if e.Source != "interp" {
			continue
		}
		if strings.HasPrefix(e.What, "point ") {
			d, err := pycompat.Float(e.Value)
			if err != nil {
				return err
			}
			fields := strings.Fields(e.What)
			if len(fields) < 2 {
				return fmt.Errorf("bad interp event %q", e.What)
			}
			v, err := pycompat.Float(fields[1])
			if err != nil {
				return err
			}
			pts = append(pts, point{d, v})
		} else if e.What == "removed last" && len(pts) > 0 {
			pts = pts[:len(pts)-1]
		}
	}
	if len(pts) == 0 {
		fmt.Fprintln(w, "no interpolation points in this run")
		return nil
	}
	sort.SliceStable(pts, func(i, j int) bool { return pts[i].d < pts[j].d || pts[i].d == pts[j].d && pts[i].v < pts[j].v })
	var ds, vs []string
	for _, p := range pts {
		fmt.Fprintf(w, "  %6.1f in -> %5.0f ticks/s\n", f(p.d), f(p.v))
		ds = append(ds, fmt.Sprintf("%.1f", f(p.d)))
		vs = append(vs, fmt.Sprintf("%.1f", f(p.v)))
	}
	fmt.Fprintf(w, "FLYWHEEL_DISTANCES = new ArrayList<>(Arrays.asList(%s));\n", strings.Join(ds, ", "))
	fmt.Fprintf(w, "FLYWHEEL_VELOCITIES = new ArrayList<>(Arrays.asList(%s));\n", strings.Join(vs, ", "))
	return nil
}

func sd(x []float64, mean float64) float64 {
	sq := make([]float64, len(x))
	for i, v := range x {
		d := v - mean
		sq[i] = d * d
	}
	return math.Sqrt(pycompat.Sum(sq) / float64(len(x)))
}

// WIPTest aim marks: the trim at each mark is the aim error there; fits offset + turret scale + heading terms
func aimMarks(w io.Writer, run *robotlog.Run) error {
	c := &cols{run: run}
	t := c.col("time.t")
	meta, err := run.Meta()
	if err != nil {
		return err
	}
	aimDir := 1.0
	if s := meta.Get("ShooterConstants.TURRET_AIM_DIRECTION", "1"); s != "" {
		if aimDir, err = pycompat.Float(s); err != nil {
			return err
		}
	}
	events, err := run.Events()
	if err != nil {
		return err
	}
	type mark struct{ t, trim float64 }
	var marks []mark
	for _, e := range events {
		if e.Source == "aim" && e.What == "on target" {
			v, err := pycompat.Float(e.Value)
			if err != nil {
				return err
			}
			marks = append(marks, mark{e.T, v})
		}
	}
	if err := c.err(); err != nil {
		return err
	}
	if len(marks) == 0 {
		fmt.Fprintln(w, "no aim marks in this run (WIPTest: gamepad 2 X/B trim, A marks)")
		return nil
	}
	if run.Rows == 0 {
		return fmt.Errorf("the run has no rows")
	}
	var x [][4]float64
	var tr []float64
	fmt.Fprintln(w, "   t s     x      y   heading  turret  dist  trim (deg, + = had to aim further left)")
	for _, m := range marks {
		i := 0
		for k := 1; k < run.Rows; k++ {
			if math.Abs(t[k]-m.t) < math.Abs(t[i]-m.t) {
				i = k
			}
		}
		g := func(n string) float64 { return run.At(n, i) }
		turret := aimDir * g("turret.position")
		h := float64(g("pose.heading") * deg2rad)
		x = append(x, [4]float64{1, turret, math.Sin(h), math.Cos(h)})
		tr = append(tr, m.trim)
		moving := ""
		if g("pose.speed") > 2 {
			moving = "  (moving)"
		}
		fmt.Fprintf(w, "%6.1f %6.1f %6.1f %8.1f %7.1f %5.0f %+6.1f%s\n", f(m.t), f(g("pose.x")), f(g("pose.y")), f(g("pose.heading")), f(turret), f(g("shooter.distance")), f(m.trim), moving)
	}
	mean := pycompat.Sum(tr) / float64(len(tr))
	fmt.Fprintf(w, "trim: mean %+.2f deg, spread %.2f (sd) over %d marks\n", f(mean), f(sd(tr, mean)), len(tr))
	if len(x) < 4 {
		return nil
	}
	const n = 4
	var a [n][n]float64
	var b, co [n]float64
	terms := make([]float64, len(x))
	sum := func(term func(k int) float64) float64 {
		for k := range x {
			terms[k] = term(k)
		}
		return pycompat.Sum(terms)
	}
	for i := range n {
		for j := range n {
			a[i][j] = sum(func(k int) float64 { return x[k][i] * x[k][j] })
		}
		b[i] = sum(func(k int) float64 { return x[k][i] * tr[k] })
	}
	for i := range n {
		a[i][i] += 1e-6
	}
	for i := range n {
		piv := a[i][i]
		for j := i + 1; j < n; j++ {
			m := a[j][i] / piv
			for k := i; k < n; k++ {
				a[j][k] -= float64(m * a[i][k])
			}
			b[j] -= float64(m * b[i])
		}
	}
	for i := n - 1; i >= 0; i-- {
		var s []float64
		for k := i + 1; k < n; k++ {
			s = append(s, a[i][k]*co[k])
		}
		co[i] = (b[i] - pycompat.Sum(s)) / a[i][i]
	}
	res := slices.Clone(tr)
	for k := range x {
		var s [n]float64
		for i := range n {
			s[i] = co[i] * x[k][i]
		}
		res[k] = tr[k] - pycompat.Sum(s[:])
	}
	scale := math.NaN()
	if math.Abs(1+co[1]) > 1e-9 {
		scale = 1 / (1 + co[1])
	}
	sq := make([]float64, len(res))
	for i, v := range res {
		sq[i] = v * v
	}
	fmt.Fprintf(w, "fit: offset %+.2f deg, %+.4f deg per turret deg (ticks/deg x %.4f), heading terms %+.2f sin %+.2f cos, residual sd %.2f deg\n",
		f(co[0]), f(co[1]), f(scale), f(co[2]), f(co[3]), f(math.Sqrt(pycompat.Sum(sq)/float64(len(res)))))
	fmt.Fprintln(w, "read it: big offset = turret not forward at INIT; scale = ticks/deg; heading terms = pose/goal error; residual = what is left")
	return nil
}
