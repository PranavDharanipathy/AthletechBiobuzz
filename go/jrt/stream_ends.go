package jrt

// the operations that run a stream

func Stream_forEach[T any](s *Stream[T], f Consumer[T]) {
	needFunc(f == nil)
	used(s)
	if s.st.par {
		forEachParallel(s, f)
		return
	}
	s.run(false, func(x T) bool { f(x); return true })
}

func Stream_forEachOrdered[T any](s *Stream[T], f Consumer[T]) {
	needFunc(f == nil)
	used(s)
	if s.st.par {
		for _, x := range gather(s, false) {
			f(x)
		}
		return
	}
	s.run(false, func(x T) bool { f(x); return true })
}

func gathered[T any](s *Stream[T]) []T { return gather(used(s), false) }

func Stream_toArray_[T any](s *Stream[T]) []any {
	a := gathered(s)
	out := make([]any, len(a))
	for i, x := range a {
		out[i] = Obj(x)
	}
	return out
}

func Stream_toArray_IntFunction[A, T any](s *Stream[T], f IntFunction[[]A]) []A {
	needFunc(f == nil)
	a := gathered(s)
	out := f(int32(len(a)))
	conv := castFor[T, A]()
	for i, x := range a {
		out[i] = conv(x)
	}
	return out
}

func Stream_count[T any](s *Stream[T]) int64 {
	used(s)
	if s.size != nil {
		return int64(s.size())
	}
	return fold(s, func() int64 { return 0 }, func(n int64, _ T) int64 { return n + 1 }, func(a, b int64) int64 { return a + b })
}

func Stream_reduce[T any](s *Stream[T], id T, f BinaryOperator[T]) T {
	needFunc(f == nil)
	return fold(used(s), func() T { return id }, f, f)
}

func Stream_reduce_Object_BiFunction_BinaryOperator[T, U any](s *Stream[T], id U, f BiFunction[U, T, U], join BinaryOperator[U]) U {
	needFunc(f == nil || join == nil)
	return fold(used(s), func() U { return id }, f, join)
}

type maybe[T any] struct {
	v  T
	ok bool
}

func reduced[T any](s *Stream[T], f func(a, b T) T) maybe[T] {
	return fold(used(s), func() maybe[T] { return maybe[T]{} }, func(m maybe[T], x T) maybe[T] {
		if m.ok {
			x = f(m.v, x)
		}
		return maybe[T]{x, true}
	}, func(a, b maybe[T]) maybe[T] {
		switch {
		case !a.ok:
			return b
		case !b.ok:
			return a
		}
		return maybe[T]{f(a.v, b.v), true}
	})
}

func Stream_reduce_BinaryOperator[T any](s *Stream[T], f BinaryOperator[T]) *Optional[T] {
	needFunc(f == nil)
	return optionalFrom(reduced(s, f))
}

func Stream_min[T any](s *Stream[T], c Comparator[T]) *Optional[T] {
	return Stream_reduce_BinaryOperator(s, BinaryOperator_minBy(c))
}

func Stream_max[T any](s *Stream[T], c Comparator[T]) *Optional[T] {
	return Stream_reduce_BinaryOperator(s, BinaryOperator_maxBy(c))
}

func firstOf[T any](s *Stream[T]) (m maybe[T]) {
	used(s).run(true, func(x T) bool { m = maybe[T]{x, true}; return false })
	return m
}

func Stream_findFirst[T any](s *Stream[T]) *Optional[T] { return optionalFrom(firstOf(s)) }
func Stream_findAny[T any](s *Stream[T]) *Optional[T]   { return Stream_findFirst(s) }

func finds[T any](s *Stream[T], p func(T) bool) bool {
	hit := false
	used(s).run(true, func(x T) bool { hit = p(x); return !hit })
	return hit
}

func Stream_anyMatch[T any](s *Stream[T], p Predicate[T]) bool {
	needFunc(p == nil)
	return finds(s, p)
}

func Stream_allMatch[T any](s *Stream[T], p Predicate[T]) bool {
	needFunc(p == nil)
	return !finds(s, func(x T) bool { return !p(x) })
}

func Stream_noneMatch[T any](s *Stream[T], p Predicate[T]) bool {
	needFunc(p == nil)
	return !finds(s, p)
}

func Stream_iterator[T any](s *Stream[T]) Iterator[T] {
	used(s)
	return newSeqIterator(func(yield func(T) bool) { s.run(true, yield) })
}

func collectBy[T, R any](s *Stream[T], mk func() R, add func(R, T), join func(a, b R)) R {
	needFunc(mk == nil || add == nil || join == nil)
	return fold(used(s), mk, func(a R, x T) R { add(a, x); return a }, func(a, b R) R { join(a, b); return a })
}

func Stream_collect_Supplier_BiConsumer_BiConsumer[T, R any](s *Stream[T], mk Supplier[R], add BiConsumer[R, T], join BiConsumer[R, R]) R {
	return collectBy(s, mk, add, join)
}

func Stream_collect[T, R any](s *Stream[T], c *Collector[T, R]) R {
	NotNull(c)
	if c.whole != nil {
		return c.whole(gathered(s))
	}
	return fold(used(s), c.start, func(r *collecting[T, R], x T) *collecting[T, R] { r.add(x); return r }, func(a, b *collecting[T, R]) *collecting[T, R] {
		a.merge(b.state())
		return a
	}).end()
}
