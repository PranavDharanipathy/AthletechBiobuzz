package shottable

import (
	"cmp"
	"math"
	"slices"

	"biobuzz/internal/tools/fieldgeometry/py"
)

// Fit is the odds of every (launch angle, eta) given the counted bursts
type Fit struct {
	grid [][][3]float64
	lp   [][]float64
}

// angle NaN = not known
func NewFit(angle, angleSD float64) (*Fit, error) {
	grid, err := readGrid()
	if err != nil {
		return nil, err
	}
	f := &Fit{grid: grid}
	var prior, priorSD float64 = etaPrior, etaPriorSD
	for _, a := range angles {
		row := make([]float64, len(etas))
		known := 0.0
		if !math.IsNaN(angle) {
			z := (a - angle) / angleSD
			known = 0.5 * float64(z*z)
		}
		for j, e := range etas {
			z := math.Log(e/prior) / (priorSD / prior)
			row[j] = float64(-0.5*float64(z*z)) - known
		}
		f.lp = append(f.lp, row)
	}
	return f, nil
}

// ln(wheel*eta) of edge k (aim/lo/hi) per angle at distance d, NaN where there is no window
func (f *Fit) linesAt(d float64, k int) []float64 {
	x := math.Min(math.Max((d-dists[0])/3, -0.5), float64(len(dists))-0.5)
	i := max(0, min(int(x), len(dists)-2))
	u := x - float64(i)
	out := make([]float64, len(f.grid))
	for a, row := range f.grid {
		var v float64
		switch u {
		case 0:
			v = row[i][k]
		case 1:
			v = row[i+1][k]
		default:
			v = float64((1-u)*row[i][k]) + float64(u*row[i+1][k])
		}
		out[a] = math.NaN()
		if !math.IsNaN(v) {
			out[a] = math.Log(v / surf)
		}
	}
	return out
}

var root2 = math.Sqrt(2)

func cdf(x float64) float64 {
	return 0.5 * (1 + math.Erf(x/root2))
}

// short, in, long
func chances(lnW, lo, hi float64) [3]float64 {
	x, y := 0.0, 0.0
	if !math.IsNaN(lo) {
		x = cdf((lnW - lo) / sigma)
	}
	if !math.IsNaN(hi) {
		y = cdf((lnW - hi) / sigma)
	}
	var m float64 = missChance
	p := [3]float64{1 - x, math.Max(0, x-y), y}
	for i := range p {
		p[i] = float64(p[i]*(1-m)) + m/3
	}
	return p
}

func (f *Fit) Add(d, wheel, short, inside, long float64) {
	lo, hi := f.linesAt(d, 1), f.linesAt(d, 2)
	lnW := math.Log(wheel)
	for a := range angles {
		for j, lnE := range lnEtas {
			p := chances(lnW, lo[a]-lnE, hi[a]-lnE)
			f.lp[a][j] += float64(short*math.Log(p[0])) + float64(inside*math.Log(p[1])) + float64(long*math.Log(p[2]))
		}
	}
}

func sumAll(p [][]float64) float64 {
	rows := make([]float64, len(p))
	for i, r := range p {
		rows[i] = py.Sum(r)
	}
	return py.Sum(rows)
}

func (f *Fit) weights() [][]float64 {
	top := math.Inf(-1)
	for _, r := range f.lp {
		top = math.Max(top, slices.Max(r))
	}
	p := make([][]float64, len(f.lp))
	for i, r := range f.lp {
		p[i] = make([]float64, len(r))
		for j, v := range r {
			p[i][j] = math.Exp(v - top)
		}
	}
	total := sumAll(p)
	for _, r := range p {
		for j := range r {
			r[j] /= total
		}
	}
	return p
}

type cell struct{ w, lo, hi float64 }

func (c cell) mid() float64 { return (c.lo + c.hi) / 2 }

// speed, relative sd, half window at d
func (f *Fit) At(d float64) (speed, sd, half float64) {
	lo, hi := f.linesAt(d, 1), f.linesAt(d, 2)
	p := f.weights()
	var cells []cell
	for a := range angles {
		for j, lnE := range lnEtas {
			if !math.IsNaN(lo[a]) && !math.IsNaN(hi[a]) {
				cells = append(cells, cell{p[a][j], lo[a] - lnE, hi[a] - lnE})
			}
		}
	}
	sum := func(of func(cell) float64) float64 {
		var s py.Adder
		for _, c := range cells {
			s.Add(of(c))
		}
		return s.Value()
	}
	total := sum(func(c cell) float64 { return c.w })
	if total <= 0 {
		return math.NaN(), math.NaN(), math.NaN()
	}
	m := sum(func(c cell) float64 { return c.w * (c.lo + c.hi) / 2 }) / total
	sd = math.Sqrt(sum(func(c cell) float64 { z := c.mid() - m; return c.w * float64(z*z) }) / total)
	half = sum(func(c cell) float64 { return c.w * (c.hi - c.lo) / 2 }) / total
	if sd > 0.035 {
		sorted := slices.Clone(cells)
		slices.SortFunc(sorted, func(a, b cell) int {
			return cmp.Or(cmp.Compare(a.mid(), b.mid()), cmp.Compare(a.w, b.w))
		})
		run := 0.0
		for _, c := range sorted {
			run += c.w
			if run >= 0.5*total {
				return math.Exp(c.mid()), sd, half
			}
		}
	}
	var best, score float64
	for k := range 21 {
		x := m - 0.06 + float64(0.006*float64(k))
		got := sum(func(c cell) float64 { return c.w * chances(x, c.lo, c.hi)[1] })
		if k == 0 || got > score {
			best, score = x, got
		}
	}
	return math.Exp(best), sd, half
}

// angle, its sd, eta, its sd
func (f *Fit) Mean() (a, aSD, e, eSD float64) {
	p := f.weights()
	var s py.Adder
	for i, r := range p {
		s.Add(py.Sum(r) * angles[i])
	}
	a = s.Value()
	var se py.Adder
	for i := range angles {
		for j, eta := range etas {
			se.Add(p[i][j] * eta)
		}
	}
	e = se.Value()
	var va, ve py.Adder
	for i, r := range p {
		z := angles[i] - a
		va.Add(py.Sum(r) * float64(z*z))
	}
	for i := range angles {
		for j, eta := range etas {
			z := eta - e
			ve.Add(p[i][j] * float64(z*z))
		}
	}
	return a, math.Sqrt(va.Value()), e, math.Sqrt(ve.Value())
}
