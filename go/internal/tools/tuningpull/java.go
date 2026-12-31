package tuningpull

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// the few Java number rules the results depend on, so the files come out like the old Java analyzer's

func trim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
}

// String.split(","): empty fields at the end are dropped
func split(s string) []string {
	if s == "" {
		return []string{""}
	}
	p := strings.Split(s, ",")
	for len(p) > 0 && p[len(p)-1] == "" {
		p = p[:len(p)-1]
	}
	return p
}

// Double.parseDouble
func parseDouble(s string) (float64, bool) {
	s = trim(s)
	body := s
	if s != "" && (s[0] == '+' || s[0] == '-') {
		body = s[1:]
	}
	if body == "NaN" {
		return math.NaN(), true
	}
	if body != "Infinity" {
		if n := len(body); n > 1 && strings.IndexByte("dDfF", body[n-1]) >= 0 && (!strings.ContainsAny(body, "xX") || strings.ContainsAny(body, "pP")) {
			s = s[:len(s)-1]
		}
		if strings.ContainsAny(s, "_nNiI") {
			return 0, false
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, false
	}
	return v, true
}

func parse(s string) float64 {
	if v, ok := parseDouble(s); ok {
		return v
	}
	return math.NaN()
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// Math.round, as a double
func roundHalfUp(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	f := math.Floor(v)
	if v-f >= 0.5 {
		f++
	}
	return math.Max(math.MinInt64, math.Min(math.MaxInt64, f)) + 0
}

func round(v float64, digits int) float64 {
	scale := math.Pow10(digits)
	return roundHalfUp(v*scale) / scale
}

func notANumber(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case v > 0:
		return "Infinity"
	}
	return "-Infinity"
}

// shortest decimal digits of |v|, worth 0.d1d2... x 10^point
func decimal(v float64) (digits string, point int) {
	if v == 0 {
		return "0", 1
	}
	mant, exp, _ := strings.Cut(strconv.FormatFloat(math.Abs(v), 'e', -1, 64), "e")
	e, _ := strconv.Atoi(exp)
	return strings.Replace(mant, ".", "", 1), e + 1
}

// keep n digits, half up
func roundDigits(digits string, point, n int) (string, int) {
	if n >= len(digits) {
		return digits, point
	}
	if n < 0 {
		return "0", 1
	}
	b := []byte(digits[:n])
	if digits[n] < '5' {
		return string(b), point
	}
	for i := n - 1; i >= 0; i-- {
		if b[i] < '9' {
			b[i]++
			return string(b), point
		}
		b[i] = '0'
	}
	return "1" + string(b), point + 1
}

func place(digits string, point, decimals int) string {
	at := func(i int) byte {
		if i >= 0 && i < len(digits) {
			return digits[i]
		}
		return '0'
	}
	var b strings.Builder
	if point <= 0 {
		b.WriteByte('0')
	}
	for i := 0; i < point; i++ {
		b.WriteByte(at(i))
	}
	if decimals > 0 {
		b.WriteByte('.')
		for i := 0; i < decimals; i++ {
			b.WriteByte(at(point + i))
		}
	}
	return b.String()
}

// %.Nf: Java rounds the shortest decimal half up, not the exact binary value half even
func fixed(v float64, decimals int) string {
	if !finite(v) {
		return notANumber(v)
	}
	d, p := decimal(v)
	d, p = roundDigits(d, p, p+decimals)
	s := place(d, p, decimals)
	if math.Signbit(v) {
		return "-" + s
	}
	return s
}

// %+.Nf
func signed(v float64, decimals int) string {
	s := fixed(v, decimals)
	if !math.IsNaN(v) && !math.Signbit(v) {
		return "+" + s
	}
	return s
}

// %.6g
func general6(v float64) string {
	if !finite(v) {
		return notANumber(v)
	}
	d, p := decimal(v)
	d, p = roundDigits(d, p, 6)
	sign := ""
	if math.Signbit(v) {
		sign = "-"
	}
	e := p - 1
	if v == 0 || (e >= -4 && e < 6) {
		return sign + place(d, p, 6-p)
	}
	es := "+"
	if e < 0 {
		es, e = "-", -e
	}
	if e < 10 {
		es += "0"
	}
	return sign + place(d, 1, 5) + "e" + es + strconv.Itoa(e)
}

// how a number goes into TunedConstants
func number(v float64) string {
	if math.IsNaN(v) {
		return "Double.NaN"
	}
	if v == math.RoundToEven(v) && math.Abs(v) < 1e9 {
		return fixed(v, 0)
	}
	s := general6(v)
	if strings.Contains(s, "e") || !strings.Contains(s, ".") {
		return s
	}
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}
