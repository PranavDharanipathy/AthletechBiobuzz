package jrt

// Collector<T,?,R>. whole: made from all elements at once, when that is simpler
type Collector[T, R any] struct {
	start func() *collecting[T, R]
	whole func([]T) R
}

type collecting[T, R any] struct {
	add   func(T)
	state func() any
	merge func(state any)
	end   func() R
}

func collectorOf[T, A, R any](mk func() A, add func(A, T), join func(a, b A) A, end func(A) R) *Collector[T, R] {
	return &Collector[T, R]{start: func() *collecting[T, R] {
		a := mk()
		return &collecting[T, R]{
			add:   func(x T) { add(a, x) },
			state: func() any { return a },
			merge: func(b any) { a = join(a, b.(A)) },
			end:   func() R { return end(a) },
		}
	}}
}

func self[A any](a A) A { return a }

func Collector_of_Supplier_BiConsumer_BinaryOperator_CharacteristicsArray[T, R any](mk Supplier[R], add BiConsumer[R, T], join BinaryOperator[R], _ ...any) *Collector[T, R] {
	return collectorOf(mk, add, join, self[R])
}

func Collector_of_Supplier_BiConsumer_BinaryOperator_Function_CharacteristicsArray[T, A, R any](mk Supplier[A], add BiConsumer[A, T], join BinaryOperator[A], end Function[A, R], _ ...any) *Collector[T, R] {
	return collectorOf(mk, add, join, end)
}

type collection[T any] interface {
	Coll[T]
	Add(T) bool
}

func Collectors_toCollection[T any, C collection[T]](mk Supplier[C]) *Collector[T, C] {
	return collectorOf(mk, func(c C, x T) { c.Add(x) }, addAll[T, C], self[C])
}

func addAll[T any, C collection[T]](a, b C) C {
	for x := range b.All() {
		a.Add(x)
	}
	return a
}

func Collectors_toList[T any]() *Collector[T, *List[T]] {
	c := Collectors_toCollection[T](NewArrayList[T])
	c.whole = newList[T]
	return c
}

func Collectors_toSet[T any]() *Collector[T, *Set[T]] {
	return collectorOf(NewHashSet[T], func(s *Set[T], x T) { s.Add(x) }, func(a, b *Set[T]) *Set[T] {
		if a.Size() < b.Size() {
			a, b = b, a
		}
		Set_addAll(a, b)
		return a
	}, self[*Set[T]])
}

func Collectors_joining() *Collector[string, string] {
	return Collectors_joining_CharSequence("")
}

func Collectors_joining_CharSequence(sep string) *Collector[string, string] {
	return Collectors_joining_CharSequence_CharSequence_CharSequence(sep, "", "")
}

func Collectors_joining_CharSequence_CharSequence_CharSequence(sep, before, after string) *Collector[string, string] {
	nn(sep)
	nn(before)
	nn(after)
	type parts struct{ s []byte }
	return collectorOf(func() *parts { return &parts{} }, func(p *parts, x string) {
		if p.s == nil {
			p.s = make([]byte, 0, 32)
		} else {
			p.s = append(p.s, sep...)
		}
		p.s = append(p.s, Str(x)...)
	}, func(a, b *parts) *parts {
		if a.s == nil || b.s == nil {
			if a.s == nil {
				return b
			}
			return a
		}
		a.s = append(append(a.s, sep...), b.s...)
		return a
	}, func(p *parts) string { return before + string(p.s) + after })
}

func Collectors_mapping[T, U, R any](f Function[T, U], c *Collector[U, R]) *Collector[T, R] {
	return through(c, func(add func(U), x T) { add(f(x)) })
}

func Collectors_filtering[T, R any](p Predicate[T], c *Collector[T, R]) *Collector[T, R] {
	return through(c, func(add func(T), x T) {
		if p(x) {
			add(x)
		}
	})
}

func through[T, U, R any](c *Collector[U, R], f func(add func(U), x T)) *Collector[T, R] {
	return &Collector[T, R]{start: func() *collecting[T, R] {
		r := c.start()
		return &collecting[T, R]{add: func(x T) { f(r.add, x) }, state: r.state, merge: r.merge, end: r.end}
	}}
}

func Collectors_collectingAndThen[T, R, RR any](c *Collector[T, R], f Function[R, RR]) *Collector[T, RR] {
	return &Collector[T, RR]{start: func() *collecting[T, RR] {
		r := c.start()
		return &collecting[T, RR]{add: r.add, state: r.state, merge: r.merge, end: func() RR { return f(r.end()) }}
	}}
}

type counter struct{ sum, n int64 }

func newCounter() *counter { return &counter{} }

func (c *counter) join(o *counter) *counter { c.sum += o.sum; c.n += o.n; return c }

func (c *counter) average() Double {
	if c.n == 0 {
		return BoxOf(0.0)
	}
	return BoxOf(float64(c.sum) / float64(c.n))
}

func counting[T, R any](f func(T) int64, end func(*counter) R) *Collector[T, R] {
	return collectorOf(newCounter, func(c *counter, x T) { c.sum += f(x); c.n++ }, (*counter).join, end)
}

func Collectors_counting[T any]() *Collector[T, Long] {
	return counting(func(T) int64 { return 1 }, func(c *counter) Long { return BoxOf(c.sum) })
}

func Collectors_summingInt[T any](f ToIntFunction[T]) *Collector[T, Integer] {
	return counting(func(x T) int64 { return int64(f(x)) }, func(c *counter) Integer { return BoxOf(int32(c.sum)) })
}

func Collectors_summingLong[T any](f ToLongFunction[T]) *Collector[T, Long] {
	return counting(f, func(c *counter) Long { return BoxOf(c.sum) })
}

func Collectors_averagingInt[T any](f ToIntFunction[T]) *Collector[T, Double] {
	return counting(func(x T) int64 { return int64(f(x)) }, (*counter).average)
}

func Collectors_averagingLong[T any](f ToLongFunction[T]) *Collector[T, Double] {
	return counting(f, (*counter).average)
}

func summing[T, R any](f func(T) float64, end func(*kahan) R) *Collector[T, R] {
	return collectorOf(newKahan, func(k *kahan, x T) { k.add(f(x)) }, func(a, b *kahan) *kahan { a.join(b); return a }, end)
}

func Collectors_summingDouble[T any](f ToDoubleFunction[T]) *Collector[T, Double] {
	return summing(f, func(k *kahan) Double { return BoxOf(k.sum()) })
}

func Collectors_averagingDouble[T any](f ToDoubleFunction[T]) *Collector[T, Double] {
	return summing(f, func(k *kahan) Double {
		if k.n == 0 {
			return BoxOf(0.0)
		}
		return BoxOf(k.average())
	})
}

func Collectors_summarizingDouble[T any](f ToDoubleFunction[T]) *Collector[T, *DoubleSummaryStatistics] {
	return collectorOf(NewDoubleSummaryStatistics, func(s *DoubleSummaryStatistics, x T) { s.Accept(f(x)) },
		func(a, b *DoubleSummaryStatistics) *DoubleSummaryStatistics { a.Combine(b); return a }, self[*DoubleSummaryStatistics])
}

func Collectors_summarizingInt[T any](f ToIntFunction[T]) *Collector[T, *IntSummaryStatistics] {
	return collectorOf(NewIntSummaryStatistics, func(s *IntSummaryStatistics, x T) { s.Accept(f(x)) },
		func(a, b *IntSummaryStatistics) *IntSummaryStatistics { a.Combine(b); return a }, self[*IntSummaryStatistics])
}

func Collectors_summarizingLong[T any](f ToLongFunction[T]) *Collector[T, *LongSummaryStatistics] {
	return collectorOf(NewLongSummaryStatistics, func(s *LongSummaryStatistics, x T) { s.Accept(f(x)) },
		func(a, b *LongSummaryStatistics) *LongSummaryStatistics { a.Combine(b); return a }, self[*LongSummaryStatistics])
}

func Collectors_reducing_BinaryOperator[T any](f BinaryOperator[T]) *Collector[T, *Optional[T]] {
	add := func(m *maybe[T], x T) {
		if m.ok {
			x = f(m.v, x)
		}
		m.v, m.ok = x, true
	}
	return collectorOf(func() *maybe[T] { return &maybe[T]{} }, add, func(a, b *maybe[T]) *maybe[T] {
		if b.ok {
			add(a, b.v)
		}
		return a
	}, func(m *maybe[T]) *Optional[T] {
		if !m.ok {
			return Optional_empty[T]()
		}
		return Optional_ofNullable(m.v)
	})
}

func Collectors_reducing_Object_BinaryOperator[T any](id T, f BinaryOperator[T]) *Collector[T, T] {
	return Collectors_reducing_Object_Function_BinaryOperator(id, self[T], f)
}

func Collectors_reducing_Object_Function_BinaryOperator[T, U any](id U, f Function[T, U], op BinaryOperator[U]) *Collector[T, U] {
	return collectorOf(func() *U { u := id; return &u }, func(u *U, x T) { *u = op(*u, f(x)) },
		func(a, b *U) *U { *a = op(*a, *b); return a }, func(u *U) U { return *u })
}

func Collectors_minBy[T any](c Comparator[T]) *Collector[T, *Optional[T]] {
	return Collectors_reducing_BinaryOperator(BinaryOperator_minBy(c))
}

func Collectors_maxBy[T any](c Comparator[T]) *Collector[T, *Optional[T]] {
	return Collectors_reducing_BinaryOperator(BinaryOperator_maxBy(c))
}

func Collectors_toMap_Function_Function[T, K, U any](k Function[T, K], v Function[T, U]) *Collector[T, *Map[K, U]] {
	put := func(m *Map[K, U], key K, val U) {
		if isNullOf(val) {
			throwNull()
		}
		if old := Map_putIfAbsent(m, key, val); !isNullOf(old) {
			ThrowNew(IllegalStateException_class, "Duplicate key "+ToString(key)+" (attempted merging values "+ToString(old)+" and "+ToString(val)+")")
		}
	}
	return collectorOf(NewHashMap[K, U], func(m *Map[K, U], x T) { key := k(x); put(m, key, v(x)) }, func(a, b *Map[K, U]) *Map[K, U] {
		for e := range entries(b) {
			put(a, e.key, e.val)
		}
		return a
	}, self[*Map[K, U]])
}

func Collectors_toMap_Function_Function_BinaryOperator[T, K, U any](k Function[T, K], v Function[T, U], f BinaryOperator[U]) *Collector[T, *Map[K, U]] {
	return Collectors_toMap_Function_Function_BinaryOperator_Supplier(k, v, f, NewHashMap[K, U])
}

// Java's fourth type parameter M is always a *Map here
func Collectors_toMap_Function_Function_BinaryOperator_Supplier[T, K, U any](k Function[T, K], v Function[T, U], f BinaryOperator[U], mk Supplier[*Map[K, U]]) *Collector[T, *Map[K, U]] {
	return collectorOf(mk, func(m *Map[K, U], x T) { key := k(x); Map_merge(m, key, v(x), BiFunction[U, U, U](f)) }, func(a, b *Map[K, U]) *Map[K, U] {
		for e := range entries(b) {
			Map_merge(a, e.key, e.val, BiFunction[U, U, U](f))
		}
		return a
	}, self[*Map[K, U]])
}

type groups[T, K, D any] struct {
	m  *Map[K, D]
	of map[*node]*collecting[T, D]
}

func (g *groups[T, K, D]) slot(k K) *node {
	s := look(g.m, k)
	if s.old != nil {
		return s.old
	}
	store(g.m, s, k, g.m.null)
	return g.m.core.find(k)
}

func Collectors_groupingBy_Function_Supplier_Collector[T, K, D any](f Function[T, K], mk Supplier[*Map[K, D]], down *Collector[T, D]) *Collector[T, *Map[K, D]] {
	return collectorOf(func() *groups[T, K, D] {
		return &groups[T, K, D]{mk(), map[*node]*collecting[T, D]{}}
	}, func(g *groups[T, K, D], x T) {
		k := f(x)
		if isNullOf(k) {
			ThrowNew(NullPointerException_class, "element cannot be mapped to a null key")
		}
		e := g.slot(k)
		c := g.of[e]
		if c == nil {
			c = down.start()
			g.of[e] = c
		}
		c.add(x)
	}, func(a, b *groups[T, K, D]) *groups[T, K, D] {
		for e := range entries(b.m) {
			to := a.slot(e.key)
			if c := a.of[to]; c != nil {
				c.merge(b.of[&e.node].state())
			} else {
				a.of[to] = b.of[&e.node]
			}
		}
		return a
	}, func(g *groups[T, K, D]) *Map[K, D] {
		for e := range entries(g.m) {
			e.val = g.of[&e.node].end()
		}
		return g.m
	})
}

func Collectors_groupingBy_Function_Collector[T, K, D any](f Function[T, K], down *Collector[T, D]) *Collector[T, *Map[K, D]] {
	return Collectors_groupingBy_Function_Supplier_Collector(f, NewHashMap[K, D], down)
}

func Collectors_groupingBy_Function[T, K any](f Function[T, K]) *Collector[T, *Map[K, *List[T]]] {
	return Collectors_groupingBy_Function_Collector(f, Collectors_toList[T]())
}

func Collectors_partitioningBy_Predicate_Collector[T, D any](p Predicate[T], down *Collector[T, D]) *Collector[T, *Map[Boolean, D]] {
	type pair = [2]*collecting[T, D]
	return collectorOf(func() *pair { return &pair{down.start(), down.start()} }, func(c *pair, x T) {
		if p(x) {
			c[1].add(x)
		} else {
			c[0].add(x)
		}
	}, func(a, b *pair) *pair {
		a[1].merge(b[1].state())
		a[0].merge(b[0].state())
		return a
	}, func(c *pair) *Map[Boolean, D] {
		m := NewLinkedHashMap[Boolean, D]()
		m.Put(Boolean_FALSE, c[0].end())
		m.Put(Boolean_TRUE, c[1].end())
		m.ro = true
		return m
	})
}

func Collectors_partitioningBy_Predicate[T any](p Predicate[T]) *Collector[T, *Map[Boolean, *List[T]]] {
	return Collectors_partitioningBy_Predicate_Collector(p, Collectors_toList[T]())
}
