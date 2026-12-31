package jrt

// every java.util.Map: HashMap, LinkedHashMap, TreeMap, EnumMap and the views, told apart by core. h is core when that is a hash table
type Map[K, V any] struct {
	h    *hashTable[K]
	core mapCore[K]
	t    table
	null V
	ro   bool
}

type (
	HashMap[K, V any]       = Map[K, V]
	LinkedHashMap[K, V any] = Map[K, V]
	TreeMap[K, V any]       = Map[K, V]
	SortedMap[K, V any]     = Map[K, V]
	NavigableMap[K, V any]  = Map[K, V]
	EnumMap[K, V any]       = Map[K, V]
	Map_Entry[K, V any]     = Entry[K, V]
)

func hashMapOf[K, V any](linked bool) *Map[K, V] {
	h := newHashTable[K](linked, entriesFor[K, V]())
	return &Map[K, V]{h: h, core: h, t: &h.c, null: nullFor[V]()}
}

func sortedMapOf[K, V any](s *sortedTable[K]) *Map[K, V] {
	return &Map[K, V]{core: s, t: &s.c, null: nullFor[V]()}
}

func NewHashMap[K, V any]() *Map[K, V]       { return hashMapOf[K, V](false) }
func NewLinkedHashMap[K, V any]() *Map[K, V] { return hashMapOf[K, V](true) }
func NewTreeMap[K, V any]() *Map[K, V]       { return NewTreeMap_Comparator[K, V](nil) }

func NewTreeMap_Comparator[K, V any](c Comparator[K]) *Map[K, V] {
	return sortedMapOf[K, V](newSortedTable(c, entriesFor[K, V]()))
}

func NewHashMap_int[K, V any](n int32) *Map[K, V] {
	m := NewHashMap[K, V]()
	m.h.c.capacity(n)
	return m
}

func NewLinkedHashMap_int[K, V any](n int32) *Map[K, V] {
	m := NewLinkedHashMap[K, V]()
	m.h.c.capacity(n)
	return m
}

func NewHashMap_Map[K, V any](m *Map[K, V]) *Map[K, V] {
	r := NewHashMap[K, V]()
	Map_putAll(r, m)
	return r
}

func NewLinkedHashMap_Map[K, V any](m *Map[K, V]) *Map[K, V] {
	r := NewLinkedHashMap[K, V]()
	Map_putAll(r, m)
	return r
}

func NewTreeMap_Map[K, V any](m *Map[K, V]) *Map[K, V] {
	r := NewTreeMap[K, V]()
	Map_putAll(r, m)
	return r
}

// class is Outcome.class, whatever it is passed as: the order comes from the keys' ordinals
func NewEnumMap[K, V any](class any) *Map[K, V] {
	return sortedMapOf[K, V](newEnumTable[K](entriesFor[K, V]()))
}

func (m *Map[K, V]) Size() int32 {
	if m.h != nil {
		return m.h.c.count
	}
	return m.t.size()
}

func (m *Map[K, V]) IsEmpty() bool { return m.Size() == 0 }

func (m *Map[K, V]) Get(k K) V {
	if e := entry(m, k); e != nil {
		return e.val
	}
	return m.null
}

func (m *Map[K, V]) ContainsKey(k K) bool { return entry(m, k) != nil }

func (m *Map[K, V]) Put(k K, v V) V {
	writable(m.ro)
	n, fresh := m.core.put(k)
	e := entryOf[K, V](n)
	if !fresh {
		return Entry_setValue(e, v)
	}
	Entry_setValue(e, v)
	return m.null
}

func writable(ro bool) {
	if ro {
		throwUOE()
	}
}

func entry[K, V any](m *Map[K, V], k K) *Entry[K, V] {
	if m.h != nil {
		return entryOf[K, V](m.h.find(k))
	}
	return entryOf[K, V](m.core.find(k))
}

func entries[K, V any](m *Map[K, V]) func(func(*Entry[K, V]) bool) {
	return func(yield func(*Entry[K, V]) bool) {
		m.t.each(func(n *node) bool { return yield(entryOf[K, V](n)) })
	}
}

func Map_getOrDefault[K, V any](m *Map[K, V], k K, d V) V {
	if e := entry(m, k); e != nil {
		return e.val
	}
	return d
}

func Map_containsValue[K, V any](m *Map[K, V], v V) bool {
	eq := eqFor[V]()
	for e := range entries(m) {
		if eq(v, e.val) {
			return true
		}
	}
	return false
}

func Map_putIfAbsent[K, V any](m *Map[K, V], k K, v V) V {
	writable(m.ro)
	n, fresh := m.core.put(k)
	e := entryOf[K, V](n)
	old := e.val
	if fresh || isNullOf(old) {
		Entry_setValue(e, v)
	}
	if fresh {
		return m.null
	}
	return old
}

func Map_putAll[K, V any](m, o *Map[K, V]) {
	n := o.Size()
	writable(m.ro)
	if m.h != nil {
		m.h.c.reserve(n)
	}
	for e := range entries(o) {
		m.Put(e.key, e.val)
	}
}

func Map_remove[K, V any](m *Map[K, V], k K) V {
	writable(m.ro)
	e := entry(m, k)
	if e == nil {
		return m.null
	}
	m.t.unlink(&e.node, true)
	return e.val
}

func Map_remove_Object_Object[K, V any](m *Map[K, V], k K, v V) bool {
	writable(m.ro)
	e := entry(m, k)
	if e == nil || !eqFor[V]()(v, e.val) {
		return false
	}
	m.t.unlink(&e.node, true)
	return true
}

func Map_replace[K, V any](m *Map[K, V], k K, v V) V {
	writable(m.ro)
	if e := entry(m, k); e != nil {
		return Entry_setValue(e, v)
	}
	return m.null
}

func Map_clear[K, V any](m *Map[K, V]) {
	writable(m.ro)
	m.t.clear()
}

func sameMod(t table, mod int32) {
	if t.modCount() != mod {
		throwCME()
	}
}

func Map_computeIfAbsent[K, V any](m *Map[K, V], k K, f Function[K, V]) V {
	needFunc(f == nil)
	writable(m.ro)
	s := look(m, k)
	if s.old != nil && !isNullOf(entryOf[K, V](s.old).val) {
		return entryOf[K, V](s.old).val
	}
	mod := m.t.modCount()
	v := f(k)
	sameMod(m.t, mod)
	if isNullOf(v) {
		return m.null
	}
	store(m, s, k, v)
	return v
}

// computeIfAbsent, compute and merge: grows a full table even when the key is there
func look[K, V any](m *Map[K, V], k K) spot {
	if m.h != nil {
		return prepareAt(m.h, k)
	}
	return spot{old: m.core.find(k)}
}

func store[K, V any](m *Map[K, V], s spot, k K, v V) {
	switch {
	case s.old != nil:
		Entry_setValue(entryOf[K, V](s.old), v)
	case m.h != nil:
		entryOf[K, V](addAt(m.h, s, k)).val = v
	default:
		m.Put(k, v)
	}
}

func Map_computeIfPresent[K, V any](m *Map[K, V], k K, f BiFunction[K, V, V]) V {
	needFunc(f == nil)
	writable(m.ro)
	e := entry(m, k)
	if e == nil || isNullOf(e.val) {
		return m.null
	}
	mod := m.t.modCount()
	v := f(k, e.val)
	sameMod(m.t, mod)
	if isNullOf(v) {
		m.t.unlink(&e.node, true)
		return m.null
	}
	Entry_setValue(e, v)
	return v
}

func Map_compute[K, V any](m *Map[K, V], k K, f BiFunction[K, V, V]) V {
	needFunc(f == nil)
	writable(m.ro)
	s := look(m, k)
	old := m.null
	if s.old != nil {
		old = entryOf[K, V](s.old).val
	}
	mod := m.t.modCount()
	v := f(k, old)
	sameMod(m.t, mod)
	if isNullOf(v) {
		if s.old != nil {
			m.t.unlink(s.old, true)
		}
		return m.null
	}
	store(m, s, k, v)
	return v
}

func Map_merge[K, V any](m *Map[K, V], k K, v V, f BiFunction[V, V, V]) V {
	writable(m.ro)
	if f == nil || isNullOf(v) {
		throwNull()
	}
	s := look(m, k)
	if s.old != nil && !isNullOf(entryOf[K, V](s.old).val) {
		mod := m.t.modCount()
		v = f(entryOf[K, V](s.old).val, v)
		sameMod(m.t, mod)
		if isNullOf(v) {
			m.t.unlink(s.old, true)
			return m.null
		}
	}
	store(m, s, k, v)
	return v
}

func Map_forEach[K, V any](m *Map[K, V], f BiConsumer[K, V]) {
	needFunc(f == nil)
	mod := m.t.modCount()
	for e := range entries(m) {
		f(e.key, e.val)
	}
	sameMod(m.t, mod)
}

func Map_replaceAll[K, V any](m *Map[K, V], f BiFunction[K, V, V]) {
	needFunc(f == nil)
	writable(m.ro)
	for e := range entries(m) {
		Entry_setValue(e, f(e.key, e.val))
	}
}

func Map_equals[K, V any](m *Map[K, V], o any) bool      { return m.dyn().equals(o) }
func Map_hashCode[K, V any](m *Map[K, V]) int32          { return m.dyn().hash() }
func Map_toString[K, V any](m *Map[K, V]) string         { return m.dyn().text() }
func sortedOf[K, V any](m *Map[K, V]) *sortedTable[K]    { return m.core.(*sortedTable[K]) }
func lastOf[K, V any](m *Map[K, V]) *node                { s := sortedOf(m); return s.c.get(len(s.c.e) - 1) }
func Map_firstEntry[K, V any](m *Map[K, V]) *Entry[K, V] { return entryOf[K, V](sortedOf(m).c.get(0)) }
func Map_lastEntry[K, V any](m *Map[K, V]) *Entry[K, V]  { return entryOf[K, V](lastOf(m)) }

func keyOrNull[K any](n *node) K {
	if n == nil {
		return nullFor[K]()
	}
	return keyOf[K](n)
}

func Map_firstKey[K, V any](m *Map[K, V]) K {
	if m.IsEmpty() {
		throwNoElement(NullString)
	}
	return keyOf[K](sortedOf(m).c.get(0))
}

func Map_lastKey[K, V any](m *Map[K, V]) K {
	if m.IsEmpty() {
		throwNoElement(NullString)
	}
	return keyOf[K](lastOf(m))
}

func Map_floorKey[K, V any](m *Map[K, V], k K) K {
	return keyOrNull[K](below(sortedOf(m), k, true))
}
func Map_lowerKey[K, V any](m *Map[K, V], k K) K {
	return keyOrNull[K](below(sortedOf(m), k, false))
}
func Map_ceilingKey[K, V any](m *Map[K, V], k K) K {
	return keyOrNull[K](above(sortedOf(m), k, true))
}
func Map_higherKey[K, V any](m *Map[K, V], k K) K {
	return keyOrNull[K](above(sortedOf(m), k, false))
}
func Map_floorEntry[K, V any](m *Map[K, V], k K) *Entry[K, V] {
	return entryOf[K, V](below(sortedOf(m), k, true))
}
func Map_lowerEntry[K, V any](m *Map[K, V], k K) *Entry[K, V] {
	return entryOf[K, V](below(sortedOf(m), k, false))
}
func Map_ceilingEntry[K, V any](m *Map[K, V], k K) *Entry[K, V] {
	return entryOf[K, V](above(sortedOf(m), k, true))
}
func Map_higherEntry[K, V any](m *Map[K, V], k K) *Entry[K, V] {
	return entryOf[K, V](above(sortedOf(m), k, false))
}

func Map_pollFirstEntry[K, V any](m *Map[K, V]) *Entry[K, V] { return polled(m, Map_firstEntry(m)) }
func Map_pollLastEntry[K, V any](m *Map[K, V]) *Entry[K, V]  { return polled(m, Map_lastEntry(m)) }

func polled[K, V any](m *Map[K, V], e *Entry[K, V]) *Entry[K, V] {
	if e != nil {
		m.t.unlink(&e.node, true)
	}
	return e
}
