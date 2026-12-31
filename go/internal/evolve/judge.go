package evolve

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
)

const (
	//one-sided: a change that does nothing is called better at most this often, whatever number of finalists shared it
	alphaBetter = 0.025
	//a guard has to be this sure to stop a change
	alphaGuard = 0.01
	leastHeld  = 16
)

type MetricRow struct {
	Name, Unit string
	Now, New   float64
	Guard      bool
	Broken     bool
}

type WorldVerdict struct {
	World    string
	Now, New float64
	//of the cost, new - now
	Diff   Paired
	Better bool
	Worse  bool
	//bit for bit what it is now, on every seed
	Same    bool
	Metrics []MetricRow
}

type Verdict struct {
	Rank
	Train  []WorldVerdict
	Worlds []WorldVerdict
	Alpha  float64
	Better bool
	Why    []string
	//BETTER, NOT PROVEN, WORSE or OUT
	Word  string
	Tests *TestCompare
}

func (l *Lab) compareWorlds(base, t Table, alpha float64) []WorldVerdict {
	var out []WorldVerdict
	for w, world := range l.Worlds {
		v := WorldVerdict{World: world}
		a, b := base.Cells[w], t.Cells[w]
		n := float64(len(a))
		d := make([]float64, len(a))
		v.Same = true
		for i := range a {
			v.Same = v.Same && b[i].Cost == a[i].Cost && sameMetrics(a[i].Metrics, b[i].Metrics)
			d[i] = b[i].Cost - a[i].Cost
			v.Now += a[i].Cost / n
			v.New += b[i].Cost / n
		}
		v.Diff = NewPaired(d, alpha)
		v.Better = v.Diff.Hi < 0 && v.Diff.P() <= alpha
		v.Worse = v.Diff.Lo > 0
		for _, m := range l.Scorer.Metrics {
			row := MetricRow{Name: m.Name, Unit: m.Unit, Guard: m.Guard}
			harm := make([]float64, len(a))
			var na, nb, both float64
			for i := range a {
				x, y := a[i].Metrics[m.Name], b[i].Metrics[m.Name]
				if !math.IsNaN(x) {
					row.Now += x
					na++
				}
				if !math.IsNaN(y) {
					row.New += y
					nb++
				}
				if !math.IsNaN(x) && !math.IsNaN(y) {
					//under 0 = worse than the slack allows, so the same one-sided test serves
					harm[int(both)] = float64(m.Better)*(y-x) + m.Slack
					both++
				}
			}
			row.Now /= na
			row.New /= nb
			if m.Guard && m.Better != 0 {
				h := NewPaired(harm[:int(both)], alphaGuard)
				row.Broken = h.Mean < 0 && h.Hi < 0 && h.P() <= alphaGuard
				//a reading that stopped existing is not a pass
				row.Broken = row.Broken || nb < na
			}
			v.Metrics = append(v.Metrics, row)
		}
		out = append(out, v)
	}
	return out
}

// how many held-out seeds: enough to see half the effect the training seeds promised, since the best of many always looks too good there
func (l *Lab) heldCount(r Rank, alpha float64) int {
	n := leastHeld
	for w := range r.Score.Rel {
		p := NewPaired(r.Score.Rel[w], alpha)
		n = max(n, seedsFor(p.Mean/2, p.SD, alpha))
	}
	return min(n, len(l.Seeds.Held))
}

// the only place the held-out seeds are used, once, on what the search settled on
func (l *Lab) Judge(ctx context.Context, finalists []Rank) ([]Verdict, error) {
	alpha := alphaBetter / float64(len(finalists))
	n := leastHeld
	cands := []Candidate{l.Base}
	at := make([]int, len(finalists))
	for i, r := range finalists {
		if r.Score.Err != "" {
			continue
		}
		n = max(n, l.heldCount(r, alpha))
		at[i] = len(cands)
		cands = append(cands, r.Candidate)
	}
	n = min(n, len(l.Seeds.Held))
	if len(cands) == 1 {
		n = 0
	}
	l.Used = n
	l.unlocked = true
	held, err := l.Measure(ctx, cands, l.Seeds.Held[:n])
	l.unlocked = false
	if err != nil {
		return nil, err
	}
	if held[0].Err != "" {
		return nil, fmt.Errorf("the code as it is fails in the sim: %s", held[0].Err)
	}
	trained, err := l.Measure(ctx, cands, l.Seeds.Train)
	if err != nil {
		return nil, err
	}
	var out []Verdict
	for i, r := range finalists {
		v := Verdict{Rank: r, Alpha: alpha}
		e := r.Score.Err
		if e == "" {
			e = held[at[i]].Err
		}
		if e != "" {
			v.Word, v.Why = "OUT", []string{"it fails in the sim: " + e}
			out = append(out, v)
			continue
		}
		v.Worlds = l.compareWorlds(held[0], held[at[i]], alpha)
		if trained[at[i]].Err == "" {
			v.Train = l.compareWorlds(trained[0], trained[at[i]], alpha)
		}
		v.decide()
		out = append(out, v)
	}
	return out, nil
}

func (v *Verdict) decide() {
	v.Better = true
	var unsure, same, worse, broken []string
	for _, w := range v.Worlds {
		if w.Same {
			same = append(same, w.World)
		} else if w.Worse {
			worse = append(worse, w.World)
		} else if !w.Better {
			unsure = append(unsure, w.World)
		}
		for _, m := range w.Metrics {
			if m.Broken {
				broken = append(broken, fmt.Sprintf("%s (%s %.4g -> %.4g)", w.World, m.Name, m.Now, m.New))
			}
		}
	}
	v.Word = "BETTER"
	if len(same) > 0 {
		v.Word = "NOT PROVEN"
		v.Why = append(v.Why, "changes nothing at all in: "+strings.Join(same, ", "))
	}
	if len(unsure) > 0 {
		v.Word = "NOT PROVEN"
		v.Why = append(v.Why, "within the noise in: "+strings.Join(unsure, ", "))
	}
	if len(worse) > 0 {
		v.Word = "WORSE"
		v.Why = append(v.Why, "worse in: "+strings.Join(worse, ", "))
	}
	if len(broken) > 0 {
		v.Word = "OUT"
		v.Why = append(v.Why, "a guard got worse in: "+strings.Join(broken, ", "))
	}
	v.Better = v.Word == "BETTER"
}

func (v *Verdict) out(why string) {
	v.Better, v.Word = false, "OUT"
	v.Why = append(v.Why, why)
}

type notRepeatable string

func (n notRepeatable) Error() string { return string(n) }

// a few of the jobs the verdict rests on, each in a process of its own: a scorer or robot code that remembers the job before gives
// other bits, and then nothing here means anything
func (l *Lab) Purity(ctx context.Context, fresh Evaluator, cands []Candidate, seeds []int64) (int, error) {
	var tasks []Task
	for i, c := range append([]Candidate{l.Base}, cands...) {
		for w, world := range l.Worlds {
			tasks = append(tasks, l.task(c, world, seeds[(i+w)%len(seeds)]))
		}
	}
	var wrong []string
	err := fresh.Run(ctx, tasks, nil, func(i int, o Outcome) {
		was, ok, err := l.Cache.get(tasks[i])
		if err != nil || !ok {
			return
		}
		if o.Err != was.Err || math.Float64bits(o.Cost) != math.Float64bits(was.Cost) || !sameMetrics(o.Metrics, was.Metrics) {
			wrong = append(wrong, fmt.Sprintf("%s seed %d: %v%s, then alone %v%s", tasks[i].World, tasks[i].Seed, was.Cost, was.Err, o.Cost, o.Err))
		}
	})
	if err != nil {
		return 0, err
	}
	if len(wrong) > 0 {
		sort.Strings(wrong)
		return 0, notRepeatable("the same job gives other numbers in a fresh process, so something remembers the job before (static state, or time in a scorer): " + strings.Join(wrong, "; ") + ". Nothing from this run counts; --fresh runs every job in its own process")
	}
	return len(tasks), nil
}

func sameMetrics(a, b map[string]float64) bool {
	if len(a) != len(b) {
		return false
	}
	for n, x := range a {
		y, ok := b[n]
		if !ok || math.Float64bits(x) != math.Float64bits(y) && !(math.IsNaN(x) && math.IsNaN(y)) {
			return false
		}
	}
	return true
}

type TestRun struct {
	Passed, Skipped int
	//name -> what it said
	Failed map[string]string
	Skips  []string
}

type TestCompare struct {
	Now, New TestRun
	//fail or skip with the change and don't without it
	Broke []string
	Fixed []string
	//fail either way
	Both []string
}

func compareTests(now, changed TestRun) *TestCompare {
	c := &TestCompare{Now: now, New: changed}
	skipped := map[string]bool{}
	for _, n := range now.Skips {
		skipped[n] = true
	}
	for n := range changed.Failed {
		if _, was := now.Failed[n]; was {
			c.Both = append(c.Both, n)
		} else {
			c.Broke = append(c.Broke, n)
		}
	}
	for _, n := range changed.Skips {
		if !skipped[n] {
			c.Broke = append(c.Broke, n+" (now skipped)")
		}
	}
	for n := range now.Failed {
		if _, still := changed.Failed[n]; !still {
			c.Fixed = append(c.Fixed, n)
		}
	}
	total := func(t TestRun) int { return t.Passed + t.Skipped + len(t.Failed) }
	if total(now) != total(changed) {
		c.Broke = append(c.Broke, fmt.Sprintf("%d tests ran, %d without the change", total(changed), total(now)))
	}
	sort.Strings(c.Broke)
	sort.Strings(c.Fixed)
	sort.Strings(c.Both)
	return c
}
