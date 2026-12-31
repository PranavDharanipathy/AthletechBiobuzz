package jrt

import "slices"

func Collections_sort_List[T any](l *List[T])                             { List_sort(l, nil) }
func Collections_sort_List_Comparator[T any](l *List[T], c Comparator[T]) { List_sort(l, c) }

func Collections_emptyList[T any]() *List[T]        { return &List[T]{a: []T{}, fixed: immutable} }
func Collections_singletonList[T any](x T) *List[T] { return &List[T]{a: []T{x}, fixed: singleton} }
func Collections_emptyIterator[T any]() Iterator[T] { return List_iterator(Collections_emptyList[T]()) }

func Collections_nCopies[T any](n int32, x T) *List[T] {
	if n < 0 {
		ThrowNew(IllegalArgumentException_class, "List length = "+Integer_toString(n))
	}
	return &List[T]{a: slices.Repeat([]T{x}, int(n)), fixed: immutable}
}

func Collections_emptyMap[K, V any]() *Map[K, V] {
	return Collections_unmodifiableMap(NewHashMap[K, V]())
}
func Collections_emptySet[T any]() *Set[T] { return Collections_unmodifiableSet(NewHashSet[T]()) }

func Collections_singletonMap[K, V any](k K, v V) *Map[K, V] {
	m := NewHashMap[K, V]()
	m.Put(k, v)
	m.ro = true
	return m
}

func Collections_singleton[T any](x T) *Set[T] {
	s := NewHashSet[T]()
	s.Add(x)
	s.ro = true
	return s
}

func Collections_unmodifiableList[T any](l *List[T]) *List[T] {
	NotNull(l)
	return viewList[T](&roList[T]{l})
}

func Collections_unmodifiableCollection[T any](l *List[T]) *List[T] {
	return Collections_unmodifiableList(l)
}

func Collections_unmodifiableMap[K, V any](m *Map[K, V]) *Map[K, V] {
	NotNull(m)
	r := *m
	r.ro = true
	return &r
}

func Collections_unmodifiableSortedMap[K, V any](m *Map[K, V]) *Map[K, V] {
	return Collections_unmodifiableMap(m)
}

func Collections_unmodifiableSet[T any](s *Set[T]) *Set[T] {
	NotNull(s)
	r := *s
	r.ro = true
	return &r
}

func Collections_unmodifiableSortedSet[T any](s *Set[T]) *Set[T] {
	return Collections_unmodifiableSet(s)
}

func best[T any](c Coll[T], better func(d int32) bool, cmp func(a, b T) int32) T {
	if c.Size() == 0 {
		throwNoElement(NullString)
	}
	var m T
	first := true
	for x := range c.All() {
		if first || better(cmp(x, m)) {
			m, first = x, false
		}
	}
	return m
}

func more(d int32) bool { return d > 0 }
func less(d int32) bool { return d < 0 }

func orNatural[T any](c Comparator[T]) func(a, b T) int32 {
	if c == nil {
		return cmpFor[T]()
	}
	return c
}

func Collections_max[T any](c Coll[T]) T            { return best(c, more, cmpFor[T]()) }
func Collections_min[T any](c Coll[T]) T            { return best(c, less, cmpFor[T]()) }
func Collections_max_Collection[T any](c Coll[T]) T { return Collections_max(c) }
func Collections_min_Collection[T any](c Coll[T]) T { return Collections_min(c) }
func Collections_max_Collection_Comparator[T any](c Coll[T], by Comparator[T]) T {
	return best(c, more, orNatural(by))
}
func Collections_min_Collection_Comparator[T any](c Coll[T], by Comparator[T]) T {
	return best(c, less, orNatural(by))
}

func Collections_swap[T any](l *List[T], i, j int32) { l.Set(i, l.Set(j, l.Get(i))) }

func Collections_reverse[T any](l *List[T]) {
	for i, j := int32(0), l.Size()-1; i < j; i, j = i+1, j-1 {
		Collections_swap(l, i, j)
	}
}

func Collections_shuffle_List_Random[T any](l *List[T], r *Random) {
	for i := l.Size(); i > 1; i-- {
		Collections_swap(l, i-1, r.NextInt(i))
	}
}

func Collections_shuffle_List_RandomGenerator[T any](l *List[T], r *Random) {
	Collections_shuffle_List_Random(l, r)
}

func Collections_shuffle_List[T any](l *List[T]) { Collections_shuffle_List_Random(l, NewRandom_()) }

func Collections_fill[T any](l *List[T], x T) {
	for i, n := int32(0), l.Size(); i < n; i++ {
		l.Set(i, x)
	}
}

func Collections_rotate[T any](l *List[T], by int32) {
	n := l.Size()
	if n == 0 {
		return
	}
	by = (by%n + n) % n
	a := collect(l)
	for i, x := range a {
		l.Set((int32(i)+by)%n, x)
	}
}

func Collections_addAll[T any](c interface{ Add(T) bool }, xs ...T) bool {
	hit := false
	for _, x := range xs {
		hit = c.Add(x) || hit
	}
	return hit
}

func Collections_frequency[T any](c Coll[T], x T) int32 {
	n := int32(0)
	eq := eqFor[T]()
	for y := range c.All() {
		if eq(x, y) {
			n++
		}
	}
	return n
}

func Collections_disjoint[T any](a, b Coll[T]) bool {
	for x := range a.All() {
		if contains(b, x) {
			return false
		}
	}
	return true
}

func Collections_binarySearch_List_Object[T any](l *List[T], key T) int32 {
	return Collections_binarySearch_List_Object_Comparator(l, key, nil)
}

func Collections_binarySearch_List_Object_Comparator[T any](l *List[T], key T, c Comparator[T]) int32 {
	cmp := orNatural(c)
	lo, hi := int32(0), l.Size()-1
	for lo <= hi {
		m := int32(uint32(lo+hi) >> 1)
		if d := cmp(l.Get(m), key); d < 0 {
			lo = m + 1
		} else if d > 0 {
			hi = m - 1
		} else {
			return m
		}
	}
	return -(lo + 1)
}
