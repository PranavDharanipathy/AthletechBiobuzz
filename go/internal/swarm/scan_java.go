package swarm

import "strings"

func (s *scanned) javaBody(from, to int, outer string, enum bool) []*member {
	var out []*member
	pos := from
	if enum {
		stop := to
		for i := pos; i < to; i++ {
			if isOpen(s.mask[i]) {
				i = s.closing(i, to)
				continue
			}
			if s.mask[i] == ';' {
				stop = i + 1
				break
			}
		}
		end := s.toLineEnd(stop, to)
		st := skipSpace(s.src, pos, end)
		if d := skipSpace(s.mask, st, end); d < end {
			n := join(outer, "constants")
			out = append(out, &member{name: n, key: n, kind: "field", start: st, decl: d, end: end, sig: "constants"})
		}
		pos = end
	}
	for {
		start := skipSpace(s.src, pos, to)
		decl := skipSpace(s.mask, start, to)
		if decl >= to {
			return out
		}
		open, assigned, end := -1, false, to
	seek:
		for i := decl; i < to; i++ {
			switch c := s.mask[i]; {
			case c == '=':
				assigned = true
			case c == '{' && !assigned:
				open = i
				i = s.closing(i, to)
				end = min(i+1, to)
				break seek
			case isOpen(c):
				i = s.closing(i, to)
			case c == ';' || isClose(c):
				end = i + 1
				break seek
			}
		}
		end = s.toLineEnd(end, to)
		pos = end
		if s.mask[decl] == ';' && len(out) > 0 {
			out[len(out)-1].end = end
			continue
		}
		m := s.javaMember(decl, end, open, outer)
		m.start, m.decl, m.end = start, decl, end
		if m.kind == "imports" && len(out) > 0 && out[len(out)-1].kind == "imports" {
			out[len(out)-1].end = end
			continue
		}
		out = append(out, m)
	}
}

var javaMods = map[string]bool{"public": true, "private": true, "protected": true, "static": true, "final": true, "abstract": true, "synchronized": true, "native": true, "strictfp": true,
	"transient": true, "volatile": true, "default": true}

func (s *scanned) javaMember(decl, end, open int, outer string) *member {
	head := end
	if open >= 0 {
		head = open
	}
	ts := s.skipAnnotations(tokens(s.mask, decl, head))
	m := &member{kind: "code", name: join(outer, "code")}
	if len(ts) > 0 {
		m.sig = squash(s.src[ts[0].at:ts[len(ts)-1].to])
		if i := strings.IndexAny(m.sig, "=;"); i > 0 {
			m.sig = strings.TrimSpace(m.sig[:i])
		}
	}
	i := 0
	for i < len(ts) && javaMods[ts[i].s] {
		i++
	}
	switch {
	case i >= len(ts):
		m.kind, m.name = "init", join(outer, "init")
	case ts[i].s == "import" || ts[i].s == "package":
		m.kind, m.name = "imports", "imports"
	case i+1 < len(ts) && (ts[i].s == "class" || ts[i].s == "interface" || ts[i].s == "enum" || ts[i].s == "@" || ts[i].s == "record" && ts[i+1].word()):
		word := ts[i].s
		if word == "@" && i+2 < len(ts) {
			i++
		}
		m.kind, m.name = "type", join(outer, ts[i+1].s)
		if open >= 0 {
			m.body, m.bodyTo = open+1, max(open+1, s.closing(open, end))
			m.kids = s.javaBody(m.body, m.bodyTo, m.name, word == "enum")
		}
	default:
		s.javaValue(m, ts, i, outer)
	}
	if m.key == "" {
		m.key = m.name
	}
	return m
}

func (s *scanned) skipAnnotations(ts []token) []token {
	for i := 0; i+1 < len(ts); {
		if ts[i].s == "@" && ts[i+1].s != "interface" {
			j := i + 2
			for j+1 < len(ts) && ts[j].s == "." {
				j += 2
			}
			if j < len(ts) && ts[j].s == "(" {
				j = closeToken(ts, j) + 1
			}
			ts = append(append([]token(nil), ts[:i]...), ts[min(j, len(ts)):]...)
			continue
		}
		if !javaMods[ts[i].s] {
			break
		}
		i++
	}
	return ts
}

func (s *scanned) javaValue(m *member, ts []token, i int, outer string) {
	for j := i; j < len(ts); j++ {
		if ts[j].s == "=" || ts[j].s == ";" {
			break
		}
		if ts[j].s == "(" && j > 0 && ts[j-1].word() {
			end := closeToken(ts, j)
			m.kind = "method"
			m.name = join(outer, ts[j-1].s)
			m.key = m.name + "(" + strings.Join(javaTypes(ts[j+1:min(end, len(ts))]), ",") + ")"
			return
		}
	}
	var names []string
	angle, depth := 0, 0
	for j := i; j+1 < len(ts); j++ {
		c := ts[j].s
		switch {
		case isOpen(c[0]):
			depth++
		case isClose(c[0]):
			depth--
		case c == "<":
			angle++
		case c == ">" && angle > 0:
			angle--
		}
		if depth != 0 || angle != 0 || j == i || !ts[j].word() {
			continue
		}
		prev, next := ts[j-1], ts[j+1].s
		first := len(names) == 0 && (prev.word() || prev.s == ">" || prev.s == "]")
		more := len(names) > 0 && prev.s == ","
		if (first || more) && (next == "=" || next == ";" || next == "," || next == "[") {
			names = append(names, c)
		}
	}
	if len(names) > 0 {
		m.kind, m.name = "field", join(outer, strings.Join(names, ","))
	}
}

// types only, generics dropped: List<Double> xs -> List
func javaTypes(ts []token) []string {
	var out []string
	for _, p := range splitTokens(ts) {
		p = dropGenerics(skipParamMods(p))
		if len(p) == 0 {
			continue
		}
		dims := ""
		for len(p) > 2 && p[len(p)-1].s == "]" {
			p = p[:len(p)-2]
			dims += "[]"
		}
		if len(p) > 1 {
			p = p[:len(p)-1]
		}
		t := ""
		for _, x := range p {
			t += x.s
		}
		out = append(out, t+dims)
	}
	return out
}

func skipParamMods(p []token) []token {
	for len(p) > 1 {
		if p[0].s == "final" {
			p = p[1:]
		} else if p[0].s == "@" {
			p = p[2:]
			if len(p) > 0 && p[0].s == "(" {
				p = p[min(closeToken(p, 0)+1, len(p)):]
			}
		} else {
			break
		}
	}
	return p
}

func dropGenerics(p []token) []token {
	var out []token
	depth := 0
	for _, x := range p {
		if x.s == "<" {
			depth++
		} else if x.s == ">" {
			depth--
		} else if depth <= 0 {
			out = append(out, x)
		}
	}
	return out
}
