package sim

import "biobuzz/jrt"

func Json_write_Object(v any) string {
	sb := jrt.NewStringBuilder()
	Json_write_StringBuilder_Object_int_boolean(sb, v, 0, true)
	return sb.ToString()
}

func Json_write_StringBuilder_Object_int_boolean(sb *jrt.StringBuilder, v any, indent int32, pretty bool) {
	if v == nil {
		sb.Append_String("null")
	} else if jrt.Is[string](v) {
		Json_quote(sb, jrt.CastString(v))
	} else if jrt.IsNumber(v) {
		d := jrt.Number_doubleValue(v)
		var v2 string
		if jrt.Double_isFinite(d) {
			v2 = Csv_fmt(d)
		} else {
			v2 = "null"
		}
		sb.Append_String(v2)
	} else if jrt.Is[bool](v) {
		sb.Append_Object(v)
	} else if jrt.Map_is(v) {
		m := jrt.Map_wild(v)
		if m.IsEmpty() {
			sb.Append_String("{}")
			return
		}
		sb.Append_char('{')
		first := true
		for e := range jrt.Map_entrySet(m).All() {
			if !first {
				sb.Append_char(',')
			}
			first = false
			if pretty {
				Json_newline(sb, indent+1)
			}
			Json_quote(sb, jrt.String_valueOf_Object(e.GetKey()))
			sb.Append_String(either(pretty, ": ", ":"))
			Json_write_StringBuilder_Object_int_boolean(sb, e.GetValue(), indent+1, pretty)
		}
		if pretty {
			Json_newline(sb, indent)
		}
		sb.Append_char('}')
	} else if jrt.List_is(v) {
		l := jrt.List_wild(v)
		flat := jrt.Stream_allMatch(jrt.List_stream(l), func(x any) bool { return x == nil || jrt.IsNumber(x) || jrt.Is[string](x) || jrt.Is[bool](x) })
		sb.Append_char('[')
		for i := int32(0); i < l.Size(); i++ {
			if i > 0 {
				sb.Append_String(either(flat, ", ", ","))
			}
			if pretty && !flat {
				Json_newline(sb, indent+1)
			}
			Json_write_StringBuilder_Object_int_boolean(sb, l.Get(i), indent+1, pretty && !flat)
		}
		if pretty && !flat && !l.IsEmpty() {
			Json_newline(sb, indent)
		}
		sb.Append_char(']')
	} else if jrt.Is[[]float64](v) {
		l := jrt.NewArrayList[any]()
		for _, d := range cast[[]float64](v) {
			l.Add(d)
		}
		Json_write_StringBuilder_Object_int_boolean(sb, l, indent, pretty)
	} else {
		Json_quote(sb, jrt.ToString(v))
	}
}

func Json_newline(sb *jrt.StringBuilder, indent int32) {
	sb.Append_char('\n')
	for range indent {
		sb.Append_String("  ")
	}
}

func Json_quote(sb *jrt.StringBuilder, s string) {
	sb.Append_char('"')
	for i := int32(0); i < jrt.String_length(s); i++ {
		c := jrt.String_charAt(s, i)
		switch c {
		case '"':
			sb.Append_String("\\\"")
		case '\\':
			sb.Append_String("\\\\")
		case '\n':
			sb.Append_String("\\n")
		case '\r':
			sb.Append_String("\\r")
		case '\t':
			sb.Append_String("\\t")
		default:
			if c < 0x20 {
				sb.Append_String(jrt.String_format_String_Array("\\u%04x", int32(c)))
			} else {
				sb.Append_char(c)
			}
		}
	}
	sb.Append_char('"')
}

func Json_parse(text string) any {
	p := NewJson_Parser(text)
	p.Ws()
	v := p.Value()
	p.Ws()
	if p.I != jrt.String_length(text) {
		panic(p.Error("trailing characters"))
	}
	return v
}

func Json_obj(o any, key string) *jrt.Map[string, any] {
	v := Json_get(o, key)
	if jrt.Map_is(v) {
		return jrt.Map_cast[string, any](v)
	}
	return jrt.NewLinkedHashMap[string, any]()
}

func Json_arr(o any, key string) *jrt.List[any] {
	v := Json_get(o, key)
	if jrt.List_is(v) {
		return jrt.List_cast[any](v)
	}
	return jrt.NewArrayList[any]()
}

func Json_num(o any, key string) float64 {
	v := Json_get(o, key)
	if jrt.IsNumber(v) {
		return jrt.Number_doubleValue(v)
	}
	return jrt.Double_NaN
}

func Json_str(o any, key string) string {
	v := Json_get(o, key)
	if v == nil {
		return jrt.NullString
	}
	return jrt.ToString(v)
}

func Json_get(o any, key string) any {
	if jrt.Map_is(o) {
		return jrt.Map_wild(o).Get(key)
	}
	return nil
}

type Json_Parser struct {
	S string
	I int32
}

func NewJson_Parser(s string) *Json_Parser { return &Json_Parser{S: s} }

func (p *Json_Parser) Error(what string) *jrt.Throwable {
	return jrt.NewIllegalArgumentException("JSON " + jrt.Str(what) + " at character " + jrt.Str_int(p.I))
}

func (p *Json_Parser) Ws() {
	for p.I < jrt.String_length(p.S) && jrt.Character_isWhitespace(jrt.String_charAt(p.S, p.I)) {
		p.I++
	}
}

func (p *Json_Parser) Value() any {
	if p.I >= jrt.String_length(p.S) {
		panic(p.Error("unexpected end"))
	}
	c := jrt.String_charAt(p.S, p.I)
	switch c {
	case '{':
		return p.Object()
	case '[':
		return p.Array()
	case '"':
		return p.String()
	case 't':
		p.Expect("true")
		return jrt.Obj(jrt.Boolean_TRUE)
	case 'f':
		p.Expect("false")
		return jrt.Obj(jrt.Boolean_FALSE)
	case 'n':
		p.Expect("null")
		return nil
	default:
		return p.Number()
	}
}

func (p *Json_Parser) Expect(word string) {
	if !jrt.String_startsWith_String_int(p.S, word, p.I) {
		panic(p.Error("expected " + jrt.Str(word)))
	}
	p.I += jrt.String_length(word)
}

func (p *Json_Parser) Object() *jrt.Map[string, any] {
	m := jrt.NewLinkedHashMap[string, any]()
	p.I++
	p.Ws()
	if jrt.String_charAt(p.S, p.I) == '}' {
		p.I++
		return m
	}
	for {
		p.Ws()
		k := p.String()
		p.Ws()
		at := p.I
		p.I++
		if jrt.String_charAt(p.S, at) != ':' {
			panic(p.Error("expected ':'"))
		}
		p.Ws()
		m.Put(k, p.Value())
		p.Ws()
		c := jrt.String_charAt(p.S, p.I)
		p.I++
		if c == '}' {
			return m
		}
		if c != ',' {
			panic(p.Error("expected ',' or '}'"))
		}
	}
}

func (p *Json_Parser) Array() *jrt.List[any] {
	l := jrt.NewArrayList[any]()
	p.I++
	p.Ws()
	if jrt.String_charAt(p.S, p.I) == ']' {
		p.I++
		return l
	}
	for {
		p.Ws()
		l.Add(p.Value())
		p.Ws()
		c := jrt.String_charAt(p.S, p.I)
		p.I++
		if c == ']' {
			return l
		}
		if c != ',' {
			panic(p.Error("expected ',' or ']'"))
		}
	}
}

func (p *Json_Parser) String() string {
	if jrt.String_charAt(p.S, p.I) != '"' {
		panic(p.Error("expected string"))
	}
	p.I++
	sb := jrt.NewStringBuilder()
	for {
		c := jrt.String_charAt(p.S, p.I)
		p.I++
		if c == '"' {
			return sb.ToString()
		}
		if c == '\\' {
			e := jrt.String_charAt(p.S, p.I)
			p.I++
			switch e {
			case 'n':
				sb.Append_char('\n')
			case 't':
				sb.Append_char('\t')
			case 'r':
				sb.Append_char('\r')
			case 'b':
				sb.Append_char('\b')
			case 'f':
				sb.Append_char('\f')
			case 'u':
				sb.Append_char(uint16(jrt.Integer_parseInt_String_int(jrt.String_substring_int_int(p.S, p.I, p.I+4), 16)))
				p.I += 4
			default:
				sb.Append_char(e)
			}
		} else {
			sb.Append_char(c)
		}
	}
}

func (p *Json_Parser) Number() jrt.Double {
	start := p.I
	for p.I < jrt.String_length(p.S) && jrt.String_indexOf("+-0123456789.eE", int32(jrt.String_charAt(p.S, p.I))) >= 0 {
		p.I++
	}
	if start == p.I {
		panic(p.Error("unexpected character '" + jrt.Str_char(jrt.String_charAt(p.S, p.I)) + "'"))
	}
	return jrt.Double_valueOf(jrt.Double_parseDouble(jrt.String_substring_int_int(p.S, start, p.I)))
}
