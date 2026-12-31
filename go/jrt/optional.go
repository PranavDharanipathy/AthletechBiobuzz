package jrt

type Optional[T any] struct{ m maybe[T] }

func optionalFrom[T any](m maybe[T]) *Optional[T] {
	if m.ok && isNullOf(m.v) {
		throwNull()
	}
	return &Optional[T]{m}
}

func Optional_empty[T any]() *Optional[T] { return &Optional[T]{} }
func Optional_of[T any](x T) *Optional[T] { return optionalFrom(maybe[T]{x, true}) }
func Optional_ofNullable[T any](x T) *Optional[T] {
	if isNullOf(x) {
		return &Optional[T]{}
	}
	return &Optional[T]{maybe[T]{x, true}}
}

func maybeGet[T any](m maybe[T]) T {
	if !m.ok {
		throwNoElement("No value present")
	}
	return m.v
}

func maybeOr[T any](m maybe[T], x T) T {
	if m.ok {
		return m.v
	}
	return x
}

func maybeOrGet[T any](m maybe[T], f func() T) T {
	if m.ok {
		return m.v
	}
	needFunc(f == nil)
	return f()
}

func maybeOrThrow[T any](m maybe[T], f func() *Throwable) T {
	if !m.ok {
		needFunc(f == nil)
		Throw(NotNull(f()))
	}
	return m.v
}

func maybeWith[T any](m maybe[T], f func(T)) {
	if m.ok {
		needFunc(f == nil)
		f(m.v)
	}
}

func maybeText[T any](m maybe[T], name string) string {
	if !m.ok {
		return name + ".empty"
	}
	return name + "[" + ToString(m.v) + "]"
}

func maybeSame[T any](m maybe[T], o maybe[T]) bool {
	return m.ok == o.ok && (!m.ok || eqFor[T]()(m.v, o.v))
}

func maybeHash[T any](m maybe[T]) int32 {
	if !m.ok {
		return 0
	}
	return Objects_hashCode(m.v)
}

func (o *Optional[T]) Get() T                                   { return maybeGet(o.m) }
func (o *Optional[T]) IsPresent() bool                          { return o.m.ok }
func Optional_isEmpty[T any](o *Optional[T]) bool               { return !o.m.ok }
func Optional_ifPresent[T any](o *Optional[T], f Consumer[T])   { maybeWith(o.m, f) }
func Optional_orElse[T any](o *Optional[T], x T) T              { return maybeOr(o.m, x) }
func Optional_orElseGet[T any](o *Optional[T], f Supplier[T]) T { return maybeOrGet(o.m, f) }
func Optional_orElseThrow[T any](o *Optional[T]) T              { return maybeGet(o.m) }
func Optional_toString[T any](o *Optional[T]) string            { return o.dyn().text() }
func Optional_hashCode[T any](o *Optional[T]) int32             { return o.dyn().hash() }
func Optional_equals[T any](o *Optional[T], x any) bool         { return o.dyn().equals(x) }

type dynOptional maybe[any]

func (o *Optional[T]) dyn() dynamic { return &dynOptional{Obj(o.m.v), o.m.ok} }

func (o *dynOptional) text() string  { return maybeText(maybe[any](*o), "Optional") }
func (o *dynOptional) hash() int32   { return maybeHash(maybe[any](*o)) }
func (o *dynOptional) class() string { return "java.util.Optional" }
func (o *dynOptional) equals(x any) bool {
	p, ok := dynOf(x).(*dynOptional)
	return ok && maybeSame(maybe[any](*o), maybe[any](*p))
}
func Optional_filter[T any](o *Optional[T], p Predicate[T]) *Optional[T] {
	needFunc(p == nil)
	if !o.m.ok || p(o.m.v) {
		return o
	}
	return Optional_empty[T]()
}

func Optional_orElseThrow_Supplier[T any](o *Optional[T], f Supplier[*Throwable]) T {
	return maybeOrThrow(o.m, f)
}

func Optional_map[T, U any](o *Optional[T], f Function[T, U]) *Optional[U] {
	needFunc(f == nil)
	if !o.m.ok {
		return Optional_empty[U]()
	}
	return Optional_ofNullable(f(o.m.v))
}

func Optional_flatMap[T, U any](o *Optional[T], f Function[T, *Optional[U]]) *Optional[U] {
	needFunc(f == nil)
	if !o.m.ok {
		return Optional_empty[U]()
	}
	return NotNull(f(o.m.v))
}

type OptionalDouble struct{ m maybe[float64] }

func OptionalDouble_empty() *OptionalDouble                  { return &OptionalDouble{} }
func OptionalDouble_of(x float64) *OptionalDouble            { return &OptionalDouble{maybe[float64]{x, true}} }
func (o *OptionalDouble) GetAsDouble() float64               { return maybeGet(o.m) }
func (o *OptionalDouble) IsPresent() bool                    { return o.m.ok }
func (o *OptionalDouble) IsEmpty() bool                      { return !o.m.ok }
func (o *OptionalDouble) IfPresent(f DoubleConsumer)         { maybeWith(o.m, f) }
func (o *OptionalDouble) OrElse(x float64) float64           { return maybeOr(o.m, x) }
func (o *OptionalDouble) OrElseGet(f DoubleSupplier) float64 { return maybeOrGet(o.m, f) }
func (o *OptionalDouble) OrElseThrow() float64               { return maybeGet(o.m) }
func (o *OptionalDouble) ToString() string                   { return maybeText(o.m, "OptionalDouble") }
func (o *OptionalDouble) HashCode() int32                    { return maybeHash(o.m) }
func (o *OptionalDouble) Equals(x any) bool {
	p, ok := x.(*OptionalDouble)
	return ok && p != nil && o.m.ok == p.m.ok && (!o.m.ok || Double_compare(o.m.v, p.m.v) == 0)
}
func OptionalDouble_orElseThrow_Supplier(o *OptionalDouble, f Supplier[*Throwable]) float64 {
	return maybeOrThrow(o.m, f)
}

type OptionalInt struct{ m maybe[int32] }

func OptionalInt_empty() *OptionalInt                { return &OptionalInt{} }
func OptionalInt_of(x int32) *OptionalInt            { return &OptionalInt{maybe[int32]{x, true}} }
func (o *OptionalInt) GetAsInt() int32               { return maybeGet(o.m) }
func (o *OptionalInt) IsPresent() bool               { return o.m.ok }
func (o *OptionalInt) IsEmpty() bool                 { return !o.m.ok }
func (o *OptionalInt) IfPresent(f IntConsumer)       { maybeWith(o.m, f) }
func (o *OptionalInt) OrElse(x int32) int32          { return maybeOr(o.m, x) }
func (o *OptionalInt) OrElseGet(f IntSupplier) int32 { return maybeOrGet(o.m, f) }
func (o *OptionalInt) OrElseThrow() int32            { return maybeGet(o.m) }
func (o *OptionalInt) ToString() string              { return maybeText(o.m, "OptionalInt") }
func (o *OptionalInt) HashCode() int32               { return maybeHash(o.m) }
func (o *OptionalInt) Equals(x any) bool {
	p, ok := x.(*OptionalInt)
	return ok && p != nil && o.m == p.m
}
func OptionalInt_orElseThrow_Supplier(o *OptionalInt, f Supplier[*Throwable]) int32 {
	return maybeOrThrow(o.m, f)
}

type OptionalLong struct{ m maybe[int64] }

func OptionalLong_empty() *OptionalLong                { return &OptionalLong{} }
func OptionalLong_of(x int64) *OptionalLong            { return &OptionalLong{maybe[int64]{x, true}} }
func (o *OptionalLong) GetAsLong() int64               { return maybeGet(o.m) }
func (o *OptionalLong) IsPresent() bool                { return o.m.ok }
func (o *OptionalLong) IsEmpty() bool                  { return !o.m.ok }
func (o *OptionalLong) IfPresent(f LongConsumer)       { maybeWith(o.m, f) }
func (o *OptionalLong) OrElse(x int64) int64           { return maybeOr(o.m, x) }
func (o *OptionalLong) OrElseGet(f LongSupplier) int64 { return maybeOrGet(o.m, f) }
func (o *OptionalLong) OrElseThrow() int64             { return maybeGet(o.m) }
func (o *OptionalLong) ToString() string               { return maybeText(o.m, "OptionalLong") }
func (o *OptionalLong) HashCode() int32                { return maybeHash(o.m) }
func (o *OptionalLong) Equals(x any) bool {
	p, ok := x.(*OptionalLong)
	return ok && p != nil && o.m == p.m
}
func OptionalLong_orElseThrow_Supplier(o *OptionalLong, f Supplier[*Throwable]) int64 {
	return maybeOrThrow(o.m, f)
}
