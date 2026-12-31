package evolve

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"biobuzz/internal/repo"
)

type run struct {
	o     options
	args  []string
	dir   string
	log   io.Writer
	began time.Time
	fake  bool

	pool  *Pool
	lab   *Lab
	java  *javaCode
	has   reply
	ruler map[string]string
	base  Set
	asked Set
	notes []string
	ranks []Rank

	params []Param
}

func (r *run) say(format string, args ...any) { fmt.Fprintf(r.log, format+"\n", args...) }

func (r *run) note(format string, args ...any) {
	if n := fmt.Sprintf(format, args...); !slices.Contains(r.notes, n) {
		r.notes = append(r.notes, n)
	}
}

func (r *run) close() {
	r.pool.Close()
	r.lab.Cache.Close()
}

// Class.NAME, also of Class.NAME.part and Class.NAME[0]
func (r *run) decl(name string) *decl {
	if r.java == nil {
		return nil
	}
	return r.java.find(name)
}

var plainName = regexp.MustCompile(`^\w+\.\w+`)

func (j *javaCode) find(name string) *decl {
	return j.byKey[plainName.FindString(name)]
}

func open(ctx context.Context, o options, log io.Writer) (*run, error) {
	r := &run{o: o, log: log, began: time.Now(), fake: strings.HasPrefix(o.score, "fake-")}
	r.pool = NewPool(o.jobs)
	r.pool.Timeout, r.pool.Fresh = o.wait, o.fresh
	cache := "cache"
	if o.fresh {
		cache = "cache-fresh"
	}
	r.lab = &Lab{Eval: r.pool, Cache: NewCache(filepath.Join(home(), cache)), Log: log}
	var bin *Binary
	var err error
	if r.fake {
		bin, err = selfBinary()
	} else {
		bin, err = r.build(ctx)
	}
	if err != nil {
		return nil, err
	}
	r.lab.Base = Candidate{Name: "as it is", Bin: bin}
	if r.has, err = r.pool.Describe(ctx, bin); err != nil {
		return nil, err
	}
	if o.score == "" {
		return r, nil
	}
	if err := r.score(); err != nil {
		r.close()
		return nil, err
	}
	return r, nil
}

func (r *run) build(ctx context.Context) (*Binary, error) {
	java, err := readJava(repo.Path(where.team))
	if err != nil {
		return nil, err
	}
	r.java = java
	began := time.Now()
	if Regenerate != nil {
		if err := Regenerate(ctx); err != nil {
			return nil, err
		}
	}
	bin, err := buildSims(ctx, "the code as it is", nil, java)
	if err == nil {
		r.say("ready in %.1f s", time.Since(began).Seconds())
	}
	return bin, err
}

func (r *run) score() error {
	var names []string
	for _, i := range r.has.Scorers {
		names = append(names, i.Name)
		if i.Name == r.o.score {
			r.lab.Scorer = i
		}
	}
	info := &r.lab.Scorer
	if info.Name == "" {
		return fmt.Errorf("no scorer %q (there are: %s)", r.o.score, strings.Join(names, ", "))
	}
	r.lab.Worlds = info.Worlds
	if r.o.worlds != nil {
		r.lab.Worlds = nil
		for _, w := range r.o.worlds {
			if !slices.Contains(info.Worlds, w) {
				return fmt.Errorf("%s has no world %q (it has: %s)", info.Name, w, strings.Join(info.Worlds, ", "))
			}
			if !slices.Contains(r.lab.Worlds, w) {
				r.lab.Worlds = append(r.lab.Worlds, w)
			}
		}
		if len(r.lab.Worlds) < len(info.Worlds) {
			r.note("only %d of %d worlds were tried (%s): \"better\" says nothing about the others", len(r.lab.Worlds), len(info.Worlds), strings.Join(r.lab.Worlds, ", "))
		}
	}
	ruler, err := judgeReads([]string{repo.Path("go/sim"), repo.Path("go/sim/simcode"), repo.Path(where.sims)}, info.Sim)
	if err != nil {
		return err
	}
	r.ruler = ruler
	for _, n := range info.Judge {
		r.ruler[n] = info.Name
	}
	for _, n := range info.Knobs {
		delete(r.ruler, n)
	}
	r.lab.Seeds = NewSeeds(r.o.seed, strings.Join(r.question(), "\n"), r.o.train, r.o.held)
	return nil
}

// what's asked, without what only changes how fast it's answered
func (r *run) question() []string {
	q := []string{r.o.command, r.o.score, r.o.base, r.o.algo, strings.Join(r.lab.Worlds, ",")}
	q = append(q, r.o.params...)
	q = append(q, r.o.sets...)
	for _, d := range r.o.dirs {
		q = append(q, filepath.Base(d))
	}
	return q
}

// the files of TeamCode the sims run, nil: not known, so every one counts
func (r *run) used() map[string]bool {
	b, err := os.ReadFile(repo.Path("go/translate/robot-files.txt"))
	if err != nil {
		return nil
	}
	used := map[string]bool{}
	for line := range strings.Lines(string(b)) {
		if f, ok := strings.CutPrefix(strings.TrimSpace(line), where.team+"/"); ok {
			used[f] = true
		}
	}
	for n := range r.has.Vars {
		if d := r.decl(n); d != nil {
			used[d.File] = true
		}
	}
	return used
}

func (r *run) expander() func(Set) (Set, error) {
	java := r.java
	if java == nil {
		java = &javaCode{}
	}
	x := &expander{java: java, vars: r.has.Vars, used: r.used()}
	return func(set Set) (Set, error) {
		full, err := x.expand(set)
		if err != nil {
			return nil, err
		}
		for i, s := range full {
			v, err := parseValue(r.has.Vars[s.Name].Kind, s.Value)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", s.Name, err)
			}
			full[i].Value = formatValue(v)
			by := ""
			if _, mine := set.Get(s.Name); !mine {
				by = " (it follows from what you change)"
			}
			if f := r.ruler[s.Name]; f != "" {
				return nil, fmt.Errorf("%s%s is also read by the sim's own robot or judge (%s): moving it moves the ruler, so the score would say nothing", s.Name, by, f)
			}
			if safety.MatchString(s.Name) && !r.o.allowSafety {
				return nil, fmt.Errorf("%s%s protects the hardware or says which way round it is. A sim can't judge that: change it by hand, or --allow-safety to look anyway", s.Name, by)
			}
		}
		return full, nil
	}
}

func (r *run) do(ctx context.Context) error {
	r.lab.say("%s: %s", r.lab.Scorer.Name, r.lab.Scorer.Help)
	r.lab.say("%d worlds (%s), %d training seeds, up to %d held out, %d processes", len(r.lab.Worlds), strings.Join(r.lab.Worlds, ", "), len(r.lab.Seeds.Train), len(r.lab.Seeds.Held), r.pool.Size)
	var finalists []Rank
	var err error
	switch r.o.command {
	case "sweep", "search":
		finalists, err = r.search(ctx)
	case "compare":
		finalists, err = r.compare(ctx)
	case "code":
		finalists, err = r.code(ctx)
	}
	if err != nil {
		return err
	}
	return r.finish(ctx, finalists)
}

func (r *run) space() (*Space, error) {
	expand := r.expander()
	asked, err := ParseSet(r.o.base)
	if err != nil {
		return nil, err
	}
	base, err := expand(asked)
	if err != nil {
		return nil, err
	}
	r.asked, r.base, r.lab.Base.Set = asked, base, base
	space := &Space{Expand: expand, Fixed: asked}
	for _, spec := range r.o.params {
		name, _, _ := strings.Cut(spec, "=")
		name = strings.TrimSpace(name)
		info, ok := r.has.Vars[name]
		if !ok {
			_, err := expand(Set{{Name: name}})
			return nil, err
		}
		if v, set := base.Get(name); set {
			info.Value = v
		}
		if slices.ContainsFunc(space.Params, func(p Param) bool { return p.Name == name }) {
			return nil, fmt.Errorf("%s is there twice", name)
		}
		p, err := ParseParam(spec, info.Kind, info.Value)
		if err != nil {
			return nil, err
		}
		space.Params = append(space.Params, p)
		//a wrong name, a ruler or a limit stops it here, not after an hour
		for _, u := range []float64{0, 1} {
			if _, err := expand(asked.With(name, p.At(u))); err != nil {
				return nil, err
			}
		}
		if known := r.lab.Scorer.Knobs; len(known) > 0 && !slices.ContainsFunc(known, func(k string) bool { return plainName.FindString(k) == plainName.FindString(name) }) {
			r.note("%s isn't in the list of what %s is known to depend on", name, r.lab.Scorer.Name)
		}
	}
	r.params = space.Params
	return space, nil
}

func (r *run) search(ctx context.Context) ([]Rank, error) {
	space, err := r.space()
	if err != nil {
		return nil, err
	}
	if r.o.command == "sweep" {
		grid, err := space.Grid(r.o.most)
		if err != nil {
			return nil, err
		}
		grid = slices.DeleteFunc(grid, func(c Candidate) bool { return c.Set.String() == r.base.String() })
		if len(grid) == 0 {
			return nil, errors.New("the sweep has nothing but the values there are now")
		}
		r.say("%d combinations", len(grid))
		if r.ranks, err = r.lab.Halve(ctx, grid); err != nil {
			return nil, err
		}
	} else {
		s := &search{lab: r.lab, space: space}
		total := r.o.evals
		if total == 0 {
			total = max(240, 60*len(space.Params))
		}
		from := space.now()
		if r.o.algo != "cma" {
			s.budget = total
			if r.o.algo == "both" {
				s.budget = total * 2 / 5
			}
			if err := s.coordinate(ctx, from); err != nil {
				return nil, err
			}
		}
		if r.o.algo != "coordinate" {
			s.budget = total
			if b := s.best(); len(b) > 0 && b[0].Score.J < 0 {
				from = b[0].At
			}
			if err := s.cma(ctx, from, r.o.seed); err != nil {
				return nil, err
			}
		}
		r.ranks = s.best()
	}
	var dead []string
	for n, moved := range r.lab.moves {
		if !moved {
			dead = append(dead, n)
		}
	}
	sort.Strings(dead)
	for _, n := range dead {
		r.note("%s changes nothing in this sim: moved alone, every number stayed the same to the last bit", n)
	}
	var out []Rank
	seen := map[string]bool{}
	for _, k := range r.ranks {
		if len(out) == r.o.final {
			break
		}
		if k.Score.Err != "" || k.Score.J >= 0 || k.Seeds != len(r.lab.Seeds.Train) {
			continue
		}
		if !r.o.noPrune {
			if k, err = r.lab.prune(ctx, space, k, r.lab.say); err != nil {
				return nil, err
			}
		}
		if s := k.Set.String(); !seen[s] {
			seen[s] = true
			out = append(out, k)
		}
	}
	return out, nil
}

func (r *run) compare(ctx context.Context) ([]Rank, error) {
	expand := r.expander()
	sets := r.o.sets
	if len(sets) == 1 {
		sets = append([]string{""}, sets...)
	}
	var asked, full []Set
	for _, text := range sets {
		if t := strings.TrimSpace(text); t == "now" {
			text = ""
		}
		a, err := ParseSet(text)
		if err != nil {
			return nil, err
		}
		f, err := expand(a)
		if err != nil {
			return nil, err
		}
		asked, full = append(asked, a), append(full, f)
	}
	r.asked, r.base, r.lab.Base.Set = asked[0], full[0], full[0]
	value := func(s Set, name string) string {
		if v, ok := s.Get(name); ok {
			return v
		}
		return r.has.Vars[name].Value
	}
	var cands []Candidate
	for i := range sets[1:] {
		c := Candidate{Name: sets[i+1], Set: full[i+1]}
		if c.Name == "" {
			c.Name = "(the code as it is)"
		}
		//what differs from the first set, what it leaves out going back to the code's value included
		for _, s := range append(append(Set(nil), asked[i+1]...), asked[0]...) {
			if v := value(full[i+1], s.Name); v != value(full[0], s.Name) {
				c.Change = c.Change.With(s.Name, v)
			}
		}
		if len(c.Change) == 0 {
			return nil, fmt.Errorf("--set %q is the same as the first one", sets[i+1])
		}
		cands = append(cands, c)
	}
	return r.train(ctx, cands, nil)
}

// named ones all go to the held-out seeds, however they do on the training ones
func (r *run) train(ctx context.Context, cands []Candidate, broken []error) ([]Rank, error) {
	out := make([]Rank, len(cands))
	var good []Candidate
	var at []int
	for i, c := range cands {
		out[i] = Rank{Candidate: c}
		if broken != nil && broken[i] != nil {
			out[i].Score = Score{Err: broken[i].Error()}
			continue
		}
		good, at = append(good, c), append(at, i)
	}
	if len(good) > 0 {
		scores, err := r.lab.Score(ctx, good, r.lab.Seeds.Train)
		if err != nil {
			return nil, err
		}
		for k, i := range at {
			out[i].Score, out[i].Seeds = scores[k], len(r.lab.Seeds.Train)
		}
	}
	r.ranks = out
	return out, nil
}

func (r *run) code(ctx context.Context) ([]Rank, error) {
	if r.fake {
		return nil, errors.New("the made-up robot has no Java")
	}
	built, err := buildVariants(ctx, filepath.Join(r.dir, "variants"), append([]string(nil), r.o.dirs...))
	if err != nil {
		return nil, err
	}
	var cands []Candidate
	var broken []error
	for _, v := range built {
		cands = append(cands, Candidate{Name: v.name, Bin: v.bin, Files: v.files})
		broken = append(broken, v.err)
		switch {
		case v.err != nil:
			r.say("  %s: %s", v.name, firstLine(v.err.Error()))
		case v.bin.ID == r.lab.Base.Bin.ID:
			broken[len(broken)-1] = errors.New("it builds to the same program: the sims don't run what it changes")
		default:
			r.say("  %s: built, %s", v.name, strings.Join(v.files, ", "))
		}
	}
	return r.train(ctx, cands, broken)
}

func (r *run) finish(ctx context.Context, finalists []Rank) error {
	lab := r.lab
	rep := &Report{Dir: r.dir, Command: quoted(r.args), Scorer: lab.Scorer.Name, Help: lab.Scorer.Help, Build: lab.Base.Bin.ID, Seed: r.o.seed, Seeds: lab.Seeds, Ranks: r.ranks, Params: r.params, Asked: r.asked, Now: r.base, Java: r.java, Vars: r.has.Vars, Workers: r.pool.Size, Picked: r.params != nil}
	if len(finalists) > 0 {
		lab.say("held-out seeds: %d change%s", len(finalists), plural(len(finalists)))
		var err error
		if rep.Verdicts, err = lab.Judge(ctx, finalists); err != nil {
			return err
		}
		rep.Used = lab.Used
		if rep.Checked, err = r.purity(ctx, rep.Verdicts); err != nil {
			return err
		}
		if err := r.tests(ctx, rep.Verdicts); err != nil {
			return err
		}
	}
	if r.pool.died > 0 {
		r.note("%d worker processes died or hung on the way; their jobs were run again", r.pool.died)
	}
	rep.Notes = r.notes
	rep.Earlier = earlier(lab.Scorer.Name, filepath.Base(r.dir))
	rep.Jobs, rep.Cached, rep.Busy, rep.Took = lab.Ran, lab.Cache.hits, lab.Busy, time.Since(r.began)
	if err := rep.Save(); err != nil {
		return err
	}
	lab.say("\n%s%s", rep.verdicts(), rep.run())
	lab.say("%s", filepath.ToSlash(filepath.Join(r.dir, "report.md")))
	lab.Cache.prune(12)
	pruneBinaries(8)
	return nil
}

func (r *run) purity(ctx context.Context, verdicts []Verdict) (int, error) {
	if r.o.fresh || r.lab.Used == 0 {
		return 0, nil
	}
	var cands []Candidate
	for _, v := range verdicts {
		if v.Worlds != nil {
			cands = append(cands, v.Candidate)
		}
	}
	n, err := r.lab.Purity(ctx, &Pool{Size: r.pool.Size, Timeout: r.pool.Timeout, Fresh: true}, cands, r.lab.Seeds.Held[:r.lab.Used])
	var impure notRepeatable
	if errors.As(err, &impure) {
		for _, c := range append(cands, r.lab.Base) {
			if c.Bin == nil {
				c.Bin = r.lab.Base.Bin
			}
			if e := r.lab.Cache.forget(c.Bin.ID); e != nil {
				return 0, errors.Join(err, e)
			}
		}
	}
	return n, err
}

// only what the sims call better has to pass the tests too
func (r *run) tests(ctx context.Context, verdicts []Verdict) error {
	if r.fake || r.o.noTests {
		return nil
	}
	//the workers aren't needed any more, their memory is
	r.pool.Close()
	test := runTests(r.o.jobs)
	var now *TestRun
	for i := range verdicts {
		v := &verdicts[i]
		if !v.Better {
			continue
		}
		if now == nil {
			r.lab.say("the tests, without and with the change")
			t, err := test(ctx, r.lab.Base.Bin, r.base)
			if err != nil {
				return err
			}
			now = &t
		}
		bin := v.Bin
		if bin == nil {
			bin = r.lab.Base.Bin
		}
		t, err := test(ctx, bin, v.Set)
		if err != nil {
			if ctx.Err() != nil {
				return err
			}
			v.out("its tests don't run: " + firstLine(err.Error()))
			continue
		}
		v.Tests = compareTests(*now, t)
		if len(v.Tests.Broke) > 0 {
			v.out(fmt.Sprintf("%d tests fail with it that don't without it", len(v.Tests.Broke)))
		}
	}
	return nil
}

func earlier(scorer, self string) int {
	n := 0
	for _, r := range runs() {
		if r == self {
			continue
		}
		b, err := os.ReadFile(filepath.Join(home(), r, "verdict.json"))
		if err != nil {
			continue
		}
		var v struct {
			Scorer   string            `json:"scorer"`
			Verdicts []json.RawMessage `json:"verdicts"`
		}
		if json.Unmarshal(b, &v) == nil && v.Scorer == scorer && len(v.Verdicts) > 0 {
			n++
		}
	}
	return n
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func quoted(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = a
		if a == "" || strings.ContainsAny(a, " ;\"") {
			out[i] = `"` + a + `"`
		}
	}
	return strings.Join(out, " ")
}
