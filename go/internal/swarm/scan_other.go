package swarm

import (
	"bytes"
	"regexp"
	"strings"
)

var goStart = regexp.MustCompile(`(?m)^(package|import|func|type|var|const)\b`)

func (s *scanned) goFile() []*member {
	at := goStart.FindAllIndex(s.mask, -1)
	var out []*member
	pos := 0
	for n, a := range at {
		to := len(s.src)
		if n+1 < len(at) {
			to = at[n+1][0]
		}
		last := to
		for last > a[1] && space(s.mask[last-1]) {
			last--
		}
		end := s.toLineEnd(last, to)
		m := s.goMember(tokens(s.mask, a[0], last), a[0], last)
		m.start, m.decl, m.end = skipSpace(s.src, pos, a[0]), a[0], end
		pos = end
		if m.kind == "imports" && len(out) > 0 && out[len(out)-1].kind == "imports" {
			out[len(out)-1].end = end
			continue
		}
		out = append(out, m)
	}
	if len(out) == 0 && !blankLine(s.src) {
		out = append(out, &member{name: "code", key: "code", kind: "code", end: len(s.src)})
	}
	return out
}

func (s *scanned) goMember(ts []token, from, to int) *member {
	m := &member{kind: "field", name: "code", sig: squash(s.src[from:lineEnd(s.src[:to], from)])}
	switch word := ts[0].s; word {
	case "package", "import":
		m.kind, m.name = "imports", "imports"
	case "func":
		m.kind = "method"
		i, recv := 1, ""
		if i < len(ts) && ts[i].s == "(" {
			end := closeToken(ts, i)
			for _, x := range ts[i+1 : min(end, len(ts))] {
				if x.s == "[" {
					break
				}
				if x.word() {
					recv = x.s
				}
			}
			i = end + 1
		}
		if i < len(ts) {
			m.name = join(recv, ts[i].s)
		}
		head := to
		for j := i; j < len(ts); j++ {
			if ts[j].s == "{" && ts[j-1].s != "struct" && ts[j-1].s != "interface" {
				head = ts[j].at
				break
			}
			if isOpen(ts[j].s[0]) {
				j = closeToken(ts, j)
			}
		}
		m.sig = squash(s.src[from:head])
	default:
		if word == "type" {
			m.kind = "type"
		}
		var names []string
		if len(ts) > 1 && ts[1].s == "(" {
			for i := 2; i < len(ts)-1; i++ {
				if isOpen(ts[i].s[0]) {
					i = closeToken(ts, i)
					continue
				}
				if ts[i].word() && bytes.IndexByte(s.mask[ts[i-1].to:ts[i].at], '\n') >= 0 {
					names = append(names, ts[i].s)
				}
			}
			m.sig = word + " (" + strings.Join(names, ", ") + ")"
		} else if len(ts) > 1 {
			names = append(names, ts[1].s)
			for i := 2; i+1 < len(ts) && ts[i].s == "," && ts[i+1].word(); i += 2 {
				names = append(names, ts[i+1].s)
			}
		}
		if len(names) > 0 {
			m.name = strings.Join(names, ",")
		}
	}
	m.key = m.name
	return m
}

var (
	pyDef    = regexp.MustCompile(`^(?:async[ \t]+)?def[ \t]+(\w+)`)
	pyClass  = regexp.MustCompile(`^class[ \t]+(\w+)`)
	pyImport = regexp.MustCompile(`^(?:import|from)\b`)
	pyAssign = regexp.MustCompile(`^(\w+(?:[ \t]*,[ \t]*\w+)*)[ \t]*(?::[^=\n]*)?=[^=]`)
)

type pyLine struct {
	at, indent int
	decorator  bool
}

// first lines of statements
func (s *scanned) pyLines(from, to int) []pyLine {
	var out []pyLine
	depth := 0
	joined := false
	for i := from; i < to; {
		end := lineEnd(s.mask[:to], i)
		line := s.mask[i:end]
		if depth == 0 && !joined && !blankLine(line) {
			out = append(out, pyLine{i, indentOf(s.mask, i), bytes.TrimSpace(line)[0] == '@'})
		}
		for _, c := range line {
			if isOpen(c) {
				depth++
			} else if isClose(c) && depth > 0 {
				depth--
			}
		}
		joined = bytes.HasSuffix(bytes.TrimSpace(line), []byte("\\"))
		i = end
	}
	return out
}

func (s *scanned) pyBody(from, to int, outer string, indent int) []*member {
	type top struct{ at, def int }
	var tops []top
	decorated := false
	for _, l := range s.pyLines(from, to) {
		if l.indent > indent {
			continue
		}
		if decorated {
			tops[len(tops)-1].def = l.at
		} else {
			tops = append(tops, top{l.at, l.at})
		}
		decorated = l.decorator
	}
	var out []*member
	pos := from
	for n, t := range tops {
		next := to
		if n+1 < len(tops) {
			next = tops[n+1].at
		}
		end := s.pyEnd(t.def, next, indent)
		m := s.pyMember(t.def, end, outer, indent)
		m.start = max(pos, lineStart(s.src, skipSpace(s.src, pos, t.at+1)))
		m.decl, m.end = t.at, end
		pos = end
		if len(out) > 0 && (m.kind == "imports" || m.kind == "code") && out[len(out)-1].kind == m.kind {
			out[len(out)-1].end = end
			continue
		}
		out = append(out, m)
	}
	return out
}

// comments and strings past the last statement stay with it while they're indented deeper
func (s *scanned) pyEnd(at, next, indent int) int {
	last := next
	for last > at && space(s.mask[last-1]) {
		last--
	}
	end := s.toLineEnd(last, next)
	for i := end; i < next; {
		e := lineEnd(s.src[:next], i)
		if !blankLine(s.src[i:e]) {
			if indentOf(s.src, i) <= indent {
				break
			}
			end = e
		}
		i = e
	}
	return end
}

func (s *scanned) pyMember(at, end int, outer string, indent int) *member {
	first := skipSpace(s.mask, at, end)
	t := s.mask[first:end]
	m := &member{kind: "code", name: join(outer, "code"), sig: squash(s.src[first:lineEnd(s.src[:end], first)])}
	if g := pyDef.FindSubmatch(t); g != nil {
		m.kind, m.name = "method", join(outer, string(g[1]))
		m.sig = squash(s.src[first:s.pyColon(first, end)])
	} else if g := pyClass.FindSubmatch(t); g != nil {
		m.kind, m.name = "type", join(outer, string(g[1]))
		colon := s.pyColon(first, end)
		m.sig = squash(s.src[first:colon])
		from := lineEnd(s.src[:end], colon)
		if in := s.pyLines(from, end); len(in) > 0 && in[0].indent > indent {
			m.body, m.bodyTo = from, end
			m.kids = s.pyBody(from, end, m.name, in[0].indent)
		}
	} else if pyImport.Match(t) {
		m.kind, m.name = "imports", "imports"
	} else if g := pyAssign.FindSubmatch(t); g != nil {
		m.kind, m.name = "field", join(outer, strings.Join(strings.Fields(strings.ReplaceAll(string(g[1]), ",", " ")), ","))
	}
	m.key = m.name
	return m
}

func (s *scanned) pyColon(i, end int) int {
	depth := 0
	for ; i < end; i++ {
		c := s.mask[i]
		if isOpen(c) {
			depth++
		} else if isClose(c) {
			depth--
		} else if c == ':' && depth <= 0 {
			return i
		}
	}
	return end
}

var heading = regexp.MustCompile(`(?m)^(#{1,6})[ \t]+(.*?)[ \t#]*\r?$`)

type mdHead struct {
	at, level int
	name      string
}

func (s *scanned) sections() []*member {
	var hs []mdHead
	for _, g := range heading.FindAllSubmatchIndex(s.mask, -1) {
		hs = append(hs, mdHead{g[0], g[3] - g[2], squash(s.src[g[4]:g[5]])})
	}
	first := len(s.src)
	if len(hs) > 0 {
		first = hs[0].at
	}
	return append(s.intro(0, first, ""), s.section(hs, len(s.src), "")...)
}

func (s *scanned) intro(from, end int, outer string) []*member {
	st := skipSpace(s.src, from, end)
	if st >= end {
		return nil
	}
	n := join(outer, "intro")
	return []*member{{name: n, key: n, kind: "code", start: st, decl: st, end: end, sig: "intro"}}
}

func (s *scanned) section(hs []mdHead, end int, outer string) []*member {
	var out []*member
	for i := 0; i < len(hs); {
		k := i + 1
		for k < len(hs) && hs[k].level > hs[i].level {
			k++
		}
		to := end
		if k < len(hs) {
			to = hs[k].at
		}
		m := &member{name: join(outer, hs[i].name), kind: "section", start: hs[i].at, decl: hs[i].at, end: to, sig: strings.Repeat("#", hs[i].level) + " " + hs[i].name}
		m.key = m.name
		if k > i+1 {
			m.kids = append(s.intro(lineEnd(s.src, hs[i].at), hs[i+1].at, m.name), s.section(hs[i+1:k], to, m.name)...)
		}
		out = append(out, m)
		i = k
	}
	return out
}
