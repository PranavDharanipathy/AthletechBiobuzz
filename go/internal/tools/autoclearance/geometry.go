package autoclearance

import (
	"math"

	"biobuzz/internal/tools/fieldgeometry/py"
)

type point [2]float64

type obstacle struct {
	name string
	poly []point
}

type pose [3]float64 // x, y, heading deg

func bezier(p0 pose, c [2]point, p3 pose, t float64) point {
	u := 1 - t
	var out point
	for k := range 2 {
		out[k] = float64(u*u*u*p0[k]) + float64(3*u*u*t*c[0][k]) + float64(3*u*t*t*c[1][k]) + float64(t*t*t*p3[k])
	}
	return out
}

// shortest turn, -180..180 (Python's % takes the divisor's sign)
func turn(a, b float64) float64 {
	d := math.Mod(b-a+180, 360)
	if d < 0 {
		d += 360
	}
	return d - 180
}

func outline(x, y, h, front float64) []point {
	c, s := py.Cos(py.Radians(h)), py.Sin(py.Radians(h))
	pts := [4]point{{front, side}, {front, -side}, {-back, -side}, {-back, side}}
	out := make([]point, 4)
	for i, p := range pts {
		out[i] = point{x + float64(c*p[0]) - float64(s*p[1]), y + float64(s*p[0]) + float64(c*p[1])}
	}
	return out
}

func segDist(p, a, b point) float64 {
	ax, ay := a[0], a[1]
	dx, dy := b[0]-ax, b[1]-ay
	t := math.Max(0, math.Min(1, (float64((p[0]-ax)*dx)+float64((p[1]-ay)*dy))/math.Max(1e-12, float64(dx*dx)+float64(dy*dy))))
	return py.Hypot(p[0]-ax-float64(t*dx), p[1]-ay-float64(t*dy))
}

func inside(p point, poly []point) bool {
	in := false
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < a[0]+(p[1]-a[1])*(b[0]-a[0])/(b[1]-a[1]) {
			in = !in
		}
	}
	return in
}

// distance between two convex polygons (0 if touching/overlapping)
func clearance(rect, poly []point) float64 {
	for _, p := range rect {
		if inside(p, poly) {
			return 0
		}
	}
	for _, p := range poly {
		if inside(p, rect) {
			return 0
		}
	}
	best := math.Inf(1)
	for _, pair := range [2][2][]point{{rect, poly}, {poly, rect}} {
		q := pair[1]
		for _, p := range pair[0] {
			for i := range q {
				if d := segDist(p, q[i], q[(i+1)%len(q)]); d < best {
					best = d
				}
			}
		}
	}
	return best
}
