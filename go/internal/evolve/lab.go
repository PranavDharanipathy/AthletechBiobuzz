package evolve

import (
	"context"
	"fmt"
	"io"
	"math"
	"sort"

	"biobuzz/internal/evolve/scorers"
)

type Candidate struct {
	Name string
	//nil: the code as it is
	Bin *Binary
	//every constant to set, the ones that follow from it included
	Set Set
	//what the person changes
	Change Set
	//where it is in the search's unit box
	At []float64
	//bb evolve code: the Java it changes
	Files []string
}

type Lab struct {
	Eval   Evaluator
	Scorer scorers.Info
	Worlds []string
	Base   Candidate
	Seeds  Seeds
	Cache  *Cache
	Log    io.Writer

	Ran, Asked int
	//held-out seeds the last Judge used
	Used     int
	Busy     float64
	unlocked bool
	//constants that were changed alone: did any number move
	moves map[string]bool
	held  map[int64]bool
}

func (l *Lab) say(format string, args ...any) {
	if l.Log != nil {
		fmt.Fprintf(l.Log, format+"\n", args...)
	}
}

// [world][seed]
type Table struct {
	Cells [][]Outcome
	//why this candidate is out
	Err string
}

func (l *Lab) task(c Candidate, world string, seed int64) Task {
	bin := c.Bin
	if bin == nil {
		bin = l.Base.Bin
	}
	return Task{bin, l.Scorer.Name, world, seed, c.Set}
}

// every candidate in every world on every seed. The first error ends that candidate, not the others
func (l *Lab) Measure(ctx context.Context, cands []Candidate, seeds []int64) ([]Table, error) {
	if l.held == nil {
		l.held = map[int64]bool{}
		for _, s := range l.Seeds.Held {
			l.held[s] = true
		}
	}
	for _, s := range seeds {
		if l.held[s] && !l.unlocked {
			panic("the search reached for a held-out seed")
		}
	}
	type place struct{ c, w, s int }
	tables := make([]Table, len(cands))
	var tasks []Task
	var where [][]place
	known := map[string]int{}
	for c := range cands {
		tables[c].Cells = make([][]Outcome, len(l.Worlds))
		for w := range l.Worlds {
			tables[c].Cells[w] = make([]Outcome, len(seeds))
		}
	}
	//seed by seed, so a candidate that fails does it before the rest of its jobs start
	for s, seed := range seeds {
		for w, world := range l.Worlds {
			for c, cand := range cands {
				l.Asked++
				t := l.task(cand, world, seed)
				o, ok, err := l.Cache.get(t)
				if err != nil {
					return nil, err
				}
				if ok {
					tables[c].Cells[w][s] = o
					continue
				}
				k := t.key()
				if i, dup := known[k]; dup {
					where[i] = append(where[i], place{c, w, s})
					continue
				}
				known[k] = len(tasks)
				tasks = append(tasks, t)
				where = append(where, []place{{c, w, s}})
			}
		}
	}
	fail := func(c, w, s int, o Outcome) {
		if o.Err != "" && tables[c].Err == "" {
			tables[c].Err = fmt.Sprintf("%s, seed %d: %s", l.Worlds[w], seeds[s], o.Err)
		}
	}
	//which error is named may not hang on which came first
	for c := range cands {
		for s := range seeds {
			for w := range l.Worlds {
				fail(c, w, s, tables[c].Cells[w][s])
			}
		}
	}
	var saving error
	if len(tasks) > 0 {
		err := l.Eval.Run(ctx, tasks, func(i int) bool {
			for _, p := range where[i] {
				if tables[p.c].Err == "" {
					return false
				}
			}
			return true
		}, func(i int, o Outcome) {
			if !o.Cancelled {
				l.Ran++
				l.Busy += o.Seconds
			}
			if err := l.Cache.put(tasks[i], o); err != nil && saving == nil {
				saving = err
			}
			for _, p := range where[i] {
				tables[p.c].Cells[p.w][p.s] = o
				fail(p.c, p.w, p.s, o)
			}
		})
		if err != nil {
			return nil, err
		}
	}
	return tables, saving
}

type Score struct {
	//relative change of the mean cost, the average world plus a penalty for the worst one if that got worse. Below 0 is better
	J float64
	//relative differences to now, [world][seed]
	Rel [][]float64
	Err string
}

func scale(base []Outcome) float64 {
	var sum, squares float64
	for _, o := range base {
		sum += o.Cost
	}
	mean := sum / float64(len(base))
	for _, o := range base {
		squares += sq(o.Cost - mean)
	}
	sd := math.Sqrt(squares / math.Max(1, float64(len(base)-1)))
	return math.Max(math.Max(math.Abs(mean), sd), 1e-9)
}

func judgeAgainst(base, t Table) Score {
	if t.Err != "" {
		return Score{J: math.Inf(1), Err: t.Err}
	}
	s := Score{Rel: make([][]float64, len(t.Cells))}
	means := make([]float64, len(t.Cells))
	for w := range t.Cells {
		k := scale(base.Cells[w])
		s.Rel[w] = make([]float64, len(t.Cells[w]))
		for i := range t.Cells[w] {
			s.Rel[w][i] = (t.Cells[w][i].Cost - base.Cells[w][i].Cost) / k
			means[w] += s.Rel[w][i] / float64(len(t.Cells[w]))
		}
	}
	s.J = combine(means)
	return s
}

func combine(means []float64) float64 {
	sum, worst := 0.0, math.Inf(-1)
	for _, m := range means {
		sum += m
		worst = math.Max(worst, m)
	}
	return sum/float64(len(means)) + 2*math.Max(0, worst)
}

func (l *Lab) Score(ctx context.Context, cands []Candidate, seeds []int64) ([]Score, error) {
	tables, err := l.Measure(ctx, append([]Candidate{l.Base}, cands...), seeds)
	if err != nil {
		return nil, err
	}
	if tables[0].Err != "" {
		return nil, fmt.Errorf("the code as it is fails in the sim: %s", tables[0].Err)
	}
	out := make([]Score, len(cands))
	for i := range cands {
		out[i] = judgeAgainst(tables[0], tables[i+1])
		l.moved(cands[i], tables[0], tables[i+1])
	}
	return out, nil
}

func (l *Lab) moved(c Candidate, base, t Table) {
	if len(c.Change) != 1 || l.moves[c.Change[0].Name] {
		return
	}
	any := t.Err != ""
	for w := range t.Cells {
		for i := range t.Cells[w] {
			a, b := base.Cells[w][i], t.Cells[w][i]
			any = any || a.Cost != b.Cost || !sameMetrics(a.Metrics, b.Metrics)
		}
	}
	if l.moves == nil {
		l.moves = map[string]bool{}
	}
	l.moves[c.Change[0].Name] = any
}

// a - b over the same worlds and seeds, and how sure
func versus(a, b Score) (mean, se float64) {
	var worlds, count float64
	for w := range a.Rel {
		var m, v float64
		n := float64(len(a.Rel[w]))
		for i := range a.Rel[w] {
			m += (a.Rel[w][i] - b.Rel[w][i]) / n
		}
		for i := range a.Rel[w] {
			v += sq(a.Rel[w][i]-b.Rel[w][i]-m) / math.Max(1, n-1) / n
		}
		mean += m
		worlds += v
		count++
	}
	return mean / count, math.Sqrt(worlds) / count
}

func order(scores []Score) []int {
	at := make([]int, len(scores))
	for i := range at {
		at[i] = i
	}
	sort.SliceStable(at, func(a, b int) bool { return scores[at[a]].J < scores[at[b]].J })
	return at
}

type Rank struct {
	Candidate
	Score Score
	//seeds it was measured on before it was dropped
	Seeds int
}

// successive halving: all on a few seeds, the best third (and whoever can't be told from the best yet, up to two thirds) on three times
// as many. The best of the last round come first
func (l *Lab) Halve(ctx context.Context, cands []Candidate) ([]Rank, error) {
	const eta = 3
	train := l.Seeds.Train
	n := len(train)
	for left := len(cands); left > 2 && n > 3; left = (left + eta - 1) / eta {
		n = (n + eta - 1) / eta
	}
	n = min(max(n, 2), len(train))
	ranks := make([]Rank, len(cands))
	alive := make([]int, len(cands))
	for i, c := range cands {
		ranks[i] = Rank{Candidate: c}
		alive[i] = i
	}
	var dropped [][]int
	for {
		batch := make([]Candidate, len(alive))
		for i, a := range alive {
			batch[i] = cands[a]
		}
		scores, err := l.Score(ctx, batch, train[:n])
		if err != nil {
			return nil, err
		}
		for i, a := range alive {
			ranks[a].Score, ranks[a].Seeds = scores[i], n
		}
		by := order(scores)
		if n == len(train) {
			var last []int
			for _, i := range by {
				last = append(last, alive[i])
			}
			dropped = append(dropped, last)
			break
		}
		keep := (len(by) + eta - 1) / eta
		most := max(keep, 2*len(by)/eta)
		var stay, gone []int
		for k, i := range by {
			ok := k < keep
			if !ok && k < most && scores[i].Err == "" {
				d, se := versus(scores[i], scores[by[0]])
				ok = d-2*se <= 0
			}
			if ok && scores[i].Err == "" {
				stay = append(stay, alive[i])
			} else {
				gone = append(gone, alive[i])
			}
		}
		dropped = append(dropped, gone)
		l.say("  %d candidates on %d of %d training seeds, best %+.2f%%: %d stay", len(by), n, len(train), 100*scores[by[0]].J, len(stay))
		if len(stay) == 0 {
			break
		}
		alive = stay
		n = min(n*eta, len(train))
	}
	var out []Rank
	for i := len(dropped) - 1; i >= 0; i-- {
		for _, a := range dropped[i] {
			out = append(out, ranks[a])
		}
	}
	return out, nil
}
