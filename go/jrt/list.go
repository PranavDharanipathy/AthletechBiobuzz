package jrt

import (
	"iter"
	"strconv"
)

// every java.util.List and Collection. Plain lists keep their elements in a; views (unmodifiable, subList, map values...) have a == nil and go through src,
// so the one length check in Get covers both. What isn't used everywhere is a function (List_sort), not a method: see dynamic.go
type List[T any] struct {
	a     []T
	src   listSrc[T]
	mod   int32
	fixed uint8
}

type (
	ArrayList[T any]  = List[T]
	LinkedList[T any] = List[T]
	Collection[T any] = List[T]
)

const (
	growable  uint8 = iota
	fixedSize       // Arrays.asList: set works, add and remove throw
	immutable
	singleton // like immutable, but clear and removeIf throw too
)

type listSrc[T any] interface {
	size() int32
	get(i int32) T
	set(i int32, x T) T
	insert(i int32, x T)
	remove(i int32) T
	clear()
	iterate(yield func(T) bool)
	modCount() int32
	kind() srcKind
}

type srcKind uint8

const (
	aList srcKind = iota
	readOnly
	aSet // or a map's values: a Collection, not a List
)

func newList[T any](a []T) *List[T]         { return &List[T]{a: a} }
func NewArrayList[T any]() *List[T]         { return &List[T]{} }
func NewLinkedList[T any]() *List[T]        { return &List[T]{} }
func viewList[T any](s listSrc[T]) *List[T] { return &List[T]{src: s} }

func NewArrayList_int[T any](n int32) *List[T] {
	checkCapacity(n)
	return &List[T]{a: make([]T, 0, n)}
}

func checkCapacity(n int32) {
	if n < 0 {
		ThrowNew(IllegalArgumentException_class, "Illegal Capacity: "+strconv.Itoa(int(n)))
	}
}

func NewArrayList_Collection[T any](c Coll[T]) *List[T] { return &List[T]{a: collect(c)} }

func NewLinkedList_Collection[T any](c Coll[T]) *List[T] { return NewArrayList_Collection(c) }

func collect[T any](c Coll[T]) []T {
	if l, ok := c.(*List[T]); ok && l.src == nil {
		return append(make([]T, 0, len(l.a)), l.a...)
	}
	a := make([]T, 0, c.Size())
	for x := range c.All() {
		a = append(a, x)
	}
	return a
}

func (l *List[T]) Size() int32 {
	if l.src != nil {
		return l.src.size()
	}
	return int32(len(l.a))
}

func (l *List[T]) IsEmpty() bool { return l.Size() == 0 }

func (l *List[T]) Get(i int32) T {
	if uint(uint32(i)) < uint(len(l.a)) {
		return l.a[i]
	}
	return l.getSlow(i)
}

//go:noinline
func (l *List[T]) getSlow(i int32) T {
	if l.src == nil {
		listBounds(l.fixed, i, int32(len(l.a)))
	}
	return l.src.get(i)
}

func listBounds(fixed uint8, i, n int32) {
	switch fixed {
	case fixedSize:
		panic(newThrowable(ArrayIndexOutOfBoundsException_class, boundsText(i, n), nil))
	case immutable:
		throwIOOBE(boundsTextEmpty(i, n))
	case singleton:
		throwIOOBE("Index: " + strconv.Itoa(int(i)) + ", Size: 1")
	}
	throwIOOBE(boundsText(i, n))
}

func boundsText(i, n int32) string {
	return "Index " + strconv.Itoa(int(i)) + " out of bounds for length " + strconv.Itoa(int(n))
}

func boundsTextEmpty(i, n int32) string {
	if n == 0 {
		return "Index: " + strconv.Itoa(int(i))
	}
	return boundsText(i, n)
}

func (l *List[T]) Set(i int32, x T) T {
	if l.src != nil {
		return l.src.set(i, x)
	}
	writable(l.fixed >= immutable)
	if uint32(i) >= uint32(len(l.a)) {
		listBounds(l.fixed, i, int32(len(l.a)))
	}
	old := l.a[i]
	l.a[i] = x
	return old
}

func (l *List[T]) Add(x T) bool {
	if n := len(l.a); n < cap(l.a) && l.fixed == growable {
		l.mod++
		l.a = l.a[:n+1]
		l.a[n] = x
		return true
	}
	return l.addSlow(x)
}

//go:noinline
func (l *List[T]) addSlow(x T) bool {
	writable(l.fixed != growable)
	if l.src != nil {
		l.src.insert(l.src.size(), x)
		return true
	}
	l.mod++
	if cap(l.a) == 0 {
		l.a = make([]T, 0, 8)
	}
	l.a = append(l.a, x)
	return true
}

func (l *List[T]) All() iter.Seq[T] {
	if l.src != nil {
		return l.src.iterate
	}
	return l.each
}

func (l *List[T]) each(yield func(T) bool) {
	mod := l.mod
	for i := 0; i != len(l.a); i++ {
		if l.mod != mod {
			throwCME()
		}
		if !yield(l.a[i]) {
			return
		}
	}
}

func List_add_int_Object[T any](l *List[T], i int32, x T) {
	if l.src != nil {
		l.src.insert(i, x)
		return
	}
	writable(l.fixed != growable)
	checkAdd(i, l.Size())
	l.mod++
	var zero T
	l.a = append(l.a, zero)
	copy(l.a[i+1:], l.a[i:])
	l.a[i] = x
}

func checkAdd(i, n int32) {
	if i < 0 || i > n {
		throwIOOBE("Index: " + strconv.Itoa(int(i)) + ", Size: " + strconv.Itoa(int(n)))
	}
}

func List_addFirst[T any](l *List[T], x T) { List_add_int_Object(l, 0, x) }
func List_addLast[T any](l *List[T], x T)  { l.Add(x) }

func List_getFirst[T any](l *List[T]) T {
	notEmpty(l.Size())
	return l.Get(0)
}

func List_getLast[T any](l *List[T]) T {
	notEmpty(l.Size())
	return l.Get(l.Size() - 1)
}

func List_removeFirst[T any](l *List[T]) T {
	notEmpty(l.Size())
	return List_remove(l, 0)
}

func List_removeLast[T any](l *List[T]) T {
	notEmpty(l.Size())
	return List_remove(l, l.Size()-1)
}

func notEmpty(n int32) {
	if n == 0 {
		throwNoElement(NullString)
	}
}

// an unmodifiable list says no before it looks whether there is anything to do
func listWrite[T any](l *List[T]) {
	if l.src != nil {
		writable(l.src.kind() == readOnly)
	}
}

func List_addAll[T any](l *List[T], c Coll[T]) bool {
	listWrite(l)
	b := collect(c)
	if l.src != nil {
		n := l.src.size()
		for i, x := range b {
			l.src.insert(n+int32(i), x)
		}
		return len(b) > 0
	}
	if l.fixed != growable {
		writable(len(b) > 0)
		return false
	}
	l.mod++
	l.a = append(l.a, b...)
	return len(b) > 0
}

func List_addAll_int_Collection[T any](l *List[T], i int32, c Coll[T]) bool {
	listWrite(l)
	checkAdd(i, l.Size())
	b := collect(c)
	if l.src != nil {
		for k, x := range b {
			l.src.insert(i+int32(k), x)
		}
		return len(b) > 0
	}
	if len(b) == 0 {
		return false
	}
	writable(l.fixed != growable)
	l.mod++
	n := len(l.a)
	l.a = append(l.a, b...)
	copy(l.a[int(i)+len(b):], l.a[i:n])
	copy(l.a[i:], b)
	return true
}

func List_remove[T any](l *List[T], i int32) T {
	if l.src != nil {
		return l.src.remove(i)
	}
	writable(l.fixed != growable)
	if uint32(i) >= uint32(len(l.a)) {
		listBounds(l.fixed, i, int32(len(l.a)))
	}
	l.mod++
	old := l.a[i]
	copy(l.a[i:], l.a[i+1:])
	listShrink(l, len(l.a)-1)
	return old
}

func listShrink[T any](l *List[T], n int) {
	clear(l.a[n:])
	l.a = l.a[:n]
}

func List_remove_Object[T any](l *List[T], x T) bool {
	listWrite(l)
	i := List_indexOf(l, x)
	if i < 0 {
		return false
	}
	List_remove(l, i)
	return true
}

func List_clear[T any](l *List[T]) {
	if l.src != nil {
		l.src.clear()
		return
	}
	if l.fixed != growable {
		writable(len(l.a) > 0)
		return
	}
	l.mod++
	listShrink(l, 0)
}

func List_removeIf[T any](l *List[T], drop Predicate[T]) bool {
	needFunc(drop == nil)
	listWrite(l)
	if l.src != nil || l.fixed != growable {
		writable(l.fixed == singleton)
		hit := false
		for i := int32(0); i < l.Size(); {
			if drop(l.Get(i)) {
				List_remove(l, i)
				hit = true
			} else {
				i++
			}
		}
		return hit
	}
	mod := l.mod
	gone := make([]bool, len(l.a))
	hit := false
	for i, x := range l.a {
		gone[i] = drop(x)
		hit = hit || gone[i]
	}
	if l.mod != mod {
		throwCME()
	}
	if !hit {
		return false
	}
	l.mod++
	n := 0
	for i, x := range l.a {
		if !gone[i] {
			l.a[n] = x
			n++
		}
	}
	listShrink(l, n)
	return true
}

func contains[T any](c Coll[T], x T) bool {
	if s, ok := c.(*Set[T]); ok {
		return s.Contains(x)
	}
	eq := eqFor[T]()
	for y := range c.All() {
		if eq(x, y) {
			return true
		}
	}
	return false
}

func List_removeAll[T any](l *List[T], c Coll[T]) bool {
	return List_removeIf(l, func(x T) bool { return contains(c, x) })
}

func List_retainAll[T any](l *List[T], c Coll[T]) bool {
	return List_removeIf(l, func(x T) bool { return !contains(c, x) })
}

func List_replaceAll[T any](l *List[T], f UnaryOperator[T]) {
	needFunc(f == nil)
	listWrite(l)
	for i, n := int32(0), l.Size(); i < n; i++ {
		l.Set(i, f(l.Get(i)))
	}
}

func List_indexOf[T any](l *List[T], x T) int32 {
	if s, ok := any(l.a).([]string); ok && l.src == nil {
		return indexOfString(s, any(x).(string))
	}
	eq := eqFor[T]()
	i := int32(0)
	for y := range l.All() {
		if eq(x, y) {
			return i
		}
		i++
	}
	return -1
}

func indexOfString(a []string, x string) int32 {
	for i := range a {
		if a[i] == x {
			return int32(i)
		}
	}
	return -1
}

func List_lastIndexOf[T any](l *List[T], x T) int32 {
	eq := eqFor[T]()
	for i := l.Size() - 1; i >= 0; i-- {
		if eq(x, l.Get(i)) {
			return i
		}
	}
	return -1
}

func List_contains[T any](l *List[T], x T) bool { return List_indexOf(l, x) >= 0 }

func List_containsAll[T any](l *List[T], c Iterable[T]) bool {
	for x := range c.All() {
		if !List_contains(l, x) {
			return false
		}
	}
	return true
}

func List_forEach[T any](l *List[T], f Consumer[T]) {
	needFunc(f == nil)
	mod := l.mod
	if l.src == nil {
		for _, x := range l.a {
			f(x)
			if l.mod != mod {
				throwCME()
			}
		}
		return
	}
	for x := range l.All() {
		f(x)
	}
}

func List_iterator[T any](l *List[T]) Iterator[T] {
	if s, ok := l.src.(*collView[T]); ok {
		return newNodeIterator(s.t, s.elem, s.ro)
	}
	return &listIterator[T]{l: l, mod: listMod(l), last: -1}
}

func listMod[T any](l *List[T]) int32 {
	if l.src != nil {
		return l.src.modCount()
	}
	return l.mod
}

func List_subList[T any](l *List[T], from, to int32) *List[T] {
	n := l.Size()
	switch {
	case from < 0:
		throwIOOBE("fromIndex = " + strconv.Itoa(int(from)))
	case to > n:
		throwIOOBE("toIndex = " + strconv.Itoa(int(to)))
	case from > to:
		ThrowNew(IllegalArgumentException_class, "fromIndex("+strconv.Itoa(int(from))+") > toIndex("+strconv.Itoa(int(to))+")")
	}
	return viewList[T](&subList[T]{l, from, to - from, listMod(l)})
}

func List_sort[T any](l *List[T], c Comparator[T]) {
	if l.fixed == immutable && l.src == nil && len(l.a) == 0 || l.fixed == singleton {
		return
	}
	listWrite(l)
	if l.src != nil {
		a := collect(l)
		sortObjects(a, c)
		for i, x := range a {
			l.src.set(int32(i), x)
		}
		return
	}
	mod := l.mod
	sortObjects(l.a, c)
	if l.mod != mod {
		throwCME()
	}
	if l.fixed == growable {
		l.mod++
	}
}

func objects[T any](s iter.Seq[T], n int32) []any {
	a := make([]any, 0, n)
	for x := range s {
		a = append(a, Obj(x))
	}
	return a
}

func List_toArray_[T any](l *List[T]) []any { return objects(l.All(), l.Size()) }

func List_toArray[U, T any](l *List[T], out []U) []U {
	n := int(l.Size())
	if out == nil {
		throwNull()
	}
	if len(out) < n {
		out = make([]U, n)
	} else if len(out) > n {
		out[n] = nullFor[U]()
	}
	if same, ok := any(out).([]T); ok && l.src == nil {
		copy(same, l.a)
		return out
	}
	conv := castFor[T, U]()
	i := 0
	for x := range l.All() {
		out[i] = conv(x)
		i++
	}
	return out
}

func List_stream[T any](l *List[T]) *Stream[T] {
	if l.src == nil {
		return listStream(l)
	}
	return seqStream(l.src.iterate, l.src.size)
}

func List_parallelStream[T any](l *List[T]) *Stream[T] { return Stream_parallel(List_stream(l)) }

func List_equals[T any](l *List[T], o any) bool { return l.dyn().equals(o) }
func List_hashCode[T any](l *List[T]) int32     { return l.dyn().hash() }
func List_toString[T any](l *List[T]) string    { return l.dyn().text() }
