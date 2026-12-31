package swarm

import (
	"bytes"
	"fmt"
	"strings"
)

// a member's region runs from its own leading comment to the end of its last line
type member struct {
	name   string // path in the file: Flywheel.update
	key    string // name + parameter types, unique in the file
	kind   string // imports type method field init section code
	start  int
	decl   int
	end    int
	body   int // inside of the braces for a type, 0 without
	bodyTo int
	sig    string
	kids   []*member
}

type scanned struct {
	lang    string
	src     []byte
	mask    []byte
	members []*member
}

func scan(src []byte, lang string) *scanned {
	s := &scanned{lang: lang, src: src, mask: mask(src, lang)}
	switch lang {
	case java:
		s.members = s.javaBody(0, len(src), "", false)
	case kotlin:
		s.members = s.ktBody(0, len(src), "", false)
	case golang:
		s.members = s.goFile()
	case python:
		s.members = s.pyBody(0, len(src), "", 0)
	case markdown:
		s.members = s.sections()
	default:
		if len(src) > 0 {
			s.members = []*member{{name: "all", key: "all", kind: "code", end: len(src)}}
		}
	}
	s.uniqueKeys()
	return s
}

func (s *scanned) uniqueKeys() {
	seen := map[string]int{}
	s.walk(func(m *member) {
		seen[m.key]++
		if n := seen[m.key]; n > 1 {
			m.key = fmt.Sprintf("%s#%d", m.key, n)
		}
	})
}

func (s *scanned) walk(f func(*member)) {
	var down func([]*member)
	down = func(ms []*member) {
		for _, m := range ms {
			f(m)
			down(m.kids)
		}
	}
	down(s.members)
}

func (s *scanned) text(m *member) string {
	return string(s.src[m.start:m.end])
}

func (s *scanned) byKey() map[string]*member {
	out := map[string]*member{}
	s.walk(func(m *member) { out[m.key] = m })
	return out
}

func (s *scanned) lines(m *member) (int, int) {
	return lineNo(s.src, m.start), lineNo(s.src, max(m.start, m.end-1))
}

func space(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

func wordChar(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

type token struct {
	s      string
	at, to int
}

func (t token) word() bool {
	return wordChar(t.s[0]) && (t.s[0] < '0' || t.s[0] > '9')
}

func tokens(m []byte, from, to int) []token {
	var out []token
	for i := from; i < to; {
		if space(m[i]) {
			i++
			continue
		}
		j := i + 1
		if wordChar(m[i]) {
			for j < to && wordChar(m[j]) {
				j++
			}
		} else if i+3 <= to && string(m[i:i+3]) == "..." {
			j = i + 3
		}
		out = append(out, token{string(m[i:j]), i, j})
		i = j
	}
	return out
}

func closeToken(ts []token, i int) int {
	depth := 0
	for ; i < len(ts); i++ {
		if isOpen(ts[i].s[0]) {
			depth++
		} else if isClose(ts[i].s[0]) {
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return len(ts)
}

func splitTokens(ts []token) [][]token {
	var out [][]token
	depth, from := 0, 0
	for i, x := range ts {
		switch {
		case isOpen(x.s[0]) || x.s == "<":
			depth++
		case isClose(x.s[0]) || x.s == ">" && (i == 0 || ts[i-1].s != "-"):
			depth--
		case x.s == "," && depth == 0:
			out = append(out, ts[from:i])
			from = i + 1
		}
	}
	if from < len(ts) {
		out = append(out, ts[from:])
	}
	return out
}

func skipSpace(b []byte, i, to int) int {
	for i < to && space(b[i]) {
		i++
	}
	return i
}

// the rest of the line belongs to the member when nothing but a comment is on it
func (s *scanned) toLineEnd(i, to int) int {
	for j := i; j < to; j++ {
		if s.mask[j] == '\n' {
			return j + 1
		}
		if !space(s.mask[j]) {
			return i
		}
	}
	return to
}

func squash(b []byte) string {
	return strings.Join(strings.Fields(string(b)), " ")
}

func join(outer, name string) string {
	if outer == "" {
		return name
	}
	return outer + "." + name
}

func isOpen(c byte) bool  { return c == '(' || c == '[' || c == '{' }
func isClose(c byte) bool { return c == ')' || c == ']' || c == '}' }

// index of the bracket that closes the one at i, or to
func (s *scanned) closing(i, to int) int {
	depth := 0
	for ; i < to; i++ {
		if isOpen(s.mask[i]) {
			depth++
		} else if isClose(s.mask[i]) {
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return to
}

func indentOf(b []byte, at int) int {
	n := 0
	for ; at < len(b) && (b[at] == ' ' || b[at] == '\t'); at++ {
		n++
		if b[at] == '\t' {
			n += 7
		}
	}
	return n
}

func blankLine(b []byte) bool {
	return len(bytes.TrimSpace(b)) == 0
}
