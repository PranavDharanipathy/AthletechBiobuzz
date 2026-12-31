package shotvideo

import "math"

// Curve is the speed the robot runs between a table's points, line for line as Systems/Flywheel/FlywheelVelocityModel.java works it out
// (go/simtest/table_curve_test.go holds the two together). A cubic stood here while the robot had degree 6: 49 ticks/s apart at 33 in
type Curve struct {
	x, y, slopes      []float64
	coeffs            []float64
	mean, scale       float64
	through           bool
	Shortest, Longest float64
}

const (
	maxDegree   = 6
	curvePoints = 21 // from so many points on the robot goes through every one of them
)

// NewCurve says ok = false where the robot has no speed at all
func NewCurve(x, y []float64, degree int) (c *Curve, ok bool) {
	n := min(len(x), len(y))
	c = &Curve{Shortest: math.Inf(1), Longest: math.Inf(-1)}
	sum, rises := 0.0, true
	for i := range n {
		if !finite(x[i]) || !finite(y[i]) {
			continue
		}
		rises = rises && (len(c.x) == 0 || x[i] > c.x[len(c.x)-1])
		c.x, c.y = append(c.x, x[i]), append(c.y, y[i])
		sum += x[i]
		c.Shortest, c.Longest = min(c.Shortest, x[i]), max(c.Longest, x[i])
	}
	used := len(c.x)
	if used == 0 {
		return c, false
	}
	if used == n && n >= curvePoints && rises {
		c.through, c.slopes = true, pchipSlopes(c.x, c.y)
		return c, true
	}
	c.mean, c.scale = sum/float64(used), max(1e-9, (c.Longest-c.Shortest)/2)
	m := max(0, min(degree, maxDegree, used-1)) + 1
	a := make([][]float64, m)
	for r := range a {
		a[r] = make([]float64, m+1)
	}
	p := make([]float64, 2*m-1)
	for i := range c.x {
		u := (c.x[i] - c.mean) / c.scale
		p[0] = 1
		for k := 1; k < len(p); k++ {
			p[k] = p[k-1] * u
		}
		for r := range m {
			for k := range m {
				a[r][k] += p[r+k]
			}
			a[r][m] += float64(p[r] * c.y[i])
		}
	}
	c.coeffs, ok = solveRows(a)
	return c, ok
}

// At is the speed at d; past the ends the robot goes on for `past` inches and stays there
func (c *Curve) At(d, past float64) float64 {
	if math.IsNaN(d) {
		return d
	}
	d = max(c.Shortest-past, min(c.Longest+past, d))
	if c.through {
		return c.along(d)
	}
	u, y := (d-c.mean)/c.scale, 0.0
	for k := len(c.coeffs) - 1; k >= 0; k-- {
		y = float64(y*u) + c.coeffs[k]
	}
	return y
}

func (c *Curve) along(d float64) float64 {
	lo, hi := 0, len(c.x)-1
	if !(d > c.x[lo]) {
		return c.y[lo]
	}
	if d >= c.x[hi] {
		return c.y[hi]
	}
	for hi-lo > 1 {
		if mid := (lo + hi) / 2; c.x[mid] <= d {
			lo = mid
		} else {
			hi = mid
		}
	}
	h, s := c.x[hi]-c.x[lo], d-c.x[lo]
	rate := (c.y[hi] - c.y[lo]) / h
	t := (c.slopes[lo] + c.slopes[hi] - float64(2*rate)) / h
	return c.y[lo] + float64(s*(c.slopes[lo]+float64(s*((rate-c.slopes[lo])/h-t+float64(s*(t/h))))))
}

func pchipSlopes(x, y []float64) []float64 {
	n := len(x)
	m := make([]float64, n)
	h := func(i int) float64 { return x[i+1] - x[i] }
	rate := func(i int) float64 { return (y[i+1] - y[i]) / h(i) }
	for i := 1; i < n-1; i++ {
		h0, h1, d0, d1 := h(i-1), h(i), rate(i-1), rate(i)
		if d0*d1 > 0 {
			w1, w2 := float64(2*h1)+h0, h1+float64(2*h0)
			m[i] = (w1 + w2) / (w1/d0 + w2/d1)
		}
	}
	m[0] = endSlope(h(0), h(1), rate(0), rate(1))
	m[n-1] = endSlope(h(n-2), h(n-3), rate(n-2), rate(n-3))
	return m
}

func sign(v float64) float64 {
	if v > 0 {
		return 1
	}
	if v < 0 {
		return -1
	}
	return 0
}

func endSlope(h0, h1, d0, d1 float64) float64 {
	m := (float64((float64(2*h0)+h1)*d0) - float64(h0*d1)) / (h0 + h1)
	if sign(m)*sign(d0) <= 0 {
		return 0
	}
	if sign(d0)*sign(d1) <= 0 && math.Abs(m) > 3*math.Abs(d0) {
		return 3 * d0
	}
	return m
}

func solveRows(a [][]float64) ([]float64, bool) {
	m := len(a)
	for col := range m {
		pivot := col
		for r := col + 1; r < m; r++ {
			if math.Abs(a[r][col]) > math.Abs(a[pivot][col]) {
				pivot = r
			}
		}
		if math.Abs(a[pivot][col]) < 1e-12 {
			return nil, false
		}
		a[col], a[pivot] = a[pivot], a[col]
		for r := range m {
			if r == col {
				continue
			}
			f := a[r][col] / a[col][col]
			for k := col; k <= m; k++ {
				a[r][k] -= float64(f * a[col][k])
			}
		}
	}
	out := make([]float64, m)
	for r := range m {
		out[r] = a[r][m] / a[r][r]
	}
	return out, true
}

// Shifted is the table `fit --apply` writes when balls at these distances ask for this much more speed
func Shifted(distances, velocities []float64, degree int, balls []float64, more float64) (d, v []float64, err error) {
	t, err := flyTable{distances: distances, velocities: velocities, degree: degree}.changed(func(x float64) float64 { return more * seenNear(x, balls) })
	return t.distances, t.velocities, err
}
