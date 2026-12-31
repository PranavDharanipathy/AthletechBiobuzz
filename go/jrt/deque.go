package jrt

import "iter"

// ArrayDeque, Deque, Queue: a ring. Positions only count up from head, so an iterator can tell that its element is gone
type Deque[T any] struct {
	ring []T
	head int64
	n    int32
}

type (
	ArrayDeque[T any] = Deque[T]
	Queue[T any]      = Deque[T]
)

func NewArrayDeque[T any]() *Deque[T] { return &Deque[T]{ring: make([]T, 16)} }

func NewArrayDeque_int[T any](n int32) *Deque[T] {
	size := 1
	for size < int(n) {
		size *= 2
	}
	return &Deque[T]{ring: make([]T, size)}
}

func NewArrayDeque_Collection[T any](c Coll[T]) *Deque[T] {
	d := NewArrayDeque_int[T](c.Size())
	Deque_addAll(d, c)
	return d
}

func dequeAt[T any](d *Deque[T], p int64) *T { return &d.ring[p&int64(len(d.ring)-1)] }
func dequeEnd[T any](d *Deque[T]) int64      { return d.head + int64(d.n) }

func dequeRoom[T any](d *Deque[T]) {
	if int(d.n) < len(d.ring) {
		return
	}
	old := *d
	d.ring = make([]T, max(2*len(old.ring), 16))
	for p := d.head; p < dequeEnd(d); p++ {
		*dequeAt(d, p) = *dequeAt(&old, p)
	}
}

func Deque_addFirst[T any](d *Deque[T], x T) {
	if isNullOf(x) {
		throwNull()
	}
	dequeRoom(d)
	d.head--
	d.n++
	*dequeAt(d, d.head) = x
}

func Deque_addLast[T any](d *Deque[T], x T) {
	if isNullOf(x) {
		throwNull()
	}
	dequeRoom(d)
	*dequeAt(d, dequeEnd(d)) = x
	d.n++
}

func (d *Deque[T]) Add(x T) bool                    { Deque_addLast(d, x); return true }
func Deque_offer[T any](d *Deque[T], x T) bool      { Deque_addLast(d, x); return true }
func Deque_offerLast[T any](d *Deque[T], x T) bool  { Deque_addLast(d, x); return true }
func Deque_offerFirst[T any](d *Deque[T], x T) bool { Deque_addFirst(d, x); return true }
func Deque_push[T any](d *Deque[T], x T)            { Deque_addFirst(d, x) }

func Deque_addAll[T any](d *Deque[T], c Coll[T]) bool {
	n := d.n
	for x := range c.All() {
		Deque_addLast(d, x)
	}
	return d.n > n
}

func Deque_peekFirst[T any](d *Deque[T]) T {
	if d.n == 0 {
		return nullFor[T]()
	}
	return *dequeAt(d, d.head)
}

func Deque_peekLast[T any](d *Deque[T]) T {
	if d.n == 0 {
		return nullFor[T]()
	}
	return *dequeAt(d, dequeEnd(d)-1)
}

func Deque_pollFirst[T any](d *Deque[T]) T {
	x := Deque_peekFirst(d)
	if d.n > 0 {
		var zero T
		*dequeAt(d, d.head) = zero
		d.head++
		d.n--
	}
	return x
}

func Deque_pollLast[T any](d *Deque[T]) T {
	x := Deque_peekLast(d)
	if d.n > 0 {
		var zero T
		d.n--
		*dequeAt(d, dequeEnd(d)) = zero
	}
	return x
}

func dequeSome[T any](d *Deque[T]) *Deque[T] {
	if d.n == 0 {
		throwNoElement(NullString)
	}
	return d
}

func Deque_peek[T any](d *Deque[T]) T        { return Deque_peekFirst(d) }
func Deque_poll[T any](d *Deque[T]) T        { return Deque_pollFirst(d) }
func Deque_element[T any](d *Deque[T]) T     { return Deque_peekFirst(dequeSome(d)) }
func Deque_getFirst[T any](d *Deque[T]) T    { return Deque_peekFirst(dequeSome(d)) }
func Deque_getLast[T any](d *Deque[T]) T     { return Deque_peekLast(dequeSome(d)) }
func Deque_remove[T any](d *Deque[T]) T      { return Deque_pollFirst(dequeSome(d)) }
func Deque_pop[T any](d *Deque[T]) T         { return Deque_pollFirst(dequeSome(d)) }
func Deque_removeFirst[T any](d *Deque[T]) T { return Deque_pollFirst(dequeSome(d)) }
func Deque_removeLast[T any](d *Deque[T]) T  { return Deque_pollLast(dequeSome(d)) }
func (d *Deque[T]) Size() int32              { return d.n }
func (d *Deque[T]) IsEmpty() bool            { return d.n == 0 }

func Deque_clear[T any](d *Deque[T]) {
	clear(d.ring)
	d.head, d.n = dequeEnd(d), 0
}

func dequeFind[T any](d *Deque[T], x T, from, step int64) int64 {
	eq := eqFor[T]()
	for p := from; p >= d.head && p < dequeEnd(d); p += step {
		if eq(x, *dequeAt(d, p)) {
			return p
		}
	}
	return -1 << 63
}

func dequeRemoveAt[T any](d *Deque[T], p int64) bool {
	if p < d.head {
		return false
	}
	for ; p < dequeEnd(d)-1; p++ {
		*dequeAt(d, p) = *dequeAt(d, p+1)
	}
	Deque_pollLast(d)
	return true
}

func Deque_contains[T any](d *Deque[T], x T) bool {
	return d.n > 0 && dequeFind(d, x, d.head, 1) >= d.head
}
func Deque_removeFirstOccurrence[T any](d *Deque[T], x T) bool {
	return dequeRemoveAt(d, dequeFind(d, x, d.head, 1))
}
func Deque_removeLastOccurrence[T any](d *Deque[T], x T) bool {
	return dequeRemoveAt(d, dequeFind(d, x, dequeEnd(d)-1, -1))
}
func Deque_remove_Object[T any](d *Deque[T], x T) bool { return Deque_removeFirstOccurrence(d, x) }

func Deque_removeIf[T any](d *Deque[T], p Predicate[T]) bool {
	needFunc(p == nil)
	return dequeFilter(d, func(x T) bool { return !p(x) })
}

func Deque_removeAll[T any](d *Deque[T], c Coll[T]) bool {
	return dequeFilter(d, func(x T) bool { return !contains(c, x) })
}
func Deque_retainAll[T any](d *Deque[T], c Coll[T]) bool {
	return dequeFilter(d, func(x T) bool { return contains(c, x) })
}

func dequeFilter[T any](d *Deque[T], keep func(T) bool) bool {
	var out []T
	for x := range d.All() {
		if keep(x) {
			out = append(out, x)
		}
	}
	if len(out) == int(d.n) {
		return false
	}
	Deque_clear(d)
	for _, x := range out {
		Deque_addLast(d, x)
	}
	return true
}

type dequeIterator[T any] struct {
	d          *Deque[T]
	p, last    int64
	left       int32
	back, seen bool
}

func (it *dequeIterator[T]) HasNext() bool { return it.left > 0 }

func (it *dequeIterator[T]) Next() T {
	if it.left <= 0 {
		throwNoElement(NullString)
	}
	if it.p < it.d.head || it.p >= dequeEnd(it.d) {
		throwCME()
	}
	it.last, it.seen = it.p, true
	it.left--
	if it.back {
		it.p--
	} else {
		it.p++
	}
	return *dequeAt(it.d, it.last)
}

func (it *dequeIterator[T]) Remove() {
	if !it.seen {
		ThrowNew(IllegalStateException_class, NullString)
	}
	dequeRemoveAt(it.d, it.last)
	it.seen = false
	if !it.back {
		it.p--
	}
}

func Deque_iterator[T any](d *Deque[T]) Iterator[T] {
	return &dequeIterator[T]{d: d, p: d.head, left: d.n}
}
func Deque_descendingIterator[T any](d *Deque[T]) Iterator[T] {
	return &dequeIterator[T]{d: d, p: dequeEnd(d) - 1, left: d.n, back: true}
}

func dequeEach[T any](d *Deque[T], yield func(T) bool) {
	it := dequeIterator[T]{d: d, p: d.head, left: d.n}
	for it.left > 0 && yield(it.Next()) {
	}
}

func (d *Deque[T]) All() iter.Seq[T] { return func(yield func(T) bool) { dequeEach(d, yield) } }

func Deque_forEach[T any](d *Deque[T], f Consumer[T]) {
	needFunc(f == nil)
	for x := range d.All() {
		f(x)
	}
}

func Deque_stream[T any](d *Deque[T]) *Stream[T] { return seqStream(d.All(), d.Size) }
func Deque_toArray_[T any](d *Deque[T]) []any    { return objects(d.All(), d.n) }
func Deque_toString[T any](d *Deque[T]) string   { return d.dyn().text() }

type dynDeque struct {
	self any
	each func(yield func(any) bool)
}

func (d *Deque[T]) dyn() dynamic {
	return &dynDeque{d, func(yield func(any) bool) { d.All()(func(x T) bool { return yield(Obj(x)) }) }}
}

func (d *dynDeque) text() string      { return commas(d.self, d.each) }
func (d *dynDeque) hash() int32       { return IdentityHash(d.self) }
func (d *dynDeque) equals(o any) bool { return o == d.self }
func (d *dynDeque) class() string     { return "java.util.ArrayDeque" }

func Deque_toArray_ObjectArray[U, T any](d *Deque[T], out []U) []U {
	return List_toArray(newList(collect(d)), out)
}
