// Package cycle is edit -> verdict: bb build, test, cycle, watch, apk.
package cycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"biobuzz/internal/cli"
	"biobuzz/internal/cycle/build"
	"biobuzz/internal/cycle/build/self"
	"biobuzz/internal/cycle/job"
	"biobuzz/internal/cycle/own"
	"biobuzz/internal/daemon"
	"biobuzz/internal/gotest"
	"biobuzz/internal/known"
	"biobuzz/internal/repo"
)

// commands of other packages that run in every cycle
var checks = []string{"check", "lint", "guard"}

type outcome struct {
	name   string
	ok     bool
	known  bool // not ok, but only as known-failures.txt says
	open   bool // nobody knows yet
	line   string
	detail []string
	took   time.Duration
}

const shown = 6

func took(d time.Duration) string { return fmt.Sprintf("%.2f s", d.Seconds()) }

func (o *outcome) print() {
	word := "ok"
	if !o.ok {
		word = "FAIL"
	}
	if o.known {
		word = "known"
	}
	fmt.Println(strings.TrimRight(fmt.Sprintf("  %-6s %-5s %7s  %s", o.name, word, took(o.took), o.line), " "))
	for _, d := range o.detail {
		fmt.Println("    " + strings.ReplaceAll(d, "\n", "\n    "))
	}
}

func clip(s string, n int) string {
	l := strings.Split(strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")), "\n")
	if len(l) > n {
		l = append(l[:n:n], fmt.Sprintf("... %d more lines", len(l)-n))
	}
	return strings.Join(l, "\n")
}

func some(l []string, more string) []string {
	if len(l) > shown {
		return append(l[:shown:shown], fmt.Sprintf("... %d more (%s)", len(l)-shown, more))
	}
	return l
}

func compile(ctx context.Context) *outcome {
	o := &outcome{name: "build"}
	c, err := daemon.Check(ctx)
	if err != nil {
		o.line, o.detail = "couldn't check TeamCode", []string{clip(err.Error(), 12)}
		return o
	}
	o.ok = len(c.Bad) == 0
	o.line = fmt.Sprintf("%d Java files (%s)", c.Files, c.Mode)
	if !o.ok {
		o.line = fmt.Sprintf("%d errors in %s", len(c.Bad), o.line)
		var l []string
		for _, p := range c.Bad {
			l = append(l, p.String())
		}
		o.detail = some(l, "bb build")
	}
	if c.Note != "" {
		o.detail = append(o.detail, "note: "+c.Note)
	}
	return o
}

// why the tests didn't get to run, in the words of whoever stopped them
func explain(err error, n int) string {
	var c *build.CompileError
	var p daemon.Problems
	switch {
	case errors.As(err, &c):
		return "the Go code doesn't compile:\n" + clip(c.Text, n)
	case errors.As(err, &p):
		return "the robot code doesn't translate:\n" + clip(p.Error(), n)
	}
	return clip(err.Error(), n)
}

func test(ctx context.Context, opt gotest.Options) *outcome {
	o := &outcome{name: "test"}
	r, err := gotest.Run(ctx, opt)
	if err != nil {
		o.line, o.detail = "not run", []string{explain(err, 12)}
		return o
	}
	o.ok, o.known = r.Green(), r.OnlyKnown()
	o.line = summary(r)
	l := slices.Clone(r.News)
	var old []string
	for _, t := range r.Tests {
		switch {
		case t.Known != "":
			old = append(old, clip(t.String(), 5))
		case t.Bad():
			l = append(l, clip(t.String(), 5))
		}
	}
	o.detail = append(some(l, "go/.bb/last.json"), old...)
	return o
}

// bb's own tests
func ownTests(ctx context.Context, opt gotest.Options) *outcome {
	o := &outcome{name: "go"}
	r, err := own.Run(ctx, opt.Fresh, opt.Now)
	if err != nil && ctx.Err() != nil {
		r, err = &own.Report{Ran: true, Unfinished: true}, nil
	}
	if err != nil {
		o.line, o.detail = "bb's own tests: not run", []string{clip(err.Error(), 15)}
		return o
	}
	o.ok, o.open, o.line = len(r.Failed) == 0, r.Elsewhere || r.Unfinished, ownLine(r)
	o.detail = some(slices.Clone(r.Failed), "bb selftest")
	return o
}

func ownLine(r *own.Report) string {
	if r.Elsewhere {
		return "bb's own code changed, another bb is running its tests: its verdict says how they end"
	}
	if !r.Ran {
		return "bb's own code is as it was when its tests passed (" + r.When + ")"
	}
	s := fmt.Sprintf("bb's own tests: %d packages, %d more as they were when they passed", r.Packages, r.Same)
	if r.Unfinished {
		s = fmt.Sprintf("bb's own code changed and its tests take long: %d packages so far, `bb selftest` does the rest", r.Packages)
	}
	if len(r.Failed) > 0 {
		s += fmt.Sprintf(", %d FAILED", len(r.Failed))
	}
	if r.Skipped > 0 {
		s += fmt.Sprintf(", %d tests skipped", r.Skipped)
	}
	return s
}

func summary(r *gotest.Report) string {
	s := fmt.Sprintf("%d of %d passed", r.Passed, len(r.Tests))
	if r.Failed > 0 {
		s += fmt.Sprintf(", %d FAILED", r.Failed)
		if r.Known > 0 {
			s += fmt.Sprintf(" (%d of them known)", r.Known)
		}
	}
	if r.Skipped > 0 {
		s += fmt.Sprintf(", %d skipped", r.Skipped)
	}
	if r.Cached > 0 {
		s += fmt.Sprintf(", %d of them cached (same program, variables and files)", r.Cached)
	}
	return s + fmt.Sprintf(", Java to Go %.2f s, compile %.2f s", r.JavaMs/1000, r.BuildMs/1000)
}

func command(ctx context.Context, args ...string) (string, int, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", 0, err
	}
	c := job.New(ctx, exe, args...)
	c.Dir = repo.Root()
	c.Env = self.Same(append(os.Environ(), "BB_ROOT="+repo.Root()))
	text, err := c.CombinedOutput()
	code := job.ExitCode(err)
	if code < 0 {
		return string(text), code, err
	}
	return strings.TrimSpace(strings.ReplaceAll(string(text), "\r\n", "\n")), code, nil
}

func check(ctx context.Context, name string) *outcome {
	o := &outcome{name: name}
	text, code, err := command(ctx, name)
	if err != nil {
		o.line = err.Error()
		return o
	}
	l := strings.Split(text, "\n")
	o.ok, o.line = code == 0, l[len(l)-1]
	if !o.ok {
		o.detail = some(l[:len(l)-1], "bb "+name)
	}
	return o
}

// style never makes a cycle red
func style(ctx context.Context) *outcome {
	o := &outcome{name: "fmt", ok: true}
	text, err := repo.Git("status", "--porcelain", "-z", "--untracked-files=all", "--", "TeamCode/src")
	if err != nil {
		return nil
	}
	args := []string{"fmt", "--check"}
	for f := range strings.SplitSeq(text, "\x00") {
		if len(f) < 4 || !strings.HasSuffix(f, ".java") || f[1] == 'D' || f[0] == 'D' {
			continue
		}
		p := repo.Path(f[3:])
		if _, err := os.Stat(p); err == nil {
			args = append(args, p)
		}
	}
	if len(args) == 2 {
		return nil
	}
	text, code, err := command(ctx, args...)
	if err != nil || code != 0 {
		o.line = "couldn't look: " + clip(text, 2)
		return o
	}
	l := strings.Split(text, "\n")
	o.line = l[len(l)-1]
	if strings.HasPrefix(o.line, "0 ") {
		return nil
	}
	o.detail = some(l[:len(l)-1], "bb fmt")
	return o
}

type step func(context.Context) *outcome

func (s step) start(ctx context.Context) chan *outcome {
	c := make(chan *outcome, 1)
	go func() {
		t := time.Now()
		o := s(ctx)
		if o != nil {
			o.took = time.Since(t)
		}
		c <- o
	}()
	return c
}

// how long bb's own tests may keep everybody else's verdict waiting
const patience = time.Minute

// everything at once
func steps(ctx context.Context, withApk bool, opt gotest.Options) (all []*outcome) {
	short, enough := context.WithCancel(ctx)
	defer enough()
	its := step(func(ctx context.Context) *outcome { return ownTests(ctx, opt) }).start(short)
	steps := []chan *outcome{
		step(compile).start(ctx),
		step(func(ctx context.Context) *outcome { return test(ctx, opt) }).start(ctx),
	}
	if withApk {
		steps = append(steps, step(func(ctx context.Context) *outcome { return apk(ctx, nil, nil) }).start(ctx))
	}
	for _, n := range checks {
		steps = append(steps, step(func(ctx context.Context) *outcome { return check(ctx, n) }).start(ctx))
	}
	if cli.Has("fmt") {
		steps = append(steps, step(style).start(ctx))
	}
	for _, s := range steps {
		if o := <-s; o != nil {
			all = append(all, o)
		}
	}
	late := time.AfterFunc(patience, enough)
	defer late.Stop()
	return slices.Insert(all, 2, <-its)
}

const looks = 3

const knownRed = 3

// the last line and the exit code. A failure everybody knows must not hide a new one, so they never look the same
func verdict(all []*outcome, moved bool, note string) (line string, code int) {
	var bad []string
	old, rest := false, "nothing else is wrong"
	for _, o := range all {
		if !o.ok && !o.known {
			bad = append(bad, o.name)
		}
		old = old || o.known
		if o.open {
			rest = "nothing else is wrong so far"
			note += "  (bb's own code changed, its tests aren't through)"
		}
	}
	switch {
	case len(bad) > 0:
		line, code = "RED  "+note+"  "+strings.Join(bad, ", "), 1
		if old {
			line += "  (and the known failure)"
		}
	case moved:
		line, code = "MOVED  "+note, 1
	case old:
		line, code = "RED, only the known failure  "+note+"  as "+known.File+" says, "+rest+" (exit 3)", knownRed
	default:
		line = "GREEN  " + note
	}
	return line, code
}

// One verdict, about the files as they are when it's printed: the steps read them at different moments, so when somebody saves during it,
// it looks again (what the save doesn't touch is cached)
func whole(ctx context.Context, withApk bool, opt gotest.Options) int {
	t := time.Now()
	for n := 1; ; n++ {
		before := lookAround()
		all := steps(ctx, withApk, opt)
		if ctx.Err() != nil {
			fmt.Println("stopped")
			return 130
		}
		saved := before.saved()
		if len(saved) > 0 && n < looks {
			fmt.Fprintf(os.Stderr, "bb: %s saved meanwhile, looking again\n", few(saved))
			opt.Fresh = false
			continue
		}
		for _, o := range all {
			o.print()
		}
		if len(saved) > 0 {
			fmt.Printf("  %s saved during each of %d looks: this is about how it was before that\n", few(saved), looks)
		}
		note := took(time.Since(t))
		if opt.Filter != "" {
			note += fmt.Sprintf("  only the tests like %q", opt.Filter)
		}
		line, code := verdict(all, len(saved) > 0, note)
		fmt.Println(line)
		return code
	}
}
