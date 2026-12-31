package jrt

// over the keys, values or entries of a table
type nodeIterator[T any] struct {
	t    table
	elem func(*node) T
	n    *node
	cur  *node
	mod  int32
	ro   bool
}

func newNodeIterator[T any](t table, elem func(*node) T, ro bool) *nodeIterator[T] {
	return &nodeIterator[T]{t: t, elem: elem, n: t.first(), mod: t.modCount(), ro: ro}
}

func (it *nodeIterator[T]) HasNext() bool { return it.n != nil }

func (it *nodeIterator[T]) Next() T {
	sameMod(it.t, it.mod)
	if it.n == nil {
		throwNoElement(NullString)
	}
	it.cur = it.n
	it.n = it.t.next(it.cur)
	return it.elem(it.cur)
}

func (it *nodeIterator[T]) Remove() {
	writable(it.ro)
	if it.cur == nil {
		ThrowNew(IllegalStateException_class, NullString)
	}
	sameMod(it.t, it.mod)
	it.t.unlink(it.cur, false)
	it.cur = nil
	it.mod = it.t.modCount()
}

func valOf[K, V any](n *node) V { return entryOf[K, V](n).val }

func Map_keySet[K, V any](m *Map[K, V]) *Set[K] {
	return &Set[K]{h: m.h, core: m.core, t: m.t, elem: keyOf[K], ro: m.ro, view: true}
}

func Map_values[K, V any](m *Map[K, V]) *List[V] {
	return viewList[V](&collView[V]{t: m.t, elem: valOf[K, V], ro: m.ro})
}

func Map_entrySet[K, V any](m *Map[K, V]) *Set[*Entry[K, V]] {
	return &Set[*Entry[K, V]]{core: &entryCore[K, V]{m}, t: m.t, elem: entryOf[K, V], ro: m.ro, view: true}
}

type entryCore[K, V any] struct{ m *Map[K, V] }

func (c *entryCore[K, V]) find(x *Entry[K, V]) *node {
	e := entry(c.m, x.key)
	if e == nil || !Equals(e.val, x.val) {
		return nil
	}
	return &e.node
}

func (c *entryCore[K, V]) put(*Entry[K, V]) (*node, bool) { throwUOE(); return nil, false }

// a Map where Java has an Object or a Map<?, ?>
type dynMap struct {
	self any
	t    table
	ro   bool
	at   func(n *node) (k, v any)
	set  func(n *node, v any)
	in   func(k any) *node
	add  func(k any) (*node, bool)
}

func (m *Map[K, V]) dyn() dynamic {
	return &dynMap{
		self: m,
		t:    m.t,
		ro:   m.ro,
		at: func(n *node) (k, v any) {
			e := entryOf[K, V](n)
			return Obj(e.key), Obj(e.val)
		},
		set: func(n *node, v any) { Entry_setValue(entryOf[K, V](n), castAny[V](v)) },
		in: func(o any) *node {
			if k, ok := keyIn[K](o); ok {
				return m.core.find(k)
			}
			return nil
		},
		add: func(o any) (*node, bool) { return m.core.put(castAny[K](o)) },
	}
}

func (d *dynMap) class() string { return d.t.class() }

func (d *dynMap) text() string {
	b := []byte{'{'}
	for n := range d.t.each {
		if len(b) > 1 {
			b = append(b, ", "...)
		}
		k, v := d.at(n)
		b = append(b, elemString(d.self, k)...)
		b = append(b, '=')
		b = append(b, elemString(d.self, v)...)
	}
	return string(append(b, '}'))
}

func (d *dynMap) hash() int32 {
	h := int32(0)
	for n := range d.t.each {
		k, v := d.at(n)
		h += Objects_hashCode(k) ^ Objects_hashCode(v)
	}
	return h
}

func (d *dynMap) equals(o any) bool {
	if o == d.self {
		return true
	}
	e, ok := dynOf(o).(*dynMap)
	if !ok || d.t.size() != e.t.size() {
		return false
	}
	for n := range d.t.each {
		k, v := d.at(n)
		f := e.in(k)
		if f == nil {
			return false
		}
		if _, w := e.at(f); !Equals(v, w) {
			return false
		}
	}
	return true
}

func (d *dynMap) wild() *Map[any, any] {
	if same, ok := d.self.(*Map[any, any]); ok {
		return same
	}
	v := &viewTable{d.t, func(n *node) *node {
		k, v := d.at(n)
		return &(&Entry[any, any]{key: k, val: v, owner: func(v any) { d.set(n, v) }}).node
	}}
	return &Map[any, any]{core: &viewCore[any]{v, d.in, d.add}, t: v, ro: d.ro}
}

// v instanceof Map<?, ?>
func Map_is(v any) bool {
	_, ok := dynOf(v).(*dynMap)
	return ok
}

// (Map<?, ?>) v
func Map_wild(v any) *Map[any, any] {
	if IsNull(v) {
		return nil
	}
	d, ok := dynOf(v).(*dynMap)
	if !ok {
		panic(classCast(v, "java.util.Map"))
	}
	return d.wild()
}

// (Map<K, V>) v, unchecked as in Java
func Map_cast[K, V any](v any) *Map[K, V] {
	if IsNull(v) {
		return nil
	}
	if m, ok := v.(*Map[K, V]); ok {
		return m
	}
	m := Map_wild(v)
	t := &viewTable{m.t, func(n *node) *node {
		e := entryOf[any, any](n)
		return &(&Entry[K, V]{key: castAny[K](e.key), val: castAny[V](e.val), owner: func(v V) { Entry_setValue(e, Obj(v)) }}).node
	}}
	c := &viewCore[K]{t, func(k K) *node { return m.core.find(Obj(k)) }, func(k K) (*node, bool) { return m.core.put(Obj(k)) }}
	return &Map[K, V]{core: c, t: t, null: nullFor[V](), ro: m.ro}
}
