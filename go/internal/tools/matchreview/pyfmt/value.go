// Package pyfmt prints and parses like the Python the tools were ported from.
package pyfmt

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Obj is a dict that keeps key order. JSON values are nil, bool, int64, Int, float64, string, []any, *Obj.
type Obj struct {
	Keys []string
	M    map[string]any
}

// Int is an integer too big for int64.
type Int string

func NewObj(kv ...any) *Obj {
	o := &Obj{M: map[string]any{}}
	for i := 0; i < len(kv); i += 2 {
		o.Set(kv[i].(string), kv[i+1])
	}
	return o
}

func (o *Obj) Set(k string, v any) {
	if _, ok := o.M[k]; !ok {
		o.Keys = append(o.Keys, k)
	}
	o.M[k] = v
}

func (o *Obj) Get(k string) any {
	if o == nil {
		return nil
	}
	return o.M[k]
}

func (o *Obj) Has(k string) bool {
	if o == nil {
		return false
	}
	_, ok := o.M[k]
	return ok
}

// Num is Python's float(v); ok is false for TypeError/ValueError.
func Num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	case Int:
		f, err := strconv.ParseFloat(string(x), 64)
		return f, err == nil || math.IsInf(f, 0)
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case string:
		x, ok := number(x)
		if !ok {
			return 0, false
		}
		if strings.EqualFold(strings.TrimLeft(x, "+-"), "nan") && len(x) <= 4 {
			return math.NaN(), true
		}
		f, err := strconv.ParseFloat(x, 64)
		return f, err == nil || math.IsInf(f, 0)
	}
	return 0, false
}

// number makes a string of a number one Go parses: no spaces around, no 1_000 underscores. Python takes no hex.
func number(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if strings.ContainsAny(s, "xXpP") {
		return s, false
	}
	if !strings.Contains(s, "_") {
		return s, true
	}
	digit := func(i int) bool { return i >= 0 && i < len(s) && s[i] >= '0' && s[i] <= '9' }
	for i := range len(s) {
		if s[i] == '_' && !(digit(i-1) && digit(i+1)) {
			return s, false
		}
	}
	return strings.ReplaceAll(s, "_", ""), true
}

// Whole is Python's int(s).
func Whole(s string) (int, bool) {
	s, ok := number(s)
	n, err := strconv.Atoi(s)
	return n, ok && err == nil
}

// Truthy is Python's bool(v).
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case *Obj:
		return len(x.Keys) > 0
	}
	f, ok := Num(v)
	return !ok || f != 0
}

// Float is Python's repr(float).
func Float(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	e := strconv.FormatFloat(f, 'e', -1, 64)
	exp, _ := strconv.Atoi(e[strings.IndexByte(e, 'e')+1:])
	if f != 0 && (exp < -4 || exp >= 16) {
		return e
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// F is '%...f' % v (one verb in format), with Python's nan and inf.
func F(format string, v float64) string {
	if !math.IsNaN(v) && !math.IsInf(v, 0) {
		return fmt.Sprintf(format, v)
	}
	i := strings.IndexByte(format, '%')
	j := i + 1
	for j < len(format) && strings.IndexByte("-+ 0123456789.", format[j]) >= 0 {
		j++
	}
	spec := format[i+1 : j]
	s := Float(v)
	if strings.Contains(spec, "+") && !strings.HasPrefix(s, "-") {
		s = "+" + s
	}
	w := strings.TrimLeft(spec, "-+ 0")
	if k := strings.IndexByte(w, '.'); k >= 0 {
		w = w[:k]
	}
	width, _ := strconv.Atoi(w)
	if pad := width - len(s); pad > 0 {
		if strings.HasPrefix(spec, "-") {
			s += strings.Repeat(" ", pad)
		} else {
			s = strings.Repeat(" ", pad) + s
		}
	}
	return format[:i] + s + format[j+1:]
}

// Repr is Python's repr() of a JSON value.
func Repr(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case Int:
		return string(x)
	case float64:
		return Float(x)
	case string:
		return ReprString(x)
	case []any:
		p := make([]string, len(x))
		for i, e := range x {
			p[i] = Repr(e)
		}
		return "[" + strings.Join(p, ", ") + "]"
	case *Obj:
		p := make([]string, len(x.Keys))
		for i, k := range x.Keys {
			p[i] = ReprString(k) + ": " + Repr(x.M[k])
		}
		return "{" + strings.Join(p, ", ") + "}"
	}
	return fmt.Sprint(v)
}

// Str is Python's str().
func Str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return Repr(v)
}

// a JSON string may hold half a surrogate pair; it is kept as the 3 bytes UTF-8 would give it and comes back out the same
func putRune(b *strings.Builder, r rune) {
	if utf16.IsSurrogate(r) {
		b.Write([]byte{0xe0 | byte(r>>12), 0x80 | byte(r>>6)&0x3f, 0x80 | byte(r)&0x3f})
		return
	}
	b.WriteRune(r)
}

func decodeRune(s string) (rune, int) {
	if len(s) >= 3 && s[0] == 0xed && s[1] >= 0xa0 && s[1] < 0xc0 && s[2]&0xc0 == 0x80 {
		return 0xd000 | rune(s[1]&0x3f)<<6 | rune(s[2]&0x3f), 3
	}
	return utf8.DecodeRuneInString(s)
}

func ReprString(s string) string {
	q := byte('\'')
	if strings.Contains(s, "'") && !strings.Contains(s, "\"") {
		q = '"'
	}
	var b strings.Builder
	b.WriteByte(q)
	for i := 0; i < len(s); {
		r, n := decodeRune(s[i:])
		i += n
		switch {
		case r == rune(q) || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == ' ' || unicode.IsPrint(r):
			b.WriteRune(r)
		case r < 256:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r > 0xffff:
			fmt.Fprintf(&b, `\U%08x`, r)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	b.WriteByte(q)
	return b.String()
}

// Dumps is json.dumps: indent < 0 means none, ensure_ascii on.
func Dumps(v any, indent int, sortKeys bool) string {
	var b strings.Builder
	dump(&b, v, indent, 0, sortKeys)
	return b.String()
}

func dumpString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, n := decodeRune(s[i:])
		i += n
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r >= 32 && r < 127:
			b.WriteRune(r)
		case r > 0xffff:
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(b, `\u%04x\u%04x`, hi, lo)
		default:
			fmt.Fprintf(b, `\u%04x`, r)
		}
	}
	b.WriteByte('"')
}

func dump(b *strings.Builder, v any, indent, depth int, sortKeys bool) {
	sep := func(i int) {
		if i > 0 {
			b.WriteByte(',')
			if indent < 0 {
				b.WriteByte(' ')
			}
		}
		if indent >= 0 {
			b.WriteByte('\n')
			b.WriteString(strings.Repeat(" ", indent*(depth+1)))
		}
	}
	end := func(c byte) {
		if indent >= 0 {
			b.WriteByte('\n')
			b.WriteString(strings.Repeat(" ", indent*depth))
		}
		b.WriteByte(c)
	}
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case string:
		dumpString(b, x)
	case float64:
		switch {
		case math.IsNaN(x):
			b.WriteString("NaN")
		case math.IsInf(x, 1):
			b.WriteString("Infinity")
		case math.IsInf(x, -1):
			b.WriteString("-Infinity")
		default:
			b.WriteString(Float(x))
		}
	case []any:
		if len(x) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteByte('[')
		for i, e := range x {
			sep(i)
			dump(b, e, indent, depth+1, sortKeys)
		}
		end(']')
	case *Obj:
		if len(x.Keys) == 0 {
			b.WriteString("{}")
			return
		}
		keys := x.Keys
		if sortKeys {
			keys = append([]string(nil), keys...)
			sort.Strings(keys)
		}
		b.WriteByte('{')
		for i, k := range keys {
			sep(i)
			dumpString(b, k)
			b.WriteString(": ")
			dump(b, x.M[k], indent, depth+1, sortKeys)
		}
		end('}')
	default:
		b.WriteString(Repr(x))
	}
}
