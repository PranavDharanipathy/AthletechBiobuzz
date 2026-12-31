package jrt

import "math"

func Math_pow(x, y float64) float64 {
	const (
		cp   = 9.61796693925975554329e-01
		cpH  = 9.61796700954437255859e-01
		cpL  = -7.02846165095275826516e-09
		l1   = 5.99999999999994648725e-01
		l2   = 4.28571428578550184252e-01
		l3   = 3.33333329818377432918e-01
		l4   = 2.72728123808534006489e-01
		l5   = 2.30660745775561754067e-01
		l6   = 2.06975017800338417784e-01
		p1   = 1.66666666666666019037e-01
		p2   = -2.77777777770155933842e-03
		p3   = 6.61375632143793436117e-05
		p4   = -1.65339022054652515390e-06
		p5   = 4.13813679705723846039e-08
		lg2  = 6.93147180559945286227e-01
		lg2H = 6.93147182464599609375e-01
		lg2L = -1.90465429995776804525e-09
		ovt  = 8.0085662595372944372e-0017
		iv   = 1.44269504088896338700e+00
		ivH  = 1.44269502162933349609e+00
		ivL  = 1.92596299112661746887e-08
		dpH  = 5.84962487220764160156e-01
		dpL  = 1.35003920212974897128e-08
	)
	if y == 0 {
		return 1
	}
	if x != x || y != y {
		return x + y
	}
	ax, ay := math.Abs(x), math.Abs(y)
	if y == 2 {
		return float64(x * x)
	}
	if y == 0.5 {
		if x >= -math.MaxFloat64 {
			return math.Sqrt(x + 0.0)
		}
	} else if ay == 1 {
		if y == 1 {
			return x
		}
		return 1 / x
	} else if ay > math.MaxFloat64 {
		if ax == 1 {
			return math.NaN()
		}
		if ax > 1 {
			if y >= 0 {
				return y
			}
			return 0
		}
		if y < 0 {
			return -y
		}
		return 0
	}
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	// yisint: 0 not an integer, 1 odd, 2 even
	yisint := int32(0)
	if hx < 0 {
		if ay >= 9007199254740992 {
			yisint = 2
		} else if ay >= 1 {
			n := int64(ay)
			if float64(n) == ay {
				yisint = 2 - int32(n&1)
			}
		}
	}
	if ax == 0 || ax > math.MaxFloat64 || ax == 1 {
		z := ax
		if y < 0 {
			z = 1 / ax
		}
		if hx < 0 {
			if (ix-0x3ff00000)|yisint == 0 {
				return math.NaN()
			}
			if yisint == 1 {
				z = -z
			}
		}
		return z
	}
	n := hx>>31 + 1
	if n|yisint == 0 {
		return math.NaN()
	}
	s := 1.0
	if n|(yisint-1) == 0 {
		s = -1
	}
	var t1, t2 float64
	if ay > 2147483648*1.0000004768371582 { // hy > 0x41e00000
		if ix < 0x3fefffff {
			if y < 0 {
				return float64(s * math.Inf(1))
			}
			return float64(s * 0)
		}
		if ix > 0x3ff00000 {
			if y > 0 {
				return float64(s * math.Inf(1))
			}
			return float64(s * 0)
		}
		t := ax - 1
		w := float64((t * t) * (0.5 - float64(t*(0.3333333333333333333333-float64(t*0.25)))))
		u := float64(ivH * t)
		v := float64(t*ivL) - float64(w*iv)
		t1 = clearLow(u + v)
		t2 = v - (t1 - u)
	} else {
		n = 0
		if ix < 0x00100000 {
			ax *= 9007199254740992
			n -= 53
			ix = hiWord(ax)
		}
		n += ix>>20 - 0x3ff
		j := ix & 0x000fffff
		ix = j | 0x3ff00000
		k := 0
		bp, dh, dl := 1.0, 0.0, 0.0
		if j <= 0x3988E {
		} else if j < 0xBB67A {
			k = 1
			bp, dh, dl = 1.5, dpH, dpL
		} else {
			n++
			ix -= 0x00100000
		}
		ax = words(ix, loWord(ax))
		u := ax - bp
		v := 1 / (ax + bp)
		ss := float64(u * v)
		sH := clearLow(ss)
		tH := words((ix>>1|0x20000000)+0x00080000+int32(k<<18), 0)
		tL := ax - (tH - bp)
		sL := float64(v * ((u - float64(sH*tH)) - float64(sH*tL)))
		s2 := float64(ss * ss)
		r := float64(s2 * s2 * (l1 + float64(s2*(l2+float64(s2*(l3+float64(s2*(l4+float64(s2*(l5+float64(s2*l6)))))))))))
		r += float64(sL * (sH + ss))
		s2 = float64(sH * sH)
		tH = clearLow(3.0 + s2 + r)
		tL = r - ((tH - 3.0) - s2)
		u = float64(sH * tH)
		v = float64(sL*tH) + float64(tL*ss)
		pH := clearLow(u + v)
		pL := v - (pH - u)
		zH := float64(cpH * pH)
		zL := float64(cpL*pH) + float64(pL*cp) + dl
		t := float64(n)
		t1 = clearLow(((zH + zL) + dh) + t)
		t2 = zL - (((t1 - t) - dh) - zH)
	}
	y1 := clearLow(y)
	pL := float64((y-y1)*t1) + float64(y*t2)
	pH := float64(y1 * t1)
	z := pL + pH
	j, i := hiWord(z), int32(loWord(z))
	if j >= 0x40900000 {
		if (j-0x40900000)|i != 0 {
			return float64(s * math.Inf(1))
		}
		if pL+ovt > z-pH {
			return float64(s * math.Inf(1))
		}
	} else if j&0x7fffffff >= 0x4090cc00 {
		if (j-(-0x3F6F3400))|i != 0 {
			return float64(s * 0)
		}
		if pL <= z-pH {
			return float64(s * 0)
		}
	}
	i = j & 0x7fffffff
	k := i>>20 - 0x3ff
	n = 0
	if i > 0x3fe00000 {
		n = j + 0x00100000>>uint(k+1)
		k = (n&0x7fffffff)>>20 - 0x3ff
		t := words(n&^(0x000fffff>>uint(k)), 0)
		n = (n&0x000fffff | 0x00100000) >> uint(20-k)
		if j < 0 {
			n = -n
		}
		pH -= t
	}
	t := clearLow(pL + pH)
	u := float64(t * lg2H)
	v := float64((pL-(t-pH))*lg2) + float64(t*lg2L)
	z = u + v
	w := v - (z - u)
	t = float64(z * z)
	t1 = z - float64(t*(p1+float64(t*(p2+float64(t*(p3+float64(t*(p4+float64(t*p5)))))))))
	r := (z*t1)/(t1-2.0) - (w + float64(z*w))
	z = 1 - (r - z)
	j = hiWord(z) + n<<20
	if j>>20 <= 0 {
		return float64(s * Math_scalb(z, n))
	}
	return float64(s * words(j, loWord(z)))
}

func Math_hypot(x, y float64) float64 {
	a, b := math.Abs(x), math.Abs(y)
	if a > math.MaxFloat64 || b > math.MaxFloat64 {
		return math.Inf(1)
	}
	if a != a || b != b {
		return a + b
	}
	if b > a {
		a, b = b, a
	}
	ha, hb := hiWord(a), hiWord(b)
	if ha-hb > 0x3c00000 {
		return a + b
	}
	k := int32(0)
	if a > 3.273390607896142e+150 { // 2^500 (+ its high word)
		if ha > 0x5f300000 {
			ha -= 0x25800000
			hb -= 0x25800000
			k += 600
			a *= 2.409919865102884e-181
			b *= 2.409919865102884e-181
		}
	}
	if b < 3.054936363499605e-151 {
		if b < 2.2250738585072014e-308 {
			if b == 0 {
				return a
			}
			const t1 = 4.49423283715579e307 // 2^1022
			b *= t1
			a *= t1
			k -= 1022
		} else {
			ha += 0x25800000
			hb += 0x25800000
			k -= 600
			a *= 4.149515568880993e180
			b *= 4.149515568880993e180
		}
	}
	w := a - b
	if w > b {
		t1 := words(ha, 0)
		t2 := a - t1
		w = math.Sqrt(float64(t1*t1) - (float64(b*(-b)) - float64(t2*(a+t1))))
	} else {
		a += a
		y1 := words(hb, 0)
		y2 := b - y1
		t1 := words(ha+0x00100000, 0)
		t2 := a - t1
		w = math.Sqrt(float64(t1*y1) - (float64(w*(-w)) - (float64(t1*y2) + float64(t2*b))))
	}
	if k != 0 {
		return float64(Math_scalb(1, k) * w)
	}
	return w
}

func Math_cbrt(x float64) float64 {
	if x == 0 || x != x || math.IsInf(x, 0) {
		return x
	}
	neg := x < 0
	x = math.Abs(x)
	var t float64
	if x < 2.2250738585072014e-308 {
		t = float64(two54 * x)
		t = words(hiWord(t)/3+696219795, loWord(t)&0)
	} else {
		t = words(hiWord(x)/3+715094163, 0)
	}
	r := t * t / x
	s := 5.42857142857142815906e-01 + float64(r*t)
	t *= 3.57142857142857150787e-01 + 1.60714285714285720630e+00/(s+1.41428571428571436819e+00+-7.05306122448979611050e-01/s)
	t = words(hiWord(t)+1, 0)
	s = float64(t * t)
	r = x / s
	w := t + t
	r = (r - t) / (w + r)
	t = t + float64(t*r)
	if neg {
		return -t
	}
	return t
}
