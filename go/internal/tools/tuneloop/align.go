package tuneloop

import (
	"math"

	"biobuzz/internal/tools/flywheelfit/np"
)

const (
	alignStep   = 0.01
	alignWindow = 50 // samples of the moving average that is taken off
)

// what to add to an SHT time to get the robot log's: the flywheel speed's best cross-correlation
func shtToLog(st, sv, lt, lv []float64) (lag, corr float64, ok bool) {
	st, sv = bothFinite(st, sv)
	lt, lv = bothFinite(lt, lv)
	if len(st) < 100 || len(lt) < 100 {
		return 0, 0, false
	}
	grid := np.Arange(st[0], st[len(st)-1], alignStep)
	if len(grid) < alignWindow {
		return 0, 0, false
	}
	a := highPass(resample(grid, 0, st, sv))
	guess := lt[0] - st[0]
	lags := np.Arange(guess-3, guess+3, alignStep)
	corrs := make([]float64, len(lags))
	np.Parallel(len(lags), func(i int) {
		corrs[i] = math.NaN()
		lo, hi := 0, len(grid)
		for lo < hi && grid[lo]+lags[i] < lt[0] {
			lo++
		}
		for hi > lo && grid[hi-1]+lags[i] > lt[len(lt)-1] {
			hi--
		}
		if hi-lo >= 1000 {
			corrs[i] = correlation(a[lo:hi], highPass(resample(grid, lags[i], lt, lv))[lo:hi])
		}
	})
	corr = -2
	for i, c := range corrs {
		if c > corr {
			lag, corr = lags[i], c
		}
	}
	return lag, corr, corr >= 0.5
}

func bothFinite(a, b []float64) (x, y []float64) {
	for i := range a {
		if np.Finite(a[i]) && np.Finite(b[i]) {
			x, y = append(x, a[i]), append(y, b[i])
		}
	}
	return x, y
}

// np.interp of rising points
func resample(grid []float64, lag float64, xp, fp []float64) []float64 {
	out := make([]float64, len(grid))
	last := len(xp) - 1
	j := 0
	for i, g := range grid {
		x := g + lag
		for j < last && xp[j+1] <= x {
			j++
		}
		switch {
		case x < xp[0]:
			out[i] = fp[0]
		case j == last || xp[j] == x:
			out[i] = fp[j]
		default:
			out[i] = float64((fp[j+1]-fp[j])/(xp[j+1]-xp[j])*(x-xp[j])) + fp[j]
		}
	}
	return out
}

// x minus its average over 25 samples before to 24 after (zeros past the ends)
func highPass(x []float64) []float64 {
	const before, after = alignWindow / 2, alignWindow - alignWindow/2 - 1
	out := make([]float64, len(x))
	sum := 0.0
	for i := range x {
		if i%64 == 0 {
			//summed afresh now and then, so rounding can't pile up
			sum = 0
			for _, v := range x[max(0, i-before):min(len(x), i+after+1)] {
				sum += v
			}
		} else {
			if i+after < len(x) {
				sum += x[i+after]
			}
			if i-before-1 >= 0 {
				sum -= x[i-before-1]
			}
		}
		out[i] = x[i] - sum/alignWindow
	}
	return out
}

func correlation(a, b []float64) float64 {
	ma, mb := np.Mean(a), np.Mean(b)
	var ab, aa, bb float64
	for i := range a {
		x, y := a[i]-ma, b[i]-mb
		ab += float64(x * y)
		aa += float64(x * x)
		bb += float64(y * y)
	}
	return ab / math.Sqrt(aa) / math.Sqrt(bb)
}
