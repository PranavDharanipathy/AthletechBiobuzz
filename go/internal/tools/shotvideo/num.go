package shotvideo

import (
	"math"
	"math/bits"
	"slices"
)

// numpy's bits of this: same summation order, so the fit lands on the same table

func pairwiseSum(a []float64) float64 {
	n := len(a)
	if n < 8 {
		s := 0.0
		for _, x := range a {
			s += x
		}
		return s
	}
	if n <= 128 {
		var r [8]float64
		copy(r[:], a[:8])
		i := 8
		for ; i < n-n%8; i += 8 {
			for k := 0; k < 8; k++ {
				r[k] += a[i+k]
			}
		}
		s := ((r[0] + r[1]) + (r[2] + r[3])) + ((r[4] + r[5]) + (r[6] + r[7]))
		for ; i < n; i++ {
			s += a[i]
		}
		return s
	}
	n2 := n / 2
	n2 -= n2 % 8
	return pairwiseSum(a[:n2]) + pairwiseSum(a[n2:])
}

func hasNaN(a []float64) bool { return slices.ContainsFunc(a, math.IsNaN) }

func median(a []float64) float64 {
	if len(a) == 0 || hasNaN(a) {
		return math.NaN()
	}
	s := slices.Clone(a)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// np.nanmean
func nanMean(a []float64) float64 {
	s := slices.Clone(a)
	n := 0
	for i, x := range s {
		if math.IsNaN(x) {
			s[i] = 0
		} else {
			n++
		}
	}
	return pairwiseSum(s) / float64(n)
}

func minMax(a []float64) (lo, hi float64) {
	lo, hi = a[0], a[0]
	for _, x := range a[1:] {
		lo, hi = min(lo, x), max(hi, x)
	}
	return
}

// np.arange: start + i*delta
func arange(start, stop, step float64) []float64 {
	n := int(math.Ceil((stop - start) / step))
	if n <= 0 {
		return nil
	}
	delta := (start + step) - start
	out := make([]float64, n)
	for i := range out {
		out[i] = start + float64(i)*delta
	}
	return out
}

func searchLeft(a []float64, x float64) int {
	lo, hi := 0, len(a)
	for lo < hi {
		m := (lo + hi) >> 1
		if a[m] < x || (math.IsNaN(x) && !math.IsNaN(a[m])) {
			lo = m + 1
		} else {
			hi = m
		}
	}
	return lo
}

func searchRight(a []float64, x float64) int {
	lo, hi := 0, len(a)
	for lo < hi {
		m := (lo + hi) >> 1
		if x < a[m] {
			hi = m
		} else {
			lo = m + 1
		}
	}
	return lo
}

func interp(x float64, xp, fp []float64) float64 {
	n := len(xp)
	if math.IsNaN(x) {
		return x
	}
	j := searchRight(xp, x) - 1
	switch {
	case j < 0:
		return fp[0]
	case j >= n-1:
		return fp[n-1]
	case xp[j] == x:
		return fp[j]
	}
	return (fp[j+1]-fp[j])/(xp[j+1]-xp[j])*(x-xp[j]) + fp[j]
}

// least squares polynomial, highest power first: Householder QR on columns scaled to unit length, like np.polyfit
func polyfit(x, y []float64, deg int) ([]float64, error) {
	m, n := len(x), deg+1
	if m == 0 || deg < 0 {
		return nil, die("cannot fit a line through no points")
	}
	a := make([][]float64, n)
	scale := make([]float64, n)
	for j := range a {
		a[j] = make([]float64, m)
		s := 0.0
		for i := range x {
			v := 1.0
			for p := 0; p < deg-j; p++ {
				v *= x[i]
			}
			a[j][i] = v
			s += v * v
		}
		scale[j] = math.Sqrt(s)
		for i := range a[j] {
			a[j][i] /= scale[j]
		}
	}
	b := slices.Clone(y)
	diag := make([]float64, n)
	for k := 0; k < n && k < m; k++ {
		norm := 0.0
		for i := k; i < m; i++ {
			norm += a[k][i] * a[k][i]
		}
		norm = math.Sqrt(norm)
		if !(norm > 1e-12) {
			continue
		}
		alpha := -math.Copysign(norm, a[k][k])
		v := slices.Clone(a[k][k:])
		v[0] -= alpha
		vv := 0.0
		for _, t := range v {
			vv += t * t
		}
		reflect := func(c []float64) {
			d := 0.0
			for i, t := range v {
				d += t * c[k+i]
			}
			d *= 2 / vv
			for i, t := range v {
				c[k+i] -= d * t
			}
		}
		for j := k + 1; j < n; j++ {
			reflect(a[j])
		}
		reflect(b)
		diag[k] = alpha
	}
	c := make([]float64, n)
	for k := n - 1; k >= 0; k-- {
		if k >= m || diag[k] == 0 {
			continue
		}
		s := b[k]
		for j := k + 1; j < n; j++ {
			s -= a[j][k] * c[j]
		}
		c[k] = s / diag[k]
	}
	for j := range c {
		c[j] = c[j]/scale[j] + 0 // never -0
	}
	return c, nil
}

func polyval(c []float64, x float64) float64 {
	y := 0.0
	for _, k := range c {
		y = y*x + k
	}
	return y
}

// numpy's default_rng: SeedSequence -> PCG64
type pcg struct{ hi, lo, incHi, incLo uint64 }

func seedWords(seed uint32) [4]uint64 {
	hashConst := uint32(0x43b0d7e5)
	hashmix := func(v uint32) uint32 {
		v ^= hashConst
		hashConst *= 0x931e8875
		v *= hashConst
		v ^= v >> 16
		return v
	}
	mix := func(x, y uint32) uint32 {
		r := x*0xca01f9dd - y*0x4973f715
		r ^= r >> 16
		return r
	}
	var pool [4]uint32
	for i := range pool {
		e := uint32(0)
		if i == 0 {
			e = seed
		}
		pool[i] = hashmix(e)
	}
	for src := range pool {
		for dst := range pool {
			if src != dst {
				pool[dst] = mix(pool[dst], hashmix(pool[src]))
			}
		}
	}
	var words [8]uint32
	h := uint32(0x8b51f9dd)
	for i := range words {
		v := pool[i%4] ^ h
		h *= 0x58f38ded
		v *= h
		v ^= v >> 16
		words[i] = v
	}
	var out [4]uint64
	for i := range out {
		out[i] = uint64(words[2*i]) | uint64(words[2*i+1])<<32
	}
	return out
}

func (p *pcg) step() {
	const mulHi, mulLo = 0x2360ed051fc65da4, 0x4385df649fccf645
	hi, lo := bits.Mul64(p.lo, mulLo)
	hi += p.hi*mulLo + p.lo*mulHi
	lo, carry := bits.Add64(lo, p.incLo, 0)
	hi, _ = bits.Add64(hi, p.incHi, carry)
	p.hi, p.lo = hi, lo
}

func newRNG(seed uint32) *pcg {
	w := seedWords(seed)
	p := &pcg{incHi: w[2]<<1 | w[3]>>63, incLo: w[3]<<1 | 1}
	p.step()
	lo, carry := bits.Add64(p.lo, w[1], 0)
	hi, _ := bits.Add64(p.hi, w[0], carry)
	p.hi, p.lo = hi, lo
	p.step()
	return p
}

func (p *pcg) float() float64 {
	p.step()
	v := bits.RotateLeft64(p.hi^p.lo, -int(p.hi>>58))
	return float64(v>>11) / (1 << 53)
}

// cdf of Generator.choice(p=)
func choiceCDF(p []float64) []float64 {
	c := make([]float64, len(p))
	s := 0.0
	for i, x := range p {
		s += x
		c[i] = s
	}
	for i := range c {
		c[i] /= s
	}
	return c
}
