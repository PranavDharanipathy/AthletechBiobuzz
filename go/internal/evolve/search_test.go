package evolve

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"

	"biobuzz/internal/evolve/scorers"
)

func TestMain(m *testing.M) {
	if IsWorker() {
		WorkerMain(scorers.UseFake().Vars())
	}
	dir, err := os.MkdirTemp("", "evolve")
	if err != nil {
		panic(err)
	}
	home = func() string { return dir }
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// the made-up robot without processes: thousands of searches a minute
type direct struct{ jobs int }

func (d *direct) Run(ctx context.Context, tasks []Task, cancel func(int) bool, done func(int, Outcome)) error {
	var mu sync.Mutex
	next := 0
	var wait sync.WaitGroup
	for range min(3, runtime.NumCPU()) {
		wait.Go(func() {
			f := scorers.NewFake()
			knobs, err := KnobsOf(f.Vars())
			if err != nil {
				panic(err)
			}
			start := knobs.Snapshot()
			byName := map[string]scorers.Scorer{}
			for _, s := range f.Scorers() {
				byName[s.Name] = s
			}
			for {
				mu.Lock()
				if next >= len(tasks) || ctx.Err() != nil {
					mu.Unlock()
					return
				}
				i := next
				next++
				if cancel != nil && cancel(i) {
					done(i, Outcome{Cancelled: true})
					mu.Unlock()
					continue
				}
				d.jobs++
				mu.Unlock()
				var o Outcome
				err := knobs.Restore(start)
				if err == nil {
					err = knobs.Apply(tasks[i].Set)
				}
				if err == nil {
					var r scorers.Result
					r, err = byName[tasks[i].Scorer].Run(tasks[i].World, tasks[i].Seed)
					o.Cost, o.Metrics = r.Cost, r.Metrics
				}
				if err != nil {
					o.Err = err.Error()
				}
				mu.Lock()
				done(i, o)
				mu.Unlock()
			}
		})
	}
	wait.Wait()
	return ctx.Err()
}

func fakeRun(t testing.TB, args ...string) *run {
	t.Helper()
	o, err := parseArgs(args)
	if err == nil {
		err = o.check()
	}
	if err != nil {
		t.Fatal(err)
	}
	r := &run{o: o, args: args, log: &strings.Builder{}, fake: true, dir: t.TempDir(), pool: &Pool{Size: 3}}
	r.lab = &Lab{Eval: &direct{}, Cache: NewCache(""), Log: r.log, Base: Candidate{Bin: &Binary{ID: "fake"}}}
	knobs, err := KnobsOf(scorers.NewFake().Vars())
	if err != nil {
		t.Fatal(err)
	}
	r.has = reply{Scorers: fakeInfos(), Vars: map[string]VarInfo{}}
	for n, k := range knobs {
		r.has.Vars[n] = VarInfo{k.Kind, formatValue(k.Get())}
	}
	if err := r.score(); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *run) judged(t testing.TB) []Verdict {
	t.Helper()
	ctx := context.Background()
	f, err := r.search(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(f) == 0 {
		return nil
	}
	v, err := r.lab.Judge(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func words(list []Verdict) string {
	out := fmt.Sprintf("%d verdicts", len(list))
	for _, v := range list {
		out += fmt.Sprintf("; %s %s: %v", v.Name, v.Word, v.Why)
	}
	return out
}

func at(t testing.TB, s Set, name string) float64 {
	t.Helper()
	v, ok := s.Get(name)
	if !ok {
		return 1
	}
	x, err := parseValue("double", v)
	if err != nil {
		t.Fatal(err)
	}
	return x.(float64)
}

// best is known: A 2.075, B 0.5, C 1.425, D 1 over the four worlds, with noise of 10% of the cost on top
func TestSearchFindsTheBowl(t *testing.T) {
	for _, algo := range []string{"both", "coordinate", "cma"} {
		for _, seed := range []string{"1", "2", "3"} {
			r := fakeRun(t, "search", "Fake.A=0..4", "Fake.B=0..4", "Fake.C=0..4", "Fake.D=0..4", "--score", "fake-bowl", "--algo", algo, "--seed", seed, "--train", "12")
			v := r.judged(t)
			if len(v) != 1 || !v[0].Better {
				t.Fatalf("%s seed %s: %s", algo, seed, words(v))
			}
			a, b, c, d := at(t, v[0].Change, "Fake.A"), at(t, v[0].Change, "Fake.B"), at(t, v[0].Change, "Fake.C"), at(t, v[0].Change, "Fake.D")
			//what's left over the best there is, against the 5.9 it started from
			left := 3*sq(a-2.075) + 8*sq(b-0.5) + 2*sq(c-1.425) + sq(d-1)
			t.Logf("%-10s seed %s: %s, %.3f over the best (it was 5.9), %d jobs", algo, seed, v[0].Name, left, r.lab.Ran)
			if left > 0.35 {
				t.Errorf("%s seed %s stopped %.2f over the best: %s", algo, seed, left, v[0].Name)
			}
			if r.lab.Used < leastHeld {
				t.Error("too few held-out seeds", r.lab.Used)
			}
		}
	}
}

// a bend coordinate search can't follow alone
func TestCMAFollowsTheValley(t *testing.T) {
	for _, seed := range []string{"1", "2", "3"} {
		r := fakeRun(t, "search", "Fake.A=0..3", "Fake.B=0..9", "--score", "fake-valley", "--algo", "cma", "--evals", "600", "--seed", seed, "--no-prune")
		if _, err := r.search(context.Background()); err != nil {
			t.Fatal(err)
		}
		best := r.ranks[0]
		a, b := at(t, best.Set, "Fake.A"), at(t, best.Set, "Fake.B")
		left := sq(1.8-a) + 5*sq(b-a*a)
		t.Logf("seed %s: A %.3f B %.3f, %.4f over the best", seed, a, b, left)
		if left > 0.05 {
			t.Errorf("seed %s: %.3f over the best (A %.3f B %.3f)", seed, left, a, b)
		}
	}
}

func TestSearchIsReproducible(t *testing.T) {
	play := func() ([]savedRank, []Verdict) {
		r := fakeRun(t, "search", "Fake.A=0..4", "Fake.B=0.1..4:log", "Fake.N=1..9", "Fake.ON=true,false", "--score", "fake-bowl", "--evals", "200")
		v := r.judged(t)
		var out []savedRank
		for _, k := range r.ranks {
			out = append(out, savedRank{k.Set.String(), k.Seeds, number(k.Score.J), k.Score.Err})
		}
		return out, v
	}
	a, va := play()
	b, vb := play()
	if !reflect.DeepEqual(a, b) || !reflect.DeepEqual(va, vb) {
		t.Fatal("the same search twice gave two answers")
	}
}

// the whole way: search the noise, take the best, judge it. 4 worlds make a false "better" rarer still, so the bar is on one
func TestSearchingNoiseIsRarelyBetter(t *testing.T) {
	tries := 400
	if testing.Short() {
		tries = 60
	}
	for _, worlds := range []string{"nominal", "nominal,drag"} {
		better, picked := 0, 0
		for seed := range tries {
			r := fakeRun(t, "search", "Fake.A=0..4", "Fake.B=0..4", "--score", "fake-nothing", "--worlds", worlds, "--evals", "60", "--held", "16", "--seed", formatValue(float64(seed+1)))
			for _, v := range r.judged(t) {
				picked++
				if v.Better {
					better++
				}
			}
		}
		t.Logf("%s: %d of %d searches found something on the training seeds, %d (%.1f%%) called better", worlds, picked, tries, better, 100*float64(better)/float64(tries))
		if picked < tries/2 {
			t.Error("the search didn't chase the noise, so this proves nothing")
		}
		//5% and room for luck
		if float64(better) > 0.05*float64(tries)+2 {
			t.Errorf("%s: %d of %d useless changes called better", worlds, better, tries)
		}
	}
}

// several finalists share the 2.5%
func TestSeveralFinalistsStayHonest(t *testing.T) {
	tries, better := 200, 0
	for seed := range tries {
		r := fakeRun(t, "sweep", "Fake.A=0..4:9", "--score", "fake-nothing", "--worlds", "nominal", "--finalists", "5", "--held", "16", "--seed", formatValue(float64(seed+1)))
		any := false
		for _, v := range r.judged(t) {
			any = any || v.Better
		}
		if any {
			better++
		}
	}
	t.Logf("5 finalists: some useless one called better in %.1f%%", 100*float64(better)/float64(tries))
	if better > tries/20+2 {
		t.Errorf("%d of %d", better, tries)
	}
}

func TestWorseInOneWorldIsNeverBetter(t *testing.T) {
	for seed := range 20 {
		r := fakeRun(t, "sweep", "Fake.A=0..4:9", "--score", "fake-trade", "--seed", formatValue(float64(seed+1)))
		for _, v := range r.judged(t) {
			if v.Better {
				t.Fatalf("A helps three worlds and hurts the last: %+v", v)
			}
		}
	}
	r := fakeRun(t, "compare", "--set", "Fake.A=3", "--score", "fake-trade")
	f, err := r.compare(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	v, err := r.lab.Judge(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	if v[0].Word != "WORSE" || !strings.Contains(strings.Join(v[0].Why, " "), "worse in: heavy") {
		t.Fatalf("%s %v", v[0].Word, v[0].Why)
	}
}

// the valley's best has B 3.24, past the guard's 3
func TestABrokenGuardIsOut(t *testing.T) {
	r := fakeRun(t, "compare", "--set", "Fake.A=1.8;Fake.B=3.24", "--set", "Fake.A=1.7;Fake.B=2.89", "--score", "fake-valley")
	r.o.sets = []string{"Fake.B=0", r.o.sets[0], r.o.sets[1], "Fake.TROUBLE=error"}
	f, err := r.compare(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	v, err := r.lab.Judge(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	if v[0].Word != "OUT" || !strings.Contains(v[0].Why[0], "safety") {
		t.Errorf("past the guard: %s %v", v[0].Word, v[0].Why)
	}
	if v[1].Word != "BETTER" {
		t.Errorf("inside the guard: %s %v", v[1].Word, v[1].Why)
	}
	if v[2].Word != "OUT" || !strings.Contains(v[2].Why[0], "made-up error") {
		t.Errorf("one that fails: %s %v", v[2].Word, v[2].Why)
	}
}

func TestADeadKnobIsNamedAndPruned(t *testing.T) {
	r := fakeRun(t, "search", "Fake.A=0..4", "Fake.DEAD=0..4", "--score", "fake-bowl", "--evals", "150")
	v := r.judged(t)
	if len(v) != 1 || !v[0].Better {
		t.Fatal(words(v))
	}
	if _, still := v[0].Change.Get("Fake.DEAD"); still {
		t.Error("the dead knob wasn't pruned:", v[0].Name)
	}
	if !strings.Contains(strings.Join(r.notes, "\n"), "Fake.DEAD changes nothing") {
		t.Error("nobody said it's dead:", r.notes)
	}
	r = fakeRun(t, "compare", "--set", "Fake.DEAD=3", "--score", "fake-bowl")
	f, _ := r.compare(context.Background())
	if v, err := r.lab.Judge(context.Background(), f); err != nil || v[0].Word != "NOT PROVEN" || !strings.Contains(v[0].Why[0], "changes nothing at all") {
		t.Errorf("%v %+v", err, v)
	}
}

// dropping the hopeless early has to save work and still keep the best
func TestHalvingKeepsTheBest(t *testing.T) {
	kept, jobs, whole := 0, 0, 0
	for seed := range 30 {
		r := fakeRun(t, "sweep", "Fake.A=0..4:9", "Fake.B=0..2:9", "--score", "fake-bowl", "--train", "18", "--seed", formatValue(float64(seed+1)))
		if _, err := r.search(context.Background()); err != nil {
			t.Fatal(err)
		}
		if n := r.ranks[0].Name; n == "Fake.A=2;Fake.B=0.5" {
			kept++
		}
		jobs += r.lab.Ran
		whole += 81 * 18 * 4
	}
	t.Logf("the best of 81 came first in %d of 30, with %.0f%% of the jobs", kept, 100*float64(jobs)/float64(whole))
	if kept < 27 || float64(jobs) > 0.5*float64(whole) {
		t.Errorf("kept %d of 30, %d jobs of %d", kept, jobs, whole)
	}
}

func TestHeldOutSeedsAreLocked(t *testing.T) {
	r := fakeRun(t, "sweep", "Fake.A=0..4", "--score", "fake-bowl")
	defer func() {
		if recover() == nil {
			t.Error("the search could read a held-out seed")
		}
	}()
	r.lab.Measure(context.Background(), []Candidate{r.lab.Base}, r.lab.Seeds.Held[:1])
}

func TestBaseIsWhatItsJudgedAgainst(t *testing.T) {
	r := fakeRun(t, "sweep", "Fake.A=1,2,3", "--base", "Fake.A=3;Fake.B=0.5", "--score", "fake-bowl")
	v := r.judged(t)
	if len(v) != 1 || !v[0].Better || v[0].Set.String() != "Fake.A=2;Fake.B=0.5" || v[0].Change.String() != "Fake.A=2" {
		t.Fatal(words(v))
	}
	rep := Report{Vars: r.has.Vars, Now: r.base}
	if s := strings.Join(rep.change(v[0]), "\n"); s != "Fake.A: 3 -> 2" {
		t.Fatal(s)
	}
}

func TestParams(t *testing.T) {
	good := []struct {
		spec, kind, now string
		u               float64
		want            string
	}{
		{"X=0..1", "double", "0.3", 0.5, "0.5"},
		{"X=x0.5..x2", "double", "0.082834", 0, "0.041417"},
		{"X=x0.5..x2", "double", "-3", 0, "-6"},
		{"X=1..100:log", "double", "3", 0.5, "10"},
		{"X=1..10:4", "int", "3", 0.49, "5"},
		{"X=0.0001..0.0002", "double", "0.00015", 1, "0.0002"},
		{"X=true,false", "boolean", "true", 1, "false"},
		{"X=a,b", "String", "a", 0, "a"},
	}
	for _, c := range good {
		p, err := ParseParam(c.spec, c.kind, c.now)
		if err != nil {
			t.Errorf("%s: %v", c.spec, err)
			continue
		}
		if got := p.At(c.u); got != c.want {
			t.Errorf("%s at %g: %s, want %s", c.spec, c.u, got, c.want)
		}
	}
	for _, c := range [][2]string{{"X", "double"}, {"X=", "double"}, {"X=2..1", "double"}, {"X=0..1:log", "double"}, {"X=0..1:1", "double"}, {"X=a..b", "double"}, {"X=true..false", "boolean"}, {"X=1.5,2", "int"}, {"X=NaN..1", "double"}, {"X=0..Inf", "double"}, {"X=1,2:3", "double"}} {
		if p, err := ParseParam(c[0], c[1], "1"); err == nil {
			t.Errorf("%s as a %s passes: %+v", c[0], c[1], p)
		}
	}
	//the value now isn't on the grid of rounded ones: leaving the knob alone leaves it alone
	s := &Space{Params: []Param{{Name: "X", Kind: "double", Lo: 0.04, Hi: 0.16, Now: "0.082834"}, {Name: "Y", Kind: "double", Lo: 0, Hi: 1, Now: "0.5"}}}
	c, err := s.At(moved(s.now(), 1, 0.1))
	if err != nil || c.Change.String() != "Y=0.6" {
		t.Error(c, err)
	}
}

func TestEigen(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	n := 7
	m := make([][]float64, n)
	for i := range m {
		m[i] = make([]float64, n)
	}
	for i := range m {
		for j := range i + 1 {
			m[i][j] = r.NormFloat64()
			m[j][i] = m[i][j]
		}
	}
	d, v := eigen(m)
	for i := range n {
		for j := range n {
			back, dot := 0.0, 0.0
			for k := range n {
				back += v[i][k] * d[k] * v[j][k]
				dot += v[k][i] * v[k][j]
			}
			want := 0.0
			if i == j {
				want = 1
			}
			if math.Abs(back-m[i][j]) > 1e-12 || math.Abs(dot-want) > 1e-12 {
				t.Fatalf("%d %d: %g for %g, %g", i, j, back, m[i][j], dot)
			}
		}
	}
}
