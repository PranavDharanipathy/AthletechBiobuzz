package sim

import (
	"math"

	"biobuzz/jrt"
)

type Rng struct {
	Random   *jrt.SplittableRandom
	Spare    float64
	HasSpare bool
}

func NewRng(seed int64) *Rng { return &Rng{Random: jrt.NewSplittableRandom(seed)} }

func (r *Rng) Uniform() float64 { return r.Random.NextDouble() }

func (r *Rng) Uniform_double_double(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Random.NextDouble()
}

func (r *Rng) Gaussian() float64 {
	if r.HasSpare {
		r.HasSpare = false
		return r.Spare
	}
	var u, v, s float64
	for again := true; again; again = s >= 1 || s == 0 {
		u = 2*r.Random.NextDouble() - 1
		v = 2*r.Random.NextDouble() - 1
		s = u*u + v*v
	}
	k := math.Sqrt(-2 * jrt.Math_log(s) / s)
	r.Spare = v * k
	r.HasSpare = true
	return u * k
}

func (r *Rng) Gaussian_double_double(mean, std float64) float64 { return mean + std*r.Gaussian() }

func (r *Rng) NextInt(bound int32) int32 { return r.Random.NextInt(bound) }

func (r *Rng) Split() *Rng { return NewRng(r.Random.NextLong()) }
