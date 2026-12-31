package jrt

import "iter"

// every java.util.Set: HashSet, LinkedHashSet, TreeSet and the map views. elem takes the element out of a node
type Set[T any] struct {
	h    *hashTable[T]
	core mapCore[T]
	t    table
	elem func(*node) T
	ro   bool
	view bool // of a map: nothing can be added
}

type (
	HashSet[T any]       = Set[T]
	LinkedHashSet[T any] = Set[T]
	TreeSet[T any]       = Set[T]
	SortedSet[T any]     = Set[T]
	NavigableSet[T any]  = Set[T]
)

func hashSetOf[T any](linked bool) *Set[T] {
	h := newHashTable[T](linked, entriesFor[T, struct{}]())
	return &Set[T]{h: h, core: h, t: &h.c, elem: keyOf[T]}
}

func sortedSetOf[T any](s *sortedTable[T]) *Set[T] {
	return &Set[T]{core: s, t: &s.c, elem: keyOf[T]}
}

func NewHashSet[T any]() *Set[T]       { return hashSetOf[T](false) }
func NewLinkedHashSet[T any]() *Set[T] { return hashSetOf[T](true) }
func NewTreeSet[T any]() *Set[T]       { return NewTreeSet_Comparator[T](nil) }

func NewTreeSet_Comparator[T any](c Comparator[T]) *Set[T] {
	return sortedSetOf(newSortedTable(c, entriesFor[T, struct{}]()))
}

func NewHashSet_int[T any](n int32) *Set[T] {
	s := hashSetOf[T](false)
	s.h.c.capacity(n)
	return s
}

func newSetFor[T any](linked bool, c Coll[T]) *Set[T] {
	n := max(c.Size(), 12)
	s := hashSetOf[T](linked)
	s.h.c.capacity(int32((int64(n)*4 + 2) / 3))
	Set_addAll(s, c)
	return s
}

func NewHashSet_Collection[T any](c Coll[T]) *Set[T]       { return newSetFor(false, c) }
func NewLinkedHashSet_Collection[T any](c Coll[T]) *Set[T] { return newSetFor(true, c) }

func NewTreeSet_Collection[T any](c Coll[T]) *Set[T] {
	s := NewTreeSet[T]()
	Set_addAll(s, c)
	return s
}

func (s *Set[T]) Size() int32 {
	if s.h != nil {
		return s.h.c.count
	}
	return s.t.size()
}

func (s *Set[T]) IsEmpty() bool { return s.Size() == 0 }

func (s *Set[T]) Contains(x T) bool {
	if s.h != nil {
		return s.h.find(x) != nil
	}
	return s.core.find(x) != nil
}

func (s *Set[T]) Add(x T) bool {
	writable(s.ro || s.view)
	_, fresh := s.core.put(x)
	return fresh
}

func (s *Set[T]) All() iter.Seq[T] { return elements(s.t, s.elem) }

func elements[T any](t table, elem func(*node) T) iter.Seq[T] {
	return func(yield func(T) bool) {
		t.each(func(n *node) bool { return yield(elem(n)) })
	}
}

func Set_remove[T any](s *Set[T], x T) bool {
	writable(s.ro)
	n := s.core.find(x)
	if n == nil {
		return false
	}
	s.t.unlink(n, true)
	return true
}

func Set_clear[T any](s *Set[T]) {
	writable(s.ro)
	s.t.clear()
}

func Set_addAll[T any](s *Set[T], c Coll[T]) bool {
	writable(s.ro)
	hit := false
	for x := range c.All() {
		hit = s.Add(x) || hit
	}
	return hit
}

func Set_containsAll[T any](s *Set[T], c Iterable[T]) bool {
	for x := range c.All() {
		if !s.Contains(x) {
			return false
		}
	}
	return true
}

func Set_removeIf[T any](s *Set[T], p Predicate[T]) bool {
	needFunc(p == nil)
	writable(s.ro)
	hit := false
	for it := Set_iterator(s); it.HasNext(); {
		if p(it.Next()) {
			it.Remove()
			hit = true
		}
	}
	return hit
}

// AbstractSet.removeAll: walks the smaller side
func Set_removeAll[T any](s *Set[T], c Coll[T]) bool {
	writable(s.ro)
	if s.Size() > c.Size() {
		hit := false
		for _, x := range collect(c) {
			hit = Set_remove(s, x) || hit
		}
		return hit
	}
	return Set_removeIf(s, func(x T) bool { return contains(c, x) })
}

func Set_retainAll[T any](s *Set[T], c Coll[T]) bool {
	return Set_removeIf(s, func(x T) bool { return !contains(c, x) })
}

func Set_forEach[T any](s *Set[T], f Consumer[T]) {
	needFunc(f == nil)
	for x := range s.All() {
		f(x)
	}
}

func Set_iterator[T any](s *Set[T]) Iterator[T] { return newNodeIterator(s.t, s.elem, s.ro) }

func Set_stream[T any](s *Set[T]) *Stream[T] { return seqStream(s.All(), s.Size) }

func Set_asCollection[T any](s *Set[T]) *List[T] {
	if s == nil {
		return nil
	}
	return viewList[T](&collView[T]{t: s.t, elem: s.elem, ro: s.ro, movable: true})
}

func Set_toArray_[T any](s *Set[T]) []any { return objects(s.All(), s.Size()) }

func Set_toArray[U, T any](s *Set[T], out []U) []U { return List_toArray(Set_asCollection(s), out) }

func Set_equals[T any](s *Set[T], o any) bool { return s.dyn().equals(o) }
func Set_hashCode[T any](s *Set[T]) int32     { return s.dyn().hash() }
func Set_toString[T any](s *Set[T]) string    { return s.dyn().text() }

// SortedSet, NavigableSet
func sortedIn[T any](s *Set[T]) *sortedTable[T] { return s.core.(*sortedTable[T]) }

func Set_first[T any](s *Set[T]) T {
	if s.IsEmpty() {
		throwNoElement(NullString)
	}
	return s.elem(sortedIn(s).c.get(0))
}

func Set_last[T any](s *Set[T]) T {
	if s.IsEmpty() {
		throwNoElement(NullString)
	}
	return s.elem(sortedIn(s).c.get(int(s.Size()) - 1))
}

func Set_floor[T any](s *Set[T], x T) T   { return keyOrNull[T](below(sortedIn(s), x, true)) }
func Set_lower[T any](s *Set[T], x T) T   { return keyOrNull[T](below(sortedIn(s), x, false)) }
func Set_ceiling[T any](s *Set[T], x T) T { return keyOrNull[T](above(sortedIn(s), x, true)) }
func Set_higher[T any](s *Set[T], x T) T  { return keyOrNull[T](above(sortedIn(s), x, false)) }

// a Set where Java has an Object or a Set<?>
type dynSet struct {
	self any
	t    table
	elem func(*node) any
	in   func(x any) *node
	add  func(x any) (*node, bool)
	ro   bool
}

func (s *Set[T]) dyn() dynamic {
	return &dynSet{self: s, t: s.t, ro: s.ro, elem: func(n *node) any { return Obj(s.elem(n)) }, in: func(x any) *node {
		if k, ok := keyIn[T](x); ok {
			return s.core.find(k)
		}
		return nil
	}, add: func(x any) (*node, bool) {
		writable(s.view)
		return s.core.put(castAny[T](x))
	}}
}

func (d *dynSet) class() string             { return "java.util.HashSet" }
func (d *dynSet) each(yield func(any) bool) { elements(d.t, d.elem)(yield) }
func (d *dynSet) text() string              { return commas(d.self, d.each) }
func (d *dynSet) find(x any) *node          { return d.in(x) }
func (d *dynSet) put(x any) (*node, bool)   { return d.add(x) }

func (d *dynSet) hash() int32 {
	h := int32(0)
	for x := range d.each {
		h += Objects_hashCode(x)
	}
	return h
}

func (d *dynSet) equals(o any) bool {
	if o == d.self {
		return true
	}
	e, ok := dynOf(o).(*dynSet)
	if !ok || d.t.size() != e.t.size() {
		return false
	}
	for x := range e.each {
		if d.find(x) == nil {
			return false
		}
	}
	return true
}

func (d *dynSet) wild() *Set[any] {
	if same, ok := d.self.(*Set[any]); ok {
		return same
	}
	return &Set[any]{core: d, t: d.t, elem: d.elem, ro: d.ro}
}

func Set_is(v any) bool {
	_, ok := dynOf(v).(*dynSet)
	return ok
}

func Set_wild(v any) *Set[any] {
	if IsNull(v) {
		return nil
	}
	s, ok := dynOf(v).(*dynSet)
	if !ok {
		panic(classCast(v, "java.util.Set"))
	}
	return s.wild()
}
