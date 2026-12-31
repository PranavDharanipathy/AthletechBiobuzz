package np

import (
	"math"
	"sync/atomic"
	"testing"
)

func TestParallel(t *testing.T) {
	for _, n := range []int{0, 1, 2, 23, 24, 25, 1000} {
		hits := make([]atomic.Int32, n)
		var inner atomic.Int64
		Parallel(n, func(i int) {
			hits[i].Add(1)
			Parallel(5, func(k int) { inner.Add(int64(k)) })
		})
		for i := range hits {
			if hits[i].Load() != 1 {
				t.Errorf("%d of %d ran %d times", i, n, hits[i].Load())
			}
		}
		if inner.Load() != int64(10*n) {
			t.Errorf("inner loops of %d: %d", n, inner.Load())
		}
	}
}

func TestText(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	for _, c := range []struct{ got, want string }{
		{Sprintf("%+4.0f|%3.0f|%-6.1f|", nan, inf, -inf), "+nan|inf|-inf  |"},
		{Sprintf("%.0f %.0f %.0f %+4.0f", 0.5, 1.5, 2.5, -0.2), "0 2 2   -0"},
		{Sprintf("%.4g %.4g %.6g %.3g", 118456.0, 0.00001234, 100000.0, 0.0251), "1.185e+05 1.234e-05 100000 0.0251"},
		{Repr(1e16) + " " + Repr(1e-5) + " " + Repr(0.0001) + " " + Repr(3) + " " + Repr(123456789012345680), "1e+16 1e-05 0.0001 3.0 1.2345678901234568e+17"},
	} {
		if c.got != c.want {
			t.Errorf("%q, Python %q", c.got, c.want)
		}
	}
}

func TestOrderStatistics(t *testing.T) {
	a := []float64{5, 1, 4, 2}
	for q, want := range map[float64]float64{0: 1, 25: 1.75, 50: 3, 75: 4.25, 100: 5} {
		if got := Percentile(a, q); got != want {
			t.Errorf("percentile %v is %v, numpy %v", q, got, want)
		}
	}
	if Median(a) != 3 || Median([]float64{3, 1, 2}) != 2 || !math.IsNaN(Median([]float64{1, math.NaN()})) || !math.IsNaN(Percentile(nil, 50)) {
		t.Error("median")
	}
	if g := Arange(0, 1, 0.1); len(g) != 10 || g[3] != 0.30000000000000004 {
		t.Errorf("arange %v", g)
	}
	xp, fp := []float64{0, 1, 3}, []float64{0, 10, 30}
	for x, want := range map[float64]float64{-1: 0, 0.5: 5, 1: 10, 2: 20, 3: 30, 9: 30} {
		if got := Interp(x, xp, fp); got != want {
			t.Errorf("interp %v is %v, numpy %v", x, got, want)
		}
	}
}
