package jrt

import (
	"bufio"
	"fmt"
	"hash/fnv"
	"os"
	"strconv"
	"strings"
	"testing"
)

// testdata/CollsProbe.java is the same cases on the JVM, testdata/colls.java.txt what it printed (JDK 25). JRT_CASE="name seed" prints a case's text here,
// java CollsProbe name seed there

type collOut struct{ strings.Builder }

func (o *collOut) p(x any) { o.WriteString(ToString(x)); o.WriteByte('\n') }

func (o *collOut) t(f func()) {
	if e := Try(f); e != nil {
		o.p(e)
	}
}

func joined(xs ...any) string {
	var b strings.Builder
	for _, x := range xs {
		b.WriteString(ToString(x))
	}
	return b.String()
}

func spaced(xs ...any) string {
	s := make([]string, len(xs))
	for i, x := range xs {
		s[i] = ToString(x)
	}
	return strings.Join(s, " ")
}

type testKind struct{ Enum }

var testKinds = func() (k []*testKind) {
	for i, n := range []string{"A", "B", "C", "D", "E", "F"} {
		k = append(k, &testKind{NewEnum(n, int32(i))})
	}
	return
}()

type testKey struct{ a, b int32 }

func (k *testKey) HashCode() int32 { return k.a % 5 }
func (k *testKey) Equals(o any) bool {
	x, ok := o.(*testKey)
	return ok && *x == *k
}
func (k *testKey) CompareTo(o *testKey) int32 {
	if k.a != o.a {
		return cmpOrdered(k.a, o.a)
	}
	return cmpOrdered(k.b, o.b)
}
func (k *testKey) ToString() string { return fmt.Sprintf("%d/%d", k.a, k.b) }

func genStr(r *Random) string { return "k" + Str_int(r.NextInt(300)) }
func genWords(r *Random) string {
	s := ""
	for n := 1 + r.NextInt(6); n > 0; n-- {
		s += []string{"Aa", "BB", "C#"}[r.NextInt(3)]
	}
	return s
}
func genNull(r *Random) string {
	if r.NextInt(12) == 0 {
		return NullString
	}
	return genWords(r)
}
func genInt(r *Random) Integer { return BoxOf(r.NextInt(2000) - 1000) }
func genFar(r *Random) Integer { return BoxOf(r.NextInt(400) * 65537) }
func genDouble(r *Random) Double {
	switch k := r.NextInt(300); k {
	case 0:
		return BoxOf(collNaN())
	case 1:
		return BoxOf(-1 / collInf())
	case 2:
		return BoxOf(collInf())
	default:
		return BoxOf(float64(k-100) / 8)
	}
}
func genLong(r *Random) Long    { return BoxOf(int64(r.NextInt(500)) * 4294967297) }
func genOwn(r *Random) *testKey { a := r.NextInt(12); return &testKey{a, r.NextInt(30)} }

func collInf() float64 { x := 1e308; return x * 10 }
func collNaN() float64 { return collInf() - collInf() }

var cases = map[string]func(r *Random, o *collOut){}

func addCases[K any](name string, g func(*Random) K, sorted bool) {
	add := func(kind string, f func(r *Random, o *collOut)) { cases[kind+"_"+name] = f }
	add("hash", func(r *Random, o *collOut) { mapCase(r, o, g, NewHashMap[K, Integer]()) })
	add("hashcap", func(r *Random, o *collOut) { mapCase(r, o, g, NewHashMap_int[K, Integer](r.NextInt(200))) })
	add("linked", func(r *Random, o *collOut) { mapCase(r, o, g, NewLinkedHashMap[K, Integer]()) })
	add("set", func(r *Random, o *collOut) { setCase(r, o, g, NewHashSet[K]()) })
	add("linkedset", func(r *Random, o *collOut) { setCase(r, o, g, NewLinkedHashSet[K]()) })
	add("list", func(r *Random, o *collOut) { listCase(r, o, g) })
	if sorted {
		add("tree", func(r *Random, o *collOut) { mapCase(r, o, g, NewTreeMap[K, Integer]()) })
		add("treeback", func(r *Random, o *collOut) {
			mapCase(r, o, g, NewTreeMap_Comparator[K, Integer](Collections_reverseOrder[K]()))
		})
		add("treeset", func(r *Random, o *collOut) { setCase(r, o, g, NewTreeSet[K]()) })
	}
}

func init() {
	addCases("str", genStr, true)
	addCases("words", genWords, true)
	addCases("null", genNull, false)
	addCases("int", genInt, true)
	addCases("far", genFar, true)
	addCases("double", genDouble, true)
	addCases("long", genLong, true)
	addCases("own", genOwn, true)
	cases["errors"] = errorsCase
	cases["laziness"] = lazinessCase
	cases["sums"] = sumsCase
	cases["sorts"] = sortsCase
	cases["deque"] = dequeCase
	cases["props"] = propsCase
	cases["text"] = textCase
	cases["big"] = func(_ *Random, o *collOut) {
		o.p(IntStream_range(0, 1<<24+12345).Parallel().MapToDouble(func(i int32) float64 { return 1 / float64(i+1) }).Reduce_double_DoubleBinaryOperator(0, addTwo))
	}
}

func caseText(name string, seed int) string {
	var o collOut
	cases[name](NewRandom(int64(seed)*7919+int64(String_hashCode(name))), &o)
	return o.String()
}

func TestCollectionsJava(t *testing.T) {
	if c := strings.Fields(os.Getenv("JRT_CASE")); len(c) == 2 {
		n, _ := strconv.Atoi(c[1])
		fmt.Print(caseText(c[0], n))
		return
	}
	file := "testdata/colls.java.txt"
	if x := os.Getenv("JRT_COLLS"); x != "" { //a longer run of CollsProbe
		file = x
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	type line struct {
		name string
		seed int
		want string
	}
	var lines []line
	for s := bufio.NewScanner(f); s.Scan(); {
		w := strings.SplitN(s.Text(), " ", 3)
		n, _ := strconv.Atoi(w[1])
		lines = append(lines, line{w[0], n, w[2]})
	}
	if len(lines) < 4000 {
		t.Fatal("only", len(lines), "cases in the file")
	}
	bad := map[string][]int{}
	got := make([]string, len(lines))
	inParallel(len(lines), func(i int) {
		if e := Try(func() {
			s := caseText(lines[i].name, lines[i].seed)
			h := fnv.New64a()
			h.Write([]byte(s))
			got[i] = fmt.Sprintf("%d %x", String_length(s), h.Sum64())
		}); e != nil {
			got[i] = e.StackTrace()
		}
	})
	for i, l := range lines {
		if got[i] != l.want {
			if bad[l.name] == nil && strings.Contains(got[i], "\n") {
				t.Log(l.name, l.seed, got[i])
			}
			bad[l.name] = append(bad[l.name], l.seed)
		}
	}
	for n, s := range bad {
		t.Errorf("%s: %d cases differ from Java, seeds %v", n, len(s), s[:min(len(s), 8)])
	}
}
