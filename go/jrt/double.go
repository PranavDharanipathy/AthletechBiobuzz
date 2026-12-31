package jrt

import (
	"math"
	"strconv"
	"strings"
	"unicode"
)

const (
	Double_MAX_VALUE  = math.MaxFloat64
	Double_MIN_VALUE  = 4.9e-324
	Double_MIN_NORMAL = 2.2250738585072014e-308
	Float_MAX_VALUE   = float32(math.MaxFloat32)
	Integer_MIN_VALUE = int32(math.MinInt32)
	Integer_MAX_VALUE = int32(math.MaxInt32)
	Long_MIN_VALUE    = int64(math.MinInt64)
	Long_MAX_VALUE    = int64(math.MaxInt64)
)

var (
	Double_NaN               = math.Float64frombits(0x7ff8000000000000)
	Double_POSITIVE_INFINITY = math.Inf(1)
	Double_NEGATIVE_INFINITY = math.Inf(-1)
	Float_NaN                = math.Float32frombits(0x7fc00000)
)

func Double_isNaN(x float64) bool            { return x != x }
func Double_isInfinite(x float64) bool       { return x > math.MaxFloat64 || x < -math.MaxFloat64 }
func Double_isFinite(x float64) bool         { return math.Abs(x) <= math.MaxFloat64 }
func Double_valueOf(x float64) Double        { return BoxOf(x) }
func Double_valueOf_double(x float64) Double { return BoxOf(x) }
func Double_valueOf_String(s string) Double  { return BoxOf(Double_parseDouble(s)) }
func Double_sum(a, b float64) float64        { return a + b }
func Double_max(a, b float64) float64        { return Math_max_double_double(a, b) }
func Double_min(a, b float64) float64        { return Math_min_double_double(a, b) }

func Double_doubleToLongBits(x float64) int64 {
	if x != x {
		return 0x7ff8000000000000
	}
	return int64(math.Float64bits(x))
}

func Double_doubleToRawLongBits(x float64) int64 { return int64(math.Float64bits(x)) }
func Double_longBitsToDouble(b int64) float64    { return math.Float64frombits(uint64(b)) }

func Double_hashCode(x float64) int32 {
	b := uint64(Double_doubleToLongBits(x))
	return int32(b ^ b>>32)
}

func Double_compare(a, b float64) int32 {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	x, y := Double_doubleToLongBits(a), Double_doubleToLongBits(b)
	if x == y {
		return 0
	}
	if x < y {
		return -1
	}
	return 1
}

func Double_toString(x float64) string {
	var a [32]byte
	return string(AppendDouble(a[:0], x))
}

func Float_toString(x float32) string {
	var a [32]byte
	return string(appendFloat(a[:0], x))
}

func Float_isNaN(x float32) bool        { return x != x }
func Float_valueOf(x float32) Float     { return BoxOf(x) }
func Float_parseFloat(s string) float32 { return float32(parseFP(s, 32)) }

func AppendDouble(b []byte, x float64) []byte {
	if x > -1e7 && x < 1e7 {
		// whole and one-decimal numbers are most of what gets printed
		if n := int64(x); float64(n) == x && (n != 0 || math.Float64bits(x) == 0) {
			b = strconv.AppendInt(b, n, 10)
			return append(b, '.', '0')
		}
		// n/10^4 that rounds to x: nothing else this short does, so these are the shortest digits
		if a := math.Abs(x); a >= 1e-3 {
			if n := uint64(float64(a*1e4) + 0.5); float64(n)/1e4 == a {
				if x < 0 {
					b = append(b, '-')
				}
				b = strconv.AppendUint(b, n/10000, 10)
				f := n % 10000
				b = append(b, '.', byte('0'+f/1000), byte('0'+f/100%10), byte('0'+f/10%10), byte('0'+f%10))
				for b[len(b)-1] == '0' {
					b = b[:len(b)-1]
				}
				return b
			}
		}
	}
	return appendFP(b, x, 64)
}

func appendFloat(b []byte, x float32) []byte { return appendFP(b, float64(x), 32) }

func appendFP(b []byte, x float64, size int) []byte {
	switch {
	case x != x:
		return append(b, "NaN"...)
	case x > math.MaxFloat64:
		return append(b, "Infinity"...)
	case x < -math.MaxFloat64:
		return append(b, "-Infinity"...)
	case x == 0:
		if math.Signbit(x) {
			b = append(b, '-')
		}
		return append(b, "0.0"...)
	}
	if x < 0 {
		b = append(b, '-')
		x = -x
	}
	var t [24]byte
	d, e := shortest(t[:0], x, size)
	switch {
	case e >= 0 && e < 7:
		for i := 0; i <= e; i++ {
			if i < len(d) {
				b = append(b, d[i])
			} else {
				b = append(b, '0')
			}
		}
		b = append(b, '.')
		if len(d) <= e+1 {
			return append(b, '0')
		}
		return append(b, d[e+1:]...)
	case e < 0 && e >= -3:
		b = append(b, '0', '.')
		for i := -1; i > e; i-- {
			b = append(b, '0')
		}
		return append(b, d...)
	}
	b = append(b, d[0], '.')
	if len(d) == 1 {
		b = append(b, '0')
	} else {
		b = append(b, d[1:]...)
	}
	b = append(b, 'E')
	return strconv.AppendInt(b, int64(e), 10)
}

// JDK 19+'s decimal: digits d (no trailing zeros), x = d[0].d[1:] * 10^e. x > 0, finite
func shortest(t []byte, x float64, size int) ([]byte, int) {
	s := strconv.AppendFloat(t, x, 'e', -1, size)
	if s[1] == 'e' && (x < 1e-300 || size == 32) {
		// Java compares 2-digit decimals when 1 digit would do; only matters where doubles are sparse
		s = strconv.AppendFloat(t, x, 'e', 1, size)
	}
	i := len(s) - 1
	e, m := 0, 1
	for ; s[i] >= '0' && s[i] <= '9'; i-- {
		e += int(s[i]-'0') * m
		m *= 10
	}
	if s[i] == '-' {
		e = -e
	}
	if s[1] == '.' {
		s[1] = s[0]
		s = s[1 : i-1]
	} else {
		s = s[:i-1]
	}
	for len(s) > 1 && s[len(s)-1] == '0' {
		s = s[:len(s)-1]
	}
	return s, e
}

func throwNumber(s string) {
	panic(newThrowable(NumberFormatException_class, "For input string: \""+s+"\"", nil))
}

func Double_parseDouble(s string) float64 { return parseFP(s, 64) }

func parseFP(in string, size int) float64 {
	nn(in)
	s := String_trim(in)
	if s == "" {
		panic(newThrowable(NumberFormatException_class, "empty String", nil))
	}
	c := s
	if c[0] == '+' || c[0] == '-' {
		c = c[1:]
	}
	switch c {
	case "NaN":
		return Double_NaN
	case "Infinity":
		if s[0] == '-' {
			return math.Inf(-1)
		}
		return math.Inf(1)
	case "":
		throwNumber(in)
	}
	hex := len(c) > 1 && c[0] == '0' && c[1]|32 == 'x'
	if l := c[len(c)-1] | 32; (l == 'd' || l == 'f') && (!hex || strings.ContainsAny(c, "pP")) {
		s, c = s[:len(s)-1], c[:len(c)-1]
	}
	for i, points := 0, 0; i < len(c) && (c[i] == '.' || asciiDigit(rune(c[i])) || hex && (i == 1 || hexOf(rune(c[i])) >= 0)); i++ {
		if c[i] == '.' {
			if points++; points > 1 {
				panic(newThrowable(NumberFormatException_class, "multiple points", nil))
			}
		}
	}
	digits := false
	for i := 0; i < len(c); i++ {
		b := c[i]
		switch {
		case b >= '0' && b <= '9':
			digits = true
		case b == '.', b|32 == 'e', b == '+', b == '-':
		case hex && (b|32 >= 'a' && b|32 <= 'f' || b|32 == 'x' || b|32 == 'p'):
		default:
			throwNumber(in)
		}
	}
	if !digits {
		throwNumber(in)
	}
	v, err := strconv.ParseFloat(s, size)
	if err != nil {
		if e, ok := err.(*strconv.NumError); !ok || e.Err != strconv.ErrRange {
			throwNumber(in)
		}
	}
	return v
}

// Integer, Long

func Integer_valueOf(x int32) Integer         { return BoxOf(x) }
func Integer_valueOf_int(x int32) Integer     { return BoxOf(x) }
func Integer_valueOf_String(s string) Integer { return BoxOf(Integer_parseInt_String(s)) }
func Integer_toString(x int32) string         { return strconv.Itoa(int(x)) }
func Integer_toString_int_int(x, radix int32) string {
	if radix < 2 || radix > 36 {
		radix = 10
	}
	return strconv.FormatInt(int64(x), int(radix))
}
func Integer_toHexString(x int32) string     { return strconv.FormatUint(uint64(uint32(x)), 16) }
func Integer_toBinaryString(x int32) string  { return strconv.FormatUint(uint64(uint32(x)), 2) }
func Integer_sum(a, b int32) int32           { return a + b }
func Integer_max(a, b int32) int32           { return max(a, b) }
func Integer_min(a, b int32) int32           { return min(a, b) }
func Integer_compare(a, b int32) int32       { return cmpOrdered(a, b) }
func Integer_hashCode(a int32) int32         { return a }
func Integer_signum(a int32) int32           { return cmpOrdered(a, 0) }
func Integer_parseInt_String(s string) int32 { return int32(parseInteger(s, 10, 32)) }
func Integer_parseInt_String_int(s string, radix int32) int32 {
	return int32(parseInteger(s, radix, 32))
}

func Long_valueOf(x int64) Long       { return BoxOf(x) }
func Long_valueOf_long(x int64) Long  { return BoxOf(x) }
func Long_toString(x int64) string    { return strconv.FormatInt(x, 10) }
func Long_toHexString(x int64) string { return strconv.FormatUint(uint64(x), 16) }
func Long_compare(a, b int64) int32   { return cmpOrdered(a, b) }
func Long_hashCode(x int64) int32     { return int32(x ^ int64(uint64(x)>>32)) }
func Long_parseLong(s string) int64   { return parseInteger(s, 10, 64) }
func Long_sum(a, b int64) int64       { return a + b }
func Long_max(a, b int64) int64       { return max(a, b) }
func Long_min(a, b int64) int64       { return min(a, b) }
func Long_parseLong_String_int(s string, radix int32) int64 {
	return parseInteger(s, radix, 64)
}

func parseInteger(s string, radix int32, size int) int64 {
	if s == NullString {
		panic(newThrowable(NumberFormatException_class, "Cannot parse null string: null", nil))
	}
	if radix < 2 || radix > 36 {
		which := " less than Character.MIN_RADIX"
		if radix > 36 {
			which = " greater than Character.MAX_RADIX"
		}
		panic(newThrowable(NumberFormatException_class, "radix "+Str_int(radix)+which, nil))
	}
	d := s
	if !isASCII(d) {
		d = plainDigits(d)
	}
	v, err := strconv.ParseInt(d, int(radix), size)
	if err != nil || strings.IndexByte(d, '_') >= 0 {
		m := "For input string: \"" + s + "\""
		if radix != 10 {
			m += " under radix " + Str_int(radix)
		}
		panic(newThrowable(NumberFormatException_class, m, nil))
	}
	return v
}

// Character.digit takes any script's digits
func plainDigits(s string) string {
	b := make([]byte, 0, len(s))
	for i, w := 0, 0; i < len(s); i += w {
		var r rune
		r, w = decode(s[i:])
		v, ok := digitValue(r)
		switch {
		case r < 0x80 || !ok:
			b = append(b, s[i:i+w]...)
		case v < 10:
			b = append(b, byte('0'+v))
		default:
			b = append(b, byte('a'+v-10))
		}
	}
	return bstr(b)
}

func digitValue(r rune) (int, bool) {
	switch {
	case r >= '0' && r <= '9':
		return int(r - '0'), true
	case r|32 >= 'a' && r|32 <= 'z':
		return int(r|32-'a') + 10, true
	case r >= 0xFF21 && r <= 0xFF3A:
		return int(r-0xFF21) + 10, true
	case r >= 0xFF41 && r <= 0xFF5A:
		return int(r-0xFF41) + 10, true
	case r < 0x80 || !unicode.Is(unicode.Nd, r):
		return 0, false
	}
	// every script's ten digits are in a row
	z := r
	for z > r-9 && unicode.Is(unicode.Nd, z-1) {
		z--
	}
	if d := int(r - z); r < 0x1D7CE || r > 0x1D7FF {
		return d, true
	}
	return int(r-0x1D7CE) % 10, true
}

func Character_digit(c uint16, radix int32) int32 {
	if d, ok := digitValue(rune(c)); ok && int32(d) < radix {
		return int32(d)
	}
	return -1
}

func float32frombits(b uint32) float32 { return math.Float32frombits(b) }
