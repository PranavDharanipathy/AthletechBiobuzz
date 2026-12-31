package sim

import (
	"math"

	"biobuzz/jrt"
)

func Stats_mean(v []float64) float64 {
	if len(v) == 0 {
		return jrt.Double_NaN
	}
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

func Stats_std(v []float64) float64 {
	if len(v) < 2 {
		return jrt.Double_NaN
	}
	m, s := Stats_mean(v), 0.0
	for _, x := range v {
		s += (x - m) * (x - m)
	}
	return math.Sqrt(s / float64(len(v)-1))
}

func Stats_rms(v []float64) float64 {
	if len(v) == 0 {
		return jrt.Double_NaN
	}
	s := 0.0
	for _, x := range v {
		s += x * x
	}
	return math.Sqrt(s / float64(len(v)))
}

func Stats_percentile(v []float64, p float64) float64 {
	if len(v) == 0 {
		return jrt.Double_NaN
	}
	s := jrt.Array_clone(v)
	jrt.Arrays_sort_doubleArray(s)
	pos := p / 100.0 * float64(len(s)-1)
	lo, hi := jrt.D2I(math.Floor(pos)), jrt.D2I(math.Ceil(pos))
	return s[lo] + (pos-float64(lo))*(s[hi]-s[lo])
}

func Stats_wilson(k, n int64) []float64 {
	if n == 0 {
		return []float64{0, 1}
	}
	z := 1.959964
	p, z2 := float64(k)/float64(n), z*z
	denom := 1 + z2/float64(n)
	centre := (p + z2/float64(2*n)) / denom
	half := z * math.Sqrt(p*(1-p)/float64(n)+z2/(4.0*float64(n)*float64(n))) / denom
	return []float64{fmax(0, centre-half), fmin(1, centre+half)}
}

func Stats_proportionStd(k, n int64) float64 {
	if n == 0 {
		return jrt.Double_NaN
	}
	p := float64(k) / float64(n)
	return math.Sqrt(fmax(p*(1-p), 0.25/float64(n)) / float64(n))
}

func Stats_normalCdf(z float64) float64 {
	if z != z {
		return jrt.Double_NaN
	}
	if z == jrt.Double_POSITIVE_INFINITY {
		return 1
	}
	if z == jrt.Double_NEGATIVE_INFINITY {
		return 0
	}
	t := 1 / (1 + 0.2316419*math.Abs(z))
	poly := t * (0.319381530 + t*(-0.356563782+t*(1.781477937+t*(-1.821255978+t*1.330274429))))
	tail := jrt.Math_exp(-z*z/2) / jrt.Math_sqrt(2*jrt.Math_PI) * poly
	return either(z >= 0, 1-tail, tail)
}

type Stats_Fit struct {
	Slope_           float64
	Intercept_       float64
	SlopeStdErr_     float64
	InterceptStdErr_ float64
	R2_              float64
	N_               int32
}

func NewStats_Fit(slope, intercept, slopeStdErr, interceptStdErr, r2 float64, n int32) *Stats_Fit {
	return &Stats_Fit{Slope_: slope, Intercept_: intercept, SlopeStdErr_: slopeStdErr, InterceptStdErr_: interceptStdErr, R2_: r2, N_: n}
}

func (f *Stats_Fit) Slope() float64 { return f.Slope_ }

func (f *Stats_Fit) Intercept() float64 { return f.Intercept_ }

func (f *Stats_Fit) SlopeStdErr() float64 { return f.SlopeStdErr_ }

func (f *Stats_Fit) InterceptStdErr() float64 { return f.InterceptStdErr_ }

func (f *Stats_Fit) R2() float64 { return f.R2_ }

func (f *Stats_Fit) N() int32 { return f.N_ }

func (f *Stats_Fit) Equals(other any) bool {
	if f == other {
		return true
	}
	o, ok := other.(*Stats_Fit)
	if !ok {
		return false
	}
	return jrt.Double_compare(f.Slope_, o.Slope_) == 0 && jrt.Double_compare(f.Intercept_, o.Intercept_) == 0 && jrt.Double_compare(f.SlopeStdErr_, o.SlopeStdErr_) == 0 && jrt.Double_compare(f.InterceptStdErr_, o.InterceptStdErr_) == 0 && jrt.Double_compare(f.R2_, o.R2_) == 0 && f.N_ == o.N_
}

func (f *Stats_Fit) HashCode() int32 {
	return jrt.Objects_hash(f.Slope_, f.Intercept_, f.SlopeStdErr_, f.InterceptStdErr_, f.R2_, f.N_)
}

func (f *Stats_Fit) ToString() string {
	return "Fit[slope=" + jrt.Str_double(f.Slope_) + ", intercept=" + jrt.Str_double(f.Intercept_) + ", slopeStdErr=" + jrt.Str_double(f.SlopeStdErr_) + ", interceptStdErr=" + jrt.Str_double(f.InterceptStdErr_) + ", r2=" + jrt.Str_double(f.R2_) + ", n=" + jrt.Str_int(f.N_) + "]"
}

func Stats_linearFit(x, y []float64) *Stats_Fit {
	n := int32(len(x))
	if n < 3 || int32(len(y)) != n {
		panic(jrt.NewIllegalArgumentException("need >= 3 points"))
	}
	mx, my, sxx, sxy, syy := Stats_mean(x), Stats_mean(y), 0.0, 0.0, 0.0
	for i := range n {
		sxx += (x[i] - mx) * (x[i] - mx)
		sxy += (x[i] - mx) * (y[i] - my)
		syy += (y[i] - my) * (y[i] - my)
	}
	if sxx == 0 {
		panic(jrt.NewIllegalArgumentException("x has no spread"))
	}
	slope := sxy / sxx
	intercept := my - slope*mx
	sse := 0.0
	for i := range n {
		e := y[i] - (intercept + slope*x[i])
		sse += e * e
	}
	s2 := sse / float64(n-2)
	slopeSe := math.Sqrt(s2 / sxx)
	interceptSe := math.Sqrt(s2 * (1.0/float64(n) + mx*mx/sxx))
	r2 := either(syy == 0, 1, 1-sse/syy)
	return NewStats_Fit(slope, intercept, slopeSe, interceptSe, r2, n)
}

type Stats_Running struct {
	N_                    int64
	Mean_, M2, Min_, Max_ float64
}

func NewStats_Running() *Stats_Running {
	return &Stats_Running{Min_: jrt.Double_POSITIVE_INFINITY, Max_: jrt.Double_NEGATIVE_INFINITY}
}

func (r *Stats_Running) Add(x float64) {
	if x != x {
		return
	}
	r.N_++
	d := x - r.Mean_
	r.Mean_ += d / float64(r.N_)
	r.M2 += d * (x - r.Mean_)
	r.Min_ = fmin(r.Min_, x)
	r.Max_ = fmax(r.Max_, x)
}

func (r *Stats_Running) N() int64 { return r.N_ }

func (r *Stats_Running) Mean() float64 { return either(r.N_ == 0, jrt.Double_NaN, r.Mean_) }

func (r *Stats_Running) Std() float64 {
	if r.N_ < 2 {
		return jrt.Double_NaN
	}
	return math.Sqrt(r.M2 / float64(r.N_-1))
}

func (r *Stats_Running) Min() float64 { return either(r.N_ == 0, jrt.Double_NaN, r.Min_) }

func (r *Stats_Running) Max() float64 { return either(r.N_ == 0, jrt.Double_NaN, r.Max_) }
