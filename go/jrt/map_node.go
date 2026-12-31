package jrt

import "unsafe"

// Every generic function is compiled again in every package that uses it, once per K and V. So what only links nodes knows no types
// (hashCore, sortedCore), what looks at keys knows K, and only a Map's own functions know both.

// what the tables link. The key and the value lie behind it in the Entry
type node struct {
	hash          int32
	next          *node
	before, after *node
	tree          *treeLinks
}

type treeLinks struct {
	parent, left, right, prev *node
	red                       bool
}

// a Map.Entry
type Entry[K, V any] struct {
	node
	key   K
	val   V
	owner func(v V)
}

// how every Entry with this K starts
type keyed[K any] struct {
	node
	key K
}

func keyOf[K any](n *node) K                 { return (*keyed[K])(unsafe.Pointer(n)).key }
func setKey[K any](n *node, k K)             { (*keyed[K])(unsafe.Pointer(n)).key = k }
func entryOf[K, V any](n *node) *Entry[K, V] { return (*Entry[K, V])(unsafe.Pointer(n)) }

// a key to look for among nodes
func probeFor[K any](k K) *node { return &(&keyed[K]{key: k}).node }

type table interface {
	size() int32
	clear()
	modCount() int32
	each(yield func(*node) bool)
	first() *node
	next(n *node) *node
	unlink(n *node, movable bool)
	class() string
}

// the half of a table that knows the keys
type mapCore[K any] interface {
	find(k K) *node
	// the node with the key. fresh: just added, its value still has to be set
	put(k K) (n *node, fresh bool)
}

// entries come from blocks: a map's entries live and die together mostly. n is how many there are, < 0 lets the block go
type entryPool func(n int32) *node

func entriesFor[K, V any]() entryPool {
	var pool []Entry[K, V]
	return func(n int32) *node {
		if n < 0 {
			pool = nil
			return nil
		}
		if len(pool) == 0 {
			pool = make([]Entry[K, V], min(max(n, 1), 64))
		}
		e := &pool[0]
		pool = pool[1:]
		return &e.node
	}
}

// a table whose nodes are made when somebody asks for them. next of such a node is the real one
type viewTable struct {
	table
	wrap func(*node) *node
}

func (v *viewTable) made(n *node) *node {
	if n == nil {
		return nil
	}
	w := v.wrap(n)
	w.next = n
	return w
}

func (v *viewTable) each(yield func(*node) bool) {
	v.table.each(func(n *node) bool { return yield(v.made(n)) })
}
func (v *viewTable) first() *node                 { return v.made(v.table.first()) }
func (v *viewTable) next(n *node) *node           { return v.made(v.table.next(n.next)) }
func (v *viewTable) unlink(n *node, movable bool) { v.table.unlink(n.next, movable) }

type viewCore[K any] struct {
	v   *viewTable
	in  func(k K) *node
	add func(k K) (*node, bool)
}

func (c *viewCore[K]) find(k K) *node { return c.v.made(c.in(k)) }
func (c *viewCore[K]) put(k K) (*node, bool) {
	n, fresh := c.add(k)
	return c.v.made(n), fresh
}

func (e *Entry[K, V]) GetKey() K    { return e.key }
func (e *Entry[K, V]) GetValue() V  { return e.val }
func (e *Entry[K, V]) dyn() dynamic { return &dynEntry{Obj(e.key), Obj(e.val)} }

func Entry_setValue[K, V any](e *Entry[K, V], v V) V {
	old := e.val
	if e.owner != nil {
		e.owner(v)
	}
	e.val = v
	return old
}

func Entry_toString[K, V any](e *Entry[K, V]) string    { return e.dyn().text() }
func Entry_hashCode[K, V any](e *Entry[K, V]) int32     { return e.dyn().hash() }
func Entry_equals[K, V any](e *Entry[K, V], o any) bool { return e.dyn().equals(o) }

func NewSimpleEntry[K, V any](k K, v V) *Entry[K, V] { return &Entry[K, V]{key: k, val: v} }

type dynEntry struct{ k, v any }

func (e *dynEntry) text() string  { return ToString(e.k) + "=" + ToString(e.v) }
func (e *dynEntry) hash() int32   { return Objects_hashCode(e.k) ^ Objects_hashCode(e.v) }
func (e *dynEntry) class() string { return "java.util.HashMap$Node" }
func (e *dynEntry) equals(o any) bool {
	f, ok := dynOf(o).(*dynEntry)
	return ok && Equals(e.k, f.k) && Equals(e.v, f.v)
}
