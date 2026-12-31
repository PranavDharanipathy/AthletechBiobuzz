// Package np is the bit of numpy and Python text the fit tools need, same results to the last bit where it can matter.
package np

import (
	"math"
	"slices"
)

// numpy's pairwise sum
func Sum(a []float64) float64 {
	n := len(a)
	if n < 8 {
		r := 0.0
		for _, v := range a {
			r += v
		}
		return r
	}
	if n <= 128 {
		r0, r1, r2, r3, r4, r5, r6, r7 := a[0], a[1], a[2], a[3], a[4], a[5], a[6], a[7]
		i := 8
		for ; i < n-n%8; i += 8 {
			b := a[i : i+8 : i+8]
			r0 += b[0]
			r1 += b[1]
			r2 += b[2]
			r3 += b[3]
			r4 += b[4]
			r5 += b[5]
			r6 += b[6]
			r7 += b[7]
		}
		res := ((r0 + r1) + (r2 + r3)) + ((r4 + r5) + (r6 + r7))
		for ; i < n; i++ {
			res += a[i]
		}
		return res
	}
	h := n / 2
	h -= h % 8
	return Sum(a[:h]) + Sum(a[h:])
}

func Mean(a []float64) float64 { return Sum(a) / float64(len(a)) }

// Python 3.12+ sum() of floats (Neumaier)
func PySum(a []float64) float64 {
	s, c := 0.0, 0.0
	for _, x := range a {
		t := s + x
		if math.Abs(s) >= math.Abs(x) {
			c += (s - t) + x
		} else {
			c += (x - t) + s
		}
		s = t
	}
	if c != 0 && !math.IsInf(c, 0) && !math.IsNaN(c) {
		s += c
	}
	return s
}

// Python's max/min: the first one stays unless the next is strictly past it (so NaN depends on order)
func PyMax(a, b float64) float64 {
	if b > a {
		return b
	}
	return a
}

func PyMin(a, b float64) float64 {
	if b < a {
		return b
	}
	return a
}

func sorted(a []float64) ([]float64, bool) {
	s := slices.Clone(a)
	for _, v := range s {
		if math.IsNaN(v) {
			return nil, false
		}
	}
	slices.Sort(s)
	return s, true
}

// np.percentile, linear; q in percent; NaN if any NaN or empty
func Percentile(a []float64, q float64) float64 {
	s, ok := sorted(a)
	if !ok || len(s) == 0 {
		return math.NaN()
	}
	at := float64(len(s)-1) * (q / 100)
	i := int(math.Floor(at))
	if i >= len(s)-1 {
		return s[len(s)-1]
	}
	lo, hi, t := s[i], s[i+1], at-float64(i)
	d := hi - lo
	if t >= 0.5 {
		return hi - float64(d*(1-t))
	}
	return lo + float64(d*t)
}

func Median(a []float64) float64 {
	s, ok := sorted(a)
	n := len(s)
	if !ok || n == 0 {
		return math.NaN()
	}
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// np.searchsorted side left / right
func Left(a []float64, v float64) int {
	lo, hi := 0, len(a)
	for lo < hi {
		m := (lo + hi) >> 1
		if a[m] < v {
			lo = m + 1
		} else {
			hi = m
		}
	}
	return lo
}

func Right(a []float64, v float64) int {
	lo, hi := 0, len(a)
	for lo < hi {
		m := (lo + hi) >> 1
		if !(v < a[m]) {
			lo = m + 1
		} else {
			hi = m
		}
	}
	return lo
}

// np.interp for one x
func Interp(x float64, xp, fp []float64) float64 {
	n := len(xp)
	if math.IsNaN(x) {
		return x
	}
	if x > xp[n-1] {
		return fp[n-1]
	}
	if x < xp[0] {
		return fp[0]
	}
	j := Right(xp, x) - 1
	if j >= n-1 {
		return fp[n-1]
	}
	if xp[j] == x {
		return fp[j]
	}
	slope := (fp[j+1] - fp[j]) / (xp[j+1] - xp[j])
	r := float64(slope*(x-xp[j])) + fp[j]
	if math.IsNaN(r) {
		r = float64(slope*(x-xp[j+1])) + fp[j+1]
		if math.IsNaN(r) && fp[j] == fp[j+1] {
			r = fp[j]
		}
	}
	return r
}

// np.arange with float steps
func Arange(start, stop, step float64) []float64 {
	n := int(math.Ceil((stop - start) / step))
	if n <= 0 {
		return nil
	}
	out := make([]float64, n)
	delta := (start + step) - start
	for i := range out {
		out[i] = start + float64(float64(i)*delta)
	}
	if n > 1 {
		out[1] = start + step
	}
	out[0] = start
	return out
}

func Finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
