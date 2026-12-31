package jrt

import "math"

// (int) x and friends: truncate, saturate, NaN = 0
func D2I(x float64) int32 {
	if x > -2147483649 && x < 2147483648 {
		return int32(x)
	}
	return d2iSlow(x)
}

func d2iSlow(x float64) int32 {
	switch {
	case x != x:
		return 0
	case x < 0:
		return math.MinInt32
	}
	return math.MaxInt32
}

func D2L(x float64) int64 {
	if x >= -9223372036854775808 && x < 9223372036854775808 {
		return int64(x)
	}
	return d2lSlow(x)
}

func d2lSlow(x float64) int64 {
	switch {
	case x != x:
		return 0
	case x < 0:
		return math.MinInt64
	}
	return math.MaxInt64
}

func F2I(x float32) int32        { return D2I(float64(x)) }
func F2L(x float32) int64        { return D2L(float64(x)) }
func D2C(x float64) uint16       { return uint16(D2I(x)) }
func D2S(x float64) int16        { return int16(D2I(x)) }
func D2B(x float64) byte         { return byte(D2I(x)) }
func F2C(x float32) uint16       { return uint16(F2I(x)) }
func Shl_int(a, n int32) int32   { return a << (uint32(n) & 31) }
func Shr_int(a, n int32) int32   { return a >> (uint32(n) & 31) }
func Ushr_int(a, n int32) int32  { return int32(uint32(a) >> (uint32(n) & 31)) }
func Shl_long(a, n int64) int64  { return a << (uint64(n) & 63) }
func Shr_long(a, n int64) int64  { return a >> (uint64(n) & 63) }
func Ushr_long(a, n int64) int64 { return int64(uint64(a) >> (uint64(n) & 63)) }

func Mod_float(a, b float32) float32 { return float32(Mod_double(float64(a), float64(b))) }
func Div_int(a, b int32) int32       { return a / b }

// new T[n], a negative n is Java's exception
func NewArray[T any](n int32) []T {
	if n < 0 {
		panic(newThrowable(NegativeArraySizeException_class, Integer_toString(n), nil))
	}
	return make([]T, n)
}

// array element with Java's exact exception text (Go's own panic is fine too, Caught turns it into the same class)
func Idx[T any](a []T, i int32) *T {
	if uint32(i) >= uint32(len(a)) {
		throwIndex(a == nil, i, int32(len(a)))
	}
	return &a[i]
}

func throwIndex(null bool, i, n int32) {
	if null {
		throwNull()
	}
	panic(newThrowable(ArrayIndexOutOfBoundsException_class, "Index "+Integer_toString(i)+" out of bounds for length "+Integer_toString(n), nil))
}
