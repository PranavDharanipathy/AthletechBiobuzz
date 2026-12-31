package jrt

import (
	"math"
	"math/bits"
	"sync"
	"time"
)

// java.util.Random, not locked: one per goroutine
type Random struct {
	seed     uint64
	spare    float64
	hasSpare bool
}

const (
	lcgMul  = 0x5DEECE66D
	lcgMask = 1<<48 - 1
	ulp53   = 1.1102230246251565e-16
)

func NewRandom(seed int64) *Random { return &Random{seed: (uint64(seed) ^ lcgMul) & lcgMask} }

func NewRandom_() *Random { return NewRandom(freshSeed()) }

func (r *Random) SetSeed(seed int64) {
	r.seed = (uint64(seed) ^ lcgMul) & lcgMask
	r.hasSpare = false
}

func (r *Random) next(n uint) int32 {
	r.seed = (r.seed*lcgMul + 0xB) & lcgMask
	return int32(r.seed >> (48 - n))
}

func (r *Random) NextInt_() int32    { return r.next(32) }
func (r *Random) NextLong() int64    { h := int64(r.next(32)) << 32; return h + int64(r.next(32)) }
func (r *Random) NextBoolean() bool  { return r.next(1) != 0 }
func (r *Random) NextFloat() float32 { return float32(float32(r.next(24)) * 5.9604645e-8) }

func (r *Random) NextInt(b int32) int32 {
	if b <= 0 {
		panic(newThrowable(IllegalArgumentException_class, "bound must be positive", nil))
	}
	u := r.next(31)
	m := b - 1
	if b&m == 0 {
		return int32(int64(b) * int64(u) >> 31)
	}
	for {
		v := u % b
		if u-v+m >= 0 {
			return v
		}
		u = r.next(31)
	}
}

func (r *Random) NextInt_int_int(origin, bound int32) int32 {
	return boundedInt(r.NextInt_, origin, bound)
}

func (r *Random) NextDouble() float64 {
	a := (r.seed*lcgMul + 0xB) & lcgMask
	b := (a*lcgMul + 0xB) & lcgMask
	r.seed = b
	return float64(float64(int64(a>>22<<27+b>>21)) * ulp53)
}

func (r *Random) NextDouble_double(bound float64) float64 {
	return boundedDouble(r.NextDouble(), 0, bound)
}

func (r *Random) NextDouble_double_double(origin, bound float64) float64 {
	return boundedDouble(r.NextDouble(), origin, bound)
}

func (r *Random) NextGaussian() float64 {
	if r.hasSpare {
		r.hasSpare = false
		return r.spare
	}
	for {
		a := float64(2*r.NextDouble()) - 1
		b := float64(2*r.NextDouble()) - 1
		s := float64(a*a) + float64(b*b)
		if s >= 1 || s == 0 {
			continue
		}
		k := math.Sqrt(-2 * Math_log(s) / s)
		r.spare = float64(b * k)
		r.hasSpare = true
		return float64(a * k)
	}
}

func (r *Random) NextBytes(b []byte) {
	for i := 0; i < len(b); {
		v := r.next(32)
		for n := min(len(b)-i, 4); n > 0; n-- {
			b[i] = byte(v)
			v >>= 8
			i++
		}
	}
}

func throwRange() {
	panic(newThrowable(IllegalArgumentException_class, "bound must be greater than origin", nil))
}

func boundedInt(next func() int32, origin, bound int32) int32 {
	if origin >= bound {
		throwRange()
	}
	n := bound - origin
	m := n - 1
	v := next()
	switch {
	case n&m == 0:
		return v&m + origin
	case n > 0:
		for u := int32(uint32(v) >> 1); ; u = int32(uint32(next()) >> 1) {
			v = u % n
			if u+m-v >= 0 {
				return v + origin
			}
		}
	}
	for v < origin || v >= bound {
		v = next()
	}
	return v
}

func boundedDouble(v, origin, bound float64) float64 {
	if origin == 0 && !(bound > 0 && bound <= math.MaxFloat64) {
		panic(newThrowable(IllegalArgumentException_class, "bound must be finite and positive", nil))
	}
	if !(origin < bound && bound-origin <= math.MaxFloat64) {
		throwRange()
	}
	if v = float64(v*(bound-origin)) + origin; v >= bound {
		return math.Nextafter(bound, origin)
	}
	return v
}

// java.util.SplittableRandom
type SplittableRandom struct{ seed, gamma uint64 }

const goldenGamma = 0x9e3779b97f4a7c15

func NewSplittableRandom(seed int64) *SplittableRandom {
	return &SplittableRandom{uint64(seed), goldenGamma}
}

func NewSplittableRandom_() *SplittableRandom {
	s := uint64(freshSeed())
	return &SplittableRandom{mix64(s), mixGamma(s + goldenGamma)}
}

func mix64(z uint64) uint64 {
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

func mixGamma(z uint64) uint64 {
	z = (z ^ z>>33) * 0xff51afd7ed558ccd
	z = (z ^ z>>33) * 0xc4ceb9fe1a85ec53
	z = z ^ z>>33 | 1
	if bits.OnesCount64(z^z>>1) < 24 {
		z ^= 0xaaaaaaaaaaaaaaaa
	}
	return z
}

func (r *SplittableRandom) nextSeed() uint64 {
	r.seed += r.gamma
	return r.seed
}

func (r *SplittableRandom) NextLong() int64 { return int64(mix64(r.nextSeed())) }

func (r *SplittableRandom) NextInt_() int32 {
	z := r.nextSeed()
	z = (z ^ z>>33) * 0x62a9d9ed799705f5
	return int32((z ^ z>>28) * 0xcb24d0a5c88c35b3 >> 32)
}

func (r *SplittableRandom) NextInt(b int32) int32 {
	if b <= 0 {
		panic(newThrowable(IllegalArgumentException_class, "bound must be positive", nil))
	}
	v, m := r.NextInt_(), b-1
	if b&m == 0 {
		return v & m
	}
	for {
		u := int32(uint32(v) >> 1)
		if v = u % b; u+m-v >= 0 {
			return v
		}
		v = r.NextInt_()
	}
}

func (r *SplittableRandom) NextInt_int_int(origin, bound int32) int32 {
	return boundedInt(r.NextInt_, origin, bound)
}

func (r *SplittableRandom) NextDouble() float64 {
	return float64(float64(int64(mix64(r.nextSeed())>>11)) * ulp53)
}

func (r *SplittableRandom) NextDouble_double(bound float64) float64 {
	return boundedDouble(r.NextDouble(), 0, bound)
}

func (r *SplittableRandom) NextDouble_double_double(origin, bound float64) float64 {
	return boundedDouble(r.NextDouble(), origin, bound)
}

func (r *SplittableRandom) NextBoolean() bool { return r.NextInt_() < 0 }

func (r *SplittableRandom) Split() *SplittableRandom {
	s := uint64(r.NextLong())
	return &SplittableRandom{s, mixGamma(r.nextSeed())}
}

var (
	seedMu   sync.Mutex
	seedNext = mix64(uint64(time.Now().UnixNano()))
	mathRnd  *Random
)

func freshSeed() int64 {
	seedMu.Lock()
	defer seedMu.Unlock()
	seedNext += goldenGamma
	return int64(mix64(seedNext))
}

func Math_random() float64 {
	seedMu.Lock()
	defer seedMu.Unlock()
	if mathRnd == nil {
		seedNext += goldenGamma
		mathRnd = NewRandom(int64(mix64(seedNext)))
	}
	return mathRnd.NextDouble()
}
