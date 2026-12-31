package jrt

import (
	"math"
	"strconv"
	"unsafe"
)

// org.junit.Assert and Assume, messages exactly JUnit 4.13.2's

func funcPC(f func()) uintptr { return **(**uintptr)(unsafe.Pointer(&f)) }

func Assert_fail()                { panic(newThrowable(AssertionError_class, NullString, nil)) }
func Assert_fail_String(m string) { panic(NewAssertionError_String(m)) }
func Assert_assertTrue(ok bool)   { Assert_assertTrue_boolean(ok) }
func Assert_assertFalse(bad bool) { Assert_assertFalse_boolean(bad) }
func Assert_assertNotNull(x any)  { Assert_assertNotNull_Object(x) }
func Assert_assertNull(x any)     { Assert_assertNull_Object(x) }
func Assert_assertSame(a, b any)  { Assert_assertSame_Object_Object(a, b) }

func Assert_assertTrue_boolean(ok bool) {
	if !ok {
		Assert_fail()
	}
}

func Assert_assertTrue_String_boolean(m string, ok bool) {
	if !ok {
		Assert_fail_String(m)
	}
}

func Assert_assertFalse_boolean(bad bool) {
	if bad {
		Assert_fail()
	}
}

func Assert_assertFalse_String_boolean(m string, bad bool) {
	if bad {
		Assert_fail_String(m)
	}
}

func Assert_assertNotNull_Object(x any) { Assert_assertNotNull_String_Object(NullString, x) }
func Assert_assertNotNull_String_Object(m string, x any) {
	Assert_assertTrue_String_boolean(m, !IsNull(x))
}
func Assert_assertNull_Object(x any) { Assert_assertNull_String_Object(NullString, x) }

func Assert_assertNull_String_Object(m string, x any) {
	if !IsNull(x) {
		Assert_fail_String(lead(m) + "expected null, but was:<" + ToString(x) + ">")
	}
}

func lead(m string) string {
	if m == NullString {
		return ""
	}
	return m + " "
}

func Assert_assertSame_Object_Object(a, b any) {
	Assert_assertSame_String_Object_Object(NullString, a, b)
}

func Assert_assertSame_String_Object_Object(m string, a, b any) {
	if !Same(a, b) {
		Assert_fail_String(lead(m) + "expected same:<" + ToString(a) + "> was not:<" + ToString(b) + ">")
	}
}

func Assert_assertNotSame_Object_Object(a, b any) {
	Assert_assertNotSame_String_Object_Object(NullString, a, b)
}

func Assert_assertNotSame_String_Object_Object(m string, a, b any) {
	if Same(a, b) {
		Assert_fail_String(lead(m) + "expected not same")
	}
}

func Assert_assertEquals_Object_Object(a, b any) {
	Assert_assertEquals_String_Object_Object(NullString, a, b)
}

func Assert_assertEquals_String_Object_Object(m string, a, b any) {
	a, b = Obj(a), Obj(b)
	if Equals(a, b) {
		return
	}
	s, ok := a.(string)
	t, ok2 := b.(string)
	if ok && ok2 {
		panic(newThrowable(ComparisonFailure_class, compact(m, s, t), nil))
	}
	notEqual(m, a, b)
}

func notEqual(m string, a, b any) { Assert_fail_String(assertText(m, a, b)) }

func assertText(m string, a, b any) string {
	s := ""
	if m != NullString && m != "" {
		s = m + " "
	}
	x, y := ToString(a), ToString(b)
	if x == y {
		return s + "expected: " + classAndValue(a, x) + " but was: " + classAndValue(b, y)
	}
	return s + "expected:<" + x + "> but was:<" + y + ">"
}

func classAndValue(x any, s string) string {
	if IsNull(x) {
		return "null<" + s + ">"
	}
	return ClassName(x) + "<" + s + ">"
}

// ComparisonFailure: what the two have in common at each end is cut to 20 chars
func compact(m, a, b string) string {
	const context = 20
	u, v := toUTF16(a), toUTF16(b)
	pre, end := 0, 0
	for n := min(len(u), len(v)); pre < n && u[pre] == v[pre]; {
		pre++
	}
	for n := min(len(u), len(v)) - pre; end < n && u[len(u)-1-end] == v[len(v)-1-end]; {
		end++
	}
	head, tail := "", ""
	if pre > context {
		head = "..." + fromUTF16(u[pre-context:pre])
	} else {
		head = fromUTF16(u[:pre])
	}
	if t := u[len(u)-end:]; end > context {
		tail = fromUTF16(t[:context]) + "..."
	} else {
		tail = fromUTF16(t)
	}
	return assertText(m, head+"["+fromUTF16(u[pre:len(u)-end])+"]"+tail, head+"["+fromUTF16(v[pre:len(v)-end])+"]"+tail)
}

func Assert_assertEquals_long_long(a, b int64) {
	if a != b {
		notEqual(NullString, a, b)
	}
}

func Assert_assertEquals_String_long_long(m string, a, b int64) {
	if a != b {
		notEqual(m, a, b)
	}
}

func differ(a, b, delta float64) bool {
	return !(a == b && a != 0) && Double_compare(a, b) != 0 && !(math.Abs(a-b) <= delta)
}

func Assert_assertEquals_double_double_double(a, b, delta float64) {
	if differ(a, b, delta) {
		notEqual(NullString, a, b)
	}
}

func Assert_assertEquals_String_double_double_double(m string, a, b, delta float64) {
	if differ(a, b, delta) {
		notEqual(m, a, b)
	}
}

func differ32(a, b, delta float32) bool {
	x, y := math.Float32bits(a), math.Float32bits(b)
	return x != y && !(a != a && b != b) && !(max(a-b, b-a) <= delta)
}

func Assert_assertEquals_float_float_float(a, b, delta float32) {
	if differ32(a, b, delta) {
		notEqual(NullString, a, b)
	}
}

func Assert_assertEquals_String_float_float_float(m string, a, b, delta float32) {
	if differ32(a, b, delta) {
		notEqual(m, a, b)
	}
}

func Assert_assertEquals_double_double(a, b float64) {
	Assert_fail_String("Use assertEquals(expected, actual, delta) to compare floating-point numbers")
}

func unequal(m string, x any) {
	s := "Values should be different. "
	if m != NullString {
		s = m + ". "
	}
	Assert_fail_String(s + "Actual: " + ToString(x))
}

func Assert_assertNotEquals_Object_Object(a, b any) {
	Assert_assertNotEquals_String_Object_Object(NullString, a, b)
}

func Assert_assertNotEquals_String_Object_Object(m string, a, b any) {
	if Equals(a, b) {
		unequal(m, b)
	}
}

func Assert_assertNotEquals_long_long(a, b int64) {
	Assert_assertNotEquals_String_long_long(NullString, a, b)
}

func Assert_assertNotEquals_String_long_long(m string, a, b int64) {
	if a == b {
		unequal(m, b)
	}
}

func Assert_assertNotEquals_double_double_double(a, b, delta float64) {
	Assert_assertNotEquals_String_double_double_double(NullString, a, b, delta)
}

func Assert_assertNotEquals_String_double_double_double(m string, a, b, delta float64) {
	if !differ(a, b, delta) {
		unequal(m, b)
	}
}

func arrays[T any](m string, a, b []T, same func(x, y T) bool) {
	if a == nil && b == nil || len(a) > 0 && len(a) == len(b) && &a[0] == &b[0] {
		return
	}
	if m = lead(m); m != "" {
		m = m[:len(m)-1] + ": "
	}
	switch {
	case a == nil:
		Assert_fail_String(m + "expected array was null")
	case b == nil:
		Assert_fail_String(m + "actual array was null")
	}
	sizes := ""
	if len(a) != len(b) {
		sizes = m + "array lengths differed, expected.length=" + strconv.Itoa(len(a)) + " actual.length=" + strconv.Itoa(len(b)) + "; "
		m = sizes
	}
	for i := range max(len(a), len(b)) {
		var x, y any
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if i < len(a) && i < len(b) && same(a[i], b[i]) {
			continue
		}
		x, y = signedByte(x), signedByte(y)
		x, y = Obj(x), Obj(y)
		text := assertText("", x, y)
		if s, ok := x.(string); ok {
			if t, ok := y.(string); ok {
				text = compact("", s, t)
			}
		}
		switch {
		case i >= len(a):
			text = "expected:<end of array> but was:<" + ToString(y) + ">" //the short one has no element there
		case i >= len(b):
			text = "expected:<" + ToString(x) + "> but was:<end of array>"
		}
		panic(newThrowable(ArrayComparisonFailure_class, m+"arrays first differed at element ["+strconv.Itoa(i)+"]; "+text, nil))
	}
}

func signedByte(x any) any {
	if b, ok := x.(byte); ok {
		return int8(b)
	}
	return x
}

func eq[T comparable](x, y T) bool { return x == y }

func Assert_assertArrayEquals_doubleArray_doubleArray_double(a, b []float64, delta float64) {
	Assert_assertArrayEquals_String_doubleArray_doubleArray_double(NullString, a, b, delta)
}

func Assert_assertArrayEquals_String_doubleArray_doubleArray_double(m string, a, b []float64, delta float64) {
	arrays(m, a, b, func(x, y float64) bool { return !differ(x, y, delta) })
}

func Assert_assertArrayEquals_intArray_intArray(a, b []int32) { arrays(NullString, a, b, eq[int32]) }
func Assert_assertArrayEquals_String_intArray_intArray(m string, a, b []int32) {
	arrays(m, a, b, eq[int32])
}
func Assert_assertArrayEquals_longArray_longArray(a, b []int64) { arrays(NullString, a, b, eq[int64]) }
func Assert_assertArrayEquals_byteArray_byteArray(a, b []byte) {
	arrays(NullString, a, b, eq[byte])
}
func Assert_assertArrayEquals_ObjectArray_ObjectArray[T any](a, b []T) {
	arrays(NullString, a, b, func(x, y T) bool { return Equals(x, y) })
}
func Assert_assertArrayEquals_String_ObjectArray_ObjectArray[T any](m string, a, b []T) {
	arrays(m, a, b, func(x, y T) bool { return Equals(x, y) })
}
func Assert_assertArrayEquals_booleanArray_booleanArray(a, b []bool) {
	arrays(NullString, a, b, eq[bool])
}

func Assume_assumeTrue_boolean(ok bool) {
	if !ok {
		panic(NewAssumptionViolatedException_String("got: <false>, expected: is <true>"))
	}
}

func Assume_assumeTrue_String_boolean(m string, ok bool) {
	if !ok {
		panic(NewAssumptionViolatedException_String(m))
	}
}

func Assume_assumeFalse_boolean(bad bool) { Assume_assumeTrue_boolean(!bad) }
func Assume_assumeFalse_String_boolean(m string, bad bool) {
	Assume_assumeTrue_String_boolean(m, !bad)
}

func Assume_assumeNotNull(xs ...any) {
	for _, x := range xs {
		if IsNull(x) {
			panic(NewAssumptionViolatedException_String("got: null, expected: every item is not null"))
		}
	}
}
