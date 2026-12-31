package jrt

// HashMap.TreeNode: bins of 8 and more in tables of 64 and more

func (c *hashCore) treeifyBin(x int32) {
	if len(c.tab) < minTreeTable {
		c.resize()
		return
	}
	i := x & int32(len(c.tab)-1)
	var prev *node
	for e := c.tab[i]; e != nil; e = e.next {
		e.tree = &treeLinks{prev: prev}
		prev = e
	}
	if c.tab[i] != nil {
		c.treeify(c.tab[i])
	}
}

func treeRoot(e *node) *node {
	for e.tree.parent != nil {
		e = e.tree.parent
	}
	return e
}

// 0 when the key isn't Comparable, as comparableClassFor: enums aren't either (their class has Enum<E>, not Comparable<E>)
func comparableFor[K any]() func(a, b K) int32 {
	c := cmpOwn[K]()
	if c == nil || !isPointer[K]() {
		return func(a, b K) int32 { return compareSame(a, b) }
	}
	return func(a, b K) int32 {
		if isNullOf(a) || isNullOf(b) {
			return 0
		}
		return c(a, b)
	}
}

func compareSame(a, b any) int32 {
	a, b = Obj(a), Obj(b)
	if a == nil || b == nil || ClassName(a) != ClassName(b) {
		return 0
	}
	switch a.(type) {
	case enumer:
		return 0
	case string, float64, int32, int64, bool, uint16, int16, int8, float32, comparer:
		return Compare(a, b)
	}
	return 0
}

func tieBreak(a, b any) int32 {
	a, b = Obj(a), Obj(b)
	if a != nil && b != nil {
		if d := String_compareTo(ClassName(a), ClassName(b)); d != 0 {
			return d
		}
	}
	if identityOf(a) <= identityOf(b) {
		return -1
	}
	return 1
}

func identityOf(x any) int32 {
	if x == nil {
		return 0
	}
	return IdentityHash(x)
}

// how a bin's keys compare, made when the first bin becomes a tree
type treeKeys struct {
	same func(a, b *node) bool
	cmp  func(a, b *node) int32
	tie  func(a, b *node) int32
}

func treeKeysFor[K any](eq func(a, b K) bool) *treeKeys {
	c := comparableFor[K]()
	return &treeKeys{
		same: func(a, b *node) bool { return eq(keyOf[K](a), keyOf[K](b)) },
		cmp:  func(a, b *node) int32 { return c(keyOf[K](a), keyOf[K](b)) },
		tie:  func(a, b *node) int32 { return tieBreak(keyOf[K](a), keyOf[K](b)) },
	}
}

// the node with the hash x and the key of k
func (t *treeKeys) find(p *node, x int32, k *node) *node {
	for p != nil {
		l, r := p.tree.left, p.tree.right
		switch {
		case p.hash > x:
			p = l
		case p.hash < x:
			p = r
		case t.same(k, p):
			return p
		case l == nil:
			p = r
		case r == nil:
			p = l
		default:
			if d := t.cmp(k, p); d != 0 {
				if d < 0 {
					p = l
				} else {
					p = r
				}
			} else if q := t.find(r, x, k); q != nil {
				return q
			} else {
				p = l
			}
		}
	}
	return nil
}

func (c *hashCore) treeify(head *node) {
	var root *node
	for x := head; x != nil; x = x.next {
		x.tree.left, x.tree.right = nil, nil
		if root == nil {
			x.tree.parent, x.tree.red = nil, false
			root = x
			continue
		}
		for p := root; ; {
			var d int32
			switch {
			case p.hash > x.hash:
				d = -1
			case p.hash < x.hash:
				d = 1
			default:
				if d = c.keys.cmp(x, p); d == 0 {
					d = c.keys.tie(x, p)
				}
			}
			up := p
			if d <= 0 {
				p = p.tree.left
			} else {
				p = p.tree.right
			}
			if p == nil {
				x.tree.parent = up
				if d <= 0 {
					up.tree.left = x
				} else {
					up.tree.right = x
				}
				root = insertFix(root, x)
				break
			}
		}
	}
	c.rootToFront(root)
}

func (c *hashCore) rootToFront(root *node) {
	if root == nil || len(c.tab) == 0 {
		return
	}
	i := root.hash & int32(len(c.tab)-1)
	first := c.tab[i]
	if root == first {
		return
	}
	c.tab[i] = root
	before, next := root.tree.prev, root.next
	if next != nil {
		next.tree.prev = before
	}
	if before != nil {
		before.next = next
	}
	if first != nil {
		first.tree.prev = root
	}
	root.next = first
	root.tree.prev = nil
}

func untreeifyBin(head *node) *node {
	for e := head; e != nil; e = e.next {
		e.tree = nil
	}
	return head
}

// where k is in the bin, or the node it goes under
func (t *treeKeys) place(first *node, x int32, k *node) (old, up *node, left bool) {
	searched := false
	for p := treeRoot(first); ; {
		var d int32
		switch {
		case p.hash > x:
			d = -1
		case p.hash < x:
			d = 1
		case t.same(k, p):
			return p, nil, false
		default:
			if d = t.cmp(k, p); d == 0 {
				if !searched {
					searched = true
					if q := t.find(p.tree.left, x, k); q != nil {
						return q, nil, false
					}
					if q := t.find(p.tree.right, x, k); q != nil {
						return q, nil, false
					}
				}
				d = t.tie(k, p)
			}
		}
		up = p
		if d <= 0 {
			p = p.tree.left
		} else {
			p = p.tree.right
		}
		if p == nil {
			return nil, up, d <= 0
		}
	}
}

// e.next is already what comes after up
func (c *hashCore) addTree(first, up, e *node, left bool) {
	root := treeRoot(first)
	e.tree = &treeLinks{parent: up, prev: up}
	if left {
		up.tree.left = e
	} else {
		up.tree.right = e
	}
	up.next = e
	if e.next != nil {
		e.next.tree.prev = e
	}
	c.rootToFront(insertFix(root, e))
}

func (c *hashCore) removeTree(p *node, movable bool) {
	i := p.hash & int32(len(c.tab)-1)
	first := c.tab[i]
	root := first
	succ, pred := p.next, p.tree.prev
	if pred == nil {
		first = succ
		c.tab[i] = succ
	} else {
		pred.next = succ
	}
	if succ != nil {
		succ.tree.prev = pred
	}
	if first == nil {
		return
	}
	root = treeRoot(root)
	if movable && (root.tree.right == nil || root.tree.left == nil || root.tree.left.tree.left == nil) {
		c.tab[i] = untreeifyBin(first)
		return
	}
	t := p.tree
	var repl *node
	switch {
	case t.left != nil && t.right != nil:
		pl, pr := t.left, t.right
		s := pr
		for s.tree.left != nil {
			s = s.tree.left
		}
		s.tree.red, t.red = t.red, s.tree.red
		sr, pp := s.tree.right, t.parent
		if s == pr {
			t.parent = s
			s.tree.right = p
		} else {
			sp := s.tree.parent
			t.parent = sp
			if sp != nil {
				if s == sp.tree.left {
					sp.tree.left = p
				} else {
					sp.tree.right = p
				}
			}
			s.tree.right = pr
			pr.tree.parent = s
		}
		t.left = nil
		t.right = sr
		if sr != nil {
			sr.tree.parent = p
		}
		s.tree.left = pl
		pl.tree.parent = s
		s.tree.parent = pp
		if pp == nil {
			root = s
		} else if p == pp.tree.left {
			pp.tree.left = s
		} else {
			pp.tree.right = s
		}
		repl = p
		if sr != nil {
			repl = sr
		}
	case t.left != nil:
		repl = t.left
	case t.right != nil:
		repl = t.right
	default:
		repl = p
	}
	if repl != p {
		pp := t.parent
		repl.tree.parent = pp
		if pp == nil {
			root = repl
			root.tree.red = false
		} else if p == pp.tree.left {
			pp.tree.left = repl
		} else {
			pp.tree.right = repl
		}
		t.left, t.right, t.parent = nil, nil, nil
	}
	r := root
	if !t.red {
		r = deleteFix(root, repl)
	}
	if repl == p {
		pp := t.parent
		t.parent = nil
		if pp != nil {
			if p == pp.tree.left {
				pp.tree.left = nil
			} else if p == pp.tree.right {
				pp.tree.right = nil
			}
		}
	}
	if movable {
		c.rootToFront(r)
	}
}

func (c *hashCore) splitTree(e *node, j, bit int32) {
	var loHead, loTail, hiHead, hiTail *node
	lo, hi := 0, 0
	for e != nil {
		next := e.next
		e.next = nil
		if e.hash&bit == 0 {
			e.tree.prev = loTail
			if loTail == nil {
				loHead = e
			} else {
				loTail.next = e
			}
			loTail = e
			lo++
		} else {
			e.tree.prev = hiTail
			if hiTail == nil {
				hiHead = e
			} else {
				hiTail.next = e
			}
			hiTail = e
			hi++
		}
		e = next
	}
	place := func(i int32, head *node, n int, other bool) {
		if head == nil {
			return
		}
		c.tab[i] = head
		if n <= untreeify {
			untreeifyBin(head)
		} else if other {
			c.treeify(head)
		}
	}
	place(j, loHead, lo, hiHead != nil)
	place(j+bit, hiHead, hi, loHead != nil)
}

func isRed(e *node) bool { return e != nil && e.tree.red }

func rotateLeft(root, p *node) *node {
	if p == nil || p.tree.right == nil {
		return root
	}
	r := p.tree.right
	rl := r.tree.left
	p.tree.right = rl
	if rl != nil {
		rl.tree.parent = p
	}
	pp := p.tree.parent
	r.tree.parent = pp
	if pp == nil {
		root = r
		r.tree.red = false
	} else if pp.tree.left == p {
		pp.tree.left = r
	} else {
		pp.tree.right = r
	}
	r.tree.left = p
	p.tree.parent = r
	return root
}

func rotateRight(root, p *node) *node {
	if p == nil || p.tree.left == nil {
		return root
	}
	l := p.tree.left
	lr := l.tree.right
	p.tree.left = lr
	if lr != nil {
		lr.tree.parent = p
	}
	pp := p.tree.parent
	l.tree.parent = pp
	if pp == nil {
		root = l
		l.tree.red = false
	} else if pp.tree.right == p {
		pp.tree.right = l
	} else {
		pp.tree.left = l
	}
	l.tree.right = p
	p.tree.parent = l
	return root
}

func insertFix(root, x *node) *node {
	x.tree.red = true
	for {
		xp := x.tree.parent
		if xp == nil {
			x.tree.red = false
			return x
		}
		xpp := xp.tree.parent
		if !xp.tree.red || xpp == nil {
			return root
		}
		xppl, xppr := xpp.tree.left, xpp.tree.right
		if xp == xppl {
			if isRed(xppr) {
				xppr.tree.red, xp.tree.red, xpp.tree.red = false, false, true
				x = xpp
				continue
			}
			if x == xp.tree.right {
				x = xp
				root = rotateLeft(root, x)
				xp = x.tree.parent
				xpp = nil
				if xp != nil {
					xpp = xp.tree.parent
				}
			}
			if xp != nil {
				xp.tree.red = false
				if xpp != nil {
					xpp.tree.red = true
					root = rotateRight(root, xpp)
				}
			}
			continue
		}
		if isRed(xppl) {
			xppl.tree.red, xp.tree.red, xpp.tree.red = false, false, true
			x = xpp
			continue
		}
		if x == xp.tree.left {
			x = xp
			root = rotateRight(root, x)
			xp = x.tree.parent
			xpp = nil
			if xp != nil {
				xpp = xp.tree.parent
			}
		}
		if xp != nil {
			xp.tree.red = false
			if xpp != nil {
				xpp.tree.red = true
				root = rotateLeft(root, xpp)
			}
		}
	}
}

func deleteFix(root, x *node) *node {
	for {
		if x == nil || x == root {
			return root
		}
		xp := x.tree.parent
		if xp == nil {
			x.tree.red = false
			return x
		}
		if x.tree.red {
			x.tree.red = false
			return root
		}
		if xp.tree.left == x {
			s := xp.tree.right
			if isRed(s) {
				s.tree.red, xp.tree.red = false, true
				root = rotateLeft(root, xp)
				xp = x.tree.parent
				s = nil
				if xp != nil {
					s = xp.tree.right
				}
			}
			if s == nil {
				x = xp
				continue
			}
			sl, sr := s.tree.left, s.tree.right
			if !isRed(sr) && !isRed(sl) {
				s.tree.red = true
				x = xp
				continue
			}
			if !isRed(sr) {
				if sl != nil {
					sl.tree.red = false
				}
				s.tree.red = true
				root = rotateRight(root, s)
				xp = x.tree.parent
				s = nil
				if xp != nil {
					s = xp.tree.right
				}
			}
			if s != nil {
				s.tree.red = xp != nil && xp.tree.red
				if sr = s.tree.right; sr != nil {
					sr.tree.red = false
				}
			}
			if xp != nil {
				xp.tree.red = false
				root = rotateLeft(root, xp)
			}
			x = root
			continue
		}
		s := xp.tree.left
		if isRed(s) {
			s.tree.red, xp.tree.red = false, true
			root = rotateRight(root, xp)
			xp = x.tree.parent
			s = nil
			if xp != nil {
				s = xp.tree.left
			}
		}
		if s == nil {
			x = xp
			continue
		}
		sl, sr := s.tree.left, s.tree.right
		if !isRed(sl) && !isRed(sr) {
			s.tree.red = true
			x = xp
			continue
		}
		if !isRed(sl) {
			if sr != nil {
				sr.tree.red = false
			}
			s.tree.red = true
			root = rotateLeft(root, s)
			xp = x.tree.parent
			s = nil
			if xp != nil {
				s = xp.tree.left
			}
		}
		if s != nil {
			s.tree.red = xp != nil && xp.tree.red
			if sl = s.tree.left; sl != nil {
				sl.tree.red = false
			}
		}
		if xp != nil {
			xp.tree.red = false
			root = rotateRight(root, xp)
		}
		x = root
	}
}
