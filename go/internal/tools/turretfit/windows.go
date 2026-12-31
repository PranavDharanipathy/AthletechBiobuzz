package turretfit

import (
	"math"

	"biobuzz/internal/tools/flywheelfit/np"
)

const (
	horizon = 0.35
	every   = 0.25
)

var step = 0.002

type window struct {
	run            string
	t, x, u, alpha []float64
	v              float64
}

func nan0(x float64) float64 {
	switch {
	case math.IsNaN(x):
		return 0
	case math.IsInf(x, 1):
		return math.MaxFloat64
	case math.IsInf(x, -1):
		return -math.MaxFloat64
	}
	return x
}

// np.gradient over uneven times
func gradient(f, t []float64) []float64 {
	n := len(t)
	out := make([]float64, n)
	even := true
	for i := 1; i < n; i++ {
		even = even && t[i]-t[i-1] == t[1]-t[0]
	}
	h := t[1] - t[0]
	for i := 1; i < n-1; i++ {
		if even {
			out[i] = (f[i+1] - f[i-1]) / (2 * h)
			continue
		}
		d1, d2 := t[i]-t[i-1], t[i+1]-t[i]
		a := -(d2) / (d1 * (d1 + d2))
		b := (d2 - d1) / (d1 * d2)
		c := d1 / (d2 * (d1 + d2))
		out[i] = float64(a*f[i-1]) + float64(b*f[i]) + float64(c*f[i+1])
	}
	out[0] = (f[1] - f[0]) / (t[1] - t[0])
	out[n-1] = (f[n-1] - f[n-2]) / (t[n-1] - t[n-2])
	return out
}

// starts where something is happening (volts or motion): start state + (time, volts) + measured positions
func windows(rs []record) []window {
	var out []window
	for _, r := range rs {
		var t, x, u, om []float64
		for i := range r.t {
			if np.Finite(r.t[i]) && np.Finite(r.x[i]) && np.Finite(r.u[i]) {
				t = append(t, r.t[i])
				x = append(x, r.x[i])
				u = append(u, r.u[i])
				om = append(om, nan0(r.omega[i]))
			}
		}
		alpha := make([]float64, len(t))
		if len(t) > 3 {
			alpha = gradient(om, t)
		}
		vb := make([]float64, len(x))
		for i := 2; i < len(x); i++ {
			vb[i] = (x[i] - x[i-2]) / max(t[i]-t[i-2], 1e-3)
		}
		last := -1e9
		for k := 2; k < len(t); k++ {
			if t[k]-last < every {
				continue
			}
			j := np.Left(t, t[k]+horizon)
			if j >= len(t) || j-k < 6 {
				continue
			}
			a, b := k-1, j+1
			loud, low, high, gap := 0.0, x[a], x[a], math.Inf(-1)
			for i := a; i < b; i++ {
				loud = max(loud, math.Abs(u[i]))
				low, high = min(low, x[i]), max(high, x[i])
				if i > a {
					gap = max(gap, t[i]-t[i-1])
				}
			}
			if loud < 0.3 && high-low < 0.3*tpd {
				continue
			}
			if gap > 0.15 {
				continue
			}
			last = t[k]
			rel := make([]float64, b-a)
			for i := range rel {
				rel[i] = t[a+i] - t[k]
			}
			out = append(out, window{run: r.name, t: rel, x: x[a:b], v: vb[k], u: u[a:b], alpha: alpha[a:b]})
		}
	}
	return out
}
