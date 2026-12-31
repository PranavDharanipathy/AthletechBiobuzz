package review

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"biobuzz/internal/repo"
)

// one run of changed lines: n lines from line a of the new file, old = what was there
type hunk struct {
	a, n     int
	oldA     int
	old, new []string
}

type fileDiff struct {
	path, from     string
	hunks          []hunk
	added, deleted bool
	binary         bool
}

func (d *fileDiff) size() int {
	n := 0
	for _, h := range d.hunks {
		n += len(h.old) + len(h.new)
	}
	return n
}

func (d *fileDiff) touches(a, b int) bool {
	for _, h := range d.hunks {
		if h.n == 0 {
			if h.a >= a && h.a < b {
				return true
			}
		} else if h.a <= b && h.a+h.n-1 >= a {
			return true
		}
	}
	return false
}

type diffSet struct {
	base  string
	files map[string]*fileDiff
}

func (d *diffSet) paths() []string {
	out := make([]string, 0, len(d.files))
	for p := range d.files {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func gitErr(args ...string) (string, error) {
	out, err := repo.Git(args...)
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
}

// the working tree against base, new files included
func readDiff(base string, only []string) (*diffSet, error) {
	if strings.HasPrefix(base, "-") {
		return nil, fmt.Errorf("bad base %q", base)
	}
	tail := append([]string{"--"}, only...)
	var text, loose string
	var err1, err2 error
	each(2, func(i int) {
		if i == 0 {
			text, err1 = gitErr(append([]string{"-c", "core.quotepath=off", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "-U0", "-M", base}, tail...)...)
		} else {
			loose, err2 = gitErr(append([]string{"-c", "core.quotepath=off", "ls-files", "--others", "--exclude-standard"}, tail...)...)
		}
	})
	if err1 != nil {
		return nil, err1
	}
	if err2 != nil {
		return nil, err2
	}
	d := &diffSet{base: base, files: parseDiff(text)}
	paths := strings.Split(strings.TrimSpace(loose), "\n")
	fresh := make([]*fileDiff, len(paths))
	each(len(paths), func(i int) {
		p := strings.Trim(paths[i], `"`)
		if p == "" {
			return
		}
		f := &fileDiff{path: p, added: true}
		fresh[i] = f
		st, err := os.Stat(repo.Path(p))
		if err != nil || st.Size() > 1<<20 || !isText(p) {
			f.binary = true
			return
		}
		b, err := os.ReadFile(repo.Path(p))
		if err != nil || strings.IndexByte(string(b[:min(len(b), 4096)]), 0) >= 0 {
			f.binary = true
			return
		}
		l := splitLines(string(b))
		f.hunks = []hunk{{a: 1, n: len(l), new: l}}
	})
	for _, f := range fresh {
		if f != nil {
			d.files[f.path] = f
		}
	}
	return d, nil
}

func splitLines(s string) []string {
	return strings.Split(strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), "\n")
}

func isText(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".java", ".kt", ".kts", ".gradle", ".go", ".s", ".py", ".js", ".html", ".css", ".md", ".txt", ".xml", ".json", ".properties", ".sh", ".cmd", ".yml", ".yaml", ".mod", ".toml", ".pp", ".gitignore", ".ps1", "":
		return true
	}
	return false
}

func parseDiff(text string) map[string]*fileDiff {
	out := map[string]*fileDiff{}
	var f *fileDiff
	var h *hunk
	left, right := 0, 0
	for _, l := range strings.Split(text, "\n") {
		if h != nil && (left > 0 || right > 0) {
			switch {
			case strings.HasPrefix(l, "-"):
				h.old = append(h.old, strings.TrimSuffix(l[1:], "\r"))
				left--
				continue
			case strings.HasPrefix(l, "+"):
				h.new = append(h.new, strings.TrimSuffix(l[1:], "\r"))
				right--
				continue
			}
		}
		switch {
		case strings.HasPrefix(l, "diff --git "):
			f, h = &fileDiff{}, nil
			//no ---/+++ lines on renames without edits and on binaries
			if i := strings.LastIndex(l, " b/"); i > 0 {
				f.path = l[i+3:]
				out[f.path] = f
			}
		case f == nil:
		case strings.HasPrefix(l, "new file"):
			f.added = true
		case strings.HasPrefix(l, "deleted file"):
			f.deleted = true
		case strings.HasPrefix(l, "rename from "):
			f.from = l[12:]
		case strings.HasPrefix(l, "Binary files"):
			f.binary = true
		case strings.HasPrefix(l, "@@ "):
			w := strings.Fields(l)
			oa, on := span(w[1][1:])
			na, nn := span(w[2][1:])
			f.hunks = append(f.hunks, hunk{a: na, n: nn, oldA: oa})
			h = &f.hunks[len(f.hunks)-1]
			left, right = on, nn
		}
	}
	return out
}

func span(s string) (int, int) {
	a, n, ok := strings.Cut(s, ",")
	x, _ := strconv.Atoi(a)
	if !ok {
		return x, 1
	}
	y, _ := strconv.Atoi(n)
	return x, y
}

// a path typed anywhere: absolute, from the current folder, from the repo, or just the class name
func (p *program) resolveFile(s string) (string, error) {
	s = filepath.ToSlash(s)
	root := repo.Root() + "/"
	if len(s) > len(root) && strings.EqualFold(s[:len(root)], root) {
		s = s[len(root):]
	}
	var hits []string
	for _, f := range p.files {
		if f.path == s || strings.HasSuffix(f.path, "/"+s) || strings.HasSuffix(f.path, "/"+s+".java") {
			hits = append(hits, f.path)
		}
	}
	switch len(hits) {
	case 0:
		return "", fmt.Errorf("no Java file %s in %s", s, srcRoot)
	case 1:
		return hits[0], nil
	}
	return "", fmt.Errorf("%s is more than one file: %s", s, strings.Join(hits, ", "))
}
