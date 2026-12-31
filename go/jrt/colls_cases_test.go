package jrt

// Colls.java's cases, statement for statement

func mapCase[K any](r *Random, o *collOut, g func(*Random) K, m *Map[K, Integer]) {
	null := Integer{}
	when := func(null bool, v int32) Integer {
		if null {
			return Integer{}
		}
		return BoxOf(v)
	}
	for i, ops := int32(0), 20+r.NextInt(500); i < ops; i++ {
		k := g(r)
		v := r.NextInt(1000)
		op := r.NextInt(20)
		o.t(func() {
			switch op {
			case 0, 1, 2, 3, 4, 5, 6:
				o.p(m.Put(k, BoxOf(v)))
			case 7, 8:
				o.p(Map_remove(m, k))
			case 9:
				o.p(Map_putIfAbsent(m, k, BoxOf(v)))
			case 10:
				o.p(Map_computeIfAbsent(m, k, func(K) Integer { return when(v%7 == 0, v) }))
			case 11:
				o.p(Map_merge(m, k, BoxOf(v), func(a, b Integer) Integer { return when((a.V+b.V)%5 == 0, a.V+b.V) }))
			case 12:
				o.p(Map_compute(m, k, func(_ K, a Integer) Integer {
					if a.IsNull() {
						return when(v%5 == 0, v)
					}
					return when(a.V%6 == 0, a.V+1)
				}))
			case 13:
				o.p(Map_computeIfPresent(m, k, func(_ K, a Integer) Integer { return when(a.V%4 == 0, a.V-1) }))
			case 14:
				if v%8 != 0 {
					break
				}
				for it := Set_iterator(Map_entrySet(m)); it.HasNext(); {
					if e := it.Next(); e.GetValue().Ok && e.GetValue().V%7 == v%7 {
						it.Remove()
					}
				}
			case 15:
				o.p(spaced(m.Get(k), m.ContainsKey(k), Map_getOrDefault(m, k, BoxOf(int32(-5))), Map_containsValue(m, BoxOf(v))))
			case 16:
				a := Set_remove(Map_keySet(m), k)
				o.p(spaced(a, List_remove_Object(Map_values(m), BoxOf(v))))
			case 17:
				if v%10 == 0 {
					o.p(List_removeIf(Map_values(m), func(a Integer) bool { return a.Ok && a.V > 700 }))
				}
			case 18:
				if v%4 == 0 {
					o.p(m.Put(k, null))
				}
			case 19:
				more := NewHashMap[K, Integer]()
				for j := range v % 40 {
					more.Put(g(r), BoxOf(j))
				}
				Map_putAll(m, more)
			}
		})
		if i%16 == 0 {
			o.p(m)
		}
		if i%97 == 96 && v < 100 {
			Map_clear(m)
		}
	}
	o.p(m)
	o.p(joined(m.Size(), " ", m.IsEmpty(), " ", Map_keySet(m), Map_values(m), Map_entrySet(m)))
	o.p(spaced(Map_hashCode(m), Set_hashCode(Map_keySet(m)), Map_equals(m, NewHashMap_Map(m)), Map_equals(NewHashMap_Map(m), m)))
	o.p(NewHashMap_Map(m))
	o.p(NewHashSet_Collection(Map_keySet(m)))
	o.p(NewHashSet_Collection(Map_values(m)))
	o.p(Stream_collect(Stream_map(Set_stream(Map_keySet(m)), func(x K) string { return ToString(x) }), Collectors_toList[string]()))
	o.t(func() {
		n := int32(0)
		for e := range Map_entrySet(m).All() {
			n++
			Entry_setValue(e, BoxOf(n))
			if n == 3 {
				Map_remove(m, e.GetKey())
			}
		}
		o.p(n)
	})
	o.p(m)
	Map_replaceAll(m, func(_ K, v Integer) Integer {
		if v.IsNull() {
			return BoxOf(int32(1))
		}
		return BoxOf(v.V * 2)
	})
	s := ""
	Map_forEach(m, func(k K, v Integer) { s += joined(k, ":", v, ";") })
	o.p(s)
	if _, tree := m.core.(*sortedTable[K]); tree {
		for range 20 {
			k := g(r)
			o.p(spaced(Map_floorKey(m, k), Map_lowerKey(m, k), Map_ceilingKey(m, k), Map_higherKey(m, k), Map_floorEntry(m, k), Map_higherEntry(m, k)))
		}
		o.t(func() { o.p(joined(Map_firstKey(m), " ", Map_lastKey(m), " ", Map_firstEntry(m), Map_lastEntry(m))) })
		o.p(spaced(Map_pollFirstEntry(m), Map_pollLastEntry(m), m))
	}
}

func some[K any](r *Random, g func(*Random) K, most int32) *List[K] {
	l := NewArrayList[K]()
	for range r.NextInt(most) {
		l.Add(g(r))
	}
	return l
}

func textHash(x any) int32 { return String_hashCode(ToString(x)) }

func setCase[K any](r *Random, o *collOut, g func(*Random) K, s *Set[K]) {
	for i, n := int32(0), 10+r.NextInt(150); i < n; i++ {
		k := g(r)
		op := r.NextInt(16)
		v := r.NextInt(100)
		o.t(func() {
			switch op {
			case 9, 10:
				o.p(Set_remove(s, k))
			case 11:
				o.p(Set_addAll(s, some(r, g, 60)))
			case 12:
				if v < 40 {
					o.p(Set_removeAll(s, some(r, g, 30)))
				}
			case 13:
				if v < 20 {
					o.p(Set_retainAll(s, NewHashSet_Collection(some(r, g, 200))))
				}
			case 14:
				has := s.Contains(k)
				o.p(spaced(has, Set_containsAll(s, some(r, g, 3))))
			case 15:
				if v < 20 {
					o.p(Set_removeIf(s, func(x K) bool { return textHash(x)%3 == 0 }))
				}
			default:
				o.p(s.Add(k))
			}
		})
		if i%8 == 0 {
			o.p(s)
		}
	}
	o.p(s)
	o.p(joined(Set_hashCode(s), " ", Set_equals(s, NewHashSet_Collection(s)), " ", NewHashSet_Collection(s), NewLinkedHashSet_Collection(s), NewArrayList_Collection(s)))
	o.p(NewHashSet_Collection(some(r, g, 400)))
	o.p(joined(Arrays_toString(Set_toArray_(s)), Collections_unmodifiableSet(s)))
	o.t(func() {
		for k := range s.All() {
			if s.Size() > 1 {
				Set_remove(s, k)
			}
		}
	})
	o.p(s)
}

func listCase[K any](r *Random, o *collOut, g func(*Random) K) {
	l := NewArrayList_Collection(some(r, g, 40))
	for i, n := int32(0), 10+r.NextInt(100); i < n; i++ {
		k := g(r)
		op := r.NextInt(18)
		at := r.NextInt(l.Size()+3) - 1
		v := r.NextInt(100)
		o.t(func() {
			switch op {
			case 0:
				List_add_int_Object(l, at, k)
			case 1:
				o.p(l.Set(at, k))
			case 2:
				o.p(List_remove(l, at))
			case 3:
				o.p(List_remove_Object(l, k))
			case 4:
				o.p(spaced(List_indexOf(l, k), List_lastIndexOf(l, k), List_contains(l, k)))
			case 5:
				o.p(List_addAll_int_Collection(l, at, some(r, g, 10)))
			case 6:
				o.p(l.Get(at))
			case 7:
				o.p(List_subList(l, at, at+v%5))
			case 8:
				sub := List_subList(l, at, min(at+v%9, l.Size()))
				sub.Add(k)
				o.p(spaced(sub.Size(), sub))
				if v%3 == 0 {
					List_remove(sub, v%4)
				}
				if v%3 == 1 {
					List_clear(sub)
				}
				if v%7 == 1 {
					l.Add(k)
				}
				o.p(spaced(sub, List_indexOf(sub, k)))
			case 9:
				if v < 30 {
					o.p(List_removeIf(l, func(x K) bool { return textHash(x)%4 == 0 }))
				}
			case 10:
				if v < 30 {
					o.p(List_removeAll(l, some(r, g, 20)))
				}
			case 11:
				if v < 10 {
					o.p(List_retainAll(l, some(r, g, 300)))
				}
			case 12:
				for it := List_iterator(l); it.HasNext(); {
					if textHash(it.Next())%9 == v%9 {
						it.Remove()
					}
				}
			case 13:
				Collections_reverse(l)
			case 14:
				Collections_shuffle_List_Random(l, NewRandom(int64(v)))
			case 15:
				Collections_swap(l, at, v%5)
			default:
				o.p(l.Add(k))
			}
		})
		if i%4 == 0 {
			o.p(l)
		}
	}
	o.p(spaced(l, List_hashCode(l), List_equals(l, NewArrayList_Collection(l))))
	o.t(func() {
		n := 0
		for k := range l.All() {
			o.p(k)
			if n++; n == 2 {
				l.Add(k)
			}
		}
	})
	grow := func(k K, most int32) {
		o.p(k)
		if l.Size() < most {
			l.Add(k)
		}
	}
	o.t(func() { List_forEach(l, func(k K) { grow(k, 40) }) })
	o.t(func() { Stream_forEach(List_stream(l), func(k K) { grow(k, 44) }) })
	o.t(func() { o.p(Stream_anyMatch(List_stream(l), func(k K) bool { grow(k, 48); return false })) })
	o.t(func() {
		for range l.All() {
			if l.Size() > 1 {
				List_remove(l, l.Size()-1)
			}
		}
	})
	o.p(l)
	text := func(x K) string { return ToString(x) }
	length := func(s string) Integer { return BoxOf(String_length(s)) }
	one := func(K) Integer { return BoxOf(int32(1)) }
	o.p(Stream_collect(Stream_map(Stream_distinct(List_stream(l)), func(x K) string { return ToString(x) + "!" }), Collectors_joining_CharSequence_CharSequence_CharSequence(",", "<", ">")))
	o.p(Stream_collect(Stream_limit(Stream_skip(List_stream(l), 3), 5), Collectors_toList[K]()))
	o.p(Stream_collect(List_stream(l), Collectors_groupingBy_Function(func(x K) Integer { return length(text(x)) })))
	o.p(Stream_collect(List_stream(l), Collectors_groupingBy_Function_Collector(text, Collectors_counting[K]())))
	o.p(Stream_collect(List_stream(l), Collectors_toSet[K]()))
	o.p(Stream_collect(List_stream(l), Collectors_toMap_Function_Function_BinaryOperator(text, one, func(a, b Integer) Integer { return BoxOf(a.V + b.V) })))
	o.t(func() { o.p(Stream_collect(List_stream(l), Collectors_toMap_Function_Function(text, one))) })
	o.p(Stream_collect(List_stream(l), Collectors_partitioningBy_Predicate(func(x K) bool { return length(text(x)).V > 4 })))
	o.p(Stream_collect(Stream_map(List_parallelStream(l), text), Collectors_groupingBy_Function_Collector(length,
		Collectors_mapping(func(x string) string { return x + x }, Collectors_joining_CharSequence("|")))))
	o.p(Stream_collect(List_parallelStream(l), Collectors_groupingBy_Function_Collector(text, Collectors_counting[K]())))
	o.p(Stream_collect(List_parallelStream(l), Collectors_toSet[K]()))
}

func dequeCase(r *Random, o *collOut) {
	d := NewArrayDeque[Integer]()
	for i, n := int32(0), r.NextInt(300); i < n; i++ {
		v := r.NextInt(50)
		op := r.NextInt(16)
		drop := func(it Iterator[Integer]) {
			for it.HasNext() {
				if it.Next().V%10 == v%10 {
					it.Remove()
				}
			}
		}
		o.t(func() {
			switch b := BoxOf(v); op {
			case 0, 1, 2:
				d.Add(b)
			case 3, 4:
				Deque_addFirst(d, b)
			case 5:
				Deque_push(d, b)
			case 6:
				o.p(Deque_poll(d))
			case 7:
				o.p(Deque_pollLast(d))
			case 8:
				o.p(spaced(Deque_peek(d), Deque_peekLast(d)))
			case 9:
				o.p(Deque_removeFirstOccurrence(d, b))
			case 10:
				o.p(Deque_removeLastOccurrence(d, b))
			case 11:
				o.p(Deque_pop(d))
			case 12:
				if v < 5 {
					o.p(Deque_removeIf(d, func(x Integer) bool { return x.V%3 == 0 }))
				}
			case 13:
				drop(Deque_iterator(d))
			case 14:
				drop(Deque_descendingIterator(d))
			default:
				Deque_addAll(d, Arrays_asList(b, BoxOf(v+1)))
			}
		})
		if i%4 == 0 {
			o.p(spaced(d, d.Size(), Deque_contains(d, BoxOf(v))))
		}
	}
	o.p(spaced(NewArrayList_Collection(d), Stream_collect(Stream_map(Deque_stream(d), func(x Integer) Integer { return BoxOf(x.Unbox() + 1) }), Collectors_toList[Integer]())))
}

func propsCase(r *Random, o *collOut) {
	x := NewProperties()
	kind := r.NextInt(3)
	n := r.NextInt(500)
	for i := range n {
		var k string
		switch {
		case kind == 0:
			k = "key." + Str_int(r.NextInt(2000))
		case kind == 1 || r.NextBoolean():
			k = genWords(r)
		default:
			k = genStr(r)
		}
		if r.NextInt(3) == 0 {
			x.SetProperty(k, "v"+Str_int(i))
		} else {
			x.Put(k, "v"+Str_int(i))
		}
		if i%60 == 0 {
			o.p(joined(x, x.StringPropertyNames()))
		}
	}
	o.p(x)
	o.p(x.StringPropertyNames())
	y := NewProperties_Properties(x)
	y.SetProperty("only", "1")
	o.p(joined(y, " ", y.StringPropertyNames().Size(), y.GetProperty_String("k1"), y.GetProperty_String("none"), y.GetProperty_String_String("none", "d"), y.Size(), y.StringPropertyNames()))
}
