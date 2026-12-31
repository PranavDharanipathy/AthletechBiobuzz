package jrt

import "iter"

// java.util.stream: push, lazy, the source is read when the last operation runs. short = the pipeline can stop early (then Java steps element by element)
type Stream[T any] struct {
	run  runner[T]
	open func() (int, partRunner[T]) // the source and the stateless steps on any part of it, nil: only as a whole
	size func() int                  // exact without running, or nil
	st   *streamState
	used bool
}

type (
	runner[T any]     func(short bool, yield func(T) bool)
	partRunner[T any] func(lo, hi int, yield func(T) bool)
)

type streamState struct {
	par    bool
	closed bool
	close  []func()
}

func newStream[T any](run runner[T], open func() (int, partRunner[T]), size func() int) *Stream[T] {
	return &Stream[T]{run: run, open: open, size: size, st: &streamState{}}
}

func slicePart[T any](a []T) partRunner[T] {
	return func(lo, hi int, yield func(T) bool) {
		for _, x := range a[lo:hi] {
			if !yield(x) {
				return
			}
		}
	}
}

func sliceStream[T any](a []T) *Stream[T] {
	part := slicePart(a)
	return newStream(func(_ bool, yield func(T) bool) { part(0, len(a), yield) }, func() (int, partRunner[T]) { return len(a), part }, func() int { return len(a) })
}

func listStream[T any](l *List[T]) *Stream[T] {
	run := func(short bool, yield func(T) bool) {
		mod := l.mod
		for _, x := range l.a {
			ok := yield(x)
			if short && l.mod != mod {
				throwCME()
			}
			if !ok {
				return
			}
		}
		if l.mod != mod {
			throwCME()
		}
	}
	return newStream(run, func() (int, partRunner[T]) { return len(l.a), slicePart(l.a) }, func() int { return len(l.a) })
}

func seqStream[T any](s iter.Seq[T], size func() int32) *Stream[T] {
	return newStream(func(_ bool, yield func(T) bool) { s(yield) }, nil, func() int { return int(size()) })
}

func used[T any](s *Stream[T]) *Stream[T] {
	if s.used {
		ThrowNew(IllegalStateException_class, "stream has already been operated upon or closed")
	}
	s.used = true
	return s
}

// one step that needs no memory between elements
func pipe[T, R any](s *Stream[T], sized bool, op func(short bool, down func(R) bool) func(T) bool) *Stream[R] {
	used(s)
	r := &Stream[R]{st: s.st, run: func(short bool, yield func(R) bool) { s.run(short, op(short, yield)) }}
	if s.open != nil {
		r.open = func() (int, partRunner[R]) {
			n, part := s.open()
			return n, func(lo, hi int, yield func(R) bool) { part(lo, hi, op(false, yield)) }
		}
	}
	if sized {
		r.size = s.size
	}
	return r
}

// a step that needs all elements first
func barrier[T any](s *Stream[T], op func(a []T)) *Stream[T] {
	used(s)
	all := func(short bool) []T {
		a := gather(s, short)
		op(a)
		return a
	}
	return &Stream[T]{st: s.st, size: s.size, run: func(short bool, yield func(T) bool) {
		a := all(short)
		slicePart(a)(0, len(a), yield)
	}, open: func() (int, partRunner[T]) {
		a := all(false)
		return len(a), slicePart(a)
	}}
}

// steps with memory go in order, a parallel stream splits again after them
func inOrder[T any](s *Stream[T], size func() int, run runner[T]) *Stream[T] {
	used(s)
	return &Stream[T]{st: s.st, size: size, run: run, open: func() (int, partRunner[T]) {
		var a []T
		run(true, func(x T) bool { a = append(a, x); return true })
		return len(a), slicePart(a)
	}}
}

func gather[T any](s *Stream[T], short bool) []T {
	var a []T
	if s.st.par {
		n, part := parts(s)
		l := leaves(n)
		out := make([][]T, len(l))
		inParallel(len(l), func(i int) {
			var a []T
			part(l[i].lo, l[i].hi, func(x T) bool { a = append(a, x); return true })
			out[i] = a
		})
		for _, p := range out {
			a = append(a, p...)
		}
		return a
	}
	if s.size != nil {
		a = make([]T, 0, s.size())
	}
	s.run(short, func(x T) bool { a = append(a, x); return true })
	return a
}

func Stream_filter[T any](s *Stream[T], p Predicate[T]) *Stream[T] {
	needFunc(p == nil)
	return pipe(s, false, func(_ bool, down func(T) bool) func(T) bool {
		return func(x T) bool { return !p(x) || down(x) }
	})
}

func mapped[T, R any](s *Stream[T], f func(T) R) *Stream[R] {
	needFunc(f == nil)
	return pipe(s, true, func(_ bool, down func(R) bool) func(T) bool {
		return func(x T) bool { return down(f(x)) }
	})
}

func Stream_map[T, R any](s *Stream[T], f Function[T, R]) *Stream[R] { return mapped(s, f) }

func Stream_mapToDouble[T any](s *Stream[T], f ToDoubleFunction[T]) *DoubleStream {
	return &DoubleStream{mapped(s, f)}
}
func Stream_mapToInt[T any](s *Stream[T], f ToIntFunction[T]) *IntStream {
	return &IntStream{mapped(s, f)}
}
func Stream_mapToLong[T any](s *Stream[T], f ToLongFunction[T]) *LongStream {
	return &LongStream{mapped(s, f)}
}

// sub gives the inner stream, nil = nothing
func flat[T, R any](s *Stream[T], sub func(T) *Stream[R]) *Stream[R] {
	return pipe(s, false, func(short bool, down func(R) bool) func(T) bool {
		return func(x T) bool {
			in := sub(x)
			if in == nil {
				return true
			}
			ok := true
			used(in).st.par = false
			in.run(short, func(y R) bool { ok = down(y); return ok })
			Stream_close(in)
			return ok
		}
	})
}

func Stream_flatMap[T, R any](s *Stream[T], f Function[T, *Stream[R]]) *Stream[R] {
	needFunc(f == nil)
	return flat(s, f)
}

func Stream_flatMapToDouble[T any](s *Stream[T], f Function[T, *DoubleStream]) *DoubleStream {
	needFunc(f == nil)
	return &DoubleStream{flat(s, func(x T) *Stream[float64] { return f(x).inner() })}
}

func Stream_flatMapToInt[T any](s *Stream[T], f Function[T, *IntStream]) *IntStream {
	needFunc(f == nil)
	return &IntStream{flat(s, func(x T) *Stream[int32] { return f(x).inner() })}
}

func Stream_peek[T any](s *Stream[T], f Consumer[T]) *Stream[T] {
	needFunc(f == nil)
	return pipe(s, true, func(_ bool, down func(T) bool) func(T) bool {
		return func(x T) bool { f(x); return down(x) }
	})
}

func Stream_sorted[T any](s *Stream[T]) *Stream[T] { return sortedBy(s, cmpFor[T]()) }

func Stream_sorted_Comparator[T any](s *Stream[T], c Comparator[T]) *Stream[T] {
	needFunc(c == nil)
	return sortedBy(s, c)
}

func sortedBy[T any](s *Stream[T], c func(a, b T) int32) *Stream[T] {
	return barrier(s, func(a []T) { sortObjects(a, c) })
}

func Stream_distinct[T any](s *Stream[T]) *Stream[T] {
	return inOrder(s, nil, func(short bool, yield func(T) bool) {
		seen := newHashTable[T](false, entriesFor[T, struct{}]())
		s.run(short, func(x T) bool { _, fresh := seen.put(x); return !fresh || yield(x) })
	})
}

func Stream_limit[T any](s *Stream[T], n int64) *Stream[T] {
	if n < 0 {
		ThrowNew(IllegalArgumentException_class, ToString(n))
	}
	var size func() int
	if s.size != nil {
		size = func() int { return int(min(int64(s.size()), n)) }
	}
	return inOrder(s, size, func(_ bool, yield func(T) bool) {
		if left := n; n > 0 {
			s.run(true, func(x T) bool { left--; return yield(x) && left > 0 })
		}
	})
}

func Stream_skip[T any](s *Stream[T], n int64) *Stream[T] {
	if n < 0 {
		ThrowNew(IllegalArgumentException_class, ToString(n))
	}
	if n == 0 {
		return s
	}
	var size func() int
	if s.size != nil {
		size = func() int { return int(max(int64(s.size())-n, 0)) }
	}
	return inOrder(s, size, func(short bool, yield func(T) bool) {
		left := n
		s.run(short, func(x T) bool {
			if left > 0 {
				left--
				return true
			}
			return yield(x)
		})
	})
}

func Stream_parallel[T any](s *Stream[T]) *Stream[T]   { s.st.par = true; return s }
func Stream_sequential[T any](s *Stream[T]) *Stream[T] { s.st.par = false; return s }
func Stream_unordered[T any](s *Stream[T]) *Stream[T]  { return s }
func Stream_isParallel[T any](s *Stream[T]) bool       { return s.st.par }

func Stream_onClose[T any](s *Stream[T], f func()) *Stream[T] {
	s.st.close = append(s.st.close, f)
	return s
}

func Stream_close[T any](s *Stream[T]) {
	s.used = true
	if !s.st.closed {
		s.st.closed = true
		for _, f := range s.st.close {
			f()
		}
	}
}

func Stream_of_ObjectArray[T any](a ...T) *Stream[T] { return Arrays_stream_TArray(a) }
func Stream_of_Object[T any](x T) *Stream[T]         { return sliceStream([]T{x}) }
func Stream_empty[T any]() *Stream[T]                { return sliceStream[T](nil) }

func Stream_concat[T any](a, b *Stream[T]) *Stream[T] {
	x, y := used(NotNull(a)), used(NotNull(b))
	var size func() int
	if x.size != nil && y.size != nil {
		size = func() int { return x.size() + y.size() }
	}
	r := newStream(func(short bool, yield func(T) bool) {
		ok := true
		x.run(short, func(e T) bool { ok = yield(e); return ok })
		if ok {
			y.run(short, yield)
		}
	}, nil, size)
	r.st.par = x.st.par || y.st.par
	r.st.close = []func(){func() { Stream_close(a) }, func() { Stream_close(b) }}
	return r
}

func iterate[T any](seed T, f func(T) T) *Stream[T] {
	return newStream(func(_ bool, yield func(T) bool) {
		for x := seed; yield(x); {
			x = f(x)
		}
	}, nil, nil)
}

func generate[T any](f func() T) *Stream[T] {
	return newStream(func(_ bool, yield func(T) bool) {
		for yield(f()) {
		}
	}, nil, nil)
}

func Stream_iterate_Object_UnaryOperator[T any](seed T, f UnaryOperator[T]) *Stream[T] {
	needFunc(f == nil)
	return iterate(seed, f)
}

func Stream_generate[T any](f Supplier[T]) *Stream[T] {
	needFunc(f == nil)
	return generate(f)
}
