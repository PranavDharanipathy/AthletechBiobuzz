package jrt

import "strings"

func isWordRune(r rune) bool { return r == '_' || isAlnum(r) }

func isAlnum(r rune) bool { return r >= '0' && r <= '9' || r|32 >= 'a' && r|32 <= 'z' }

func isLineEnd(r rune) bool { return r == '\n' || r == '\r' || r|1 == 0x2029 || r == 0x85 }

// tries n at i; true = everything to the end matched (m.last, m.caps are set)
func (m *Matcher) run(n *rnode, i int) bool {
	s := m.s
	for {
		switch n.op {
		case opAccept:
			m.last = i
			m.caps[0], m.caps[1] = m.first, i
			return true
		case opLast:
			if m.full && i != len(s) {
				return false
			}
			m.last = i
			m.caps[0], m.caps[1] = m.first, i
			return true
		case opBehindEnd:
			return i == m.behindTo
		case opSet:
			if i >= len(s) {
				return false
			}
			if c := s[i]; c < 0x80 {
				if n.set.ascii[c>>6]&(1<<(c&63)) == 0 {
					return false
				}
				i++
			} else {
				r, w := decode(s[i:])
				if !n.set.f(r) {
					return false
				}
				i += w
			}
		case opText:
			if !strings.HasPrefix(s[i:], n.text) {
				return false
			}
			i += len(n.text)
		case opTextI, opTextU:
			w := foldPrefix(s[i:], n.text, n.op == opTextU)
			if w < 0 {
				return false
			}
			i += w
		case opBegin:
			if i != 0 {
				return false
			}
		case opEnd:
			if i != len(s) {
				return false
			}
		case opCaret:
			if i == len(s) {
				return false
			}
			if i > 0 {
				r, _ := decodeLast(s[:i])
				if !isLineEnd(r) || r == '\r' && s[i] == '\n' {
					return false
				}
			}
		case opUnixCaret:
			if i > 0 && s[i-1] != '\n' || i == len(s) {
				return false
			}
		case opDollar:
			if i < len(s) {
				r, w := decode(s[i:])
				if !isLineEnd(r) || r == '\n' && i > 0 && s[i-1] == '\r' {
					return false
				}
				if !n.on && i+w != len(s) && s[i:] != "\r\n" {
					return false
				}
			}
		case opUnixDollar:
			if i < len(s) && (s[i] != '\n' || !n.on && i != len(s)-1) {
				return false
			}
		case opLastMatch:
			if i != m.oldLast {
				return false
			}
		case opLineEnding:
			if i >= len(s) {
				return false
			}
			r, w := decode(s[i:])
			if r == '\r' && i+1 < len(s) && s[i+1] == '\n' && m.run(n.next, i+2) {
				return true
			}
			if !isLineEnd(r) && r != '\v' && r != '\f' {
				return false
			}
			i += w
		case opBound:
			l, r := false, false
			if i > 0 {
				c, _ := decodeLast(s[:i])
				l = isWordRune(c)
			}
			if i < len(s) {
				c, _ := decode(s[i:])
				r = isWordRune(c)
			}
			if (l != r) == n.on {
				return false
			}
		case opQues:
			switch n.kind {
			case greedy:
				if m.run(n.body, i) && m.run(n.next, m.last) {
					return true
				}
			case lazy:
				if m.run(n.next, i) {
					return true
				}
				if !m.run(n.body, i) {
					return false
				}
				i = m.last
			case possessive:
				if m.run(n.body, i) {
					i = m.last
				}
			default:
				if !m.run(n.body, i) {
					return false
				}
				i = m.last
			}
		case opSetGreedy:
			j, c := i, 0
			for j < len(s) && c < n.max {
				if s[j] < 0x80 {
					if n.set.ascii[s[j]>>6]&(1<<(s[j]&63)) == 0 {
						break
					}
					j++
				} else {
					r, w := decode(s[j:])
					if !n.set.f(r) {
						break
					}
					j += w
				}
				c++
			}
			if c > 0 && n.max != maxReps {
				m.last = j // Java leaves it here, and \G sees it after a failed try
			}
			for ; c > n.min; c-- {
				if m.run(n.next, j) {
					return true
				}
				if s[j-1] < 0x80 {
					j--
				} else {
					_, w := decodeLast(s[:j])
					j -= w
				}
			}
			if c < n.min {
				return false
			}
			i = j
		case opCurly:
			return m.curly(n, i)
		case opGroupCurly:
			return m.groupCurly(n, i)
		case opConn:
		case opBranch:
			for _, a := range n.alts {
				if a == nil {
					a = n.body
				}
				if m.run(a, i) {
					return true
				}
			}
			return false
		case opHead:
			save := m.locals[n.local]
			m.locals[n.local] = i
			ok := m.run(n.next, i)
			m.locals[n.local] = save
			return ok
		case opTail:
			t := m.locals[n.local]
			if t < 0 {
				m.last = i
				return true
			}
			if n.group == 0 {
				break
			}
			a, b := m.caps[2*n.group], m.caps[2*n.group+1]
			m.caps[2*n.group], m.caps[2*n.group+1] = t, i
			if m.run(n.next, i) {
				return true
			}
			m.caps[2*n.group], m.caps[2*n.group+1] = a, b
			return false
		case opProlog:
			return m.loopInit(n.body, i)
		case opLoop:
			if i > m.locals[n.local] {
				c := m.locals[n.count]
				if c < n.min {
					m.locals[n.count] = c + 1
					if m.run(n.body, i) {
						return true
					}
					m.locals[n.count] = c
					return false
				}
				if c < n.max && !m.seen(n.memo, i) {
					m.locals[n.count] = c + 1
					if m.run(n.body, i) {
						return true
					}
					m.locals[n.count] = c
					m.see(n.memo, i)
				}
			}
		case opLazyLoop:
			if i > m.locals[n.local] {
				c := m.locals[n.count]
				if c >= n.min && m.run(n.next, i) {
					return true
				}
				if c >= n.max {
					return false
				}
				m.locals[n.count] = c + 1
				if m.run(n.body, i) {
					return true
				}
				m.locals[n.count] = c
				return false
			}
		case opBackRef:
			a, b := m.caps[2*n.group], m.caps[2*n.group+1]
			if a < 0 {
				return false
			}
			t := s[a:b]
			w := len(t)
			switch {
			case n.kind == 0:
				if !strings.HasPrefix(s[i:], t) {
					return false
				}
			default:
				if w = foldPrefix(s[i:], t, n.on); w < 0 {
					return false
				}
			}
			i += w
		case opAhead:
			if m.run(n.body, i) == n.on {
				return false
			}
		case opBehind:
			if m.behind(n, i) == n.on {
				return false
			}
		}
		n = n.next
	}
}

func (m *Matcher) seen(memo, i int) bool {
	return memo >= 0 && m.memos[memo] != nil && m.memos[memo][i>>6]&(1<<(i&63)) != 0
}

func (m *Matcher) see(memo, i int) {
	if memo < 0 {
		return
	}
	if m.memos[memo] == nil {
		m.memos[memo] = make([]uint64, len(m.s)>>6+1)
	}
	m.memos[memo][i>>6] |= 1 << (i & 63)
}

func (m *Matcher) loopInit(n *rnode, i int) bool {
	save := m.locals[n.count]
	ok := false
	switch {
	case n.min > 0:
		m.locals[n.count] = 1
		ok = m.run(n.body, i)
	case n.op == opLazyLoop:
		if ok = m.run(n.next, i); !ok && n.max > 0 {
			m.locals[n.count] = 1
			ok = m.run(n.body, i)
		}
	default:
		if n.max > 0 {
			m.locals[n.count] = 1
			ok = m.run(n.body, i)
		}
		if !ok {
			ok = m.run(n.next, i)
		}
	}
	m.locals[n.count] = save
	return ok
}

func (m *Matcher) behind(n *rnode, i int) bool {
	save := m.behindTo
	m.behindTo = i
	ok := false
	top := n.max
	if top < 0 && int(m.outside(i))-top > maxReps {
		top = maxReps
	}
	for c, j := 0, i; c <= top; c++ {
		if c >= n.min && m.run(n.body, j) {
			ok = true
			break
		}
		if j == 0 {
			break
		}
		_, w := decodeLast(m.s[:j])
		j -= w
	}
	m.behindTo = save
	return ok
}

func (m *Matcher) curly(n *rnode, i int) bool {
	j := 0
	for ; j < n.min; j++ {
		if !m.run(n.body, i) {
			return false
		}
		i = m.last
	}
	switch n.kind {
	case greedy:
		return m.curlyGreedy(n, i, j)
	case lazy:
		for {
			if m.run(n.next, i) {
				return true
			}
			if j >= n.max || !m.run(n.body, i) || i == m.last {
				return false
			}
			i = m.last
			j++
		}
	}
	for ; j < n.max && m.run(n.body, i) && i != m.last; j++ {
		i = m.last
	}
	return m.run(n.next, i)
}

func (m *Matcher) curlyGreedy(n *rnode, i, j int) bool {
	if j >= n.max || !m.run(n.body, i) || m.last == i {
		return m.run(n.next, i)
	}
	low := j
	k := m.last - i
	i = m.last
	j++
	for j < n.max && m.run(n.body, i) {
		if i+k != m.last {
			if m.curlyGreedy(n, m.last, j+1) {
				return true
			}
			break
		}
		i += k
		j++
	}
	for ; j >= low; j-- {
		if m.run(n.next, i) {
			return true
		}
		i -= k
	}
	return false
}

func (m *Matcher) setCap(n *rnode, a, b int) {
	if n.on {
		m.caps[2*n.group], m.caps[2*n.group+1] = a, b
	}
}

func (m *Matcher) groupCurly(n *rnode, i int) bool {
	save := m.locals[n.local]
	a, b := m.caps[2*n.group], m.caps[2*n.group+1]
	m.locals[n.local] = -1
	ok := true
	for j := 0; j < n.min; j++ {
		if !m.run(n.body, i) {
			ok = false
			break
		}
		m.setCap(n, i, m.last)
		i = m.last
	}
	if ok {
		if n.kind == greedy {
			ok = m.groupGreedy(n, i, n.min)
		} else {
			ok = m.groupLazy(n, i, n.min)
		}
	}
	if !ok {
		m.locals[n.local] = save
		m.setCap(n, a, b)
	}
	return ok
}

func (m *Matcher) groupLazy(n *rnode, i, j int) bool {
	for {
		if m.run(n.next, i) {
			return true
		}
		if j >= n.max || !m.run(n.body, i) || i == m.last {
			return false
		}
		m.setCap(n, i, m.last)
		i = m.last
		j++
	}
}

func (m *Matcher) groupGreedy(n *rnode, i, j int) bool {
	low := j
	a, b := m.caps[2*n.group], m.caps[2*n.group+1]
	if j < n.max && m.run(n.body, i) {
		k := m.last - i
		if k > 0 {
			for {
				m.setCap(n, i, i+k)
				i += k
				if j++; j >= n.max || !m.run(n.body, i) {
					break
				}
				if i+k != m.last {
					if m.groupGreedy(n, i, j) {
						return true
					}
					break
				}
			}
			for ; j > low; j-- {
				if m.run(n.next, i) {
					m.setCap(n, i-k, i)
					return true
				}
				i -= k
				m.setCap(n, i-k, i)
			}
		}
	}
	m.setCap(n, a, b)
	return m.run(n.next, i)
}
