package shotvideo

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

// review.json keeps its key order
type obj struct {
	keys []string
	m    map[string]any
}

func newObj(kv ...any) *obj {
	o := &obj{m: map[string]any{}}
	for i := 0; i+1 < len(kv); i += 2 {
		o.set(kv[i].(string), kv[i+1])
	}
	return o
}

func (o *obj) set(k string, v any) {
	if _, ok := o.m[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.m[k] = v
}

func (o *obj) get(k string) any {
	if o == nil {
		return nil
	}
	return o.m[k]
}

func (o *obj) str(k string) string { s, _ := o.get(k).(string); return s }
func (o *obj) obj(k string) *obj   { v, _ := o.get(k).(*obj); return v }
func (o *obj) list(k string) []any { v, _ := o.get(k).([]any); return v }
func (o *obj) truth(k string) bool { v, _ := o.get(k).(bool); return v }

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := parseFloat(string(n))
		return f, err == nil
	case float64:
		return n, true
	case int:
		return float64(n), true
	}
	return 0, false
}

func (o *obj) num(k string) float64 { f, _ := number(o.get(k)); return f }

var numberRx = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(\.[0-9]+)?([eE][-+]?[0-9]+)?`)

// Python's json.loads: NaN and Infinity are numbers too (the review can hold them), and a float is rewritten as Python prints it
type jsonReader struct {
	s string
	i int
}

func decodeJSON(data []byte) (any, error) {
	d := &jsonReader{s: string(data)}
	v, err := d.value(0)
	if err != nil {
		return nil, err
	}
	if d.space(); d.i < len(d.s) {
		return nil, d.bad("extra data after the JSON value")
	}
	return v, nil
}

func (d *jsonReader) bad(what string) error {
	line := 1 + strings.Count(d.s[:min(d.i, len(d.s))], "\n")
	return fmt.Errorf("%s in line %d", what, line)
}

func (d *jsonReader) space() {
	for d.i < len(d.s) && strings.IndexByte(" \t\r\n", d.s[d.i]) >= 0 {
		d.i++
	}
}

func (d *jsonReader) take(word string) bool {
	if strings.HasPrefix(d.s[d.i:], word) {
		d.i += len(word)
		return true
	}
	return false
}

func (d *jsonReader) value(depth int) (any, error) {
	d.space()
	if depth > 900 {
		return nil, d.bad("too many levels")
	}
	switch {
	case d.take("{"):
		o := newObj()
		for first := true; ; first = false {
			if d.space(); first && d.take("}") {
				return o, nil
			}
			key, err := d.text()
			if err != nil {
				return nil, err
			}
			if d.space(); !d.take(":") {
				return nil, d.bad("no : after the key")
			}
			v, err := d.value(depth + 1)
			if err != nil {
				return nil, err
			}
			o.set(key, v)
			if d.space(); d.take("}") {
				return o, nil
			}
			if !d.take(",") {
				return nil, d.bad("no , or }")
			}
		}
	case d.take("["):
		list := []any{}
		for first := true; ; first = false {
			if d.space(); first && d.take("]") {
				return list, nil
			}
			v, err := d.value(depth + 1)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
			if d.space(); d.take("]") {
				return list, nil
			}
			if !d.take(",") {
				return nil, d.bad("no , or ]")
			}
		}
	case d.take("null"):
		return nil, nil
	case d.take("true"):
		return true, nil
	case d.take("false"):
		return false, nil
	case d.take("NaN"):
		return math.NaN(), nil
	case d.take("Infinity"):
		return math.Inf(1), nil
	case d.take("-Infinity"):
		return math.Inf(-1), nil
	case strings.HasPrefix(d.s[d.i:], "\""):
		return d.text()
	}
	m := numberRx.FindStringSubmatch(d.s[d.i:])
	if m == nil {
		return nil, d.bad("not a value")
	}
	d.i += len(m[0])
	if m[1] != "" || m[2] != "" {
		return parseFloat(m[0])
	}
	if m[0] == "-0" {
		return json.Number("0"), nil
	}
	return json.Number(m[0]), nil
}

func (d *jsonReader) text() (string, error) {
	if !strings.HasPrefix(d.s[d.i:], "\"") {
		return "", d.bad("no string")
	}
	end := d.i + 1
	for ; end < len(d.s) && d.s[end] != '"'; end++ {
		if d.s[end] == '\\' {
			end++
		}
	}
	if end >= len(d.s) {
		return "", d.bad("a string without an end")
	}
	var out string
	if err := json.Unmarshal([]byte(d.s[d.i:end+1]), &out); err != nil {
		return "", d.bad("a bad string")
	}
	d.i = end + 1
	return out, nil
}

// Python's json.dumps(v, indent=2)
func dumps(v any) string {
	var b strings.Builder
	dump(&b, v, "")
	return b.String()
}

func dump(b *strings.Builder, v any, pad string) {
	in := pad + "  "
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case string:
		quote(b, x)
	case json.Number:
		b.WriteString(string(x))
	case int:
		b.WriteString(strconv.Itoa(x))
	case float64:
		switch s := repr(x); s {
		case "nan":
			b.WriteString("NaN")
		case "inf":
			b.WriteString("Infinity")
		case "-inf":
			b.WriteString("-Infinity")
		default:
			b.WriteString(s)
		}
	case []float64:
		list := make([]any, len(x))
		for i, f := range x {
			list[i] = f
		}
		dump(b, list, pad)
	case []any:
		if len(x) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("[")
		for i, e := range x {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("\n" + in)
			dump(b, e, in)
		}
		b.WriteString("\n" + pad + "]")
	case *obj:
		if len(x.keys) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteString("{")
		for i, k := range x.keys {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("\n" + in)
			quote(b, k)
			b.WriteString(": ")
			dump(b, x.m[k], in)
		}
		b.WriteString("\n" + pad + "}")
	default:
		panic(fmt.Sprintf("json: %T", v))
	}
}

func quote(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			switch {
			case r >= 32 && r < 127:
				b.WriteRune(r)
			case r > 0xffff:
				h, l := utf16.EncodeRune(r)
				fmt.Fprintf(b, `\u%04x\u%04x`, h, l)
			default:
				fmt.Fprintf(b, `\u%04x`, r)
			}
		}
	}
	b.WriteByte('"')
}
