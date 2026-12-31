package py

import "math"

// Python's sin and cos (the C library's) are the nearest double nearly always, Go's are an ulp off a quarter of the time
// (sin(pi) too). Slow, only where an ulp shows: a path's points against a cutoff

type dd struct{ h, l float64 }

func two(a, b float64) dd {
	s := a + b
	t := s - a
	return dd{s, (a - (s - t)) + (b - t)}
}

func (a dd) add(b dd) dd {
	s := two(a.h, b.h)
	return two(s.h, s.l+a.l+b.l)
}

func (a dd) mul(b dd) dd {
	p := float64(a.h * b.h)
	return two(p, math.FMA(a.h, b.h, -p)+float64(a.h*b.l)+float64(a.l*b.h))
}

func (a dd) div(b float64) dd {
	q := a.h / b
	return two(q, (math.FMA(-q, b, a.h)+a.l)/b)
}

func (a dd) neg() dd { return dd{-a.h, -a.l} }

func Sin(x float64) float64 { return circle(x, 0) }
func Cos(x float64) float64 { return circle(x, 1) }

func circle(x float64, quarter int) float64 {
	if x == 0 && quarter == 0 || !(math.Abs(x) < 1e5) {
		if quarter == 0 {
			return math.Sin(x)
		}
		return math.Cos(x)
	}
	k := math.Round(x * (2 / math.Pi))
	r := dd{x, 0}
	for _, part := range [3]float64{0x1.921fb54442d18p0, 0x1.1a62633145c07p-54, -0x1.f1976b7ed8fbcp-110} { // pi/2
		p := float64(k * part)
		r = r.add(dd{-p, 0}).add(dd{-math.FMA(k, part, -p), 0})
	}
	n := (int(k)&3 + quarter) & 3
	sq, s := r.mul(r), dd{1, 0}
	// sin: /(2*3), /(4*5)...  cos: /(1*2), /(3*4)...
	for i := 27 - n&1; i > 1; i -= 2 {
		s = sq.mul(s).div(float64(-i * (i - 1))).add(dd{1, 0})
	}
	if n&1 == 0 {
		s = s.mul(r)
	}
	if n&2 != 0 {
		s = s.neg()
	}
	return s.h + s.l
}
