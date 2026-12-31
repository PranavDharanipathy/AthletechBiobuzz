package swarm

import (
	"bytes"
	"strings"
)

var ktMods = map[string]bool{"public": true, "private": true, "protected": true, "internal": true, "open": true, "abstract": true, "final": true, "override": true, "lateinit": true, "const": true,
	"data": true, "sealed": true, "enum": true, "annotation": true, "inner": true, "inline": true, "value": true, "suspend": true, "operator": true, "infix": true, "tailrec": true, "external": true,
	"companion": true, "expect": true, "actual": true}

var ktDecl = map[string]bool{"fun": true, "val": true, "var": true, "class": true, "interface": true, "object": true, "init": true, "constructor": true, "typealias": true, "import": true,
	"package": true}

type ktBegin struct{ first, word int }

func (s *scanned) ktBegins(ts []token) []ktBegin {
	var out []ktBegin
	for i := 0; i < len(ts); i++ {
		if isOpen(ts[i].s[0]) {
			i = closeToken(ts, i)
			continue
		}
		fresh := i == 0 || ts[i-1].s == ";" || bytes.IndexByte(s.mask[ts[i-1].to:ts[i].at], '\n') >= 0
		// a string is blank in the mask: val s = "x" is finished all the same
		goesOn := i > 0 && strings.Contains("=,.:+-*/&|<?(", ts[i-1].s) && bytes.IndexByte(s.src[ts[i-1].to:ts[i].at], '"') < 0 && bytes.IndexByte(s.src[ts[i-1].to:ts[i].at], '\'') < 0
		if !fresh || goesOn {
			continue
		}
		j := i
		for j < len(ts) && (ktMods[ts[j].s] || ts[j].s == "@") {
			if ts[j].s != "@" {
				j++
				continue
			}
			for j += 2; j+1 < len(ts) && (ts[j].s == "." || ts[j].s == ":"); j += 2 {
			}
			if j < len(ts) && ts[j].s == "(" {
				j = closeToken(ts, j) + 1
			}
		}
		if j < len(ts) && ktDecl[ts[j].s] {
			out = append(out, ktBegin{i, j})
			i = j
		}
	}
	return out
}

func (s *scanned) ktBody(from, to int, outer string, enum bool) []*member {
	ts := tokens(s.mask, from, to)
	begins := s.ktBegins(ts)
	var out []*member
	pos := from
	add := func(m *member, end int) {
		m.start, m.end = skipSpace(s.src, pos, end), end
		pos = end
		if m.kind == "imports" && len(out) > 0 && out[len(out)-1].kind == "imports" {
			out[len(out)-1].end = end
			return
		}
		out = append(out, m)
	}
	if len(ts) > 0 && (len(begins) == 0 || begins[0].first > 0) {
		last := ts[len(ts)-1]
		if len(begins) > 0 {
			last = ts[begins[0].first-1]
		}
		n, k := "code", "code"
		if enum {
			n, k = "constants", "field"
		}
		add(&member{name: join(outer, n), key: join(outer, n), kind: k, decl: ts[0].at, sig: n}, s.toLineEnd(last.to, to))
	}
	for n, b := range begins {
		last := len(ts)
		if n+1 < len(begins) {
			last = begins[n+1].first
		}
		m := s.ktMember(ts[b.first:last], b.word-b.first, outer)
		m.decl = ts[b.first].at
		add(m, s.toLineEnd(ts[last-1].to, to))
	}
	return out
}

func (s *scanned) ktMember(ts []token, w int, outer string) *member {
	word := ts[w].s
	open, assign := -1, -1
	for i := w; i < len(ts) && open < 0 && assign < 0; i++ {
		if ts[i].s == "{" {
			open = i
		} else if ts[i].s == "=" {
			assign = i
		} else if isOpen(ts[i].s[0]) {
			i = closeToken(ts, i)
		}
	}
	headEnd := ts[len(ts)-1].to
	if open >= 0 {
		headEnd = ts[open].at
	} else if assign >= 0 {
		headEnd = ts[assign].at
	}
	from := w
	for from > 0 && ktMods[ts[from-1].s] {
		from--
	}
	m := &member{kind: "field", sig: squash(s.src[ts[from].at:max(headEnd, ts[from].to)])}
	switch word {
	case "import", "package":
		m.kind, m.name = "imports", "imports"
	case "init":
		m.kind, m.name = "init", join(outer, "init")
	case "class", "interface", "object":
		m.kind = "type"
		name := "companion"
		if w+1 < len(ts) && ts[w+1].word() {
			name = ts[w+1].s
		}
		m.name = join(outer, name)
		if open >= 0 {
			m.body = ts[open].to
			m.bodyTo = max(m.body, s.closing(ts[open].at, ts[len(ts)-1].to))
			m.kids = s.ktBody(m.body, m.bodyTo, m.name, w > 0 && ts[w-1].s == "enum")
		}
	case "fun", "constructor":
		m.kind = "method"
		name, types := ktFun(ts[w:])
		m.name = join(outer, name)
		m.key = m.name + "(" + strings.Join(types, ",") + ")"
	default:
		m.name = join(outer, word)
		to := w + 1
		for to < len(ts) && ts[to].s != ":" && ts[to].s != "=" && ts[to].s != "{" && ts[to].s != "by" {
			to++
		}
		if name, on := ktNamed(ts[w+1 : to]); name != "" {
			m.name = join(outer, name)
			if on != "" {
				m.key = m.name + "(this " + on + ")"
			}
		}
	}
	if m.key == "" {
		m.key = m.name
	}
	return m
}

func ktFun(ts []token) (string, []string) {
	name, p := "constructor", 1
	for p < len(ts) && ts[p].s != "(" {
		p++
	}
	var types []string
	if ts[0].s == "fun" {
		n, on := ktNamed(ts[1:p])
		name = n
		if on != "" {
			types = append(types, "this "+on)
		}
	}
	if p >= len(ts) {
		return name, types
	}
	for _, q := range splitTokens(ts[p+1 : min(closeToken(ts, p), len(ts))]) {
		t, after := "", false
		for _, x := range q {
			if x.s == "=" {
				break
			}
			if after {
				t += x.s
			}
			after = after || x.s == ":"
		}
		types = append(types, t)
	}
	return name, types
}

// <T> Type<X>?.name -> name, Type
func ktNamed(ts []token) (name, on string) {
	for _, t := range dropGenerics(ts) {
		if t.s == "." {
			on = join(on, name)
			name = ""
		} else if t.word() {
			name = t.s
		}
	}
	return
}
