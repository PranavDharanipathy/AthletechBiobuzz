package jrt

import "slices"

// TreeMap, TreeSet and EnumMap: nodes in one sorted slice
type sortedCore struct {
	e      []*node
	mod    int32
	isEnum bool
	at     func(n *node) (int, bool) // index of the node's key
	pool   entryPool
}

type sortedTable[K any] struct {
	c   sortedCore
	cmp func(a, b K) int32
	own bool // a comparator of its own, which may take null
}

func newSortedTable[K any](cmp func(a, b K) int32, pool entryPool) *sortedTable[K] {
	s := &sortedTable[K]{cmp: cmp, own: cmp != nil}
	if cmp == nil {
		s.cmp = cmpFor[K]()
	}
	s.c.pool = pool
	s.c.at = func(n *node) (int, bool) { return s.index(keyOf[K](n)) }
	return s
}

func newEnumTable[K any](pool entryPool) *sortedTable[K] {
	s := newSortedTable(func(a, b K) int32 { return ordinalOf(a) - ordinalOf(b) }, pool)
	s.c.isEnum = true
	return s
}

func ordinalOf(k any) int32 {
	if IsNull(k) {
		throwNull()
	}
	if e, ok := k.(enumer); ok {
		return e.isEnum()
	}
	panic(classCast(k, "java.lang.Enum"))
}

// where k is, or where it goes
func (s *sortedTable[K]) index(k K) (int, bool) {
	e := s.c.e
	n := len(e)
	if n == 0 {
		return 0, false
	}
	d := s.cmp(k, keyOf[K](e[n-1]))
	if d > 0 {
		return n, false
	}
	if d == 0 {
		return n - 1, true
	}
	lo, hi := 0, n-1
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if d = s.cmp(k, keyOf[K](e[m])); d > 0 {
			lo = m + 1
		} else if d == 0 {
			return m, true
		} else {
			hi = m
		}
	}
	return lo, false
}

func (s *sortedTable[K]) find(k K) *node {
	if s.c.isEnum && isNullOf(k) {
		return nil
	}
	if i, ok := s.index(k); ok {
		return s.c.e[i]
	}
	if len(s.c.e) == 0 && !s.own && isNullOf(k) {
		throwNull()
	}
	return nil
}

func (s *sortedTable[K]) put(k K) (*node, bool) {
	if len(s.c.e) == 0 {
		s.cmp(k, k)
	}
	i, ok := s.index(k)
	if ok {
		return s.c.e[i], false
	}
	n := s.c.pool(1)
	setKey(n, k)
	s.c.e = slices.Insert(s.c.e, i, n)
	s.c.mod++
	return n, true
}

// index of the first key > k (or >= k)
func above[K any](s *sortedTable[K], k K, orEqual bool) *node {
	i, ok := s.index(k)
	if ok && !orEqual {
		i++
	}
	return s.c.get(i)
}

// index of the last key < k (or <= k)
func below[K any](s *sortedTable[K], k K, orEqual bool) *node {
	i, ok := s.index(k)
	if !ok || !orEqual {
		i--
	}
	return s.c.get(i)
}

func (c *sortedCore) size() int32 { return int32(len(c.e)) }

func (c *sortedCore) unlink(n *node, _ bool) {
	if i, ok := c.at(n); ok {
		c.e = slices.Delete(c.e, i, i+1)
		c.mod++
	}
}

func (c *sortedCore) clear() {
	c.e = nil
	c.mod++
}

func (c *sortedCore) modCount() int32 {
	if c.isEnum {
		return 0
	}
	return c.mod
}

func (c *sortedCore) class() string {
	if c.isEnum {
		return "java.util.EnumMap"
	}
	return "java.util.TreeMap"
}

func (c *sortedCore) each(yield func(*node) bool) {
	mod := c.mod
	for i := 0; i < len(c.e); {
		n, last := c.e[i], i == len(c.e)-1
		if !yield(n) {
			return
		}
		if c.mod == mod {
			i++
			continue
		}
		if !c.isEnum {
			if !last {
				throwCME()
			}
			return
		}
		next := c.next(n)
		if next == nil {
			return
		}
		mod = c.mod
		i, _ = c.at(next)
	}
}

func (c *sortedCore) first() *node { return c.get(0) }

func (c *sortedCore) next(n *node) *node {
	i, ok := c.at(n)
	if ok {
		i++
	}
	return c.get(i)
}

func (c *sortedCore) get(i int) *node {
	if i < 0 || i >= len(c.e) {
		return nil
	}
	return c.e[i]
}
