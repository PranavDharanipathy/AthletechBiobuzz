package jrt

import "math"

const (
	piO2Hi = 1.57079632679489655800e+00
	piO2Lo = 6.12323399573676603587e-17
	piO4Hi = 7.85398163397448278999e-01
	piLo   = 1.2246467991473531772e-16
)

func asinR(t float64) float64 {
	const (
		pS0 = 1.66666666666666657415e-01
		pS1 = -3.25565818622400915405e-01
		pS2 = 2.01212532134862925881e-01
		pS3 = -4.00555345006794114027e-02
		pS4 = 7.91534994289814532176e-04
		pS5 = 3.47933107596021167570e-05
		qS1 = -2.40339491173441421878e+00
		qS2 = 2.02094576023350569471e+00
		qS3 = -6.88283971605453293030e-01
		qS4 = 7.70381505559019352791e-02
	)
	p := float64(t * (pS0 + float64(t*(pS1+float64(t*(pS2+float64(t*(pS3+float64(t*(pS4+float64(t*pS5)))))))))))
	q := 1 + float64(t*(qS1+float64(t*(qS2+float64(t*(qS3+float64(t*qS4)))))))
	return p / q
}

func Math_asin(x float64) float64 {
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	if ix >= 0x3ff00000 {
		if uint32(ix-0x3ff00000)|loWord(x) == 0 {
			return float64(x*piO2Hi) + float64(x*piO2Lo)
		}
		return math.NaN()
	}
	if ix < 0x3fe00000 {
		if ix < 0x3e400000 {
			return x
		}
		return x + float64(x*asinR(float64(x*x)))
	}
	w := 1 - math.Abs(x)
	t := float64(w * 0.5)
	r := asinR(t)
	s := math.Sqrt(t)
	if ix >= 0x3FEF3333 {
		t = piO2Hi - (float64(2.0*(s+float64(s*r))) - piO2Lo)
	} else {
		w = clearLow(s)
		c := (t - float64(w*w)) / (s + w)
		p := float64(2.0*s*r) - (piO2Lo - float64(2.0*c))
		q := piO4Hi - float64(2.0*w)
		t = piO4Hi - (p - q)
	}
	if hx > 0 {
		return t
	}
	return -t
}

func Math_acos(x float64) float64 {
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	if ix >= 0x3ff00000 {
		if uint32(ix-0x3ff00000)|loWord(x) == 0 {
			if hx > 0 {
				return 0
			}
			return Math_PI + 2.0*piO2Lo
		}
		return math.NaN()
	}
	if ix < 0x3fe00000 {
		if ix <= 0x3c600000 {
			return piO2Hi + piO2Lo
		}
		return piO2Hi - (x - (piO2Lo - float64(x*asinR(float64(x*x)))))
	}
	if hx < 0 {
		z := float64((1 + x) * 0.5)
		s := math.Sqrt(z)
		w := float64(asinR(z)*s) - piO2Lo
		return Math_PI - float64(2.0*(s+w))
	}
	z := float64((1 - x) * 0.5)
	s := math.Sqrt(z)
	df := clearLow(s)
	c := (z - float64(df*df)) / (s + df)
	w := float64(asinR(z)*s) + c
	return float64(2.0 * (df + w))
}

var atanHi = [4]float64{4.63647609000806093515e-01, 7.85398163397448278999e-01, 9.82793723247329054082e-01, 1.57079632679489655800e+00}
var atanLo = [4]float64{2.26987774529616870924e-17, 3.06161699786838301793e-17, 1.39033110312309984516e-17, 6.12323399573676603587e-17}

func Math_atan(x float64) float64 {
	const (
		a0  = 3.33333333333329318027e-01
		a1  = -1.99999999998764832476e-01
		a2  = 1.42857142725034663711e-01
		a3  = -1.11111104054623557880e-01
		a4  = 9.09088713343650656196e-02
		a5  = -7.69187620504482999495e-02
		a6  = 6.66107313738753120669e-02
		a7  = -5.83357013379057348645e-02
		a8  = 4.97687799461593236017e-02
		a9  = -3.65315727442169155270e-02
		a10 = 1.62858201153657823623e-02
	)
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	if ix >= 0x44100000 {
		if x != x {
			return x + x
		}
		if hx > 0 {
			return atanHi[3] + atanLo[3]
		}
		return -atanHi[3] - atanLo[3]
	}
	id := -1
	if ix < 0x3fdc0000 {
		if ix < 0x3e200000 {
			return x
		}
	} else {
		x = math.Abs(x)
		if ix < 0x3ff30000 {
			if ix < 0x3fe60000 {
				id = 0
				x = (float64(2.0*x) - 1) / (2.0 + x)
			} else {
				id = 1
				x = (x - 1) / (x + 1)
			}
		} else if ix < 0x40038000 {
			id = 2
			x = (x - 1.5) / (1 + float64(1.5*x))
		} else {
			id = 3
			x = -1.0 / x
		}
	}
	z := float64(x * x)
	w := float64(z * z)
	s1 := float64(z * (a0 + float64(w*(a2+float64(w*(a4+float64(w*(a6+float64(w*(a8+float64(w*a10)))))))))))
	s2 := float64(w * (a1 + float64(w*(a3+float64(w*(a5+float64(w*(a7+float64(w*a9)))))))))
	if id < 0 {
		return x - float64(x*(s1+s2))
	}
	z = atanHi[id] - ((float64(x*(s1+s2)) - atanLo[id]) - x)
	if hx < 0 {
		return -z
	}
	return z
}

func Math_atan2(y, x float64) float64 {
	if x != x || y != y {
		return x + y
	}
	hx, lx := hiWord(x), loWord(x)
	hy, ly := hiWord(y), loWord(y)
	ix, iy := hx&0x7fffffff, hy&0x7fffffff
	if uint32(hx-0x3ff00000)|lx == 0 {
		return Math_atan(y)
	}
	m := (hy>>31)&1 | (hx>>30)&2
	if uint32(iy)|ly == 0 {
		switch m {
		case 0, 1:
			return y
		case 2:
			return Math_PI
		}
		return -Math_PI
	}
	if uint32(ix)|lx == 0 {
		if hy < 0 {
			return -piO2Hi
		}
		return piO2Hi
	}
	if ix == 0x7ff00000 {
		if iy == 0x7ff00000 {
			switch m {
			case 0:
				return piO4Hi
			case 1:
				return -piO4Hi
			case 2:
				return 3.0 * piO4Hi
			}
			return -3.0 * piO4Hi
		}
		switch m {
		case 0:
			return 0
		case 1:
			return math.Copysign(0, -1)
		case 2:
			return Math_PI
		}
		return -Math_PI
	}
	if iy == 0x7ff00000 {
		if hy < 0 {
			return -piO2Hi
		}
		return piO2Hi
	}
	k := (iy - ix) >> 20
	var z float64
	if k > 60 {
		z = piO2Hi + 0.5*piLo
	} else if hx < 0 && k < -60 {
		z = 0
	} else {
		z = Math_atan(math.Abs(y / x))
	}
	switch m {
	case 0:
		return z
	case 1:
		return -z
	case 2:
		return Math_PI - (z - piLo)
	}
	return (z - piLo) - Math_PI
}

func Math_tanh(x float64) float64 {
	jx := hiWord(x)
	ix := jx & 0x7fffffff
	if ix >= 0x7ff00000 {
		if jx >= 0 {
			return 1/x + 1
		}
		return 1/x - 1
	}
	z := 1.0
	if ix < 0x40360000 {
		if ix < 0x3c800000 {
			return float64(x * (1 + x))
		}
		if ix >= 0x3ff00000 {
			t := Math_expm1(float64(2 * math.Abs(x)))
			z = 1 - 2/(t+2)
		} else {
			t := Math_expm1(float64(-2 * math.Abs(x)))
			z = -t / (t + 2)
		}
	}
	if jx >= 0 {
		return z
	}
	return -z
}

func Math_sinh(x float64) float64 {
	jx := hiWord(x)
	ix := jx & 0x7fffffff
	if ix >= 0x7ff00000 {
		return x + x
	}
	h := 0.5
	if jx < 0 {
		h = -h
	}
	if ix < 0x40360000 {
		if ix < 0x3e300000 {
			return x
		}
		t := Math_expm1(math.Abs(x))
		if ix < 0x3ff00000 {
			return float64(h * (float64(2.0*t) - t*t/(t+1)))
		}
		return float64(h * (t + t/(t+1)))
	}
	if ix < 0x40862E42 {
		return float64(h * Math_exp(math.Abs(x)))
	}
	if bitsOf(x)&absMask <= 0x408633CE8fb9f87d {
		w := Math_exp(float64(0.5 * math.Abs(x)))
		return float64(h * w * w)
	}
	return float64(x * 1.0e307)
}

func Math_cosh(x float64) float64 {
	ix := hiWord(x) & 0x7fffffff
	if ix >= 0x7ff00000 {
		return float64(x * x)
	}
	if ix < 0x3fd62e43 {
		t := Math_expm1(math.Abs(x))
		w := 1 + t
		if ix < 0x3c800000 {
			return w
		}
		return 1 + (t*t)/(w+w)
	}
	if ix < 0x40360000 {
		t := Math_exp(math.Abs(x))
		return float64(0.5*t) + 0.5/t
	}
	if ix < 0x40862E42 {
		return float64(0.5 * Math_exp(math.Abs(x)))
	}
	if bitsOf(x)&absMask <= 0x408633CE8fb9f87d {
		w := Math_exp(float64(0.5 * math.Abs(x)))
		return float64(0.5 * w * w)
	}
	return math.Inf(1)
}
