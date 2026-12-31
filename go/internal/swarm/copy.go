package swarm

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"biobuzz/internal/cycle/own"
)

var neverCopy = map[string]bool{".git": true, ".gradle": true, ".idea": true, ".kotlin": true, ".cxx": true, ".bb": true, "build": true, "out": true, "node_modules": true, "__pycache__": true}

// big or machine-made: only with --with
var notByDefault = map[string]bool{"logs": true, "tuning-data": true, "temporal-logs": true, "doc": true, ".claude": true, ".github": true}

// top of the repo: its plain files, and the folders the command is likely to need
func copyList(files, with []string) []string {
	onlyGo := true
	for _, f := range files {
		onlyGo = onlyGo && strings.HasPrefix(f, "go/")
	}
	var out []string
	ds, _ := os.ReadDir(absPath("."))
	for _, d := range ds {
		n := d.Name()
		switch {
		case !d.IsDir():
			out = append(out, n)
		case neverCopy[n] || notByDefault[n] || onlyGo && n != "go":
		default:
			out = append(out, n)
		}
	}
	for _, f := range files {
		if top, _, sub := strings.Cut(f, "/"); sub && notByDefault[top] {
			out = append(out, path.Dir(f))
		}
	}
	for _, w := range with {
		out = append(out, strings.Trim(path.Clean(filepath.ToSlash(w)), "/"))
	}
	return out
}

// real copies, not hard links: a command that writes into a link would write into the repo
func copyRepo(rels []string, dsts []string) error {
	var files []string
	seen := map[string]bool{}
	for _, top := range rels {
		if top == ".." || strings.HasPrefix(top, "../") || filepath.IsAbs(filepath.FromSlash(top)) {
			return usageError{"--with takes paths inside the repo"}
		}
		root := absPath(top)
		if _, err := os.Stat(root); err != nil {
			return err
		}
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if d.IsDir() {
				//go/internal/cycle/build is source: without it a copy has no bb
				if p != root && neverCopy[d.Name()] && !(d.Name() == "build" && inGo(p)) {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(absPath("."), p)
			if err == nil && !seen[rel] {
				seen[rel] = true
				files = append(files, rel)
			}
			return err
		})
		if err != nil {
			return err
		}
	}
	//an untouched bb needn't test itself again in every copy
	if _, err := os.Stat(absPath(own.Passed)); err == nil && !seen[own.Passed] {
		files = append(files, filepath.FromSlash(own.Passed))
	}
	dirs := map[string]bool{".": true}
	for _, f := range files {
		dirs[filepath.Dir(f)] = true
	}
	for _, dst := range dsts {
		for d := range dirs {
			if err := os.MkdirAll(filepath.Join(dst, d), 0o755); err != nil {
				return err
			}
		}
	}
	work := make(chan string)
	var wg sync.WaitGroup
	var once sync.Once
	var bad error
	for range 8 {
		wg.Go(func() {
			for rel := range work {
				if err := copyOne(rel, dsts); err != nil {
					once.Do(func() { bad = err })
				}
			}
		})
	}
	for _, f := range files {
		work <- f
	}
	close(work)
	wg.Wait()
	return bad
}

func inGo(p string) bool {
	rel, err := filepath.Rel(absPath("go"), p)
	return err == nil && !strings.HasPrefix(rel, "..")
}

func copyOne(rel string, dsts []string) error {
	b, there, err := readFile(absPath(filepath.ToSlash(rel)))
	if err != nil || !there { // another agent just deleted it
		return err
	}
	mode := os.FileMode(0o644)
	if st, err := os.Stat(absPath(filepath.ToSlash(rel))); err == nil {
		mode = st.Mode().Perm() | 0o200
	}
	for _, dst := range dsts {
		if err := os.WriteFile(filepath.Join(dst, rel), b, mode); err != nil {
			return err
		}
	}
	return nil
}
