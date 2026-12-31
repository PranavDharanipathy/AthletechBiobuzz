package ngit

import (
	"bytes"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"biobuzz/internal/proc"
)

func run(t testing.TB, dir string, stdin string, args ...string) string {
	t.Helper()
	c := proc.Command("git", args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	c.Stdin = strings.NewReader(stdin)
	var e bytes.Buffer
	c.Stderr = &e
	out, err := c.Output()
	if err != nil && len(out) == 0 && args[0] != "check-ignore" {
		t.Fatalf("git %v: %v %s", args, err, e.String())
	}
	return string(out)
}

func list(s string) []string {
	out := strings.Split(strings.TrimSuffix(s, "\x00"), "\x00")
	if len(out) == 1 && out[0] == "" {
		return nil
	}
	slices.Sort(out)
	return out
}

func write(t testing.TB, root, path, text string) {
	t.Helper()
	p := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func open(t testing.TB, root string) *Repo {
	t.Helper()
	r, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r
}

func compare(t testing.TB, what string, got, want []string) {
	t.Helper()
	if slices.Equal(got, want) {
		return
	}
	for _, g := range got {
		if !slices.Contains(want, g) {
			t.Errorf("%s: only ngit has %s", what, g)
		}
	}
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("%s: only git has %s", what, w)
		}
	}
	t.Fatalf("%s: %d, git %d", what, len(got), len(want))
}

func all(string) bool { return true }

// everything ngit answers, against git itself
func sameAsGit(t testing.TB, root string) {
	t.Helper()
	r := open(t, root)
	ix, err := r.Tracked()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range ix {
		got = append(got, fmt.Sprintf("%06o %s %d\t%s", e.Mode, e.OID, e.Stage, e.Path))
	}
	slices.Sort(got)
	compare(t, "index", got, list(run(t, root, "", "ls-files", "-s", "-z")))

	commit, err := r.Commit("HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.TrimSpace(run(t, root, "", "rev-parse", "HEAD")); commit.String() != want {
		t.Fatalf("HEAD %s, git %s", commit, want)
	}
	tree := func(files map[string]OID) []string {
		var out []string
		for p, o := range files {
			out = append(out, o.String()+"\t"+p)
		}
		slices.Sort(out)
		return out
	}
	var want []string
	for _, l := range list(run(t, root, "", "ls-tree", "-r", "-z", "HEAD")) {
		if f := strings.SplitN(l, " ", 3); f[1] == "blob" {
			want = append(want, f[2])
		}
	}
	slices.Sort(want)
	files, err := r.FilesAt(commit, "")
	if err != nil {
		t.Fatal(err)
	}
	compare(t, "HEAD's files", tree(files), want)
	var tops []string
	for _, l := range want {
		if top, _, sub := strings.Cut(l[41:], "/"); sub && (len(tops) == 0 || tops[len(tops)-1] != top+"/") && len(tops) < 40 {
			tops = append(tops, top+"/")
		}
	}
	slices.Sort(tops)
	tops = slices.Compact(tops)
	files, err = r.FilesAt(commit, tops...)
	if err != nil {
		t.Fatal(err)
	}
	some := slices.DeleteFunc(slices.Clone(want), func(l string) bool {
		return !slices.ContainsFunc(tops, func(p string) bool { return strings.HasPrefix(l[41:], p) })
	})
	compare(t, "HEAD's files in some folders", tree(files), some)
	raw, _ := r.index()
	raw.trees = nil // the slow way must agree
	if files, err = r.FilesAt(commit, ""); err != nil {
		t.Fatal(err)
	}
	compare(t, "HEAD's files without the cache tree", tree(files), want)
	for p, o := range files {
		if len(files) > 1000 && !strings.HasSuffix(p, ".java") {
			continue
		}
		if k, b, err := r.object(o); err != nil || k != "blob" || hash("blob", b) != o {
			t.Fatalf("%s: %v", p, err)
		}
	}

	status := func() []string {
		var st []string
		for _, l := range strings.Split(run(t, root, "", "-c", "core.fsmonitor=false", "status", "--porcelain", "-uall", "--no-renames", "--ignore-submodules", "-z"), "\x00") {
			if len(l) > 3 && !strings.HasSuffix(l, "/") {
				st = append(st, l[3:])
			}
		}
		slices.Sort(st)
		return st
	}
	st := status()
	disk := r.Walk("", nil)
	var others []string
	tracked := map[string]bool{}
	for _, e := range ix {
		tracked[e.Path] = true
	}
	for _, f := range disk {
		if !f.Ignored && !tracked[f.Path] {
			others = append(others, f.Path)
		}
	}
	slices.Sort(others)
	ls := slices.DeleteFunc(list(run(t, root, "", "ls-files", "-o", "--exclude-standard", "-z")), func(p string) bool { return strings.HasSuffix(p, "/") })
	changed, err := r.Changed(disk, all, r.ReadFile, "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(st, status()) {
		t.Skip("somebody is writing here right now")
	}
	compare(t, "untracked", others, ls)
	compare(t, "status", changed, st)
}

func TestScratchRepos(t *testing.T) {
	for seed := range int64(6) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			rnd := rand.New(rand.NewSource(seed))
			root := t.TempDir()
			run(t, root, "", "init", "-q")
			run(t, root, "", "config", "core.autocrlf", []string{"true", "false"}[seed%2])
			run(t, root, "", "config", "index.version", fmt.Sprint(2+seed%3))
			name := func() string {
				parts := []string{"a", "b", "Build", "out", "x y", "docs", "é"}
				s := ""
				for range rnd.Intn(4) {
					s += parts[rnd.Intn(len(parts))] + "/"
				}
				return s + fmt.Sprintf("f%d", rnd.Intn(40)) + []string{".md", ".java", ".log", ""}[rnd.Intn(4)]
			}
			text := func() string { return strings.Repeat(fmt.Sprintf("line %d\r\n", rnd.Intn(9)), 1+rnd.Intn(300)) }
			var names []string
			for range 120 {
				n := name()
				names = append(names, n)
				write(t, root, n, text())
			}
			run(t, root, "", "add", "-A")
			run(t, root, "", "commit", "-qm", "1")
			write(t, root, ".gitignore", "*.log\nout/\n!f1.log\n/a/**/f2*\n")
			write(t, root, "b/.gitignore", "!f3.log\nf[4-6]*\n")
			for i := range 3 {
				for range 25 {
					switch n := names[rnd.Intn(len(names))]; rnd.Intn(4) {
					case 0:
						os.Remove(filepath.Join(root, n))
					case 1:
						write(t, root, name(), text())
					default:
						write(t, root, n, text())
					}
				}
				if i < 2 {
					run(t, root, "", "add", "-A")
					run(t, root, "", "commit", "-qm", "2")
				}
				if i == 0 {
					run(t, root, "", "gc", "-q")
				}
				if i == 1 {
					write(t, root, name()+"new", text())
					run(t, root, "", "add", "-A")
				}
			}
			sameAsGit(t, root)
		})
	}
}

func TestIgnoreLikeGit(t *testing.T) {
	root := t.TempDir()
	run(t, root, "", "init", "-q")
	pats := []string{"*.log", "build/", "/top", "a/b", "a/**/z", "**/deep", "deep/**", "*.t[xm]t", "[!a]x", "q?z", "!keep.log", "x\\*y", "foo*bar", "**foo", "a**b/c", "[[:digit:]]n", "dir/*.md", "!dir/k.md", "/s/", "sp\\ ", "#c", "\\#h", "UP", "*/one", "a/*/c", "**/m/**", "[a-c]1", "[]x]2", "tail  "}
	words := []string{"a", "b", "z", "deep", "top", "build", "x.log", "keep.log", "q1z", "x*y", "fooxbar", "foo", "1n", "k.md", "j.md", "dir", "s", "sp ", "#c", "#h", "up", "UP", "one", "c", "m", "b1", "d1", "]2", "x2", "ax", "bx", "f.txt", "f.tmt", "tail", "axxb"}
	rnd := rand.New(rand.NewSource(1))
	os.Mkdir(root+"/a", 0o755)
	for round := range 12 {
		rnd.Shuffle(len(pats), func(i, j int) { pats[i], pats[j] = pats[j], pats[i] })
		write(t, root, ".gitignore", strings.Join(pats[:1+rnd.Intn(8)], "\n"))
		write(t, root, "a/.gitignore", strings.Join(pats[10:10+rnd.Intn(4)], "\n"))
		r := open(t, root)
		var paths []string
		for range 400 {
			var p []string
			for range 1 + rnd.Intn(4) {
				p = append(p, words[rnd.Intn(len(words))])
			}
			if len(p) > 1 || p[0] != "a" {
				paths = append(paths, strings.Join(p, "/"))
			}
		}
		hits := map[string]bool{}
		for _, p := range list(run(t, root, strings.Join(paths, "\x00")+"\x00", "check-ignore", "--no-index", "-z", "--stdin")) {
			hits[p] = true
		}
		for _, p := range paths {
			stack := append(slices.Clone(r.global()), r.rulesIn("")...)
			got := false
			parts := strings.Split(p, "/")
			for i := range parts {
				at := strings.Join(parts[:i+1], "/")
				if ignored(stack, at, i < len(parts)-1) {
					got = true
					break
				}
				if at == "a" {
					stack = append(stack, r.rulesIn("a/")...)
				}
			}
			if got != hits[p] {
				b, _ := os.ReadFile(root + "/.gitignore")
				a, _ := os.ReadFile(root + "/a/.gitignore")
				t.Errorf("round %d %q: ngit %v, git %v, rules %q, in a %q", round, p, got, hits[p], b, a)
			}
		}
	}
}

func here(t testing.TB) string {
	root := os.Getenv("BB_ROOT")
	if root == "" {
		root, _ = filepath.Abs("../../../../..")
	}
	return filepath.ToSlash(root)
}

func TestThisRepo(t *testing.T) { sameAsGit(t, here(t)) }

func BenchmarkThisRepo(b *testing.B) {
	for b.Loop() {
		r := open(b, here(b))
		c, _ := r.Commit("HEAD")
		if _, err := r.FilesAt(c, "TeamCode/", "Sim/src/test/", "go/"); err != nil {
			b.Fatal(err)
		}
	}
}
