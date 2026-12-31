package jrt

import (
	"bytes"
	"math"
	"slices"
	"strconv"
	"unsafe"
)

func Arrays_asList[T any](a ...T) *List[T] {
	if a == nil {
		a = []T{}
	}
	return &List[T]{a: a, fixed: fixedSize}
}

func Arrays_sort_TArray_Comparator[T any](a []T, c Comparator[T]) { sortObjects(needArray(a), c) }
func Arrays_sort_ObjectArray[T any](a []T)                        { sortObjects(needArray(a), nil) }

func Arrays_sort_TArray_int_int_Comparator[T any](a []T, from, to int32, c Comparator[T]) {
	sortObjects(rangeOf(a, from, to), c)
}

func needArray[T any](a []T) []T {
	if a == nil {
		throwNull()
	}
	return a
}

func rangeOf[T any](a []T, from, to int32) []T {
	needArray(a)
	switch {
	case from > to:
		ThrowNew(IllegalArgumentException_class, "fromIndex("+Integer_toString(from)+") > toIndex("+Integer_toString(to)+")")
	case from < 0:
		ThrowNew(ArrayIndexOutOfBoundsException_class, "Array index out of range: "+Integer_toString(from))
	case int(to) > len(a):
		ThrowNew(ArrayIndexOutOfBoundsException_class, "Array index out of range: "+Integer_toString(to))
	}
	return a[from:to]
}

func Arrays_sort_doubleArray(a []float64) { sortDoubles(needArray(a)) }
func Arrays_sort_doubleArray_int_int(a []float64, from, to int32) {
	sortDoubles(rangeOf(a, from, to))
}
func Arrays_sort_intArray(a []int32)                         { slices.Sort(needArray(a)) }
func Arrays_sort_intArray_int_int(a []int32, from, to int32) { slices.Sort(rangeOf(a, from, to)) }
func Arrays_sort_longArray(a []int64)                        { slices.Sort(needArray(a)) }
func Arrays_sort_longArray_int_int(a []int64, from, to int32) {
	slices.Sort(rangeOf(a, from, to))
}

func Arrays_sort_floatArray(a []float32) {
	slices.SortFunc(needArray(a), func(x, y float32) int { return int(Double_compare(float64(x), float64(y))) })
}

const radixFrom = 256

// -0.0 < 0.0, NaN last: as integers, whose order is the same once the negative ones are turned round
func sortDoubles(a []float64) {
	n := len(a)
	for i := n - 1; i >= 0; i-- {
		if a[i] != a[i] {
			n--
			a[i], a[n] = a[n], a[i]
		}
	}
	a = a[:n]
	if n < 2 {
		return
	}
	if n <= 24 {
		for i := 1; i < n; i++ {
			x := a[i]
			j := i - 1
			for ; j >= 0 && (a[j] > x || a[j] == x && x == 0 && math.Signbit(x) && !math.Signbit(a[j])); j-- {
				a[j+1] = a[j]
			}
			a[j+1] = x
		}
		return
	}
	k := unsafe.Slice((*int64)(unsafe.Pointer(&a[0])), n)
	up := true
	for i, x := range k {
		k[i] = x ^ int64(uint64(x>>63)>>1)
		up = up && (i == 0 || k[i-1] <= k[i])
	}
	if !up {
		if n < radixFrom {
			slices.Sort(k)
		} else {
			radixSort(k)
		}
	}
	for i, x := range k {
		k[i] = x ^ int64(uint64(x>>63)>>1)
	}
}

func radixSort(k []int64) {
	var count [8][256]int32
	for _, x := range k {
		u := uint64(x) ^ 1<<63
		count[0][byte(u)]++
		count[1][byte(u>>8)]++
		count[2][byte(u>>16)]++
		count[3][byte(u>>24)]++
		count[4][byte(u>>32)]++
		count[5][byte(u>>40)]++
		count[6][byte(u>>48)]++
		count[7][byte(u>>56)]++
	}
	src, dst := k, make([]int64, len(k))
	for p := range count {
		c := &count[p]
		shift := uint(p * 8)
		if int(c[byte((uint64(src[0])^1<<63)>>shift)]) == len(k) {
			continue
		}
		at := int32(0)
		for i, n := range c {
			c[i] = at
			at += n
		}
		for _, x := range src {
			b := byte((uint64(x) ^ 1<<63) >> shift)
			dst[c[b]] = x
			c[b]++
		}
		src, dst = dst, src
	}
	if &src[0] != &k[0] {
		copy(k, src)
	}
}

func Arrays_stream_TArray[T any](a []T) *Stream[T] {
	return sliceStream(needArray(a))
}

func Arrays_stream_doubleArray(a []float64) *DoubleStream {
	return &DoubleStream{Arrays_stream_TArray(a)}
}
func Arrays_stream_intArray(a []int32) *IntStream   { return &IntStream{Arrays_stream_TArray(a)} }
func Arrays_stream_longArray(a []int64) *LongStream { return &LongStream{Arrays_stream_TArray(a)} }

func Arrays_stream_doubleArray_int_int(a []float64, from, to int32) *DoubleStream {
	streamRange(len(needArray(a)), from, to)
	return Arrays_stream_doubleArray(a[from:to:to])
}

func Arrays_stream_TArray_int_int[T any](a []T, from, to int32) *Stream[T] {
	streamRange(len(needArray(a)), from, to)
	return Arrays_stream_TArray(a[from:to:to])
}

func streamRange(n int, from, to int32) {
	switch {
	case from > to:
		ThrowNew(ArrayIndexOutOfBoundsException_class, "origin("+Integer_toString(from)+") > fence("+Integer_toString(to)+")")
	case from < 0:
		ThrowNew(ArrayIndexOutOfBoundsException_class, "Array index out of range: "+Integer_toString(from))
	case int(to) > n:
		ThrowNew(ArrayIndexOutOfBoundsException_class, "Array index out of range: "+Integer_toString(to))
	}
}

func Arrays_binarySearch_doubleArray_double(a []float64, key float64) int32 {
	lo, hi := int32(0), int32(len(needArray(a)))-1
	for lo <= hi {
		m := int32(uint32(lo+hi) >> 1)
		x := a[m]
		if x < key {
			lo = m + 1
		} else if x > key {
			hi = m - 1
		} else {
			p, q := Double_doubleToLongBits(x), Double_doubleToLongBits(key)
			if p == q {
				return m
			} else if p < q {
				lo = m + 1
			} else {
				hi = m - 1
			}
		}
	}
	return -(lo + 1)
}

// the table's plain name: only double[] is searched
func Arrays_binarySearch(a []float64, key float64) int32 {
	return Arrays_binarySearch_doubleArray_double(a, key)
}

func Arrays_binarySearch_intArray_int(a []int32, key int32) int32   { return searchOrdered(a, key) }
func Arrays_binarySearch_longArray_long(a []int64, key int64) int32 { return searchOrdered(a, key) }

func searchOrdered[T int32 | int64](a []T, key T) int32 {
	lo, hi := int32(0), int32(len(needArray(a)))-1
	for lo <= hi {
		m := int32(uint32(lo+hi) >> 1)
		if a[m] < key {
			lo = m + 1
		} else if a[m] > key {
			hi = m - 1
		} else {
			return m
		}
	}
	return -(lo + 1)
}

func Arrays_copyOf[T any](a []T, n int32) []T {
	needArray(a)
	if n < 0 {
		ThrowNew(NegativeArraySizeException_class, Integer_toString(n))
	}
	b := make([]T, n)
	k := copy(b, a)
	fillNull(b[k:])
	return b
}

func fillNull[T any](b []T) {
	if s, ok := any(b).([]string); ok {
		for i := range s {
			s[i] = NullString
		}
	}
}

func Arrays_copyOfRange[T any](a []T, from, to int32) []T {
	n := to - from
	if n < 0 {
		ThrowNew(IllegalArgumentException_class, Integer_toString(from)+" > "+Integer_toString(to))
	}
	needArray(a)
	if from < 0 || int(from) > len(a) {
		throwCopyRange(a, from, to)
	}
	b := make([]T, n)
	k := copy(b, a[from:])
	fillNull(b[k:])
	return b
}

func throwCopyRange[T any](a []T, from, to int32) {
	kind := "object array"
	switch any(a).(type) {
	case []float64:
		kind = "double"
	case []float32:
		kind = "float"
	case []int32:
		kind = "int"
	case []int64:
		kind = "long"
	case []int16:
		kind = "short"
	case []uint16:
		kind = "char"
	case []byte:
		kind = "byte"
	case []bool:
		kind = "boolean"
	}
	m := "arraycopy: length " + strconv.Itoa(len(a)-int(from)) + " is negative"
	if from < 0 {
		m = "arraycopy: source index " + strconv.Itoa(int(from)) + " out of bounds for " + kind + "[" + strconv.Itoa(len(a)) + "]"
	}
	ThrowNew(ArrayIndexOutOfBoundsException_class, m)
}

func Arrays_equals[T any](a, b []T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if len(a) != len(b) {
		return false
	}
	switch x := any(a).(type) {
	case []byte:
		return bytes.Equal(x, any(b).([]byte))
	case []int32:
		return slices.Equal(x, any(b).([]int32))
	case []int64:
		return slices.Equal(x, any(b).([]int64))
	case []string:
		return slices.Equal(x, any(b).([]string))
	case []float64:
		y := any(b).([]float64)
		for i := range x {
			if Double_doubleToLongBits(x[i]) != Double_doubleToLongBits(y[i]) {
				return false
			}
		}
		return true
	}
	eq := eqFor[T]()
	for i := range a {
		if !eq(a[i], b[i]) {
			return false
		}
	}
	return true
}

func fill[T any](a []T, x T) {
	needArray(a)
	for i := range a {
		a[i] = x
	}
}

func Arrays_fill_doubleArray_double(a []float64, x float64) { fill(a, x) }
func Arrays_fill_floatArray_float(a []float32, x float32)   { fill(a, x) }
func Arrays_fill_intArray_int(a []int32, x int32)           { fill(a, x) }
func Arrays_fill_longArray_long(a []int64, x int64)         { fill(a, x) }
func Arrays_fill_byteArray_byte(a []byte, x byte)           { fill(a, x) }
func Arrays_fill_charArray_char(a []uint16, x uint16)       { fill(a, x) }
func Arrays_fill_booleanArray_boolean(a []bool, x bool)     { fill(a, x) }
func Arrays_fill_ObjectArray_Object[T any](a []T, x T)      { fill(a, x) }

func Arrays_fill_doubleArray_int_int_double(a []float64, from, to int32, x float64) {
	fill(rangeOf(a, from, to), x)
}
func Arrays_fill_intArray_int_int_int(a []int32, from, to, x int32) { fill(rangeOf(a, from, to), x) }

func Arrays_setAll_doubleArray_IntToDoubleFunction(a []float64, f IntToDoubleFunction) {
	needFunc(f == nil)
	for i := range needArray(a) {
		a[i] = f(int32(i))
	}
}

func Arrays_setAll_TArray_IntFunction[T any](a []T, f IntFunction[T]) {
	needFunc(f == nil)
	for i := range needArray(a) {
		a[i] = f(int32(i))
	}
}

func Arrays_toString[T any](a []T) string {
	if a == nil {
		return "null"
	}
	b := []byte{'['}
	for i := range a {
		if i > 0 {
			b = append(b, ", "...)
		}
		if t, ok := any(a).([]byte); ok {
			b = strconv.AppendInt(b, int64(int8(t[i])), 10)
		} else {
			b = append(b, ToString(a[i])...)
		}
	}
	return string(append(b, ']'))
}

func Arrays_hashCode[T any](a []T) int32 {
	if a == nil {
		return 0
	}
	h := int32(1)
	if t, ok := any(a).([]byte); ok {
		for _, x := range t {
			h = 31*h + int32(int8(x))
		}
		return h
	}
	hash := hashFor[T]()
	for _, x := range a {
		h = 31*h + hash(x)
	}
	return h
}
