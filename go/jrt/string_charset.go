package jrt

import "strings"

type Charset struct{ Name_ string }

var (
	StandardCharsets_UTF_8      = &Charset{"UTF-8"}
	StandardCharsets_US_ASCII   = &Charset{"US-ASCII"}
	StandardCharsets_ISO_8859_1 = &Charset{"ISO-8859-1"}
)

func (c *Charset) Name() string     { return c.Name_ }
func (c *Charset) ToString() string { return c.Name_ }

func Charset_defaultCharset() *Charset { return StandardCharsets_UTF_8 }

func Charset_forName(name string) *Charset {
	nn(name)
	switch strings.ToUpper(name) {
	case "UTF-8", "UTF8", "UNICODE-1-1-UTF-8":
		return StandardCharsets_UTF_8
	case "US-ASCII", "ASCII", "ISO646-US", "646":
		return StandardCharsets_US_ASCII
	case "ISO-8859-1", "ISO8859_1", "ISO8859-1", "LATIN1", "L1", "8859_1":
		return StandardCharsets_ISO_8859_1
	}
	panic(newThrowable(UnsupportedCharsetException_class, name, nil))
}

// new String(bytes, charset)
func NewString(b []byte, c *Charset) string {
	if b == nil {
		throwNull()
	}
	NotNull(c)
	if isASCII(bstr(b)) {
		return string(b)
	}
	switch c {
	case StandardCharsets_ISO_8859_1:
		o := make([]byte, 0, len(b)*2)
		for _, x := range b {
			o = appendChar(o, uint16(x))
		}
		return bstr(o)
	case StandardCharsets_US_ASCII:
		o := make([]byte, 0, len(b)*3)
		for _, x := range b {
			if x >= 0x80 {
				o = append(o, "\uFFFD"...)
			} else {
				o = append(o, x)
			}
		}
		return bstr(o)
	}
	o := make([]byte, 0, len(b))
	for i := 0; i < len(b); {
		n, ok := utf8Part(b[i:])
		if ok {
			o = append(o, b[i:i+n]...)
		} else {
			o = append(o, "\uFFFD"...)
		}
		i += n
	}
	return bstr(o)
}

// length of the sequence at b, or of the part of it one U+FFFD replaces
func utf8Part(b []byte) (int, bool) {
	c := b[0]
	lo, hi, n := byte(0x80), byte(0xBF), 0
	switch {
	case c < 0x80:
		return 1, true
	case c >= 0xC2 && c <= 0xDF:
		n = 2
	case c >= 0xE0 && c <= 0xEF:
		n = 3
		if c == 0xE0 {
			lo = 0xA0
		}
	case c >= 0xF0 && c <= 0xF4:
		n = 4
		if c == 0xF0 {
			lo = 0x90
		}
		if c == 0xF4 {
			hi = 0x8F
		}
	default:
		return 1, false
	}
	for i := 1; i < n; i++ {
		if i >= len(b) || b[i] < lo || b[i] > hi {
			return i, false
		}
		lo, hi = 0x80, 0xBF
	}
	// Java reads a surrogate's 3 bytes as one bad sequence
	if c == 0xED && b[1] >= 0xA0 {
		return 3, false
	}
	return n, true
}

func String_getBytes(s string, c *Charset) []byte {
	nn(s)
	NotNull(c)
	if isASCII(s) || c == StandardCharsets_UTF_8 && !hasSurrogate(s) {
		return []byte(s)
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		r, w := decode(s[i:])
		switch {
		case r < 0x80, c == StandardCharsets_UTF_8 && (r < 0xD800 || r > 0xDFFF):
			b = append(b, s[i:i+w]...)
		case c == StandardCharsets_ISO_8859_1 && r < 0x100:
			b = append(b, byte(r))
		default:
			b = append(b, '?')
		}
		i += w
	}
	return b
}

func String_getBytes_String(s, charset string) []byte {
	return String_getBytes(s, Charset_forName(charset))
}
func String_getBytes_(s string) []byte { return String_getBytes(s, StandardCharsets_UTF_8) }
