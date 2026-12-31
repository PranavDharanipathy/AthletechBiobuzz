package jrt

import "math"

// bit for bit java.lang.StrictMath (fdlibm). float64(a*b) keeps arm64 from fusing it with the next +.

const (
	Math_PI = 3.141592653589793
	Math_E  = 2.718281828459045

	signBit = 1 << 63
	absMask = signBit - 1
)

func bitsOf(x float64) uint64   { return math.Float64bits(x) }
func fromBits(b uint64) float64 { return math.Float64frombits(b) }
func hiWord(x float64) int32    { return int32(math.Float64bits(x) >> 32) }
func loWord(x float64) uint32   { return uint32(math.Float64bits(x)) }
func words(hi int32, lo uint32) float64 {
	return math.Float64frombits(uint64(uint32(hi))<<32 | uint64(lo))
}
func clearLow(x float64) float64 { return math.Float64frombits(math.Float64bits(x) &^ 0xffffffff) }
func addExp(x float64, k int32) float64 {
	return math.Float64frombits(math.Float64bits(x) + uint64(int64(k))<<52)
}

func Math_abs_double(x float64) float64 { return math.Abs(x) }
func Math_abs_float(x float32) float32  { return math.Float32frombits(math.Float32bits(x) &^ (1 << 31)) }

func Math_abs_int(x int32) int32 {
	if x < 0 {
		return -x
	}
	return x
}

func Math_abs_long(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

func Math_max_double_double(a, b float64) float64 {
	if a > b {
		return a
	}
	if b > a {
		return b
	}
	return maxSlow(a, b)
}

func maxSlow(a, b float64) float64 {
	if a != a {
		return a
	}
	if b != b {
		return b
	}
	// equal: only +0 and -0 differ
	return fromBits(bitsOf(a) & bitsOf(b))
}

func Math_min_double_double(a, b float64) float64 {
	if a < b {
		return a
	}
	if b < a {
		return b
	}
	return minSlow(a, b)
}

func minSlow(a, b float64) float64 {
	if a != a {
		return a
	}
	if b != b {
		return b
	}
	return fromBits(bitsOf(a) | bitsOf(b))
}

func Math_max_float_float(a, b float32) float32 { return max(a, b) }
func Math_min_float_float(a, b float32) float32 { return min(a, b) }
func Math_max_int_int(a, b int32) int32         { return max(a, b) }
func Math_min_int_int(a, b int32) int32         { return min(a, b) }
func Math_max_long_long(a, b int64) int64       { return max(a, b) }
func Math_min_long_long(a, b int64) int64       { return min(a, b) }

func Math_sqrt(x float64) float64  { return math.Sqrt(x) }
func Math_floor(x float64) float64 { return math.Floor(x) }
func Math_ceil(x float64) float64  { return math.Ceil(x) }
func Math_rint(x float64) float64  { return math.RoundToEven(x) }

// floor(x + 1/2) exactly, saturating, NaN = 0
func Math_round(x float64) int64 {
	if x > -4503599627370496 && x < 4503599627370496 {
		n := int64(x)
		d := x - float64(n)
		if d >= 0.5 {
			return n + 1
		}
		if d < -0.5 {
			return n - 1
		}
		return n
	}
	return D2L(x)
}

func Math_round_double(x float64) int64 { return Math_round(x) }
func Math_round_float(x float32) int32 {
	r := Math_round(float64(x))
	return int32(max(math.MinInt32, min(math.MaxInt32, r)))
}

func Math_signum(x float64) float64 {
	if x > 0 {
		return 1
	}
	if x < 0 {
		return -1
	}
	return x
}

func Math_copySign(x, sign float64) float64 {
	return fromBits(bitsOf(x)&absMask | bitsOf(sign)&signBit)
}

func Math_toRadians(deg float64) float64 { return float64(deg * 0.017453292519943295) }
func Math_toDegrees(rad float64) float64 { return float64(rad * 57.29577951308232) }

func Math_ulp(x float64) float64 {
	x = math.Abs(x)
	if x != x || x > math.MaxFloat64 {
		return x
	}
	if x == math.MaxFloat64 {
		return x - math.Nextafter(x, 0)
	}
	return math.Nextafter(x, math.Inf(1)) - x
}

func Math_floorMod_int_int(a, b int32) int32 {
	m := a % b
	if m != 0 && (m < 0) != (b < 0) {
		m += b
	}
	return m
}

func Math_floorDiv_int_int(a, b int32) int32 {
	q := a / b
	if (a < 0) != (b < 0) && q*b != a {
		q--
	}
	return q
}

func Math_floorMod_long_long(a, b int64) int64 {
	m := a % b
	if m != 0 && (m < 0) != (b < 0) {
		m += b
	}
	return m
}

func Math_floorDiv_long_long(a, b int64) int64 {
	q := a / b
	if (a < 0) != (b < 0) && q*b != a {
		q--
	}
	return q
}

func FastMath_sqrt(x float64) float64 { return math.Sqrt(x) }
