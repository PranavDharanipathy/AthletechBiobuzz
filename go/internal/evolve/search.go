package evolve

import (
	"context"
	"math"
	"math/rand/v2"
	"sort"
)

type search struct {
	lab    *Lab
	space  *Space
	budget int
	spent  int
	//everything measured on all the training seeds
	full map[string]Rank
}

func (s *search) score(ctx context.Context, cands []Candidate, seeds []int64) ([]Score, error) {
	s.spent += len(cands)
	scores, err := s.lab.Score(ctx, cands, seeds)
	if err == nil && len(seeds) == len(s.lab.Seeds.Train) {
		for i, c := range cands {
			s.keep(Rank{c, scores[i], len(seeds)})
		}
	}
	return scores, err
}

func (s *search) keep(r Rank) {
	if s.full == nil {
		s.full = map[string]Rank{}
	}
	if r.Score.Err == "" {
		s.full[r.Set.String()] = r
	}
}

func (s *search) best() []Rank {
	out := make([]Rank, 0, len(s.full))
	for _, r := range s.full {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score.J != out[j].Score.J {
			return out[i].Score.J < out[j].Score.J
		}
		return out[i].Set.String() < out[j].Set.String()
	})
	return out
}

func moved(u []float64, i int, by float64) []float64 {
	v := append([]float64(nil), u...)
	v[i] = clamp(v[i]+by, 0, 1)
	return v
}

// one knob at a time, all of them tried at once, then the ones that helped together
func (s *search) coordinate(ctx context.Context, from []float64) error {
	params := s.space.Params
	step := make([]float64, len(params))
	for i, p := range params {
		step[i] = math.Max(0.25, p.least())
	}
	at := append([]float64(nil), from...)
	c, err := s.space.At(at)
	if err != nil {
		return err
	}
	first, err := s.score(ctx, []Candidate{c}, s.lab.Seeds.Train)
	if err != nil {
		return err
	}
	here := Rank{c, first[0], len(s.lab.Seeds.Train)}
	var last []float64
	for s.spent < s.budget {
		seen := map[string]bool{here.Set.String(): true}
		var cands []Candidate
		var knob []int
		add := func(u []float64, k int) error {
			c, err := s.space.At(u)
			if err != nil || seen[c.Set.String()] {
				return err
			}
			seen[c.Set.String()] = true
			cands, knob = append(cands, c), append(knob, k)
			return nil
		}
		for i, p := range params {
			for _, by := range []float64{step[i], -step[i], step[i] / 3, -step[i] / 3} {
				if math.Abs(by) >= p.least()*0.99 {
					if err := add(moved(at, i, by), i); err != nil {
						return err
					}
				}
			}
		}
		if last != nil {
			v := make([]float64, len(at))
			for i := range v {
				v[i] = clamp(at[i]+last[i], 0, 1)
			}
			if err := add(v, -1); err != nil {
				return err
			}
		}
		if len(cands) == 0 {
			break
		}
		s.spent += len(cands)
		ranks, err := s.lab.Halve(ctx, cands)
		if err != nil {
			return err
		}
		which := map[string]int{}
		for i, c := range cands {
			which[c.Set.String()] = knob[i]
		}
		best := here
		helped := map[int][]float64{}
		var by []int
		for _, r := range ranks {
			if r.Seeds != len(s.lab.Seeds.Train) || r.Score.Err != "" {
				continue
			}
			s.keep(r)
			if r.Score.J >= here.Score.J {
				continue
			}
			if r.Score.J < best.Score.J {
				best = r
			}
			if k := which[r.Set.String()]; k >= 0 && helped[k] == nil {
				helped[k] = r.At
				by = append(by, k)
			}
		}
		if len(by) > 1 {
			var both []Candidate
			v := append([]float64(nil), at...)
			for n, k := range by {
				v[k] = helped[k][k]
				if n > 0 {
					c, err := s.space.At(append([]float64(nil), v...))
					if err != nil {
						return err
					}
					both = append(both, c)
				}
			}
			scores, err := s.score(ctx, both, s.lab.Seeds.Train)
			if err != nil {
				return err
			}
			for i, x := range scores {
				if x.J < best.Score.J {
					best = Rank{both[i], x, len(s.lab.Seeds.Train)}
				}
			}
		}
		//on its own dice a change this small means nothing: smaller steps instead of a walk through noise
		better := best.Score.J < here.Score.J
		if better {
			d, se := versus(best.Score, here.Score)
			better = d+0.5*se < 0
		}
		if better {
			last = make([]float64, len(at))
			for i := range at {
				last[i] = best.At[i] - at[i]
				if last[i] != 0 {
					step[i] = math.Min(0.5, step[i]*1.3)
				} else {
					step[i] *= 0.7
				}
			}
			at, here = best.At, best
			s.lab.say("  coordinate: %+.2f%% on training seeds after %d candidates: %s", 100*here.Score.J, s.spent, here.Change)
			continue
		}
		last = nil
		small := true
		for i, p := range params {
			step[i] *= 0.4
			small = small && step[i] < p.least()
		}
		if small {
			break
		}
	}
	return nil
}

// CMA-ES (Hansen's tutorial, positive weights) in the unit box. The training seeds take turns, so it can't learn a few by heart; the
// last means and the best ones are measured on all of them at the end
func (s *search) cma(ctx context.Context, from []float64, seed int64) error {
	n := len(from)
	r := rand.New(rand.NewPCG(uint64(seed), 0x636d61))
	lambda := max(12, 4+int(3*math.Log(float64(n))))
	mean := append([]float64(nil), from...)
	var finalists []Candidate
	for round := 0; s.spent+lambda <= s.budget; round++ {
		c := newCMA(mean, 0.25, lambda)
		stale := 0
		for gen := 0; s.spent+lambda <= s.budget; gen++ {
			train := s.lab.Seeds.Train
			share := float64(s.spent) / float64(s.budget)
			m := min(len(train), max(3, int(math.Ceil(float64(len(train))*(0.25+0.75*share)))))
			seeds := make([]int64, m)
			for i := range seeds {
				seeds[i] = train[(gen*m+i)%len(train)]
			}
			points := make([][]float64, lambda)
			cands := make([]Candidate, lambda)
			for k := range points {
				points[k] = c.sample(r)
				var err error
				if cands[k], err = s.space.At(points[k]); err != nil {
					return err
				}
			}
			scores, err := s.score(ctx, cands, seeds)
			if err != nil {
				return err
			}
			values := make([]float64, lambda)
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, x := range scores {
				if x.Err == "" {
					lo, hi = math.Min(lo, x.J), math.Max(hi, x.J)
				}
			}
			if math.IsInf(lo, 1) {
				lo, hi = 0, 0
			}
			for k, x := range scores {
				values[k] = x.J
				if x.Err != "" {
					values[k] = hi + (hi - lo) + 1
				}
				//outside the box: measured at its edge, and pushed back
				var out float64
				for i := range points[k] {
					out += sq(points[k][i] - clamp(points[k][i], 0, 1))
				}
				values[k] += out * (math.Abs(hi-lo) + 1e-6) * 20
			}
			by := make([]int, lambda)
			for k := range by {
				by[k] = k
			}
			sort.SliceStable(by, func(a, b int) bool { return values[by[a]] < values[by[b]] })
			c.update(points, by)
			finalists = append(finalists, cands[by[0]])
			if hi-lo < 1e-9 {
				stale++
			}
			if stale > 5 || c.sigma*c.spread() < 1.0/2048 || c.sigma > 1e3 {
				break
			}
		}
		at := make([]float64, n)
		for i := range at {
			at[i] = clamp(c.mean[i], 0, 1)
		}
		end, err := s.space.At(at)
		if err != nil {
			return err
		}
		pick := []Candidate{end}
		seen := map[string]bool{end.Set.String(): true}
		for i := len(finalists) - 1; i >= 0 && len(pick) < 8; i-- {
			if k := finalists[i].Set.String(); !seen[k] {
				seen[k] = true
				pick = append(pick, finalists[i])
			}
		}
		if _, err := s.score(ctx, pick, s.lab.Seeds.Train); err != nil {
			return err
		}
		if b := s.best(); len(b) > 0 {
			s.lab.say("  cma-es round %d: %+.2f%% on training seeds after %d candidates: %s", round+1, 100*b[0].Score.J, s.spent, b[0].Change)
		}
		//what's left of the budget: again from somewhere else, wider
		lambda *= 2
		for i := range mean {
			mean[i] = r.Float64()
		}
	}
	return nil
}

type cmaState struct {
	n, lambda, mu       int
	w                   []float64
	mueff, cc, cs       float64
	c1, cmu, damps, chi float64
	mean, pc, ps        []float64
	cov, b              [][]float64
	d                   []float64
	sigma               float64
	gen                 int
}

func newCMA(mean []float64, sigma float64, lambda int) *cmaState {
	n := len(mean)
	c := &cmaState{n: n, lambda: lambda, mu: lambda / 2, sigma: sigma, mean: append([]float64(nil), mean...), pc: make([]float64, n), ps: make([]float64, n), d: make([]float64, n)}
	var sum, squares float64
	for i := range c.mu {
		c.w = append(c.w, math.Log(float64(lambda)/2+0.5)-math.Log(float64(i+1)))
		sum += c.w[i]
	}
	for i := range c.w {
		c.w[i] /= sum
		squares += sq(c.w[i])
	}
	c.mueff = 1 / squares
	f := float64(n)
	c.cc = (4 + c.mueff/f) / (f + 4 + 2*c.mueff/f)
	c.cs = (c.mueff + 2) / (f + c.mueff + 5)
	c.c1 = 2 / (sq(f+1.3) + c.mueff)
	c.cmu = math.Min(1-c.c1, 2*(c.mueff-2+1/c.mueff)/(sq(f+2)+c.mueff))
	c.damps = 1 + 2*math.Max(0, math.Sqrt((c.mueff-1)/(f+1))-1) + c.cs
	c.chi = math.Sqrt(f) * (1 - 1/(4*f) + 1/(21*f*f))
	for i := range n {
		c.cov = append(c.cov, make([]float64, n))
		c.b = append(c.b, make([]float64, n))
		c.cov[i][i], c.b[i][i], c.d[i] = 1, 1, 1
	}
	return c
}

func (c *cmaState) sample(r *rand.Rand) []float64 {
	z := make([]float64, c.n)
	for i := range z {
		z[i] = c.d[i] * r.NormFloat64()
	}
	x := make([]float64, c.n)
	for i := range x {
		for j := range z {
			x[i] += c.b[i][j] * z[j]
		}
		x[i] = c.mean[i] + c.sigma*x[i]
	}
	return x
}

func (c *cmaState) spread() float64 {
	m := 0.0
	for _, d := range c.d {
		m = math.Max(m, d)
	}
	return m
}

func (c *cmaState) update(points [][]float64, by []int) {
	c.gen++
	old := c.mean
	c.mean = make([]float64, c.n)
	for k := range c.mu {
		for i := range c.mean {
			c.mean[i] += c.w[k] * points[by[k]][i]
		}
	}
	y := make([]float64, c.n)
	for i := range y {
		y[i] = (c.mean[i] - old[i]) / c.sigma
	}
	//C^-1/2 y
	q := make([]float64, c.n)
	for j := range q {
		v := 0.0
		for i := range y {
			v += c.b[i][j] * y[i]
		}
		v /= c.d[j]
		for i := range q {
			q[i] += c.b[i][j] * v
		}
	}
	norm := 0.0
	for i := range c.ps {
		c.ps[i] = (1-c.cs)*c.ps[i] + math.Sqrt(c.cs*(2-c.cs)*c.mueff)*q[i]
		norm += sq(c.ps[i])
	}
	norm = math.Sqrt(norm)
	hs := 0.0
	if norm/math.Sqrt(1-math.Pow(1-c.cs, 2*float64(c.gen)))/c.chi < 1.4+2/(float64(c.n)+1) {
		hs = 1
	}
	for i := range c.pc {
		c.pc[i] = (1-c.cc)*c.pc[i] + hs*math.Sqrt(c.cc*(2-c.cc)*c.mueff)*y[i]
	}
	for i := range c.cov {
		for j := range c.cov {
			v := (1-c.c1-c.cmu)*c.cov[i][j] + c.c1*(c.pc[i]*c.pc[j]+(1-hs)*c.cc*(2-c.cc)*c.cov[i][j])
			for k := range c.mu {
				p := points[by[k]]
				v += c.cmu * c.w[k] * (p[i] - old[i]) / c.sigma * (p[j] - old[j]) / c.sigma
			}
			c.cov[i][j] = v
		}
	}
	for i := range c.cov {
		for j := range i {
			m := (c.cov[i][j] + c.cov[j][i]) / 2
			c.cov[i][j], c.cov[j][i] = m, m
		}
	}
	c.sigma *= math.Exp(math.Min(1, (c.cs/c.damps)*(norm/c.chi-1)))
	values, vectors := eigen(c.cov)
	c.b = vectors
	for i, v := range values {
		c.d[i] = math.Sqrt(math.Max(v, 1e-20))
	}
}

// Jacobi rotations; vectors are the columns
func eigen(m [][]float64) ([]float64, [][]float64) {
	n := len(m)
	a := make([][]float64, n)
	v := make([][]float64, n)
	for i := range m {
		a[i] = append([]float64(nil), m[i]...)
		v[i] = make([]float64, n)
		v[i][i] = 1
	}
	for range 100 {
		off, size := 0.0, 0.0
		for i := range a {
			for j := range a {
				if i != j {
					off += sq(a[i][j])
				}
				size += sq(a[i][j])
			}
		}
		if off <= 1e-26*size {
			break
		}
		for p := range n {
			for q := p + 1; q < n; q++ {
				if a[p][q] == 0 {
					continue
				}
				theta := (a[q][q] - a[p][p]) / (2 * a[p][q])
				t := 1 / (math.Abs(theta) + math.Sqrt(theta*theta+1))
				if theta < 0 {
					t = -t
				}
				c := 1 / math.Sqrt(t*t+1)
				s := t * c
				for k := range n {
					x, y := a[k][p], a[k][q]
					a[k][p], a[k][q] = c*x-s*y, s*x+c*y
				}
				for k := range n {
					x, y := a[p][k], a[q][k]
					a[p][k], a[q][k] = c*x-s*y, s*x+c*y
				}
				for k := range n {
					x, y := v[k][p], v[k][q]
					v[k][p], v[k][q] = c*x-s*y, s*x+c*y
				}
			}
		}
	}
	d := make([]float64, n)
	for i := range d {
		d[i] = a[i][i]
	}
	return d, v
}

// a knob that doesn't pay for itself goes back to what it is now: fewer things to change on the robot
func (l *Lab) prune(ctx context.Context, space *Space, r Rank, say func(string, ...any)) (Rank, error) {
	for {
		var tries []Candidate
		var names []string
		for _, p := range space.Params {
			v, ok := r.Change.Get(p.Name)
			if !ok || v == p.Now {
				continue
			}
			c, err := space.candidate(r.Change.With(p.Name, p.Now), r.At)
			if err != nil {
				return r, err
			}
			tries, names = append(tries, c), append(names, p.Name)
		}
		if len(tries) < 2 {
			return r, nil
		}
		scores, err := l.Score(ctx, tries, l.Seeds.Train)
		if err != nil {
			return r, err
		}
		pick := -1
		for i, x := range scores {
			if x.Err != "" || x.J >= 0 {
				continue
			}
			d, se := versus(x, r.Score)
			if d <= se && x.J-r.Score.J <= math.Max(se, 0.02*math.Abs(r.Score.J)) && (pick < 0 || x.J < scores[pick].J) {
				pick = i
			}
		}
		if pick < 0 {
			return r, nil
		}
		say("  %s goes back to what it is now: moving it buys nothing the noise doesn't", names[pick])
		r = Rank{tries[pick], scores[pick], len(l.Seeds.Train)}
	}
}
