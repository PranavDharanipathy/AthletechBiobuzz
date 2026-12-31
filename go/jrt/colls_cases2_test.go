package jrt

func intList(a ...int32) *List[Integer] {
	l := NewArrayList[Integer]()
	for _, x := range a {
		l.Add(BoxOf(x))
	}
	return l
}

func errorsCase(r *Random, o *collOut) {
	for l := range Arrays_asList(Arrays_asList("a", "b", "c"), NewArrayList_Collection(Arrays_asList("a", "b", "c")), Collections_singletonList("a"), Collections_emptyList[string](),
		Collections_unmodifiableList(NewArrayList_Collection(Arrays_asList("b", "a")))).All() {
		o.t(func() { o.p(l.Get(-1)) })
		o.t(func() { o.p(l.Get(3)) })
		o.t(func() { o.p(l.Set(0, "z")) })
		o.t(func() { o.p(l.Set(3, "z")) })
		o.t(func() { o.p(List_remove(l, 1)) })
		o.t(func() { o.p(List_remove_Object(l, "a")) })
		o.t(func() { o.p(List_remove_Object(l, "nope")) })
		o.t(func() { o.p(l.Add("q")) })
		o.t(func() { List_add_int_Object(l, 1, "r") })
		o.t(func() { List_add_int_Object(l, 9, "r") })
		o.t(func() { o.p(List_addAll(l, Collections_emptyList[string]())) })
		o.t(func() { o.p(List_addAll(l, Arrays_asList("m", "n"))) })
		o.t(func() { o.p(List_subList(l, 1, 2)) })
		o.t(func() { o.p(List_subList(l, 0, 9)) })
		o.t(func() { o.p(List_subList(l, -1, 1)) })
		o.t(func() { o.p(List_subList(l, 1, 0)) })
		o.t(func() { o.p(List_subList(l, 0, 1).Get(1)) })
		o.t(func() { List_sort(l, nil) })
		o.t(func() { List_sort(l, func(a, b string) int32 { return String_compareTo(b, a) }) })
		o.t(func() { Collections_sort_List(l) })
		o.t(func() { o.p(List_removeIf(l, func(x string) bool { return x == "m" })) })
		o.t(func() { o.p(List_iterator(l).Next()) })
		o.t(func() { it := List_iterator(l); it.Next(); it.Remove() })
		o.t(func() { List_replaceAll(l, func(x string) string { return x + "." }) })
		o.t(func() { o.p(spaced(l, l.Size(), List_contains(l, "a."), List_indexOf(l, NullString))) })
		o.t(func() { List_clear(l) })
		o.t(func() { o.p(spaced(l, List_hashCode(l))) })
	}
	arr := []string{"x", "y"}
	view := Arrays_asList(arr...)
	view.Set(0, "w")
	arr[1] = "v"
	o.p(joined(view, arr[0]))
	one := func() *Map[string, Integer] { return Collections_singletonMap("a", BoxOf(int32(1))) }
	o.t(func() { NewArrayList_int[string](-1) })
	o.t(func() { NewHashMap_int[string, string](-3) })
	o.t(func() { List_iterator(NewArrayList[string]()).Next() })
	o.t(func() { Set_iterator(Map_entrySet(NewHashMap[string, string]())).Next() })
	o.t(func() { List_iterator(NewArrayList[string]()).Remove() })
	o.t(func() { Collections_max(NewArrayList[Integer]()) })
	o.t(func() { NewTreeMap[string, string]().Put(NullString, "") })
	o.t(func() { NewTreeMap[string, string]().Get(NullString) })
	o.t(func() { Map_firstKey(NewTreeMap[string, string]()) })
	o.t(func() { Set_first(NewTreeSet[string]()) })
	o.t(func() { NewArrayDeque[string]().Add(NullString) })
	o.t(func() { Deque_pop(NewArrayDeque[string]()) })
	o.t(func() { Deque_getFirst(NewArrayDeque[string]()) })
	o.p(Deque_poll(NewArrayDeque[string]()))
	o.t(func() { one().Put("b", BoxOf(int32(2))) })
	o.t(func() { Collections_singleton("a").Add("b") })
	o.t(func() { Map_remove(Collections_unmodifiableMap(NewHashMap_Map(one())), "a") })
	o.t(func() { Set_iterator(Map_keySet(Collections_unmodifiableMap(NewHashMap_Map(one())))).Remove() })
	o.t(func() { Map_keySet(NewHashMap_Map(one())).Add("b") })
	o.p(joined(Collections_singletonMap[string, any]("a", nil), Collections_singleton[any](nil), Collections_nCopies(3, "x"), Collections_emptyMap[any, any](), Collections_emptySet[any]()))
	em := NewEnumMap[*testKind, string](nil)
	kind := func() *testKind { return testKinds[r.NextInt(6)] }
	for i := range int32(9) {
		o.p(em.Put(kind(), "v"+Str_int(i)))
	}
	o.p(joined(em, " ", em.ContainsKey(testKinds[2]), Map_keySet(em), Map_values(em)))
	o.t(func() { em.Put(nil, "") })
	o.p(spaced(em.Get(nil), Map_remove(em, nil)))
	for k := range Map_keySet(em).All() {
		Map_remove(em, k)
	}
	o.p(em)
	three := make([]float64, 3)
	o.t(func() { Arrays_copyOf(three, -1) })
	o.t(func() { Arrays_copyOfRange(three, 2, 1) })
	o.t(func() { Arrays_copyOfRange(three, 4, 5) })
	o.t(func() { Arrays_copyOfRange(three, -1, 2) })
	o.p(joined(Arrays_toString(Arrays_copyOfRange([]float64{1, 2, 3}, 1, 5)), Arrays_toString(Arrays_copyOf([]string{"a"}, 3))))
	o.t(func() { Arrays_sort_doubleArray_int_int(three, 2, 1) })
	o.t(func() { Arrays_sort_doubleArray_int_int(three, -1, 1) })
	o.t(func() { Arrays_sort_doubleArray_int_int(three, 0, 4) })
	o.t(func() { Arrays_fill_doubleArray_int_int_double(three, 0, 4, 1) })
	o.t(func() {
		s := Stream_of_ObjectArray("a", "b")
		Stream_map(s, func(x string) string { return x })
		Stream_map(s, func(x string) string { return x })
	})
	o.t(func() { Stream_max(Stream_of_ObjectArray("a", NullString), Comparator_naturalOrder[string]()) })
	o.t(func() { Stream_limit(Stream_of_ObjectArray("b", "a"), -2) })
	o.t(func() {
		o.p(Stream_collect(Stream_sorted_Comparator(Stream_of_ObjectArray("b", NullString, "a"), Comparator_nullsFirst(Comparator_reverseOrder[string]())), Collectors_toList[string]()))
	})
	o.t(func() { Optional_empty[any]().Get() })
	o.t(func() { Optional_of[any](nil) })
	o.t(func() { DoubleStream_empty().Max().GetAsDouble() })
	o.p(joined(Optional_of("a"), Optional_empty[any](), OptionalDouble_of(2), OptionalInt_empty(), Optional_equals(Optional_of(BoxOf(int32(1))), Optional_of(BoxOf(int32(1)))), Optional_hashCode(Optional_of("a"))))
	o.t(func() {
		IntStream_range(0, 9).Parallel().ForEach(func(i int32) {
			if i == 4 {
				ThrowNew(IllegalStateException_class, "four")
			}
		})
	})
	o.t(func() { Objects_requireNonNull[any](nil) })
}

func lazinessCase(_ *Random, o *collOut) {
	see := func(tag string) Consumer[Integer] { return func(x Integer) { o.p(joined(tag, x)) } }
	list := Collectors_toList[Integer]
	val := func(x Integer) int32 { return x.Unbox() }
	l := NewArrayList_Collection(intList(5, 3, 8, 1, 9, 2))
	s := Stream_map(Stream_peek(Stream_filter(Stream_peek(List_stream(l), see("a")), func(x Integer) bool { return x.V > 2 }), see("b")), func(x Integer) Integer { return BoxOf(x.V * 2) })
	l.Add(BoxOf(int32(7)))
	o.p("not yet")
	o.p(Stream_collect(Stream_limit(s, 3), list()))
	o.p(Stream_findFirst(Stream_peek(Stream_sorted(Stream_peek(List_stream(l), see("c"))), see("d"))))
	o.p(Stream_count(Stream_peek(List_stream(l), see("e"))))
	o.p(Stream_count(Stream_filter(Stream_peek(List_stream(l), see("f")), func(x Integer) bool { return x.V > 4 })))
	o.p(Stream_count(Stream_limit(Stream_skip(Stream_peek(List_stream(l), see("g")), 2), 2)))
	o.p(Stream_reduce(Stream_limit(Stream_peek(Stream_iterate_Object_UnaryOperator(BoxOf(int32(1)), func(x Integer) Integer { see("i")(x); return BoxOf(x.V * 3) }), see("h")), 4), BoxOf(int32(0)), func(a, b Integer) Integer { return BoxOf(a.V + b.V) }))
	o.p(Stream_collect(Stream_limit(Stream_skip(Stream_peek(Stream_flatMap(List_stream(l), func(x Integer) *Stream[string] {
		return Stream_map(Stream_limit(List_stream(l), int64(x.V%3)), func(y Integer) string { return joined(x, "-", y) })
	}), func(x string) { o.p("j" + x) }), 1), 4), Collectors_joining_CharSequence(" ")))
	o.p(Stream_collect(Stream_flatMap(List_stream(l), func(x Integer) *Stream[Integer] {
		if x.V > 5 {
			return nil
		}
		return Stream_of_ObjectArray(x, x)
	}), list()))
	o.p(Stream_noneMatch(List_stream(l), func(x Integer) bool { see("k")(x); return x.V == 8 }))
	o.p(Stream_allMatch(List_stream(l), func(x Integer) bool { see("l")(x); return x.V != 1 }))
	o.p(Stream_collect(IntStream_mapToObj(IntStream_rangeClosed(1, 5), func(i int32) string { return "n" + Str_int(i) }), Collectors_toList[string]()))
	o.p(Stream_collect(IntStream_range(0, 5).Map(func(i int32) int32 { return i * i }).Boxed(), list()))
	o.p(Stream_mapToInt(List_stream(l), val).SummaryStatistics())
	o.p(Stream_mapToDouble(List_stream(l), func(x Integer) float64 { return float64(x.V) / 3 }).SummaryStatistics())
	o.p(joined(Stream_mapToLong(List_stream(l), func(x Integer) int64 { return int64(x.V) }).Sum(), " ", Stream_mapToInt(List_stream(l), val).Average(), IntStream_range(3, 1).Max()))
	o.p(Stream_collect(Stream_sorted_Comparator(Stream_concat(List_stream(l), Stream_of_Object(BoxOf(int32(100)))), Comparator_reverseOrder[Integer]()), list()))
	o.p(Stream_min(List_stream(l), Comparator_thenComparing_Comparator(Comparator_comparing_Function(func(x Integer) Integer { return BoxOf(x.V % 4) }), Comparator_reverseOrder[Integer]())))
	o.p(joined(Arrays_toString(Stream_toArray_(List_stream(l))), Arrays_toString(Stream_toArray_IntFunction(List_stream(l), func(n int32) []Integer { return make([]Integer, n) })), Arrays_toString(List_toArray(l, make([]Integer, 9)))))
	for it := Stream_iterator(Stream_filter(List_stream(l), func(x Integer) bool { see("m")(x); return x.V%2 == 1 })); it.HasNext(); {
		o.p(it.Next())
	}
	o.p(Stream_collect(String_chars("héλ").Boxed(), list()))
	tenth := func(x Integer) float64 { return float64(x.V) * 0.1 }
	o.p(spaced(Stream_collect(List_stream(l), Collectors_averagingDouble(tenth)), Stream_collect(List_stream(l), Collectors_summingDouble(tenth)), Stream_collect(List_stream(l), Collectors_averagingInt(val))))
	o.p(Stream_collect(List_stream(l), Collectors_collectingAndThen(list(), Collections_unmodifiableList[Integer])))
	o.p(spaced(Stream_collect(List_stream(l), Collectors_minBy(Comparator_naturalOrder[Integer]())), Stream_collect(List_stream(l), Collectors_reducing_Object_BinaryOperator(BoxOf(int32(1)), func(a, b Integer) Integer { return BoxOf(a.V * b.V) }))))
	o.p(Stream_collect(List_stream(l), Collectors_groupingBy_Function_Supplier_Collector(func(x Integer) Integer { return BoxOf(x.V % 3) }, NewTreeMap[Integer, *List[Integer]],
		Collectors_mapping(func(x Integer) Integer { return BoxOf(x.V * 2) }, list()))))
}

func addTwo(a, b float64) float64 { return a + b }
func addBox(a, b Double) Double   { return BoxOf(a.Unbox() + b.Unbox()) }

func sumsCase(r *Random, o *collOut) {
	a := make([]float64, r.NextInt(1000))
	for i := range a {
		x := r.NextDouble() - 0.5
		a[i] = x * Math_pow(10, float64(r.NextInt(30)-15))
	}
	st := func() *DoubleStream { return Arrays_stream_doubleArray(a) }
	o.p(spaced(st().Sum(), st().Average(), st().Min(), st().Max()))
	o.p(spaced(st().Parallel().Sum(), st().Parallel().Average()))
	o.p(spaced(st().Reduce_double_DoubleBinaryOperator(0, addTwo), st().Parallel().Reduce_double_DoubleBinaryOperator(0, addTwo),
		st().Parallel().Filter(func(x float64) bool { return x > 0 }).Reduce_DoubleBinaryOperator(addTwo)))
	o.p(Stream_reduce(IntStream_mapToObj(IntStream_range(0, int32(len(a))).Parallel(), func(i int32) Double { return BoxOf(a[i]) }), BoxOf(0.5), addBox))
	o.p(Stream_reduce(IntStream_mapToObj(IntStream_range(3, int32(len(a))).Parallel(), func(i int32) []float64 { return []float64{a[i]} }), make([]float64, 1), func(x, y []float64) []float64 { return []float64{x[0] + y[0]} })[0])
	l := Stream_collect(st().Boxed(), Collectors_toList[Double]())
	o.p(spaced(Stream_mapToDouble(List_parallelStream(l), Box_doubleValue[float64]).Sum(), Stream_reduce(Stream_sorted(List_parallelStream(l)), BoxOf(0.0), addBox), Stream_collect(List_stream(l), Collectors_summingDouble(Double.Unbox))))
	o.p(Stream_flatMapToDouble(List_parallelStream(l), func(x Double) *DoubleStream { return DoubleStream_of_doubleArray(x.V, -x.V/3) }).Sum())
	o.p(Stream_mapToDouble(List_stream(l), Double.Unbox).SummaryStatistics())
	b := Array_clone(a)
	Arrays_sort_doubleArray(b)
	o.p(spaced(Arrays_hashCode(b), Arrays_toString(Arrays_stream_doubleArray(b).Limit(9).ToArray())))
	seen := make([]int32, len(a))
	IntStream_range(0, int32(len(a))).Parallel().ForEach(func(i int32) { seen[i]++ })
	o.p(spaced(Arrays_stream_intArray(seen).Sum(), st().Filter(func(x float64) bool { return x > 1 }).Count()))
	if len(a) > 3 {
		a[2] = collInf()
		o.p(spaced(st().Sum(), st().Average()))
		a[3] = collNaN()
		if r.NextBoolean() {
			a[3] = -collInf()
		}
		o.p(spaced(st().Sum(), st().Max()))
	}
}

func sortsCase(r *Random, o *collOut) {
	most := int32(300)
	if r.NextInt(6) == 0 {
		most = 5000
	}
	n := r.NextInt(most)
	runs := r.NextInt(5)
	a := make([]float64, n)
	for i := range n {
		switch k := r.NextInt(40); {
		case k == 0:
			a[i] = collNaN()
		case k == 1:
			a[i] = -1 / collInf()
		case k == 2:
			a[i] = 0
		case k < 9:
			a[i] = float64(r.NextInt(7) - 3)
		case runs > 2:
			a[i] = float64(i/(1+n/runs)*50 + i%(1+n/runs)*(runs%2*2-1))
		default:
			a[i] = r.NextGaussian() * 1e3
		}
	}
	rows := make([][]float64, n)
	for i := range rows {
		rows[i] = []float64{a[i], float64(i)}
	}
	calls := int32(0)
	for how := range int32(4) {
		x := Array_clone(rows)
		cmp := func(u, v []float64) int32 {
			calls++
			switch {
			case how == 0:
				return Double_compare(u[0], v[0])
			case how == 2:
				return D2I(u[0] - v[0])
			case u[0] < v[0]:
				return -1
			case how == 1 || u[0] > v[0]:
				return 1
			}
			return 0
		}
		o.t(func() {
			Arrays_sort_TArray_Comparator(x, cmp)
			h := int32(0)
			for _, y := range x {
				h = 31*h + D2I(y[1])
			}
			o.p(spaced(how, h))
		})
		o.p(calls)
	}
	l := NewArrayList[Double]()
	for _, v := range a {
		l.Add(BoxOf(v))
	}
	Collections_sort_List(l)
	o.p(List_hashCode(l))
	List_sort(l, Collections_reverseOrder[Double]())
	o.p(List_hashCode(l))
	boxes := List_toArray(l, []Double{})
	Arrays_sort_ObjectArray(boxes)
	o.p(Arrays_hashCode(boxes))
	b := Array_clone(a)
	from := int32(0)
	if n != 0 {
		from = r.NextInt(n)
	}
	to := from + r.NextInt(n-from+1)
	Arrays_sort_doubleArray_int_int(b, from, to)
	o.p(Arrays_hashCode(b))
	Arrays_sort_doubleArray(b)
	o.p(Arrays_hashCode(b))
	for range 20 {
		var key float64
		if r.NextInt(3) == 0 || n == 0 {
			key = float64(r.NextInt(400)) - 200
		} else {
			key = a[r.NextInt(n)]
		}
		o.p(Arrays_binarySearch(b, key))
	}
	for range 5 {
		o.p(Collections_binarySearch_List_Object(intList(1, 4, 6, 9), BoxOf(r.NextInt(11))))
	}
}

func textCase(r *Random, o *collOut) {
	neg := -1 / collInf()
	minus2 := byte(254)
	o.p(joined(Arrays_toString([]float64{1, neg, 1e21}), Arrays_toString([]int32{1, -2}), Arrays_toString([]byte{1, minus2}), Arrays_toString([]bool{true}), Arrays_toString[float64](nil)))
	o.p(spaced(Arrays_hashCode([]byte{1, minus2}), Arrays_hashCode([]int64{1 << 40}), Arrays_hashCode([]string{"a", NullString})))
	o.p(spaced(Arrays_equals([]float64{collNaN()}, []float64{collNaN()}), Arrays_equals([]float64{0}, []float64{neg})))
	o.p(spaced(List_equals(Arrays_asList(BoxOf(1.5), BoxOf(2.0), Double{}), Arrays_asList(BoxOf(1.5), BoxOf(2.0), Double{})), List_equals(Arrays_asList(BoxOf(0.0)), Arrays_asList(BoxOf(neg))),
		List_equals(Arrays_asList(BoxOf(int32(1))), Arrays_asList(BoxOf(int64(1))))))
	self := NewArrayList[any]()
	self.Add(self)
	self.Add(1.0)
	self.Add("s")
	self.Add(nil)
	self.Add(Arrays_asList[any](int64(1), true, uint16('c')))
	self.Add(Collections_singletonMap("k", BoxOf(float32(2.5))))
	o.p(self)
	m := NewTreeMap[string, *List[Double]]()
	for range 20 {
		l := Map_computeIfAbsent(m, genStr(r), func(string) *List[Double] { return NewArrayList[Double]() })
		l.Add(BoxOf(r.NextDouble()))
	}
	o.p(spaced(m, Map_hashCode(m)))
	o.p(spaced(Map_equals(NewHashMap_Map(m), m), Set_equals(NewTreeSet_Collection(Map_keySet(m)), NewHashSet_Collection(Map_keySet(m))), NewTreeMap_Map(m).Size()))
	l := NewArrayList_Collection(Map_keySet(m))
	length := func(s string) Integer { return BoxOf(String_length(s)) }
	List_sort(l, Comparator_thenComparing_Comparator(Comparator_comparing_Function(length), Comparator_reverseOrder[string]()))
	o.p(l)
	List_sort(l, Comparator_reversed(Comparator_comparingInt(String_hashCode)))
	o.p(joined(l, Collections_max(l), Collections_min_Collection_Comparator(l, Comparator_comparing_Function(length)), Collections_frequency(l, "k1")))
	Collections_rotate(l, 3)
	o.p(l)
}
