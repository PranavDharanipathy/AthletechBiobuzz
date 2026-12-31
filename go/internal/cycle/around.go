package cycle

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"biobuzz/internal/repo"
)

// what a verdict is about, with the files right in the repo's folder. go/.bb and go/gen are made from it
var around = []string{"TeamCode/src", "FtcRobotController/src", "Sim/data", "go", "logs", "docs", "evolution", "tools", ".claude/skills", ".claude/agents"}

type mark struct{ size, mtime int64 }

type scene struct {
	from  int64
	ready chan struct{}
	files map[string]mark
}

// lookAround notes every file's size and time while the steps already run; what is written before it gets there shows by its time
func lookAround() *scene {
	s := &scene{from: time.Now().UnixNano(), ready: make(chan struct{})}
	go func() {
		s.files = files()
		close(s.ready)
	}()
	return s
}

func (s *scene) saved() []string {
	<-s.ready
	const tick = int64(20 * time.Millisecond) //of the clock that Windows gives files
	now := time.Now().UnixNano()
	after := files()
	var l []string
	for p, m := range after {
		was, ok := s.files[p]
		if !ok || was != m || m.mtime >= s.from-tick && m.mtime <= now {
			l = append(l, p)
		}
	}
	for p := range s.files {
		if _, ok := after[p]; !ok {
			l = append(l, p)
		}
	}
	slices.Sort(l)
	return l
}

func few(l []string) string {
	s := path.Base(l[0])
	switch {
	case len(l) == 2:
		s += " and " + path.Base(l[1])
	case len(l) > 2:
		s += ", " + path.Base(l[1]) + " and more"
	}
	if len(l) > 1 {
		return s + " were"
	}
	return s + " was"
}

// an editor's or a tool's own files
func odd(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasSuffix(name, "~") || strings.HasSuffix(name, ".tmp") || strings.HasSuffix(name, ".pyc") || strings.Contains(name, "___jb_")
}

func files() map[string]mark {
	m := map[string]mark{}
	var lock sync.Mutex
	var all sync.WaitGroup
	add := func(rel string, e fs.DirEntry) {
		if i, err := e.Info(); err == nil && !odd(e.Name()) {
			lock.Lock()
			m[rel] = mark{i.Size(), i.ModTime().UnixNano()}
			lock.Unlock()
		}
	}
	var walk func(rel string)
	walk = func(rel string) {
		es, _ := os.ReadDir(repo.Path(rel))
		for _, e := range es {
			p := path.Join(rel, e.Name())
			switch {
			case !e.IsDir():
				add(p, e)
			case rel == "" || p == "go/.bb" || p == "go/gen" || e.Name() == "__pycache__" || e.Name() == "node_modules":
			case strings.Count(p, "/") < 3:
				all.Go(func() { walk(p) })
			default:
				walk(p)
			}
		}
	}
	walk("")
	for _, d := range around {
		all.Go(func() { walk(filepath.ToSlash(d)) })
	}
	all.Wait()
	return m
}
