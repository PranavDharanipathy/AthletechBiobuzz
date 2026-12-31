// Package build keeps one up-to-date executable per target in go/.bb: bb itself and the test binary.
package build

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"biobuzz/internal/cycle/job"
)

type Target struct {
	Name string // bb, simtest
	Dir  string // the go/ folder
	Pkg  string // ./cmd/bb
	Test bool
	// it never opens the profile database, so it needs no C compiler anywhere
	NoSQL bool
}

type Exe struct {
	Path  string
	Stamp *Stamp
	Built bool
}

// the compiler's own words, paths from the go folder
type CompileError struct{ Text string }

func (e *CompileError) Error() string { return e.Text }

func (t Target) golang(ctx context.Context, args ...string) *job.Cmd {
	return golang(ctx, t.Dir, !t.NoSQL, args...)
}

func (t Target) out(name string) string { return filepath.ToSlash(filepath.Join(t.Dir, ".bb", name)) }

func (t Target) read() (*Exe, error) {
	name, err := os.ReadFile(t.out(t.Name + ".current"))
	if err != nil {
		return nil, err
	}
	exe := t.out(strings.TrimSpace(string(name)))
	if _, err := os.Stat(exe); err != nil {
		return nil, err
	}
	return t.own(ReadExe(exe))
}

// a copy of the whole folder has executables that look at the folder it was copied from
func (t Target) own(e *Exe, err error) (*Exe, error) {
	if err == nil && !e.Stamp.Of(filepath.Join(t.Dir, "go.mod")) {
		return nil, errors.New("built in another folder")
	}
	return e, err
}

// Own is an executable somebody runs: is it this folder's and up to date
func (t Target) Own(exe string) bool {
	e, err := t.own(ReadExe(exe))
	return err == nil && e.Fresh()
}

func ReadExe(exe string) (*Exe, error) {
	b, err := os.ReadFile(exe + ".stamp")
	if err != nil {
		return nil, err
	}
	s, err := ParseStamp(b)
	return &Exe{Path: exe, Stamp: s}, err
}

func (e *Exe) Fresh() bool { return e.Changed() == "" }

// Changed is the first source that isn't what it was built from, "" if none
func (e *Exe) Changed() string {
	old := e.Stamp.At < Booted()
	what, again := e.Stamp.Changed()
	if what == "" && old && !e.whole() {
		os.Remove(e.Path)
		return e.Path
	}
	if again {
		WriteFile(e.Path+".stamp", e.Stamp.Bytes())
	}
	return what
}

// its bytes are those that were linked
func (e *Exe) whole() bool {
	b, err := os.ReadFile(e.Path)
	return err == nil && HashBytes(b) == e.Stamp.Exe
}

func (t Target) Current() *Exe {
	if e, err := t.read(); err == nil && e.Fresh() {
		return e
	}
	return nil
}

// never hands out a stale executable: up to date, just built, or an error
func (t Target) Ensure(ctx context.Context) (*Exe, error) {
	if e := t.Current(); e != nil {
		return e, nil
	}
	unlock, err := Lock(ctx, t.out(t.Name+".lock"))
	if err != nil {
		return nil, err
	}
	defer unlock()
	if e := t.Current(); e != nil {
		return e, nil
	}
	var last *Stamp
	for range 10 {
		e, now, again, err := t.build(ctx, last)
		last = now
		if err != nil {
			return nil, err
		}
		if !again {
			t.sweep(e.Path)
			return e, nil
		}
	}
	return nil, fmt.Errorf("%s: its sources kept changing while it was built", t.Name)
}

// again: somebody wrote its sources meanwhile. now is how they were when it began to look, last the same of the build before
func (t Target) build(ctx context.Context, last *Stamp) (e *Exe, now *Stamp, again bool, err error) {
	if _, err := lookGo(); err != nil {
		return nil, nil, false, err
	}
	if !t.NoSQL {
		if err := CompilerThere(); err != nil {
			return nil, nil, false, err
		}
	}
	start := time.Now().UnixNano()
	tmp := t.out(fmt.Sprintf("%s.new%d%s", t.Name, os.Getpid(), exeSuffix()))
	defer os.Remove(tmp)
	defer os.Remove(tmp + ".list")
	if t.Test && os.Getenv("BB_PLAIN") == "" {
		s, err := t.fast(ctx, tmp)
		if err == nil {
			e, err = t.adopt(tmp, s)
			return e, nil, false, err
		}
		if errors.Is(err, errMoved) {
			os.Remove(t.out(t.Name + ".seen")) //or a file changed without its size and time, and everything has to be read
			return nil, nil, true, nil
		}
		if !errors.Is(err, errPlain) {
			return nil, nil, false, err
		}
	}
	type listing struct {
		s   *Stamp
		err error
	}
	list := make(chan listing, 1)
	go func() {
		s, err := t.sources(ctx)
		list <- listing{s, err}
	}()

	args := []string{"build", "-ldflags=-s -w", "-o", tmp, t.Pkg}
	if t.Test {
		args = []string{"test", "-c", "-vet=off", "-ldflags=-s -w", "-o", tmp, t.Pkg}
	}
	c := t.golang(ctx, args...)
	text, err := c.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, false, ctx.Err()
		}
		return nil, nil, false, &CompileError{hint(cmp.Or(strings.TrimSpace(strings.ReplaceAll(string(text), "\r\n", "\n")), err.Error()))}
	}
	l := <-list
	if l.err != nil {
		return nil, nil, false, l.err
	}
	if !l.s.Untouched() || l.s.TouchedSince(start) && !l.s.Same(last) {
		return nil, l.s, true, nil
	}
	e, err = t.adopt(tmp, l.s)
	return e, nil, false, err
}

func (t Target) adopt(tmp string, s *Stamp) (*Exe, error) {
	exe := t.out(t.Name + "-" + s.Hash()[:12] + exeSuffix())
	if old, err := t.own(ReadExe(exe)); err == nil && old.whole() {
		s.Exe = old.Stamp.Exe //it may be running
	} else {
		b, err := os.ReadFile(tmp)
		if err != nil {
			return nil, err
		}
		s.Exe = HashBytes(b)
		if !t.Test {
			flush(tmp) //nobody checks bb before it starts
		}
		os.Remove(exe)
		if err := Rename(tmp+".list", exe+".list"); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err := Rename(tmp, exe); err != nil {
			return nil, err
		}
	}
	if err := WriteFile(exe+".stamp", s.Bytes()); err != nil {
		return nil, err
	}
	if err := WriteFile(t.out(t.Name+".current"), []byte(filepath.Base(exe)+"\n")); err != nil {
		return nil, err
	}
	return &Exe{Path: exe, Stamp: s, Built: true}, nil
}

func flush(path string) {
	if f, err := os.OpenFile(path, os.O_RDWR, 0); err == nil {
		f.Sync()
		f.Close()
	}
}

func (t Target) sources(ctx context.Context) (*Stamp, error) {
	args := []string{"list", "-deps"}
	if t.Test {
		args = append(args, "-test")
	}
	args = append(args, "-f", `{{if not .Standard}}{{.Dir}}{{range .EmbedFiles}}	{{.}}{{end}}{{range .TestEmbedFiles}}	{{.}}{{end}}{{end}}`, t.Pkg)
	b, errs, err := t.golang(ctx, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %s", cmp.Or(strings.TrimSpace(string(errs)), err.Error()))
	}
	dirs := map[string]Kind{}
	files := []string{filepath.Join(t.Dir, "go.mod")}
	if v := GoVersion(); v != "" {
		files = append(files, v)
	}
	own := filepath.Join(t.Dir, t.Pkg)
	for l := range strings.Lines(string(b)) {
		p := strings.Split(strings.TrimSpace(l), "\t")
		if p[0] == "" {
			continue
		}
		dirs[p[0]] = GoCode
		if t.Test && filepath.Clean(p[0]) == filepath.Clean(own) {
			dirs[p[0]] = GoAll
		}
		for _, e := range p[1:] {
			files = append(files, filepath.Join(p[0], e))
		}
	}
	return Take(dirs, files), nil
}

func (s *Stamp) TouchedSince(t int64) bool {
	for _, f := range s.Files {
		if f.Mtime >= t {
			return true
		}
	}
	for d := range s.Dirs {
		if i, err := os.Stat(d[2:]); err != nil || i.ModTime().UnixNano() >= t {
			return true
		}
	}
	return false
}

// old executables, but not one somebody was just pointed at
func (t Target) sweep(keep string) {
	old, _ := filepath.Glob(t.out(t.Name + "-*"))
	for _, p := range old {
		p = filepath.ToSlash(p)
		if strings.HasPrefix(p, keep) {
			continue
		}
		if i, err := os.Stat(p); err == nil && time.Since(i.ModTime()) > 30*time.Minute {
			os.Remove(p)
		}
	}
}
