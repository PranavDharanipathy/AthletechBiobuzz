package np

import "math"

const eps = 2.220446049250313e-16

// np.linalg.lstsq (min norm, rcond = eps*max(M,N)): Householder to a small triangle, then a one-sided Jacobi SVD. cols and b are overwritten.
func Lstsq(cols [][]float64, b []float64) []float64 {
	n, m := len(cols), len(b)
	cut := eps * float64(max(m, n))
	if m > n {
		for j, x := range cols {
			tau := householder(x, j)
			if tau == 0 {
				continue
			}
			for _, c := range cols[j+1:] {
				reflect(c, x, j, tau)
			}
			reflect(b, x, j, tau)
		}
		for j := range cols {
			cols[j] = cols[j][:n]
			clear(cols[j][j+1:])
		}
		b = b[:n]
	}
	return jacobi(cols, b, cut)
}

// x[j:] -> its reflection beta in x[j] and the vector under it; tau = 0: nothing to do
func householder(x []float64, j int) float64 {
	big := 0.0
	for _, v := range x[j+1:] {
		big = max(big, math.Abs(v))
	}
	if big == 0 {
		return 0
	}
	rest := 0.0
	for _, v := range x[j+1:] {
		rest += float64((v / big) * (v / big))
	}
	alpha := x[j]
	beta := -math.Copysign(math.Hypot(alpha, big*math.Sqrt(rest)), alpha)
	s := 1 / (alpha - beta)
	for i := j + 1; i < len(x); i++ {
		x[i] *= s
	}
	x[j] = beta
	return (beta - alpha) / beta
}

func jacobi(cols [][]float64, b []float64, cut float64) []float64 {
	n := len(cols)
	v := make([][]float64, n)
	for i := range v {
		v[i] = make([]float64, n)
		v[i][i] = 1
	}
	for sweep := 0; sweep < 60; sweep++ {
		turned := false
		for p := 0; p < n-1; p++ {
			for q := p + 1; q < n; q++ {
				a, c := cols[p], cols[q]
				c = c[:len(a)]
				var app, aqq, apq float64
				for i, x := range a {
					y := c[i]
					app += float64(x * x)
					aqq += float64(y * y)
					apq += float64(x * y)
				}
				if apq == 0 || math.Abs(apq) <= eps*math.Sqrt(app*aqq) {
					continue
				}
				turned = true
				zeta := (aqq - app) / (2 * apq)
				t := math.Copysign(1, zeta) / (math.Abs(zeta) + math.Sqrt(1+float64(zeta*zeta)))
				cs := 1 / math.Sqrt(1+float64(t*t))
				sn := cs * t
				rotate(a, c, cs, sn)
				rotate(v[p], v[q], cs, sn)
			}
		}
		if !turned {
			break
		}
	}
	size := make([]float64, n)
	big := 0.0
	for j := range cols {
		s := 0.0
		for _, x := range cols[j] {
			s += float64(x * x)
		}
		size[j] = math.Sqrt(s)
		big = math.Max(big, size[j])
	}
	cut *= big
	out := make([]float64, n)
	for j := range cols {
		if !(size[j] > cut) {
			continue
		}
		d := 0.0
		for i, x := range cols[j] {
			d += float64(x * b[i])
		}
		d /= size[j] * size[j]
		for k := range out {
			out[k] += float64(v[j][k] * d)
		}
	}
	return out
}

func rotate(a, b []float64, c, s float64) {
	b = b[:len(a)]
	for i, x := range a {
		y := b[i]
		a[i] = float64(c*x) - float64(s*y)
		b[i] = float64(s*x) + float64(c*y)
	}
}

// Q of the reduced Householder QR (columns in, orthonormal columns out), cols are overwritten
func Q(cols [][]float64) [][]float64 {
	n := len(cols)
	m := len(cols[0])
	k := min(n, m)
	taus := make([]float64, k)
	for j := 0; j < k; j++ {
		x := cols[j]
		if taus[j] = householder(x, j); taus[j] == 0 {
			continue
		}
		for c := j + 1; c < n; c++ {
			reflect(cols[c], x, j, taus[j])
		}
	}
	q := make([][]float64, k)
	for c := range q {
		q[c] = make([]float64, m)
		q[c][c] = 1
		for j := k - 1; j >= 0; j-- {
			if taus[j] != 0 {
				reflect(q[c], cols[j], j, taus[j])
			}
		}
	}
	return q
}

// y -= tau v (v.y), v = [1, x[j+1:]] starting at j
func reflect(y, x []float64, j int, tau float64) {
	d := y[j]
	for i := j + 1; i < len(y); i++ {
		d += float64(x[i] * y[i])
	}
	d *= tau
	y[j] -= d
	for i := j + 1; i < len(y); i++ {
		y[i] -= float64(d * x[i])
	}
}

// np.linalg.solve; false = singular
func Solve(a [][]float64, b []float64) ([]float64, bool) {
	n := len(b)
	m := make([][]float64, n)
	for i := range m {
		m[i] = append(append([]float64{}, a[i]...), b[i])
	}
	for k := 0; k < n; k++ {
		p := k
		for i := k + 1; i < n; i++ {
			if math.Abs(m[i][k]) > math.Abs(m[p][k]) {
				p = i
			}
		}
		if m[p][k] == 0 {
			return nil, false
		}
		m[k], m[p] = m[p], m[k]
		r := 1 / m[k][k]
		for i := k + 1; i < n; i++ {
			f := m[i][k] * r
			for j := k + 1; j <= n; j++ {
				m[i][j] -= float64(f * m[k][j])
			}
		}
	}
	x := make([]float64, n)
	for i := n - 1; i >= 0; i-- {
		s := m[i][n]
		for j := i + 1; j < n; j++ {
			s -= float64(m[i][j] * x[j])
		}
		x[i] = s / m[i][i]
	}
	return x, true
}
