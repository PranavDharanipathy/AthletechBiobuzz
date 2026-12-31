package jrt

import (
	"iter"
	"strconv"
	"strings"
	"unicode"
)

type Locale struct{ Tag string }

var (
	Locale_US   = &Locale{"en_US"}
	Locale_ROOT = &Locale{""}
)

func (l *Locale) ToString() string { return l.Tag }
func Locale_getDefault() *Locale   { return Locale_US }

// null reads as "null" in a concat
func Str(s string) string {
	if s == NullString {
		return "null"
	}
	return s
}

func Str_String(s string) string  { return Str(s) }
func Str_double(x float64) string { return Double_toString(x) }
func Str_float(x float32) string  { return Float_toString(x) }
func Str_int(x int32) string      { return strconv.Itoa(int(x)) }
func Str_long(x int64) string     { return strconv.FormatInt(x, 10) }
func Str_boolean(x bool) string   { return strconv.FormatBool(x) }
func Str_Object(x any) string     { return ToString(x) }
func Str_char(c uint16) string {
	if c < 0x80 {
		return asciiChars[c : c+1]
	}
	return bstr(appendChar(nil, c))
}

var asciiChars = func() string {
	b := make([]byte, 128)
	for i := range b {
		b[i] = byte(i)
	}
	return string(b)
}()

// a + b in Java when either part may hold half a surrogate pair at the seam; plain Go + is right for everything else
func Concat(parts ...string) string {
	var b StringBuilder
	for _, p := range parts {
		b.Append_String(p)
	}
	return b.ToString()
}

func throwStringIndex(m string) { panic(newThrowable(StringIndexOutOfBoundsException_class, m, nil)) }

func String_length(s string) int32 {
	nn(s)
	return u16Len(s)
}

func String_isEmpty(s string) bool { nn(s); return len(s) == 0 }

func String_isBlank(s string) bool {
	nn(s)
	for _, r := range s {
		if !Character_isWhitespace_int(r) {
			return false
		}
	}
	return true
}

func String_charAt(s string, i int32) uint16 {
	if uint32(i) < uint32(len(s)) && s[i] < 0x80 && plainTo(s, i) {
		return uint16(s[i])
	}
	return charAtSlow(s, i)
}

func charAtSlow(s string, i int32) uint16 {
	nn(s)
	if len(s) >= longText {
		if e := indexed(s); !e.ascii && uint32(i) < uint32(e.n) {
			e.once.Do(e.build)
			return e.units[i]
		}
	}
	if i >= 0 {
		if b, half := byteAt(s, i); b >= 0 && b < len(s) {
			r, _ := decode(s[b:])
			switch {
			case half:
				return uint16(0xDC00 + (r-0x10000)&0x3FF)
			case r >= 0x10000:
				return uint16(0xD800 + (r-0x10000)>>10)
			}
			return uint16(r)
		}
	}
	throwStringIndex("Index " + Str_int(i) + " out of bounds for length " + Str_int(u16Len(s)))
	return 0
}

func String_toCharArray(s string) []uint16       { nn(s); return toUTF16(s) }
func NewString_charArray(c []uint16) string      { return fromUTF16(c) }
func String_valueOf_charArray(c []uint16) string { return fromUTF16(c) }

func String_equals(s string, o any) bool {
	nn(s)
	t, ok := o.(string)
	return ok && s == t
}

func String_equals_String(s, t string) bool { nn(s); return s == t }

func String_equalsIgnoreCase(s, t string) bool {
	nn(s)
	if t == NullString || len(s) == len(t) && isASCII(s) && isASCII(t) && !strings.EqualFold(s, t) {
		return false
	}
	if isASCII(s) && isASCII(t) {
		return len(s) == len(t)
	}
	for s != "" && t != "" {
		a, i := decode(s)
		b, j := decode(t)
		s, t = s[i:], t[j:]
		if a != b && foldRune(a, true) != foldRune(b, true) {
			return false
		}
	}
	return s == t
}

func String_hashCode(s string) int32 {
	nn(s)
	h := int32(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 {
			for _, u := range toUTF16(s[i:]) {
				h = 31*h + int32(u)
			}
			return h
		}
		h = 31*h + int32(c)
	}
	return h
}

func String_compareTo(s, t string) int32 {
	nn(s)
	nn(t)
	n := min(len(s), len(t))
	i := 0
	for i < n && s[i] == t[i] {
		if s[i] >= 0x80 {
			return compareSlow(s, t)
		}
		i++
	}
	if i < n {
		if s[i] >= 0x80 || t[i] >= 0x80 {
			return compareSlow(s, t)
		}
		return int32(s[i]) - int32(t[i])
	}
	return u16Len(s) - u16Len(t)
}

func compareSlow(s, t string) int32 {
	a, b := toUTF16(s), toUTF16(t)
	for i := 0; i < min(len(a), len(b)); i++ {
		if a[i] != b[i] {
			return int32(a[i]) - int32(b[i])
		}
	}
	return int32(len(a) - len(b))
}

func String_contains(s, t string) bool { return String_indexOf_String(s, t) >= 0 }
func String_endsWith(s, t string) bool {
	nn(s)
	nn(t)
	if startsLow(t) {
		a, b := toUTF16(s), toUTF16(t)
		return len(a) >= len(b) && indexUnits(a[len(a)-len(b):], b, 0) == 0
	}
	return strings.HasSuffix(s, t)
}
func String_concat(s, t string) string { nn(s); nn(t); return Concat(s, t) }

func String_startsWith_String(s, t string) bool {
	nn(s)
	nn(t)
	if hasSurrogate(t) {
		return hasPrefixUnits(s, t)
	}
	return strings.HasPrefix(s, t)
}

func hasPrefixUnits(s, t string) bool {
	a, b := toUTF16(s), toUTF16(t)
	return len(a) >= len(b) && indexUnits(a[:len(b)], b, 0) == 0
}

func String_startsWith_String_int(s, t string, from int32) bool {
	nn(s)
	nn(t)
	if from < 0 || from > u16Len(s) {
		return false
	}
	return String_startsWith_String(String_substring_int(s, from), t)
}

func String_indexOf(s string, ch int32) int32 { return String_indexOf_int_int(s, ch, 0) }

func String_indexOf_int_int(s string, ch, from int32) int32 {
	nn(s)
	return indexFrom(s, runeText(ch), from)
}

func String_indexOf_String(s, t string) int32 { nn(s); nn(t); return indexFrom(s, t, 0) }
func String_indexOf_String_int(s, t string, from int32) int32 {
	nn(s)
	nn(t)
	return indexFrom(s, t, from)
}

func runeText(ch int32) string {
	if uint32(ch) < 0x80 {
		return asciiChars[ch : ch+1]
	}
	if uint32(ch) < 0x10000 {
		return bstr(appendChar(nil, uint16(ch)))
	}
	if uint32(ch) > unicode.MaxRune {
		return NullString
	}
	return string(rune(ch))
}

func indexFrom(s, t string, from int32) int32 {
	from = max(from, 0)
	b, half := 0, false
	if from > 0 {
		b, half = byteAt(s, from)
	}
	if hasSurrogate(t) || half {
		return indexUnits(toUTF16(s), toUTF16(t), int(from))
	}
	if b < 0 {
		if t == "" {
			return u16Len(s)
		}
		return -1
	}
	k := strings.Index(s[b:], t)
	if k < 0 {
		return -1
	}
	return from + u16Len(s[b:b+k])
}

func indexUnits(a, b []uint16, from int) int32 {
next:
	for i := from; i+len(b) <= len(a); i++ {
		for j := range b {
			if a[i+j] != b[j] {
				continue next
			}
		}
		return int32(i)
	}
	return -1
}

func String_lastIndexOf(s string, ch int32) int32 { return String_lastIndexOf_String(s, runeText(ch)) }
func String_lastIndexOf_String(s, t string) int32 {
	nn(s)
	nn(t)
	if hasSurrogate(t) {
		a, b := toUTF16(s), toUTF16(t)
		for i := len(a) - len(b); i >= 0; i-- {
			if indexUnits(a[i:i+len(b)], b, 0) == 0 {
				return int32(i)
			}
		}
		return -1
	}
	k := strings.LastIndex(s, t)
	if k < 0 {
		return -1
	}
	return u16Len(s[:k])
}

func String_substring_int(s string, from int32) string {
	nn(s)
	if plainTo(s, from) {
		return s[from:]
	}
	return substringSlow(s, from, u16Len(s))
}

func String_substring_int_int(s string, from, to int32) string {
	nn(s)
	if uint32(from) <= uint32(to) && plainTo(s, to) {
		return s[from:to]
	}
	return substringSlow(s, from, to)
}

func substringSlow(s string, from, to int32) string {
	n := u16Len(s)
	if from < 0 || to > n || from > to {
		throwStringIndex("Range [" + Str_int(from) + ", " + Str_int(to) + ") out of bounds for length " + Str_int(n))
	}
	a, h1 := byteAt(s, from)
	b, h2 := byteAt(s, to)
	if h1 || h2 {
		return fromUTF16(toUTF16(s)[from:to])
	}
	return s[a:b]
}

func String_replace_char_char(s string, a, b uint16) string {
	nn(s)
	if a >= 0xD800 && a <= 0xDFFF || b >= 0xD800 && b <= 0xDFFF {
		u := toUTF16(s)
		for i := range u {
			if u[i] == a {
				u[i] = b
			}
		}
		return fromUTF16(u)
	}
	return strings.ReplaceAll(s, Str_char(a), Str_char(b))
}

func String_replace_CharSequence_CharSequence(s, a, b string) string {
	nn(s)
	nn(a)
	nn(b)
	if a == "" && !isASCII(s) || hasSurrogate(a) {
		return replaceUnits(toUTF16(s), toUTF16(a), toUTF16(b))
	}
	return strings.ReplaceAll(s, a, b)
}

func replaceUnits(s, a, b []uint16) string {
	var o []uint16
	if len(a) == 0 {
		o = append(o, b...)
		for _, c := range s {
			o = append(append(o, c), b...)
		}
		return fromUTF16(o)
	}
	at := 0
	for i := indexUnits(s, a, 0); i >= 0; i = indexUnits(s, a, at) {
		o = append(append(o, s[at:i]...), b...)
		at = int(i) + len(a)
	}
	return fromUTF16(append(o, s[at:]...))
}

func String_trim(s string) string {
	nn(s)
	i, j := 0, len(s)
	for i < j && s[i] <= ' ' {
		i++
	}
	for i < j && s[j-1] <= ' ' {
		j--
	}
	return s[i:j]
}

func String_strip(s string) string {
	nn(s)
	return strings.TrimFunc(s, Character_isWhitespace_int)
}

func String_repeat(s string, n int32) string {
	nn(s)
	if n < 0 {
		panic(newThrowable(IllegalArgumentException_class, "count is negative: "+Str_int(n), nil))
	}
	return strings.Repeat(s, int(n))
}

func String_intern(s string) string   { nn(s); return s }
func String_toString(s string) string { nn(s); return s }

func String_toUpperCase(s string) string                   { nn(s); return upper(s) }
func String_toUpperCase_Locale(s string, l *Locale) string { nn(s); NotNull(l); return upper(s) }
func String_toLowerCase(s string, l *Locale) string        { nn(s); NotNull(l); return lower(s) }
func String_toLowerCase_(s string) string                  { nn(s); return lower(s) }

func upper(s string) string {
	if isASCII(s) {
		return strings.ToUpper(s)
	}
	b := make([]byte, 0, len(s)+4)
	for i := 0; i < len(s); {
		r, w := decode(s[i:])
		if m, ok := upperSpecial[r]; ok {
			b = append(b, m...)
		} else if u := unicode.ToUpper(r); u != r {
			b = append(b, string(u)...)
		} else {
			b = append(b, s[i:i+w]...)
		}
		i += w
	}
	return bstr(b)
}

func lower(s string) string {
	if isASCII(s) {
		return strings.ToLower(s)
	}
	b := make([]byte, 0, len(s)+4)
	for i := 0; i < len(s); {
		r, w := decode(s[i:])
		if r == 0x3A3 {
			if finalSigma(s, i, i+w) {
				b = append(b, "\u03c2"...)
			} else {
				b = append(b, "\u03c3"...)
			}
		} else if r == 0x130 {
			b = append(b, "i\u0307"...)
		} else if u := unicode.ToLower(r); u != r {
			b = append(b, string(u)...)
		} else {
			b = append(b, s[i:i+w]...)
		}
		i += w
	}
	return bstr(b)
}

func cased(r rune) bool {
	return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r) || unicode.Is(unicode.Other_Lowercase, r) || unicode.Is(unicode.Other_Uppercase, r)
}

func caseIgnorable(r rune) bool {
	switch r {
	case '\'', '.', ':', '^', '`', 0xA8, 0xAD, 0xAF, 0xB4, 0xB7, 0xB8, 0x2018, 0x2019, 0x2024, 0x2027, 0x387, 0x55F, 0x5F4, 0xFE13, 0xFE52, 0xFE55, 0xFF07, 0xFF0E, 0xFF1A:
		return true
	}
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk)
}

func finalSigma(s string, i, j int) bool {
	before := false
	for i > 0 {
		r, w := decodeLast(s[:i])
		i -= w
		if cased(r) {
			before = true
			break
		}
		if !caseIgnorable(r) {
			break
		}
	}
	if !before {
		return false
	}
	for j < len(s) {
		r, w := decode(s[j:])
		j += w
		if cased(r) {
			return false
		}
		if !caseIgnorable(r) {
			break
		}
	}
	return true
}

func String_valueOf_boolean(x bool) string   { return strconv.FormatBool(x) }
func String_valueOf_Object(x any) string     { return ToString(x) }
func String_valueOf_double(x float64) string { return Double_toString(x) }
func String_valueOf_float(x float32) string  { return Float_toString(x) }
func String_valueOf_int(x int32) string      { return Str_int(x) }
func String_valueOf_long(x int64) string     { return Str_long(x) }
func String_valueOf_char(x uint16) string    { return Str_char(x) }

func String_join_CharSequence_Array(sep string, parts ...string) string {
	nn(sep)
	for i, p := range parts {
		if p == NullString {
			c := make([]string, len(parts))
			copy(c, parts)
			for ; i < len(c); i++ {
				c[i] = Str(c[i])
			}
			return strings.Join(c, sep)
		}
	}
	return strings.Join(parts, sep)
}

// List, Set and the Map views have All() iter.Seq[T]
func String_join_CharSequence_Iterable(sep string, parts interface{ All() iter.Seq[string] }) string {
	nn(sep)
	if IsNull(parts) {
		throwNull()
	}
	var b []byte
	first := true
	for p := range parts.All() {
		if !first {
			b = append(b, sep...)
		}
		first = false
		b = append(b, Str(p)...)
	}
	return bstr(b)
}

// Character

func Character_isDigit(c uint16) bool { return Character_isDigit_int(rune(c)) }
func Character_isDigit_int(c int32) bool {
	return c >= '0' && c <= '9' || c >= 0x80 && unicode.Is(unicode.Nd, c)
}

func Character_isWhitespace(c uint16) bool { return Character_isWhitespace_int(rune(c)) }
func Character_isWhitespace_int(c int32) bool {
	if c < 0x80 {
		return c >= 9 && c <= 13 || c >= 0x1C && c <= ' '
	}
	return c != 0xA0 && c != 0x2007 && c != 0x202F && unicode.In(c, unicode.Zs, unicode.Zl, unicode.Zp)
}

// Go's tables are Unicode 17, JDK 25's 16: these letters are the difference
func newIn17(c uint16) bool {
	switch c {
	case 0x88F, 0xC5C, 0xCDC, 0xA7CE, 0xA7CF, 0xA7D2, 0xA7D4, 0xA7F1:
		return true
	}
	return false
}

func Character_isLetter(c uint16) bool        { return unicode.IsLetter(rune(c)) && !newIn17(c) }
func Character_isLetterOrDigit(c uint16) bool { return Character_isLetter(c) || Character_isDigit(c) }
func Character_isUpperCase(c uint16) bool {
	return (unicode.IsUpper(rune(c)) || unicode.Is(unicode.Other_Uppercase, rune(c))) && !newIn17(c)
}

func Character_isLowerCase(c uint16) bool {
	return c == 0x295 || (unicode.IsLower(rune(c)) || unicode.Is(unicode.Other_Lowercase, rune(c))) && !newIn17(c)
}

func Character_toUpperCase(c uint16) uint16 {
	if u := uint16(unicode.ToUpper(rune(c))); !newIn17(u) {
		return u
	}
	return c
}

func Character_toLowerCase(c uint16) uint16 {
	if newIn17(c) {
		return c
	}
	return uint16(unicode.ToLower(rune(c)))
}

func Character_toString(c uint16) string   { return Str_char(c) }
func Character_valueOf(c uint16) Character { return BoxOf(c) }

// Boolean

func Boolean_parseBoolean(s string) bool { return s != NullString && strings.EqualFold(s, "true") }
func Boolean_toString(x bool) string     { return strconv.FormatBool(x) }
func Boolean_valueOf(x bool) Boolean     { return BoxOf(x) }

func Boolean_compare(a, b bool) int32 {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}
