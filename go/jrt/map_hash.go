package jrt

import "math"

// java.util.HashMap (JDK 25) as it is: the bin order, the resize splits and the red-black bins all show in the iteration order.
// linked adds LinkedHashMap's list
type hashCore struct {
	tab        []*node
	count      int32
	threshold  int32
	mod        int32
	linked     bool
	head, tail *node
	keys       *treeKeys
	pool       entryPool
}

type hashTable[K any] struct {
	c      hashCore
	hashOf func(K) int32
	eq     func(a, b K) bool
}

const (
	maxTable         = 1 << 30
	treeifyThreshold = 8
	untreeify        = 6
	minTreeTable     = 64
)

func newHashTable[K any](linked bool, pool entryPool) *hashTable[K] {
	return &hashTable[K]{c: hashCore{linked: linked, pool: pool}, hashOf: hashFor[K](), eq: eqFor[K]()}
}

func (c *hashCore) capacity(n int32) {
	if n < 0 {
		ThrowNew(IllegalArgumentException_class, "Illegal initial capacity: "+Integer_toString(n))
	}
	c.threshold = tableSizeFor(n)
}

func tableSizeFor(c int32) int32 {
	n := int32(1)
	for n < c && n < maxTable {
		n <<= 1
	}
	return n
}

func spread(x int32) int32 { return x ^ int32(uint32(x)>>16) }

func (h *hashTable[K]) find(k K) *node {
	if h.c.count == 0 {
		return nil
	}
	x := spread(h.hashOf(k))
	n := h.c.tab[x&int32(len(h.c.tab)-1)]
	if n != nil && n.tree != nil {
		return h.c.keys.find(treeRoot(n), x, probeFor(k))
	}
	for ; n != nil; n = n.next {
		if n.hash == x && h.eq(k, keyOf[K](n)) {
			return n
		}
	}
	return nil
}

func newNode[K any](c *hashCore, x int32, k K, next *node) *node {
	n := c.pool(c.count)
	n.hash, n.next = x, next
	setKey(n, k)
	if c.linked {
		c.append(n)
	}
	return n
}

func (c *hashCore) append(n *node) {
	if c.tail == nil {
		c.head = n
	} else {
		n.before = c.tail
		c.tail.after = n
	}
	c.tail = n
}

func (c *hashCore) resize() {
	old := c.tab
	oldCap, oldThr := int32(len(old)), c.threshold
	var newCap, newThr int32
	switch {
	case oldCap > 0:
		if oldCap >= maxTable {
			c.threshold = math.MaxInt32
			return
		}
		newCap = oldCap << 1
		if newCap < maxTable && oldCap >= 16 {
			newThr = oldThr << 1
		}
	case oldThr > 0:
		newCap = oldThr
	default:
		newCap, newThr = 16, 12
	}
	if newThr == 0 {
		newThr = math.MaxInt32
		if ft := float32(newCap) * 0.75; newCap < maxTable && ft < maxTable {
			newThr = int32(ft)
		}
	}
	c.threshold = newThr
	c.tab = make([]*node, newCap)
	for j, e := range old {
		switch {
		case e == nil:
		case e.next == nil:
			c.tab[e.hash&(newCap-1)] = e
		case e.tree != nil:
			c.splitTree(e, int32(j), oldCap)
		default:
			var loHead, loTail, hiHead, hiTail *node
			for ; e != nil; e = e.next {
				if e.hash&oldCap == 0 {
					if loTail == nil {
						loHead = e
					} else {
						loTail.next = e
					}
					loTail = e
				} else {
					if hiTail == nil {
						hiHead = e
					} else {
						hiTail.next = e
					}
					hiTail = e
				}
			}
			if loTail != nil {
				loTail.next = nil
				c.tab[j] = loHead
			}
			if hiTail != nil {
				hiTail.next = nil
				c.tab[int32(j)+oldCap] = hiHead
			}
		}
	}
}

func (h *hashTable[K]) put(k K) (*node, bool) {
	x := spread(h.hashOf(k))
	c := &h.c
	if len(c.tab) == 0 {
		c.resize()
	}
	i := x & int32(len(c.tab)-1)
	p := c.tab[i]
	var n *node
	switch {
	case p == nil:
		n = newNode(c, x, k, nil)
		c.tab[i] = n
	case p.hash == x && h.eq(k, keyOf[K](p)):
		return p, false
	case p.tree != nil:
		old, up, left := c.keys.place(p, x, probeFor(k))
		if old != nil {
			return old, false
		}
		n = newNode(c, x, k, up.next)
		c.addTree(p, up, n, left)
	default:
		for bin := 0; ; bin++ {
			e := p.next
			if e == nil {
				n = newNode(c, x, k, nil)
				p.next = n
				if bin >= treeifyThreshold-1 {
					h.treeify(x)
				}
				break
			}
			if e.hash == x && h.eq(k, keyOf[K](e)) {
				return e, false
			}
			p = e
		}
	}
	c.mod++
	c.count++
	if c.count > c.threshold {
		c.resize()
	}
	return n, true
}

//go:noinline
func (h *hashTable[K]) treeify(x int32) {
	if h.c.keys == nil {
		h.c.keys = treeKeysFor(h.eq)
	}
	h.c.treeifyBin(x)
}

// computeIfAbsent, compute and merge add at the head of the bin and grow before, not after
type spot struct {
	hash, bin int32
	index     int32
	first     *node
	old       *node
}

func prepareAt[K any](h *hashTable[K], k K) spot {
	x := spread(h.hashOf(k))
	c := &h.c
	if c.count > c.threshold || len(c.tab) == 0 {
		c.resize()
	}
	s := spot{hash: x, index: x & int32(len(c.tab)-1)}
	s.first = c.tab[s.index]
	if s.first == nil {
		return s
	}
	if s.first.tree != nil {
		s.old = c.keys.find(treeRoot(s.first), x, probeFor(k))
		return s
	}
	for e := s.first; e != nil; e = e.next {
		if e.hash == x && h.eq(k, keyOf[K](e)) {
			s.old = e
			break
		}
		s.bin++
	}
	return s
}

func addAt[K any](h *hashTable[K], s spot, k K) *node {
	c := &h.c
	var n *node
	if s.first != nil && s.first.tree != nil {
		_, up, left := c.keys.place(s.first, s.hash, probeFor(k))
		n = newNode(c, s.hash, k, up.next)
		c.addTree(s.first, up, n, left)
	} else {
		n = newNode(c, s.hash, k, s.first)
		c.tab[s.index] = n
		if s.bin >= treeifyThreshold-1 {
			h.treeify(s.hash)
		}
	}
	c.mod++
	c.count++
	return n
}

func (c *hashCore) unlink(e *node, movable bool) {
	i := e.hash & int32(len(c.tab)-1)
	if e.tree != nil {
		c.removeTree(e, movable)
	} else if p := c.tab[i]; e == p {
		c.tab[i] = e.next
	} else {
		for p.next != e {
			p = p.next
		}
		p.next = e.next
	}
	c.mod++
	c.count--
	if c.linked {
		b, a := e.before, e.after
		e.before, e.after = nil, nil
		if b == nil {
			c.head = a
		} else {
			b.after = a
		}
		if a == nil {
			c.tail = b
		} else {
			a.before = b
		}
	}
}

func (c *hashCore) size() int32     { return c.count }
func (c *hashCore) modCount() int32 { return c.mod }
func (c *hashCore) class() string {
	if c.linked {
		return "java.util.LinkedHashMap"
	}
	return "java.util.HashMap"
}

func (c *hashCore) clear() {
	c.mod++
	clear(c.tab)
	c.count = 0
	c.head, c.tail = nil, nil
	c.pool(-1)
}

// HashMap.putMapEntries sizes the table before the puts
func (c *hashCore) reserve(n int32) {
	if n <= 0 {
		return
	}
	if len(c.tab) == 0 {
		ft := math.Ceil(float64(n) / 0.75)
		t := int32(maxTable)
		if ft < maxTable {
			t = int32(ft)
		}
		if t > c.threshold {
			c.threshold = tableSizeFor(t)
		}
		return
	}
	for n > c.threshold && len(c.tab) < maxTable {
		c.resize()
	}
}

func (c *hashCore) each(yield func(*node) bool) {
	mod := c.mod
	if c.linked {
		for e := c.head; e != nil; {
			next := e.after
			if !yield(e) {
				return
			}
			if next != nil && c.mod != mod {
				throwCME()
			}
			e = next
		}
		return
	}
	for e := c.first(); e != nil; {
		next := c.next(e)
		if !yield(e) {
			return
		}
		if next != nil && c.mod != mod {
			throwCME()
		}
		e = next
	}
}

func (c *hashCore) first() *node {
	if c.linked {
		return c.head
	}
	return c.firstFrom(0)
}

func (c *hashCore) firstFrom(i int32) *node {
	if c.count == 0 {
		return nil
	}
	for ; i < int32(len(c.tab)); i++ {
		if e := c.tab[i]; e != nil {
			return e
		}
	}
	return nil
}

func (c *hashCore) next(e *node) *node {
	if c.linked {
		return e.after
	}
	if e.next != nil {
		return e.next
	}
	return c.firstFrom(e.hash&int32(len(c.tab)-1) + 1)
}
