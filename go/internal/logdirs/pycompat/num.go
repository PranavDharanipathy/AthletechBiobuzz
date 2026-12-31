// Package pycompat prints and parses the way the old Python tools did.
package pycompat

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// F is a float64 whose %f / %g print Python's nan and inf.
type F float64

func (f F) Format(s fmt.State, verb rune) {
	v := float64(f)
	format := fmt.FormatString(s, verb)
	if !math.IsNaN(v) && !math.IsInf(v, 0) {
		fmt.Fprintf(s, format, v)
		return
	}
	text := "nan"
	if math.IsInf(v, 0) {
		text = "inf"
	}
	if math.IsInf(v, -1) {
		text = "-inf"
	} else if s.Flag('+') {
		text = "+" + text
	}
	width, _ := s.Width()
	if pad := width - len(text); pad > 0 {
		if s.Flag('-') {
			text += strings.Repeat(" ", pad)
		} else {
			text = strings.Repeat(" ", pad) + text
		}
	}
	fmt.Fprint(s, text)
}

// Repr is Python's repr(float).
func Repr(v float64) string { return string(AppendRepr(nil, v)) }

func AppendRepr(b []byte, v float64) []byte {
	switch {
	case math.IsNaN(v):
		return append(b, "nan"...)
	case math.IsInf(v, 1):
		return append(b, "inf"...)
	case math.IsInf(v, -1):
		return append(b, "-inf"...)
	}
	a := math.Abs(v)
	if a != 0 && (a < 1e-4 || a >= 1e16) {
		return strconv.AppendFloat(b, v, 'e', -1, 64)
	}
	start := len(b)
	b = strconv.AppendFloat(b, v, 'f', -1, 64)
	for _, c := range b[start:] {
		if c == '.' {
			return b
		}
	}
	return append(b, '.', '0')
}

// Sum is Python 3.12+'s sum() of floats (Neumaier).
func Sum(values []float64) float64 {
	var s, c float64
	for _, x := range values {
		t := s + x
		if math.Abs(s) >= math.Abs(x) {
			c += (s - t) + x
		} else {
			c += (x - t) + s
		}
		s = t
	}
	if c != 0 && !math.IsInf(c, 0) && !math.IsNaN(c) {
		return s + c
	}
	return s
}

// Float is Python's float(): surrounding spaces, nan, inf, infinity, 1_000, overflow to inf; no hex.
func Float(s string) (float64, error) {
	t := strings.TrimSpace(s)
	bad := &strconv.NumError{Func: "ParseFloat", Num: s, Err: strconv.ErrSyntax}
	if strings.ContainsAny(t, "xXpP") {
		return 0, bad
	}
	if len(t) == 4 && (t[0] == '-' || t[0] == '+') && strings.EqualFold(t[1:], "nan") {
		return math.NaN(), nil
	}
	if strings.Contains(t, "_") {
		for i := range len(t) {
			if t[i] == '_' && (i == 0 || i == len(t)-1 || !digit(t[i-1]) || !digit(t[i+1])) {
				return 0, bad
			}
		}
		t = strings.ReplaceAll(t, "_", "")
	}
	v, err := strconv.ParseFloat(t, 64)
	if errors.Is(err, strconv.ErrRange) {
		err = nil
	}
	return v, err
}

func digit(c byte) bool { return c >= '0' && c <= '9' }
