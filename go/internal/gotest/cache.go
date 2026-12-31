package gotest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"biobuzz/internal/cycle/build"
	"biobuzz/internal/repo"
)

// one process that passed: the tests in it and everything it looked at. It stands for a new run only while the executable,
// each variable and each file's bytes are the same
type record struct {
	How   int               `json:"how"` // which rules it was kept by
	Exe   string            `json:"exe"`
	Tests []*Result         `json:"tests"`
	Env   string            `json:"env"`
	Files map[string]string `json:"files"`
}

// a new number when newRecord learns about something else a test can see
const how = 2

// noise that says where a command was typed, not what a test sees
var noise = map[string]bool{"BB_CWD": true, "BB_SAME": true, "PWD": true, "OLDPWD": true, "SHLVL": true, "_": true}

// All variables, not only those in Go's log: a package variable or TestMain (BB_SET) can ask before the log starts
func environment() string {
	var l []string
	for k, v := range asked() {
		if !noise[k] {
			l = append(l, k+"="+v)
		}
	}
	slices.Sort(l)
	return build.HashBytes([]byte(strings.Join(l, "\x00")))
}

func asked() map[string]string {
	m := map[string]string{}
	for _, kv := range env() {
		k, v, _ := strings.Cut(kv, "=")
		if runtime.GOOS == "windows" {
			k = strings.ToUpper(k)
		}
		m[k] = v
	}
	return m
}

func look(path string) string {
	i, err := os.Stat(path)
	if err != nil {
		return "absent"
	}
	if i.IsDir() {
		es, err := os.ReadDir(path)
		if err != nil {
			return "unreadable"
		}
		var b strings.Builder
		for _, e := range es {
			b.WriteString(e.Name())
			if e.IsDir() {
				b.WriteByte('/')
			}
			b.WriteByte('\n')
		}
		return "folder " + build.HashBytes([]byte(b.String()))
	}
	return build.ReadFile(path).Hash
}

// nil when what it read can't be proven the same next time
func newRecord(exe string, tests []string, results []*Result, log string, start time.Time) *record {
	b, err := os.ReadFile(log)
	if err != nil || !strings.HasPrefix(string(b), "# test log\n") || b[len(b)-1] != '\n' || len(results) != len(tests) {
		return nil
	}
	//SQLite reads its file past the os package (jrt/sql_windows.go looks for its dll in SystemRoot): a test that uses it always runs,
	//until jrt opens each database through os first and says so by asking for JRT_SQL_LOGGED
	sql := strings.Contains(string(b), "\ngetenv JRT_SQL_LOGGED\n")
	r := &record{How: how, Exe: exe, Tests: results, Env: environment(), Files: map[string]string{}}
	pwd := repo.Path("Sim")
	temp, root := strings.ToLower(filepath.ToSlash(os.TempDir())), strings.ToLower(repo.Root())+"/"
	for l := range strings.Lines(string(b)) {
		op, name, ok := strings.Cut(strings.TrimSuffix(l, "\n"), " ")
		if !ok || strings.HasPrefix(l, "#") {
			continue
		}
		if op == "getenv" {
			if strings.EqualFold(name, "SystemRoot") && !sql {
				return nil
			}
			continue
		}
		if !filepath.IsAbs(name) {
			name = filepath.Join(pwd, name)
		}
		name = filepath.ToSlash(filepath.Clean(name))
		if op == "chdir" {
			pwd = name
			continue
		}
		low := strings.ToLower(name)
		if strings.HasPrefix(low, temp) && !strings.HasPrefix(low, root) || low == "nul" || low == "/dev/null" {
			continue
		}
		if strings.HasSuffix(low, ".exe") && op == "open" {
			return nil
		}
		r.Files[name] = ""
	}
	//package variables are set before Go starts to log what is read, and the plant is one of them: everything in Sim/data counts
	for _, d := range build.Folders(repo.Path("Sim/data")) {
		r.Files[d] = ""
		es, _ := os.ReadDir(d)
		for _, e := range es {
			if !e.IsDir() {
				r.Files[d+"/"+e.Name()] = ""
			}
		}
	}
	for p := range r.Files {
		r.Files[p] = looked(p)
		//written by the test, or by somebody while it ran
		if i, err := os.Stat(p); err == nil && !i.IsDir() && !i.ModTime().Before(start.Add(-2*time.Second)) {
			return nil
		}
	}
	return r
}

var looks sync.Map

// look, but one read for the many tests of this run that share a file
func looked(path string) string {
	i, err := os.Stat(path)
	if err != nil || i.IsDir() {
		return look(path)
	}
	k := fmt.Sprintf("%s %d %d", path, i.Size(), i.ModTime().UnixNano())
	if h, ok := looks.Load(k); ok {
		return h.(string)
	}
	h := look(path)
	looks.Store(k, h)
	return h
}

// one look per file, however many tests read it
func hashes(records []*record) map[string]string {
	at := map[string]int{}
	var paths []string
	for _, r := range records {
		for p := range r.Files {
			if _, ok := at[p]; !ok {
				at[p] = len(paths)
				paths = append(paths, p)
			}
		}
	}
	got := make([]string, len(paths))
	build.Parallel(len(paths), runtime.NumCPU(), func(i int) { got[i] = look(paths[i]) })
	m := make(map[string]string, len(paths))
	for i, p := range paths {
		m[p] = got[i]
	}
	return m
}

func (r *runner) reuse(tests []string) []string {
	var kept []*record
	b, err := os.ReadFile(r.exe.Path + ".passes")
	if err != nil || json.Unmarshal(b, &kept) != nil {
		return tests
	}
	now := environment()
	var same []*record
	for _, k := range kept {
		if k.How == how && k.Exe == filepath.Base(r.exe.Path) && k.Env == now {
			same = append(same, k)
		}
	}
	files := hashes(same)
	passed := map[string]*Result{}
	for _, k := range same {
		ok := true
		for p, h := range k.Files {
			ok = ok && files[p] == h
		}
		if !ok {
			continue
		}
		r.records = append(r.records, k)
		for _, t := range k.Tests {
			passed[t.Name] = t
		}
	}
	var left []string
	for _, t := range tests {
		p := passed[javaName(t)]
		if p == nil || p.Bad() {
			left = append(left, t)
			continue
		}
		p.Cached, p.test = true, t
		r.add(p)
	}
	return left
}

func (r *runner) remember() error {
	b, err := json.Marshal(r.records)
	if err != nil {
		return err
	}
	return build.WriteFile(r.exe.Path+".passes", b)
}
