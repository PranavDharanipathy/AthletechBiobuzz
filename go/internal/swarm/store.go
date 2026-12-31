package swarm

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"biobuzz/internal/repo"
)

const (
	busyWait = 10 * time.Second
	absent   = "-"
)

var lockWait = 60 * time.Second

func home(parts ...string) string {
	return filepath.Join(append([]string{filepath.FromSlash(repo.Root()), "go", ".bb", "swarm"}, parts...)...)
}

func jobDir(job string, parts ...string) string {
	return home(append([]string{job}, parts...)...)
}

var (
	jobName  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\..*)?$|\.$`)
)

func checkJob(job string) error {
	if !jobName.MatchString(job) || reserved.MatchString(job) {
		return fmt.Errorf("bad job name %q (letters, digits, . _ -)", job)
	}
	return nil
}

var ignored = sync.OnceValue(func() error {
	ig := home(".gitignore")
	if _, err := os.Stat(ig); err == nil {
		return nil
	}
	if err := os.MkdirAll(home(), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(ig, []byte("*\n"), 0o644); err != nil && !busy(err) {
		return err
	}
	return nil
})

func mkdir(dir string) error {
	if err := ignored(); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o755)
}

var realRoot = sync.OnceValue(func() string {
	root := filepath.FromSlash(repo.Root())
	if real, err := filepath.EvalSymlinks(root); err == nil {
		return real
	}
	return root
})

// repo path with slashes, as the file is spelled on disk
func relPath(p string) (string, error) {
	root := filepath.FromSlash(repo.Root())
	abs := filepath.FromSlash(p)
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(root, abs)
	}
	abs = filepath.Clean(abs)
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	} else if real, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
		abs = filepath.Join(real, filepath.Base(abs))
	}
	rel, err := filepath.Rel(realRoot(), abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("%s is outside the repo", p)
	}
	rel = filepath.ToSlash(rel)
	low := strings.ToLower(rel)
	if low == "." || low == ".git" || strings.HasPrefix(low, ".git/") || strings.HasPrefix(low, "go/.bb/") {
		return "", fmt.Errorf("%s isn't a file to edit", p)
	}
	return rel, nil
}

func absPath(rel string) string {
	return filepath.Join(filepath.FromSlash(repo.Root()), filepath.FromSlash(rel))
}

func slug(rel string) string {
	k := rel
	if runtime.GOOS != "linux" {
		k = strings.ToLower(k)
	}
	return hash([]byte(k))[:12] + "-" + strings.ToLower(filepath.Base(rel))
}

func hash(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:16])
}

func nap(try int) {
	d := time.Duration(200<<min(try, 5)) * time.Microsecond
	time.Sleep(d/2 + rand.N(d))
}

// retries while a virus scanner, an editor or another agent has it open
func patiently(what func() error) error {
	end := time.Now().Add(busyWait)
	for try := 0; ; try++ {
		err := what()
		if err == nil || !busy(err) || time.Now().After(end) {
			return err
		}
		nap(try)
	}
}

func readFile(p string) (b []byte, exists bool, err error) {
	err = patiently(func() error {
		b, err = os.ReadFile(p)
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	return b, err == nil, err
}

func tempFile(b []byte, mode os.FileMode) (string, error) {
	if err := mkdir(home("_tmp")); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(home("_tmp"), "w*")
	if err != nil {
		return "", err
	}
	_, err = f.Write(b)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil && runtime.GOOS != "windows" {
		err = os.Chmod(f.Name(), mode)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return f.Name(), err
}

var errMoved = errors.New("the file changed while it was being written")

// all or nothing: readers see the old file or the new one. errMoved when it no longer is what the caller read
func writeOver(p string, was []byte, wasThere bool, b []byte) error {
	mode := os.FileMode(0o644)
	if st, err := os.Stat(p); err == nil {
		mode = st.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp, err := tempFile(b, mode)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	return patiently(func() error {
		ok, err := swapIn(tmp, p, func() (bool, error) {
			now, err := os.ReadFile(p)
			if errors.Is(err, fs.ErrNotExist) {
				return !wasThere, nil
			}
			return err == nil && wasThere && bytes.Equal(now, was), err
		})
		if err == nil && !ok {
			return errMoved
		}
		return err
	})
}

func writeState(p string, v any) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	return writeBytes(p, b)
}

func writeBytes(p string, b []byte) error {
	if err := mkdir(filepath.Dir(p)); err != nil {
		return err
	}
	tmp, err := tempFile(b, 0o644)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	return patiently(func() error {
		_, err := swapIn(tmp, p, func() (bool, error) { return true, nil })
		return err
	})
}

func readState(p string, v any) (bool, error) {
	b, there, err := readFile(p)
	if err != nil || !there {
		return false, err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return false, fmt.Errorf("%s: %w", p, err)
	}
	return true, nil
}

type lock struct {
	f *os.File
}

type holder struct {
	Pid int    `json:"pid"`
	By  string `json:"by"`
	At  int64  `json:"at"`
}

func (h holder) String() string {
	return fmt.Sprintf("%s (pid %d, %s)", orSomeone(h.By), h.Pid, ago(h.At))
}

func orSomeone(by string) string {
	if by == "" {
		return "someone"
	}
	return by
}

func lockFor(name, by string, wait time.Duration) (*lock, error) {
	dir := home("_locks")
	if err := mkdir(dir); err != nil {
		return nil, err
	}
	p := filepath.Join(dir, name+".lock")
	var f *os.File
	err := patiently(func() (err error) {
		f, err = os.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o644)
		return err
	})
	if err != nil {
		return nil, err
	}
	end := time.Now().Add(wait)
	for try := 0; ; try++ {
		got, err := tryLock(f)
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("lock %s: %w", name, err)
		}
		if got {
			break
		}
		if time.Now().After(end) {
			h := readHolder(f)
			f.Close()
			return nil, fmt.Errorf("%s has been locked for over %s by %s; it still runs, so nothing was changed", name, wait, h)
		}
		nap(try)
	}
	b, err := json.Marshal(holder{os.Getpid(), by, now()})
	if err == nil {
		err = f.Truncate(0)
	}
	if err == nil {
		_, err = f.WriteAt(b, 0)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return &lock{f}, nil
}

func readHolder(f *os.File) holder {
	var h holder
	b := make([]byte, 512)
	n, _ := f.ReadAt(b, 0)
	json.Unmarshal(b[:n], &h)
	return h
}

func (l *lock) unlock() {
	l.f.Truncate(0)
	l.f.Close()
}

func lockFile(rel, by string) (*lock, error) {
	return lockFor("file-"+slug(rel), by, lockWait)
}

func withJob(job, by string, do func() error) error {
	l, err := lockFor("job-"+strings.ToLower(job), by, lockWait)
	if err != nil {
		return err
	}
	defer l.unlock()
	return do()
}

func now() int64 {
	return time.Now().UnixMicro()
}

func ago(at int64) string {
	if at == 0 {
		return "never"
	}
	d := time.Since(time.UnixMicro(at))
	switch {
	case d < 90*time.Second:
		return fmt.Sprintf("%d s ago", int(d.Seconds()))
	case d < 90*time.Minute:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	}
	return fmt.Sprintf("%.1f h ago", d.Hours())
}
