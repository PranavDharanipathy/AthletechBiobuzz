package evolve

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"biobuzz/internal/cycle/build"
	"biobuzz/internal/repo"
)

// brings go/gen/robot up to date with the Java before a build. The cycle sets it; nil: whatever is there is used
var Regenerate func(ctx context.Context) error

// where everything is, from the repo's root
type folders struct{ java, team, robot, sims, scorers, simDir string }

var where = folders{
	java:    "TeamCode/src/main/java",
	team:    repo.TeamCode,
	robot:   "go/gen/robot",
	sims:    "go/simtest",
	scorers: "go/internal/evolve/scorers/_simtest",
	simDir:  "Sim",
}

var home = func() string { return repo.Path("go/.bb/evolve") }

func hashFile(h io.Writer, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(h, f)
	return err
}

// the program and every file the sims read: two results may only be compared or reused if both are the same
func identity(program string, data []string) (string, error) {
	h := sha256.New()
	if err := hashFile(h, program); err != nil {
		return "", err
	}
	for _, d := range data {
		err := filepath.WalkDir(repo.Path(d), func(p string, e os.DirEntry, err error) error {
			if errors.Is(err, os.ErrNotExist) {
				fmt.Fprintf(h, "\x00%s missing\x00", d)
				return nil
			}
			if err != nil || e.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(repo.Root(), p)
			fmt.Fprintf(h, "\x00%s\x00", filepath.ToSlash(rel))
			return hashFile(h, p)
		})
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)[:8]), nil
}

var simData = []string{"Sim/data", "Sim/out/turret-traces", "tuning-data/flywheel-fit"}

func selfBinary() (*Binary, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	id, err := identity(exe, nil)
	return &Binary{ID: id, Path: exe, Args: []string{"evolve", "worker"}}, err
}

// the scorers sit in a test package because the sims they call are test files; -overlay puts them there without touching it. repl: other
// files standing in for go/ ones
func overlay(repl map[string]string) (map[string]string, error) {
	files, err := filepath.Glob(filepath.Join(repo.Path(where.scorers), "*.go"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no scorers in %s", where.scorers)
	}
	out := map[string]string{}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".go")
		//last in the package, so every other init has run when the worker starts
		out[repo.Path(where.sims, "zz_evolve_"+name+"_test.go")] = filepath.ToSlash(f)
	}
	for to, from := range repl {
		out[to] = from
	}
	return out, nil
}

// classes the sims use numbers of though the translator leaves their files out
var javaClasses = []string{"DrivetrainConstants"}

func javaValues(java *javaCode) []byte {
	values := java.values(javaClasses...)
	names := make([]string, 0, len(values))
	for n := range values {
		names = append(names, n)
	}
	sort.Strings(names)
	b := []byte("package simtest\n\nvar evolveJava = map[string]string{\n")
	for _, n := range names {
		b = fmt.Appendf(b, "\t%q: %q,\n", n, values[n])
	}
	return append(b, "}\n"...)
}

// repl: files standing in for go/ ones. java: the robot code it's built from
func buildSims(ctx context.Context, name string, repl map[string]string, java *javaCode) (*Binary, error) {
	files, err := overlay(repl)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(home(), "bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	made, over := javaValues(java), maps.Clone(files)
	stamp, err := sources(over, made)
	if err != nil {
		return nil, err
	}
	if stamp != "" {
		stamp = filepath.Join(dir, "of-"+stamp+".txt")
		if exe, err := os.ReadFile(stamp); err == nil {
			if _, err := os.Stat(string(exe)); err == nil {
				return finished(string(exe), stamp)
			}
		}
	}
	//two runs at once build side by side; go's own cache makes the second one quick
	tmp, err := os.MkdirTemp(dir, "build-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	values := filepath.Join(tmp, "java_values.go")
	if err := os.WriteFile(values, made, 0o644); err != nil {
		return nil, err
	}
	files[repo.Path(where.sims, "zz_evolve_java_test.go")] = filepath.ToSlash(values)
	b, err := json.Marshal(map[string]any{"Replace": files})
	if err != nil {
		return nil, err
	}
	list := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(list, b, 0o644); err != nil {
		return nil, err
	}
	exe := filepath.Join(tmp, "sims.exe")
	if err := build.CompilerThere(); err != nil {
		return nil, err
	}
	c := build.Go(ctx, repo.Path("go"), "test", "-c", "-vet=off", "-ldflags=-s -w", "-tags", "wire", "-overlay", list, "-o", exe, "./"+strings.TrimPrefix(where.sims, "go/"))
	c.Normal = false
	listed := make(chan error, 1)
	go func() { listed <- listPackages(ctx, list) }()
	out, err := c.CombinedOutput()
	unlisted := <-listed
	if err != nil {
		return nil, fmt.Errorf("%s doesn't build: %w\n%s", name, err, lastLines(string(out), 40))
	}
	id, err := identity(exe, simData)
	if err != nil {
		return nil, err
	}
	//named by content: a running worker keeps its file, and the same code is one file
	to := filepath.Join(dir, "sims-"+id+".exe")
	if _, err := os.Stat(to); err != nil {
		if err := os.Rename(exe, to); err != nil {
			return nil, err
		}
	}
	//only if it's sure what it was made from: the same files before and after, of the same packages
	after := ""
	if now, err := sources(over, made); err == nil && unlisted == nil && stamp == filepath.Join(dir, "of-"+now+".txt") {
		after = stamp
		if err := os.WriteFile(after, []byte(to), 0o644); err != nil {
			return nil, err
		}
	}
	return finished(to, after)
}

func packages() string {
	return filepath.Join(home(), "bin", "packages-"+strings.ReplaceAll(strings.TrimPrefix(where.sims, "go/"), "/", "-")+".txt")
}

func listPackages(ctx context.Context, overlay string) error {
	c := build.Go(ctx, repo.Path("go"), "list", "-deps", "-test", "-tags", "wire", "-overlay", overlay, "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", "./"+strings.TrimPrefix(where.sims, "go/"))
	c.Normal = false
	out, _, err := c.Output()
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var dirs []string
	for line := range strings.Lines(string(out)) {
		//"biobuzz/simtest [biobuzz/simtest.test]"
		f := strings.Fields(line)
		if len(f) == 0 || strings.HasSuffix(f[0], ".test") {
			continue
		}
		if d, ours := strings.CutPrefix(f[0], "biobuzz/"); ours && !seen[d] {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	sort.Strings(dirs)
	//several variants build at once
	tmp := overlay + ".packages"
	if err := os.WriteFile(tmp, []byte(strings.Join(dirs, "\n")), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, packages())
}

func finished(exe, stamp string) (*Binary, error) {
	id, err := identity(exe, simData)
	now := time.Now()
	os.Chtimes(exe, now, now)
	if stamp != "" {
		os.Chtimes(stamp, now, now)
	}
	return &Binary{ID: id, Path: exe, Dir: repo.Path(where.simDir)}, err
}

// every Go file of the packages the program is made of: the same ones make the same program, and then the go tool isn't needed at all.
// A new import is a change in one of them. "": not known yet
func sources(over map[string]string, made []byte) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00", runtime.Version(), made)
	list, err := os.ReadFile(packages())
	if err != nil {
		return "", nil
	}
	hash := func(p string) error {
		fmt.Fprintf(h, "\x00%s\x00", filepath.ToSlash(p))
		if err := hashFile(h, p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := hash(repo.Path("go/go.mod")); err != nil {
		return "", err
	}
	for _, dir := range strings.Fields(string(list)) {
		files, err := os.ReadDir(repo.Path("go", dir))
		if err != nil {
			return "", nil
		}
		for _, f := range files {
			//the tests of the others aren't in it
			if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") && "go/"+dir != where.sims {
				continue
			}
			if err := hash(repo.Path("go", dir, f.Name())); err != nil {
				return "", err
			}
		}
	}
	names := make([]string, 0, len(over))
	for n := range over {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(h, "\x00%s\x00", n)
		if over[n] == "" {
			continue
		}
		if err := hashFile(h, over[n]); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)[:12]), nil
}

func pruneBinaries(keep int) {
	for _, kind := range []string{"sims-*.exe", "of-*.txt"} {
		pruneFiles(kind, keep)
	}
}

func pruneFiles(kind string, keep int) {
	files, _ := filepath.Glob(filepath.Join(home(), "bin", kind))
	when := func(f string) time.Time {
		if i, err := os.Stat(f); err == nil {
			return i.ModTime()
		}
		return time.Time{}
	}
	sort.Slice(files, func(i, j int) bool { return when(files[i]).After(when(files[j])) })
	for i := keep; i < len(files); i++ {
		//one still running can't be deleted on Windows, the next run gets it
		os.Remove(files[i])
	}
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

// runs every test of a build with a set of constants
type TestRunner func(ctx context.Context, b *Binary, set Set) (TestRun, error)

var testLine = regexp.MustCompile(`^\s*--- (PASS|FAIL|SKIP): (\S+)`)

// one process a test: a test that changes a static can't reach another, and the machine stays full
func runTests(size int) TestRunner {
	return func(ctx context.Context, b *Binary, set Set) (TestRun, error) {
		run := TestRun{Failed: map[string]string{}}
		env := append(os.Environ(), "BB_SET="+set.String(), "GOMAXPROCS=2")
		command := func(args ...string) *exec.Cmd {
			c := exec.CommandContext(ctx, b.Path, args...)
			c.Dir, c.Env = b.Dir, env
			quiet(c)
			return c
		}
		out, err := command("-test.list", ".").CombinedOutput()
		if err != nil {
			return run, fmt.Errorf("can't list the tests with %s: %w: %s", set, err, lastLines(string(out), 5))
		}
		var names []string
		for line := range strings.Lines(string(out)) {
			if n := strings.TrimSpace(line); strings.HasPrefix(n, "Test") {
				names = append(names, n)
			}
		}
		if len(names) == 0 {
			return run, errors.New("the build has no tests")
		}
		if size <= 0 {
			size = max(1, runtime.NumCPU()-2)
		}
		results := make([]map[string]testResult, len(names))
		next := make(chan int)
		var wait sync.WaitGroup
		for range min(size, len(names)) {
			wait.Go(func() {
				for i := range next {
					out, err := command("-test.run", "^"+regexp.QuoteMeta(names[i])+"$", "-test.v", "-test.timeout", "10m").CombinedOutput()
					results[i] = parseTests(names[i], string(out), err)
				}
			})
		}
		for i := range names {
			next <- i
		}
		close(next)
		wait.Wait()
		if ctx.Err() != nil {
			return run, ctx.Err()
		}
		for _, r := range results {
			for n, t := range r {
				switch t.word {
				case "PASS":
					run.Passed++
				case "SKIP":
					run.Skipped++
					run.Skips = append(run.Skips, n)
				default:
					run.Failed[n] = t.said
				}
			}
		}
		return run, nil
	}
}

type testResult struct{ word, said string }

// the leaves only: a parent just repeats its subtests. With -v what a test says comes before its --- line, what the runner adds after it
func parseTests(name, out string, ended error) map[string]testResult {
	all := map[string]testResult{}
	said := map[string]string{}
	current := name
	s := bufio.NewScanner(strings.NewReader(out))
	s.Buffer(nil, 1<<26)
	for s.Scan() {
		line := s.Text()
		if m := testLine.FindStringSubmatch(line); m != nil {
			current = m[2]
			all[current] = testResult{word: m[1]}
			continue
		}
		if rest, is := strings.CutPrefix(line, "=== "); is {
			if f := strings.Fields(rest); len(f) == 2 {
				current = f[1]
			}
			continue
		}
		if line == "PASS" || line == "FAIL" {
			continue
		}
		if t := said[current]; len(t) < 4000 {
			said[current] = t + strings.TrimSpace(line) + "\n"
		}
	}
	for n, r := range all {
		r.said = fault(said[n])
		all[n] = r
	}
	for n := range all {
		for up := n; strings.Contains(up, "/"); {
			up = up[:strings.LastIndexByte(up, '/')]
			//a parent can fail by itself, after its subtests passed
			if p, ok := all[up]; ok && (p.word != "FAIL" || p.said == "") {
				delete(all, up)
			}
		}
	}
	failed := false
	for _, r := range all {
		failed = failed || r.word == "FAIL"
	}
	//died, or failed without naming a test
	if len(all) == 0 || ended != nil && !failed {
		if ended == nil {
			ended = errors.New("it ran nothing")
		}
		var last []string
		for _, t := range said {
			last = append(last, t)
		}
		sort.Strings(last)
		all[name] = testResult{"FAIL", ended.Error() + ": " + lastLines(strings.Join(last, "\n"), 8)}
	}
	return all
}

var fromTest = regexp.MustCompile(`(?m)^\w+_test\.go:\d+: |^panic: `)

// from the first line a t.Error or a panic wrote, past what the sims print
func fault(said string) string {
	if at := fromTest.FindStringIndex(said); at != nil {
		return said[at[0]:]
	}
	return said
}
