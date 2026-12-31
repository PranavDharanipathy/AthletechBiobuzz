// Package own runs bb's own Go tests (go/jrt, go/translate, go/internal, go/cmd) when something in there isn't what it was when they last passed.
package own

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"biobuzz/internal/cycle/build"
	"biobuzz/internal/cycle/job"
	"biobuzz/internal/repo"
)

// of go/. Not gen: a robot edit would run them
var folders = []string{"jrt", "translate", "internal", "cmd", "sim"}

// Passed is copied into a copy of the repo (bb swarm race), or an untouched bb would be tested again there
const Passed = "go/.bb/own.passed"

type Report struct {
	Ran      bool
	Packages int
	Same     int // others, that nothing they're made of changed for
	Skipped  int // tests
	Failed   []string
	When     string // of the pass that still counts
	// another bb is running them right now
	Elsewhere bool
	// stopped before the end; what passed until then is remembered
	Unfinished bool

	good, bad []string // packages
	late      []string // out of time
}

// for people: no test reads them
func doc(p string) bool { return strings.HasSuffix(p, ".md") && !strings.Contains(p, "/testdata/") }

func slash(p string) string { return filepath.ToSlash(p) }

func out(name string) string { return repo.Path("go/.bb", name) }

func look() *build.Stamp {
	dirs := map[string]build.Kind{}
	for _, f := range folders {
		for _, d := range build.Folders(repo.Path("go", f)) {
			dirs[d] = build.All
		}
	}
	return build.Take(dirs, []string{repo.Path("go/go.mod"), build.GoVersion()})
}

// the same for the same files, whatever folder the repo is in
func content(s *build.Stamp) string {
	rel := func(p string) string {
		if p == slash(build.GoVersion()) {
			return "Go"
		}
		return strings.TrimPrefix(p, repo.Root()+"/")
	}
	var l []string
	for _, d := range slices.Sorted(maps.Keys(s.Dirs)) {
		l = append(l, rel(d[2:])+"\n"+s.Dirs[d])
	}
	for _, f := range slices.Sorted(maps.Keys(s.Files)) {
		if doc(f) {
			continue
		}
		l = append(l, rel(f)+"\n"+s.Files[f].Hash)
	}
	return build.HashBytes([]byte(strings.Join(l, "\n")))
}

type memory struct {
	All      string            `json:"all"`      // content of everything when every package had passed
	When     string            `json:"when"`     //
	Packages map[string]string `json:"packages"` // what each one passed with
}

func recall() memory {
	m := memory{}
	if b, err := os.ReadFile(repo.Path(Passed)); err != nil || json.Unmarshal(b, &m) != nil {
		m = memory{}
	}
	if m.Packages == nil {
		m.Packages = map[string]string{}
	}
	return m
}

func (m memory) save(s *build.Stamp) error {
	b, err := json.MarshalIndent(m, "", " ")
	if err == nil {
		err = build.WriteFile(repo.Path(Passed), append(b, '\n'))
	}
	if err == nil && m.All != "" {
		s.Exe = m.All
		err = build.WriteFile(out("own.stamp"), s.Bytes())
	}
	return err
}

// nil: nothing changed since they passed. Sizes and times first, so it costs a robot edit nothing
func (m memory) changed() *build.Stamp {
	if m.All == "" {
		return look()
	}
	if b, err := os.ReadFile(out("own.stamp")); err == nil {
		if s, err := build.ParseStamp(b); err == nil && s.Exe == m.All && s.Of(repo.Path("go/go.mod")) {
			what, again := s.Changed()
			if again {
				build.WriteFile(out("own.stamp"), s.Bytes())
			}
			if what == "" {
				return nil
			}
		}
	}
	s := look()
	if content(s) == m.All {
		s.Exe = m.All
		build.WriteFile(out("own.stamp"), s.Bytes())
		return nil
	}
	return s
}

// what this process saw last, passed or not: when somebody saves other files meanwhile a cycle looks again, and this needn't
var last struct {
	of  string
	was *Report
}

// now: at normal priority
func Run(ctx context.Context, fresh, now bool) (*Report, error) {
	if m := recall(); !fresh && m.changed() == nil {
		return &Report{When: m.When}, nil
	}
	//they can take minutes, and nobody should wait for what another bb is finding out already
	short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	unlock, err := build.Lock(short, out("selftest.lock"))
	if err != nil {
		if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
			return &Report{Elsewhere: true}, nil
		}
		return nil, err
	}
	defer unlock()
	m := recall() //somebody else's bb may just have run them
	before := m.changed()
	if before == nil && !fresh {
		return &Report{When: m.When}, nil
	}
	if before == nil {
		before = look()
	}
	h, all := content(before), keys(before)
	if last.of == h && !fresh {
		return last.was, nil
	}
	var todo []string
	for p, k := range all {
		if fresh || m.Packages[p] != k {
			todo = append(todo, p)
		}
	}
	slices.Sort(todo)
	//only what they passed with, not what somebody saved meanwhile
	remember := func(good []string, then map[string]string) {
		for _, p := range good {
			if then[p] == all[p] {
				m.Packages[p] = all[p]
			}
		}
	}
	r := &Report{}
	if len(todo) > 0 {
		m.All = ""
		each := func(good []string) {
			s := look()
			remember(good, keys(s))
			m.save(s)
		}
		if r, err = twice(todo, now, func(l []string, now bool) (*Report, error) { return test(ctx, l, now, each) }); err != nil {
			return nil, err
		}
	}
	r.Ran, r.Same = true, len(all)-len(todo)
	after := look()
	then := all
	if content(after) != h {
		then = keys(after)
	} else if !r.Unfinished {
		last.of, last.was = h, r
	}
	remember(r.good, then)
	for _, p := range r.bad { //with -fresh it may have passed with the same files before
		delete(m.Packages, p)
	}
	maps.DeleteFunc(m.Packages, func(p, _ string) bool { return all[p] == "" })
	m.All, m.When = "", time.Now().Format("2006-01-02 15:04")
	if maps.Equal(m.Packages, then) {
		m.All = content(after)
	}
	return r, m.save(after)
}

// a package at once links a program and may start others
func atOnce() int { return max(2, min(8, job.FreeMB()/600)) }

// Out of time says little on a PC that others keep busy: those get a second try at normal priority, and only that one counts
func twice(packages []string, now bool, run func(packages []string, now bool) (*Report, error)) (*Report, error) {
	r, err := run(packages, now)
	if err != nil || now || r.Unfinished || len(r.late) == 0 {
		return r, err
	}
	again, err := run(r.late, true)
	if err != nil {
		return nil, err
	}
	old := slices.DeleteFunc(r.Failed, func(f string) bool {
		return slices.Contains(r.late, "./"+strings.FieldsFunc(f, func(c rune) bool { return c == ' ' || c == '\n' })[0])
	})
	again.Failed = append(old, again.Failed...)
	again.good = append(r.good, again.good...)
	again.bad = append(slices.DeleteFunc(r.bad, func(p string) bool { return slices.Contains(r.late, p) }), again.bad...)
	again.Packages += r.Packages - len(r.late)
	again.Skipped += r.Skipped
	return again, nil
}

// go test's output, looked through as it comes: a run that is stopped the hard way still counts as far as it got
type stream struct {
	text   bytes.Buffer
	seen   int
	at     time.Time
	passed func([]string)
}

func (s *stream) Write(b []byte) (int, error) {
	s.text.Write(b)
	end := bytes.LastIndexByte(s.text.Bytes(), '\n') + 1
	if end > s.seen && time.Since(s.at) >= every {
		if r := read(string(s.text.Bytes()[s.seen:end])); len(r.good) > 0 {
			s.passed(r.good)
		}
		s.seen, s.at = end, time.Now()
	}
	return len(b), nil
}

var every = 5 * time.Second

func test(ctx context.Context, packages []string, now bool, passed func([]string)) (*Report, error) {
	if err := build.CompilerThere(); err != nil {
		return nil, err
	}
	//-count=1: without go test's cache (graph.go). 20m: on a PC that others keep busy these wait their turn
	args := []string{"test", "-json", "-count=1", "-timeout=20m", "-p=" + strconv.Itoa(atOnce())}
	c := build.Go(ctx, repo.Path("go"), append(args, packages...)...)
	c.Normal = now
	//they look for the repo themselves, and what this bb was told isn't for them
	c.Env = slices.DeleteFunc(c.Env, func(kv string) bool { return strings.HasPrefix(kv, "BB_") || strings.HasPrefix(kv, "JRT_") })
	out, errs := &stream{passed: passed}, &bytes.Buffer{}
	c.Stdout, c.Stderr = out, errs
	err := c.Run()
	r := read(out.text.String())
	r.Unfinished = ctx.Err() != nil
	switch {
	case r.Unfinished:
	case err != nil && len(r.Failed) == 0:
		return nil, fmt.Errorf("go test: %w\n%s", err, tail(errs.String(), 15))
	case err == nil && r.Packages != len(packages):
		return nil, fmt.Errorf("go test spoke of %d packages, not of the %d it was asked for", r.Packages, len(packages))
	}
	return r, nil
}

type event struct{ Action, Package, ImportPath, Test, Output, FailedBuild string }

func read(text string) *Report {
	r := &Report{}
	said, broken := map[string]*strings.Builder{}, map[string]bool{}
	at := func(k string) *strings.Builder {
		if said[k] == nil {
			said[k] = &strings.Builder{}
		}
		return said[k]
	}
	short := func(p string) string { return strings.TrimPrefix(p, "biobuzz/") }
	for l := range strings.Lines(text) {
		var e event
		if json.Unmarshal([]byte(l), &e) != nil {
			continue
		}
		k := e.Package + " " + e.Test
		switch e.Action {
		case "output":
			at(k).WriteString(e.Output)
			if p := "./" + short(e.Package); strings.HasPrefix(e.Output, "panic: test timed out after") && !slices.Contains(r.late, p) {
				r.late = append(r.late, p)
			}
		case "build-output":
			at(e.ImportPath).WriteString(e.Output)
		case "skip":
			if e.Test != "" {
				r.Skipped++
			} else {
				r.Packages++
			}
		case "pass":
			if e.Test == "" {
				r.Packages++
				r.good = append(r.good, "./"+short(e.Package))
			}
		case "fail":
			if e.Test != "" {
				//a parent only repeats its subtests
				if !broken[k] {
					r.Failed = append(r.Failed, short(e.Package)+" "+e.Test+"\n"+tail(plain(said[k]), 12))
				}
				for t := e.Test; t != "."; t = path.Dir(t) {
					broken[e.Package+" "+t] = true
				}
				broken[e.Package] = true
				continue
			}
			r.Packages++
			r.bad = append(r.bad, "./"+short(e.Package))
			if !broken[e.Package] {
				why := plain(said[k])
				if e.FailedBuild != "" {
					why = plain(said[e.FailedBuild])
				}
				r.Failed = append(r.Failed, short(e.Package)+"\n"+tail(why, 12))
			}
		}
	}
	return r
}

// without the lines that go test adds around a test
func plain(b *strings.Builder) string {
	if b == nil {
		return ""
	}
	var l []string
	for s := range strings.SplitSeq(strings.ReplaceAll(b.String(), "\r\n", "\n"), "\n") {
		if strings.TrimSpace(s) != "" && !strings.HasPrefix(s, "=== ") && s != "FAIL" {
			l = append(l, s)
		}
	}
	return strings.Join(l, "\n")
}

func tail(s string, n int) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	if len(l) > n {
		l = append([]string{fmt.Sprintf("... %d lines before", len(l)-n)}, l[len(l)-n:]...)
	}
	return strings.Join(l, "\n")
}
