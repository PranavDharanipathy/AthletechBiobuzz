package review

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"

	"biobuzz/internal/repo"
)

var defLine = map[string]*regexp.Regexp{
	".go": regexp.MustCompile(`^(?:func(?: \([^)]*\))?|type|var|const) (\w+)`),
	".py": regexp.MustCompile(`^(?:async )?(?:def|class) (\w+)`),
	".js": regexp.MustCompile(`^(?:export )?(?:async )?(?:function|const|let|class) (\w+)`),
	".kt": regexp.MustCompile(`^(?:\w+ )*(?:fun|class|object|interface) (\w+)`),
	".md": regexp.MustCompile(`^#{1,3} (.+)`),
}

type section struct {
	name string
	a, b int
}

func sections(p string, lines []string) (out []section) {
	re := defLine[path.Ext(p)]
	out = []section{{"(top)", 1, len(lines)}}
	if re == nil {
		return
	}
	code := false
	for i, l := range lines {
		if strings.HasPrefix(l, "```") {
			code = !code
		}
		m := re.FindStringSubmatch(l)
		if m == nil || code {
			continue
		}
		a := i + 1
		for a > 1 && path.Ext(p) != ".md" && (strings.HasPrefix(lines[a-2], "//") || strings.HasPrefix(lines[a-2], "#") || strings.HasPrefix(lines[a-2], "@")) {
			a--
		}
		last := &out[len(out)-1]
		if a <= last.a {
			last.name = m[1]
			continue
		}
		last.b = a - 1
		out = append(out, section{m[1], a, len(lines)})
	}
	return
}

var word = regexp.MustCompile(`[A-Za-z_]\w{2,}`)

func (k *packer) plain(p string, d *fileDiff) {
	lines := k.text[p]
	for _, s := range sections(p, lines) {
		//a long stretch with nothing to split on
		for a := s.a; a <= s.b; a += packLines {
			b := min(a+packLines-1, s.b)
			n := changedIn(d, a, b)
			if n == 0 {
				continue
			}
			u := &chunk{file: p, name: s.name, kind: kindOf(p), a: a, b: b, cost: n, defs: map[string]bool{}, uses: map[string]bool{}}
			if path.Ext(p) != ".md" && s.name != "(top)" {
				u.defs[s.name] = true
			}
			for _, l := range lines[a-1 : b] {
				for _, w := range word.FindAllString(l, -1) {
					if !u.defs[w] {
						u.uses[w] = true
					}
				}
			}
			k.units = append(k.units, u)
		}
	}
	//only lines taken away past the end
	if len(lines) == 0 {
		k.units = append(k.units, &chunk{file: p, name: "(emptied)", kind: kindOf(p), cost: d.size(), defs: map[string]bool{}, uses: map[string]bool{}})
	}
}

// what a folder's files define, for the calls out of a function nobody parsed properly
type dirIndex struct {
	defs  map[string]string //name -> "file:line  text"
	lines map[string][]string
}

func (k *packer) dir(p string) *dirIndex { return k.dirs[path.Dir(p)+path.Ext(p)] }

func (k *packer) prepare() {
	want := map[string]string{}
	for _, u := range k.units {
		if e := path.Ext(u.file); e == ".go" || e == ".py" || e == ".js" {
			want[path.Dir(u.file)+e] = u.file
		}
	}
	keys := sorted(func() map[string]bool {
		m := map[string]bool{}
		for w := range want {
			m[w] = true
		}
		return m
	}())
	got := make([]*dirIndex, len(keys))
	each(len(keys), func(i int) {
		x := &dirIndex{map[string]string{}, map[string][]string{}}
		got[i] = x
		p := want[keys[i]]
		list, err := os.ReadDir(repo.Path(path.Dir(p)))
		if err != nil {
			return
		}
		for _, e := range list {
			if e.IsDir() || path.Ext(e.Name()) != path.Ext(p) {
				continue
			}
			b, err := os.ReadFile(repo.Path(path.Dir(p), e.Name()))
			if err != nil {
				continue
			}
			at := path.Dir(p) + "/" + e.Name()
			x.lines[at] = splitLines(string(b))
			for n, l := range x.lines[at] {
				if m := defLine[path.Ext(p)].FindStringSubmatch(l); m != nil && x.defs[m[1]] == "" {
					x.defs[m[1]] = at + ":" + itoa(n+1) + "  " + strings.TrimSuffix(strings.TrimSpace(l), "{")
				}
			}
		}
	})
	for i, key := range keys {
		k.dirs[key] = got[i]
	}
}

type docFile struct {
	path  string
	lines []string
}

func readDocs() ([]docFile, error) {
	paths := []string{"CONTEXT.md", "MISTAKES.md", "REALITY.md", "FTC.md", "ARCHITECTURE.md", "SIMS.md", "AGENTS.md", "DEV_NOTES.md", "TESTING.md"}
	for _, d := range []string{"evolution", repo.TeamCode} {
		err := fs.WalkDir(os.DirFS(repo.Path(d)), ".", func(p string, e fs.DirEntry, err error) error {
			if err == nil && strings.HasSuffix(p, ".md") {
				paths = append(paths, d+"/"+p)
			}
			return err
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	out := make([]docFile, len(paths))
	each(len(paths), func(i int) {
		b, err := os.ReadFile(repo.Path(paths[i]))
		if err == nil {
			out[i] = docFile{paths[i], splitLines(string(b))}
		}
	})
	return out, nil
}

var routeStop = map[string]bool{"teamcode": true, "main": true, "java": true, "firstinspires": true, "systems": true, "tuners": true, "constants": true, "testing": true}

// the same routing as bb check route: the mds next to the file and above it, and CONTEXT.md's rows
func (k *packer) route(p string) (mds, rows []string) {
	have := map[string]bool{}
	for d := path.Dir(p); d != "." && d != "/"; d = path.Dir(d) {
		for _, f := range k.docs {
			if f.path != "" && path.Dir(f.path) == d && !have[f.path] {
				have[f.path] = true
				mds = append(mds, f.path)
			}
		}
	}
	words := routeWords(p)
	for _, f := range k.docs {
		if f.path != "CONTEXT.md" {
			continue
		}
		for _, l := range f.lines {
			c := strings.Split(l, "|")
			if !strings.HasPrefix(l, "|") || len(c) <= 2 {
				continue
			}
			for _, w := range words {
				if strings.Contains(strings.ToLower(c[1]), w) {
					rows = append(rows, strings.TrimSpace(c[1])+" -> "+strings.TrimSpace(c[2]))
					break
				}
			}
		}
	}
	return
}

func routeWords(p string) (out []string) {
	for _, w := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '.' || r == '_' }) {
		if w = strings.ToLower(w); len(w) > 3 && !routeStop[w] {
			out = append(out, w)
		}
	}
	return
}
