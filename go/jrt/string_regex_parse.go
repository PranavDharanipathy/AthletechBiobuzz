package jrt

import (
	"strings"
	"unicode"
)

type rparser struct {
	src    string
	t      []rune
	n, at  int
	flags  int32
	groups int
	locals int
	names  map[string]int
	hasRef bool
	loops  []*rnode
	root   *rnode // the tail expr, group and closure hand back
	set    func(rune) bool
}

func compileRegex(src string, flags int32) *Pattern {
	p := &rparser{src: src, flags: flags, groups: 1, names: map[string]int{}}
	for i := 0; i < len(src); {
		r, w := decode(src[i:])
		p.t = append(p.t, r)
		i += w
	}
	p.n = len(p.t)
	p.t = append(p.t, 0, 0)
	if p.has(128 | 256) {
		p.unsupported("CANON_EQ and UNICODE_CHARACTER_CLASS")
	}
	last := &rnode{op: opLast}
	var root *rnode
	if p.has(Pattern_LITERAL) {
		root = p.text(p.t[:p.n])
		root.next = last
	} else {
		p.unquote()
		root = p.expr(last)
		if p.n != p.at {
			if p.peek() == ')' {
				p.fail("Unmatched closing ')'")
			}
			if p.at == p.n+1 && p.t[p.n-1] == '\\' {
				p.fail("Unescaped trailing backslash")
			}
			p.fail("Unexpected internal error")
		}
	}
	info := treeInfo{valid: true, fixed: true}
	info.study(root)
	q := &Pattern{src: src, flags: flags, root: root, groups: p.groups, locals: p.locals, names: p.names, minLen: info.min}
	if root.op == opText && root.next == last {
		q.literal = root.text
	}
	if !p.hasRef {
		for _, l := range p.loops {
			l.memo = q.memos
			q.memos++
		}
	}
	return q
}

func (p *rparser) has(f int32) bool { return p.flags&f != 0 }

func (p *rparser) fail(m string) {
	i := p.at - 1
	if i >= 0 {
		m += " near index " + Str_int(int32(i))
	}
	m += lineSep() + p.src
	if i >= 0 && i < int(u16Len(p.src)) {
		m += lineSep() + strings.Repeat(" ", i) + "^"
	}
	panic(newThrowable(PatternSyntaxException_class, m, nil))
}

func (p *rparser) unsupported(m string) {
	panic(newThrowable(UnsupportedOperationException_class, "jrt regex: "+m+" isn't ported: "+p.src, nil))
}

// \Q...\E -> escapes
func (p *rparser) unquote() {
	i := 0
	for i < p.n-1 && !(p.t[i] == '\\' && p.t[i+1] == 'Q') {
		if p.t[i] == '\\' {
			i++
		}
		i++
	}
	if i >= p.n-1 {
		return
	}
	out := append([]rune{}, p.t[:i]...)
	i += 2
	quoted, begin := true, true
	for i < p.n {
		c := p.t[i]
		i++
		switch {
		case c >= 0x80 || c|32 >= 'a' && c|32 <= 'z':
			out = append(out, c)
		case c >= '0' && c <= '9':
			if begin {
				out = append(out, '\\', 'x', '3')
			}
			out = append(out, c)
		case c != '\\':
			if quoted {
				out = append(out, '\\')
			}
			out = append(out, c)
		case quoted:
			if p.t[i] == 'E' {
				i++
				quoted = false
			} else {
				out = append(out, '\\', '\\')
			}
		case p.t[i] == 'Q':
			i++
			quoted, begin = true, true
			continue
		default:
			out = append(out, c)
			if i != p.n {
				out = append(out, p.t[i])
				i++
			}
		}
		begin = false
	}
	p.n = len(out)
	p.t = append(out, 0, 0)
}

func isSpaceRune(r rune) bool { return r == ' ' || r >= 9 && r <= 13 }

// peek, read and next skip blanks and #comments under (?x)
func (p *rparser) blanks(i int) int {
	if !p.has(Pattern_COMMENTS) {
		return i
	}
	for isSpaceRune(p.t[i]) || p.t[i] == '#' {
		if p.t[i] == '#' {
			for p.t[i] != 0 && !p.lineEnd(p.t[i]) {
				i++
			}
			if p.t[i] == 0 {
				return min(i, p.n)
			}
			continue
		}
		i++
	}
	return i
}

func (p *rparser) lineEnd(r rune) bool {
	return r == '\n' || !p.has(Pattern_UNIX_LINES) && isLineEnd(r)
}

func (p *rparser) peek() rune { p.at = p.blanks(p.at); return p.t[p.at] }
func (p *rparser) next() rune { p.at++; return p.peek() }
func (p *rparser) read() rune {
	p.at = p.blanks(p.at)
	r := p.t[p.at]
	p.at++
	return r
}

func (p *rparser) skip() rune {
	r := p.t[p.at+1]
	p.at += 2
	return r
}

func (p *rparser) nextRaw() rune { p.at++; return p.t[p.at] }

func (p *rparser) expr(end *rnode) *rnode {
	var prev, firstTail, branch, conn *rnode
	for {
		node := p.sequence(end)
		tail := p.root
		if prev == nil && branch == nil && firstTail == nil {
			prev, firstTail = node, tail
			if firstTail == nil {
				firstTail = acceptNode
			}
		} else {
			if conn == nil {
				conn = &rnode{op: opConn, next: end}
			}
			if node == end {
				node = nil
			} else {
				tail.next = conn
			}
			if branch != nil {
				branch.alts = append(branch.alts, node)
			} else {
				if prev == end {
					prev = nil
				} else {
					firstTail.next = conn
				}
				branch = &rnode{op: opBranch, alts: []*rnode{prev, node}, body: conn}
				prev = branch
			}
		}
		if p.peek() != '|' {
			return prev
		}
		p.next()
	}
}

func (p *rparser) sequence(end *rnode) *rnode {
	var head, tail *rnode
	for {
		var node *rnode
		switch c := p.peek(); c {
		case '(':
			node = p.group()
			if node == nil {
				continue
			}
			if head == nil {
				head = node
			} else {
				tail.next = node
			}
			tail = p.root
			continue
		case '[':
			node = p.one(p.class(true))
		case '^':
			p.next()
			node = &rnode{op: opBegin, next: acceptNode}
			if p.has(Pattern_MULTILINE) {
				node.op = opCaret
				if p.has(Pattern_UNIX_LINES) {
					node.op = opUnixCaret
				}
			}
		case '$':
			p.next()
			node = p.dollar(p.has(Pattern_MULTILINE))
		case '.':
			p.next()
			switch {
			case p.has(Pattern_DOTALL):
				node = p.one(func(rune) bool { return true })
			case p.has(Pattern_UNIX_LINES):
				node = p.one(func(r rune) bool { return r != '\n' })
			default:
				node = p.one(func(r rune) bool { return !isLineEnd(r) })
			}
		case '|', ')':
		case '?', '*', '+':
			p.next()
			p.fail("Dangling meta character '" + string(c) + "'")
		case 0:
			if p.at < p.n {
				node = p.atom()
			}
		default:
			node = p.atom()
		}
		if node == nil {
			break
		}
		node = p.closure(node)
		if head == nil {
			head = node
		} else {
			tail.next = node
		}
		tail = node
	}
	if head == nil {
		return end
	}
	tail.next = end
	p.root = tail
	return head
}

func (p *rparser) dollar(multi bool) *rnode {
	n := &rnode{op: opDollar, on: multi, next: acceptNode}
	if p.has(Pattern_UNIX_LINES) {
		n.op = opUnixDollar
	}
	return n
}

func (p *rparser) one(f func(rune) bool) *rnode {
	s := &rset{f: f}
	for r := rune(0); r < 128; r++ {
		if f(r) {
			s.ascii[r>>6] |= 1 << (r & 63)
		}
	}
	return &rnode{op: opSet, set: s, next: acceptNode}
}

func (p *rparser) atom() *rnode {
	var buf []rune
	prev := -1
	c := p.peek()
loop:
	for {
		switch c {
		case '*', '+', '?', '{':
			if len(buf) > 1 {
				p.at = prev
				buf = buf[:len(buf)-1]
			}
			break loop
		case '$', '.', '^', '(', '[', '|', ')':
			break loop
		case '\\':
			c = p.nextRaw()
			if c == 'p' || c == 'P' {
				if len(buf) > 0 {
					p.at--
					break loop
				}
				return p.one(p.property(c == 'P'))
			}
			p.at--
			prev = p.at
			c = p.escape(false, len(buf) == 0, false)
			if c >= 0 {
				buf = append(buf, c)
				c = p.peek()
				continue
			}
			if len(buf) == 0 {
				return p.root
			}
			p.at = prev
			break loop
		case 0:
			if p.at >= p.n {
				break loop
			}
		}
		prev = p.at
		buf = append(buf, c)
		c = p.next()
	}
	if len(buf) == 1 {
		return p.one(p.single(buf[0]))
	}
	return p.text(buf)
}

func foldRune(r rune, u bool) rune {
	if u {
		return unicode.ToLower(unicode.ToUpper(r))
	}
	if r >= 'A' && r <= 'Z' {
		return r + 32
	}
	return r
}

func (p *rparser) text(b []rune) *rnode {
	n := &rnode{op: opText, next: acceptNode, max: len(b)}
	fold, u := p.has(Pattern_CASE_INSENSITIVE), p.has(Pattern_UNICODE_CASE)
	var t []byte
	for _, r := range b {
		if fold {
			r = foldRune(r, u)
		}
		t = append(t, runeText(r)...)
	}
	n.text = bstr(t)
	if fold {
		n.op = opTextI
		if u {
			n.op = opTextU
		}
	}
	return n
}

// bytes of s that match t ignoring case, -1 = no
func foldPrefix(s, t string, u bool) int {
	i := 0
	for j := 0; j < len(t); {
		if i >= len(s) {
			return -1
		}
		a, w := decode(s[i:])
		b, v := decode(t[j:])
		if a != b && foldRune(a, u) != foldRune(b, u) {
			return -1
		}
		i += w
		j += v
	}
	return i
}

func (p *rparser) single(c rune) func(rune) bool {
	if p.has(Pattern_CASE_INSENSITIVE) {
		if p.has(Pattern_UNICODE_CASE) {
			up := unicode.ToUpper(c)
			if lo := unicode.ToLower(up); lo != up {
				return func(r rune) bool { return r == lo || foldRune(r, true) == lo }
			}
		} else if c|32 >= 'a' && c|32 <= 'z' {
			return func(r rune) bool { return r == c|32 || r == c&^32 }
		}
	}
	return func(r rune) bool { return r == c }
}

func (p *rparser) ref(n int) *rnode {
	for {
		c := p.peek()
		if c < '0' || c > '9' || p.groups-1 < n*10+int(c-'0') {
			break
		}
		n = n*10 + int(c-'0')
		p.read()
	}
	return p.backRef(n)
}

func (p *rparser) backRef(n int) *rnode {
	p.hasRef = true
	r := &rnode{op: opBackRef, group: n, next: acceptNode, on: p.has(Pattern_UNICODE_CASE)}
	if p.has(Pattern_CASE_INSENSITIVE) {
		r.kind = 1
	}
	return r
}

func asciiSpace(r rune) bool { return isSpaceRune(r) }
func asciiDigit(r rune) bool { return r >= '0' && r <= '9' }
func vertSpace(r rune) bool  { return r >= 10 && r <= 13 || r == 0x85 || r|1 == 0x2029 }
func horizSpace(r rune) bool {
	return r == 9 || r == ' ' || r == 0xa0 || r == 0x1680 || r == 0x180e || r >= 0x2000 && r <= 0x200a || r == 0x202f || r == 0x205f || r == 0x3000
}
func not(f func(rune) bool) func(rune) bool { return func(r rune) bool { return !f(r) } }

// a character, or -1 with p.root (outside a class) or p.set (inside one) made when create
func (p *rparser) escape(inClass, create, isRange bool) rune {
	c := p.skip()
	class := func(f func(rune) bool) rune {
		if create {
			p.set = f
			if !inClass {
				p.root = p.one(f)
			}
		}
		return -1
	}
	node := func(n *rnode) rune {
		if create {
			n.next = acceptNode
			p.root = n
		}
		return -1
	}
	switch c {
	case '0':
		return p.octal()
	case 'a':
		return 7
	case 'c':
		if p.at < p.n {
			return p.read() ^ 64
		}
		p.fail("Illegal control escape sequence")
	case 'd':
		return class(asciiDigit)
	case 'D':
		return class(not(asciiDigit))
	case 'e':
		return 27
	case 'f':
		return '\f'
	case 'h':
		return class(horizSpace)
	case 'H':
		return class(not(horizSpace))
	case 'n':
		return '\n'
	case 'N':
		p.unsupported(`\N`)
	case 'r':
		return '\r'
	case 's':
		return class(asciiSpace)
	case 'S':
		return class(not(asciiSpace))
	case 't':
		return '\t'
	case 'u':
		return p.unicodeEscape()
	case 'v':
		if isRange {
			return '\v'
		}
		return class(vertSpace)
	case 'V':
		return class(not(vertSpace))
	case 'w':
		return class(isWordRune)
	case 'W':
		return class(not(isWordRune))
	case 'x':
		return p.hex()
	}
	if !(c|32 >= 'a' && c|32 <= 'z' || c >= '1' && c <= '9') {
		return c
	}
	if !inClass {
		switch c {
		case '1', '2', '3', '4', '5', '6', '7', '8', '9':
			if create {
				p.root = p.ref(int(c - '0'))
			}
			return -1
		case 'A':
			return node(&rnode{op: opBegin})
		case 'b':
			if create && p.peek() == '{' && p.t[p.at+1] == 'g' {
				p.unsupported(`\b{g}`)
			}
			return node(&rnode{op: opBound})
		case 'B':
			return node(&rnode{op: opBound, on: true})
		case 'G':
			return node(&rnode{op: opLastMatch})
		case 'R':
			return node(&rnode{op: opLineEnding})
		case 'X':
			p.unsupported(`\X`)
		case 'Z':
			return node(p.dollar(false))
		case 'z':
			return node(&rnode{op: opEnd})
		case 'k':
			if p.read() != '<' {
				p.fail(`\k is not followed by '<' for named capturing group`)
			}
			name := p.groupName(p.read())
			g, ok := p.names[name]
			if !ok {
				p.fail("named capturing group <" + name + "> does not exist")
			}
			if create {
				p.root = p.backRef(g)
			}
			return -1
		}
	}
	p.fail("Illegal/unsupported escape sequence")
	return 0
}

func (p *rparser) class(consume bool) func(rune) bool {
	var prev func(rune) bool
	bits := map[rune]bool{}
	hasBits, neg := false, false
	inBits := func(r rune) bool { return bits[r] }
	or := func(a, b func(rune) bool) func(rune) bool {
		if a == nil {
			return b
		}
		return func(r rune) bool { return a(r) || b(r) }
	}
	c := p.next()
	if c == '^' && p.t[p.at-1] == '[' {
		c = p.next()
		neg = true
	}
	for {
		switch c {
		case '[':
			prev = or(prev, p.class(true))
			c = p.peek()
			continue
		case '&':
			c = p.next()
			if c != '&' {
				p.at--
				break
			}
			c = p.next()
			var right func(rune) bool
			for c != ']' && c != '&' {
				if c == '[' {
					right = or(right, p.class(true))
				} else {
					p.at--
					right = or(right, p.class(false))
				}
				c = p.peek()
			}
			if hasBits {
				prev = or(prev, inBits)
				hasBits = false
			}
			if prev == nil {
				if right == nil {
					p.fail("Bad class syntax")
				}
				prev = right
			} else if right != nil {
				l := prev
				prev = func(r rune) bool { return l(r) && right(r) }
			}
			continue
		case 0:
			if p.at >= p.n {
				p.fail("Unclosed character class")
			}
		case ']':
			if prev != nil || hasBits {
				if consume {
					p.next()
				}
				if hasBits {
					prev = or(prev, inBits)
				}
				if neg {
					return not(prev)
				}
				return prev
			}
		}
		if f := p.classRange(bits); f == nil {
			hasBits = true
		} else {
			prev = or(prev, f)
		}
		c = p.peek()
	}
}

func (p *rparser) bitsOrSingle(bits map[rune]bool, c rune) func(rune) bool {
	if c < 256 && !(p.has(Pattern_CASE_INSENSITIVE) && p.has(Pattern_UNICODE_CASE) && strings.ContainsRune("\u00ff\u00b5IiSsKk\u00c5\u00e5", c)) {
		if p.has(Pattern_CASE_INSENSITIVE) {
			if c < 128 {
				if c|32 >= 'a' && c|32 <= 'z' {
					bits[c|32], bits[c&^32] = true, true
				}
			} else if p.has(Pattern_UNICODE_CASE) {
				bits[unicode.ToLower(c)], bits[unicode.ToUpper(c)] = true, true
			}
		}
		bits[c] = true
		return nil
	}
	return p.single(c)
}

func (p *rparser) classRange(bits map[rune]bool) func(rune) bool {
	c := p.peek()
	if c == '\\' {
		c = p.nextRaw()
		if c == 'p' || c == 'P' {
			return p.property(c == 'P')
		}
		isRange := p.t[p.at+1] == '-'
		p.at--
		if c = p.escape(true, true, isRange); c == -1 {
			return p.set
		}
	} else {
		p.next()
	}
	if p.peek() != '-' {
		return p.bitsOrSingle(bits, c)
	}
	switch p.t[p.at+1] {
	case '[', ']':
		return p.bitsOrSingle(bits, c)
	}
	p.next()
	m := p.peek()
	if m == '\\' {
		m = p.escape(true, false, true)
	} else {
		p.next()
	}
	if m < c {
		p.fail("Illegal character range")
	}
	in := func(r rune) bool { return c <= r && r <= m }
	if !p.has(Pattern_CASE_INSENSITIVE) {
		return in
	}
	if p.has(Pattern_UNICODE_CASE) {
		return func(r rune) bool {
			up := unicode.ToUpper(r)
			return in(r) || in(up) || in(unicode.ToLower(up))
		}
	}
	return func(r rune) bool {
		return in(r) || r < 128 && (in(unicode.ToUpper(r)) || in(unicode.ToLower(r)))
	}
}

func (p *rparser) property(comp bool) func(rune) bool {
	name := ""
	if c := p.next(); c != '{' {
		name = string(p.read())
	} else {
		p.at++
		from := p.at
		for p.at < p.n && p.t[p.at] != '}' {
			p.at++
		}
		p.at++
		if p.at > p.n {
			p.fail("Unclosed character family")
		}
		if from+1 >= p.at {
			p.fail("Empty character family")
		}
		name = string(p.t[from : p.at-1])
	}
	f := propertyOf(name, p.has(Pattern_CASE_INSENSITIVE))
	if f == nil {
		if strings.HasPrefix(name, "In") || strings.Contains(name, "=") {
			p.unsupported("\\p{" + name + "}")
		}
		p.fail("Unknown character property name {" + name + "}")
	}
	if comp {
		return not(f)
	}
	return f
}

func propertyOf(name string, fold bool) func(rune) bool {
	rng := func(a, b rune) func(rune) bool { return func(r rune) bool { return r >= a && r <= b } }
	letter := func(r rune) bool { return r|32 >= 'a' && r|32 <= 'z' }
	if fold {
		switch name {
		case "javaLowerCase", "javaUpperCase", "javaTitleCase", "IsLowercase", "IsUppercase", "IsTitlecase":
			return anyCase
		}
	}
	switch name {
	case "Lower":
		if fold {
			return letter
		}
		return rng('a', 'z')
	case "Upper":
		if fold {
			return letter
		}
		return rng('A', 'Z')
	case "ASCII":
		return rng(0, 127)
	case "Alpha":
		return letter
	case "Digit":
		return rng('0', '9')
	case "Alnum":
		return isAlnum
	case "Punct":
		return func(r rune) bool { return r > ' ' && r < 127 && !isAlnum(r) }
	case "Graph":
		return rng('!', '~')
	case "Print":
		return rng(' ', '~')
	case "Blank":
		return func(r rune) bool { return r == ' ' || r == '\t' }
	case "Cntrl":
		return func(r rune) bool { return r >= 0 && r < 32 || r == 127 }
	case "XDigit":
		return func(r rune) bool { return r >= '0' && r <= '9' || r|32 >= 'a' && r|32 <= 'f' }
	case "Space":
		return asciiSpace
	case "javaLowerCase":
		return func(r rune) bool { return unicode.IsLower(r) || unicode.Is(unicode.Other_Lowercase, r) }
	case "javaUpperCase":
		return func(r rune) bool { return unicode.IsUpper(r) || unicode.Is(unicode.Other_Uppercase, r) }
	case "javaWhitespace":
		return Character_isWhitespace_int
	case "javaLetter":
		return unicode.IsLetter
	case "javaDigit":
		return Character_isDigit_int
	case "javaLetterOrDigit":
		return func(r rune) bool { return unicode.IsLetter(r) || Character_isDigit_int(r) }
	case "IsAlphabetic":
		return func(r rune) bool { return unicode.In(r, unicode.L, unicode.Nl, unicode.Other_Alphabetic) }
	case "IsLetter":
		return unicode.IsLetter
	case "IsDigit":
		return Character_isDigit_int
	case "IsPunctuation":
		return func(r rune) bool { return unicode.Is(unicode.P, r) }
	case "IsWhite_Space", "IsWhiteSpace":
		return unicode.IsSpace
	case "IsUppercase":
		return func(r rune) bool { return unicode.IsUpper(r) || unicode.Is(unicode.Other_Uppercase, r) }
	case "IsLowercase":
		return func(r rune) bool { return unicode.IsLower(r) || unicode.Is(unicode.Other_Lowercase, r) }
	}
	if len(name) <= 2 || strings.HasPrefix(name, "Is") && len(name) <= 4 {
		if t, ok := unicode.Categories[strings.TrimPrefix(name, "Is")]; ok {
			if fold && (t == unicode.Lu || t == unicode.Ll || t == unicode.Lt) {
				return func(r rune) bool { return unicode.In(r, unicode.Lu, unicode.Ll, unicode.Lt) }
			}
			return func(r rune) bool { return unicode.Is(t, r) }
		}
	}
	return nil
}

func anyCase(r rune) bool {
	return unicode.In(r, unicode.Lu, unicode.Ll, unicode.Lt, unicode.Other_Lowercase, unicode.Other_Uppercase)
}

func (p *rparser) groupName(c rune) string {
	if !(c|32 >= 'a' && c|32 <= 'z') {
		p.fail("capturing group name does not start with a Latin letter")
	}
	b := ""
	for ; isAlnum(c); c = p.read() {
		b += string(c)
	}
	if c != '>' {
		p.fail("named capturing group is missing trailing '>'")
	}
	return b
}

func (p *rparser) newGroup(capture bool) (*rnode, *rnode) {
	g := 0
	if capture {
		g = p.groups
		p.groups++
	}
	l := p.locals
	p.locals++
	return &rnode{op: opHead, local: l}, &rnode{op: opTail, local: l, group: g, next: acceptNode}
}

func (p *rparser) group() *rnode {
	save, loops := p.flags, len(p.loops)
	capture := false
	var head, tail *rnode
	inside := func(cap bool) {
		capture = cap
		head, tail = p.newGroup(cap)
		head.next = p.expr(tail)
	}
	if p.next() != '?' {
		inside(true)
	} else {
		switch c := p.skip(); c {
		case ':':
			inside(false)
		case '=', '!':
			inside(false)
			head = &rnode{op: opAhead, on: c == '!', body: head, next: acceptNode}
			tail = head
		case '>':
			inside(false)
			head = &rnode{op: opQues, kind: independent, body: head, next: acceptNode}
			tail = head
		case '<':
			c = p.read()
			if c != '=' && c != '!' {
				name := p.groupName(c)
				if _, ok := p.names[name]; ok {
					p.fail("Named capturing group <" + name + "> is already defined")
				}
				capture = true
				head, tail = p.newGroup(true)
				p.names[name] = p.groups - 1
				head.next = p.expr(tail)
				break
			}
			inside(false)
			tail.next = behindEnd
			info := treeInfo{valid: true, fixed: true}
			info.study(head)
			if !info.valid {
				p.fail("Look-behind group does not have an obvious maximum length")
			}
			head = &rnode{op: opBehind, on: c == '!', body: head, min: info.min, max: int(info.max), next: acceptNode}
			tail = head
			p.loops = p.loops[:loops]
		case '$', '@':
			p.fail("Unknown group type")
		default:
			p.at--
			p.inlineFlags()
			c = p.read()
			if c == ')' {
				return nil
			}
			if c != ':' {
				p.fail("Unknown inline modifier")
			}
			inside(false)
		}
	}
	c := p.t[p.at]
	p.at++
	if p.has(Pattern_COMMENTS) && (isSpaceRune(c) || c == '#') {
		p.at--
		c = p.read()
	}
	if c != ')' {
		p.fail("Unclosed group")
	}
	p.flags = save
	node := p.closure(head)
	if node == head {
		p.root = tail
		return node
	}
	if head == tail {
		p.root = node
		return node
	}
	p.loops = p.loops[:loops]
	if node.kind == possessive {
		p.root = node
		return node
	}
	if node.op == opQues {
		conn := &rnode{op: opConn, next: acceptNode}
		tail.next = conn
		b := &rnode{op: opBranch, body: conn, alts: []*rnode{head, nil}}
		if node.kind == lazy {
			b.alts[0], b.alts[1] = nil, head
		}
		p.root = conn
		return b
	}
	info := treeInfo{valid: true, fixed: true}
	info.study(head)
	if info.fixed {
		g := &rnode{op: opGroupCurly, kind: node.kind, body: head.next, min: node.min, max: node.max, local: tail.local, group: tail.group, on: capture, next: acceptNode}
		p.root = g
		return g
	}
	loop := &rnode{op: opLoop, body: head, min: node.min, max: node.max, local: head.local, count: p.locals, memo: -1, next: acceptNode}
	p.locals++
	if node.kind == lazy {
		loop.op = opLazyLoop
	} else if node.max == maxReps {
		p.loops = append(p.loops, loop)
	}
	tail.next = loop
	p.root = loop
	return &rnode{op: opProlog, body: loop}
}

func (p *rparser) inlineFlags() {
	on := true
	for c := p.peek(); ; c = p.next() {
		f := int32(0)
		switch c {
		case 'i':
			f = Pattern_CASE_INSENSITIVE
		case 'm':
			f = Pattern_MULTILINE
		case 's':
			f = Pattern_DOTALL
		case 'd':
			f = Pattern_UNIX_LINES
		case 'u':
			f = Pattern_UNICODE_CASE
		case 'x':
			f = Pattern_COMMENTS
		case 'c', 'U':
			p.unsupported("(?" + string(c) + ")")
		case '-':
			if !on {
				return
			}
			on = false
			continue
		default:
			return
		}
		if on {
			p.flags |= f
		} else {
			p.flags &^= f
		}
	}
}

func (p *rparser) qtype() uint8 {
	switch p.next() {
	case '?':
		p.next()
		return lazy
	case '+':
		p.next()
		return possessive
	}
	return greedy
}

func (p *rparser) many(prev *rnode, low int) *rnode {
	k := p.qtype()
	if k == greedy && prev.op == opSet {
		return &rnode{op: opSetGreedy, set: prev.set, min: low, max: maxReps, next: acceptNode}
	}
	return &rnode{op: opCurly, kind: k, body: prev, min: low, max: maxReps, next: acceptNode}
}

func (p *rparser) closure(prev *rnode) *rnode {
	switch p.peek() {
	case '?':
		return &rnode{op: opQues, kind: p.qtype(), body: prev, next: acceptNode}
	case '*':
		return p.many(prev, 0)
	case '+':
		return p.many(prev, 1)
	case '{':
	default:
		return prev
	}
	c := p.skip()
	if !asciiDigit(c) {
		p.fail("Illegal repetition")
	}
	number := func() int {
		n := 0
		for ; asciiDigit(c); c = p.read() {
			if n = n*10 + int(c-'0'); n > maxReps {
				p.fail("Illegal repetition range")
			}
		}
		return n
	}
	low := number()
	high := low
	if c == ',' {
		if c = p.read(); c == '}' {
			p.at--
			return p.many(prev, low)
		}
		high = number()
	}
	if c != '}' {
		p.fail("Unclosed counted closure")
	}
	if high < low {
		p.fail("Illegal repetition range")
	}
	p.at--
	if low == 0 && high == 1 {
		return &rnode{op: opQues, kind: p.qtype(), body: prev, next: acceptNode}
	}
	k := p.qtype()
	if k == greedy && prev.op == opSet {
		return &rnode{op: opSetGreedy, set: prev.set, min: low, max: high, next: acceptNode}
	}
	return &rnode{op: opCurly, kind: k, body: prev, min: low, max: high, next: acceptNode}
}

func (p *rparser) octal() rune {
	is := func(r rune, top rune) bool { return r >= '0' && r <= top }
	a := p.read()
	if !is(a, '7') {
		p.fail("Illegal octal escape sequence")
	}
	b := p.read()
	if !is(b, '7') {
		p.at--
		return a - '0'
	}
	c := p.read()
	if is(c, '7') && is(a, '3') {
		return (a-'0')*64 + (b-'0')*8 + c - '0'
	}
	p.at--
	return (a-'0')*8 + b - '0'
}

func hexOf(r rune) rune {
	switch {
	case r >= '0' && r <= '9':
		return r - '0'
	case r|32 >= 'a' && r|32 <= 'f':
		return r | 32 - 'a' + 10
	}
	return -1
}

func (p *rparser) hex() rune {
	a := p.read()
	if hexOf(a) >= 0 {
		if b := p.read(); hexOf(b) >= 0 {
			return hexOf(a)*16 + hexOf(b)
		}
	} else if a == '{' && hexOf(p.peek()) >= 0 {
		v := rune(0)
		c := p.read()
		for ; hexOf(c) >= 0; c = p.read() {
			if v = v<<4 + hexOf(c); v > unicode.MaxRune {
				p.fail("Hexadecimal codepoint is too big")
			}
		}
		if c != '}' {
			p.fail("Unclosed hexadecimal escape sequence")
		}
		return v
	}
	p.fail("Illegal hexadecimal escape sequence")
	return 0
}

func (p *rparser) unit() rune {
	v := rune(0)
	for i := 0; i < 4; i++ {
		h := hexOf(p.read())
		if h < 0 {
			p.fail("Illegal Unicode escape sequence")
		}
		v = v*16 + h
	}
	return v
}

func (p *rparser) unicodeEscape() rune {
	v := p.unit()
	if v >= 0xD800 && v < 0xDC00 {
		at := p.at
		if p.read() == '\\' && p.read() == 'u' {
			if w := p.unit(); w >= 0xDC00 && w < 0xE000 {
				return (v-0xD800)<<10 + w - 0xDC00 + 0x10000
			}
		}
		p.at = at
	}
	return v
}

// lengths wrap at 32 bits like Java's, it accepts some look-behinds only because of that
type treeInfo struct {
	min          int
	max          int32
	valid, fixed bool
}

func (t *treeInfo) study(n *rnode) {
	for ; n != nil; n = n.next {
		switch n.op {
		case opAccept, opLast, opConn, opBehindEnd:
			return
		case opSet:
			t.min++
			t.max++
		case opText, opTextI, opTextU:
			t.min += n.max
			t.max += int32(n.max)
		case opLineEnding:
			t.min++
			t.max += 2
		case opSetGreedy:
			t.min += n.min
			switch {
			case n.max == maxReps:
				if t.valid {
					t.max += maxReps
				}
			case t.valid:
				m := int32(n.max) + t.max
				t.valid = m >= t.max
				t.max = m
			default:
				t.max = 1
			}
			t.fixed = t.fixed && n.min == n.max
		case opBackRef:
			t.valid = false
		case opQues:
			low := t.min
			t.study(n.body)
			if n.kind != independent {
				t.min = low
				t.fixed = false
			}
		case opCurly, opGroupCurly:
			b := treeInfo{valid: true, fixed: true}
			b.study(n.body)
			t.min = min(t.min+b.min*n.min, 0xFFFFFFF)
			if t.valid && b.valid {
				m := b.max*int32(n.max) + t.max
				t.valid = m >= t.max
				t.max = m
			} else {
				t.max, t.valid = b.max, false
			}
			t.fixed = t.fixed && b.fixed && n.min == n.max
		case opBranch:
			low, high := 1<<31, int32(-1)
			for _, a := range n.alts {
				b := treeInfo{valid: true, fixed: true}
				if a != nil {
					b.study(a)
				}
				low, high = min(low, b.min), max(high, b.max)
				t.valid = t.valid && b.valid
			}
			b := treeInfo{valid: true, fixed: true}
			b.study(n.body.next)
			t.min += low + b.min
			t.max += high + b.max
			t.valid = t.valid && b.valid
			t.fixed = false
			return
		case opProlog, opLoop, opLazyLoop:
			t.valid, t.fixed = false, false
			return
		}
	}
}
