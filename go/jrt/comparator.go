package jrt

type Comparator[T any] func(a, b T) int32

func Comparator_reversed[T any](c Comparator[T]) Comparator[T] {
	needFunc(c == nil)
	return func(a, b T) int32 { return c(b, a) }
}

func Comparator_thenComparing_Comparator[T any](c Comparator[T], d Comparator[T]) Comparator[T] {
	needFunc(d == nil)
	return func(a, b T) int32 {
		if r := c(a, b); r != 0 {
			return r
		}
		return d(a, b)
	}
}

func Comparator_thenComparing[T any](c Comparator[T], d Comparator[T]) Comparator[T] {
	return Comparator_thenComparing_Comparator(c, d)
}

func Comparator_thenComparingDouble[T any](c Comparator[T], f ToDoubleFunction[T]) Comparator[T] {
	return Comparator_thenComparing_Comparator(c, Comparator_comparingDouble(f))
}

func Comparator_thenComparingInt[T any](c Comparator[T], f ToIntFunction[T]) Comparator[T] {
	return Comparator_thenComparing_Comparator(c, Comparator_comparingInt(f))
}

func Comparator_thenComparingLong[T any](c Comparator[T], f ToLongFunction[T]) Comparator[T] {
	return Comparator_thenComparing_Comparator(c, Comparator_comparingLong(f))
}

func Comparator_thenComparing_Function[T, U any](c Comparator[T], f Function[T, U]) Comparator[T] {
	return Comparator_thenComparing_Comparator(c, Comparator_comparing_Function(f))
}

func Comparator_naturalOrder[T any]() Comparator[T] { return cmpFor[T]() }

func Comparator_reverseOrder[T any]() Comparator[T] {
	c := cmpFor[T]()
	return func(a, b T) int32 { return c(b, a) }
}

func Collections_reverseOrder[T any]() Comparator[T] { return Comparator_reverseOrder[T]() }

func Collections_reverseOrder_Comparator[T any](c Comparator[T]) Comparator[T] {
	if c == nil {
		return Comparator_reverseOrder[T]()
	}
	return Comparator_reversed(c)
}

func Comparator_comparing_Function[T, U any](f Function[T, U]) Comparator[T] {
	needFunc(f == nil)
	c := cmpFor[U]()
	return func(a, b T) int32 { return c(f(a), f(b)) }
}

func Comparator_comparing[T, U any](f Function[T, U]) Comparator[T] {
	return Comparator_comparing_Function(f)
}

func Comparator_comparing_Function_Comparator[T, U any](f Function[T, U], c Comparator[U]) Comparator[T] {
	needFunc(f == nil || c == nil)
	return func(a, b T) int32 { return c(f(a), f(b)) }
}

func Comparator_comparingDouble[T any](f ToDoubleFunction[T]) Comparator[T] {
	needFunc(f == nil)
	return func(a, b T) int32 { return Double_compare(f(a), f(b)) }
}

func Comparator_comparingInt[T any](f ToIntFunction[T]) Comparator[T] {
	needFunc(f == nil)
	return func(a, b T) int32 { return cmpOrdered(f(a), f(b)) }
}

func Comparator_comparingLong[T any](f ToLongFunction[T]) Comparator[T] {
	needFunc(f == nil)
	return func(a, b T) int32 { return cmpOrdered(f(a), f(b)) }
}

func Comparator_nullsFirst[T any](c Comparator[T]) Comparator[T] { return nullsAt(c, -1) }
func Comparator_nullsLast[T any](c Comparator[T]) Comparator[T]  { return nullsAt(c, 1) }

func nullsAt[T any](c Comparator[T], side int32) Comparator[T] {
	return func(a, b T) int32 {
		x, y := isNullOf(a), isNullOf(b)
		switch {
		case x && y:
			return 0
		case x:
			return side
		case y:
			return -side
		case c == nil:
			return 0
		}
		return c(a, b)
	}
}

func Map_Entry_comparingByKey[K, V any]() Comparator[*Entry[K, V]] {
	c := cmpFor[K]()
	return func(a, b *Entry[K, V]) int32 { return c(a.key, b.key) }
}

func Map_Entry_comparingByValue[K, V any]() Comparator[*Entry[K, V]] {
	c := cmpFor[V]()
	return func(a, b *Entry[K, V]) int32 { return c(a.val, b.val) }
}
