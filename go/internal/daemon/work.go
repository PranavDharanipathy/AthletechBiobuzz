package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"biobuzz/internal/cycle/build"
	"biobuzz/internal/repo"
)

type Problem struct {
	File string `json:"file"` // from the repo root
	Line int    `json:"line"`
	Col  int    `json:"col,omitempty"`
	Text string `json:"text"`
}

func (p Problem) String() string {
	switch {
	case p.File == "":
		return p.Text
	case p.Line == 0:
		return p.File + ": " + p.Text
	}
	return fmt.Sprintf("%s:%d: %s", p.File, p.Line, p.Text)
}

type Problems []Problem

func (p Problems) Error() string {
	l := make([]string, len(p))
	for i, x := range p {
		l[i] = x.String()
	}
	return strings.Join(l, "\n")
}

func inRepo(p string) string {
	p = filepath.ToSlash(p)
	root := repo.Root() + "/"
	if len(p) > len(root) && strings.EqualFold(p[:len(root)], root) {
		return p[len(root):]
	}
	return p
}

type reply struct {
	facts map[string]string
	text  string
	bad   Problems
	code  int
}

func (s *server) request(ctx context.Context, args ...string) (*reply, error) {
	lines, code, err := s.ask(ctx, args...)
	if err != nil {
		return nil, err
	}
	r := &reply{facts: map[string]string{}, code: code}
	for _, l := range lines {
		switch {
		case l[0] == "N" && len(l) == 2:
			k, v, _ := strings.Cut(l[1], "=")
			r.facts[k] = v
		case l[0] == "T" && len(l) == 2:
			r.text += l[1]
		case l[0] == "E" && len(l) == 5:
			line, _ := strconv.Atoi(l[2])
			col, _ := strconv.Atoi(l[3])
			r.bad = append(r.bad, Problem{inRepo(l[1]), line, col, l[4]})
		default:
			return nil, fmt.Errorf("the javac server said %q", l)
		}
	}
	if code != 0 && len(r.bad) == 0 && r.text == "" {
		r.text = fmt.Sprintf("the javac server gave code %d and no reason", code)
	}
	return r, nil
}

type Checked struct {
	Files int
	Mode  string // unchanged, all, "2 changed"
	Note  string
	Bad   Problems
}

// Check compiles all of TeamCode against the SDK, in memory
func Check(ctx context.Context) (*Checked, error) {
	s, err := current()
	if err != nil {
		return nil, err
	}
	cp, err := classpath(ctx)
	if err != nil {
		return nil, err
	}
	api, err := apiFile(cp)
	if err != nil {
		return nil, err
	}
	sig, note, kotlin, err := products(ctx, cp)
	if err != nil {
		return nil, err
	}
	r, err := s.request(ctx, "check", cp.File, api, sig, repo.Path("TeamCode/src/main/java"))
	if err != nil {
		return nil, err
	}
	if r.text != "" {
		return nil, errors.New(r.text)
	}
	c := &Checked{Mode: r.facts["mode"], Note: note, Bad: append(kotlin, r.bad...)}
	c.Files, _ = strconv.Atoi(r.facts["files"])
	return c, nil
}

const genDir = "go/gen/robot"

type Translated struct {
	Did  bool
	Text string
}

func robotSources() (*build.Stamp, []string, error) {
	list := repo.Path("go/translate/robot-files.txt")
	b, err := os.ReadFile(list)
	if err != nil {
		return nil, nil, err
	}
	var src []string
	for l := range strings.Lines(string(b)) {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			src = append(src, repo.Path(l))
		}
	}
	files := append([]string{list, repo.Path("go/translate/jdk-go.tsv")}, src...)
	stubs := repo.Path("go/translate/stubs")
	dirs := map[string]build.Kind{repo.Path("go/translate"): build.Java}
	for _, d := range build.Folders(stubs) {
		dirs[d] = build.Java
	}
	return build.Take(dirs, files), append(src, stubs), nil
}

func written() *build.Stamp {
	return build.Take(map[string]build.Kind{repo.Path(genDir): build.GoAll}, []string{repo.Path(genDir, "manifest.json")})
}

func translated() bool {
	b, err := os.ReadFile(out("robot.stamp"))
	if err != nil {
		return false
	}
	s, err := build.ParseStamp(b)
	if err != nil {
		return false
	}
	if !s.Of(repo.Path("go/translate/robot-files.txt")) {
		return false //of the folder this one was copied from
	}
	what, again := s.Changed()
	if again {
		build.WriteFile(out("robot.stamp"), s.Bytes())
	}
	return what == ""
}

// Fresh: go/gen/robot is what the robot's Java says now
func Fresh() bool { return translated() }

// The translator only writes the files that come out different from last time. When somebody else wrote there (an edit by hand, a power
// cut), all of it has to go first
func clean() error {
	b, err := os.ReadFile(out("gen.stamp"))
	if err == nil {
		if s, err := build.ParseStamp(b); err == nil && s.Of(repo.Path(genDir, "manifest.json")) {
			if what, _ := s.Changed(); what == "" {
				return nil
			}
		}
	}
	es, err := os.ReadDir(repo.Path(genDir))
	if err != nil {
		return err
	}
	for _, e := range es {
		if n := e.Name(); !e.IsDir() && (strings.HasSuffix(n, ".go") || strings.HasSuffix(n, ".s") || n == "manifest.json") {
			if err := os.Remove(repo.Path(genDir, n)); err != nil {
				return err
			}
		}
	}
	return nil
}

// Translate brings go/gen/robot up to date with the robot's Java. A Problems error is the Java's or the translator's own
func Translate(ctx context.Context) (*Translated, error) {
	if translated() {
		return &Translated{}, nil
	}
	unlock, err := build.Lock(ctx, out("robot.lock"))
	if err != nil {
		return nil, err
	}
	defer unlock()
	if translated() {
		return &Translated{}, nil
	}
	if _, err := os.Stat(repo.Path("go/translate/J2G.java")); err != nil {
		return nil, fmt.Errorf("the translator isn't there: %w", err)
	}
	s, err := current()
	if err != nil {
		return nil, err
	}
	cp, err := classpath(ctx)
	if err != nil {
		return nil, err
	}
	for range 10 {
		start := time.Now().UnixNano()
		in, src, err := robotSources()
		if err != nil {
			return nil, err
		}
		os.Remove(out("robot.stamp"))
		if err := os.MkdirAll(repo.Path(genDir), 0o755); err != nil {
			return nil, err
		}
		if err := clean(); err != nil {
			return nil, err
		}
		r, err := s.request(ctx, append([]string{"translate", repo.Path("go/translate")}, translateArgs(cp, repo.Path(genDir), src)...)...)
		if err != nil {
			return nil, err
		}
		//saved while the translator read them, and maybe undone since
		if !in.Untouched() {
			continue
		}
		if r.code != 0 || len(r.bad) > 0 {
			if len(r.bad) == 0 {
				r.bad = problemsIn(r.text)
			}
			return nil, r.bad
		}
		if err := tidy(repo.Path(genDir), start); err != nil {
			return nil, err
		}
		made := written()
		if err := build.WriteFile(out("gen.stamp"), made.Bytes()); err != nil {
			return nil, err
		}
		in.Join(made)
		return &Translated{true, r.text}, build.WriteFile(out("robot.stamp"), in.Bytes())
	}
	return nil, errors.New("the robot code kept changing while it was translated")
}

// gofmt without its process
func tidy(dir string, since int64) error {
	es, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	errs := make([]error, len(es))
	build.Parallel(len(es), runtime.NumCPU(), func(i int) {
		info, err := es[i].Info()
		p := filepath.Join(dir, es[i].Name())
		if err != nil || filepath.Ext(p) != ".go" || info.ModTime().UnixNano() < since-int64(time.Second) {
			return
		}
		b, err := os.ReadFile(p)
		if err != nil {
			errs[i] = err
			return
		}
		//what doesn't parse is the compiler's to complain about
		if out, err := format.Source(b); err == nil && !bytes.Equal(out, b) {
			errs[i] = os.WriteFile(p, out, 0o644)
		}
	})
	return errors.Join(errs...)
}

// only commons-math: anything else the robot files use must be a stand-in
func translateArgs(cp *Classpath, to string, src []string) []string {
	var jars []string
	for _, j := range cp.Jar {
		if strings.Contains(filepath.Base(j), "commons-math3") {
			jars = append(jars, filepath.FromSlash(j))
		}
	}
	return append([]string{"--cp", strings.Join(jars, string(os.PathListSeparator)), "--out", to, "--pkg", "robot", "--no-gofmt", "--src"}, src...)
}

// "path/X.java:12: error: text" lines out of a longer text; all of it when there are none
func problemsIn(text string) Problems {
	var l Problems
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		i := strings.Index(line, ".java:")
		if i < 0 || strings.HasPrefix(line, "at ") {
			continue
		}
		n, rest, _ := strings.Cut(line[i+6:], ":")
		at, err := strconv.Atoi(n)
		if err != nil {
			continue
		}
		l = append(l, Problem{File: inRepo(line[:i+5]), Line: at, Text: strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), "error:"))})
	}
	if len(l) == 0 {
		return Problems{{Text: strings.TrimSpace(text)}}
	}
	return l
}

// TranslateInto translates the robot files of another java folder (a variant) into to, without touching go/gen
func TranslateInto(ctx context.Context, root, to string) error {
	s, err := current()
	if err != nil {
		return err
	}
	cp, err := classpath(ctx)
	if err != nil {
		return err
	}
	_, src, err := robotSources()
	if err != nil {
		return err
	}
	own := repo.Path("TeamCode/src/main/java") + "/"
	for i, f := range src {
		if rel, ok := strings.CutPrefix(f, own); ok {
			src[i] = filepath.ToSlash(filepath.Join(root, rel))
		}
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	r, err := s.request(ctx, append([]string{"translate", repo.Path("go/translate")}, translateArgs(cp, to, src)...)...)
	if err != nil {
		return err
	}
	if len(r.bad) == 0 && r.code != 0 {
		r.bad = problemsIn(r.text)
	}
	if len(r.bad) > 0 {
		return r.bad
	}
	return nil
}
