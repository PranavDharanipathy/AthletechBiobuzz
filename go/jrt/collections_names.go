package jrt

import (
	"reflect"
	"strings"
)

// the translator's names for overloads that aren't in jdk-go.tsv yet: name + erased parameter types, as the declaring class lists them

func List_add_Object[T any](l *List[T], x T) bool              { return l.Add(x) }
func List_remove_int[T any](l *List[T], i int32) T             { return List_remove(l, i) }
func List_addAll_Collection[T any](l *List[T], c Coll[T]) bool { return List_addAll(l, c) }

func List_toArray_ObjectArray[U, T any](l *List[T], out []U) []U { return List_toArray(l, out) }
func Set_toArray_ObjectArray[U, T any](s *Set[T], out []U) []U   { return Set_toArray(s, out) }
func List_toArray_IntFunction[U, T any](l *List[T], f IntFunction[[]U]) []U {
	return List_toArray(l, f(0))
}

func Map_remove_Object[K, V any](m *Map[K, V], k K) V              { return Map_remove(m, k) }
func Map_replace_Object_Object[K, V any](m *Map[K, V], k K, v V) V { return Map_replace(m, k, v) }
func Map_replace_Object_Object_Object[K, V any](m *Map[K, V], k K, old, v V) bool {
	writable(m.ro)
	e := entry(m, k)
	if e == nil || !eqFor[V]()(e.val, old) {
		return false
	}
	Entry_setValue(e, v)
	return true
}

func NewHashMap_int_float[K, V any](n int32, _ float32) *Map[K, V] { return NewHashMap_int[K, V](n) }
func NewLinkedHashSet_int[T any](n int32) *Set[T] {
	s := NewLinkedHashSet[T]()
	s.h.c.capacity(n)
	return s
}

type SimpleEntry[K, V any] = Entry[K, V]

func NewSimpleEntry_Object_Object[K, V any](k K, v V) *Entry[K, V] { return NewSimpleEntry(k, v) }

func Entry_comparingByKey[K, V any]() Comparator[*Entry[K, V]] {
	return Map_Entry_comparingByKey[K, V]()
}
func Entry_comparingByValue[K, V any]() Comparator[*Entry[K, V]] {
	return Map_Entry_comparingByValue[K, V]()
}
func Entry_comparingByKey_Comparator[K, V any](c Comparator[K]) Comparator[*Entry[K, V]] {
	needFunc(c == nil)
	return func(a, b *Entry[K, V]) int32 { return c(a.key, b.key) }
}
func Entry_comparingByValue_Comparator[K, V any](c Comparator[V]) Comparator[*Entry[K, V]] {
	needFunc(c == nil)
	return func(a, b *Entry[K, V]) int32 { return c(a.val, b.val) }
}

func Comparator_thenComparing_Function_Comparator[T, U any](c Comparator[T], f Function[T, U], d Comparator[U]) Comparator[T] {
	return Comparator_thenComparing_Comparator(c, Comparator_comparing_Function_Comparator(f, d))
}

// EnumSet: ordinal order, the class isn't needed (allOf and range would need the constants)
func EnumSet_noneOf[T any](_ any) *Set[T] {
	return sortedSetOf(newEnumTable[T](entriesFor[T, struct{}]()))
}

func enumSet[T any](x ...T) *Set[T] {
	s := EnumSet_noneOf[T](nil)
	for _, e := range x {
		s.Add(e)
	}
	return s
}

func EnumSet_of_Enum[T any](a T) *Set[T]                         { return enumSet(a) }
func EnumSet_of_Enum_Enum[T any](a, b T) *Set[T]                 { return enumSet(a, b) }
func EnumSet_of_Enum_Enum_Enum[T any](a, b, c T) *Set[T]         { return enumSet(a, b, c) }
func EnumSet_of_Enum_Enum_Enum_Enum[T any](a, b, c, d T) *Set[T] { return enumSet(a, b, c, d) }
func EnumSet_of_Enum_EnumArray[T any](a T, more ...T) *Set[T] {
	return enumSet(append([]T{a}, more...)...)
}
func EnumSet_copyOf_Collection[T any](c Coll[T]) *Set[T] { return enumSet(collect(c)...) }
func EnumSet_copyOf_EnumSet[T any](c *Set[T]) *Set[T]    { return enumSet(collect(c)...) }

func Arrays_copyOf_doubleArray_int(a []float64, n int32) []float64 { return Arrays_copyOf(a, n) }
func Arrays_copyOf_floatArray_int(a []float32, n int32) []float32  { return Arrays_copyOf(a, n) }
func Arrays_copyOf_intArray_int(a []int32, n int32) []int32        { return Arrays_copyOf(a, n) }
func Arrays_copyOf_longArray_int(a []int64, n int32) []int64       { return Arrays_copyOf(a, n) }
func Arrays_copyOf_byteArray_int(a []byte, n int32) []byte         { return Arrays_copyOf(a, n) }
func Arrays_copyOf_charArray_int(a []uint16, n int32) []uint16     { return Arrays_copyOf(a, n) }
func Arrays_copyOf_booleanArray_int(a []bool, n int32) []bool      { return Arrays_copyOf(a, n) }
func Arrays_copyOf_ObjectArray_int[T any](a []T, n int32) []T      { return Arrays_copyOf(a, n) }

func Arrays_copyOfRange_doubleArray_int_int(a []float64, i, j int32) []float64 {
	return Arrays_copyOfRange(a, i, j)
}
func Arrays_copyOfRange_floatArray_int_int(a []float32, i, j int32) []float32 {
	return Arrays_copyOfRange(a, i, j)
}
func Arrays_copyOfRange_intArray_int_int(a []int32, i, j int32) []int32 {
	return Arrays_copyOfRange(a, i, j)
}
func Arrays_copyOfRange_longArray_int_int(a []int64, i, j int32) []int64 {
	return Arrays_copyOfRange(a, i, j)
}
func Arrays_copyOfRange_byteArray_int_int(a []byte, i, j int32) []byte {
	return Arrays_copyOfRange(a, i, j)
}
func Arrays_copyOfRange_charArray_int_int(a []uint16, i, j int32) []uint16 {
	return Arrays_copyOfRange(a, i, j)
}
func Arrays_copyOfRange_booleanArray_int_int(a []bool, i, j int32) []bool {
	return Arrays_copyOfRange(a, i, j)
}
func Arrays_copyOfRange_ObjectArray_int_int[T any](a []T, i, j int32) []T {
	return Arrays_copyOfRange(a, i, j)
}

func Arrays_equals_doubleArray_doubleArray(a, b []float64) bool  { return Arrays_equals(a, b) }
func Arrays_equals_floatArray_floatArray(a, b []float32) bool    { return Arrays_equals(a, b) }
func Arrays_equals_intArray_intArray(a, b []int32) bool          { return Arrays_equals(a, b) }
func Arrays_equals_longArray_longArray(a, b []int64) bool        { return Arrays_equals(a, b) }
func Arrays_equals_byteArray_byteArray(a, b []byte) bool         { return Arrays_equals(a, b) }
func Arrays_equals_charArray_charArray(a, b []uint16) bool       { return Arrays_equals(a, b) }
func Arrays_equals_booleanArray_booleanArray(a, b []bool) bool   { return Arrays_equals(a, b) }
func Arrays_equals_ObjectArray_ObjectArray[T any](a, b []T) bool { return Arrays_equals(a, b) }

func Arrays_hashCode_doubleArray(a []float64) int32  { return Arrays_hashCode(a) }
func Arrays_hashCode_floatArray(a []float32) int32   { return Arrays_hashCode(a) }
func Arrays_hashCode_intArray(a []int32) int32       { return Arrays_hashCode(a) }
func Arrays_hashCode_longArray(a []int64) int32      { return Arrays_hashCode(a) }
func Arrays_hashCode_byteArray(a []byte) int32       { return Arrays_hashCode(a) }
func Arrays_hashCode_booleanArray(a []bool) int32    { return Arrays_hashCode(a) }
func Arrays_hashCode_ObjectArray[T any](a []T) int32 { return Arrays_hashCode(a) }

func Arrays_toString_doubleArray(a []float64) string  { return Arrays_toString(a) }
func Arrays_toString_floatArray(a []float32) string   { return Arrays_toString(a) }
func Arrays_toString_intArray(a []int32) string       { return Arrays_toString(a) }
func Arrays_toString_longArray(a []int64) string      { return Arrays_toString(a) }
func Arrays_toString_shortArray(a []int16) string     { return Arrays_toString(a) }
func Arrays_toString_byteArray(a []byte) string       { return Arrays_toString(a) }
func Arrays_toString_charArray(a []uint16) string     { return Arrays_toString(a) }
func Arrays_toString_booleanArray(a []bool) string    { return Arrays_toString(a) }
func Arrays_toString_ObjectArray[T any](a []T) string { return Arrays_toString(a) }

func Arrays_fill_ObjectArray_int_int_Object[T any](a []T, from, to int32, x T) {
	fill(rangeOf(a, from, to), x)
}
func Arrays_fill_longArray_int_int_long(a []int64, from, to int32, x int64) {
	fill(rangeOf(a, from, to), x)
}
func Arrays_fill_floatArray_int_int_float(a []float32, from, to int32, x float32) {
	fill(rangeOf(a, from, to), x)
}
func Arrays_fill_booleanArray_int_int_boolean(a []bool, from, to int32, x bool) {
	fill(rangeOf(a, from, to), x)
}

func Arrays_sort_ObjectArray_int_int[T any](a []T, from, to int32) {
	sortObjects(rangeOf(a, from, to), nil)
}
func Arrays_sort_ObjectArray_int_int_Comparator[T any](a []T, from, to int32, c Comparator[T]) {
	sortObjects(rangeOf(a, from, to), c)
}
func Arrays_sort_byteArray(a []byte) {
	for i, x := range needArray(a) {
		a[i] = x ^ 0x80
	}
	var n [256]int
	for _, x := range a {
		n[x]++
	}
	i := 0
	for v, k := range n {
		fill(a[i:i+k], byte(v)^0x80)
		i += k
	}
}

func Arrays_stream_ObjectArray_int_int[T any](a []T, from, to int32) *Stream[T] {
	return Arrays_stream_TArray_int_int(a, from, to)
}

func Arrays_setAll_ObjectArray_IntFunction[T any](a []T, f IntFunction[T]) {
	Arrays_setAll_TArray_IntFunction(a, f)
}
func Arrays_setAll_intArray_IntUnaryOperator(a []int32, f IntUnaryOperator) {
	needFunc(f == nil)
	for i := range needArray(a) {
		a[i] = f(int32(i))
	}
}

func Arrays_binarySearch_ObjectArray_Object[T any](a []T, key T) int32 {
	return Collections_binarySearch_List_Object(newList(needArray(a)), key)
}
func Arrays_binarySearch_ObjectArray_Object_Comparator[T any](a []T, key T, c Comparator[T]) int32 {
	return Collections_binarySearch_List_Object_Comparator(newList(needArray(a)), key, c)
}

// double[][] and deeper
func Arrays_deepToString[T any](a []T) string { return deepText(reflect.ValueOf(a)) }

func deepText(v reflect.Value) string {
	if v.Kind() == reflect.Interface {
		v = v.Elem()
	}
	if !v.IsValid() {
		return "null"
	}
	if v.Kind() != reflect.Slice {
		return ToString(v.Interface())
	}
	if v.IsNil() {
		return "null"
	}
	if b, ok := v.Interface().([]byte); ok {
		return Arrays_toString(b)
	}
	s := make([]string, v.Len())
	for i := range s {
		s[i] = deepText(v.Index(i))
	}
	return "[" + strings.Join(s, ", ") + "]"
}
