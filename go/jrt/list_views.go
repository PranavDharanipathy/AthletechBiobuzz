package jrt

import "strconv"

type subList[T any] struct {
	l      *List[T]
	off, n int32
	mod    int32
}

func (s *subList[T]) check() {
	if listMod(s.l) != s.mod {
		throwCME()
	}
}

func (s *subList[T]) index(i int32) int32 {
	if uint32(i) >= uint32(s.n) {
		throwIOOBE(boundsText(i, s.n))
	}
	s.check()
	return s.off + i
}

func (s *subList[T]) modCount() int32    { return listMod(s.l) }
func (s *subList[T]) kind() srcKind      { return aList }
func (s *subList[T]) size() int32        { s.check(); return s.n }
func (s *subList[T]) get(i int32) T      { return s.l.Get(s.index(i)) }
func (s *subList[T]) set(i int32, x T) T { return s.l.Set(s.index(i), x) }
func (s *subList[T]) insert(i int32, x T) {
	if i < 0 || i > s.n {
		throwIOOBE("Index: " + strconv.Itoa(int(i)) + ", Size: " + strconv.Itoa(int(s.n)))
	}
	s.check()
	List_add_int_Object(s.l, s.off+i, x)
	s.n++
	s.mod = listMod(s.l)
}

func (s *subList[T]) remove(i int32) T {
	x := List_remove(s.l, s.index(i))
	s.n--
	s.mod = listMod(s.l)
	return x
}

func (s *subList[T]) clear() {
	s.check()
	for s.n > 0 {
		s.remove(s.n - 1)
	}
}

func (s *subList[T]) iterate(yield func(T) bool) {
	s.check()
	for i := int32(0); i != s.n; i++ {
		if !yield(s.get(i)) {
			return
		}
	}
}

type roList[T any] struct{ l *List[T] }

func (s *roList[T]) modCount() int32            { return listMod(s.l) }
func (s *roList[T]) kind() srcKind              { return readOnly }
func (s *roList[T]) size() int32                { return s.l.Size() }
func (s *roList[T]) get(i int32) T              { return s.l.Get(i) }
func (s *roList[T]) set(_ int32, x T) T         { throwUOE(); return x }
func (s *roList[T]) insert(int32, T)            { throwUOE() }
func (s *roList[T]) remove(i int32) T           { throwUOE(); return s.get(i) }
func (s *roList[T]) clear()                     { throwUOE() }
func (s *roList[T]) iterate(yield func(T) bool) { s.l.All()(yield) }

// List<Sub> seen as List<? extends Super>
type castList[S, T any] struct {
	l *List[S]
	f func(S) T
}

func (s *castList[S, T]) modCount() int32    { return listMod(s.l) }
func (s *castList[S, T]) kind() srcKind      { return aList }
func (s *castList[S, T]) size() int32        { return s.l.Size() }
func (s *castList[S, T]) get(i int32) T      { return s.f(s.l.Get(i)) }
func (s *castList[S, T]) set(_ int32, x T) T { throwUOE(); return x }
func (s *castList[S, T]) insert(int32, T)    { throwUOE() }
func (s *castList[S, T]) remove(i int32) T   { return s.f(List_remove(s.l, i)) }
func (s *castList[S, T]) clear()             { List_clear(s.l) }
func (s *castList[S, T]) iterate(yield func(T) bool) {
	for x := range s.l.All() {
		if !yield(s.f(x)) {
			return
		}
	}
}

func List_view[T, S any](l *List[S], f func(S) T) *List[T] {
	if l == nil {
		return nil
	}
	return viewList[T](&castList[S, T]{l, f})
}

// a Set, or a Map's values, as a Collection
type collView[T any] struct {
	t       table
	elem    func(*node) T
	ro      bool
	movable bool
}

func (s *collView[T]) node(i int32) *node {
	for n := range s.t.each {
		if i == 0 {
			return n
		}
		i--
	}
	throwNoElement(NullString)
	return nil
}

func (s *collView[T]) modCount() int32    { return 0 }
func (s *collView[T]) kind() srcKind      { return aSet }
func (s *collView[T]) size() int32        { return s.t.size() }
func (s *collView[T]) get(i int32) T      { return s.elem(s.node(i)) }
func (s *collView[T]) set(_ int32, x T) T { throwUOE(); return x }
func (s *collView[T]) insert(int32, T)    { throwUOE() }
func (s *collView[T]) remove(i int32) T {
	n := s.node(i)
	x := s.elem(n)
	writable(s.ro)
	s.t.unlink(n, s.movable)
	return x
}
func (s *collView[T]) clear()                     { writable(s.ro); s.t.clear() }
func (s *collView[T]) iterate(yield func(T) bool) { elements(s.t, s.elem)(yield) }
