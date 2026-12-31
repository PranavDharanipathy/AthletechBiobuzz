package jrt

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// Java cuts a parallel reduce into a tree by halves and joins it in that shape, which shows in the last bits of a sum of doubles.
// The leaf size comes from the pool: 4 * (24 threads - 1), the PC the reference results are from. Fixed, so every PC gives the same
const leafTarget = 92

type leafRange struct{ lo, hi int }

func halve(lo, hi int) int {
	if n := hi - lo; n >= 1<<24 {
		return lo + n/8
	}
	return lo + (hi-lo)/2
}

func leaves(n int) []leafRange { return splitLeaves(nil, 0, n, leafSize(n)) }
func leafSize(n int) int       { return max(n/leafTarget, 1) }

func splitLeaves(out []leafRange, lo, hi, limit int) []leafRange {
	if hi-lo <= limit {
		return append(out, leafRange{lo, hi})
	}
	m := halve(lo, hi)
	return splitLeaves(splitLeaves(out, lo, m, limit), m, hi, limit)
}

// joins the leaves from number at on into at, gives the number after them
func joinLeaves(at, lo, hi, limit int, join func(to, from int)) int {
	if hi-lo <= limit {
		return at + 1
	}
	m := halve(lo, hi)
	mid := joinLeaves(at, lo, m, limit, join)
	end := joinLeaves(mid, m, hi, limit, join)
	join(at, mid)
	return end
}

func parts[T any](s *Stream[T]) (int, partRunner[T]) {
	if s.open != nil {
		return s.open()
	}
	var a []T
	s.run(false, func(x T) bool { a = append(a, x); return true })
	return len(a), slicePart(a)
}

// Java's reduce and collect: every leaf starts from its own zero
func fold[T, A any](s *Stream[T], zero func() A, add func(A, T) A, join func(a, b A) A) A {
	if !s.st.par {
		a := zero()
		s.run(false, func(x T) bool { a = add(a, x); return true })
		return a
	}
	n, part := parts(s)
	l := leaves(n)
	out := make([]A, len(l))
	inParallel(len(l), func(i int) {
		a := zero()
		part(l[i].lo, l[i].hi, func(x T) bool { a = add(a, x); return true })
		out[i] = a
	})
	joinLeaves(0, 0, n, leafSize(n), func(to, from int) { out[to] = join(out[to], out[from]) })
	return out[0]
}

func forEachParallel[T any](s *Stream[T], f func(T)) {
	n, part := parts(s)
	size := max(n/(8*runtime.GOMAXPROCS(0)), 1)
	inParallel((n+size-1)/size, func(i int) {
		part(i*size, min(i*size+size, n), func(x T) bool { f(x); return true })
	})
}

// f(0..n-1) on goroutines, the caller's among them. The first failure in order is thrown here once all have stopped
func inParallel(n int, f func(i int)) {
	workers := min(n, runtime.GOMAXPROCS(0))
	if workers <= 1 {
		for i := range n {
			f(i)
		}
		return
	}
	var next atomic.Int64
	var mu sync.Mutex
	var failed *Throwable
	at := n
	one := func(i int) {
		defer func() {
			if t := Caught(recover()); t != nil {
				next.Store(int64(n))
				mu.Lock()
				if i < at {
					at, failed = i, t
				}
				mu.Unlock()
			}
		}()
		f(i)
	}
	work := func() {
		for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
			one(i)
		}
	}
	var wg sync.WaitGroup
	for range workers - 1 {
		wg.Go(work)
	}
	work()
	wg.Wait()
	if failed != nil {
		panic(failed)
	}
}
