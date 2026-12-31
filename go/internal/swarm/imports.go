package swarm

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	gotoken "go/token"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// a Go signature without parameter names, so a part may name them as it likes
func goTypes(sig string) (string, bool) {
	fs := gotoken.NewFileSet()
	f, err := parser.ParseFile(fs, "", "package p\n"+sig, parser.SkipObjectResolution)
	if err != nil || len(f.Decls) != 1 {
		return "", false
	}
	d, ok := f.Decls[0].(*ast.FuncDecl)
	if !ok {
		return "", false
	}
	text := func(n ast.Node) string {
		var b bytes.Buffer
		printer.Fprint(&b, fs, n)
		return squash(b.Bytes())
	}
	list := func(fl *ast.FieldList, names bool) string {
		if fl == nil {
			return ""
		}
		var out []string
		for _, x := range fl.List {
			t := text(x.Type)
			if names {
				for _, n := range x.Names {
					out = append(out, n.Name+" "+t)
				}
				continue
			}
			for range max(1, len(x.Names)) {
				out = append(out, t)
			}
		}
		return strings.Join(out, ", ")
	}
	return fmt.Sprintf("func (%s) %s[%s](%s) (%s)", list(d.Recv, false), d.Name.Name, list(d.Type.TypeParams, true), list(d.Type.Params, false), list(d.Type.Results, false)), true
}

var goSpec = regexp.MustCompile("(?m)^[ \t]*(?:import[ \t]+)?((?:[\\w.]+[ \t]+)?(?:\"[^\"\n]+\"|`[^`\n]+`))")

// one import a string, package lines and comments dropped
func importLines(lang, text string) []string {
	var out []string
	b := []byte(text)
	switch lang {
	case golang:
		for _, g := range goSpec.FindAllStringSubmatch(dropComments(b, lang), -1) {
			out = append(out, strings.Join(strings.Fields(g[1]), " "))
		}
	case java, kotlin:
		m := mask(b, lang)
		for _, line := range bytes.FieldsFunc(m, func(r rune) bool { return r == ';' || r == '\n' && lang == kotlin }) {
			if t := squash(line); strings.HasPrefix(t, "import ") {
				if lang == java {
					t += ";"
				}
				out = append(out, t)
			}
		}
	case python:
		s := &scanned{lang: lang, src: b, mask: mask(b, lang)}
		ls := s.pyLines(0, len(b))
		for i, l := range ls {
			end := len(b)
			if i+1 < len(ls) {
				end = ls[i+1].at
			}
			t := strings.NewReplacer("(", " ", ")", " ", "\\", " ").Replace(string(s.mask[l.at:end]))
			t = strings.TrimSuffix(strings.Join(strings.Fields(t), " "), ",")
			if from, names, ok := strings.Cut(t, " import "); ok && strings.HasPrefix(t, "from ") {
				for _, n := range strings.Split(names, ",") {
					out = append(out, from+" import "+strings.TrimSpace(n))
				}
			} else if names, ok := strings.CutPrefix(t, "import "); ok {
				for _, n := range strings.Split(names, ",") {
					out = append(out, "import "+strings.TrimSpace(n))
				}
			}
		}
	}
	return out
}

// comments gone, strings kept
func dropComments(b []byte, lang string) string {
	m := mask(b, lang)
	out := append([]byte(nil), b...)
	for i := 0; i < len(b); i++ {
		if b[i] == m[i] || b[i] != '/' {
			if q := b[i]; (q == '"' || q == '`') && m[i] == ' ' {
				for i++; i < len(b) && b[i] != q && b[i] != '\n'; i++ {
				}
			}
			continue
		}
		for ; i < len(b) && b[i] != m[i]; i++ {
			out[i] = ' '
			if i+2 < len(b) && b[i] == '*' && b[i+1] == '/' {
				out[i+1] = ' '
				i++
				break
			}
		}
	}
	return string(out)
}

var goVersion = regexp.MustCompile(`^v[0-9]+$`)

// what the code calls it: the alias or the package's likely name
func importName(lang, line string) string {
	switch lang {
	case golang:
		if a, _, ok := strings.Cut(line, " "); ok {
			return a
		}
		p := strings.Trim(line, "\"`")
		b := path.Base(p)
		if goVersion.MatchString(b) && path.Dir(p) != "." {
			b = path.Base(path.Dir(p))
		}
		return b
	case java:
		t := strings.TrimSuffix(line, ";")
		if strings.HasPrefix(t, "import static ") {
			return "" // overloads of one name may come from two classes
		}
		return t[strings.LastIndexAny(t, ". ")+1:]
	}
	if _, a, ok := strings.Cut(line, " as "); ok {
		return a
	}
	t := line[strings.LastIndexByte(line, ' ')+1:]
	if lang == kotlin {
		return t[strings.LastIndexByte(t, '.')+1:]
	}
	if strings.HasPrefix(line, "import ") { // import os.path binds os, twice is fine
		return ""
	}
	return t
}

// the head of the file with the imports the parts need added to its own
func addImports(lang, t string, imports []string) (string, []string) {
	if lang == markdown || lang == plain || len(imports) == 0 {
		return t, nil
	}
	head := []byte(t)
	s := scan(head, lang)
	at, had := -1, []string{}
	for _, m := range s.members {
		if m.kind == "imports" {
			at = m.end
			had = append(had, importLines(lang, string(head[m.start:m.end]))...)
		}
	}
	have := map[string]bool{}
	name := map[string]string{}
	stars := map[string]bool{}
	for _, l := range had {
		have[l] = true
		name[importName(lang, l)] = l
		if p, ok := strings.CutSuffix(l, ".*;"); ok {
			stars[p] = true
		}
	}
	var fresh, bad []string
	for _, l := range imports {
		if have[l] {
			continue
		}
		have[l] = true
		if i := strings.LastIndexByte(l, '.'); lang == java && i > 0 && stars[l[:i]] {
			continue
		}
		n := importName(lang, l)
		if o := name[n]; o != "" && n != "*" && n != "" && n != "_" && n != "." {
			bad = append(bad, fmt.Sprintf("two imports are called %s: %s and %s", n, o, l))
			continue
		}
		name[n] = l
		fresh = append(fresh, l)
	}
	if len(bad) > 0 || len(fresh) == 0 {
		return t, bad
	}
	if lang == golang {
		return goImports(t, had, fresh)
	}
	sort.Strings(fresh)
	add := strings.Join(fresh, "\n") + "\n"
	if at < 0 {
		// before the first thing that is code; a python docstring stays first
		at = 0
		if lang == python {
			at = pyDocEnd(head)
		} else if len(s.members) > 0 {
			at = lineStart(head, s.members[0].start)
		}
		return t[:at] + add + "\n" + t[at:], nil
	}
	if strings.HasPrefix(fresh[0], "from __future__") && lang == python {
		return t, []string{"from __future__ imports go in the contract's own head"}
	}
	before := t[:at]
	if !strings.HasSuffix(before, "\n") {
		before += "\n"
	}
	if len(had) == 0 { // only a package line
		add = "\n" + add
	}
	return before + add + t[at:], nil
}

// past the leading comments and the docstring
func pyDocEnd(b []byte) int {
	m := &masker{src: b, out: append([]byte(nil), b...), lang: python}
	for {
		m.i = skipSpace(b, m.i, len(b))
		switch {
		case m.i >= len(b):
			return len(b)
		case b[m.i] == '#':
			m.line()
		case m.at(`"""`) || m.at("'''"):
			m.quoted(string(b[m.i:m.i+3]), true)
			return lineEnd(b, m.i)
		case b[m.i] == '"' || b[m.i] == '\'':
			m.quoted(string(b[m.i]), true)
			return lineEnd(b, m.i)
		default:
			return lineStart(b, m.i)
		}
	}
}

func goImports(t string, had, fresh []string) (string, []string) {
	fs := gotoken.NewFileSet()
	f, err := parser.ParseFile(fs, "", t, parser.ImportsOnly|parser.ParseComments)
	if err != nil {
		return t, []string{"the contract's head: " + err.Error()}
	}
	off := func(p gotoken.Pos) int { return fs.Position(p).Offset }
	from, to := -1, off(f.Name.End())
	clean := true
	for _, d := range f.Decls {
		if from < 0 {
			from = off(d.Pos())
		}
		to = off(d.End())
	}
	for _, c := range f.Comments {
		clean = clean && (from < 0 || off(c.End()) <= from || off(c.Pos()) >= to)
	}
	for _, l := range had {
		clean = clean && !strings.Contains(l, `"C"`)
	}
	all := append(append([]string(nil), had...), fresh...)
	if !clean {
		all = fresh
	}
	var std, own []string
	for _, l := range all {
		p := strings.Trim(l[strings.LastIndexByte(l, ' ')+1:], "\"`")
		if first, _, _ := strings.Cut(p, "/"); strings.Contains(first, ".") || first == "biobuzz" {
			own = append(own, l)
		} else {
			std = append(std, l)
		}
	}
	block := "import (\n"
	for i, g := range [][]string{std, own} {
		sort.Slice(g, func(a, b int) bool {
			return g[a][strings.LastIndexByte(g[a], ' ')+1:] < g[b][strings.LastIndexByte(g[b], ' ')+1:]
		})
		if i > 0 && len(std) > 0 && len(own) > 0 {
			block += "\n"
		}
		for _, l := range g {
			block += "\t" + l + "\n"
		}
	}
	block += ")"
	if from < 0 || !clean {
		return t[:to] + "\n\n" + block + t[to:], nil
	}
	return t[:from] + block + t[to:], nil
}

// a part may list an import it ended up not using; Go would refuse the file for it
func (w *woven) dropUnused() {
	fs := gotoken.NewFileSet()
	f, err := parser.ParseFile(fs, "", w.b, parser.SkipObjectResolution)
	if err != nil {
		return
	}
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := s.X.(*ast.Ident); ok {
				used[x.Name] = true
			}
		}
		return true
	})
	type cut struct{ from, to int }
	var cuts []cut
	for _, im := range f.Imports {
		p, err := strconv.Unquote(im.Path.Value)
		if err != nil {
			continue
		}
		l := im.Path.Value
		if im.Name != nil {
			l = im.Name.Name + " " + l
		}
		n := importName(golang, l)
		first, _, _ := strings.Cut(p, "/")
		// someone else's package can be called anything
		if n == "_" || n == "." || p == "C" || used[n] || im.Name == nil && strings.Contains(first, ".") {
			continue
		}
		from, to := lineStart(w.b, fs.Position(im.Pos()).Offset), lineEnd(w.b, fs.Position(im.End()).Offset)
		if im.Doc != nil || im.Comment != nil {
			continue
		}
		cuts = append(cuts, cut{from, to})
		w.notes = append(w.notes, "nothing uses the import "+l+"; left out")
	}
	for i := len(cuts) - 1; i >= 0; i-- {
		line := strings.TrimSpace(string(w.b[cuts[i].from:cuts[i].to]))
		if i < len(cuts)-1 && cuts[i].from == cuts[i+1].from || strings.Contains(line, ";") {
			continue
		}
		w.b = append(append([]byte(nil), w.b[:cuts[i].from]...), w.b[cuts[i].to:]...)
	}
	if s := scan(w.b, golang); len(s.members) > 0 && s.members[0].kind == "imports" && len(cuts) > 0 {
		h := s.members[0]
		w.b = append(append(append([]byte(nil), w.b[:h.start]...), emptyImports.ReplaceAll(w.b[h.start:h.end], nil)...), w.b[h.end:]...)
	}
}

var emptyImports = regexp.MustCompile(`(?m)^import \(\s*\)\n?`)
