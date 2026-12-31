package jrt

import (
	"math"
	"math/bits"
)

// a % b on doubles: exact
func Mod_double(a, b float64) float64 {
	x, y := bitsOf(a)&absMask, bitsOf(b)&absMask
	if y == 0 || x >= 0x7ff<<52 || y > 0x7ff<<52 {
		return math.NaN()
	}
	if x < y {
		return a
	}
	if x == y {
		return math.Copysign(0, a)
	}
	ex, ey := int(x>>52), int(y>>52)
	mx, my := x&(1<<52-1), y&(1<<52-1)
	if ex == 0 {
		ex = 1
	} else {
		mx |= 1 << 52
	}
	if ey == 0 {
		ey = 1
	} else {
		my |= 1 << 52
	}
	for d := ex - ey; ; {
		mx %= my
		if d == 0 || mx == 0 {
			break
		}
		k := min(d, bits.LeadingZeros64(mx))
		mx <<= uint(k)
		d -= k
	}
	if mx == 0 {
		return math.Copysign(0, a)
	}
	k := min(bits.LeadingZeros64(mx)-11, ey-1)
	mx <<= uint(k)
	e := ey - k
	r := mx
	if mx>>52 != 0 {
		r = mx&(1<<52-1) | uint64(e)<<52
	}
	return fromBits(r | bitsOf(a)&signBit)
}

func Math_IEEEremainder(x, p float64) float64 {
	bx, bp := bitsOf(x)&absMask, bitsOf(p)&absMask
	if bp == 0 || bx >= 0x7ff<<52 || bp > 0x7ff<<52 {
		return math.NaN()
	}
	sx := bitsOf(x) & signBit
	if bp < 0x7fe<<52 {
		x = Mod_double(x, p+p)
	}
	if bitsOf(x)&absMask == bp {
		return float64(fromBits(sx) * 0)
	}
	x, p = math.Abs(x), math.Abs(p)
	if bp < 0x0020000000000000 {
		if x+x > p {
			x -= p
			if x+x >= p {
				x -= p
			}
		}
	} else {
		h := float64(0.5 * p)
		if x > h {
			x -= p
			if x >= h {
				x -= p
			}
		}
	}
	return fromBits(bitsOf(x) ^ sx)
}
