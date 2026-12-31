package turretfit

import (
	"math"
	"slices"
)

type vec = [params]float64

func nelder(f func(vec) float64, x0, scale vec, iters int) (vec, float64) {
	const n = params
	pts := make([]vec, n+1)
	vals := make([]float64, n+1)
	for i := range pts {
		pts[i] = x0
		if i > 0 {
			pts[i][i-1] += scale[i-1]
		}
		vals[i] = f(pts[i])
	}
	order := make([]int, n+1)
	for range iters {
		for i := range order {
			order[i] = i
		}
		slices.SortStableFunc(order, func(a, b int) int {
			x, y := vals[a], vals[b]
			switch {
			case x < y || (math.IsNaN(y) && !math.IsNaN(x)):
				return -1
			case y < x || (math.IsNaN(x) && !math.IsNaN(y)):
				return 1
			}
			return 0
		})
		p, v := make([]vec, n+1), make([]float64, n+1)
		for i, o := range order {
			p[i], v[i] = pts[o], vals[o]
		}
		pts, vals = p, v
		var c, r vec
		for k := range c {
			s := 0.0
			for i := range n {
				s += pts[i][k]
			}
			c[k] = s / n
			r[k] = c[k] + (c[k] - pts[n][k])
		}
		fr := f(r)
		switch {
		case fr < vals[0]:
			var e vec
			for k := range e {
				e[k] = c[k] + float64(2*(c[k]-pts[n][k]))
			}
			if fe := f(e); fe < fr {
				pts[n], vals[n] = e, fe
			} else {
				pts[n], vals[n] = r, fr
			}
		case fr < vals[n-1]:
			pts[n], vals[n] = r, fr
		default:
			var in vec
			for k := range in {
				in[k] = c[k] + float64(0.5*(pts[n][k]-c[k]))
			}
			if fk := f(in); fk < vals[n] {
				pts[n], vals[n] = in, fk
			} else {
				for i := 1; i <= n; i++ {
					for k := range pts[i] {
						pts[i][k] = pts[0][k] + float64(0.5*(pts[i][k]-pts[0][k]))
					}
					vals[i] = f(pts[i])
				}
			}
		}
	}
	best := 0
	for i, v := range vals {
		if math.IsNaN(v) {
			return pts[i], v
		}
		if v < vals[best] {
			best = i
		}
	}
	return pts[best], vals[best]
}
