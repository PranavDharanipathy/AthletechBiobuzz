package swarm

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type edit struct {
	Old    string `json:"old"`
	New    string `json:"new"`
	OldS   string `json:"old_string"` // the Edit tool's names work too
	NewS   string `json:"new_string"`
	Append string `json:"append"`
	All    bool   `json:"all"`
	block  bool
}

const editHelp = `stdin is JSON: [{"old": "...", "new": "..."}, {"append": "..."}]   ("all": true replaces every copy)
or blocks, no escaping needed (add the same #tag to all three marks when the text itself has such lines):
@@old
exact current text
@@new
text to put there
@@end
@@append
text for the end of the file
@@end`

func parseEdits(in []byte) ([]edit, error) {
	in = bytes.TrimPrefix(in, []byte("\xef\xbb\xbf"))
	t := bytes.TrimSpace(in)
	if len(t) == 0 {
		return nil, fmt.Errorf("no edits on stdin\n%s", editHelp)
	}
	if t[0] == '[' || t[0] == '{' {
		return jsonEdits(t)
	}
	return blockEdits(string(in))
}

func jsonEdits(t []byte) ([]edit, error) {
	strict := func(v any) error {
		d := json.NewDecoder(bytes.NewReader(t))
		d.DisallowUnknownFields()
		if err := d.Decode(v); err != nil {
			return err
		}
		if d.More() {
			return errors.New("more text after the JSON")
		}
		return nil
	}
	var es []edit
	var err error
	if t[0] == '[' {
		err = strict(&es)
	} else {
		var o struct {
			Edits []edit `json:"edits"`
			edit
		}
		if err = strict(&o); err == nil {
			es = o.Edits
			if es == nil {
				es = []edit{o.edit}
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("bad edit JSON: %w\n%s", err, editHelp)
	}
	for i := range es {
		if es[i].Old == "" {
			es[i].Old = es[i].OldS
		}
		if es[i].New == "" {
			es[i].New = es[i].NewS
		}
	}
	return es, nil
}

func blockEdits(in string) ([]edit, error) {
	var out []edit
	lines := strings.SplitAfter(in, "\n")
	bare := func(i int) string { return strings.TrimRight(lines[i], " \t\r\n") }
	upTo := func(i int, mark string) (string, int, error) {
		var b strings.Builder
		for ; i < len(lines); i++ {
			if bare(i) == mark {
				t := strings.TrimSuffix(b.String(), "\n")
				return strings.TrimSuffix(t, "\r"), i + 1, nil
			}
			b.WriteString(lines[i])
		}
		return "", i, fmt.Errorf("edit %d has no %s line", len(out)+1, mark)
	}
	for i := 0; i < len(lines); {
		head, tag, _ := strings.Cut(bare(i), "#")
		if tag != "" {
			tag = "#" + tag
		}
		e := edit{block: true}
		var err error
		switch head {
		case "":
			if tag != "" {
				return nil, fmt.Errorf("line %d: expected @@old or @@append, got %q\n%s", i+1, bare(i), editHelp)
			}
			i++
			continue
		case "@@old":
			if e.Old, i, err = upTo(i+1, "@@new"+tag); err == nil {
				e.New, i, err = upTo(i, "@@end"+tag)
			}
		case "@@append":
			e.Append, i, err = upTo(i+1, "@@end"+tag)
			e.Append += "\n"
		default:
			err = fmt.Errorf("line %d: expected @@old or @@append, got %q", i+1, bare(i))
		}
		if err != nil {
			return nil, fmt.Errorf("%w\n%s", err, editHelp)
		}
		out = append(out, e)
	}
	return out, nil
}

func lf(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// the file's own line ends
func eol(b []byte) string {
	if n := bytes.Count(b, []byte("\r\n")); n > 0 && n*2 >= bytes.Count(b, []byte("\n")) {
		return "\r\n"
	}
	return "\n"
}

func toEol(s, end string) string {
	s = lf(s)
	if end == "\r\n" {
		s = strings.ReplaceAll(s, "\n", end)
	}
	return s
}

type spot struct {
	at, to int
	text   string
	n      int
}

// every edit is found in the file as it is now, so their order doesn't matter
func (c *current) apply(es []edit) (change, error) {
	src := string(c.b)
	end := eol(c.b)
	var spots []spot
	var bad []string
	for i, e := range es {
		n := i + 1
		if e.Append != "" {
			t := toEol(e.Append, end)
			if len(src) > 0 && !strings.HasSuffix(src, "\n") {
				t = end + t
			}
			spots = append(spots, spot{len(src), len(src), t, n})
			if e.Old == "" && e.New == "" {
				continue
			}
		}
		if e.Old == "" {
			if len(src) > 0 {
				bad = append(bad, fmt.Sprintf("edit %d has no old text and %s isn't empty (use append)", n, c.rel))
				continue
			}
			t := e.New
			if e.block {
				t += "\n"
			}
			spots = append(spots, spot{0, 0, t, n})
			continue
		}
		if !c.there {
			return change{}, refuse("%s doesn't exist", c.rel)
		}
		old, text := e.Old, e.New
		if end == "\r\n" || !strings.Contains(src, old) {
			old, text = toEol(old, end), toEol(text, end)
		}
		at := allOf(src, old)
		if len(at) == 0 {
			bad = append(bad, c.lost(n, old, text))
			continue
		}
		if len(at) > 1 && !e.All {
			var ls []string
			for _, a := range at {
				ls = append(ls, fmt.Sprint(lineNo(c.b, a)))
			}
			bad = append(bad, fmt.Sprintf("edit %d: the old text is there %d times (lines %s); add lines around it until it's unique", n, len(at), strings.Join(ls, ", ")))
			continue
		}
		for _, a := range at {
			to := a + len(old)
			// a block of whole lines replaced by nothing takes its last line end with it
			if e.block && text == "" && (a == 0 || src[a-1] == '\n') && strings.HasPrefix(src[to:], end) {
				to += len(end)
			}
			spots = append(spots, spot{a, to, text, n})
		}
	}
	sort.SliceStable(spots, func(i, k int) bool { return spots[i].at < spots[k].at })
	for i := 1; i < len(spots); i++ {
		if spots[i].at < spots[i-1].to {
			bad = append(bad, fmt.Sprintf("edits %d and %d change the same text; make them one", spots[i-1].n, spots[i].n))
		}
	}
	if len(bad) > 0 {
		return change{}, refuse("%s: nothing was written\n%s", c.rel, strings.Join(bad, "\n"))
	}
	var b strings.Builder
	pos := 0
	for _, s := range spots {
		b.WriteString(src[pos:s.at])
		b.WriteString(s.text)
		pos = s.to
	}
	b.WriteString(src[pos:])
	return change{b: []byte(b.String())}, nil
}

func allOf(s, sub string) []int {
	var out []int
	for i := 0; ; {
		k := strings.Index(s[i:], sub)
		if k < 0 {
			return out
		}
		out = append(out, i+k)
		i += k + 1
	}
}

// why the old text isn't there, with what is
func (c *current) lost(n int, old, text string) string {
	head := fmt.Sprintf("edit %d: the old text isn't in the file now", n)
	if at := allOf(string(c.b), text); len(at) == 1 && strings.TrimSpace(text) != "" {
		return fmt.Sprintf("%s, but the new text already is (line %d): done before?", head, lineNo(c.b, at[0]))
	}
	want := strings.Split(strings.TrimRight(lf(old), "\n"), "\n")
	have := strings.Split(lf(string(c.b)), "\n")
	weight := func(s string) int { return min(len(s), 40) + 1 }
	best, at, exact := 0, 0, 0
	for i := range have {
		score, same := 0, 0
		for k := 0; k < len(want) && i+k < len(have); k++ {
			a, b := strings.TrimSpace(want[k]), strings.TrimSpace(have[i+k])
			if a == "" || b == "" {
				continue
			}
			if a == b {
				score += 2 * weight(a)
				if want[k] == have[i+k] {
					same++
				}
			} else if p, s := common(a, b); (p+s)*2 > len(a) {
				score += min(p+s, 40)
			}
		}
		if score > best {
			best, at, exact = score, i, same
		}
	}
	if best == 0 {
		return head + ", and nothing like it is"
	}
	full, lines := 0, 0
	for _, w := range want {
		if w = strings.TrimSpace(w); w != "" {
			full += 2 * weight(w)
			lines++
		}
	}
	why := ". Closest now"
	if best == full && exact < lines {
		why = ": only the spaces differ. Now"
	}
	return head + why + c.lastTouch(at+1, at+len(want)) + ":\n" + around(have, at, at+len(want))
}

func around(have []string, from, to int) string {
	var b strings.Builder
	for i := max(0, from-3); i < min(len(have), min(to, from+60)+3); i++ {
		mark := " "
		if i >= from && i < to {
			mark = ">"
		}
		fmt.Fprintf(&b, "%s%5d\t%s\n", mark, i+1, have[i])
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func (c *current) lastTouch(from, to int) string {
	out := ""
	c.walk(func(m *member) {
		a, z := c.lines(m)
		if t := c.st.Members[m.key]; t != nil && t.By != "" && len(m.kids) == 0 && a <= to && z >= from {
			out = fmt.Sprintf(" (%s was changed by %s %s)", m.key, t.By, ago(t.At))
		}
	})
	return out
}

func (c *current) find(name string) (*member, error) {
	want := strings.ReplaceAll(name, " ", "")
	params := strings.ContainsAny(want, "(#")
	var hits []*member
	c.walk(func(m *member) {
		full := strings.ReplaceAll(m.name, " ", "")
		if params {
			full = strings.ReplaceAll(m.key, " ", "")
		}
		hit := full == want || strings.HasSuffix(full, "."+want)
		if !hit && m.kind == "field" { // "a" finds the field "a,b"
			for _, one := range strings.Split(full[strings.LastIndexByte(full, '.')+1:], ",") {
				hit = hit || one == want
			}
		}
		if hit {
			hits = append(hits, m)
		}
	})
	if len(hits) == 1 {
		return hits[0], nil
	}
	var ks []string
	if len(hits) == 0 {
		c.walk(func(m *member) { ks = append(ks, m.key) })
		return nil, refuse("%s has no member %s. It has: %s", c.rel, name, strings.Join(ks, ", "))
	}
	for _, m := range hits {
		a, _ := c.lines(m)
		ks = append(ks, fmt.Sprintf("%s (line %d)", m.key, a))
	}
	return nil, refuse("%s: %s could be %s", c.rel, name, strings.Join(ks, " or "))
}

func (c *current) replaceMember(name, was, by string, text []byte) (change, error) {
	if !c.there {
		return change{}, refuse("%s doesn't exist", c.rel)
	}
	m, err := c.find(name)
	if err != nil {
		return change{}, err
	}
	if err := c.stillWhatTheySaw(m, was, by); err != nil {
		return change{}, err
	}
	end := eol(c.b)
	t := strings.Trim(toEol(string(text), end), "\r\n")
	if strings.TrimSpace(t) == "" {
		return change{}, refuse("no text on stdin; delete a member with edit")
	}
	if bad := unbalanced([]byte(t), c.lang); bad != "" {
		return change{}, refuse("the new %s doesn't close: %s (lines of your text)", m.key, bad)
	}
	outer := ""
	if i := strings.LastIndexByte(m.name, '.'); i > 0 && c.lang != golang && c.lang != markdown {
		outer = m.name[:i]
	}
	from := lineStart(c.b, m.decl)
	t = shift(t, string(c.b[from:skipSpace(c.b, from, m.end)]), c.lang)
	got := scanPart([]byte(t), c.lang, outer)
	if len(got) == 0 {
		return change{}, refuse("the text on stdin has no member in it")
	}
	if n := len(got); n > 1 {
		return change{}, refuse("the text on stdin has %d members (%s, %s, ...); replace-member takes one, add others with edit", n, got[0].key, got[1].key)
	}
	mine, theirs := got[0].name, m.name
	if c.lang == markdown {
		theirs = strings.TrimLeft(m.sig, "# ")
	}
	if mine != theirs {
		return change{}, refuse("the text on stdin is %s, not %s; rename with edit", mine, theirs)
	}
	// a text without a comment of its own keeps the old comment
	if got[0].start < got[0].decl {
		from = lineStart(c.b, m.start)
	}
	if !blankLine(c.b[from:max(from, m.start)]) {
		from = m.start
	}
	if c.b[m.end-1] == '\n' {
		t += end
	}
	if c.lang == markdown && m.end < len(c.b) {
		t += end
	}
	return change{b: append(append(append([]byte(nil), c.b[:from]...), t...), c.b[m.end:]...)}, nil
}

// replacing a whole member would silently drop what someone else did to it since: they'd have to have seen it
func (c *current) stillWhatTheySaw(m *member, was, by string) error {
	is := hash([]byte(c.text(m)))
	a, z := c.lines(m)
	now := fmt.Sprintf(". It is now (line %d):\n%s\nMerge into that and pass --was %s", a, strings.TrimRight(c.text(m), "\r\n"), is[:8])
	if was != "" {
		if len(was) < 8 || !strings.HasPrefix(is, was) {
			return refuse("%s: %s changed since you read it%s%s", c.rel, m.key, c.lastTouch(a, z), now)
		}
		return nil
	}
	t := c.st.Members[m.key]
	if t == nil {
		return nil
	}
	if t.Hash != is {
		return refuse("%s: %s was changed outside bb swarm%s", c.rel, m.key, now)
	}
	if t.By != "" && t.By != by && t.At > c.claimedAt(by) {
		return refuse("%s: %s was changed by %s %s%s", c.rel, m.key, t.By, ago(t.At), now)
	}
	return nil
}

func (c *current) claimedAt(by string) int64 {
	var at int64
	for _, j := range c.jobs {
		for id, cl := range j.Claims {
			s := j.slice(id)
			if s == nil || cl.By != by {
				continue
			}
			for _, f := range s.Files {
				if samePath(f.Path, c.rel) {
					at = max(at, cl.At)
				}
			}
		}
	}
	return at
}

// text written at column 0 for a member that sits deeper
func shift(t, indent, lang string) string {
	if indent == "" || t[0] == ' ' || t[0] == '\t' {
		return t
	}
	m := &masker{src: []byte(t), out: []byte(t), lang: lang, raw: map[int]bool{}}
	m.code(false)
	if inPlace(t, indent, lang) {
		return indent + t
	}
	var b strings.Builder
	pos := 0
	for _, line := range strings.SplitAfter(t, "\n") {
		if !m.raw[pos-1] && strings.TrimSpace(line) != "" {
			b.WriteString(indent)
		}
		b.WriteString(line)
		pos += len(line)
	}
	return b.String()
}

// only the first line lost its indent (a member copied from the middle of a line): the rest already sits right
func inPlace(t, indent, lang string) bool {
	ls := strings.Split(strings.TrimRight(lf(t), " \t\n"), "\n")
	if len(ls) < 2 {
		return false
	}
	if lang != python {
		return strings.HasPrefix(ls[len(ls)-1], indent)
	}
	for _, l := range ls[1:] {
		//a body is deeper than its def
		if strings.TrimSpace(l) != "" && !(strings.HasPrefix(l, indent) && len(l)-len(strings.TrimLeft(l, " \t")) > len(indent)) {
			return false
		}
	}
	return true
}

// members of a piece of a file that would sit inside outer
func scanPart(t []byte, lang, outer string) []*member {
	s := &scanned{lang: lang, src: t, mask: mask(t, lang)}
	switch lang {
	case java:
		s.members = s.javaBody(0, len(t), outer, false)
	case kotlin:
		s.members = s.ktBody(0, len(t), outer, false)
	case python:
		in := 0
		if ls := s.pyLines(0, len(t)); len(ls) > 0 {
			in = ls[0].indent
		}
		s.members = s.pyBody(0, len(t), outer, in)
	default:
		return scan(t, lang).members
	}
	s.uniqueKeys()
	return s.members
}
