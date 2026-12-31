// Package ngit reads a git repo without starting git: a git process costs up to 0.7 s on a busy Windows PC, and
// the checks run at the end of every turn. Anything it can't read, it asks git for. It never writes.
package ngit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"biobuzz/internal/proc"
)

type Repo struct {
	Root   string // work tree, forward slashes
	dir    string // .git, or .git/worktrees/x
	common string // .git
	sha256 bool
	index  func() (*index, error)
	packs  func() []*pack
	stores func() []string // objects folders
	global func() []*rules
	mu     sync.Mutex
	opened []*os.File
}

func (r *Repo) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, f := range r.opened {
		f.Close()
	}
	r.opened = nil
}

func Open(root string) (*Repo, error) {
	r := &Repo{Root: filepath.ToSlash(root)}
	r.dir = r.Root + "/.git"
	st, err := os.Stat(r.dir)
	switch {
	case err == nil && !st.IsDir():
		b, err := os.ReadFile(r.dir)
		if err != nil {
			return nil, err
		}
		to, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
		if !ok {
			return nil, fmt.Errorf("%s: no gitdir", r.dir)
		}
		r.dir = r.abs(to)
	case err != nil && os.Getenv("GIT_DIR") != "":
		r.dir = r.abs(os.Getenv("GIT_DIR"))
	case err != nil:
		return nil, fmt.Errorf("%s is not a git repo", r.Root)
	}
	r.common = r.dir
	if b, err := os.ReadFile(r.dir + "/commondir"); err == nil {
		r.common = strings.TrimSpace(string(b))
		if !filepath.IsAbs(r.common) {
			r.common = filepath.ToSlash(filepath.Join(r.dir, r.common))
		}
	}
	if b, err := os.ReadFile(r.common + "/config"); err == nil {
		r.sha256 = strings.Contains(strings.ToLower(string(b)), "sha256")
	}
	r.index = sync.OnceValues(r.loadIndex)
	r.packs = sync.OnceValue(r.loadPacks)
	r.stores = sync.OnceValue(r.loadObjectDirs)
	r.global = sync.OnceValue(r.globalRules)
	return r, nil
}

func (r *Repo) abs(p string) string {
	if !filepath.IsAbs(p) {
		p = filepath.Join(r.Root, p)
	}
	return filepath.ToSlash(p)
}

func (r *Repo) git(args ...string) ([]byte, error) {
	c := proc.Command("git", append([]string{"--no-optional-locks"}, args...)...)
	c.Dir = r.Root
	out, err := c.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
}

// HooksDir is git rev-parse --git-path hooks.
func (r *Repo) HooksDir() (string, error) {
	out, err := r.git("rev-parse", "--git-path", "hooks")
	if err != nil {
		return "", err
	}
	return r.abs(strings.TrimSpace(string(out))), nil
}

var ErrUnborn = errors.New("no commit yet")

// Commit resolves a revision. ErrUnborn: HEAD of a repo with no commits.
func (r *Repo) Commit(rev string) (OID, error) {
	if !r.sha256 {
		oid, err := r.ref(rev)
		if errors.Is(err, ErrUnborn) {
			return OID{}, err
		}
		for range 8 {
			if err != nil {
				break
			}
			var kind string
			var data []byte
			if kind, data, err = r.object(oid); err != nil {
				break
			}
			if kind == "commit" {
				return oid, nil
			}
			to, ok := ParseOID(field(data, "object"))
			if kind != "tag" || !ok {
				break
			}
			oid = to
		}
	}
	bad := fmt.Errorf("no commit %q", rev)
	if strings.HasPrefix(rev, "-") {
		return OID{}, bad
	}
	out, err := r.git("rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil {
		return OID{}, bad
	}
	oid, ok := ParseOID(strings.TrimSpace(string(out)))
	if !ok {
		return OID{}, bad
	}
	return oid, nil
}

func field(data []byte, name string) string {
	for l := range strings.Lines(string(data)) {
		l = strings.TrimRight(l, "\n")
		if l == "" {
			return ""
		}
		if v, ok := strings.CutPrefix(l, name+" "); ok {
			return v
		}
	}
	return ""
}

var errName = errors.New("not a plain name")

func (r *Repo) ref(rev string) (OID, error) {
	if rev == "HEAD" {
		b, err := os.ReadFile(r.dir + "/HEAD")
		if err != nil {
			return OID{}, err
		}
		s := strings.TrimSpace(string(b))
		to, sym := strings.CutPrefix(s, "ref: ")
		if !sym {
			return plainOID(s)
		}
		oid, err := r.readRef(to)
		if errors.Is(err, os.ErrNotExist) {
			if _, e := os.Stat(r.common + "/reftable"); e != nil {
				return OID{}, ErrUnborn
			}
		}
		return oid, err
	}
	if oid, ok := ParseOID(rev); ok {
		return oid, nil
	}
	if strings.ContainsAny(rev, "~^@: ") || strings.Contains(rev, "..") {
		return OID{}, errName
	}
	for _, p := range []string{"refs/tags/", "refs/heads/", "refs/remotes/"} {
		if oid, err := r.readRef(p + rev); err == nil {
			return oid, nil
		}
	}
	return OID{}, errName
}

func plainOID(s string) (OID, error) {
	if oid, ok := ParseOID(s); ok {
		return oid, nil
	}
	return OID{}, errName
}

func (r *Repo) readRef(name string) (OID, error) {
	for _, d := range []string{r.dir, r.common} {
		if b, err := os.ReadFile(d + "/" + name); err == nil {
			s := strings.TrimSpace(string(b))
			if to, sym := strings.CutPrefix(s, "ref: "); sym && to != name {
				return r.readRef(to)
			}
			return plainOID(s)
		}
	}
	b, err := os.ReadFile(r.common + "/packed-refs")
	if err != nil {
		return OID{}, os.ErrNotExist
	}
	for l := range strings.Lines(string(b)) {
		if oid, n, ok := strings.Cut(strings.TrimSpace(l), " "); ok && n == name {
			return plainOID(oid)
		}
	}
	return OID{}, os.ErrNotExist
}
