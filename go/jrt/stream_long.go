package jrt

import "slices"

type LongStream struct{ s *Stream[int64] }

func longSpan(from, to int64) int {
	if from >= to {
		return 0
	}
	return int(to - from)
}

func LongStream_range(from, to int64) *LongStream {
	return &LongStream{rangeStream(from, longSpan(from, to))}
}

func LongStream_rangeClosed(from, to int64) *LongStream {
	if from > to {
		return LongStream_empty()
	}
	return &LongStream{rangeStream(from, longSpan(from, to)+1)}
}

func (d *LongStream) Filter(p LongPredicate) *LongStream {
	return &LongStream{Stream_filter(d.s, Predicate[int64](p))}
}

func (d *LongStream) Map(f LongUnaryOperator) *LongStream { return &LongStream{mapped(d.s, f)} }

func LongStream_mapToObj[U any](d *LongStream, f LongFunction[U]) *Stream[U] { return mapped(d.s, f) }

func (d *LongStream) MapToDouble(f LongToDoubleFunction) *DoubleStream {
	return &DoubleStream{mapped(d.s, f)}
}

func (d *LongStream) MapToInt(f LongToIntFunction) *IntStream { return &IntStream{mapped(d.s, f)} }

func (d *LongStream) AsDoubleStream() *DoubleStream {
	return d.MapToDouble(func(x int64) float64 { return float64(x) })
}

func (d *LongStream) Boxed() *Stream[Long] { return mapped(d.s, BoxOf[int64]) }
func (d *LongStream) Distinct() *LongStream {
	return &LongStream{mapped(Stream_distinct(d.Boxed()), Long.Unbox)}
}
func (d *LongStream) Sorted() *LongStream { return &LongStream{barrier(d.s, slices.Sort[[]int64])} }
func (d *LongStream) Peek(f LongConsumer) *LongStream {
	return &LongStream{Stream_peek(d.s, Consumer[int64](f))}
}
func (d *LongStream) Limit(n int64) *LongStream { return &LongStream{Stream_limit(d.s, n)} }
func (d *LongStream) Skip(n int64) *LongStream  { return &LongStream{Stream_skip(d.s, n)} }
func (d *LongStream) Parallel() *LongStream     { Stream_parallel(d.s); return d }
func (d *LongStream) Sequential() *LongStream   { Stream_sequential(d.s); return d }
func (d *LongStream) IsParallel() bool          { return Stream_isParallel(d.s) }
func (d *LongStream) Close()                    { Stream_close(d.s) }

func (d *LongStream) ForEach(f LongConsumer)        { Stream_forEach(d.s, Consumer[int64](f)) }
func (d *LongStream) ForEachOrdered(f LongConsumer) { Stream_forEachOrdered(d.s, Consumer[int64](f)) }

func (d *LongStream) ToArray() []int64 { return notNil(gathered(d.s)) }

func (d *LongStream) Reduce_long_LongBinaryOperator(id int64, f LongBinaryOperator) int64 {
	return Stream_reduce(d.s, id, BinaryOperator[int64](f))
}

func (d *LongStream) Reduce_LongBinaryOperator(f LongBinaryOperator) *OptionalLong {
	needFunc(f == nil)
	return &OptionalLong{reduced(d.s, f)}
}

func LongStream_collect[R any](d *LongStream, mk Supplier[R], add ObjLongConsumer[R], join BiConsumer[R, R]) R {
	return collectBy(d.s, mk, add, join)
}

func (d *LongStream) Sum() int64 {
	return Stream_reduce(d.s, 0, func(a, b int64) int64 { return a + b })
}
func (d *LongStream) Average() *OptionalDouble { return d.SummaryStatistics().average() }
func (d *LongStream) Min() *OptionalLong {
	return &OptionalLong{reduced(d.s, Math_min_long_long)}
}
func (d *LongStream) Max() *OptionalLong {
	return &OptionalLong{reduced(d.s, Math_max_long_long)}
}
func (d *LongStream) Count() int64             { return Stream_count(d.s) }
func (d *LongStream) FindFirst() *OptionalLong { return &OptionalLong{firstOf(d.s)} }
func (d *LongStream) FindAny() *OptionalLong   { return d.FindFirst() }

func (d *LongStream) AnyMatch(p LongPredicate) bool { return Stream_anyMatch(d.s, Predicate[int64](p)) }
func (d *LongStream) AllMatch(p LongPredicate) bool { return Stream_allMatch(d.s, Predicate[int64](p)) }
func (d *LongStream) NoneMatch(p LongPredicate) bool {
	return Stream_noneMatch(d.s, Predicate[int64](p))
}
func (d *LongStream) Iterator() Iterator[Long] { return Stream_iterator(d.Boxed()) }

func (d *LongStream) SummaryStatistics() *LongSummaryStatistics {
	return collectBy(d.s, NewLongSummaryStatistics, (*LongSummaryStatistics).Accept, (*LongSummaryStatistics).Combine)
}

func LongStream_of_longArray(a ...int64) *LongStream { return Arrays_stream_longArray(a) }
func LongStream_of_long(x int64) *LongStream         { return &LongStream{sliceStream([]int64{x})} }
func LongStream_empty() *LongStream                  { return &LongStream{sliceStream[int64](nil)} }
func LongStream_concat(a, b *LongStream) *LongStream { return &LongStream{Stream_concat(a.s, b.s)} }

func LongStream_generate(f LongSupplier) *LongStream {
	needFunc(f == nil)
	return &LongStream{generate(f)}
}

func LongStream_iterate_long_LongUnaryOperator(seed int64, f LongUnaryOperator) *LongStream {
	needFunc(f == nil)
	return &LongStream{iterate(seed, f)}
}
