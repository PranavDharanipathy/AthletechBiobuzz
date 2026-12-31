package shotvideo

import (
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"

	"biobuzz/internal/robotlog"
)

// 1_000 is a number in Python
func underscores(s string) string {
	b := []byte(s)
	digit := func(i int) bool { return i >= 0 && i < len(s) && s[i] >= '0' && s[i] <= '9' }
	out := b[:0]
	for i := range len(s) {
		if s[i] != '_' || !digit(i-1) || !digit(i+1) {
			out = append(out, s[i])
		}
	}
	return string(out)
}

func parseFloat(s string) (float64, error) {
	if strings.ContainsAny(s, "xX") {
		return 0, strconv.ErrSyntax
	}
	if strings.Contains(s, "_") {
		s = underscores(strings.TrimSpace(s))
	}
	return robotlog.ParseFloat(s)
}

var pyRepr = robotlog.PyRepr

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// finite() of a csv cell
func finiteS(s string) bool {
	x, err := parseFloat(s)
	return err == nil && finite(x)
}

// Python's '%.Nf' (nan, inf)
func ff(x float64, prec int) string {
	switch {
	case math.IsNaN(x):
		return "nan"
	case math.IsInf(x, 1):
		return "inf"
	case math.IsInf(x, -1):
		return "-inf"
	}
	return strconv.FormatFloat(x, 'f', prec, 64)
}

// '%+.Nf'
func fp(x float64, prec int) string {
	s := ff(x, prec)
	if !strings.HasPrefix(s, "-") {
		s = "+" + s
	}
	return s
}

// '%.Ng'
func fg(x float64, prec int) string {
	if !finite(x) {
		return ff(x, 0)
	}
	return strconv.FormatFloat(x, 'g', prec, 64)
}

// Python's repr(float)
func repr(x float64) string {
	if !finite(x) {
		return ff(x, 0)
	}
	e := strconv.FormatFloat(x, 'e', -1, 64)
	exp, _ := strconv.Atoi(e[strings.IndexByte(e, 'e')+1:])
	if x != 0 && (exp < -4 || exp >= 16) {
		return e
	}
	s := strconv.FormatFloat(x, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

func reprList(v []float64) string {
	out := make([]string, len(v))
	for i, x := range v {
		out[i] = repr(x)
	}
	return "[" + strings.Join(out, ", ") + "]"
}

// [round(x) for x in v]
func intList(v []float64) string {
	out := make([]string, len(v))
	for i, x := range v {
		out[i] = strconv.FormatFloat(math.RoundToEven(x), 'f', 0, 64)
	}
	return "[" + strings.Join(out, ", ") + "]"
}

// Python's text mode on write
func textMode(s string) string {
	if runtime.GOOS == "windows" {
		return strings.ReplaceAll(s, "\n", "\r\n")
	}
	return s
}

func writeText(path, s string) error { return os.WriteFile(path, []byte(textMode(s)), 0o666) }

func appendText(path, s string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o666)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(textMode(s)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
