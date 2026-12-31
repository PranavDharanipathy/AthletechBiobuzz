package evolve

import (
	"math"
	"math/bits"
	"math/rand/v2"
)

type Paired struct {
	N int
	//candidate - now, so below 0 is better
	Mean, SD, SE float64
	//two-sided interval at 1 - 2 alpha: Hi is what a one-sided test at alpha leaves
	Lo, Hi float64
	//chance of a mean this low if nothing changed: the t test's (with Hall's correction for skew, the larger of the two) and the
	//sign-flip test's
	PT, PFlip float64
}

func (p Paired) P() float64 { return math.Max(p.PT, p.PFlip) }

func NewPaired(d []float64, alpha float64) Paired {
	n := len(d)
	p := Paired{N: n, PT: 1, PFlip: 1, Lo: math.Inf(-1), Hi: math.Inf(1)}
	if n == 0 {
		p.Mean = math.NaN()
		return p
	}
	for _, x := range d {
		p.Mean += x
	}
	p.Mean /= float64(n)
	if n < 2 {
		return p
	}
	var m2, m3 float64
	for _, x := range d {
		e := x - p.Mean
		m2 += e * e
		m3 += e * e * e
	}
	p.SD = math.Sqrt(m2 / float64(n-1))
	p.SE = p.SD / math.Sqrt(float64(n))
	df := float64(n - 1)
	if p.SD <= 1e-12*math.Abs(p.Mean) || p.SD == 0 {
		//every seed says exactly the same
		p.Lo, p.Hi = p.Mean, p.Mean
		p.PFlip = signFlip(d)
		if p.Mean < 0 {
			p.PT = 0
		}
		return p
	}
	q := tQuantile(1-alpha, df)
	p.Lo, p.Hi = p.Mean-q*p.SE, p.Mean+q*p.SE
	t := p.Mean / p.SE
	p.PT = tCDF(t, df)
	if n >= 3 {
		//Hall 1992: a lopsided difference shifts t. Johnson's older one isn't monotone: a huge t with a little skew came out as p 1
		a := m3 * float64(n) / (df * float64(n-2)) / (p.SD * p.SD * p.SD) / math.Sqrt(float64(n))
		p.PT = math.Max(p.PT, tCDF(t+a*t*t/3+a*a*t*t*t/27+a/6, df))
	}
	p.PFlip = p.PT
	//every pattern costs time, and only matters where t says yes
	if p.PT <= 0.1 {
		p.PFlip = signFlip(d)
	}
	return p
}

// if nothing changed, each difference could as well have had the other sign: the share of sign patterns with a mean this low
func signFlip(d []float64) float64 {
	n := len(d)
	var sum, size float64
	for _, x := range d {
		sum += x
		size += math.Abs(x)
	}
	if size == 0 {
		return 1
	}
	limit := sum + 1e-12*size
	if n <= 16 {
		hits := 1
		all := sum
		//Gray code: one sign changes a step, starting from the pattern seen
		for i := uint(1); i < 1<<n; i++ {
			k := bits.TrailingZeros(i)
			g := i ^ i>>1
			if g>>k&1 == 1 {
				all -= 2 * d[k]
			} else {
				all += 2 * d[k]
			}
			if all <= limit {
				hits++
			}
		}
		return float64(hits) / float64(uint(1)<<n)
	}
	const draws = 40000
	r := rand.New(rand.NewPCG(uint64(n), math.Float64bits(sum)))
	hits := 1
	for range draws {
		s := 0.0
		b := r.Uint64()
		for i, x := range d {
			if i%64 == 0 && i > 0 {
				b = r.Uint64()
			}
			if b&1 == 0 {
				s += x
			} else {
				s -= x
			}
			b >>= 1
		}
		if s <= limit {
			hits++
		}
	}
	return float64(hits) / (draws + 1)
}

func tCDF(t, df float64) float64 {
	if math.IsNaN(t) {
		return math.NaN()
	}
	tail := 0.5 * betaInc(df/2, 0.5, df/(df+t*t))
	if t > 0 {
		return 1 - tail
	}
	return tail
}

func tQuantile(p, df float64) float64 {
	lo, hi := -1.0, 1.0
	for tCDF(lo, df) > p {
		lo *= 2
	}
	for tCDF(hi, df) < p {
		hi *= 2
	}
	for range 200 {
		mid := (lo + hi) / 2
		if mid == lo || mid == hi {
			break
		}
		if tCDF(mid, df) < p {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

// regularized incomplete beta, continued fraction (Lentz)
func betaInc(a, b, x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	la, _ := math.Lgamma(a)
	lb, _ := math.Lgamma(b)
	lab, _ := math.Lgamma(a + b)
	front := math.Exp(lab - la - lb + a*math.Log(x) + b*math.Log1p(-x))
	if x > (a+1)/(a+b+2) {
		return 1 - front*fraction(b, a, 1-x)/b
	}
	return front * fraction(a, b, x) / a
}

func fraction(a, b, x float64) float64 {
	const tiny = 1e-300
	clean := func(v float64) float64 {
		if math.Abs(v) < tiny {
			return tiny
		}
		return v
	}
	c, d := 1.0, 1/clean(1-(a+b)*x/(a+1))
	h := d
	for i := 1; i < 10000; i++ {
		m := float64(i)
		k := m * (b - m) * x / ((a + 2*m - 1) * (a + 2*m))
		d = 1 / clean(1+k*d)
		c = clean(1 + k/c)
		h *= d * c
		k = -(a + m) * (a + b + m) * x / ((a + 2*m) * (a + 2*m + 1))
		d = 1 / clean(1+k*d)
		c = clean(1 + k/c)
		step := d * c
		h *= step
		if math.Abs(step-1) < 1e-15 {
			break
		}
	}
	return h
}

// seeds a world needs so that this effect shows at alpha most of the time (power 0.9)
func seedsFor(mean, sd, alpha float64) int {
	if !(mean < 0) || !(sd > 0) {
		return 0
	}
	z := tQuantile(1-alpha, 1e6) + 1.2816
	return int(math.Ceil(sq(z*sd/mean))) + 2
}

func sq(x float64) float64 { return x * x }
