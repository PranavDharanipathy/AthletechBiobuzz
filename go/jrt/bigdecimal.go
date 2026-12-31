package jrt

import (
	"math"
	"math/big"
	"math/bits"
	"strconv"
)

// unscaled * 10^-scale; a double's exact value stays a double until somebody needs the digits
type BigDecimal struct {
	u     *big.Int
	scale int32
	x     float64
	lazy  bool
}

type MathContext struct{ precision int32 }

func NewMathContext(precision int32) *MathContext {
	if precision < 0 {
		panic(newThrowable(IllegalArgumentException_class, "Digits < 0", nil))
	}
	return &MathContext{precision}
}

func (m *MathContext) GetPrecision() int32 { return m.precision }

func (m *MathContext) ToString() string {
	return "precision=" + Str_int(m.precision) + " roundingMode=HALF_UP"
}

var (
	BigDecimal_ZERO = NewBigDecimal_int(0)
	BigDecimal_ONE  = NewBigDecimal_int(1)
	BigDecimal_TEN  = NewBigDecimal_int(10)
)

func NewBigDecimal_int(x int32) *BigDecimal       { return &BigDecimal{u: big.NewInt(int64(x))} }
func NewBigDecimal_long(x int64) *BigDecimal      { return &BigDecimal{u: big.NewInt(x)} }
func BigDecimal_valueOf_long(x int64) *BigDecimal { return NewBigDecimal_long(x) }
func BigDecimal_valueOf_long_int(x int64, scale int32) *BigDecimal {
	return &BigDecimal{u: big.NewInt(x), scale: scale}
}
func BigDecimal_valueOf_double(x float64) *BigDecimal {
	return NewBigDecimal_String(Double_toString(x))
}

func NewBigDecimal_double(x float64) *BigDecimal {
	if math.Abs(x) > math.MaxFloat64 || x != x {
		panic(newThrowable(NumberFormatException_class, "Infinite or NaN", nil))
	}
	return &BigDecimal{x: x, lazy: true}
}

// new BigDecimal(double): m * 2^e, for e < 0 = m*5^-e / 10^-e
func (d *BigDecimal) get() (*big.Int, int32) {
	if !d.lazy {
		return d.u, d.scale
	}
	b := bitsOf(d.x) & absMask
	m, e := b&(1<<52-1), int(b>>52)
	if e == 0 {
		e = 1
	} else {
		m |= 1 << 52
	}
	e -= 1075
	if m == 0 {
		return new(big.Int), 0
	}
	for m&1 == 0 {
		m >>= 1
		e++
	}
	u := new(big.Int).SetUint64(m)
	if e >= 0 {
		u.Lsh(u, uint(e))
		e = 0
	} else {
		u.Mul(u, new(big.Int).Exp(big.NewInt(5), big.NewInt(int64(-e)), nil))
	}
	if d.x < 0 {
		u.Neg(u)
	}
	return u, int32(-e)
}

func badNumber(m string) {
	panic(newThrowable(NumberFormatException_class, m, nil))
}

func NewBigDecimal_String(s string) *BigDecimal {
	nn(s)
	t := s
	neg := false
	if t != "" && (t[0] == '-' || t[0] == '+') {
		neg = t[0] == '-'
		t = t[1:]
	} else if t == "" {
		badNumber(NullString)
	}
	short := u16Len(t) <= 18
	digits := make([]byte, 0, len(t))
	scale, exp, dot := int64(0), int64(0), false
	for i, w := 0, 0; i < len(t); i += w {
		var c rune
		c, w = decode(t[i:])
		if d, ok := digitValue(c); ok && d < 10 {
			digits = append(digits, byte('0'+d))
			if dot {
				scale++
			}
			continue
		}
		if c == '.' {
			if dot {
				badNumber("Character array contains more than one decimal point.")
			}
			dot = true
			continue
		}
		if c|32 != 'e' {
			if short {
				badNumber("Character " + Str_char(String_charAt(t[i:], 0)) + ` is neither a decimal digit number, decimal point, nor "e" notation exponential mark.`)
			}
			badNumber(`Character array is missing "e" notation exponential mark.`)
		}
		exp = decimalExponent(s, len(s)-len(t)+i+1)
		break
	}
	if len(digits) == 0 {
		badNumber("No digits found.")
	}
	u, _ := new(big.Int).SetString(bstr(digits), 10)
	if neg {
		u.Neg(u)
	}
	if exp != 0 {
		if scale -= exp; scale != int64(int32(scale)) {
			badNumber("Scale out of range.")
		}
	}
	return &BigDecimal{u: u, scale: int32(scale)}
}

func decimalExponent(s string, i int) int64 {
	t := toUTF16(s[i:])
	neg := len(t) > 0 && t[0] == '-'
	if len(t) > 0 && (neg || t[0] == '+') {
		t = t[1:]
	}
	if len(t) == 0 {
		badNumber(NullString)
	}
	for len(t) > 10 && Character_digit(t[0], 10) == 0 {
		t = t[1:]
	}
	if len(t) > 10 {
		badNumber("Too many nonzero exponent digits.")
	}
	v := int64(0)
	for _, c := range t {
		d := Character_digit(c, 10)
		if d < 0 {
			badNumber("Not a digit.")
		}
		v = v*10 + int64(d)
	}
	if neg {
		v = -v
	}
	if v != int64(int32(v)) {
		badNumber("Exponent overflow.")
	}
	return v
}

func scale32(s int64) int32 {
	if s != int64(int32(s)) {
		m := "Overflow"
		if s > 0 {
			m = "Underflow"
		}
		panic(newThrowable(ArithmeticException_class, m, nil))
	}
	return int32(s)
}

func (d *BigDecimal) Signum() int32 {
	if d.lazy {
		return int32(Math_signum(d.x))
	}
	return int32(d.u.Sign())
}

func (d *BigDecimal) Scale() int32 { _, s := d.get(); return s }

func (d *BigDecimal) Precision() int32 {
	u, _ := d.get()
	return int32(len(new(big.Int).Abs(u).String()))
}

// |d| as digits and the exponent of the first one
func (d *BigDecimal) digits() ([]byte, int) {
	u, s := d.get()
	b := u.Append(nil, 10)
	if b[0] == '-' {
		b = b[1:]
	}
	return b, len(b) - 1 - int(s)
}

func (d *BigDecimal) Add(o *BigDecimal) *BigDecimal {
	a, b, s := align(d, o)
	return &BigDecimal{u: new(big.Int).Add(a, b), scale: s}
}

func (d *BigDecimal) Subtract(o *BigDecimal) *BigDecimal {
	a, b, s := align(d, o)
	return &BigDecimal{u: new(big.Int).Sub(a, b), scale: s}
}

func tenTo(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

func align(d, o *BigDecimal) (*big.Int, *big.Int, int32) {
	a, s := NotNull(d).get()
	b, t := NotNull(o).get()
	if s < t {
		a, s = new(big.Int).Mul(a, tenTo(int(t)-int(s))), t
	} else if t < s {
		b = new(big.Int).Mul(b, tenTo(int(s)-int(t)))
	}
	return a, b, s
}

func (d *BigDecimal) Multiply(o *BigDecimal) *BigDecimal {
	a, s := d.get()
	b, t := NotNull(o).get()
	return &BigDecimal{u: new(big.Int).Mul(a, b), scale: scale32(int64(s) + int64(t))}
}

func (d *BigDecimal) Negate() *BigDecimal {
	u, s := d.get()
	return &BigDecimal{u: new(big.Int).Neg(u), scale: s}
}

func (d *BigDecimal) Abs() *BigDecimal {
	if d.Signum() < 0 {
		return d.Negate()
	}
	return d
}

// HALF_UP
func (d *BigDecimal) Round(m *MathContext) *BigDecimal {
	p := int(NotNull(m).precision)
	if p == 0 {
		return d
	}
	if d.lazy && d.x != 0 && p <= 17 {
		if r := roundLazy(d.x, p); r != nil {
			return r
		}
	}
	u, s := d.get()
	b := u.Append(nil, 10)
	neg := b[0] == '-'
	if neg {
		b = b[1:]
	}
	if len(b) <= p {
		return &BigDecimal{u: u, scale: s}
	}
	drop := len(b) - p
	r, _ := new(big.Int).SetString(string(b[:p]), 10)
	if b[p] >= '5' {
		r.Add(r, big.NewInt(1))
		if len(r.String()) > p {
			r.Quo(r, big.NewInt(10))
			drop++
		}
	}
	if neg {
		r.Neg(r)
	}
	return &BigDecimal{u: r, scale: scale32(int64(s) - int64(drop))}
}

var pow10int = func() (p [19]uint64) {
	p[0] = 1
	for i := 1; i < len(p); i++ {
		p[i] = p[i-1] * 10
	}
	return p
}()

// strconv rounds the exact value half to even: right unless it is a tie. nil = the slow way
func roundLazy(x float64, p int) *BigDecimal {
	b := bitsOf(x) & absMask
	m, e := b&(1<<52-1)|1<<52, int(b>>52)-1075
	if e < -1000 || e >= 0 {
		return nil
	}
	z := bits.TrailingZeros64(m)
	m >>= z
	k := -(e + z)
	if k <= 27 {
		v, scale := m, 0
		hi := uint64(0)
		if k <= 0 {
			if v <<= -k; v >= pow10int[p] {
				return nil
			}
		} else {
			f := uint64(1)
			for i := 0; i < k; i++ {
				f *= 5
			}
			hi, v = bits.Mul64(v, f)
			scale = k
		}
		if hi == 0 && v < pow10int[p] {
			n := int64(v)
			if x < 0 {
				n = -n
			}
			return &BigDecimal{u: big.NewInt(n), scale: int32(scale)}
		}
		if hi == 0 && v < pow10int[p+1] {
			return nil
		}
	}
	var t [40]byte
	s := strconv.AppendFloat(t[:0], math.Abs(x), 'e', p-1, 64)
	v, i := int64(0), 0
	for ; s[i] != 'e'; i++ {
		if s[i] != '.' {
			v = v*10 + int64(s[i]-'0')
		}
	}
	e10, _ := strconv.Atoi(string(s[i+1:]))
	if x < 0 {
		v = -v
	}
	return &BigDecimal{u: big.NewInt(v), scale: int32(p - 1 - e10)}
}

func (d *BigDecimal) SetScale_int_RoundingMode(n int32, mode any) *BigDecimal {
	u, s := d.get()
	if n >= s {
		return &BigDecimal{u: new(big.Int).Mul(u, tenTo(int(n-s))), scale: n}
	}
	if m := ToString(mode); m != "HALF_UP" {
		panic(newThrowable(UnsupportedOperationException_class, "jrt: RoundingMode."+m, nil))
	}
	q := tenTo(int(s - n))
	h := new(big.Int).Rsh(q, 1)
	r := new(big.Int).Abs(u)
	r.Quo(r.Add(r, h), q)
	if u.Sign() < 0 {
		r.Neg(r)
	}
	return &BigDecimal{u: r, scale: n}
}

func (d *BigDecimal) StripTrailingZeros() *BigDecimal {
	u, s := d.get()
	if u.Sign() == 0 {
		return BigDecimal_ZERO
	}
	if u.IsInt64() {
		v := u.Int64()
		if v%10 != 0 {
			return &BigDecimal{u: u, scale: s}
		}
		for v%10 == 0 {
			v /= 10
			s--
		}
		return &BigDecimal{u: big.NewInt(v), scale: s}
	}
	t := u.String()
	n := len(t)
	for t[n-1] == '0' {
		n--
	}
	r, _ := new(big.Int).SetString(t[:n], 10)
	return &BigDecimal{u: r, scale: s - int32(len(t)-n)}
}

func (d *BigDecimal) ToPlainString() string {
	u, s := d.get()
	var t [48]byte
	b := u.Append(t[:0], 10)
	neg := b[0] == '-'
	if neg {
		b = b[1:]
	}
	o := make([]byte, 0, len(b)+max(int(s), -int(s))+3)
	if neg {
		o = append(o, '-')
	}
	switch {
	case s <= 0:
		o = append(o, b...)
		if u.Sign() != 0 {
			o = appendRepeat(o, zeros, int(-s))
		}
	case len(b) > int(s):
		n := len(b) - int(s)
		o = append(append(append(o, b[:n]...), '.'), b[n:]...)
	default:
		o = append(o, '0', '.')
		o = append(appendRepeat(o, zeros, int(s)-len(b)), b...)
	}
	return bstr(o)
}

func (d *BigDecimal) ToString() string {
	u, s := d.get()
	if s == 0 {
		return u.String()
	}
	b := new(big.Int).Abs(u).String()
	adj := -int64(s) + int64(len(b)-1)
	if s >= 0 && adj >= -6 {
		return d.ToPlainString()
	}
	o := ""
	if u.Sign() < 0 {
		o = "-"
	}
	o += b[:1]
	if len(b) > 1 {
		o += "." + b[1:]
	}
	if adj != 0 {
		o += "E"
		if adj > 0 {
			o += "+"
		}
		o += strconv.FormatInt(adj, 10)
	}
	return o
}

func (d *BigDecimal) DoubleValue() float64 {
	if d.lazy {
		return d.x + 0
	}
	v, _ := strconv.ParseFloat(d.u.String()+"e"+strconv.Itoa(-int(d.scale)), 64)
	return v + 0
}

func (d *BigDecimal) LongValue() int64 {
	u, s := d.get()
	if s > 0 {
		u = new(big.Int).Quo(u, tenTo(int(s)))
	} else if s < 0 {
		u = new(big.Int).Mul(u, tenTo(int(-s)))
	}
	m := new(big.Int).And(u, new(big.Int).SetUint64(math.MaxUint64))
	return int64(m.Uint64())
}

func (d *BigDecimal) IntValue() int32 { return int32(d.LongValue()) }

func (d *BigDecimal) CompareTo(o any) int32 {
	x, ok := o.(*BigDecimal)
	if !ok {
		panic(classCast(o, "java.math.BigDecimal"))
	}
	a, b, _ := align(d, x)
	return int32(a.Cmp(b))
}

func (d *BigDecimal) Equals(o any) bool {
	x, ok := o.(*BigDecimal)
	if !ok || x == nil {
		return false
	}
	a, s := d.get()
	b, t := x.get()
	return s == t && a.Cmp(b) == 0
}

func (d *BigDecimal) HashCode() int32 {
	u, s := d.get()
	h := int32(0)
	b := new(big.Int).Abs(u).Bytes()
	for len(b)%4 != 0 {
		b = append([]byte{0}, b...)
	}
	for i := 0; i < len(b); i += 4 {
		h = 31*h + int32(uint32(b[i])<<24|uint32(b[i+1])<<16|uint32(b[i+2])<<8|uint32(b[i+3]))
	}
	return 31*h*int32(u.Sign()) + s
}

func (d *BigDecimal) JavaClass() string { return "java.math.BigDecimal" }
