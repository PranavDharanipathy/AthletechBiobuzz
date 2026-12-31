// Package py is the bits of CPython the old tools' numbers and text depend on.
package py

import "math"

var (
	pi  float64 = math.Pi
	d2r         = pi / 180
	r2d         = 180 / pi
)

func Radians(x float64) float64 { return x * d2r }
func Degrees(x float64) float64 { return x * r2d }

// sum() of floats since 3.12 (Neumaier)
type Adder struct{ hi, c float64 }

func (a *Adder) Add(x float64) {
	t := a.hi + x
	if math.Abs(a.hi) >= math.Abs(x) {
		a.c += (a.hi - t) + x
	} else {
		a.c += (x - t) + a.hi
	}
	a.hi = t
}

func (a *Adder) Value() float64 {
	if a.c != 0 && !math.IsInf(a.c, 0) && !math.IsNaN(a.c) {
		return a.hi + a.c
	}
	return a.hi
}

func Sum(xs []float64) float64 {
	var a Adder
	for _, x := range xs {
		a.Add(x)
	}
	return a.Value()
}

// math.hypot (vector_norm), math.Hypot is an ulp off too often
func Hypot(a, b float64) float64 {
	a, b = math.Abs(a), math.Abs(b)
	if math.IsInf(a, 0) || math.IsInf(b, 0) {
		return math.Inf(1)
	}
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.NaN()
	}
	big := math.Max(a, b)
	if big == 0 {
		return big
	}
	_, e := math.Frexp(big)
	if e < -1023 {
		const tiny = 0x1p-1022
		return tiny * Hypot(a/tiny, b/tiny)
	}
	scale := math.Ldexp(1, -e)
	csum, frac1, frac2 := 1.0, 0.0, 0.0
	add := func(hi, lo float64) {
		s := csum + hi
		frac2 += (csum - s) + hi
		csum = s
		frac1 += lo
	}
	for _, x := range [2]float64{a * scale, b * scale} {
		z := float64(x * x)
		add(z, math.FMA(x, x, -z))
	}
	h := math.Sqrt(csum - 1 + (frac1 + frac2))
	z := float64(-h * h)
	add(z, math.FMA(-h, h, -z))
	x := csum - 1 + (frac1 + frac2)
	h += x / (2 * h)
	return h / scale
}
