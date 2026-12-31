package jrt

import (
	"math"
	"strconv"
	"strings"
)

var pow10 = [16]float64{1, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11, 1e12, 1e13, 1e14, 1e15}

const zeros = "0000000000000000000000000000000000000000000000000000000000000000"

func (s *spec) double(b []byte, x float64) []byte {
	at := len(b)
	up := s.flags&fUpper != 0
	if x != x {
		if up {
			return s.word(append(b, "NAN"...), at)
		}
		return s.word(append(b, "NaN"...), at)
	}
	neg := math.Signbit(x)
	x = math.Abs(x)
	b = s.sign(b, neg)
	num := len(b)
	if x > math.MaxFloat64 {
		if up {
			b = append(b, "INFINITY"...)
		} else {
			b = append(b, "Infinity"...)
		}
		if neg && s.flags&fParen != 0 {
			b = append(b, ')')
		}
		return s.word(b, at)
	}
	prec := s.prec
	if prec == -1 {
		prec = 6
	}
	if s.conv == 'f' {
		if prec < len(pow10) {
			// far enough from a tie the digits past the double can't change the rounding
			if v := float64(x * pow10[prec]); v < 1<<40 {
				q := uint64(v)
				d := v - float64(q)
				if d < 0.499 {
					return s.finish(s.scaled(b, q, prec), at, num, neg)
				}
				if d > 0.501 {
					return s.finish(s.scaled(b, q+1, prec), at, num, neg)
				}
			}
		}
	}
	if s.conv == 'a' {
		return s.hexFloat(b, x, at, neg)
	}
	var t [24]byte
	d, e := t[:0], 0
	if x != 0 {
		d, e = shortest(d, x, 64)
	}
	return s.finish(s.digits(b, d, e, prec), at, num, neg)
}

// NaN and Infinity: spaces, never zeros
func (s *spec) word(b []byte, at int) []byte {
	t := *s
	t.flags &= fLeft
	return t.justify(b, at)
}

func (s *spec) scaled(b []byte, q uint64, prec int) []byte {
	if prec == 0 {
		b = strconv.AppendUint(b, q, 10)
		if s.flags&fAlt != 0 {
			b = append(b, '.')
		}
		return b
	}
	var t [24]byte
	i := len(t)
	for n := 0; q > 0 || n <= prec; n++ {
		if n == prec {
			i--
			t[i] = '.'
		}
		i--
		t[i] = byte('0' + q%10)
		q /= 10
	}
	return append(b, t[i:]...)
}

// HALF_UP to keep digits; no digits left = zero
func roundDigits(d []byte, e, keep int) ([]byte, int) {
	if keep >= len(d) {
		return d, e
	}
	if keep < 0 {
		return d[:0], 0
	}
	if d[keep] < '5' {
		if keep == 0 {
			return d[:0], 0
		}
		return d[:keep], e
	}
	for keep--; keep >= 0; keep-- {
		if d[keep] != '9' {
			d[keep]++
			return d[:keep+1], e
		}
	}
	d[0] = '1'
	return d[:1], e + 1
}

// the value d[0].d[1:] * 10^e, zero = no digits
func (s *spec) digits(b, d []byte, e, prec int) []byte {
	switch s.conv {
	case 'f':
		d, e = roundDigits(d, e, e+1+prec)
		return s.plain(b, d, e, prec)
	case 'e':
		d, e = roundDigits(d, e, prec+1)
		return s.scientific(b, d, e, prec)
	}
	prec = max(prec, 1)
	d, e = roundDigits(d, e, prec)
	if e >= -4 && e < prec {
		return s.plain(b, d, e, prec-1-e)
	}
	return s.scientific(b, d, e, prec-1)
}

func (s *spec) plain(b, d []byte, e, prec int) []byte {
	if len(d) == 0 || e < 0 {
		b = append(b, '0')
	} else {
		n := min(e+1, len(d))
		b = append(b, d[:n]...)
		b = appendRepeat(b, zeros, e+1-n)
		d = d[n:]
		e = -1
	}
	if prec <= 0 {
		if s.flags&fAlt != 0 {
			b = append(b, '.')
		}
		return b
	}
	b = append(b, '.')
	if len(d) == 0 {
		return appendRepeat(b, zeros, prec)
	}
	b = appendRepeat(b, zeros, -1-e)
	b = append(b, d...)
	return appendRepeat(b, zeros, prec-(-1-e)-len(d))
}

func (s *spec) scientific(b, d []byte, e, prec int) []byte {
	if len(d) == 0 {
		d = append(d, '0')
	}
	b = append(b, d[0])
	if prec > 0 {
		b = append(b, '.')
		b = append(b, d[1:]...)
		b = appendRepeat(b, zeros, prec-(len(d)-1))
	} else if s.flags&fAlt != 0 {
		b = append(b, '.')
	}
	c, sign := byte('e'), byte('+')
	if s.flags&fUpper != 0 {
		c = 'E'
	}
	if e < 0 {
		sign, e = '-', -e
	}
	b = append(b, c, sign)
	if e < 10 {
		b = append(b, '0')
	}
	return strconv.AppendInt(b, int64(e), 10)
}

func (s *spec) decimal(b []byte, v *BigDecimal) []byte {
	at := len(b)
	neg := v.Signum() < 0
	b = s.sign(b, neg)
	num := len(b)
	d, e := v.digits()
	prec := s.prec
	if prec == -1 {
		prec = 6
	}
	if v.Signum() == 0 {
		// a zero keeps its scale in %e, and in %g when it has one
		if s.conv == 'e' {
			return s.finish(s.scientific(b, nil, e, prec), at, num, neg)
		}
		if s.conv == 'g' && e != 0 {
			return s.finish(s.scientific(b, nil, e, max(prec, 1)-1), at, num, neg)
		}
		d, e = nil, 0
	}
	return s.finish(s.digits(b, d, e, prec), at, num, neg)
}

func (s *spec) hexFloat(b []byte, x float64, at int, neg bool) []byte {
	prec := s.prec
	switch prec {
	case -1:
		prec = 0
	case 0:
		prec = 1
	}
	h := hexDouble(x, prec)
	p := strings.IndexByte(h, 'p')
	m := h[:p]
	for i := len(m) - 2; i < prec; i++ {
		m += "0"
	}
	t := "0x"
	n := s.width - len(h) - 2
	if neg || s.flags&(fPlus|fSpace) != 0 {
		n--
	}
	if s.flags&fZero != 0 && n > 0 {
		t += strings.Repeat("0", n)
	}
	t += m + h[p:]
	if s.flags&fUpper != 0 {
		t = strings.ToUpper(t)
	}
	return s.word(append(b, t...), at)
}

func hexDouble(x float64, prec int) string {
	if x == 0 || prec == 0 || prec >= 13 {
		return Double_toHexString(x)[2:]
	}
	sub := x < Double_MIN_NORMAL
	if sub {
		x *= 1 << 54
	}
	sh := uint(52 - prec*4)
	u := bitsOf(x)
	n := u >> sh
	if r, half := u&(1<<sh-1), uint64(1)<<(sh-1); r > half || r == half && n&1 != 0 {
		n++
	}
	r := fromBits(n << sh)
	if math.IsInf(r, 0) {
		return "1.0p1024"
	}
	h := Double_toHexString(r)[2:]
	if sub {
		p := strings.IndexByte(h, 'p')
		e, _ := strconv.Atoi(h[p+1:])
		h = h[:p+1] + strconv.Itoa(e-54)
	}
	return h
}

func Double_toHexString(x float64) string {
	if math.Abs(x) > math.MaxFloat64 || x != x {
		return Double_toString(x)
	}
	t := "0x"
	if math.Signbit(x) {
		t = "-0x"
	}
	u := bitsOf(x) & absMask
	if u == 0 {
		return t + "0.0p0"
	}
	m := strings.TrimRight(strconv.FormatUint(u&(1<<52-1)|1<<52, 16)[1:], "0")
	if m == "" {
		m = "0"
	}
	if e := int(u >> 52); e != 0 {
		return t + "1." + m + "p" + strconv.Itoa(e-1023)
	}
	return t + "0." + m + "p-1022"
}
