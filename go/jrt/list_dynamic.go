package jrt

// a List where Java has an Object or a List<?>
type dynList struct {
	self  any
	count func() int32
	at    func(i int32) any
	cut   func(i int32) any
	empty func()
	each  func(yield func(any) bool)
	mod   func() int32
	plain bool // a List, not another Collection
}

func (l *List[T]) dyn() dynamic {
	return &dynList{
		self:  l,
		plain: l.src == nil || l.src.kind() != aSet,
		count: l.Size,
		at:    func(i int32) any { return Obj(l.Get(i)) },
		cut:   func(i int32) any { return Obj(List_remove(l, i)) },
		empty: func() { List_clear(l) },
		mod:   func() int32 { return listMod(l) },
		each: func(yield func(any) bool) {
			for x := range l.All() {
				if !yield(Obj(x)) {
					return
				}
			}
		},
	}
}

func (d *dynList) modCount() int32              { return d.mod() }
func (d *dynList) kind() srcKind                { return aList }
func (d *dynList) size() int32                  { return d.count() }
func (d *dynList) get(i int32) any              { return d.at(i) }
func (d *dynList) set(int32, any) any           { throwUOE(); return nil }
func (d *dynList) insert(int32, any)            { throwUOE() }
func (d *dynList) remove(i int32) any           { return d.cut(i) }
func (d *dynList) clear()                       { d.empty() }
func (d *dynList) iterate(yield func(any) bool) { d.each(yield) }

func (d *dynList) class() string { return "java.util.ArrayList" }
func (d *dynList) text() string  { return commas(d.self, d.each) }

func (d *dynList) hash() int32 {
	h := int32(1)
	for x := range d.each {
		h = 31*h + Objects_hashCode(x)
	}
	return h
}

func (d *dynList) equals(o any) bool {
	if o == d.self {
		return true
	}
	e, ok := dynOf(o).(*dynList)
	if !ok || d.count() != e.count() {
		return false
	}
	b := make([]any, 0, e.count())
	for x := range e.each {
		b = append(b, x)
	}
	i := 0
	for x := range d.each {
		if i >= len(b) || !Equals(x, b[i]) {
			return false
		}
		i++
	}
	return true
}

func (d *dynList) wild() *List[any] {
	if same, ok := d.self.(*List[any]); ok {
		return same
	}
	return viewList[any](d)
}

// v instanceof List<?>
func List_is(v any) bool {
	l, ok := dynOf(v).(*dynList)
	return ok && l.plain
}

func Collection_is(v any) bool {
	switch dynOf(v).(type) {
	case *dynList, *dynSet:
		return true
	}
	return false
}

// (List<?>) v
func List_wild(v any) *List[any] {
	if IsNull(v) {
		return nil
	}
	l, ok := dynOf(v).(*dynList)
	if !ok {
		panic(classCast(v, "java.util.List"))
	}
	return l.wild()
}

// (List<T>) v, unchecked as in Java
func List_cast[T any](v any) *List[T] {
	if IsNull(v) {
		return nil
	}
	if l, ok := v.(*List[T]); ok {
		return l
	}
	return viewList[T](&castList[any, T]{List_wild(v), castAny[T]})
}

// an element of one type as another through what it is as an Object
func castFor[S, T any]() func(S) T {
	if f, ok := any(func(x T) T { return x }).(func(S) T); ok {
		return f
	}
	return func(x S) T { return castAny[T](Obj(x)) }
}

func castAny[T any](o any) T {
	if o == nil {
		return nullFor[T]()
	}
	var t T
	if !castInto(&t, o) {
		x, ok := o.(T)
		if !ok {
			panic(classCast(o, ClassName(t)))
		}
		return x
	}
	return t
}

// false: to points to a class of our own
func castInto(to, o any) bool {
	switch p := to.(type) {
	case *string:
		*p = CastString(o)
	case *Box[float64]:
		*p = CastBox[float64](o)
	case *Box[int32]:
		*p = CastBox[int32](o)
	case *Box[int64]:
		*p = CastBox[int64](o)
	case *Box[bool]:
		*p = CastBox[bool](o)
	case *Box[uint16]:
		*p = CastBox[uint16](o)
	case *Box[float32]:
		*p = CastBox[float32](o)
	case *any:
		*p = o
	default:
		return false
	}
	return true
}

// an Object as a key. One of another type just isn't in the collection
func keyIn[K any](o any) (k K, ok bool) {
	if o = Obj(o); o == nil {
		return nullFor[K](), true
	}
	if known, fits := keyInto(&k, o); known {
		return k, fits
	}
	k, ok = o.(K)
	return k, ok
}

func keyInto(to, o any) (known, fits bool) {
	switch p := to.(type) {
	case *string:
		*p, fits = o.(string)
	case *Box[float64]:
		p.V, p.Ok = o.(float64)
		fits = p.Ok
	case *Box[int32]:
		p.V, p.Ok = o.(int32)
		fits = p.Ok
	case *Box[int64]:
		p.V, p.Ok = o.(int64)
		fits = p.Ok
	default:
		return false, false
	}
	return true, fits
}
