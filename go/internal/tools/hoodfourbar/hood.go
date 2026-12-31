// Package hoodfourbar is the hood 4-bar kinematics from Onshape CAD points (was tools/hood_fourbar.py; DEV_NOTES "Hood mechanism").
package hoodfourbar

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"

	"biobuzz/internal/cli"
	"biobuzz/internal/tools/fieldgeometry/py"
)

func init() {
	cli.Register("hood", "hood 4-bar: servo travel, launch elevation range, transmission angle", Run)
}

type pt [2]float64

// Shooter Assy frame (in), from CAD 2026-10-31. y = rear(+)/forward(-), z = up
var (
	o = pt{-0.64, -4.60}
	s = pt{5.42, -2.71}
	c = pt{4.41, -3.33}
	p = pt{3.42, -2.42}
)

const hoodExitNow = 50.59

func dist(a, b pt) float64 { return py.Hypot(a[0]-b[0], a[1]-b[1]) }
func ang(a, b pt) float64  { return py.Degrees(math.Atan2(b[1]-a[1], b[0]-a[0])) }
func elev(dp float64) float64 {
	var now float64 = hoodExitNow
	return 90 - (now + dp)
}

type linkage struct{ ground, crank, coupler, rocker, branch float64 }

func (l *linkage) crankEnd(th float64) pt {
	return pt{s[0] + float64(l.crank*math.Cos(py.Radians(th))), s[1] + float64(l.crank*math.Sin(py.Radians(th)))}
}

// rocker angle at crank angle th, ok=false = can't close
func (l *linkage) solve(th, branch float64) (float64, bool) {
	e := l.crankEnd(th)
	d := dist(o, e)
	if d > l.coupler+l.rocker || d < math.Abs(l.coupler-l.rocker) {
		return 0, false
	}
	base := py.Degrees(math.Atan2(e[1]-o[1], e[0]-o[0]))
	a := py.Degrees(math.Acos((float64(l.rocker*l.rocker) + float64(d*d) - float64(l.coupler*l.coupler)) / (2 * l.rocker * d)))
	return base + float64(branch*a), true
}

// transmission angle at crank angle th
func (l *linkage) transmission(th float64) (float64, error) {
	e := l.crankEnd(th)
	ph, ok := l.solve(th, l.branch)
	if !ok {
		return 0, errors.New("linkage can't close")
	}
	q := pt{o[0] + float64(l.rocker*math.Cos(py.Radians(ph))), o[1] + float64(l.rocker*math.Sin(py.Radians(ph)))}
	v1, v2 := pt{e[0] - q[0], e[1] - q[1]}, pt{o[0] - q[0], o[1] - q[1]}
	return py.Degrees(math.Acos((float64(v1[0]*v2[0]) + float64(v1[1]*v2[1])) / (py.Hypot(v1[0], v1[1]) * py.Hypot(v2[0], v2[1])))), nil
}

// Run is `bb hood`
func Run(argv []string) int {
	if err := report(os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

type row struct{ servo, hood float64 }

func report(w io.Writer) error {
	l := &linkage{ground: dist(o, s), crank: dist(s, c), coupler: dist(c, p), rocker: dist(o, p)}
	g, cr, cp, rk := l.ground, l.crank, l.coupler, l.rocker
	fmt.Fprintf(w, "ground %.3f crank %.3f coupler %.3f rocker %.3f\n", g, cr, cp, rk)
	short, long := min(g, cr, cp, rk), max(g, cr, cp, rk)
	rest := g + cr + cp + rk - short - long
	grashof := "False"
	if short+long <= rest {
		grashof = "True"
	}
	fmt.Fprintf(w, "Grashof (s+l<=p+q): %s %.3f vs %.3f\n", grashof, short+long, rest)
	th0, ph0 := ang(s, c), ang(o, p)
	fmt.Fprintf(w, "current crank angle %.1f deg, rocker angle %.1f deg\n", th0, ph0)
	miss := func(b float64) float64 {
		v, ok := l.solve(th0, b)
		if !ok || v == 0 {
			v = 1e9
		}
		return math.Abs(v - ph0)
	}
	l.branch = 1
	if miss(-1) < miss(1) {
		l.branch = -1
	}
	at0, ok := l.solve(th0, l.branch)
	if !ok {
		return errors.New("linkage can't close where it is now")
	}
	fmt.Fprintf(w, "branch %.0f check %s\n", l.branch, py.Repr(py.Round(at0, 2)))

	var rows []row
	for k := -1800; k <= 1800; k++ {
		th := th0 + float64(float64(k)*0.1)
		if ph, ok := l.solve(th, l.branch); ok {
			rows = append(rows, row{th - th0, ph - ph0})
		}
	}
	idx := -1
	for i, r := range rows {
		if math.Abs(r.servo) < 1e-9 {
			idx = i
			break
		}
	}
	if idx < 0 {
		return errors.New("current angle not in the sweep")
	}
	lo, hi := idx, idx
	var step float64 = 0.1
	for lo > 0 && math.Abs(rows[lo-1].servo-rows[lo].servo-(-step)) < 1e-6 {
		lo--
	}
	for hi < len(rows)-1 && math.Abs(rows[hi+1].servo-rows[hi].servo-step) < 1e-6 {
		hi++
	}
	seg := rows[lo : hi+1]
	first, last := seg[0].servo, seg[len(seg)-1].servo
	fmt.Fprintf(w, "feasible servo travel from current: %+.1f .. %+.1f deg (span %.1f) (ends = linkage toggle positions)\n", first, last, last-first)
	low, high, imax := seg[0].hood, seg[0].hood, 0
	for i, r := range seg {
		low = math.Min(low, r.hood)
		if r.hood > high {
			high, imax = r.hood, i
		}
	}
	fmt.Fprintf(w, "hood rotation range: %+.1f .. %+.1f deg (span %.1f)\n", low, high, high-low)
	fmt.Fprintf(w, "launch elevation now %.1f; range %.1f .. %.1f deg\n", elev(0), elev(high), elev(low))
	fmt.Fprintln(w, "servo deg -> hood deg -> launch elev (every 20 deg)")
	for i := 0; i < len(seg); i += 200 {
		fmt.Fprintf(w, "  %+7.1f  %+6.1f  %5.1f\n", seg[i].servo, seg[i].hood, elev(seg[i].hood))
	}
	now, err := l.transmission(th0)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "transmission angle now %.1f deg (90 ideal)\n", now)
	fmt.Fprintln(w, "\nservo  hood   elev   transmission  d(elev)/d(servo)")
	for i := 0; i < len(seg); i += 50 {
		a, q := seg[i].servo, seg[i].hood
		t, err := l.transmission(th0 + a)
		if err != nil {
			return err
		}
		slope := ""
		if i > 0 {
			slope = fmt.Sprintf("%+.2f", (elev(q)-elev(seg[i-50].hood))/5)
		}
		fmt.Fprintf(w, "%+7.1f %+6.1f %5.1f  %6.1f   %s\n", a, q, elev(q), t, slope)
	}
	var mono []row
	for _, r := range seg[imax:] {
		t, err := l.transmission(th0 + r.servo)
		if err != nil {
			return err
		}
		if 30 <= t && t <= 150 {
			mono = append(mono, r)
		}
	}
	if len(mono) == 0 {
		return errors.New("no usable travel")
	}
	m0, m1 := mono[0], mono[len(mono)-1]
	fmt.Fprintf(w, "\nusable (monotonic, transmission 30-150): servo %+.1f..%+.1f (span %.0f deg) -> elev %.1f..%.1f\n",
		m0.servo, m1.servo, m1.servo-m0.servo, elev(m0.hood), elev(m1.hood))
	return nil
}
