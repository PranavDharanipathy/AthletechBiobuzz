package ngit

import (
	"errors"
	"os"
	"runtime"
	"slices"
	"sync"
)

// Changed is git status for the wanted files under prefixes: staged, edited, deleted or new. disk: a Walk that covers them.
func (r *Repo) Changed(disk []File, want func(path string) bool, read func(path string) ([]byte, error), prefixes ...string) ([]string, error) {
	head := map[string]OID{}
	commit, err := r.Commit("HEAD")
	if err == nil {
		head, err = r.FilesAt(commit, prefixes...)
	}
	if err != nil && !errors.Is(err, ErrUnborn) {
		return nil, err
	}
	ix, err := r.index()
	if err != nil {
		return nil, err
	}
	changed := map[string]bool{}
	tracked := map[string]OID{}
	for _, p := range prefixes {
		for _, e := range ix.under(p) {
			if e.Mode == Gitlink || !want(e.Path) {
				continue
			}
			tracked[e.Path] = e.OID
			if h, ok := head[e.Path]; !ok || h != e.OID || e.Stage != 0 {
				changed[e.Path] = true
			}
		}
	}
	for p := range head {
		if _, ok := tracked[p]; !ok && want(p) {
			changed[p] = true
		}
	}
	for _, f := range disk {
		if _, ok := tracked[f.Path]; !ok && !f.Ignored && want(f.Path) {
			changed[f.Path] = true
		}
	}
	// contents, not times: an edit can't hide behind a kept mtime or git's assume-unchanged
	var paths []string
	for p := range tracked {
		if !changed[p] {
			paths = append(paths, p)
		}
	}
	differs := make([]bool, len(paths))
	Each(len(paths), func(i int) {
		b, err := read(paths[i])
		differs[i] = err != nil || !tracked[paths[i]].Is(b)
	})
	for i, p := range paths {
		if differs[i] {
			changed[p] = true
		}
	}
	out := make([]string, 0, len(changed))
	for p := range changed {
		out = append(out, p)
	}
	slices.Sort(out)
	return out, nil
}

// Each runs f(0..n-1), some at a time.
func Each(n int, f func(i int)) {
	var wg sync.WaitGroup
	workers := min(n, runtime.NumCPU(), atOnce)
	for w := range workers {
		wg.Go(func() {
			for i := w; i < n; i += workers {
				f(i)
			}
		})
	}
	wg.Wait()
}

func (r *Repo) ReadFile(path string) ([]byte, error) { return os.ReadFile(r.Root + "/" + path) }

// Listed is git ls-files --cached --others --exclude-standard for the files keep wants, and only those on the disk.
func (r *Repo) Listed(disk []File, keep func(path string) bool) ([]string, error) {
	ix, err := r.index()
	if err != nil {
		return nil, err
	}
	here := make(map[string]bool, len(disk))
	set := map[string]bool{}
	for _, f := range disk {
		here[f.Path] = true
		if !f.Ignored && keep(f.Path) {
			set[f.Path] = true
		}
	}
	for _, e := range ix.entries {
		if set[e.Path] || !keep(e.Path) {
			continue
		}
		if !here[e.Path] { // in an ignored folder, or gone
			if st, err := os.Stat(r.Root + "/" + e.Path); err != nil || !st.Mode().IsRegular() {
				continue
			}
		}
		set[e.Path] = true
	}
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	slices.Sort(out)
	return out, nil
}
