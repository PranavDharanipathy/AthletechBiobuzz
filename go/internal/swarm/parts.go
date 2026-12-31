package swarm

import (
	"errors"
	"fmt"
	"go/format"
	"go/scanner"
	"io"
	"os"
	"path"
	"regexp"
	"strings"
)

type part struct {
	id     string
	outer  string
	indent string
	decls  []*member
}

type seg struct {
	lit  string
	part *part
}

// a file as literal text with holes the parts fill
type layout struct {
	rel, lang string
	segs      []seg
	planned   string // hash the file must still have (cut from a plan)
}

func (l *layout) parts() []*part {
	var out []*part
	for _, s := range l.segs {
		if s.part != nil {
			out = append(out, s.part)
		}
	}
	return out
}

func partDir(job, rel string) string { return jobDir(job, "parts", slug(rel)) }

func partPath(job, rel, id string) string {
	return jobDir(job, "parts", slug(rel), id+path.Ext(rel))
}

var (
	partMark = regexp.MustCompile(`(?m)^[ \t]*(?://+|#+|<!--)?[ \t]*@@(part|end)\b[ \t]*([A-Za-z0-9_-]*)[^\n]*(?:\n|$)`)
	partID   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
)

const contractHelp = `the contract is the file itself with signatures instead of bodies, cut by marker lines:
  package, imports, class header, fields ...
  // @@part drive          one agent's part
  void update(double dt);  (Java: ends with ;  Go: func without a body  Python: def line with ...)
  // @@part turret
  ...
  // @@end                 the rest is kept as it is`

func parseContract(rel string, b []byte) (*layout, error) {
	b = []byte(lf(string(b)))
	l := &layout{rel: rel, lang: langOf(rel)}
	marks := partMark.FindAllSubmatchIndex(b, -1)
	if len(marks) == 0 {
		return nil, fmt.Errorf("no @@part line\n%s", contractHelp)
	}
	clean := append([]byte(nil), b...)
	for _, m := range marks {
		for i := m[0]; i < m[1]; i++ {
			if clean[i] != '\n' {
				clean[i] = ' '
			}
		}
	}
	if bad := unbalanced(clean, l.lang); bad != "" {
		return nil, fmt.Errorf("the contract doesn't close: %s\n%s", bad, contractHelp)
	}
	s := scan(clean, l.lang)
	seen := map[string]bool{"contract": true}
	pos := 0
	var open *part
	from := 0
	shut := func(to int) {
		if open == nil {
			return
		}
		s.collect(open, from, to)
		l.segs = append(l.segs, seg{part: open})
		open, pos = nil, to
	}
	for _, m := range marks {
		word, id := string(b[m[2]:m[3]]), string(b[m[4]:m[5]])
		if open == nil {
			l.segs = append(l.segs, seg{lit: string(b[pos:m[0]])})
		}
		shut(m[0])
		pos = m[1]
		if word == "end" {
			continue
		}
		if !partID.MatchString(id) || seen[strings.ToLower(id)] {
			return nil, fmt.Errorf("line %d: a part needs its own name, not %q", lineNo(b, m[0]), id)
		}
		seen[strings.ToLower(id)] = true
		open, from = &part{id: id}, m[1]
	}
	shut(len(b))
	if pos < len(b) {
		l.segs = append(l.segs, seg{lit: string(b[pos:])})
	}
	return l, nil
}

// outermost members inside from..to
func (s *scanned) collect(p *part, from, to int) {
	var down func(ms []*member)
	down = func(ms []*member) {
		for _, m := range ms {
			if m.decl >= from && m.end <= to+1 {
				p.decls = append(p.decls, m)
			} else if m.start < to && m.end > from {
				down(m.kids)
				if m.body > 0 && m.body <= from && to <= m.bodyTo {
					if p.outer == "" || strings.HasPrefix(m.name, p.outer+".") {
						p.outer = m.name
					}
				}
			}
		}
	}
	down(s.members)
	if len(p.decls) > 0 {
		at := lineStart(s.src, p.decls[0].decl)
		p.indent = string(s.src[at:skipSpace(s.src, at, p.decls[0].end)])
	} else if p.outer != "" {
		p.indent = "    "
	}
}

// the slices a plan cut one file into, each as a part that replaces its members
func planLayout(j *jobState, rel string) (*layout, error) {
	b, there, err := readFile(absPath(rel))
	if err != nil {
		return nil, err
	}
	if !there {
		return nil, refuse("%s doesn't exist and job %s has no contract for it (bb swarm parts %s %s --contract < skeleton)\n%s", rel, j.Job, j.Job, rel, contractHelp)
	}
	b = []byte(lf(string(b)))
	s := scan(b, langOf(rel))
	all := s.byKey()
	l := &layout{rel: rel, lang: s.lang}
	type hole struct {
		p        *part
		from, to int
	}
	at := map[int]hole{}
	for _, sl := range j.Slices {
		for _, f := range sl.Files {
			if !samePath(f.Path, rel) || sl.Head {
				continue
			}
			l.planned = f.Hash
			if f.Whole {
				return nil, refuse("job %s gives %s to one slice (%s) whole; there's nothing to weave", j.Job, rel, sl.ID)
			}
			p := &part{id: sl.ID}
			for _, k := range f.Keys {
				m := all[k]
				if m == nil {
					return nil, refuse("%s: %s of slice %s isn't there any more; plan again", rel, k, sl.ID)
				}
				p.decls = append(p.decls, m)
				h := hole{nil, lineStart(b, m.start), m.end}
				if len(p.decls) == 1 {
					h.p = p
				}
				at[h.from] = h
			}
			m := p.decls[0]
			if i := strings.LastIndexByte(m.name, '.'); i > 0 && l.lang != golang && l.lang != markdown {
				p.outer = m.name[:i]
			}
			from := lineStart(b, m.decl)
			p.indent = string(b[from:skipSpace(b, from, m.end)])
		}
	}
	if len(at) == 0 {
		return nil, refuse("job %s has no parts for %s", j.Job, rel)
	}
	pos := 0
	for i := 0; i < len(b); {
		h, ok := at[i]
		if !ok {
			i++
			continue
		}
		if t := string(b[pos:i]); strings.TrimSpace(t) != "" || pos == 0 {
			l.segs = append(l.segs, seg{lit: t})
		}
		if h.p != nil {
			l.segs = append(l.segs, seg{part: h.p})
		}
		i = max(h.to, i+1)
		pos = i
	}
	l.segs = append(l.segs, seg{lit: string(b[pos:])})
	return l, nil
}

func loadLayout(j *jobState, rel string) (*layout, error) {
	b, there, err := readFile(partPath(j.Job, rel, "contract"))
	if err != nil {
		return nil, err
	}
	if there {
		return parseContract(rel, b)
	}
	return planLayout(j, rel)
}

func setContract(job, rel, by string, b []byte) (*layout, error) {
	l, err := parseContract(rel, b)
	if err != nil {
		return nil, err
	}
	return l, withJob(job, by, func() error {
		j, _, err := loadJob(job)
		if err != nil {
			return err
		}
		if j.Made == 0 {
			j.Made = now()
		}
		var keep []slice
		for _, s := range j.Slices {
			if len(s.Files) == 1 && samePath(s.Files[0].Path, rel) {
				if c := j.Claims[s.ID]; c != nil && !c.Done {
					return refuse("%s is being worked on by %s; release it before the contract changes", s.ID, c.By)
				}
				delete(j.Claims, s.ID)
				continue
			}
			keep = append(keep, s)
		}
		j.Slices = keep
		for _, p := range l.parts() {
			if j.slice(p.id) != nil {
				return refuse("job %s already has a slice %s; name the part something else", job, p.id)
			}
			f := sliceFile{Path: rel, Lines: "new"}
			for _, d := range p.decls {
				f.Keys = append(f.Keys, d.key)
				f.Sigs = append(f.Sigs, d.sig)
			}
			j.Slices = append(j.Slices, slice{ID: p.id, Files: []sliceFile{f}})
		}
		if err := writeBytes(partPath(job, rel, "contract"), b); err != nil {
			return err
		}
		return j.save()
	})
}

type fragment struct {
	p       *part
	imports []string
	body    string
	keys    map[string]*member
}

// problems stop a weave, notes don't
func readFragment(l *layout, p *part, b []byte) (f *fragment, problems, notes []string) {
	text := strings.Trim(lf(string(b)), "\n")
	f = &fragment{p: p, keys: map[string]*member{}}
	bad := func(s string, a ...any) { problems = append(problems, "part "+p.id+": "+fmt.Sprintf(s, a...)) }
	if strings.TrimSpace(text) == "" {
		bad("empty")
		return
	}
	if u := unbalanced([]byte(text), l.lang); u != "" {
		bad("doesn't close: %s", u)
		return
	}
	whole := []byte(text)
	ms := scanPart(whole, l.lang, p.outer)
	for i, m := range ms {
		if m.kind != "imports" {
			at := lineStart(whole, m.start)
			if !blankLine(whole[at:m.start]) {
				at = m.start
			}
			text = text[at:]
			break
		}
		if m.kind == "imports" {
			f.imports = append(f.imports, importLines(l.lang, text[m.start:m.end])...)
			if i == len(ms)-1 {
				text = ""
			}
		}
	}
	f.body = strings.TrimRight(text, " \t\n") + "\n"
	if first := strings.TrimLeft(f.body, "\n"); first != "\n" && l.lang != markdown && l.lang != golang {
		f.body = shift(first, p.indent, l.lang)
	}
	byName := map[string]*member{}
	part := &scanned{lang: l.lang, src: whole}
	for _, m := range ms {
		if m.kind == "imports" {
			if m.start > ms[0].end {
				bad("imports go at the top")
			}
			continue
		}
		if base := strings.SplitN(m.key, "#", 2)[0]; base != m.key && part.onlyOnce(m) {
			bad("%s is in it twice", base)
		}
		f.keys[m.key] = m
		byName[m.name] = m
	}
	want := map[string]bool{}
	for _, d := range p.decls {
		want[d.key] = true
		got := f.keys[d.key]
		if got == nil {
			if n := byName[d.name]; n != nil {
				bad("%s: the contract says `%s`, the part has `%s`", d.name, d.sig, n.sig)
			} else {
				bad("%s is missing (contract: `%s`)", d.key, d.sig)
			}
			continue
		}
		if a, b := plainSig(l.lang, d), plainSig(l.lang, got); a != b {
			bad("%s: the contract says `%s`, the part has `%s`", d.key, d.sig, got.sig)
		}
	}
	for _, m := range ms {
		if m.kind != "imports" && !want[m.key] && m.kind != "code" && !strings.HasPrefix(m.sig, "private ") && !(l.lang == golang && strings.ToLower(lastName(m.name)[:1]) == lastName(m.name)[:1]) {
			notes = append(notes, fmt.Sprintf("part %s adds %s", p.id, m.key))
		}
	}
	return
}

// a signature without what callers can't see
func plainSig(lang string, m *member) string {
	if m.kind != "method" {
		return m.kind
	}
	switch lang {
	case java:
		ts := tokens([]byte(m.sig), 0, len(m.sig))
		mods := map[string]bool{}
		i := 0
		for ; i < len(ts) && javaMods[ts[i].s]; i++ {
			mods[ts[i].s] = true
		}
		vis := "package"
		for _, v := range []string{"public", "protected", "private"} {
			if mods[v] {
				vis = v
			}
		}
		if mods["static"] {
			vis += " static"
		}
		p := i
		for p < len(ts) && ts[p].s != "(" {
			p++
		}
		end := closeToken(ts, p)
		out := vis + " " + words(ts[i:p]) + "("
		for _, q := range splitTokens(ts[min(p+1, len(ts)):min(end, len(ts))]) {
			q = skipParamMods(q)
			dims := 0
			for len(q) > 2 && q[len(q)-1].s == "]" && q[len(q)-3].word() {
				q = q[:len(q)-2]
				dims++
			}
			if len(q) > 1 {
				q = q[:len(q)-1]
			}
			out += words(q) + strings.Repeat(" [ ]", dims) + ","
		}
		return out + ")" + words(ts[min(end+1, len(ts)):])
	case golang:
		if t, ok := goTypes(m.sig); ok {
			return t
		}
	}
	return words(tokens([]byte(m.sig), 0, len(m.sig)))
}

func words(ts []token) string {
	var ss []string
	for _, t := range ts {
		ss = append(ss, t.s)
	}
	return strings.Join(ss, " ")
}

type woven struct {
	b        []byte
	problems []string
	notes    []string
	missing  []string
}

func weave(j *jobState, l *layout) (*woven, error) {
	w := &woven{}
	frags := map[*part]*fragment{}
	owner := map[string]string{}
	var imports []string
	for _, p := range l.parts() {
		b, there, err := readFile(partPath(j.Job, l.rel, p.id))
		if err != nil {
			return nil, err
		}
		if !there {
			w.missing = append(w.missing, p.id)
			continue
		}
		f, bad, notes := readFragment(l, p, b)
		w.problems = append(w.problems, bad...)
		w.notes = append(w.notes, notes...)
		frags[p] = f
		imports = append(imports, f.imports...)
		for k, m := range f.keys {
			if m.kind == "code" || m.kind == "init" || l.lang == golang && (m.name == "init" || m.name == "_") {
				continue
			}
			if o, dup := owner[k]; dup {
				w.problems = append(w.problems, fmt.Sprintf("%s is in part %s and part %s", k, o, p.id))
			}
			owner[k] = p.id
		}
	}
	if len(w.missing) > 0 || len(w.problems) > 0 {
		return w, nil
	}
	var b strings.Builder
	type from struct {
		line int
		id   string
	}
	var froms []from
	line := 1
	put := func(t, id string) {
		froms = append(froms, from{line, id})
		b.WriteString(t)
		line += strings.Count(t, "\n")
	}
	for i, s := range l.segs {
		if s.part == nil {
			t := s.lit
			if i == 0 {
				var bad []string
				t, bad = addImports(l.lang, t, imports)
				w.problems = append(w.problems, bad...)
			}
			if i > 0 && l.segs[i-1].part != nil {
				if strings.TrimSpace(t) == "" {
					continue
				}
				if l.lang == java || l.lang == kotlin {
					t = strings.TrimLeft(t, "\n")
				}
				if !strings.HasPrefix(strings.TrimSpace(t), "}") && !strings.HasPrefix(t, "\n") {
					t = "\n" + t
				}
			}
			put(t, "")
			continue
		}
		f := frags[s.part]
		t := f.body
		if so := b.String(); so != "" && !strings.HasSuffix(so, "\n\n") {
			t = "\n" + t
			if !strings.HasSuffix(so, "\n") {
				t = "\n" + t
			}
		}
		put(t, s.part.id)
	}
	where := func(n int) string {
		id := ""
		at := 1
		for _, f := range froms {
			if f.line <= n {
				id, at = f.id, f.line
			}
		}
		if id == "" {
			return fmt.Sprintf("line %d", n)
		}
		return fmt.Sprintf("line %d (part %s, about its line %d)", n, id, n-at+1)
	}
	w.b = []byte(b.String())
	if u := unbalanced(w.b, l.lang); u != "" {
		w.problems = append(w.problems, "woven file: "+u)
	}
	if l.lang == golang {
		w.dropUnused()
		out, err := format.Source(w.b)
		var es scanner.ErrorList
		if errors.As(err, &es) {
			for _, e := range es {
				w.problems = append(w.problems, where(e.Pos.Line)+": "+e.Msg)
			}
		} else if err != nil {
			w.problems = append(w.problems, err.Error())
		} else {
			w.b = out
		}
	}
	if l.lang != markdown {
		s := scan(w.b, l.lang)
		s.walk(func(m *member) {
			if i := strings.LastIndexByte(m.key, '#'); i > 0 && s.onlyOnce(m) && owner[m.key[:i]] != "" {
				w.problems = append(w.problems, fmt.Sprintf("%s: %s is there twice (in the contract's own text too?)", where(lineNo(w.b, m.decl)), m.key[:i]))
			}
		})
	}
	return w, nil
}

func (w *woven) write(j *jobState, l *layout, by string, over bool) ([]hunk, error) {
	if len(w.missing) > 0 || len(w.problems) > 0 {
		return nil, refuse("not woven")
	}
	_, _, hs, err := commit(l.rel, commitOpts{by: by, job: j.Job, kind: "weave", whole: true, ownJobOK: true}, func(c *current) (change, error) {
		if c.there && !over {
			h := hash(c.b)
			ok := h == l.planned
			es, err := readJournal(j.Job)
			if err != nil {
				return change{}, err
			}
			for _, e := range es {
				ok = ok || e.Kind == "weave" && e.After == h && samePath(e.File, l.rel)
			}
			if !ok && l.planned == "" {
				return change{}, refuse("%s is there already and this job didn't weave it; --over replaces it", l.rel)
			}
			if !ok {
				return change{}, refuse("%s changed since the plan%s; plan again, or --over", l.rel, whoLeft(l.rel, h, ""))
			}
		}
		b := w.b
		if c.there && eol(c.b) == "\r\n" {
			b = []byte(toEol(string(b), "\r\n"))
		}
		return change{b: b}, nil
	})
	return hs, err
}

func printParts(out io.Writer, j *jobState, l *layout) (missing int) {
	fmt.Fprintf(out, "%s: %d parts\n", l.rel, len(l.parts()))
	for _, p := range l.parts() {
		f := partPath(j.Job, l.rel, p.id)
		st := "not in"
		b, there, err := readFile(f)
		if err != nil {
			st = err.Error()
		} else if there {
			_, bad, _ := readFragment(l, p, b)
			st = "in"
			if len(bad) > 0 {
				st = "in, but: " + strings.Join(bad, "; ")
			}
		}
		if !there {
			missing++
		}
		who := ""
		if c := j.Claims[p.id]; c != nil {
			who = "  " + c.By
		}
		fmt.Fprintf(out, "\n%s%s: %s\n", p.id, who, st)
		for _, d := range p.decls {
			fmt.Fprintf(out, "    %s\n", d.sig)
		}
		fmt.Fprintf(out, "  %s\n", f)
	}
	fmt.Fprintf(out, "\na part is plain %s: its imports first, then its members. Send it: bb swarm parts %s %s --put <part> --by <name> < text; then the lead: bb swarm weave %s %s\n", l.lang, j.Job, l.rel, j.Job, l.rel)
	return missing
}

func putPart(j *jobState, l *layout, id, by string, b []byte) ([]string, error) {
	for _, p := range l.parts() {
		if !strings.EqualFold(p.id, id) {
			continue
		}
		if other := j.heldBy(p.id, by); other != "" {
			return nil, refuse("part %s is %s's", p.id, other)
		}
		_, bad, notes := readFragment(l, p, b)
		if len(bad) > 0 {
			return nil, refuse("%s\nnot taken; fix it and send it again", strings.Join(bad, "\n"))
		}
		if err := os.MkdirAll(partDir(j.Job, l.rel), 0o755); err != nil {
			return nil, err
		}
		return notes, writeBytes(partPath(j.Job, l.rel, p.id), b)
	}
	return nil, refuse("no part %s in %s", id, l.rel)
}
