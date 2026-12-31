package jrt

import "iter"

type Iterator[T any] interface {
	HasNext() bool
	Next() T
	Remove()
}

type listIterator[T any] struct {
	l    *List[T]
	i    int32
	last int32
	mod  int32
}

func (it *listIterator[T]) HasNext() bool { return it.i != it.l.Size() }

func (it *listIterator[T]) Next() T {
	if listMod(it.l) != it.mod {
		throwCME()
	}
	if it.i >= it.l.Size() {
		throwNoElement(NullString)
	}
	it.last = it.i
	it.i++
	return it.l.Get(it.last)
}

func (it *listIterator[T]) Remove() {
	listWrite(it.l)
	if it.l.src == nil && it.l.fixed == fixedSize {
		ThrowNew(UnsupportedOperationException_class, "remove")
	}
	if it.l.src == nil && it.l.fixed == singleton {
		throwUOE()
	}
	if it.last < 0 {
		ThrowNew(IllegalStateException_class, NullString)
	}
	if listMod(it.l) != it.mod {
		throwCME()
	}
	List_remove(it.l, it.last)
	it.i = it.last
	it.last = -1
	it.mod = listMod(it.l)
}

// a pulled sequence, one element ahead
type seqIterator[T any] struct {
	next func() (T, bool)
	x    T
	ok   bool
	read bool
}

func newSeqIterator[T any](s iter.Seq[T]) *seqIterator[T] {
	next, _ := iter.Pull(s)
	return &seqIterator[T]{next: next}
}

func (it *seqIterator[T]) HasNext() bool {
	if !it.read {
		it.x, it.ok = it.next()
		it.read = true
	}
	return it.ok
}

func (it *seqIterator[T]) Next() T {
	if !it.HasNext() {
		throwNoElement(NullString)
	}
	it.read = false
	return it.x
}

func (it *seqIterator[T]) Remove() { throwUOE() }

func Iterator_forEachRemaining[T any](it Iterator[T], f Consumer[T]) {
	needFunc(f == nil)
	for it.HasNext() {
		f(it.Next())
	}
}
