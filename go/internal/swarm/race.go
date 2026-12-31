package swarm

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const current0 = "now"

type runner struct {
	Name    string            `json:"name"`
	From    string            `json:"from"`
	Files   map[string]string `json:"files"` // repo path -> hash
	Passed  bool              `json:"passed"`
	Why     string            `json:"why,omitempty"`
	Seconds float64           `json:"seconds"`
	Score   float64           `json:"score"`
	Scored  bool              `json:"scored"`
	Unit    string            `json:"unit,omitempty"`
	Log     string            `json:"log"`
	Noise   float64           `json:"noise,omitempty"` // how far a benchmark's two best rounds are apart
	lines   int
	bytes   map[string][]byte
	low     bool
	tail    string
	cwd     string
	env     []string
	rounds  map[string][]float64
}

type raceResult struct {
	N      int               `json:"n"`
	At     int64             `json:"at"`
	Files  []string          `json:"files"`
	Base   map[string]string `json:"base"`
	Score  string            `json:"score"`
	Checks []string          `json:"checks,omitempty"`
	Mode   string            `json:"mode"`
	Low    bool              `json:"low"`
	Winner string            `json:"winner"`
	Note   string            `json:"note,omitempty"`
	Runs   []*runner         `json:"runs"`
}

type raceOpts struct {
	job, by, score, mode, best string
	files, entries, with       []string
	checks                     []string
	jobs                       int
	timeout                    time.Duration
	noNow, keep                bool
}

func (t *terminal) race(f *flags) error {
	if err := f.want(2, -1, `race <job> <file>... --entries dir1,dir2 --score "cmd"`); err != nil {
		return err
	}
	o := raceOpts{job: f.pos[0], by: f.get("by"), score: f.get("score"), checks: f.val["check"], entries: f.list("entries"), with: f.list("with"), mode: f.get("mode"), best: f.get("best"),
		noNow: f.on("no-now"), keep: f.on("keep"), jobs: 3, timeout: 10 * time.Minute}
	if err := checkJob(o.job); err != nil {
		return err
	}
	if f.on("take") {
		if _, err := f.by(); err != nil {
			return err
		}
	}
	if o.score == "" || len(o.entries) == 0 {
		return usageError{`a race needs --entries dir1,dir2 and --score "command"`}
	}
	if o.best != "" && o.best != "low" && o.best != "high" {
		return usageError{"--best is low or high"}
	}
	if o.mode != "" && o.mode != "overlay" && o.mode != "copy" {
		return usageError{"--mode is overlay or copy"}
	}
	if s := f.get("jobs"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 64 {
			return usageError{"--jobs is a number from 1 to 64"}
		}
		o.jobs = n
	}
	if s := f.get("timeout"); s != "" {
		n, err := strconv.ParseFloat(s, 64)
		if err != nil || !(n > 0 && n < 86400) {
			return usageError{"--timeout is in seconds"}
		}
		o.timeout = time.Duration(n * float64(time.Second))
	}
	var err error
	if o.files, err = filePaths(f.pos[1:]); err != nil {
		return err
	}
	r, err := runRace(o)
	if err != nil {
		return err
	}
	t.printRace(r)
	if r.Winner == "" {
		return errors.New("")
	}
	if !f.on("take") {
		if r.Winner != current0 {
			t.say("bb swarm take %s --by <name> --race %d   copies %s in", o.job, r.N, r.Winner)
		}
		return nil
	}
	return t.takeFrom(o.job, r, "", o.by)
}

func (t *terminal) take(f *flags) error {
	if err := f.want(1, 2, "take <job> [entry] --by <name> [--race N]"); err != nil {
		return err
	}
	by, err := f.by()
	if err != nil {
		return err
	}
	job := f.pos[0]
	if err := checkJob(job); err != nil {
		return err
	}
	n := 0
	if s := f.get("race"); s != "" {
		if n, err = strconv.Atoi(s); err != nil || n < 1 {
			return usageError{"--race is the number of a race"}
		}
	} else {
		ds, _ := os.ReadDir(jobDir(job, "race"))
		for _, d := range ds {
			if k, err := strconv.Atoi(d.Name()); err == nil && fileThere(jobDir(job, "race", d.Name(), "result.json")) {
				n = max(n, k)
			}
		}
	}
	r := &raceResult{}
	there, err := readState(jobDir(job, "race", fmt.Sprint(n), "result.json"), r)
	if err != nil {
		return err
	}
	if !there {
		return refuse("job %s has no such finished race", job)
	}
	name := ""
	if len(f.pos) > 1 {
		name = f.pos[1]
	}
	return t.takeFrom(job, r, name, by)
}

func isTest(rel string) bool {
	low := "/" + strings.ToLower(rel)
	return strings.HasSuffix(low, "_test.go") || strings.Contains(low, "/src/test/") || strings.Contains(low, "/simtest/") || strings.Contains(low, "/testdata/")
}

func (o *raceOpts) load() (map[string][]byte, []*runner, error) {
	now := map[string][]byte{}
	bases := map[string]int{}
	for _, rel := range o.files {
		if isTest(rel) {
			return nil, nil, refuse("%s is a test: versions of code race against the tests, tests don't race", rel)
		}
		b, there, err := readFile(absPath(rel))
		if err != nil {
			return nil, nil, err
		}
		if there {
			now[rel] = b
		}
		bases[path.Base(rel)]++
	}
	var rs []*runner
	used := map[string]bool{current0: true}
	for _, e := range o.entries {
		at := fromHere(filepath.FromSlash(e))
		if _, err := os.Stat(at); err != nil && !filepath.IsAbs(filepath.FromSlash(e)) {
			at = absPath(e)
		}
		st, err := os.Stat(at)
		if err != nil {
			return nil, nil, fmt.Errorf("entry %s: %w", e, err)
		}
		r := &runner{Name: clean(filepath.Base(at)), From: filepath.ToSlash(at), bytes: map[string][]byte{}, Files: map[string]string{}}
		for k, base := 2, r.Name; used[strings.ToLower(r.Name)]; k++ {
			r.Name = fmt.Sprintf("%s-%d", base, k)
		}
		used[strings.ToLower(r.Name)] = true
		if !st.IsDir() {
			if len(o.files) != 1 {
				return nil, nil, refuse("entry %s is one file, the race is over %d; give a folder", e, len(o.files))
			}
			b, _, err := readFile(at)
			if err != nil {
				return nil, nil, err
			}
			r.bytes[o.files[0]] = b
		} else {
			for _, rel := range o.files {
				tries := []string{filepath.Join(at, filepath.FromSlash(rel))}
				if bases[path.Base(rel)] == 1 {
					tries = append(tries, filepath.Join(at, path.Base(rel)))
				}
				for _, p := range tries {
					b, there, err := readFile(p)
					if err != nil {
						return nil, nil, err
					}
					if there {
						r.bytes[rel] = b
						break
					}
				}
			}
			if len(r.bytes) == 0 {
				return nil, nil, refuse("entry %s has none of %s (at its repo path or by its name)", e, strings.Join(o.files, ", "))
			}
		}
		rs = append(rs, r)
	}
	if !o.noNow && len(now) == len(o.files) {
		rs = append(rs, &runner{Name: current0, From: "the repo", bytes: now, Files: map[string]string{}})
	}
	for _, r := range rs {
		for rel, b := range r.bytes {
			r.Files[rel] = hash(b)
			r.lines += strings.Count(string(b), "\n")
		}
	}
	return now, rs, nil
}

func clean(s string) string {
	s = regexp.MustCompile(`[^A-Za-z0-9._-]+`).ReplaceAllString(s, "-")
	if s = strings.TrimLeft(s, ".-"); s == "" || reserved.MatchString(s) {
		s = "entry"
	}
	return s[:min(len(s), 40)]
}

// folder of the go.mod all files share, "" when they don't
func goModule(files []string) string {
	mod := ""
	for i, rel := range files {
		if langOf(rel) != golang {
			return ""
		}
		d := path.Dir(rel)
		for d != "." && !fileThere(absPath(d+"/go.mod")) {
			d = path.Dir(d)
		}
		if !fileThere(absPath(d+"/go.mod")) || i > 0 && d != mod {
			return ""
		}
		mod = d
	}
	return mod
}

var (
	inQuotes = regexp.MustCompile(`'[^']*'|"[^"]*"`)
	cmdSplit = regexp.MustCompile(`&&|\|\||[;|\n]`)
	envWord  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=\S*[ \t]+`)
	filter   = regexp.MustCompile(`^(grep|tail|head|awk|sort|cat|wc)\b`)
)

// go commands see an overlay, anything else needs a real copy. go build of one package drops its program in the module
func overlayFits(cmds []string) bool {
	for _, c := range cmds {
		if strings.ContainsAny(c, "`>") || strings.Contains(c, "$(") {
			return false
		}
		for i, s := range cmdSplit.Split(inQuotes.ReplaceAllString(c, "x"), -1) {
			s = strings.TrimSpace(s)
			for envWord.MatchString(s) {
				s = envWord.ReplaceAllString(s, "")
			}
			w := strings.Fields(s)
			switch {
			case s == "" || i > 0 && filter.MatchString(s):
			case len(w) < 2 || w[0] != "go":
				return false
			case w[1] == "build":
				if !strings.Contains(s, " -o") && !strings.Contains(s, "...") {
					return false
				}
			case w[1] != "test" && w[1] != "vet" && w[1] != "run":
				return false
			}
		}
	}
	return true
}

func runRace(o raceOpts) (*raceResult, error) {
	base, rs, err := o.load()
	if err != nil {
		return nil, err
	}
	mod := goModule(o.files)
	cmds := append(append([]string(nil), o.checks...), o.score)
	if o.mode == "" {
		o.mode = "copy"
		if mod != "" && len(o.with) == 0 && overlayFits(cmds) {
			o.mode = "overlay"
		}
	}
	if o.mode == "overlay" && mod == "" {
		return nil, usageError{"--mode overlay is for Go files of one module"}
	}
	if mod == "" {
		mod = "."
	}
	if err := mkdir(jobDir(o.job, "race")); err != nil {
		return nil, err
	}
	res := &raceResult{At: now(), Files: o.files, Base: map[string]string{}, Score: o.score, Checks: o.checks, Mode: o.mode, Low: o.best == "low", Runs: rs}
	for _, rel := range o.files {
		res.Base[rel] = absent
		if b, there := base[rel]; there {
			res.Base[rel] = hash(b)
		}
	}
	for res.N = 1; ; res.N++ {
		if err := os.Mkdir(jobDir(o.job, "race", fmt.Sprint(res.N)), 0o755); err == nil {
			break
		} else if !os.IsExist(err) {
			return nil, err
		}
	}
	dir := jobDir(o.job, "race", fmt.Sprint(res.N))
	for _, r := range rs {
		for rel, b := range r.bytes {
			if err := writeBytes(filepath.Join(dir, r.Name, "files", filepath.FromSlash(rel)), b); err != nil {
				return nil, err
			}
		}
	}
	roots := map[*runner]string{}
	if o.mode == "copy" {
		var dsts []string
		for _, r := range rs {
			roots[r] = filepath.Join(dir, r.Name, "repo")
			dsts = append(dsts, roots[r])
		}
		if !o.keep {
			defer func() {
				for _, d := range dsts {
					os.RemoveAll(d)
				}
			}()
		}
		if err := copyRepo(copyList(o.files, o.with), dsts); err != nil {
			return nil, err
		}
		for _, r := range rs {
			for rel, b := range r.bytes {
				p := filepath.Join(roots[r], filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					return nil, err
				}
				if err := os.WriteFile(p, b, 0o644); err != nil {
					return nil, err
				}
			}
		}
	}
	n := min(o.jobs, len(rs))
	var next atomic.Int32
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= len(rs) {
					return
				}
				rs[i].race(&o, dir, roots[rs[i]], mod, cmds, n)
			}
		})
	}
	wg.Wait()
	// ns/op of runs that shared the PC says little: one at a time, taking turns, the best of each
	for range 2 {
		for _, r := range rs {
			if r.Passed && r.rounds != nil {
				r.again(&o, dir, len(cmds)-1)
			}
		}
	}
	res.rank(o.best)
	return res, writeState(filepath.Join(dir, "result.json"), res)
}

func (r *runner) race(o *raceOpts, dir, root, mod string, cmds []string, atOnce int) {
	mine := filepath.Join(dir, r.Name)
	r.Log = filepath.ToSlash(filepath.Join(mine, "log.txt"))
	fail := func(f string, a ...any) {
		r.Passed = false
		r.Why = fmt.Sprintf(f, a...)
	}
	log, err := os.Create(r.Log)
	if err != nil {
		fail("%v", err)
		return
	}
	defer log.Close()
	env := os.Environ()
	set := func(k, v string) { env = append(env, k+"="+v) }
	cwd := absPath(mod)
	if root == "" {
		over := map[string]map[string]string{"Replace": {}}
		for rel := range r.bytes {
			over["Replace"][absPath(rel)] = filepath.Join(mine, "files", filepath.FromSlash(rel))
		}
		b, err := json.Marshal(over)
		p := filepath.Join(mine, "overlay.json")
		if err == nil {
			err = os.WriteFile(p, b, 0o644)
		}
		if err != nil {
			fail("%v", err)
			return
		}
		fl := "-overlay=" + filepath.ToSlash(p)
		if strings.ContainsAny(fl, " \t") {
			fl = "'" + fl + "'"
		}
		set("GOFLAGS", strings.TrimSpace(os.Getenv("GOFLAGS")+" "+fl))
		set("BB_ROOT", filepath.ToSlash(absPath(".")))
	} else {
		cwd = filepath.Join(root, filepath.FromSlash(mod))
		set("BB_ROOT", filepath.ToSlash(root))
	}
	set("BB_CWD", filepath.ToSlash(cwd))
	set("BB_RACE_ENTRY", r.Name)
	// git in a copy must not find the real repo above it
	set("GIT_CEILING_DIRECTORIES", filepath.ToSlash(mine))
	if os.Getenv("GOMAXPROCS") == "" {
		set("GOMAXPROCS", fmt.Sprint(max(2, runtime.NumCPU()*3/4/atOnce)))
	}
	r.cwd, r.env = cwd, env
	begin := time.Now()
	defer func() { r.Seconds = time.Since(begin).Seconds() }()
	for i, cmd := range cmds {
		left := o.timeout - time.Since(begin)
		out, err := r.step(log, mine, cwd, env, cmd, i, left)
		what := "score"
		if i < len(o.checks) {
			what = "check " + firstLine(cmd)
		}
		if err != nil {
			r.tail = lastLines(out, 12)
			fail("%s: %v%s", what, err, firstError(out))
			return
		}
		if ranNothing(out) {
			fail("%s: go test ran no tests", what)
			return
		}
		if i == len(cmds)-1 {
			r.findScore(out)
			if r.Scored && (math.IsNaN(r.Score) || math.IsInf(r.Score, 0)) {
				r.Scored, r.Score = false, 0
				fail("the score isn't a number")
				return
			}
		}
	}
	r.Passed = true
}

func (r *runner) again(o *raceOpts, dir string, i int) {
	log, err := os.OpenFile(r.Log, os.O_RDWR, 0)
	if err != nil {
		return
	}
	defer log.Close()
	out, err := r.step(log, filepath.Join(dir, r.Name), r.cwd, r.env, o.score, i, o.timeout)
	if err != nil {
		r.Passed, r.Why, r.tail = false, fmt.Sprintf("score, run again: %v%s", err, firstError(out)), lastLines(out, 12)
		return
	}
	r.findScore(out)
}

func (r *runner) step(log *os.File, mine, cwd string, env []string, cmd string, i int, left time.Duration) (string, error) {
	fmt.Fprintf(log, "$ %s\n", cmd)
	script := filepath.Join(mine, fmt.Sprintf("step%d.sh", i+1))
	// a pipe or a list can't hide a failure
	text := "set -e\nif (set -o pipefail) 2>/dev/null; then set -o pipefail; fi\n" + lf(cmd) + "\n"
	if err := os.WriteFile(script, []byte(text), 0o644); err != nil {
		return "", err
	}
	from, err := log.Seek(0, 2)
	if err != nil {
		return "", err
	}
	c := exec.Command(shell(), filepath.ToSlash(script))
	c.Dir, c.Env, c.Stdout, c.Stderr = cwd, env, log, log
	t, err := startTree(c)
	if err != nil {
		return "", err
	}
	defer t.close()
	var late atomic.Bool
	timer := time.AfterFunc(max(left, 0), func() {
		late.Store(true)
		t.kill()
	})
	err = c.Wait()
	timer.Stop()
	b, e := os.ReadFile(r.Log)
	if e != nil {
		return "", e
	}
	out := lf(string(b[min(int(from), len(b)):]))
	log.Seek(0, 2)
	if !strings.HasSuffix(out, "\n") {
		fmt.Fprintln(log)
	}
	if late.Load() {
		return out, fmt.Errorf("still running at the time limit")
	}
	return out, err
}

var (
	scoreLine = regexp.MustCompile(`(?im)(?:^|\s)score[ \t]*[:=][ \t]*([-+]?(?:[0-9][0-9_]*\.?[0-9]*(?:e[-+]?[0-9]+)?|\.[0-9]+|nan|inf)\w*)`)
	benchLine = regexp.MustCompile(`(?m)^(Benchmark\S+)\s+\d+\s+([0-9.]+) ns/op`)
	okLine    = regexp.MustCompile(`(?m)^ok\s+\S+.*$`)
	ranLine   = regexp.MustCompile(`(?m)^(--- |=== RUN|Benchmark|FAIL)`)
	errorLine = regexp.MustCompile(`(?m)^.*(?:\.\w+:\d+(?::\d+)?: |--- FAIL|panic:|[Ee]rror).*$`)
)

func ranNothing(out string) bool {
	oks := okLine.FindAllString(out, -1)
	if len(oks) == 0 || ranLine.MatchString(out) {
		return false
	}
	for _, l := range oks {
		if !strings.Contains(l, "[no tests to run]") {
			return false
		}
	}
	return true
}

func (r *runner) findScore(out string) {
	if ms := scoreLine.FindAllStringSubmatch(out, -1); len(ms) > 0 {
		t := ms[len(ms)-1][1]
		num := regexp.MustCompile(`(?i)^[-+]?(?:nan|inf|[0-9_]*\.?[0-9]*(?:e[-+]?[0-9]+)?)`).FindString(t)
		v, err := strconv.ParseFloat(strings.ReplaceAll(num, "_", ""), 64)
		if err != nil {
			v = math.NaN()
		}
		r.Score, r.Scored = v, true
		return
	}
	each := map[string][]float64{}
	r.Score, r.Noise = 0, 0
	for _, m := range benchLine.FindAllStringSubmatch(out, -1) {
		if v, err := strconv.ParseFloat(m[2], 64); err == nil {
			each[m[1]] = append(each[m[1]], v)
		}
	}
	for n, vs := range each {
		sort.Float64s(vs)
		if r.rounds == nil {
			r.rounds = map[string][]float64{}
		}
		r.rounds[n] = append(r.rounds[n], vs[len(vs)/2])
	}
	for _, vs := range r.rounds {
		sort.Float64s(vs)
		r.Score += vs[0]
		if len(vs) > 1 {
			r.Noise = max(r.Noise, vs[1]/vs[0]-1)
		}
		r.Scored, r.low, r.Unit = true, true, " ns/op"
	}
}

func firstError(out string) string {
	l := strings.TrimSpace(errorLine.FindString(out))
	if l == "" {
		return ""
	}
	return ": " + l[:min(len(l), 160)]
}

func lastLines(s string, n int) string {
	ls := strings.Split(strings.TrimRight(s, "\n"), "\n")
	return strings.Join(ls[max(0, len(ls)-n):], "\n")
}

// passing ones first, best first
func (res *raceResult) rank(best string) {
	scored, low := false, best == "low"
	for _, r := range res.Runs {
		if r.Passed && r.Scored {
			scored = true
			low = low || best == "" && r.low
		}
	}
	res.Low = low
	for _, r := range res.Runs {
		if scored && r.Passed && !r.Scored {
			r.Passed, r.Why = false, "printed no score, the others did"
		}
	}
	sort.SliceStable(res.Runs, func(i, k int) bool {
		a, b := res.Runs[i], res.Runs[k]
		switch {
		case a.Passed != b.Passed:
			return a.Passed
		case !a.Passed:
			return false
		case scored && a.Score != b.Score:
			return (a.Score < b.Score) == low
		case scored && (a.Name == current0) != (b.Name == current0):
			return a.Name == current0 // as good isn't a reason to change it
		}
		return a.Seconds < b.Seconds
	})
	res.doubt(scored)
	if len(res.Runs) > 0 && res.Runs[0].Passed {
		res.Winner = res.Runs[0].Name
	}
}

// a time has to beat what's there by more than the times wobble
func (res *raceResult) doubt(scored bool) {
	at := slices.IndexFunc(res.Runs, func(r *runner) bool { return r.Name == current0 && r.Passed })
	if at < 1 {
		return
	}
	is := res.Runs[at]
	first := res.Runs[0]
	keep := func(why string) {
		res.Note = why
		copy(res.Runs[1:at+1], res.Runs[:at])
		res.Runs[0] = is
	}
	changed := false
	for rel, h := range first.Files {
		changed = changed || res.Base[rel] != h
	}
	switch {
	case !changed:
		keep(first.Name + " is the same code as what's there")
	case !scored:
		if gap := is.Seconds/max(first.Seconds, 1e-9) - 1; gap < 0.25 {
			keep(fmt.Sprintf("%s ran %.0f%% faster, which is noise; print `score: <number>`", first.Name, 100*gap))
		}
	case first.rounds != nil && is.rounds != nil:
		gap, noise := is.Score/first.Score-1, max(0.03, is.Noise, first.Noise)
		if gap <= noise {
			keep(fmt.Sprintf("%s is %.0f%% faster, but runs of the same code differ by up to %.0f%%: noise. Race again when the PC is quieter, or score work done instead of time", first.Name, 100*gap, 100*noise))
		}
	}
}

func (t *terminal) printRace(r *raceResult) {
	t.say("race %d: %s, %d versions, %s", r.N, strings.Join(r.Files, ", "), len(r.Runs), r.Mode)
	wide := 5
	for _, x := range r.Runs {
		wide = max(wide, len(x.Name))
	}
	scored := false
	for i, x := range r.Runs {
		place, what, score := "-", "FAIL", ""
		if x.Passed {
			place, what = fmt.Sprint(i+1), "pass"
		}
		if x.Scored {
			scored = scored || x.Passed
			score = strconv.FormatFloat(x.Score, 'g', 7, 64) + x.Unit
		}
		t.say("%2s  %-*s  %s  %14s  %7.1f s  %5d lines  %s", place, wide, x.Name, what, score, x.Seconds, x.lines, x.Why)
	}
	for _, x := range r.Runs {
		if x.tail != "" {
			t.say("\n%s, the end of %s:\n%s", x.Name, x.Log, x.tail)
		}
	}
	if r.Winner == "" {
		t.say("\nnobody passed, nobody wins")
		return
	}
	how := "highest score"
	if r.Low {
		how = "lowest score"
	}
	if !scored {
		how = "no score printed, so the fastest run"
		if len(r.Runs) > 1 && r.Runs[1].Passed && r.Runs[1].Seconds < r.Runs[0].Seconds*1.25 {
			how += "; too close to mean anything, print `score: <number>`"
		}
	}
	if len(r.Runs) > 1 && r.Runs[1].Passed && r.Runs[0].rounds != nil {
		a, b := r.Runs[0], r.Runs[1]
		if gap := b.Score/a.Score - 1; r.Note == "" && gap < max(0.03, a.Noise, b.Noise) {
			how += fmt.Sprintf("; %s is %.1f%% off, that's a tie", b.Name, 100*gap)
		}
	}
	if r.Note != "" {
		how += "; " + r.Note
	}
	if r.Winner == current0 {
		t.say("\nnothing beats what's in the repo now (%s)", how)
		return
	}
	t.say("\nwinner: %s (%s)", r.Winner, how)
}

func (t *terminal) takeFrom(job string, r *raceResult, name, by string) error {
	if name == "" {
		name = r.Winner
	}
	if name == "" {
		return refuse("nobody passed race %d", r.N)
	}
	if name == current0 {
		return refuse("race %d: nothing beats what's in the repo now, nothing was taken", r.N)
	}
	var w *runner
	for _, x := range r.Runs {
		if strings.EqualFold(x.Name, name) {
			w = x
		}
	}
	if w == nil {
		return refuse("race %d has no entry %s", r.N, name)
	}
	if !w.Passed {
		return refuse("%s failed race %d (%s); it can't be taken", w.Name, r.N, w.Why)
	}
	put := func(rel string, dry bool) (*current, []hunk, error) {
		b, there, err := readFile(jobDir(job, "race", fmt.Sprint(r.N), w.Name, "files", filepath.FromSlash(rel)))
		if err == nil && (!there || hash(b) != w.Files[rel]) {
			err = fmt.Errorf("the saved copy of %s's %s is gone or changed", w.Name, rel)
		}
		if err != nil {
			return nil, nil, err
		}
		c, _, hs, err := commit(rel, commitOpts{by: by, job: job, kind: "race", whole: true, dry: dry}, func(c *current) (change, error) {
			is := absent
			if c.there {
				is = hash(c.b)
			}
			if is != r.Base[rel] && is != w.Files[rel] {
				return change{}, refuse("%s changed since race %d%s; race again", rel, r.N, whoLeft(rel, is, ""))
			}
			return change{b: b}, nil
		})
		return c, hs, err
	}
	var rels []string
	for _, rel := range r.Files {
		if w.Files[rel] != "" {
			rels = append(rels, rel)
		}
	}
	// see that all of them can go in before the first does
	for _, rel := range rels {
		if _, _, err := put(rel, true); err != nil {
			return err
		}
	}
	for i, rel := range rels {
		if _, _, err := put(rel, false); err != nil {
			if i > 0 {
				err = fmt.Errorf("%w\nALREADY IN: %s", err, strings.Join(rels[:i], ", "))
			}
			return err
		}
		t.say("%s: %s's version is in", rel, w.Name)
	}
	return nil
}
