// Package testguard finds every way a test change could make a test easier to pass, against a base commit, and demands a
// TEST_LEDGER.md entry for each one (TESTING.md; was tools/test_guard.py).
package testguard

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"sync"

	"biobuzz/internal/tools/testguard/ngit"
	"biobuzz/internal/tools/testguard/pytext"
)

const ledgerFile = "TEST_LEDGER.md"

var javaDirs = []string{"Sim/src/test/", "TeamCode/src/test/"}

type kind int

const (
	notTest kind = iota
	javaTest
	goTest
	goData
)

// the asserts and the runner every converted test goes through: what JUnit was, but ours to break
var junit = []string{"go/jrt/junit.go", "go/jrt/junit_assert.go"}

func kindOf(path string) kind {
	if strings.HasPrefix(path, "go/") {
		sims := strings.HasPrefix(path, "go/simtest/") || slices.Contains(junit, path)
		switch {
		case strings.HasPrefix(path, "go/gen/"):
		case strings.Contains(path, "/testdata/"):
			return goData
		case strings.HasSuffix(path, "_test.go"), sims && strings.HasSuffix(path, ".go"):
			return goTest
		}
		return notTest
	}
	if strings.HasSuffix(path, ".java") && slices.ContainsFunc(javaDirs, func(d string) bool { return strings.HasPrefix(path, d) }) {
		return javaTest
	}
	return notTest
}

// Check returns key -> what was weakened since base. staged: judge the index instead of the files.
func Check(r *ngit.Repo, base string, staged bool) (map[string][]string, error) {
	return check(r, base, staged, false)
}

func check(r *ngit.Repo, base string, staged, onlyPython bool) (map[string][]string, error) {
	dirs := javaDirs
	if !onlyPython {
		dirs = append(slices.Clone(dirs), "go/")
	}
	commit, err := r.Commit(base)
	if errors.Is(err, ngit.ErrUnborn) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	was, err := r.FilesAt(commit, dirs...)
	if err != nil {
		return nil, err
	}
	index := map[string]ngit.OID{}
	if staged {
		all, err := r.Tracked()
		if err != nil {
			return nil, err
		}
		for _, e := range all {
			if e.Stage == 0 && !e.ITA {
				index[e.Path] = e.OID
			}
		}
	}
	n := &names{r: r}
	findings := map[string][]string{}
	if !onlyPython {
		if err := knownFindings(r, was, index, staged, findings); err != nil {
			return nil, err
		}
	}
	maps.DeleteFunc(was, func(p string, _ ngit.OID) bool { return kindOf(p) == notTest })
	paths := slices.Sorted(maps.Keys(was))
	var mu sync.Mutex
	var bad error
	ngit.Each(len(paths), func(i int) {
		f, err := judgeFile(r, paths[i], was[paths[i]], index, staged, onlyPython)
		if !staged && err == nil && n.recased(paths[i]) { // X_TEST.go doesn't run, and Windows still opens it as X_test.go
			f = map[string][]string{paths[i]: {"test file deleted"}}
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			bad = errors.Join(bad, fmt.Errorf("%s: %w", paths[i], err))
		}
		maps.Copy(findings, f)
	})
	if !onlyPython {
		bad = errors.Join(bad, newGoFiles(r, n, paths, index, staged, findings))
	}
	return findings, bad
}

// new files in folders whose tests were there before
func newGoFiles(r *ngit.Repo, n *names, was []string, index map[string]ngit.OID, staged bool, findings map[string][]string) error {
	dirs := map[string]bool{}
	for _, p := range was {
		if kindOf(p) == goTest {
			dirs[path.Dir(p)] = true
		}
	}
	var all []string
	if staged {
		all = slices.Collect(maps.Keys(index))
	} else {
		for d := range dirs {
			for f := range n.in(d) {
				all = append(all, d+"/"+f)
			}
		}
	}
	var bad error
	for _, p := range all {
		if _, old := slices.BinarySearch(was, p); old || kindOf(p) != goTest || !dirs[path.Dir(p)] {
			continue
		}
		read := func() ([]byte, error) { return r.ReadFile(p) }
		if staged {
			read = func() ([]byte, error) { return r.Blob(index[p]) }
		}
		if b, err := read(); err != nil {
			bad = errors.Join(bad, err)
		} else {
			goNewFile(p, pytext.Universal(b), findings)
		}
	}
	return bad
}

// names as they're written on the disk
type names struct {
	r    *ngit.Repo
	dirs sync.Map // folder -> func() map[string]bool
}

func (n *names) in(dir string) map[string]bool {
	f, ok := n.dirs.Load(dir)
	if !ok {
		f, _ = n.dirs.LoadOrStore(dir, sync.OnceValue(func() map[string]bool {
			list, _ := os.ReadDir(n.r.Root + "/" + dir)
			out := make(map[string]bool, len(list))
			for _, e := range list {
				out[e.Name()] = true
			}
			return out
		}))
	}
	return f.(func() map[string]bool)()
}

func (n *names) recased(p string) bool {
	for p != "." {
		dir, base := path.Dir(p), path.Base(p)
		if here := n.in(dir); !here[base] {
			for name := range here {
				if strings.EqualFold(name, base) {
					return true
				}
			}
			return false // gone, or a name macOS spells its own way
		}
		p = dir
	}
	return false
}

func judgeFile(r *ngit.Repo, path string, was ngit.OID, index map[string]ngit.OID, staged, onlyPython bool) (map[string][]string, error) {
	now, gone, same, err := current(r, path, was, index, staged)
	if err != nil || same {
		return nil, err
	}
	if gone {
		return map[string][]string{path: {"test file deleted"}}, nil
	}
	old, err := r.Blob(was)
	if err != nil {
		return nil, err
	}
	a, b := pytext.Universal(old), pytext.Universal(now)
	if a == b {
		return nil, nil
	}
	out := map[string][]string{}
	switch kindOf(path) {
	case goTest:
		goFindings(path, a, b, out)
		return out, nil
	case goData:
		out[path] = []string{"test data changed (it's what the tests expect)"}
		return out, nil
	}
	javaFindings(path, a, b, false, out)
	if !onlyPython {
		// what the Python never saw; where it did see something, its words stay
		more := map[string][]string{}
		javaFindings(path, a, b, true, more)
		for k, v := range more {
			// one change, one key: which side of "a test or a helper" it's on is the Python's call
			helper := strings.Replace(k, "::", "::helper:", 1)
			if out[k] == nil && out[helper] == nil && out[strings.Replace(k, "::helper:", "::", 1)] == nil {
				out[k] = v
			}
		}
	}
	return out, nil
}

func current(r *ngit.Repo, path string, was ngit.OID, index map[string]ngit.OID, staged bool) (now []byte, gone, same bool, err error) {
	if staged {
		oid, ok := index[path]
		if !ok || oid == was {
			return nil, !ok, ok, nil
		}
		now, err = r.Blob(oid)
		return now, false, false, err
	}
	now, err = r.ReadFile(path)
	if err != nil {
		// there but unreadable isn't "deleted"
		if st, e := os.Stat(r.Root + "/" + path); e == nil && st.Mode().IsRegular() {
			return nil, false, false, err
		}
		return nil, true, false, nil
	}
	return now, false, was.Is(now), nil
}

func ledger(root string) (map[string]string, error) {
	text, err := pytext.Read(root + "/" + ledgerFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries := map[string]string{}
	key, start, at := "", -1, 0
	text += "\n"
	for l := range strings.Lines(text + "## ") {
		if strings.HasPrefix(l, "## ") {
			if start >= 0 {
				entries[key] = text[start:at]
			}
			key, start = strings.Trim(pytext.Strip(l[3:]), "`"), at+len(l)
		}
		at += len(l)
	}
	return entries, nil
}

var pendingRe = lazy(`approved:` + s + `*pending`)

// Judge holds the findings against the ledger: no entry = error, approved: pending = warning.
func Judge(root string, findings map[string][]string) (errs, warns []string, err error) {
	if len(findings) == 0 {
		return nil, nil, nil
	}
	entries, err := ledger(root)
	if err != nil {
		return nil, nil, err
	}
	for _, k := range slices.Sorted(maps.Keys(findings)) {
		what := findings[k]
		e, ok := entries[k]
		if !ok {
			more := ""
			if len(what) > 3 {
				more = fmt.Sprintf(" (+%d more)", len(what)-3)
			}
			errs = append(errs, fmt.Sprintf(`%s: %s%s. No %s entry: undo it, or add "## %s" (change, why, evidence, approved: pending) and tell the user`,
				k, strings.Join(what[:min(3, len(what))], "; "), more, ledgerFile, k))
			continue
		}
		var lacks []string
		for _, f := range []string{"change:", "why:", "evidence:", "approved:"} {
			if !strings.Contains(e, f) {
				lacks = append(lacks, f)
			}
		}
		if lacks != nil {
			errs = append(errs, fmt.Sprintf("%s: %s entry lacks %s", k, ledgerFile, strings.Join(lacks, ", ")))
		} else if pendingRe().MatchString(e) {
			warns = append(warns, fmt.Sprintf("%s: weakened test awaiting the user's approval (%s)", k, ledgerFile))
		}
	}
	return errs, warns, nil
}
