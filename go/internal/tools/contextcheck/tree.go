package contextcheck

import (
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"biobuzz/internal/repo"
	"biobuzz/internal/tools/testguard/ngit"
	"biobuzz/internal/tools/testguard/pytext"
)

const tc = repo.TeamCode

// everything is read once and shared: the parts of the check run at the same time
type tree struct {
	root  string
	git   *ngit.Repo
	disk  func() []ngit.File
	files sync.Map               // path -> func() ([]byte, error)
	dirs  sync.Map               // folder -> func() []dated
	known func() map[string]bool // the walked files and their folders
}

func open(root string) (*tree, error) {
	g, err := ngit.Open(root)
	if err != nil {
		return nil, err
	}
	t := &tree{root: g.Root, git: g}
	t.disk = sync.OnceValue(func() []ngit.File { return g.Walk("", skip) })
	t.known = sync.OnceValue(func() map[string]bool {
		out := map[string]bool{"": true}
		for _, f := range t.disk() {
			out[f.Path] = true
			for d := dirOf(f.Path); !out[d]; d = dirOf(d) {
				out[d] = true
			}
		}
		return out
	})
	return t, nil
}

var mdBases = []string{tc + "/", "docs/", "Sim/", "tuning-data/"}

// ignored folders only where our own docs and code live, never the build's. logs/ is most of the repo's folders, and like the
// other folders the index leaves out it holds neither our docs nor code; nor does Go test data
func skip(dir string, ignored bool) bool {
	if slices.Contains(indexSkip, dir) || strings.HasPrefix(dir, "go/") && strings.HasSuffix(dir, "/testdata/") {
		return true
	}
	if !ignored {
		return false
	}
	for _, b := range mdBases {
		if strings.HasPrefix(dir, b) {
			return built(dir) && b != mdBases[0]
		}
	}
	return true
}

func built(path string) bool {
	return strings.Contains(path, "/build") || strings.Contains(path, "/out")
}

func (t *tree) bytes(path string) ([]byte, error) {
	f, ok := t.files.Load(path)
	if !ok {
		f, _ = t.files.LoadOrStore(path, sync.OnceValues(func() ([]byte, error) { return t.git.ReadFile(path) }))
	}
	return f.(func() ([]byte, error))()
}

func (t *tree) text(path string) (string, error) {
	b, err := t.bytes(path)
	return pytext.Universal(b), err
}

type dated struct {
	name string
	at   time.Time
}

// several lessons learn from one folder. Windows lists the times with the names; elsewhere each is a stat
func (t *tree) folder(dir string) []dated {
	f, ok := t.dirs.Load(dir)
	if !ok {
		f, _ = t.dirs.LoadOrStore(dir, sync.OnceValue(func() []dated {
			list, _ := os.ReadDir(dir)
			out := make([]dated, len(list))
			for i, e := range list {
				st, err := e.Info()
				if err == nil && e.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
					st, err = os.Stat(dir + "/" + e.Name())
				}
				if out[i].name = e.Name(); err == nil {
					out[i].at = st.ModTime()
				}
			}
			return out
		}))
	}
	return f.(func() []dated)()
}

func (t *tree) isFile(path string) bool {
	st, err := os.Stat(t.root + "/" + path)
	return err == nil && st.Mode().IsRegular()
}

func (t *tree) mds() []string {
	var out []string
	for _, b := range mdBases {
		for _, f := range t.disk() {
			if strings.HasPrefix(f.Path, b) && strings.HasSuffix(f.Path, ".md") && !built(f.Path[:strings.LastIndexByte(f.Path, '/')]) {
				out = append(out, f.Path)
			}
		}
	}
	return out
}

func isCode(path string) bool {
	return strings.HasSuffix(path, ".java") || strings.HasSuffix(path, ".kt")
}

// folders under TeamCode's Systems, TeleOp, ...
func (t *tree) code(subs ...string) []string {
	var out []string
	for _, s := range subs {
		for _, f := range t.disk() {
			if strings.HasPrefix(f.Path, tc+"/"+s+"/") && isCode(f.Path) {
				out = append(out, f.Path)
			}
		}
	}
	return out
}

// go/ holds copies of robot files as test data, never the robot's code
func isMechanism(path string) bool {
	return (strings.Contains(path, "/Systems/") || strings.Contains(path, "/Constants/")) && !strings.HasPrefix(path, "go/")
}

const reality = "REALITY.md"

// the changed files the rules ask about
func (t *tree) changed() ([]string, error) {
	return t.git.Changed(t.disk(), func(p string) bool { return isMechanism(p) || p == reality || p == wipTest }, t.bytes, "")
}

func (t *tree) mechanisms() ([]string, error) {
	all, err := t.changed()
	var out []string
	for _, p := range all {
		if isMechanism(p) {
			out = append(out, p)
		}
	}
	return out, err
}
