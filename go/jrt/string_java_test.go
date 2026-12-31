package jrt

import (
	"strings"
)

// the text cases of testdata/MathProbe.java, run by TestAgainstJava

var probeParts = []string{"a", "b", "Z", "0", "7", ".", ",", "-", " ", "\t", "\n", "_", "+", "E", "e", "x", "\u00e9", "\u00df", "\u0130", "\u03a9", "\u4e2d", "\U0001f600", "\xed\xa0\xbd", "\xed\xb8\x80", "\u2028", "\u00a0", "ab", "NaN", "\u0660"}

func (p *probeRand) str(n int) string {
	b := NewStringBuilder()
	wide := p.pick(3)
	for k := p.pick(n + 1); k > 0; k-- {
		if wide == 0 {
			b.Append_String(probeParts[p.pick(len(probeParts))])
		} else {
			b.Append_String(probeParts[p.pick(16)])
		}
	}
	return b.ToString()
}

func moveLeft(v int64, n int32) *BigDecimal {
	d := BigDecimal_valueOf_long_int(v, n)
	if n < 0 {
		return d.SetScale_int_RoundingMode(0, "HALF_UP")
	}
	return d
}

func (p *probeRand) arg() any {
	switch p.pick(14) {
	case 0:
		return nil
	case 1:
		return int32(p.r())
	case 2:
		return int32(p.pick(2001) - 1000)
	case 3:
		return int64(p.r())
	case 4:
		return int64(p.pick(2001)-1000) * 1000
	case 5:
		return p.str(6)
	case 6:
		return p.pick(2) == 0
	case 7:
		return uint16(32 + p.pick(200))
	case 8:
		return float32(p.num())
	case 9:
		return int16(p.r())
	case 10:
		return int8(p.r())
	case 11:
		v := int64(p.pick(200001) - 100000)
		return moveLeft(v, int32(p.pick(12)-3))
	}
	return p.num()
}

func (p *probeRand) fits(c byte) any {
	switch c {
	case 'd', 'x', 'X', 'o':
		if p.pick(2) == 0 {
			v := int32(p.r())
			return v >> p.pick(32)
		}
		v := int64(p.r())
		return v >> p.pick(64)
	case 'f', 'e', 'E', 'g', 'G', 'a', 'A':
		return p.num()
	}
	return p.arg()
}

func (p *probeRand) spec(c byte) string {
	f := "%"
	if p.pick(30) == 0 {
		f += Str_int(int32(p.pick(4))) + "$"
	}
	for _, x := range "-#+ 0,(" {
		if p.pick(7) == 0 {
			f += string(x)
		}
	}
	if p.pick(60) == 0 {
		f += "<"
	}
	if p.pick(60) == 0 {
		f += "+"
	}
	if p.pick(2) == 0 {
		n := 20
		if p.pick(4) == 0 {
			n = 90
		}
		f += Str_int(int32(1 + p.pick(n)))
	}
	if p.pick(2) == 0 {
		n := 7
		if p.pick(8) == 0 {
			n = 40
		}
		f += "." + Str_int(int32(p.pick(n)))
	}
	return f + string(rune(c))
}

const probeConv = "dddfffffffeegggsssxXocbEGSaAhBCH%nzq"

func (p *probeRand) format() string {
	f := ""
	a := make([]any, p.pick(3)+1)
	for i := range a {
		c := probeConv[p.pick(len(probeConv))]
		if p.pick(12) == 0 {
			a[i] = p.arg()
		} else {
			a[i] = p.fits(c)
		}
		f += probeParts[p.pick(12)]
		if p.pick(3) == 0 {
			f += "%" + string(rune(c))
		} else {
			f += p.spec(c)
		}
	}
	if p.pick(20) == 0 {
		f += "%s"
	}
	if p.pick(100) == 0 {
		f += "%"
	}
	if p.pick(2) == 0 {
		return String_format_String_Array(f, a...)
	}
	return String_format_Locale_String_Array(Locale_ROOT, f, a...)
}

func (p *probeRand) simple() string {
	c := "fffffeg"[p.pick(7)]
	f := "%"
	if p.pick(3) == 0 {
		f += "+"
	}
	if p.pick(3) == 0 {
		f += Str_int(int32(1 + p.pick(14)))
	}
	f += "." + Str_int(int32(p.pick(8))) + string(rune(c))
	return String_format_Locale_String_Array(Locale_US, f, p.num())
}

var (
	probeAtoms = []string{"a", "b", "c", "ab", "1", "-", ".", "\\d", "\\w", "\\s", "\\W", "[ab]", "[^a]", "[a-c&&[^b]]", "[a[1-3]-]", "[^\\d,]", "^", "$", "\\b", "\\B", "\\1", "\\2", "\\.", "\\Qa.b\\E", "\u00e9", "\\n",
		"(?i)", "B", "(?m)", "(?s)", "\\R", "\\z", "\\Z", "\\A", "\\x41", "\\u0062", "\\p{Alpha}", "\\p{Lu}", "\\P{Punct}", "\\h", "[\\w.-]", "\\G", "[]a]", "a", "b", "(?x) a #c\n"}
	probeTimes  = []string{"*", "+", "?", "*?", "+?", "??", "*+", "++", "?+", "{1,2}", "{2}", "{0,2}?", "{1,}", "{2,3}+", "{0,1}", "{,2}"}
	probeGroups = []string{"(", "(", "(", "(?:", "(?:", "(?=", "(?!", "(?<=", "(?<!", "(?>", "(?i:", "(?-i:"}
	probeInput  = []string{"a", "b", "c", "a", "b", "A", "B", "1", "2", "-", ".", " ", "\n", "\r\n", "\u00e9", "_", ",", "ab", "\u4e2d"}
)

func (p *probeRand) regex(b *strings.Builder, depth int) {
	for n := 1 + p.pick(3); n > 0; n-- {
		if depth > 0 && p.pick(3) == 0 {
			b.WriteString(probeGroups[p.pick(len(probeGroups))])
			p.regex(b, depth-1)
			b.WriteString(")")
		} else {
			b.WriteString(probeAtoms[p.pick(len(probeAtoms))])
		}
		if p.pick(3) == 0 {
			b.WriteString(probeTimes[p.pick(len(probeTimes))])
		}
		if p.pick(7) == 0 {
			b.WriteString("|")
		}
	}
}

func (p *probeRand) find() string {
	var b strings.Builder
	p.regex(&b, 3)
	if p.pick(60) == 0 {
		b.WriteByte("([)]*{\\"[p.pick(7)])
	}
	re, in := b.String(), ""
	for n := p.pick(12); n > 0; n-- {
		in += probeInput[p.pick(len(probeInput))]
	}
	m := Pattern_compile(re).Matcher(in)
	o := NewStringBuilder()
	o.Append_boolean(m.Matches())
	probeGroupText(m, o)
	o.Append_boolean(m.LookingAt())
	m.Reset()
	for n := 0; n < 20 && m.Find(); n++ {
		probeGroupText(m, o.Append_char(';'))
	}
	o.Append_char('|').Append_String(String_replaceAll(in, re, "<$0>")).Append_char('|').Append_String(String_replaceFirst(in, re, "\\$"))
	limit := p.pick(5) - 1
	for _, x := range String_split_String_int(in, re, int32(limit)) {
		o.Append_char('/').Append_String(x)
	}
	return o.ToString()
}

func probeGroupText(m *Matcher, o *StringBuilder) {
	defer func() {
		if t := Caught(recover()); t != nil {
			if !t.Is(IllegalStateException_class) {
				panic(t)
			}
			o.Append_String(t.GetMessage())
		}
	}()
	for g := int32(0); g <= m.GroupCount(); g++ {
		o.Append_int(m.Start(g)).Append_char(',').Append_int(m.End(g)).Append_char(',').Append_String(m.Group(g)).Append_char(' ')
	}
}

func boolText(b ...bool) string {
	s := ""
	for _, x := range b {
		s += Str_boolean(x)
	}
	return s
}

func (p *probeRand) text() string {
	a := p.str(8)
	var b string
	if p.pick(3) == 0 || String_isEmpty(a) {
		b = p.str(2)
	} else {
		b = String_substring_int(a, int32(p.pick(int(String_length(a))+1)))
	}
	if p.pick(2) == 0 {
		b = String_substring_int_int(b, 0, min(String_length(b), int32(1+p.pick(2))))
	}
	i := int32(p.pick(int(String_length(a))+3) - 1)
	j := int32(p.pick(int(String_length(a))+3) - 1)
	first := func(def uint16) uint16 {
		if b == "" {
			return def
		}
		return String_charAt(b, 0)
	}
	utf, ascii, latin := StandardCharsets_UTF_8, StandardCharsets_US_ASCII, StandardCharsets_ISO_8859_1
	switch p.pick(30) {
	case 0:
		return String_substring_int(a, i)
	case 1:
		return String_substring_int_int(a, i, j)
	case 2:
		return Str_int(int32(String_charAt(a, i)))
	case 3:
		return Str_int(String_indexOf_String(a, b))
	case 4:
		return Str_int(String_indexOf_String_int(a, b, i))
	case 5:
		return Str_int(String_indexOf(a, int32(first('a'))))
	case 6:
		return Str_int(String_lastIndexOf_String(a, b))
	case 7:
		return String_toUpperCase(a)
	case 8:
		return String_toLowerCase(a, Locale_ROOT)
	case 9:
		return Str_int(String_compareTo(a, b))
	case 10:
		return Str_int(String_hashCode(a)) + Str_int(String_length(a))
	case 11:
		return String_replace_CharSequence_CharSequence(a, b, "xy")
	case 12:
		return String_replace_char_char(a, first('a'), 'q')
	case 13:
		return "[" + String_trim(a) + "][" + String_strip(a) + "]"
	case 14:
		return boolText(String_contains(a, b), String_startsWith_String(a, b), String_endsWith(a, b), String_startsWith_String_int(a, b, i))
	case 15:
		return boolText(String_equalsIgnoreCase(a, b), String_equalsIgnoreCase(a, String_toUpperCase(a)))
	case 16:
		re := ","
		if b != "" {
			re = Pattern_quote(b)
		}
		return String_join_CharSequence_Array("|", String_split_String_int(a, re, int32(p.pick(5)-1))...)
	case 17:
		s := String_split_String(a, ",")
		return String_join_CharSequence_Array("|", s...) + Str_int(int32(len(s)))
	case 18:
		return NewString(String_getBytes(a, utf), utf) + Str_int(int32(len(String_getBytes(a, utf))))
	case 19:
		return NewString(String_getBytes(a, utf), latin) + NewString(String_getBytes(a, latin), utf)
	case 20:
		x := make([]byte, p.pick(7))
		for k := range x {
			x[k] = byte(p.r())
		}
		return NewString(x, utf) + NewString(x, ascii)
	case 21:
		x := NewStringBuilder_String(a)
		x.SetLength(max(0, i))
		x.Append_String(b).Append_int(j)
		return x.ToString() + Str_int(x.Length())
	case 22:
		return NewStringBuilder_String(a).Insert_int_String(i, b).ToString()
	case 23:
		x := NewStringBuilder_String(a).Delete(i, j)
		if a == "" {
			return x.Append_char('x').ToString()
		}
		return x.Append_char(String_charAt(a, 0)).ToString()
	case 24:
		return NewStringBuilder_String(a).DeleteCharAt(i).Reverse().ToString()
	case 25:
		x := NewStringBuilder_String(a)
		x.SetCharAt(i, first('x'))
		return x.ToString() + Str_int(int32(x.CharAt(j)))
	case 26:
		d := p.num()
		n := int32(p.r())
		l := int64(p.r())
		return Str_int(Objects_hash(a, d, n, l, p.pick(2) == 0, nil))
	case 27:
		return NewStringBuilder_String(a).Substring(i, j) + Str_int(NewStringBuilder_String(a).IndexOf(b))
	case 28:
		c := uint16(p.r())
		return boolText(Character_isDigit(c), Character_isWhitespace(c), Character_isLetterOrDigit(c)) + Str_int(int32(Character_toUpperCase(c))) + "," + Str_int(int32(Character_toLowerCase(c)))
	}
	t := "TrUe"
	if p.pick(2) != 0 {
		t = a
	}
	return Str_boolean(Boolean_parseBoolean(t)) + Str_boolean(String_isEmpty(a)) + String_concat(a, b) + Str_boolean(String_isBlank(a))
}

func (p *probeRand) numberText() string {
	switch p.pick(8) {
	case 0, 1:
		return Double_toString(p.num())
	case 2:
		s := Str_int(int32(p.pick(100000))) + "." + Str_int(int32(p.pick(100000)))
		if p.pick(2) != 0 {
			s += "e" + Str_int(int32(p.pick(700)-350))
		}
		return s
	case 3:
		v := int32(p.r())
		v >>= p.pick(32)
		return Integer_toString_int_int(v, int32(2+p.pick(35)))
	case 4:
		v := int64(p.r())
		return Str_long(v >> p.pick(64))
	case 5:
		t := []string{"0x1.8p3", "1d", "1.5f", " 2 ", "+3", "-Infinity", "NaN", "1e", ".", "", " ", "0x", "1_0", "--1", "2147483648", "-2147483648", "00012", "1.", ".5", "+", "1e400", "1e-400", "infinity", "0x1p-1074", "1D", "1e5d", "0x1.8"}
		return t[p.pick(len(t))]
	case 6:
		b := NewStringBuilder()
		for n := 1 + p.pick(30); n > 0; n-- {
			b.Append_int(int32(p.pick(10)))
		}
		b.Insert_int_String(int32(p.pick(int(b.Length()))), ".")
		return b.Append_String("E").Append_int(int32(p.pick(40) - 30)).ToString()
	}
	return p.str(4)
}

func (p *probeRand) dec() *BigDecimal {
	switch p.pick(4) {
	case 0:
		return NewBigDecimal_double(p.num())
	case 1:
		return NewBigDecimal_String(p.numberText())
	case 2:
		return NewBigDecimal_String(Double_toString(p.num()))
	}
	v := int64(p.pick(2000001) - 1000000)
	return moveLeft(v, int32(p.pick(12)-3))
}

func (p *probeRand) decimal() string {
	a := p.dec()
	q := a.Round(NewMathContext(int32(1 + p.pick(18))))
	t := q.StripTrailingZeros().ToPlainString() + " " + q.ToString() + " " + Str_int(q.Scale()) + " " + Str_int(q.Signum()) + " " + Str_long(Double_doubleToLongBits(a.DoubleValue()))
	if p.pick(2) == 0 {
		return t
	}
	b := p.dec()
	m := a.Multiply(b)
	return t + " " + m.ToString() + " " + a.Add(b).ToPlainString() + " " + a.Subtract(b).ToString() + " " + Str_int(a.CompareTo(b)) + Str_boolean(a.Equals(b)) + " " + Str_int(m.HashCode()) + " " +
		Str_int(a.Precision()) + " " + Str_long(a.LongValue()) + " " + a.Negate().Abs().ToString()
}

func (p *probeRand) random() string {
	var seed int64
	if p.pick(2) == 0 {
		seed = int64(p.r())
	} else {
		seed = int64(p.pick(1000))
	}
	x, y, b := NewRandom(seed), NewSplittableRandom(seed), NewStringBuilder()
	for i := 0; i < 40; i++ {
		n := 1 + int32(p.r()>>34)
		lo := int32(p.r())
		switch p.pick(14) {
		case 0:
			b.Append_int(x.NextInt(n>>p.pick(30) | 1))
		case 1:
			b.Append_int(x.NextInt_())
		case 2:
			b.Append_long(x.NextLong())
		case 3:
			b.Append_double(x.NextDouble())
		case 4:
			b.Append_double(x.NextGaussian())
		case 5:
			b.Append_boolean(x.NextBoolean()).Append_float(x.NextFloat())
		case 6:
			b.Append_int(x.NextInt_int_int(lo, lo+1+int32(p.pick(1000))))
		case 7:
			b.Append_long(y.NextLong())
		case 8:
			b.Append_int(y.NextInt(n>>p.pick(30) | 1))
		case 9:
			b.Append_double(y.NextDouble()).Append_int(y.NextInt_())
		case 10:
			b.Append_boolean(y.NextBoolean()).Append_int(y.NextInt_int_int(-5, n))
		case 11:
			b.Append_double(y.NextDouble_double_double(-3, 7)).Append_double(x.NextDouble_double_double(2, 2.5))
		case 12:
			y = y.Split()
		default:
			t := make([]byte, p.pick(9))
			x.NextBytes(t)
			for _, v := range t {
				b.Append_int(int32(int8(v)))
			}
			if p.pick(20) == 0 {
				x.SetSeed(int64(n))
			}
		}
		b.Append_char(' ')
	}
	return b.ToString()
}

func (p *probeRand) splits() string {
	by := []string{",", "\t", ";", "\\.", "\\|", "&", " ", "encoder ok", "\n"}
	d := by[p.pick(len(by))]
	b := NewStringBuilder()
	for n := p.pick(8); n > 0; n-- {
		if p.pick(3) == 0 {
			b.Append_String(p.str(2))
		}
		b.Append_String(strings.TrimPrefix(d, "\\"))
	}
	s := String_split_String_int(b.ToString(), d, int32(p.pick(6)-1))
	return Str_int(int32(len(s))) + ":" + String_join_CharSequence_Array("~", s...)
}

var textSuites = map[string]func(*probeRand) string{
	"dtoa": func(p *probeRand) string { return Double_toString(p.num()) },
	"ftoa": func(p *probeRand) string {
		if p.pick(3) == 0 {
			return Float_toString(float32frombits(uint32(p.r())))
		}
		return Float_toString(float32(p.num()))
	},
	"append": func(p *probeRand) string {
		b := NewStringBuilder().Append_double(p.num()).Append_char(' ')
		b.Append_float(float32(p.num()))
		b.Append_int(int32(p.r()))
		b.Append_long(int64(p.r()))
		b.Append_boolean(p.pick(2) == 0).Append_Object(nil).Append_String(NullString)
		return b.ToString() + Str_double(p.num())
	},
	"hex": func(p *probeRand) string {
		s := Double_toHexString(p.num())
		s += Integer_toHexString(int32(p.r()))
		s += Long_toHexString(int64(p.r()))
		return s + Integer_toBinaryString(int32(p.r()))
	},
	"format": (*probeRand).format,
	"simple": (*probeRand).simple,
	"regex":  (*probeRand).find,
	"string": (*probeRand).text,
	"parse": func(p *probeRand) string {
		return Str_long(Double_doubleToLongBits(Double_parseDouble(p.numberText())))
	},
	"parsef": func(p *probeRand) string { return Str_long(floatBits(Float_parseFloat(p.numberText()))) },
	"parseint": func(p *probeRand) string {
		t := p.numberText()
		switch p.pick(3) {
		case 0:
			return Str_int(Integer_parseInt_String(t))
		case 1:
			return Str_int(Integer_parseInt_String_int(t, int32(2+p.pick(35))))
		}
		return Str_long(Long_parseLong(t))
	},
	"decimal": (*probeRand).decimal,
	"random":  (*probeRand).random,
	"split":   (*probeRand).splits,
}
