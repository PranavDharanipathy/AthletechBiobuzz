package jrt

import (
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func want(t *testing.T, got, want any) {
	t.Helper()
	if ToString(got) != ToString(want) {
		t.Errorf("got %s, want %s", ToString(got), ToString(want))
	}
}

func throws(t *testing.T, text string, f func()) {
	t.Helper()
	if e := Try(f); e == nil || e.ToString() != text {
		t.Errorf("got %v, want %s", e, text)
	}
}

// what Json.java does: nested maps and lists behind Object, asked for as List<?> and Map<?, ?>
func TestWildcards(t *testing.T) {
	m := NewLinkedHashMap[string, any]()
	m.Put("d", 1.5)
	m.Put("l", Arrays_asList[any]("x", nil, int32(3)))
	m.Put("m", Collections_singletonMap("k", BoxOf(2.0)))
	m.Put("s", NewHashSet_Collection(Arrays_asList("e")))
	m.Put("a", Arrays_asList(BoxOf(1.0), Double{}))
	kinds := ""
	for e := range Map_entrySet(m).All() {
		v := e.GetValue()
		kinds += joined(e.GetKey(), List_is(v), Map_is(v), Set_is(v), Collection_is(v), " ")
	}
	want(t, kinds, "dfalsefalsefalsefalse ltruefalsefalsetrue mfalsetruefalsefalse sfalsefalsetruetrue atruefalsefalsetrue ")
	want(t, List_is(nil), false)
	want(t, List_is((*List[string])(nil)), false)

	w := List_wild(m.Get("a"))
	want(t, w.Get(0) == any(1.0), true)
	want(t, w.Get(1) == nil, true)
	k := Map_wild(m.Get("m"))
	want(t, k.Get("k") == any(2.0), true)
	want(t, k.Get(int32(1)) == nil, true)
	want(t, k.ContainsKey("k"), true)
	want(t, k, "{k=2.0}")
	want(t, Map_equals(k, m.Get("m")), true)

	src := NewHashMap[string, Double]()
	src.Put("a", BoxOf(1.0))
	live := Map_cast[string, any](src)
	want(t, live.Get("a") == any(1.0), true)
	live.Put("b", 2.0)
	want(t, src.Get("b"), 2.0)
	for e := range Map_entrySet(live).All() {
		Entry_setValue(e, 7.0)
	}
	want(t, src, "{a=7.0, b=7.0}")
	want(t, Map_remove(live, "a"), 7.0)
	want(t, src.Size(), int32(1))
	want(t, Map_cast[string, Double](any(src)) == src, true)
	want(t, List_cast[string](Arrays_asList[any]("p", "q")).Get(1), "q")
	if e := Try(func() { List_cast[Double](Arrays_asList[any]("p")).Get(0) }); !e.Is(ClassCastException_class) {
		t.Error(e)
	}
	if e := Try(func() { Map_wild("text") }); !e.Is(ClassCastException_class) {
		t.Error(e)
	}
	v := List_view(Arrays_asList("a", "bb"), func(s string) Integer { return BoxOf(String_length(s)) })
	want(t, v, "[1, 2]")
	want(t, Collections_max(v), int32(2))
}

func TestSetAsCollection(t *testing.T) {
	s := NewTreeSet_Collection(Arrays_asList("b", "a", "c"))
	c := Set_asCollection(s)
	want(t, c, "[a, b, c]")
	want(t, List_remove_Object(c, "b"), true)
	want(t, s, "[a, c]")
	want(t, strings.Join(List_toArray(c, []string{}), "+"), "a+c")
	throws(t, "java.lang.UnsupportedOperationException", func() { c.Add("z") })
	want(t, List_is(c), false)
	want(t, EnumSet_of_Enum_Enum(testKinds[3], testKinds[1]), "[B, D]")
}

func TestParallelIsParallel(t *testing.T) {
	if runtime.GOMAXPROCS(0) < 2 {
		t.Skip("one thread")
	}
	var both sync.WaitGroup
	both.Add(2)
	IntStream_range(0, 2).Parallel().ForEach(func(int32) { both.Done(); both.Wait() }) //hangs unless two run at once
	var sum atomic.Int64
	IntStream_range(0, 1000).Parallel().ForEach(func(i int32) {
		IntStream_range(0, 10).Parallel().ForEach(func(j int32) { sum.Add(int64(i * j)) })
	})
	want(t, sum.Load(), int64(499500*45))
	for range 200 {
		throws(t, "java.lang.IllegalStateException: 3", func() {
			IntStream_range(0, 64).Parallel().ForEach(func(i int32) {
				if i == 3 || i > 40 {
					ThrowNew(IllegalStateException_class, Str_int(i))
				}
			})
		})
	}
	var b strings.Builder
	CaptureOut(&b, func() {
		IntStream_range(0, 100).Parallel().ForEach(func(int32) { System_out.Println_String("x") })
	})
	want(t, int32(strings.Count(b.String(), "x")), int32(100))
}

func TestSortDoublesLikeCompare(t *testing.T) {
	r := NewRandom(5)
	for _, n := range []int{0, 1, 2, 24, 25, 255, 256, 257, 4000} {
		for range 40 {
			a := make([]float64, n)
			for i := range a {
				a[i] = math.Float64frombits(uint64(r.NextLong()))
				if r.NextInt(4) == 0 {
					a[i] = []float64{0, math.Copysign(0, -1), math.NaN(), math.Inf(1), math.Inf(-1), 1, -1}[r.NextInt(7)]
				}
			}
			b := slices.Clone(a)
			slices.SortStableFunc(b, func(x, y float64) int { return int(Double_compare(x, y)) })
			Arrays_sort_doubleArray(a)
			for i := range a {
				if Double_doubleToLongBits(a[i]) != Double_doubleToLongBits(b[i]) {
					t.Fatal(n, i, a[i], b[i])
				}
			}
		}
	}
}

func TestNamesForOverloads(t *testing.T) {
	want(t, Arrays_deepToString([][]float64{{1, 2}, nil, {}}), "[[1.0, 2.0], null, []]")
	b := []byte{3, 200, 0, 127}
	Arrays_sort_byteArray(b)
	want(t, Arrays_toString_byteArray(b), "[-56, 0, 3, 127]")
	want(t, List_toArray_IntFunction(Arrays_asList("a"), func(n int32) []string { return make([]string, n) })[0], "a")
	m := NewTreeMap[string, Integer]()
	m.Put("b", BoxOf(int32(1)))
	m.Put("a", BoxOf(int32(2)))
	want(t, Stream_collect(Stream_sorted_Comparator(Set_stream(Map_entrySet(m)), Entry_comparingByValue[string, Integer]()), Collectors_toList[*Entry[string, Integer]]()), "[b=1, a=2]")
	want(t, Map_replace_Object_Object_Object(m, "a", BoxOf(int32(2)), BoxOf(int32(9))), true)
	want(t, m, "{a=9, b=1}")
}

var benchSum float64

func BenchmarkListLoop(b *testing.B) {
	l := NewArrayList[Double]()
	for i := range 1000 {
		l.Add(BoxOf(float64(i)))
	}
	b.Run("get", func(b *testing.B) {
		for b.Loop() {
			for i := int32(0); i < l.Size(); i++ {
				benchSum += l.Get(i).Unbox()
			}
		}
	})
	b.Run("each", func(b *testing.B) {
		for b.Loop() {
			for x := range l.All() {
				benchSum += x.Unbox()
			}
		}
	})
	b.Run("stream", func(b *testing.B) {
		for b.Loop() {
			benchSum += Stream_mapToDouble(List_stream(l), Double.Unbox).Sum()
		}
	})
	b.Run("toArray", func(b *testing.B) {
		for b.Loop() {
			benchSum += Stream_mapToDouble(List_stream(l), Double.Unbox).ToArray()[5]
		}
	})
	b.Run("add", func(b *testing.B) {
		for b.Loop() {
			c := NewArrayList[Double]()
			for i := range 1000 {
				c.Add(BoxOf(float64(i)))
			}
		}
	})
}

func BenchmarkMap(b *testing.B) {
	keys := make([]string, 200)
	m := NewHashMap[string, Integer]()
	for i := range keys {
		keys[i] = "flywheel.gate." + Str_int(int32(i))
		m.Put(keys[i], BoxOf(int32(i)))
	}
	b.Run("get", func(b *testing.B) {
		i := 0
		for b.Loop() {
			benchSum += float64(m.Get(keys[i%200]).V)
			i++
		}
	})
	b.Run("fill", func(b *testing.B) {
		for b.Loop() {
			c := NewHashMap[string, Integer]()
			for _, k := range keys {
				c.Put(k, Integer{})
			}
		}
	})
	b.Run("each", func(b *testing.B) {
		for b.Loop() {
			for e := range Map_entrySet(m).All() {
				benchSum += float64(e.GetValue().V)
			}
		}
	})
}

func BenchmarkSortDoubles(b *testing.B) {
	r := NewRandom(1)
	a := make([]float64, 5000)
	for i := range a {
		a[i] = r.NextGaussian()
	}
	c := make([]float64, len(a))
	for b.Loop() {
		copy(c, a)
		Arrays_sort_doubleArray(c)
	}
}
