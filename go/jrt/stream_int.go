package jrt

import "slices"

type IntStream struct{ s *Stream[int32] }

func (d *IntStream) inner() *Stream[int32] {
	if d == nil {
		return nil
	}
	return d.s
}

func rangeStream[T int32 | int64](from T, n int) *Stream[T] {
	n = max(n, 0)
	part := func(lo, hi int, yield func(T) bool) {
		for i := lo; i < hi; i++ {
			if !yield(from + T(i)) {
				return
			}
		}
	}
	return newStream(func(_ bool, yield func(T) bool) { part(0, n, yield) }, func() (int, partRunner[T]) { return n, part }, func() int { return n })
}

func IntStream_range(from, to int32) *IntStream {
	return &IntStream{rangeStream(from, int(to)-int(from))}
}

func IntStream_rangeClosed(from, to int32) *IntStream {
	return &IntStream{rangeStream(from, int(to)-int(from)+1)}
}

func (d *IntStream) Filter(p IntPredicate) *IntStream {
	return &IntStream{Stream_filter(d.s, Predicate[int32](p))}
}
func (d *IntStream) Map(f IntUnaryOperator) *IntStream { return &IntStream{mapped(d.s, f)} }

func IntStream_mapToObj[U any](d *IntStream, f IntFunction[U]) *Stream[U] { return mapped(d.s, f) }

func (d *IntStream) MapToDouble(f IntToDoubleFunction) *DoubleStream {
	return &DoubleStream{mapped(d.s, f)}
}
func (d *IntStream) MapToLong(f IntToLongFunction) *LongStream { return &LongStream{mapped(d.s, f)} }

func (d *IntStream) AsDoubleStream() *DoubleStream {
	return d.MapToDouble(func(x int32) float64 { return float64(x) })
}

func (d *IntStream) AsLongStream() *LongStream {
	return d.MapToLong(func(x int32) int64 { return int64(x) })
}

func (d *IntStream) FlatMap(f IntFunction[*IntStream]) *IntStream {
	needFunc(f == nil)
	return &IntStream{flat(d.s, func(x int32) *Stream[int32] { return f(x).inner() })}
}

func (d *IntStream) Boxed() *Stream[Integer] { return mapped(d.s, BoxOf[int32]) }
func (d *IntStream) Distinct() *IntStream {
	return &IntStream{mapped(Stream_distinct(d.Boxed()), Integer.Unbox)}
}
func (d *IntStream) Sorted() *IntStream { return &IntStream{barrier(d.s, slices.Sort[[]int32])} }
func (d *IntStream) Peek(f IntConsumer) *IntStream {
	return &IntStream{Stream_peek(d.s, Consumer[int32](f))}
}
func (d *IntStream) Limit(n int64) *IntStream { return &IntStream{Stream_limit(d.s, n)} }
func (d *IntStream) Skip(n int64) *IntStream  { return &IntStream{Stream_skip(d.s, n)} }
func (d *IntStream) Parallel() *IntStream     { Stream_parallel(d.s); return d }
func (d *IntStream) Sequential() *IntStream   { Stream_sequential(d.s); return d }
func (d *IntStream) IsParallel() bool         { return Stream_isParallel(d.s) }
func (d *IntStream) Close()                   { Stream_close(d.s) }

func (d *IntStream) ForEach(f IntConsumer)        { Stream_forEach(d.s, Consumer[int32](f)) }
func (d *IntStream) ForEachOrdered(f IntConsumer) { Stream_forEachOrdered(d.s, Consumer[int32](f)) }

func (d *IntStream) ToArray() []int32 { return notNil(gathered(d.s)) }

func (d *IntStream) Reduce_int_IntBinaryOperator(id int32, f IntBinaryOperator) int32 {
	return Stream_reduce(d.s, id, BinaryOperator[int32](f))
}

func (d *IntStream) Reduce_IntBinaryOperator(f IntBinaryOperator) *OptionalInt {
	needFunc(f == nil)
	return &OptionalInt{reduced(d.s, f)}
}

func IntStream_collect[R any](d *IntStream, mk Supplier[R], add ObjIntConsumer[R], join BiConsumer[R, R]) R {
	return collectBy(d.s, mk, add, join)
}

func (d *IntStream) Sum() int32 {
	return Stream_reduce(d.s, 0, func(a, b int32) int32 { return a + b })
}
func (d *IntStream) Average() *OptionalDouble { return d.SummaryStatistics().average() }
func (d *IntStream) Min() *OptionalInt        { return &OptionalInt{reduced(d.s, Math_min_int_int)} }
func (d *IntStream) Max() *OptionalInt        { return &OptionalInt{reduced(d.s, Math_max_int_int)} }
func (d *IntStream) Count() int64             { return Stream_count(d.s) }
func (d *IntStream) FindFirst() *OptionalInt  { return &OptionalInt{firstOf(d.s)} }
func (d *IntStream) FindAny() *OptionalInt    { return d.FindFirst() }

func (d *IntStream) AnyMatch(p IntPredicate) bool  { return Stream_anyMatch(d.s, Predicate[int32](p)) }
func (d *IntStream) AllMatch(p IntPredicate) bool  { return Stream_allMatch(d.s, Predicate[int32](p)) }
func (d *IntStream) NoneMatch(p IntPredicate) bool { return Stream_noneMatch(d.s, Predicate[int32](p)) }
func (d *IntStream) Iterator() Iterator[Integer]   { return Stream_iterator(d.Boxed()) }

func (d *IntStream) SummaryStatistics() *IntSummaryStatistics {
	return collectBy(d.s, NewIntSummaryStatistics, (*IntSummaryStatistics).Accept, (*IntSummaryStatistics).Combine)
}

func IntStream_of_intArray(a ...int32) *IntStream { return Arrays_stream_intArray(a) }
func IntStream_of_int(x int32) *IntStream         { return &IntStream{sliceStream([]int32{x})} }
func IntStream_empty() *IntStream                 { return &IntStream{sliceStream[int32](nil)} }
func IntStream_concat(a, b *IntStream) *IntStream { return &IntStream{Stream_concat(a.s, b.s)} }

func IntStream_generate(f IntSupplier) *IntStream {
	needFunc(f == nil)
	return &IntStream{generate(f)}
}

func IntStream_iterate_int_IntUnaryOperator(seed int32, f IntUnaryOperator) *IntStream {
	needFunc(f == nil)
	return &IntStream{iterate(seed, f)}
}

func String_chars(s string) *IntStream {
	nn(s)
	return IntStream_range(0, String_length(s)).Map(func(i int32) int32 { return int32(String_charAt(s, i)) })
}
