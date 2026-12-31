package jrt

type (
	Function[T, R any]           func(T) R
	BiFunction[T, U, R any]      func(T, U) R
	UnaryOperator[T any]         func(T) T
	BinaryOperator[T any]        func(T, T) T
	Supplier[T any]              func() T
	Consumer[T any]              func(T)
	BiConsumer[T, U any]         func(T, U)
	Predicate[T any]             func(T) bool
	BiPredicate[T, U any]        func(T, U) bool
	Runnable                     func()
	Callable[T any]              func() T
	BooleanSupplier              func() bool
	DoubleSupplier               func() float64
	IntSupplier                  func() int32
	LongSupplier                 func() int64
	DoubleConsumer               func(float64)
	IntConsumer                  func(int32)
	LongConsumer                 func(int64)
	DoublePredicate              func(float64) bool
	IntPredicate                 func(int32) bool
	LongPredicate                func(int64) bool
	DoubleFunction[R any]        func(float64) R
	IntFunction[R any]           func(int32) R
	LongFunction[R any]          func(int64) R
	ToDoubleFunction[T any]      func(T) float64
	ToIntFunction[T any]         func(T) int32
	ToLongFunction[T any]        func(T) int64
	ToDoubleBiFunction[T, U any] func(T, U) float64
	ToIntBiFunction[T, U any]    func(T, U) int32
	ToLongBiFunction[T, U any]   func(T, U) int64
	DoubleUnaryOperator          func(float64) float64
	IntUnaryOperator             func(int32) int32
	LongUnaryOperator            func(int64) int64
	DoubleBinaryOperator         func(float64, float64) float64
	IntBinaryOperator            func(int32, int32) int32
	LongBinaryOperator           func(int64, int64) int64
	DoubleToIntFunction          func(float64) int32
	DoubleToLongFunction         func(float64) int64
	IntToDoubleFunction          func(int32) float64
	IntToLongFunction            func(int32) int64
	LongToDoubleFunction         func(int64) float64
	LongToIntFunction            func(int64) int32
	ObjDoubleConsumer[T any]     func(T, float64)
	ObjIntConsumer[T any]        func(T, int32)
	ObjLongConsumer[T any]       func(T, int64)
)

func (f Runnable) Run() { f() }

func (f BooleanSupplier) GetAsBoolean() bool  { return f() }
func (f DoubleSupplier) GetAsDouble() float64 { return f() }
func (f IntSupplier) GetAsInt() int32         { return f() }
func (f LongSupplier) GetAsLong() int64       { return f() }
func (f DoubleConsumer) Accept(x float64)     { f(x) }
func (f IntConsumer) Accept(x int32)          { f(x) }
func (f LongConsumer) Accept(x int64)         { f(x) }
func (f DoublePredicate) Test(x float64) bool { return f(x) }
func (f IntPredicate) Test(x int32) bool      { return f(x) }
func (f LongPredicate) Test(x int64) bool     { return f(x) }

func (f DoubleUnaryOperator) ApplyAsDouble(x float64) float64     { return f(x) }
func (f IntUnaryOperator) ApplyAsInt(x int32) int32               { return f(x) }
func (f LongUnaryOperator) ApplyAsLong(x int64) int64             { return f(x) }
func (f DoubleBinaryOperator) ApplyAsDouble(x, y float64) float64 { return f(x, y) }
func (f IntBinaryOperator) ApplyAsInt(x, y int32) int32           { return f(x, y) }
func (f LongBinaryOperator) ApplyAsLong(x, y int64) int64         { return f(x, y) }
func (f DoubleToIntFunction) ApplyAsInt(x float64) int32          { return f(x) }
func (f DoubleToLongFunction) ApplyAsLong(x float64) int64        { return f(x) }
func (f IntToDoubleFunction) ApplyAsDouble(x int32) float64       { return f(x) }
func (f IntToLongFunction) ApplyAsLong(x int32) int64             { return f(x) }
func (f LongToDoubleFunction) ApplyAsDouble(x int64) float64      { return f(x) }
func (f LongToIntFunction) ApplyAsInt(x int64) int32              { return f(x) }

func Consumer_andThen[T any](f Consumer[T], g Consumer[T]) Consumer[T] {
	needFunc(g == nil)
	return func(x T) { f(x); g(x) }
}

func (f DoubleConsumer) AndThen(g DoubleConsumer) DoubleConsumer {
	needFunc(g == nil)
	return func(x float64) { f(x); g(x) }
}

func (f IntConsumer) AndThen(g IntConsumer) IntConsumer {
	needFunc(g == nil)
	return func(x int32) { f(x); g(x) }
}

func BiConsumer_andThen[T, U any](f BiConsumer[T, U], g BiConsumer[T, U]) BiConsumer[T, U] {
	needFunc(g == nil)
	return func(x T, y U) { f(x, y); g(x, y) }
}

func Predicate_negate[T any](f Predicate[T]) Predicate[T] { return func(x T) bool { return !f(x) } }

func Predicate_and[T any](f Predicate[T], g Predicate[T]) Predicate[T] {
	needFunc(g == nil)
	return func(x T) bool { return f(x) && g(x) }
}

func Predicate_or[T any](f Predicate[T], g Predicate[T]) Predicate[T] {
	needFunc(g == nil)
	return func(x T) bool { return f(x) || g(x) }
}

func (f DoublePredicate) Negate() DoublePredicate { return func(x float64) bool { return !f(x) } }

func (f DoublePredicate) And(g DoublePredicate) DoublePredicate {
	needFunc(g == nil)
	return func(x float64) bool { return f(x) && g(x) }
}

func (f DoublePredicate) Or(g DoublePredicate) DoublePredicate {
	needFunc(g == nil)
	return func(x float64) bool { return f(x) || g(x) }
}

func (f IntPredicate) Negate() IntPredicate { return func(x int32) bool { return !f(x) } }

func (f IntPredicate) And(g IntPredicate) IntPredicate {
	needFunc(g == nil)
	return func(x int32) bool { return f(x) && g(x) }
}

func (f IntPredicate) Or(g IntPredicate) IntPredicate {
	needFunc(g == nil)
	return func(x int32) bool { return f(x) || g(x) }
}

func (f DoubleUnaryOperator) AndThen(g DoubleUnaryOperator) DoubleUnaryOperator {
	needFunc(g == nil)
	return func(x float64) float64 { return g(f(x)) }
}

func (f DoubleUnaryOperator) Compose(g DoubleUnaryOperator) DoubleUnaryOperator {
	needFunc(g == nil)
	return func(x float64) float64 { return f(g(x)) }
}

func DoubleUnaryOperator_identity() DoubleUnaryOperator { return func(x float64) float64 { return x } }
func IntUnaryOperator_identity() IntUnaryOperator       { return func(x int32) int32 { return x } }
func Function_identity[T any]() Function[T, T]          { return func(x T) T { return x } }
func UnaryOperator_identity[T any]() UnaryOperator[T]   { return func(x T) T { return x } }

func Function_andThen[T, R, V any](f Function[T, R], g Function[R, V]) Function[T, V] {
	needFunc(g == nil)
	return func(x T) V { return g(f(x)) }
}

func Function_compose[V, T, R any](f Function[T, R], g Function[V, T]) Function[V, R] {
	needFunc(g == nil)
	return func(x V) R { return f(g(x)) }
}

func BiFunction_andThen[T, U, R, V any](f BiFunction[T, U, R], g Function[R, V]) BiFunction[T, U, V] {
	needFunc(g == nil)
	return func(x T, y U) V { return g(f(x, y)) }
}

func BinaryOperator_minBy[T any](c Comparator[T]) BinaryOperator[T] {
	needFunc(c == nil)
	return func(a, b T) T {
		if c(a, b) <= 0 {
			return a
		}
		return b
	}
}

func BinaryOperator_maxBy[T any](c Comparator[T]) BinaryOperator[T] {
	needFunc(c == nil)
	return func(a, b T) T {
		if c(a, b) >= 0 {
			return a
		}
		return b
	}
}

func needFunc(missing bool) {
	if missing {
		throwNull()
	}
}
