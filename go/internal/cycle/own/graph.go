package own

import (
	gobuild "go/build"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"biobuzz/internal/cycle/build"
	"biobuzz/internal/repo"
)

// What a package's tests can see of go/, worked out from the files alone. go test's own cache looks at every file each test ever asked
// about, some of them millions, and that took minutes of processor time.

type pack struct {
	tests bool
	files []string // everything in its folder, and in the ones below that aren't packages
	uses  []string // what it is made of: imports, and files of go/ named in its code
	asks  []string // the same of its tests
}

// go/x, ../x, and ./x as the go command is told it, from go/
var named = regexp.MustCompile(`"((?:go|\.\.?)/[\w/.-]+)"`)

func inTests(f string) bool {
	return strings.HasSuffix(f, "_test.go") || strings.Contains(f, "/testdata/")
}

// by folder: go/jrt
func graph(s *build.Stamp) map[string]*pack {
	packs := map[string]*pack{}
	var files []string
	for p := range s.Files {
		f := strings.TrimPrefix(p, repo.Root()+"/")
		if f == p || f == "go/go.mod" || doc(f) {
			continue
		}
		files = append(files, f)
		if d := path.Dir(f); strings.HasSuffix(f, ".go") && !strings.Contains(d+"/", "/testdata/") && !strings.Contains(d, "/_") {
			if packs[d] == nil {
				packs[d] = &pack{}
			}
			if !packs[d].tests && strings.HasSuffix(f, "_test.go") {
				//one behind a build tag isn't run by go test, so it would never pass
				runs, err := gobuild.Default.MatchFile(repo.Path(d), path.Base(f))
				packs[d].tests = runs || err != nil
			}
		}
	}
	slices.Sort(files)
	home := make([]*pack, len(files))
	found := make([][]string, len(files))
	for i, f := range files {
		d := path.Dir(f)
		for d != "." && packs[d] == nil {
			d = path.Dir(d)
		}
		if home[i] = packs[d]; home[i] != nil {
			home[i].files = append(home[i].files, f)
		}
	}
	build.Parallel(len(files), runtime.NumCPU(), func(i int) {
		if strings.HasSuffix(files[i], ".go") {
			found[i] = mentions(files[i])
		}
	})
	for i, f := range files {
		switch p := home[i]; {
		case p == nil:
		case inTests(f):
			p.asks = append(p.asks, found[i]...)
		default:
			p.uses = append(p.uses, found[i]...)
		}
	}
	return packs
}

func mentions(f string) []string {
	text, err := os.ReadFile(repo.Path(f))
	if err != nil {
		return nil
	}
	var l []string
	if t, err := parser.ParseFile(token.NewFileSet(), "", text, parser.ImportsOnly); err == nil {
		for _, i := range t.Imports {
			if p, ours := strings.CutPrefix(strings.Trim(i.Path.Value, `"`), "biobuzz/"); ours {
				l = append(l, "go/"+p)
			}
		}
	}
	for _, m := range named.FindAllStringSubmatch(string(text), -1) {
		switch n := strings.TrimSuffix(m[1], "/"); {
		case strings.HasPrefix(n, "../"):
			l = append(l, path.Join(path.Dir(f), n))
		case strings.HasPrefix(n, "./"):
			l = append(l, path.Join("go", n))
		default:
			l = append(l, n)
		}
	}
	return l
}

// for each package with tests, a hash of all that counts: another one = its tests have to run
func keys(s *build.Stamp) map[string]string {
	packs := graph(s)
	hash := func(f string) string { return f + " " + s.Files[repo.Path(f)].Hash }
	all := map[string]string{}
	base := s.Files[repo.Path("go/go.mod")].Hash + s.Files[slash(build.GoVersion())].Hash
	for d, p := range packs {
		if !p.tests {
			continue
		}
		use := map[string]bool{}
		for _, f := range p.files {
			use[hash(f)] = true
		}
		done := map[string]bool{d: true}
		todo := append(slices.Clone(p.uses), p.asks...)
		for len(todo) > 0 {
			n := todo[0]
			todo = todo[1:]
			if done[n] {
				continue
			}
			done[n] = true
			if q := packs[n]; q != nil {
				for _, f := range q.files {
					if !inTests(f) {
						use[hash(f)] = true
					}
				}
				todo = append(todo, q.uses...)
				continue
			}
			//a file, or a folder that isn't a package
			for f := range s.Files {
				if f = strings.TrimPrefix(f, repo.Root()+"/"); f == n || strings.HasPrefix(f, n+"/") {
					use[hash(f)] = true
				}
			}
		}
		all["."+strings.TrimPrefix(d, "go")] = build.HashBytes([]byte(base + strings.Join(slices.Sorted(maps.Keys(use)), "\n")))
	}
	return all
}
