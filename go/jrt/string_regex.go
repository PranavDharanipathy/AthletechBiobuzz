package jrt

import (
	"strings"
	"sync"
)

// java.util.regex, a backtracking matcher built the way Java builds its own (same nodes, same order), so captures and odd cases agree.
// Positions are byte offsets inside, UTF-16 outside.

const (
	Pattern_UNIX_LINES       = int32(1)
	Pattern_CASE_INSENSITIVE = int32(2)
	Pattern_COMMENTS         = int32(4)
	Pattern_MULTILINE        = int32(8)
	Pattern_LITERAL          = int32(16)
	Pattern_DOTALL           = int32(32)
	Pattern_UNICODE_CASE     = int32(64)
)

type Pattern struct {
	src     string
	flags   int32
	root    *rnode
	literal string // the whole pattern is this text
	minLen  int
	groups  int
	locals  int
	memos   int
	names   map[string]int
}

const (
	opAccept = iota
	opLast
	opSet
	opText
	opTextI
	opTextU
	opBegin
	opEnd
	opCaret
	opUnixCaret
	opDollar
	opUnixDollar
	opLastMatch
	opLineEnding
	opBound
	opQues
	opSetGreedy
	opCurly
	opGroupCurly
	opConn
	opBranch
	opHead
	opTail
	opProlog
	opLoop
	opLazyLoop
	opBackRef
	opAhead
	opBehind
	opBehindEnd
)

const (
	greedy = iota
	lazy
	possessive
	independent
)

const maxReps = 0x7fffffff

type rset struct {
	ascii [2]uint64
	f     func(rune) bool
}

func (s *rset) has(r rune) bool {
	if uint32(r) < 128 {
		return s.ascii[r>>6]&(1<<(r&63)) != 0
	}
	return s.f(r)
}

type rnode struct {
	op, kind   uint8
	on         bool // multiline, negative, capturing, unicode case, not a boundary
	next, body *rnode
	alts       []*rnode
	set        *rset
	text       string
	min, max   int
	local      int
	group      int
	count      int
	memo       int
}

var acceptNode = &rnode{op: opAccept}
var behindEnd = &rnode{op: opBehindEnd}

type Matcher struct {
	p         *Pattern
	s         string
	ascii     bool
	full      bool
	first     int
	last      int
	oldLast   int
	appendPos int
	behindTo  int
	caps      []int
	locals    []int
	memos     [][]uint64
	buf       [28]int
}

var patterns sync.Map

func cachedPattern(src string) *Pattern {
	if p, ok := patterns.Load(src); ok {
		return p.(*Pattern)
	}
	p := Pattern_compile(src)
	patterns.Store(src, p)
	return p
}

func Pattern_compile(src string) *Pattern { return Pattern_compile_String_int(src, 0) }

func Pattern_compile_String_int(src string, flags int32) *Pattern {
	nn(src)
	return compileRegex(src, flags)
}

func Pattern_matches(regex, s string) bool { return cachedPattern(regex).Matcher(s).Matches() }

func Pattern_quote(s string) string {
	nn(s)
	if !strings.Contains(s, `\E`) {
		return `\Q` + s + `\E`
	}
	return `\Q` + strings.ReplaceAll(s, `\E`, `\E\\E\Q`) + `\E`
}

func (p *Pattern) Pattern() string  { return p.src }
func (p *Pattern) ToString() string { return p.src }
func (p *Pattern) Flags() int32     { return p.flags }

func (p *Pattern) Matcher(s string) *Matcher {
	nn(s)
	m := &Matcher{p: p, s: s, ascii: isASCII(s)}
	n := 2 * max(p.groups, 10) // \\9 may name a group that is not there
	if n+p.locals <= len(m.buf) {
		m.caps, m.locals = m.buf[:n:n], m.buf[n:n+p.locals]
	} else {
		b := make([]int, n+p.locals)
		m.caps, m.locals = b[:n:n], b[n:]
	}
	if p.memos > 0 {
		m.memos = make([][]uint64, p.memos)
	}
	return m.Reset()
}

func (m *Matcher) Reset() *Matcher {
	m.first, m.last, m.oldLast, m.appendPos = -1, 0, -1, 0
	m.clear()
	return m
}

func (m *Matcher) Reset_CharSequence(s string) *Matcher {
	nn(s)
	m.s, m.ascii = s, isASCII(s)
	for i := range m.memos {
		m.memos[i] = nil
	}
	return m.Reset()
}

func (m *Matcher) clear() {
	for i := range m.caps {
		m.caps[i] = -1
	}
	for i := range m.locals {
		m.locals[i] = -1
	}
	for _, b := range m.memos {
		clear(b)
	}
}

func (m *Matcher) Find() bool {
	n := m.last
	if n == m.first {
		_, w := decode(m.s[n:])
		n += max(w, 1)
	}
	if n > len(m.s) {
		m.clear()
		m.first = -1
		return false
	}
	return m.search(n)
}

func (m *Matcher) Find_int(from int32) bool {
	at := -1
	if from >= 0 {
		at, _ = byteAt(m.s, from)
	}
	if at < 0 {
		panic(newThrowable(IndexOutOfBoundsException_class, "Illegal start index", nil))
	}
	m.Reset()
	return m.search(at)
}

func (m *Matcher) begin(from int, full bool) {
	m.clear()
	m.first, m.full = from, full
	if m.oldLast < 0 {
		m.oldLast = from
	}
}

func (m *Matcher) search(from int) bool {
	m.begin(from, false)
	p := m.p
	ok := false
	if p.literal != "" {
		if k := strings.Index(m.s[from:], p.literal); k >= 0 {
			ok = true
			from += k
			m.last = from + len(p.literal)
			m.caps[1] = m.last
		}
	} else {
		root := p.root
		for i := from; i+p.minLen <= len(m.s); {
			if root.op == opSet && (i >= len(m.s) || !root.set.has(peekRune(m.s, i))) {
			} else if m.run(root, i) {
				ok, from = true, i
				break
			}
			if root.op == opBegin || i >= len(m.s) {
				break
			}
			if m.s[i] < 0x80 {
				i++
				continue
			}
			_, w := decode(m.s[i:])
			i += w
		}
	}
	if ok {
		m.first, m.caps[0] = from, from
	} else {
		m.first = -1
	}
	m.oldLast = m.last
	return ok
}

func peekRune(s string, i int) rune {
	if s[i] < 0x80 {
		return rune(s[i])
	}
	r, _ := decode(s[i:])
	return r
}

func (m *Matcher) match(full bool) bool {
	m.begin(0, full)
	ok := m.run(m.p.root, 0)
	if ok {
		m.caps[0] = 0
	} else {
		m.first = -1
	}
	m.oldLast = m.last
	return ok
}

func (m *Matcher) Matches() bool   { return m.match(true) }
func (m *Matcher) LookingAt() bool { return m.match(false) }

func (m *Matcher) GroupCount() int32 { return int32(m.p.groups - 1) }

func (m *Matcher) check(g int32) {
	if m.first < 0 {
		panic(newThrowable(IllegalStateException_class, "No match found", nil))
	}
	if g < 0 || int(g) >= m.p.groups {
		panic(newThrowable(IndexOutOfBoundsException_class, "No group "+Str_int(g), nil))
	}
}

func (m *Matcher) Group(g int32) string {
	m.check(g)
	a, b := m.caps[2*g], m.caps[2*g+1]
	if a < 0 || b < 0 {
		return NullString
	}
	return m.s[a:b]
}

func (m *Matcher) Group_() string { return m.Group(0) }

func (m *Matcher) Group_String(name string) string {
	nn(name)
	m.check(0)
	g, ok := m.p.names[name]
	if !ok {
		panic(newThrowable(IllegalArgumentException_class, "No group with name <"+name+">", nil))
	}
	return m.Group(int32(g))
}

func (m *Matcher) outside(b int) int32 {
	if b < 0 || m.ascii {
		return int32(b)
	}
	return u16Len(m.s[:b])
}

func (m *Matcher) stateFirst() {
	if m.first < 0 {
		panic(newThrowable(IllegalStateException_class, "No match found", nil))
	}
}

func (m *Matcher) Start(g int32) int32 { m.stateFirst(); m.check(g); return m.outside(m.caps[2*g]) }
func (m *Matcher) End(g int32) int32   { m.stateFirst(); m.check(g); return m.outside(m.caps[2*g+1]) }
func (m *Matcher) Start_() int32       { m.stateFirst(); return m.outside(m.first) }
func (m *Matcher) End_() int32         { m.stateFirst(); return m.outside(m.last) }

func (m *Matcher) expand(b []byte, t string) []byte {
	illegal := func(s string) { panic(newThrowable(IllegalArgumentException_class, s, nil)) }
	for i := 0; i < len(t); i++ {
		c := t[i]
		switch c {
		case '\\':
			if i++; i == len(t) {
				illegal("character to be escaped is missing")
			}
			b = append(b, t[i])
		case '$':
			if i++; i == len(t) {
				illegal("Illegal group reference: group index is missing")
			}
			g := 0
			if t[i] == '{' {
				j := i + 1
				for j < len(t) && isAlnum(rune(t[j])) {
					j++
				}
				name := t[i+1 : j]
				if name == "" {
					illegal("named capturing group is missing trailing '}'")
				}
				if j == len(t) || t[j] != '}' {
					illegal("named capturing group is missing trailing '}'")
				}
				if name[0] >= '0' && name[0] <= '9' {
					illegal("capturing group name {" + name + "} starts with digit character")
				}
				var ok bool
				if g, ok = m.p.names[name]; !ok {
					illegal("No group with name {" + name + "}")
				}
				i = j
			} else {
				if t[i] < '0' || t[i] > '9' {
					illegal("Illegal group reference")
				}
				g = int(t[i] - '0')
				if g >= m.p.groups {
					panic(newThrowable(IndexOutOfBoundsException_class, "No group "+Str_int(int32(g)), nil))
				}
				for i+1 < len(t) && t[i+1] >= '0' && t[i+1] <= '9' && g*10+int(t[i+1]-'0') < m.p.groups {
					i++
					g = g*10 + int(t[i]-'0')
				}
			}
			if m.caps[2*g] >= 0 && m.caps[2*g+1] >= 0 {
				b = append(b, m.s[m.caps[2*g]:m.caps[2*g+1]]...)
			}
		default:
			b = append(b, c)
		}
	}
	return b
}

func (m *Matcher) replace(t string, all bool) string {
	nn(t)
	m.Reset()
	if !m.Find() {
		return m.s
	}
	b := make([]byte, 0, len(m.s)+len(t))
	at := 0
	for {
		b = m.expand(append(b, m.s[at:m.first]...), t)
		at = m.last
		if !all || !m.Find() {
			return bstr(append(b, m.s[at:]...))
		}
	}
}

func (m *Matcher) ReplaceAll(t string) string   { return m.replace(t, true) }
func (m *Matcher) ReplaceFirst(t string) string { return m.replace(t, false) }

func (p *Pattern) Split(s string) []string { return p.Split_CharSequence_int(s, 0) }

func (p *Pattern) Split_CharSequence_int(s string, limit int32) []string {
	m := p.Matcher(s)
	var out []string
	at := 0
	for m.Find() {
		if limit > 0 && len(out) == int(limit)-1 {
			break
		}
		if m.last == 0 {
			continue
		}
		out = append(out, s[at:m.first])
		at = m.last
	}
	if at == 0 && len(out) == 0 {
		return []string{s}
	}
	return trimSplit(append(out, s[at:]), limit)
}

func trimSplit(out []string, limit int32) []string {
	if limit == 0 {
		for len(out) > 0 && out[len(out)-1] == "" {
			out = out[:len(out)-1]
		}
	}
	return out
}

// the one character a regex like "," or "\\|" stands for
func splitByte(re string) byte {
	if len(re) == 1 && re[0] < 0x80 && strings.IndexByte(".$|()[{^?*+\\", re[0]) < 0 {
		return re[0]
	}
	if len(re) == 2 && re[0] == '\\' && re[1] < 0x80 && !isAlnum(rune(re[1])) {
		return re[1]
	}
	return 0
}

func String_split_String(s, re string) []string { return String_split_String_int(s, re, 0) }

func String_split_String_int(s, re string, limit int32) []string {
	nn(s)
	nn(re)
	c := splitByte(re)
	if c == 0 {
		return cachedPattern(re).Split_CharSequence_int(s, limit)
	}
	n := strings.Count(s, re[len(re)-1:])
	if n == 0 {
		return []string{s}
	}
	if limit > 0 {
		n = min(n, int(limit)-1)
	}
	out := make([]string, 0, n+1)
	for ; n > 0; n-- {
		k := strings.IndexByte(s, c)
		out = append(out, s[:k])
		s = s[k+1:]
	}
	return trimSplit(append(out, s), limit)
}

func String_matches(s, re string) bool { nn(s); nn(re); return Pattern_matches(re, s) }
func String_replaceAll(s, re, t string) string {
	nn(s)
	nn(re)
	return cachedPattern(re).Matcher(s).ReplaceAll(t)
}
func String_replaceFirst(s, re, t string) string {
	nn(s)
	nn(re)
	return cachedPattern(re).Matcher(s).ReplaceFirst(t)
}

func Matcher_quoteReplacement(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `$`, `\$`)
}
