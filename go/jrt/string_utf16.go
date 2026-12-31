package jrt

import (
	"strings"
	"unicode/utf8"
	"unsafe"
)

// Java strings are UTF-16, ours UTF-8 (a lone surrogate is its 3-byte form). Indexes are UTF-16 units; ASCII is the fast path.

func nn(s string) {
	if s == NullString {
		throwNull()
	}
}

func asciiLen(s string) int {
	i, n := 0, len(s)
	p := unsafe.StringData(s)
	for ; i+8 <= n; i += 8 {
		if *(*uint64)(unsafe.Add(unsafe.Pointer(p), i))&0x8080808080808080 != 0 {
			break
		}
	}
	for ; i < n; i++ {
		if s[i] >= 0x80 {
			return i
		}
	}
	return n
}

func isASCII(s string) bool { return asciiLen(s) == len(s) }

// like utf8.DecodeRuneInString, but surrogates decode
func decode(s string) (rune, int) {
	if len(s) > 0 && s[0] < 0x80 {
		return rune(s[0]), 1
	}
	if len(s) >= 3 && s[0] == 0xED && s[1] >= 0xA0 && s[1] <= 0xBF && s[2]&0xC0 == 0x80 {
		return 0xD000 | rune(s[1]&0x3F)<<6 | rune(s[2]&0x3F), 3
	}
	return utf8.DecodeRuneInString(s)
}

func decodeLast(s string) (rune, int) {
	if n := len(s); n >= 3 && s[n-3] == 0xED && s[n-2] >= 0xA0 && s[n-2] <= 0xBF && s[n-1]&0xC0 == 0x80 {
		return decode(s[n-3:])
	}
	return utf8.DecodeLastRuneInString(s)
}

func u16Len(s string) int32 {
	if len(s) >= longText {
		return indexed(s).n
	}
	return countUnits(s)
}

func countUnits(s string) int32 {
	a := asciiLen(s)
	n := int32(a)
	for i := a; i < len(s); {
		r, w := decode(s[i:])
		i += w
		n++
		if r >= 0x10000 {
			n++
		}
	}
	return n
}

// byte offset of UTF-16 index i; half = i is inside a surrogate pair (the offset is then that pair's start). -1: past the end
func byteAt(s string, i int32) (at int, half bool) {
	if plainTo(s, i) {
		return int(i), false
	}
	if len(s) >= longText {
		return indexed(s).byteAt(i)
	}
	b, n := 0, int32(0)
	for n < i {
		if b >= len(s) {
			return -1, false
		}
		r, w := decode(s[b:])
		if r >= 0x10000 {
			if n+1 == i {
				return b, true
			}
			n++
		}
		n++
		b += w
	}
	return b, false
}

func toUTF16(s string) []uint16 {
	u := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		r, w := decode(s[i:])
		i += w
		if r >= 0x10000 {
			r -= 0x10000
			u = append(u, uint16(0xD800+r>>10), uint16(0xDC00+r&0x3FF))
		} else {
			u = append(u, uint16(r))
		}
	}
	return u
}

func appendChar(b []byte, c uint16) []byte {
	switch {
	case c < 0x80:
		return append(b, byte(c))
	case c < 0x800:
		return append(b, 0xC0|byte(c>>6), 0x80|byte(c&0x3F))
	case c >= 0xDC00 && c <= 0xDFFF:
		// joins a high surrogate at the end
		if n := len(b); n >= 3 && b[n-3] == 0xED && b[n-2] >= 0xA0 && b[n-2] <= 0xAF {
			hi := rune(b[n-2]&0x0F)<<6 | rune(b[n-1]&0x3F)
			return utf8.AppendRune(b[:n-3], 0x10000+hi<<10+rune(c-0xDC00))
		}
	}
	return append(b, 0xE0|byte(c>>12), 0x80|byte(c>>6&0x3F), 0x80|byte(c&0x3F))
}

func fromUTF16(u []uint16) string {
	b := make([]byte, 0, len(u)+8)
	for _, c := range u {
		b = appendChar(b, c)
	}
	return bstr(b)
}

func bstr(b []byte) string { return unsafe.String(unsafe.SliceData(b), len(b)) }

func startsLow(s string) bool { return len(s) >= 3 && s[0] == 0xED && s[1] >= 0xB0 }
func hasSurrogate(s string) bool {
	for i := strings.IndexByte(s, 0xED); i >= 0 && i+1 < len(s); {
		if s[i+1] >= 0xA0 {
			return true
		}
		j := strings.IndexByte(s[i+1:], 0xED)
		if j < 0 {
			return false
		}
		i += 1 + j
	}
	return false
}
