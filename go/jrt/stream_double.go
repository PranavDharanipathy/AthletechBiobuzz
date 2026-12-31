package jrt

type DoubleStream struct{ s *Stream[float64] }

func (d *DoubleStream) inner() *Stream[float64] {
	if d == nil {
		return nil
	}
	return d.s
}

func (d *DoubleStream) Filter(p DoublePredicate) *DoubleStream {
	return &DoubleStream{Stream_filter(d.s, Predicate[float64](p))}
}

func (d *DoubleStream) Map(f DoubleUnaryOperator) *DoubleStream { return &DoubleStream{mapped(d.s, f)} }

func DoubleStream_mapToObj[U any](d *DoubleStream, f DoubleFunction[U]) *Stream[U] {
	return mapped(d.s, f)
}

func (d *DoubleStream) MapToInt(f DoubleToIntFunction) *IntStream { return &IntStream{mapped(d.s, f)} }
func (d *DoubleStream) MapToLong(f DoubleToLongFunction) *LongStream {
	return &LongStream{mapped(d.s, f)}
}

func (d *DoubleStream) FlatMap(f DoubleFunction[*DoubleStream]) *DoubleStream {
	needFunc(f == nil)
	return &DoubleStream{flat(d.s, func(x float64) *Stream[float64] { return f(x).inner() })}
}

func (d *DoubleStream) Boxed() *Stream[Double] { return mapped(d.s, BoxOf[float64]) }

func (d *DoubleStream) Distinct() *DoubleStream {
	return &DoubleStream{mapped(Stream_distinct(d.Boxed()), Double.Unbox)}
}

func (d *DoubleStream) Sorted() *DoubleStream { return &DoubleStream{barrier(d.s, sortDoubles)} }

func (d *DoubleStream) Peek(f DoubleConsumer) *DoubleStream {
	return &DoubleStream{Stream_peek(d.s, Consumer[float64](f))}
}

func (d *DoubleStream) Limit(n int64) *DoubleStream { return &DoubleStream{Stream_limit(d.s, n)} }
func (d *DoubleStream) Skip(n int64) *DoubleStream  { return &DoubleStream{Stream_skip(d.s, n)} }
func (d *DoubleStream) Parallel() *DoubleStream     { Stream_parallel(d.s); return d }
func (d *DoubleStream) Sequential() *DoubleStream   { Stream_sequential(d.s); return d }
func (d *DoubleStream) IsParallel() bool            { return Stream_isParallel(d.s) }
func (d *DoubleStream) Close()                      { Stream_close(d.s) }

func (d *DoubleStream) ForEach(f DoubleConsumer) { Stream_forEach(d.s, Consumer[float64](f)) }
func (d *DoubleStream) ForEachOrdered(f DoubleConsumer) {
	Stream_forEachOrdered(d.s, Consumer[float64](f))
}

func (d *DoubleStream) ToArray() []float64 { return notNil(gathered(d.s)) }

func notNil[T any](a []T) []T {
	if a == nil {
		return []T{}
	}
	return a
}

func (d *DoubleStream) Reduce_double_DoubleBinaryOperator(id float64, f DoubleBinaryOperator) float64 {
	return Stream_reduce(d.s, id, BinaryOperator[float64](f))
}

func (d *DoubleStream) Reduce_DoubleBinaryOperator(f DoubleBinaryOperator) *OptionalDouble {
	needFunc(f == nil)
	return &OptionalDouble{reduced(d.s, f)}
}

func DoubleStream_collect[R any](d *DoubleStream, mk Supplier[R], add ObjDoubleConsumer[R], join BiConsumer[R, R]) R {
	return collectBy(d.s, mk, add, join)
}

// Collectors.sumWithCompensation (Kahan) as the JDK has it: hi, the negated low bits, the plain sum for infinities
type kahan struct {
	hi, lo, simple float64
	n              int64
}

func newKahan() *kahan { return &kahan{} }

func (k *kahan) comp(x float64) {
	t := x - k.lo
	v := k.hi + t
	k.lo = (v - k.hi) - t
	k.hi = v
}

func (k *kahan) add(x float64) {
	k.n++
	k.comp(x)
	k.simple += x
}

func (k *kahan) join(o *kahan) {
	k.n += o.n
	k.comp(o.hi)
	k.comp(-o.lo)
	k.simple += o.simple
}

func (k *kahan) sum() float64 {
	t := k.hi - k.lo
	if t != t && k.simple == k.simple && k.simple-k.simple != 0 {
		return k.simple
	}
	return t
}

func (k *kahan) average() float64 { return k.sum() / float64(k.n) }

func (d *DoubleStream) kahan() *kahan { return collectBy(d.s, newKahan, (*kahan).add, (*kahan).join) }

func (d *DoubleStream) Sum() float64 { return d.kahan().sum() }

func (d *DoubleStream) Average() *OptionalDouble {
	k := d.kahan()
	if k.n == 0 {
		return OptionalDouble_empty()
	}
	return OptionalDouble_of(k.average())
}

func (d *DoubleStream) Min() *OptionalDouble {
	return &OptionalDouble{reduced(d.s, Math_min_double_double)}
}
func (d *DoubleStream) Max() *OptionalDouble {
	return &OptionalDouble{reduced(d.s, Math_max_double_double)}
}
func (d *DoubleStream) Count() int64               { return Stream_count(d.s) }
func (d *DoubleStream) FindFirst() *OptionalDouble { return &OptionalDouble{firstOf(d.s)} }
func (d *DoubleStream) FindAny() *OptionalDouble   { return d.FindFirst() }

func (d *DoubleStream) AnyMatch(p DoublePredicate) bool {
	return Stream_anyMatch(d.s, Predicate[float64](p))
}
func (d *DoubleStream) AllMatch(p DoublePredicate) bool {
	return Stream_allMatch(d.s, Predicate[float64](p))
}
func (d *DoubleStream) NoneMatch(p DoublePredicate) bool {
	return Stream_noneMatch(d.s, Predicate[float64](p))
}
func (d *DoubleStream) Iterator() Iterator[Double] { return Stream_iterator(d.Boxed()) }

func (d *DoubleStream) SummaryStatistics() *DoubleSummaryStatistics {
	return collectBy(d.s, NewDoubleSummaryStatistics, (*DoubleSummaryStatistics).Accept, (*DoubleSummaryStatistics).Combine)
}

func DoubleStream_of_doubleArray(a ...float64) *DoubleStream { return Arrays_stream_doubleArray(a) }
func DoubleStream_of_double(x float64) *DoubleStream         { return &DoubleStream{sliceStream([]float64{x})} }
func DoubleStream_empty() *DoubleStream                      { return &DoubleStream{sliceStream[float64](nil)} }
func DoubleStream_concat(a, b *DoubleStream) *DoubleStream {
	return &DoubleStream{Stream_concat(a.s, b.s)}
}

func DoubleStream_generate(f DoubleSupplier) *DoubleStream {
	needFunc(f == nil)
	return &DoubleStream{generate(f)}
}

func DoubleStream_iterate_double_DoubleUnaryOperator(seed float64, f DoubleUnaryOperator) *DoubleStream {
	needFunc(f == nil)
	return &DoubleStream{iterate(seed, f)}
}
