package py

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// one float verb ("%+5.1f") as Python prints it
func F(verb string, x float64) string {
	if !math.IsNaN(x) && !math.IsInf(x, 0) {
		return fmt.Sprintf(verb, x)
	}
	text := strings.ToLower(strings.TrimPrefix(strconv.FormatFloat(x, 'f', -1, 64), "+"))
	flags, _, _ := strings.Cut(verb[1:len(verb)-1], ".")
	if width := strings.TrimPrefix(flags, "+"); width != flags {
		flags = width
		if text[0] != '-' {
			text = "+" + text
		}
	}
	return fmt.Sprintf("%"+flags+"s", text)
}

// repr(float)
func Repr(x float64) string {
	switch {
	case math.IsNaN(x):
		return "nan"
	case math.IsInf(x, 1):
		return "inf"
	case math.IsInf(x, -1):
		return "-inf"
	}
	a := math.Abs(x)
	if a != 0 && (a < 1e-4 || a >= 1e16) {
		return strconv.FormatFloat(x, 'e', -1, 64)
	}
	s := strconv.FormatFloat(x, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// round(x, n)
func Round(x float64, n int) float64 {
	r, err := strconv.ParseFloat(strconv.FormatFloat(x, 'f', n, 64), 64)
	if err != nil {
		return x
	}
	return r
}

// repr(str)
func Quote(s string) string {
	q := '\''
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		q = '"'
	}
	var b strings.Builder
	b.WriteRune(q)
	for _, r := range s {
		switch {
		case r == q || r == '\\':
			b.WriteRune('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case strconv.IsPrint(r):
			b.WriteRune(r)
		case r < 0x100:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r < 0x10000:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			fmt.Fprintf(&b, `\U%08x`, r)
		}
	}
	b.WriteRune(q)
	return b.String()
}

// float(str)
func ParseFloat(s string) (float64, error) {
	t := strings.TrimSpace(s)
	bad := fmt.Errorf("could not convert string to float: %s", Quote(s))
	if strings.ContainsAny(t, "xX") {
		return 0, bad
	}
	if n := strings.ToLower(t); n == "+nan" || n == "-nan" {
		return math.NaN(), nil
	}
	v, err := strconv.ParseFloat(t, 64)
	if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
		return v, nil
	}
	if err != nil {
		return 0, bad
	}
	return v, nil
}
