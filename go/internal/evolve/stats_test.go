package evolve

import (
	"math"
	"math/rand/v2"
	"testing"
)

func near(t *testing.T, what string, got, want, tol float64) {
	t.Helper()
	if !(math.Abs(got-want) <= tol) {
		t.Errorf("%s: %.12g, want %.12g", what, got, want)
	}
}

// tables of Student's t
func TestStudentT(t *testing.T) {
	for _, c := range []struct{ p, df, q float64 }{{0.975, 1, 12.7062047362}, {0.975, 7, 2.36462425159}, {0.95, 15, 1.75305035569}, {0.99, 30, 2.45726154241}, {0.975, 1e6, 1.95996635}} {
		near(t, "quantile", tQuantile(c.p, c.df), c.q, 1e-7)
		near(t, "cdf", tCDF(c.q, c.df), c.p, 1e-9)
		near(t, "other tail", tCDF(-c.q, c.df), 1-c.p, 1e-9)
	}
	near(t, "cauchy", tCDF(1, 1), 0.75, 1e-14)
}

func TestSignFlipCountsEveryPattern(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 50 {
		n := 1 + r.IntN(10)
		d := make([]float64, n)
		sum := 0.0
		for i := range d {
			d[i] = float64(r.IntN(9) - 4)
			sum += d[i]
		}
		hits := 0
		for k := range 1 << n {
			s := 0.0
			for i := range d {
				s += d[i] * float64(1-2*(k>>i&1))
			}
			if s <= sum {
				hits++
			}
		}
		near(t, "share", signFlip(d), float64(hits)/float64(int(1)<<n), 1e-12)
	}
	//over 16 it draws patterns: close to the exact one
	d := make([]float64, 40)
	for i := range d {
		d[i] = r.NormFloat64() - 0.3
	}
	p := NewPaired(d, 0.025)
	near(t, "drawn against t", p.PFlip, p.PT, 0.02)
}

// what differences between two equal candidates can look like
var nulls = []struct {
	name string
	draw func(r *rand.Rand) float64
}{
	{"normal", func(r *rand.Rand) float64 { return r.NormFloat64() }},
	{"heavy tails", func(r *rand.Rand) float64 {
		return r.NormFloat64() / math.Sqrt((sq(r.NormFloat64())+sq(r.NormFloat64())+sq(r.NormFloat64()))/3)
	}},
	{"lopsided, long good side", func(r *rand.Rand) float64 { return 1 - r.ExpFloat64() }},
	{"lopsided, long bad side", func(r *rand.Rand) float64 { return r.ExpFloat64() - 1 }},
	{"whole numbers", func(r *rand.Rand) float64 { return float64(r.IntN(5) - 2) }},
	{"mostly the same", func(r *rand.Rand) float64 {
		if r.IntN(5) > 0 {
			return 0
		}
		return float64(2*r.IntN(2) - 1)
	}},
}

// the promise: nothing changed, and it says better at most 2.5% of the time (5% is the bar for the whole pipeline)
func TestNothingChangedIsRarelyBetter(t *testing.T) {
	const tries = 5000
	for _, c := range nulls {
		for _, n := range []int{leastHeld, 32, 64} {
			if n > 16 && testing.Short() {
				continue
			}
			r := rand.New(rand.NewPCG(uint64(n), 77))
			better, wide := 0, 0
			tries := tries
			if n > 16 {
				tries = 400
			}
			d := make([]float64, n)
			for range tries {
				for i := range d {
					d[i] = c.draw(r)
				}
				p := NewPaired(d, alphaBetter)
				if p.Hi < 0 && p.P() <= alphaBetter {
					better++
				}
				if p.Lo <= 0 && p.Hi >= 0 {
					wide++
				}
			}
			rate := float64(better) / float64(tries)
			t.Logf("%-26s %2d seeds: better %.2f%%, interval covers %.1f%%", c.name, n, 100*rate, 100*float64(wide)/float64(tries))
			if rate > 0.05 {
				t.Errorf("%s, %d seeds: false better %.2f%%", c.name, n, 100*rate)
			}
			if c.name == "normal" && (rate > 0.025+4*math.Sqrt(0.025/float64(tries)) || rate < 0.012) {
				t.Errorf("normal, %d seeds: %.2f%% isn't near 2.5%%", n, 100*rate)
			}
		}
	}
}

func TestRealChangesAreFound(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	mean, sd := -0.5, 1.0
	n := seedsFor(mean, sd, alphaBetter)
	found := 0
	d := make([]float64, n)
	for range 400 {
		for i := range d {
			d[i] = mean + sd*r.NormFloat64()
		}
		if p := NewPaired(d, alphaBetter); p.Hi < 0 && p.P() <= alphaBetter {
			found++
		}
	}
	t.Logf("half an sd with the %d seeds seedsFor asks: found %.1f%%", n, float64(found)/4)
	if found < 340 {
		t.Errorf("found only %d of 400", found)
	}
}

// a big sure gain stays sure however lopsided the seeds are
func TestSkewNeverHidesABigGain(t *testing.T) {
	r := rand.New(rand.NewPCG(8, 9))
	for range 200 {
		last := 1.0
		d := make([]float64, 16)
		for i := range d {
			d[i] = r.ExpFloat64() * float64(1-2*r.IntN(2))
		}
		for _, gain := range []float64{0, 1, 3, 10, 100, 1e4} {
			e := make([]float64, len(d))
			for i := range d {
				e[i] = d[i] - gain
			}
			p := NewPaired(e, alphaBetter)
			if p.PT > last+1e-12 {
				t.Fatalf("a gain of %g has p %g, a smaller one %g", gain, p.PT, last)
			}
			last = p.PT
		}
		if last > 1e-6 {
			t.Fatal("a gain of 10000 has p", last)
		}
	}
}

func TestPairedCorners(t *testing.T) {
	if p := NewPaired(nil, 0.025); p.P() != 1 {
		t.Error("nothing measured is better", p)
	}
	if p := NewPaired([]float64{-1}, 0.025); p.P() != 1 || p.Hi < 0 {
		t.Error("one seed is enough", p)
	}
	if p := NewPaired(make([]float64, 16), 0.025); p.P() != 1 || p.Hi < 0 {
		t.Error("no difference is better", p)
	}
	d := make([]float64, 16)
	for i := range d {
		d[i] = -0.1
	}
	if p := NewPaired(d, 0.025); !(p.Hi < 0) || p.P() > 1e-4 {
		t.Error("the same gain on every seed isn't seen", p)
	}
	d = d[:4]
	if p := NewPaired(d, 0.025); p.P() <= 0.025 {
		t.Error("four seeds can't say 2.5%", p)
	}
}

func TestSeedsStayApart(t *testing.T) {
	seen := map[int64]string{}
	for _, asked := range []string{"a", "b"} {
		s := NewSeeds(1, asked, 50, 500)
		train := map[int64]bool{}
		for _, x := range s.Train {
			train[x] = true
		}
		for _, x := range s.Held {
			if train[x] {
				t.Fatal("a held-out seed is a training seed")
			}
			if x <= 0 || x > math.MaxInt32 {
				t.Fatal("a sim that takes an int can't use", x)
			}
			if was := seen[x]; was != "" && was != asked {
				t.Fatal("another question got the same held-out seed")
			}
			seen[x] = asked
		}
	}
	a, b := NewSeeds(3, "x", 8, 64), NewSeeds(3, "x", 8, 64)
	for i := range a.Held {
		if a.Held[i] != b.Held[i] {
			t.Fatal("not reproducible")
		}
	}
}
