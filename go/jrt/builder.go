package jrt

import "strconv"

type StringBuilder struct {
	b    []byte
	wide bool
}

func NewStringBuilder() *StringBuilder { return &StringBuilder{} }
func NewStringBuilder_String(s string) *StringBuilder {
	nn(s)
	b := &StringBuilder{b: make([]byte, 0, len(s)+16)}
	return b.Append_String(s)
}
func NewStringBuilder_int(n int32) *StringBuilder { return &StringBuilder{b: make([]byte, 0, n)} }

func (b *StringBuilder) Append_String(s string) *StringBuilder {
	if s == NullString {
		s = "null"
	}
	if !b.wide && !isASCII(s) {
		b.wide = true
	}
	if b.wide && startsLow(s) {
		r, _ := decode(s)
		b.b = append(appendChar(b.b, uint16(r)), s[3:]...)
		return b
	}
	b.b = append(b.b, s...)
	return b
}

func (b *StringBuilder) Append_CharSequence(s string) *StringBuilder { return b.Append_String(s) }

func (b *StringBuilder) Append_char(c uint16) *StringBuilder {
	if c < 0x80 {
		b.b = append(b.b, byte(c))
		return b
	}
	b.wide = true
	b.b = appendChar(b.b, c)
	return b
}

func (b *StringBuilder) Append_double(x float64) *StringBuilder {
	b.b = AppendDouble(b.b, x)
	return b
}

func (b *StringBuilder) Append_float(x float32) *StringBuilder {
	b.b = appendFloat(b.b, x)
	return b
}

func (b *StringBuilder) Append_int(x int32) *StringBuilder {
	b.b = strconv.AppendInt(b.b, int64(x), 10)
	return b
}

func (b *StringBuilder) Append_long(x int64) *StringBuilder {
	b.b = strconv.AppendInt(b.b, x, 10)
	return b
}

func (b *StringBuilder) Append_boolean(x bool) *StringBuilder {
	b.b = strconv.AppendBool(b.b, x)
	return b
}

func (b *StringBuilder) Append_Object(x any) *StringBuilder { return b.Append_String(ToString(x)) }

func (b *StringBuilder) ToString() string { return string(b.b) }

// changes under its reader: only for functions that keep nothing (string_index.go does)
func (b *StringBuilder) view() string { return bstr(b.b) }

func (b *StringBuilder) Length() int32 {
	if !b.wide {
		return int32(len(b.b))
	}
	return countUnits(b.view())
}

func (b *StringBuilder) IsEmpty() bool { return len(b.b) == 0 }

func (b *StringBuilder) set(s string) { b.b = append(b.b[:0:0], s...) }

func (b *StringBuilder) SetLength(n int32) {
	l := b.Length()
	switch {
	case n < 0:
		throwStringIndex("String index out of range: " + Str_int(n))
	case n > l:
		b.b = append(b.b, make([]byte, n-l)...)
	case !b.wide:
		b.b = b.b[:n]
	default:
		b.set(String_substring_int_int(b.ToString(), 0, n))
	}
}

func (b *StringBuilder) CharAt(i int32) uint16 {
	if !b.wide && uint32(i) < uint32(len(b.b)) {
		return uint16(b.b[i])
	}
	if i < 0 || i >= b.Length() {
		throwStringIndex("Index " + Str_int(i) + " out of bounds for length " + Str_int(b.Length()))
	}
	return String_charAt(b.ToString(), i)
}

func (b *StringBuilder) Substring(from, to int32) string {
	if n := b.Length(); from < 0 || from > to || to > n {
		throwStringIndex("Range [" + Str_int(from) + ", " + Str_int(to) + ") out of bounds for length " + Str_int(n))
	}
	if !b.wide {
		return string(b.b[from:to])
	}
	return String_substring_int_int(b.ToString(), from, to)
}

func (b *StringBuilder) Substring_int(from int32) string { return b.Substring(from, b.Length()) }

func (b *StringBuilder) IndexOf(s string) int32 { return String_indexOf_String(b.ToString(), s) }
func (b *StringBuilder) LastIndexOf(s string) int32 {
	return String_lastIndexOf_String(b.ToString(), s)
}

func (b *StringBuilder) Insert_int_String(at int32, s string) *StringBuilder {
	n := b.Length()
	if at < 0 || at > n {
		throwStringIndex("Range [" + Str_int(at) + ", " + Str_int(n) + ") out of bounds for length " + Str_int(n))
	}
	head, tail := b.Substring(0, at), b.Substring(at, n)
	b.b = b.b[:0]
	return b.Append_String(head).Append_String(s).Append_String(tail)
}

func (b *StringBuilder) Insert_int_char(at int32, c uint16) *StringBuilder {
	return b.Insert_int_String(at, Str_char(c))
}

func (b *StringBuilder) Delete(from, to int32) *StringBuilder {
	n := b.Length()
	to = min(to, n)
	if from < 0 || from > to {
		throwStringIndex("Range [" + Str_int(from) + ", " + Str_int(to) + ") out of bounds for length " + Str_int(n))
	}
	head, tail := b.Substring(0, from), b.Substring(to, n)
	b.b = b.b[:0]
	return b.Append_String(head).Append_String(tail)
}

func (b *StringBuilder) DeleteCharAt(i int32) *StringBuilder {
	if n := b.Length(); i < 0 || i >= n {
		throwStringIndex("Index " + Str_int(i) + " out of bounds for length " + Str_int(n))
	}
	return b.Delete(i, i+1)
}

func (b *StringBuilder) SetCharAt(i int32, c uint16) {
	if n := b.Length(); i < 0 || i >= n {
		throwStringIndex("Index " + Str_int(i) + " out of bounds for length " + Str_int(n))
	}
	if !b.wide && c < 0x80 {
		b.b[i] = byte(c)
		return
	}
	u := toUTF16(b.view())
	u[i] = c
	b.wide = true
	b.set(fromUTF16(u))
}

func (b *StringBuilder) Reverse() *StringBuilder {
	if !b.wide {
		for i, j := 0, len(b.b)-1; i < j; i, j = i+1, j-1 {
			b.b[i], b.b[j] = b.b[j], b.b[i]
		}
		return b
	}
	r := toUTF16(b.view())
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	for i := 0; i+1 < len(r); i++ {
		if r[i]>>10 == 0x37 && r[i+1]>>10 == 0x36 {
			r[i], r[i+1] = r[i+1], r[i]
			i++
		}
	}
	b.set(fromUTF16(r))
	return b
}
