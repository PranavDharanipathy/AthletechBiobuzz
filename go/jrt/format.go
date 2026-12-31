package jrt

import (
	"math"
	"strconv"
	"strings"
)

// java.util.Formatter (JDK 25): String.format and printf

func String_format_String_Array(f string, a ...any) string {
	var t [160]byte
	return string(AppendFormat(t[:0], f, a))
}

func String_format_Locale_String_Array(l *Locale, f string, a ...any) string {
	var t [160]byte
	return string(AppendFormat(t[:0], f, a))
}

func String_formatted(f string, a ...any) string { return String_format_String_Array(f, a...) }

const (
	fLeft = 1 << iota
	fUpper
	fAlt
	fPlus
	fSpace
	fZero
	fGroup
	fParen
	fPrevious
)

var (
	formatIndex_class = NewThrowableClass("java.util.IllegalFormatArgumentIndexException", IllegalFormatException_class)
	codePoint_class   = NewThrowableClass("java.util.IllegalFormatCodePointException", IllegalFormatException_class)
)

type spec struct {
	index, width, prec int
	flags              int
	conv               byte
}

func AppendFormat(b []byte, f string, a []any) []byte {
	nn(f)
	last, next := -1, -1
	for i := 0; i < len(f); {
		n := strings.IndexByte(f[i:], '%')
		if n < 0 {
			return append(b, f[i:]...)
		}
		b = append(b, f[i:i+n]...)
		s, j := parseSpec(f, i+n+1)
		i = j
		switch s.conv {
		case 'n':
			b = append(b, lineSep()...)
			continue
		case '%':
			b = s.justify(append(b, '%'), len(b))
			continue
		}
		switch {
		case s.index < 0:
		case s.index == 0:
			next++
			last = next
		default:
			last = s.index - 1
		}
		if last < 0 || last >= len(a) {
			failFormat(f, i, MissingFormatArgumentException_class, "Format specifier '"+s.text()+"'")
		}
		if s.conv == 'c' || s.flags&(fAlt|fParen|fSpace|fPlus) != 0 {
			parseRest(f, i) // these can still throw while printing
		}
		var ok bool
		if b, ok = s.print(b, a[last]); !ok {
			failFormat(f, i, IllegalFormatConversionException_class, string(rune(s.conv))+" != "+ClassName(Obj(a[last])))
		}
	}
	return b
}

// Java parses the whole format first, so a bad specifier further on wins
func failFormat(f string, i int, c *ThrowableClass, m string) {
	parseRest(f, i)
	panic(newThrowable(c, m, nil))
}

func parseRest(f string, i int) {
	for i < len(f) {
		n := strings.IndexByte(f[i:], '%')
		if n < 0 {
			break
		}
		_, i = parseSpec(f, i+n+1)
	}
}

func flagOf(c byte) int {
	switch c {
	case '-':
		return fLeft
	case '#':
		return fAlt
	case '+':
		return fPlus
	case ' ':
		return fSpace
	case '0':
		return fZero
	case ',':
		return fGroup
	case '(':
		return fParen
	case '<':
		return fPrevious
	}
	return 0
}

func flagText(f int) string {
	b := ""
	for i, c := range "-^#+ 0,(<" {
		if f&(1<<i) != 0 {
			b += string(c)
		}
	}
	return b
}

func formatNumber(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*10 + int(s[i]-'0')
		if n > math.MaxInt32 {
			return -1
		}
	}
	return n
}

func digitsFrom(f string, i int) int {
	for i < len(f) && f[i] >= '0' && f[i] <= '9' {
		i++
	}
	return i
}

func throwUnknown(f string, i int) {
	panic(newThrowable(UnknownFormatConversionException_class, "Conversion = '"+f[i:i+1]+"'", nil))
}

func parseSpec(f string, i int) (spec, int) {
	s := spec{width: -1, prec: -1}
	start := i
	if i >= len(f) {
		panic(newThrowable(UnknownFormatConversionException_class, "Conversion = '%'", nil))
	}
	if c := f[i]; c >= 'a' || c >= 'A' && c <= 'Z' || c == '%' {
		s.conversion(f, start, i)
		return s, i + 1
	}
	if j := digitsFrom(f, i); j > i && j < len(f) && f[j] == '$' {
		s.index = formatNumber(f[i:j])
		if s.index <= 0 {
			m := "Illegal format argument index = "
			if s.index < 0 {
				m += "-2147483648"
			} else {
				m += "0"
			}
			panic(newThrowable(formatIndex_class, m, nil))
		}
		i = j + 1
	}
	fi := i
	for i < len(f) && flagOf(f[i]) != 0 {
		i++
	}
	wi := i
	i = digitsFrom(f, i)
	pi := i
	if i+1 < len(f) && f[i] == '.' && f[i+1] >= '0' && f[i+1] <= '9' {
		i = digitsFrom(f, i+1)
	}
	if i >= len(f) {
		throwUnknown(f, len(f)-1)
	}
	if c := f[i]; !(c|32 >= 'a' && c|32 <= 'z' || c == '%') {
		throwUnknown(f, i)
	}
	for ; fi < wi; fi++ {
		v := flagOf(f[fi])
		if s.flags&v != 0 {
			panic(newThrowable(DuplicateFormatFlagsException_class, "Flags = '"+flagText(v)+"'", nil))
		}
		s.flags |= v
	}
	if s.flags&fPrevious != 0 {
		s.index = -1
	}
	if pi > wi {
		if s.width = formatNumber(f[wi:pi]); s.width < 0 {
			panic(newThrowable(IllegalFormatWidthException_class, "-2147483648", nil))
		}
	}
	if i > pi {
		if s.prec = formatNumber(f[pi+1 : i]); s.prec < 0 {
			panic(newThrowable(IllegalFormatPrecisionException_class, "-2147483648", nil))
		}
	}
	if f[i]|32 == 't' {
		panic(newThrowable(UnsupportedOperationException_class, "jrt: %t dates aren't ported", nil))
	}
	s.conversion(f, start, i)
	s.check()
	return s, i + 1
}

func (s *spec) conversion(f string, start, i int) {
	s.conv = f[i]
	switch s.conv {
	case 'n', '%':
		s.index = -2
	case 'b', 's', 'h', 'c', 'd', 'o', 'x', 'e', 'g', 'f', 'a':
	case 'B', 'S', 'H', 'C', 'X', 'E', 'G', 'A':
		s.conv |= 32
		s.flags |= fUpper
	case 't', 'T':
		panic(newThrowable(UnsupportedOperationException_class, "jrt: %t dates aren't ported", nil))
	default:
		throwUnknown(f, i)
	}
}

func (s *spec) text() string {
	b := "%" + flagText(s.flags&^fUpper)
	if s.index > 0 {
		b += strconv.Itoa(s.index) + "$"
	}
	if s.width != -1 {
		b += strconv.Itoa(s.width)
	}
	if s.prec != -1 {
		b += "." + strconv.Itoa(s.prec)
	}
	c := string(rune(s.conv))
	if s.flags&fUpper != 0 {
		c = strings.ToUpper(c)
	}
	return b + c
}

func (s *spec) bad(flags int) {
	if f := s.flags & flags; f != 0 {
		panic(newThrowable(FormatFlagsConversionMismatchException_class, "Conversion = "+string(rune(s.conv))+", Flags = "+flagText(f), nil))
	}
}

func (s *spec) noPrecision() {
	if s.prec != -1 {
		panic(newThrowable(IllegalFormatPrecisionException_class, strconv.Itoa(s.prec), nil))
	}
}

func (s *spec) needWidth(flags int) {
	if s.width == -1 && s.flags&flags != 0 {
		panic(newThrowable(MissingFormatWidthException_class, s.text(), nil))
	}
}

func (s *spec) throwFlags() {
	panic(newThrowable(IllegalFormatFlagsException_class, "Flags = '"+flagText(s.flags)+"'", nil))
}

func (s *spec) check() {
	switch s.conv {
	case 'b', 's', 'h':
		if s.conv != 's' {
			s.bad(fAlt)
		}
		s.needWidth(fLeft)
		s.bad(fPlus | fSpace | fZero | fGroup | fParen)
	case 'c':
		s.noPrecision()
		s.bad(fAlt | fPlus | fSpace | fZero | fGroup | fParen)
		s.needWidth(fLeft)
	case 'd', 'o', 'x':
		s.checkNumeric()
		s.noPrecision()
		if s.conv == 'd' {
			s.bad(fAlt)
		} else {
			s.bad(fGroup)
		}
	case 'f', 'e', 'g', 'a':
		s.checkNumeric()
		switch s.conv {
		case 'a':
			s.bad(fParen | fGroup)
		case 'e':
			s.bad(fGroup)
		case 'g':
			s.bad(fAlt)
		}
	case '%':
		s.noPrecision()
		if s.flags&^fLeft != 0 {
			s.throwFlags()
		}
		s.needWidth(fLeft)
	case 'n':
		s.noPrecision()
		if s.width != -1 {
			panic(newThrowable(IllegalFormatWidthException_class, strconv.Itoa(s.width), nil))
		}
		if s.flags != 0 {
			s.throwFlags()
		}
	}
}

func (s *spec) checkNumeric() {
	s.needWidth(fLeft | fZero)
	if s.flags&(fPlus|fSpace) == fPlus|fSpace || s.flags&(fLeft|fZero) == fLeft|fZero {
		s.throwFlags()
	}
}

const spaces = "                                                                "

func appendRepeat(b []byte, fill string, n int) []byte {
	for ; n > len(fill); n -= len(fill) {
		b = append(b, fill...)
	}
	if n > 0 {
		b = append(b, fill[:n]...)
	}
	return b
}

func insertRepeat(b []byte, at int, fill string, n int) []byte {
	if n <= 0 {
		return b
	}
	l := len(b)
	b = appendRepeat(b, fill, n)
	copy(b[at+n:], b[at:l])
	appendRepeat(b[:at], fill, n)
	return b
}

// pads what was written from b[at:] on
func (s *spec) justify(b []byte, at int) []byte {
	if s.width == -1 {
		return b
	}
	n := s.width - int(countUnits(bstr(b[at:])))
	if n <= 0 {
		return b
	}
	if s.flags&fLeft != 0 {
		return appendRepeat(b, spaces, n)
	}
	return insertRepeat(b, at, spaces, n)
}

func (s *spec) str(b []byte, t string) []byte {
	if s.prec != -1 && s.prec < len(t) && s.prec < int(u16Len(t)) {
		t = String_substring_int_int(t, 0, int32(s.prec))
	}
	if s.flags&fUpper != 0 {
		t = upper(t)
	}
	return s.justify(append(b, t...), len(b))
}

func (s *spec) print(b []byte, x any) ([]byte, bool) {
	switch v := x.(type) {
	case float64, int32, string:
	case rawer:
		x = v.Raw()
	default:
		x = Obj(x)
	}
	switch s.conv {
	case 'f', 'e', 'g', 'a':
		switch v := x.(type) {
		case float64:
			return s.double(b, v), true
		case float32:
			return s.double(b, float64(v)), true
		case *BigDecimal:
			if s.conv != 'a' {
				return s.decimal(b, v), true
			}
			return b, false
		case nil:
			return s.str(b, "null"), true
		}
		return b, false
	case 's':
		if s.flags&fAlt != 0 {
			s.bad(fAlt)
		}
		if t, ok := x.(string); ok {
			return s.str(b, Str(t)), true
		}
		return s.str(b, ToString(x)), true
	case 'd', 'o', 'x':
		size := 64
		var n int64
		switch v := x.(type) {
		case int32:
			n, size = int64(v), 32
		case int64:
			n = v
		case int16:
			n, size = int64(v), 16
		case int8:
			n, size = int64(v), 8
		case nil:
			return s.str(b, "null"), true
		default:
			return b, false
		}
		return s.integer(b, n, size), true
	case 'b':
		v, ok := x.(bool)
		return s.str(b, strconv.FormatBool(x != nil && (!ok || v))), true
	case 'h':
		if x == nil {
			return s.str(b, "null"), true
		}
		return s.str(b, Integer_toHexString(HashCode(x))), true
	case 'c':
		var r int32
		switch v := x.(type) {
		case nil:
			return s.str(b, "null"), true
		case uint16:
			return s.str(b, Str_char(v)), true
		case int32:
			r = v
		case int16:
			r = int32(v)
		case int8:
			r = int32(v)
		default:
			return b, false
		}
		if r < 0 || r > 0x10FFFF {
			panic(newThrowable(codePoint_class, "Code point = 0x"+Integer_toHexString(r), nil))
		}
		return s.str(b, runeText(r)), true
	}
	return b, false
}

func (s *spec) sign(b []byte, neg bool) []byte {
	switch {
	case !neg && s.flags&fPlus != 0:
		return append(b, '+')
	case !neg && s.flags&fSpace != 0:
		return append(b, ' ')
	case neg && s.flags&fParen != 0:
		return append(b, '(')
	case neg:
		return append(b, '-')
	}
	return b
}

// b[at:] = sign or prefix, digits from b[num:]
func (s *spec) finish(b []byte, at, num int, neg bool) []byte {
	if s.flags&fGroup != 0 {
		b = groupDigits(b, num)
	}
	if neg && s.flags&fParen != 0 {
		b = append(b, ')')
	}
	if s.width == -1 {
		return b
	}
	n := s.width - (len(b) - at)
	switch {
	case n <= 0:
		return b
	case s.flags&fZero != 0:
		return insertRepeat(b, num, "0000000000000000", n)
	case s.flags&fLeft != 0:
		return appendRepeat(b, spaces, n)
	}
	return insertRepeat(b, at, spaces, n)
}

func groupDigits(b []byte, num int) []byte {
	end := num
	for end < len(b) && b[end] >= '0' && b[end] <= '9' {
		end++
	}
	k := (end - num - 1) / 3
	if k <= 0 {
		return b
	}
	b = insertRepeat(b, end, ",,,,,,,,", k)
	w := end + k
	for r := end; k > 0; k-- {
		copy(b[w-3:w], b[r-3:r])
		b[w-4] = ','
		w -= 4
		r -= 3
	}
	return b
}

func (s *spec) integer(b []byte, n int64, size int) []byte {
	at := len(b)
	if s.conv == 'd' {
		b = s.sign(b, n < 0)
		num := len(b)
		u := uint64(n)
		if n < 0 {
			u = -u
		}
		return s.finish(strconv.AppendUint(b, u, 10), at, num, n < 0)
	}
	s.bad(fParen | fSpace | fPlus)
	u := uint64(n)
	if size < 64 {
		u &= 1<<size - 1
	}
	if s.conv == 'o' {
		if s.flags&fAlt != 0 {
			b = append(b, '0')
		}
		return s.finish(strconv.AppendUint(b, u, 8), at, len(b), false)
	}
	up := s.flags&fUpper != 0
	if s.flags&fAlt != 0 {
		b = append(b, '0', 'x')
		if up {
			b[len(b)-1] = 'X'
		}
	}
	num := len(b)
	b = strconv.AppendUint(b, u, 16)
	if up {
		upperASCII(b[num:])
	}
	return s.finish(b, at, num, false)
}

func upperASCII(b []byte) {
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
}
