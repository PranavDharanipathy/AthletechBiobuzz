package gotest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"biobuzz/internal/cycle/build"
	"biobuzz/internal/cycle/job"
	"biobuzz/internal/daemon"
	"biobuzz/internal/known"
	"biobuzz/internal/repo"
)

type Options struct {
	Filter  string
	Workers int
	Timeout time.Duration // for one test
	Fresh   bool          // no cached passes
	Now     bool          // normal priority
	Each    func(*Result) // as they finish, one at a time
	Phase   func(string)
}

func target() build.Target {
	return build.Target{Name: "simtest", Dir: repo.Path("go"), Pkg: "./simtest", Test: true}
}

// Run translates, builds and tests. The error is about not getting that far; failed tests are in the report
func Run(ctx context.Context, o Options) (*Report, error) {
	start := time.Now()
	if o.Phase == nil {
		o.Phase = func(string) {}
	}
	if o.Timeout == 0 {
		o.Timeout = time.Minute
	}
	pick, err := regexp.Compile("(?i)" + o.Filter)
	if err != nil {
		return nil, fmt.Errorf("the test filter isn't a regular expression: %w", err)
	}
	exe, java, err := program(ctx, o)
	if err != nil {
		return nil, err
	}
	rep := &Report{When: start.Format("2006-01-02 15:04:05"), Exe: filepath.Base(exe.Path), Filter: o.Filter, JavaMs: ms(java), BuildMs: ms(time.Since(start) - java)}
	all, err := list(ctx, exe.Path)
	if err != nil {
		return nil, err
	}
	var tests []string
	for _, t := range all {
		if pick.MatchString(javaName(t)) || pick.MatchString(t) {
			tests = append(tests, t)
		}
	}
	if len(tests) == 0 {
		return nil, fmt.Errorf("no test matches %q (of %d)", o.Filter, len(all))
	}
	known, bad := known.Read(repo.Path(known.File))
	before := map[string]bool{}
	last := lastReport()
	for _, t := range last.Tests {
		before[t.Name] = t.Bad()
	}

	o.Phase("testing")
	r := &runner{o: o, exe: exe, known: readCosts(), results: map[string]*Result{}, mem: newMemory()}
	r.each = func(t *Result) {
		t.Before = t.Bad() && before[t.Name]
		t.Known = why(known, t)
		if o.Each != nil {
			o.Each(t)
		}
	}
	if !o.Fresh {
		tests = r.reuse(tests)
	}
	rep.Workers = workers(o.Workers)
	err = r.all(ctx, plan(tests, r.known, before), rep.Workers)
	for _, t := range r.results {
		rep.Tests = append(rep.Tests, t)
	}
	sort.Slice(rep.Tests, func(i, j int) bool { return rep.Tests[i].Name < rep.Tests[j].Name })
	rep.count()
	rep.compare(known, bad)
	rep.WallMs = ms(time.Since(start))
	if err != nil {
		return rep, err
	}
	rep.Moved = !daemon.Fresh() || exe.Changed() != ""
	return rep, errors.Join(r.known.save(), rep.save(), r.remember())
}

// the test program for the robot code as it is now, and how long the translation took
func program(ctx context.Context, o Options) (exe *build.Exe, java time.Duration, err error) {
	if _, err := os.Stat(repo.Path("go/simtest")); err != nil {
		return nil, 0, errors.New("there are no tests yet (go/simtest)")
	}
	what := ""
	for range 5 {
		o.Phase("translating")
		t := time.Now()
		if _, err := daemon.Translate(ctx); err != nil {
			return nil, java, err
		}
		java += time.Since(t)
		o.Phase("compiling")
		exe, err = target().Ensure(ctx)
		//somebody else's bb may have translated a newer save in the middle of it
		again, terr := daemon.Translate(ctx)
		if terr != nil {
			return nil, java, terr
		}
		if again.Did {
			what = "the robot's Java"
			continue
		}
		if err == nil {
			if what = exe.Changed(); what != "" {
				continue
			}
		}
		return exe, java, err
	}
	return nil, java, fmt.Errorf("%s kept changing while it was compiled", what)
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// the names, kept beside the executable they came from
func list(ctx context.Context, exe string) ([]string, error) {
	kept := exe + ".list"
	if b, err := os.ReadFile(kept); err == nil {
		if l, whole := strings.CutSuffix(string(b), "\n"+build.ListEnd); whole {
			return strings.Fields(l), nil
		}
	}
	c := job.New(ctx, exe, "-test.list", ".")
	c.Normal = true
	c.Dir, c.Env = repo.Path("Sim"), env()
	text, errs, err := c.Output()
	if err != nil {
		return nil, fmt.Errorf("the test program can't start: %w\n%s%s", err, text, errs)
	}
	var names []string
	for _, l := range strings.Fields(string(text)) {
		if strings.HasPrefix(l, "Test") {
			names = append(names, l)
		}
	}
	return names, build.WriteFile(kept, []byte(strings.Join(names, "\n")+"\n"+build.ListEnd))
}

func env() []string {
	//a trace gives the line of the assertion, not of the test
	//and what would run them on other constants (bb evolve's), in another folder or write their output elsewhere is for whoever starts them by hand
	return append(os.Environ(), "BB_ROOT="+repo.Root(), "JRT_TRACE=1", "GOTRACEBACK=all", "GOGC=400", "GOMEMLIMIT=1GiB", "BB_SET=", "JRT_SIM=", "JRT_OUT=", "GODEBUG=", "BB_FRESH=")
}

type runner struct {
	o     Options
	exe   *build.Exe
	known costs
	mem   *memory
	each  func(*Result)

	mu      sync.Mutex
	results map[string]*Result
	records []*record
	broken  error
}

func (r *runner) add(t *Result) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results[t.test] = t
	r.each(t)
}

func (r *runner) all(ctx context.Context, waiting []*group, n int) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	type ended struct {
		was   *group
		again []*group
	}
	done := make(chan ended)
	running := 0
	for len(waiting) > 0 || running > 0 {
		for running < n && ctx.Err() == nil {
			i := r.mem.pick(waiting)
			if i < 0 {
				break
			}
			g := waiting[i]
			waiting = append(waiting[:i:i], waiting[i+1:]...)
			running++
			r.mem.used += g.mb
			go func() {
				again, err := r.process(ctx, g)
				if err != nil {
					r.mu.Lock()
					if r.broken == nil && ctx.Err() == nil {
						r.broken = err
					}
					r.mu.Unlock()
					stop()
				}
				done <- ended{g, again}
			}()
		}
		if running == 0 {
			break
		}
		e := <-done
		waiting = append(e.again, waiting...)
		r.mem.used -= e.was.mb
		running--
	}
	if r.broken != nil {
		return r.broken
	}
	return ctx.Err()
}

// one process. What it didn't get to because a test took it down comes back
func (r *runner) process(ctx context.Context, g *group) (again []*group, err error) {
	dir, err := os.MkdirTemp(out(""), "run")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	log := filepath.Join(dir, "testlog")
	budget := r.o.Timeout
	if g.more {
		budget *= 5
	}
	args := []string{"-test.v=test2json", "-test.paniconexit0", "-test.testlogfile=" + log, "-test.timeout=" + budget.String(), "-test.run=^(" + strings.Join(g.tests, "|") + ")$"}
	//Go's own timeout says where it hangs; this one is for a process that can't even do that
	limit, cancel := context.WithTimeout(ctx, budget+time.Minute)
	defer cancel()
	c := job.New(limit, r.exe.Path, args...)
	c.Dir, c.Env, c.Normal = repo.Path("Sim"), env(), r.o.Now || g.more
	if len(g.tests) > 1 || g.ms < 1000 {
		c.Env = append(c.Env, "GOMAXPROCS="+strconv.Itoa(min(4, runtime.NumCPU())))
	}
	if r.o.Fresh {
		c.Env = append(c.Env, "BB_FRESH=1") //the log replays unpack the logs again too
	}
	var mine []*Result
	var late *Result
	p := &parser{seen: map[string]bool{}, real: func(s string) string { return r.exe.Real(repo.Path("go"), s) }, done: func(t *Result) {
		if t.late {
			late = t
			return
		}
		mine = append(mine, t)
		r.add(t)
	}}
	c.Stdout, c.Stderr = p, p
	r.mu.Lock()
	usual := 0.0
	for _, t := range g.tests {
		usual += r.known[javaName(t)].ms
	}
	r.mu.Unlock()
	idle, all := job.Load()
	start := time.Now()
	if err := c.Start(); err != nil {
		return nil, fmt.Errorf("the test program can't start: %w", err)
	}
	werr := c.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	took := time.Since(start)
	between := p.running == "" //no test was running when it ended
	switch {
	case limit.Err() != nil:
		p.end(fmt.Sprintf("TIMEOUT, ended after %s", took.Round(time.Second)))
	case werr != nil:
		p.end(fmt.Sprintf("CRASH (%v)", werr))
	default:
		p.end("the process ended in the middle of it")
	}
	if late != nil {
		idle2, all2 := job.Load()
		full := all2 > all && float64(idle2-idle) < 0.1*float64(all2-all)
		if !g.more && starved(c.ProcessState.UserTime()+c.ProcessState.SystemTime(), took, time.Duration(usual*1e6), full) {
			again = append(again, &group{tests: []string{late.test}, ms: g.ms, mb: g.mb, more: true})
		} else {
			mine = append(mine, late)
			r.add(late)
		}
	}

	var left []string
	for _, t := range g.tests {
		if !p.seen[t] {
			left = append(left, t)
		}
	}
	bad := false
	for _, t := range mine {
		bad = bad || t.Bad()
	}
	switch {
	case len(left) == len(g.tests):
		return nil, fmt.Errorf("the test program ran none of %s in %s (%v):\n%s", strings.Join(g.tests, " "), took.Round(time.Millisecond), werr, clip(unmark.Replace(p.loose.String()), 30))
	case werr != nil && late == nil && between && (!bad || job.ExitCode(werr) != 1):
		//every test got to its end and still a bad exit (1 = one failed): @AfterClass, or something left running. A known failure must not hide it
		t := *mine[len(mine)-1]
		t.Status, t.Output = Fail, unmark.Replace(p.loose.String())
		t.Message = fmt.Sprintf("%s, but its process ended badly (%v): %s", either(bad, "failed", "passed"), werr, clip(strings.TrimSpace(t.Output), 8))
		r.add(&t)
		bad = true
	}
	if len(left) > 0 {
		again = append(again, &group{tests: left, ms: g.ms, mb: g.mb, more: g.more})
	}
	r.mu.Lock()
	//processor time says more than the clock of a busy PC. Tests that shared a process share it by their clocks
	used, clock := ms(c.ProcessState.UserTime()+c.ProcessState.SystemTime()), 0.0
	for _, t := range mine {
		clock += t.Ms
	}
	for _, t := range mine {
		if t == late {
			continue //what it takes isn't known from that
		}
		x := cost{t.Ms, max(c.Peak, 10)}
		if len(g.tests) == 1 {
			x.ms = used
		} else if used < clock {
			x.ms *= used / clock
		}
		r.known[t.Name] = x
	}
	r.mu.Unlock()
	if !bad && len(again) == 0 {
		if rec := newRecord(filepath.Base(r.exe.Path), g.tests, mine, log, start); rec != nil {
			r.mu.Lock()
			r.records = append(r.records, rec)
			r.mu.Unlock()
		}
	}
	return again, nil
}

// Waiting for a processor isn't hanging: such a test gets once more, with more time and at normal priority. usual is the processor time it
// took when it got to its end, 0 if it never did. full: no processor was free all that time, so having got next to nothing says nothing
func starved(used, took, usual time.Duration, full bool) bool {
	return (full || used > took/50) && (used < took*3/4 || used < 2*usual)
}

func either(yes bool, a, b string) string {
	if yes {
		return a
	}
	return b
}

func clip(s string, n int) string {
	l := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(l) > n {
		l = append(l[:n:n], fmt.Sprintf("... %d more lines", len(l)-n))
	}
	return strings.Join(l, "\n")
}
