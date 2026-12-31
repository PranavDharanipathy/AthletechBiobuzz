package scorers

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"sync"
	"time"
)

// Fake: a made-up robot with known best values, to try the machinery on
type Fake struct {
	A, B, C, D float64
	Dead       float64
	On         bool
	N          int32
	Trouble    string
	jobs       int
}

func NewFake() *Fake {
	return &Fake{A: 1, B: 1, C: 1, D: 1, Dead: 1, N: 3}
}

type FakeVar struct {
	Get func() any
	Set func(any) error
}

func (f *Fake) Vars() map[string]FakeVar {
	num := func(p *float64) FakeVar {
		return FakeVar{func() any { return *p }, func(v any) error {
			x, ok := v.(float64)
			if !ok {
				return fmt.Errorf("not a number: %v", v)
			}
			*p = x
			return nil
		}}
	}
	return map[string]FakeVar{
		"Fake.A": num(&f.A), "Fake.B": num(&f.B), "Fake.C": num(&f.C), "Fake.D": num(&f.D), "Fake.DEAD": num(&f.Dead),
		"Fake.ON":      {func() any { return f.On }, func(v any) error { f.On = v.(bool); return nil }},
		"Fake.N":       {func() any { return f.N }, func(v any) error { f.N = v.(int32); return nil }},
		"Fake.TROUBLE": {func() any { return f.Trouble }, func(v any) error { f.Trouble = v.(string); return nil }},
	}
}

var fakeWorlds = []string{"nominal", "drag", "low battery", "heavy"}

func bits(v ...float64) uint64 {
	h := uint64(1469598103934665603)
	for _, x := range v {
		h ^= math.Float64bits(x)
		h *= 1099511628211
		h ^= h >> 31
	}
	return h
}

// what a seed does to every candidate alike, plus what it does to this candidate only (a sim's dice fall differently)
func (f *Fake) noise(world int, seed int64, shared, own float64) float64 {
	s := rand.New(rand.NewPCG(uint64(seed), uint64(world)))
	o := rand.New(rand.NewPCG(uint64(seed)^bits(f.A, f.B, f.C, f.D, float64(f.N)), uint64(world)+99))
	return shared*s.NormFloat64() + own*o.NormFloat64()
}

func (f *Fake) trouble() error {
	switch f.Trouble {
	case "panic":
		panic("made-up panic")
	case "exit":
		os.Exit(7)
	case "flaky":
		//not from the seed: a real crash doesn't ask
		if rand.IntN(4) == 0 {
			os.Exit(7)
		}
	case "hang":
		time.Sleep(time.Hour)
	case "nan":
		f.A = math.NaN()
	case "error":
		return errors.New("made-up error")
	case "garbage":
		fmt.Fprint(os.Stdout, "half a line")
	}
	return nil
}

func (f *Fake) scorer(name, help string, cost func(world int) float64, shared, own float64) Scorer {
	return Scorer{Info: Info{Name: name, Help: help, Worlds: fakeWorlds,
		Metrics: []Metric{{Name: "raw", Better: -1}, {Name: "safety", Better: 1, Guard: true}},
		Knobs:   []string{"Fake.A", "Fake.B", "Fake.C", "Fake.D"}},
		Run: func(world string, seed int64) (Result, error) {
			if err := f.trouble(); err != nil {
				return Result{}, err
			}
			for w, n := range fakeWorlds {
				if n == world {
					raw := cost(w)
					return Result{raw + f.noise(w, seed, shared, own), map[string]float64{"raw": raw, "safety": -math.Max(0, f.B-3)}}, nil
				}
			}
			return Result{}, fmt.Errorf("no world %q", world)
		}}
}

func sq(x float64) float64 { return x * x }

func (f *Fake) Scorers() []Scorer {
	return []Scorer{
		f.scorer("fake-bowl", "best at A 2, B 0.5, C 1.5, D 1 (a little different in every world)", func(w int) float64 {
			d := 0.05 * float64(w)
			return 10 + 3*sq(f.A-2-d) + 8*sq(f.B-0.5) + 2*sq(f.C-1.5+d) + sq(f.D-1)
		}, 1, 0.3),
		f.scorer("fake-valley", "a curved narrow valley, best at A 1.8, B 3.24", func(w int) float64 {
			return 5 + sq(1.8-f.A) + 5*sq(f.B-f.A*f.A)
		}, 1, 0.1),
		f.scorer("fake-nothing", "no knob does anything: every \"better\" here is false", func(int) float64 { return 10 }, 1, 1),
		f.scorer("fake-trade", "A helps in three worlds and hurts in the last", func(w int) float64 {
			if w == 3 {
				return 10 + f.A
			}
			return 10 - f.A
		}, 1, 0.1),
		f.scorer("fake-memory", "remembers the jobs before, which a sim may not: a run on it has to end in an error", func(int) float64 {
			f.jobs++
			return 10 - f.A + 0.01*float64(f.jobs)
		}, 1, 0.1),
	}
}

var registerFake = sync.OnceValue(func() *Fake {
	f := NewFake()
	for _, s := range f.Scorers() {
		Register(s)
	}
	return f
})

func UseFake() *Fake { return registerFake() }
