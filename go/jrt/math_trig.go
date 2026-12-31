package jrt

import "math"

const (
	invpio2 = 6.36619772367581382433e-01
	pio2_1  = 1.57079632673412561417e+00
	pio2_1t = 6.07710050650619224932e-11
	pio2_2  = 6.07710050630396597660e-11
	pio2_2t = 2.02226624879595063154e-21
	pio2_3  = 2.02226624871116645580e-21
	pio2_3t = 8.47842766036889956997e-32
	two24   = 1.67772160000000000000e+07
	twon24  = 5.96046447753906250000e-08
)

func kSin(x, y float64, iy bool) float64 {
	const (
		s1 = -1.66666666666666324348e-01
		s2 = 8.33333333332248946124e-03
		s3 = -1.98412698298579493134e-04
		s4 = 2.75573137070700676789e-06
		s5 = -2.50507602534068634195e-08
		s6 = 1.58969099521155010221e-10
	)
	if hiWord(x)&0x7fffffff < 0x3e400000 && int32(x) == 0 {
		return x
	}
	z := float64(x * x)
	v := float64(z * x)
	r := s2 + float64(z*(s3+float64(z*(s4+float64(z*(s5+float64(z*s6)))))))
	if !iy {
		return x + float64(v*(s1+float64(z*r)))
	}
	return x - ((float64(z*(float64(0.5*y)-float64(v*r))) - y) - float64(v*s1))
}

func kCos(x, y float64) float64 {
	const (
		c1 = 4.16666666666666019037e-02
		c2 = -1.38888888888741095749e-03
		c3 = 2.48015872894767294178e-05
		c4 = -2.75573143513906633035e-07
		c5 = 2.08757232129817482790e-09
		c6 = -1.13596475577881948265e-11
	)
	ix := hiWord(x) & 0x7fffffff
	if ix < 0x3e400000 && int32(x) == 0 {
		return 1
	}
	z := float64(x * x)
	r := float64(z * (c1 + float64(z*(c2+float64(z*(c3+float64(z*(c4+float64(z*(c5+float64(z*c6)))))))))))
	if ix < 0x3FD33333 {
		return 1.0 - (float64(0.5*z) - (float64(z*r) - float64(x*y)))
	}
	qx := 0.28125
	if ix <= 0x3fe90000 {
		qx = words(ix-0x00200000, 0)
	}
	hz := float64(0.5*z) - qx
	a := 1.0 - qx
	return a - (hz - (float64(z*r) - float64(x*y)))
}

func Math_sin(x float64) float64 {
	ix := hiWord(x) & 0x7fffffff
	if ix <= 0x3fe921fb {
		return kSin(x, 0, false)
	}
	if ix >= 0x7ff00000 {
		return x - x
	}
	n, y0, y1 := remPio2(x)
	switch n & 3 {
	case 0:
		return kSin(y0, y1, true)
	case 1:
		return kCos(y0, y1)
	case 2:
		return -kSin(y0, y1, true)
	}
	return -kCos(y0, y1)
}

func Math_cos(x float64) float64 {
	ix := hiWord(x) & 0x7fffffff
	if ix <= 0x3fe921fb {
		return kCos(x, 0)
	}
	if ix >= 0x7ff00000 {
		return x - x
	}
	n, y0, y1 := remPio2(x)
	switch n & 3 {
	case 0:
		return kCos(y0, y1)
	case 1:
		return -kSin(y0, y1, true)
	case 2:
		return -kCos(y0, y1)
	}
	return kSin(y0, y1, true)
}

func Math_tan(x float64) float64 {
	ix := hiWord(x) & 0x7fffffff
	if ix <= 0x3fe921fb {
		return kTan(x, 0, 1)
	}
	if ix >= 0x7ff00000 {
		return x - x
	}
	n, y0, y1 := remPio2(x)
	return kTan(y0, y1, 1-(n&1)<<1)
}

func kTan(x, y float64, iy int32) float64 {
	const (
		pio4   = 7.85398163397448278999e-01
		pio4lo = 3.06161699786838301793e-17
		t0     = 3.33333333333334091986e-01
		t1     = 1.33333333333201242699e-01
		t2     = 5.39682539762260521377e-02
		t3     = 2.18694882948595424599e-02
		t4     = 8.86323982359930005737e-03
		t5     = 3.59207910759131235356e-03
		t6     = 1.45620945432529025516e-03
		t7     = 5.88041240820264096874e-04
		t8     = 2.46463134818469906812e-04
		t9     = 7.81794442939557092300e-05
		t10    = 7.14072491382608190305e-05
		t11    = -1.85586374855275456654e-05
		t12    = 2.590730518636337e-05
	)
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	if ix < 0x3e300000 && int32(x) == 0 {
		if uint32(ix)|loWord(x)|uint32(iy+1) == 0 {
			return 1 / math.Abs(x)
		}
		if iy == 1 {
			return x
		}
		// -1/(x+y) with care
		w := x + y
		z := clearLow(w)
		v := y - (z - x)
		a := -1 / w
		t := clearLow(a)
		s := 1 + float64(t*z)
		return t + float64(a*(s+float64(t*v)))
	}
	if ix >= 0x3FE59428 {
		if hx < 0 {
			x = -x
			y = -y
		}
		z := pio4 - x
		w := pio4lo - y
		x = z + w
		y = 0
	}
	z := float64(x * x)
	w := float64(z * z)
	r := t1 + float64(w*(t3+float64(w*(t5+float64(w*(t7+float64(w*(t9+float64(w*t11)))))))))
	v := float64(z * (t2 + float64(w*(t4+float64(w*(t6+float64(w*(t8+float64(w*(t10+float64(w*t12)))))))))))
	s := float64(z * x)
	r = y + float64(z*(float64(s*(r+v))+y))
	r += float64(t0 * s)
	w = x + r
	if ix >= 0x3FE59428 {
		v = float64(iy)
		return float64(float64(1-((hx>>30)&2)) * (v - float64(2.0*(x-(w*w/(w+v)-r)))))
	}
	if iy == 1 {
		return w
	}
	z = clearLow(w)
	v = r - (z - x)
	a := -1.0 / w
	t := clearLow(a)
	s = 1.0 + float64(t*z)
	return t + float64(a*(s+float64(t*v)))
}

// x = n*pi/2 + y0 + y1
func remPio2(x float64) (int32, float64, float64) {
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	if ix < 0x4002d97c {
		if hx > 0 {
			z := x - pio2_1
			if ix != 0x3ff921fb {
				y := z - pio2_1t
				return 1, y, (z - y) - pio2_1t
			}
			z -= pio2_2
			y := z - pio2_2t
			return 1, y, (z - y) - pio2_2t
		}
		z := x + pio2_1
		if ix != 0x3ff921fb {
			y := z + pio2_1t
			return -1, y, (z - y) + pio2_1t
		}
		z += pio2_2
		y := z + pio2_2t
		return -1, y, (z - y) + pio2_2t
	}
	if ix <= 0x413921fb {
		t := math.Abs(x)
		n := int32(float64(t*invpio2) + 0.5)
		fn := float64(n)
		r := t - float64(fn*pio2_1)
		w := float64(fn * pio2_1t)
		y0 := r - w
		if n >= 32 || ix == npio2Hw[n-1] {
			j := ix >> 20
			if j-(hiWord(y0)>>20)&0x7ff > 16 {
				t = r
				w = float64(fn * pio2_2)
				r = t - w
				w = float64(fn*pio2_2t) - ((t - r) - w)
				y0 = r - w
				if j-(hiWord(y0)>>20)&0x7ff > 49 {
					t = r
					w = float64(fn * pio2_3)
					r = t - w
					w = float64(fn*pio2_3t) - ((t - r) - w)
					y0 = r - w
				}
			}
		}
		y1 := (r - y0) - w
		if hx < 0 {
			return -n, -y0, -y1
		}
		return n, y0, y1
	}
	return remPio2Big(x, hx, ix)
}

func remPio2Big(x float64, hx, ix int32) (int32, float64, float64) {
	var tx [3]float64
	e0 := (ix >> 20) - 1046
	z := words(ix-e0<<20, loWord(x))
	for i := 0; i < 2; i++ {
		tx[i] = float64(int32(z))
		z = float64((z - tx[i]) * two24)
	}
	tx[2] = z
	nx := 3
	for tx[nx-1] == 0 {
		nx--
	}
	n, y0, y1 := kRemPio2(&tx, int(e0), nx)
	if hx < 0 {
		return -n, -y0, -y1
	}
	return n, y0, y1
}

// fdlibm __kernel_rem_pio2, prec = 2
func kRemPio2(x *[3]float64, e0, nx int) (int32, float64, float64) {
	var iq [20]int32
	var f, fq, q [20]float64
	const jk = 4
	jp := jk
	jx := nx - 1
	jv := max((e0-3)/24, 0)
	q0 := e0 - 24*(jv+1)
	j := jv - jx
	m := jx + jk
	for i := 0; i <= m; i++ {
		if j >= 0 {
			f[i] = float64(twoOverPi[j])
		}
		j++
	}
	for i := 0; i <= jk; i++ {
		fw := 0.0
		for j := 0; j <= jx; j++ {
			fw += float64(x[j] * f[jx+i-j])
		}
		q[i] = fw
	}
	jz := jk
	var n, ih int32
	var z float64
	for {
		z = q[jz]
		for i, j := 0, jz; j > 0; i, j = i+1, j-1 {
			fw := float64(int32(float64(twon24 * z)))
			iq[i] = int32(z - float64(two24*fw))
			z = q[j-1] + fw
		}
		z = Math_scalb(z, int32(q0))
		z -= float64(8.0 * math.Floor(float64(z*0.125)))
		n = int32(z)
		z -= float64(n)
		ih = 0
		if q0 > 0 {
			i := iq[jz-1] >> (24 - uint(q0))
			n += i
			iq[jz-1] -= i << (24 - uint(q0))
			ih = iq[jz-1] >> (23 - uint(q0))
		} else if q0 == 0 {
			ih = iq[jz-1] >> 23
		} else if z >= 0.5 {
			ih = 2
		}
		if ih > 0 {
			n++
			carry := int32(0)
			for i := 0; i < jz; i++ {
				j := iq[i]
				if carry == 0 {
					if j != 0 {
						carry = 1
						iq[i] = 0x1000000 - j
					}
				} else {
					iq[i] = 0xffffff - j
				}
			}
			if q0 > 0 {
				switch q0 {
				case 1:
					iq[jz-1] &= 0x7fffff
				case 2:
					iq[jz-1] &= 0x3fffff
				}
			}
			if ih == 2 {
				z = 1.0 - z
				if carry != 0 {
					z -= Math_scalb(1.0, int32(q0))
				}
			}
		}
		if z != 0 {
			break
		}
		j := int32(0)
		for i := jz - 1; i >= jk; i-- {
			j |= iq[i]
		}
		if j != 0 {
			break
		}
		k := 1
		for iq[jk-k] == 0 {
			k++
		}
		for i := jz + 1; i <= jz+k; i++ {
			f[jx+i] = float64(twoOverPi[jv+i])
			fw := 0.0
			for j := 0; j <= jx; j++ {
				fw += float64(x[j] * f[jx+i-j])
			}
			q[i] = fw
		}
		jz += k
	}
	if z == 0 {
		jz--
		q0 -= 24
		for iq[jz] == 0 {
			jz--
			q0 -= 24
		}
	} else {
		z = Math_scalb(z, int32(-q0))
		if z >= two24 {
			fw := float64(int32(float64(twon24 * z)))
			iq[jz] = int32(z - float64(two24*fw))
			jz++
			q0 += 24
			iq[jz] = int32(fw)
		} else {
			iq[jz] = int32(z)
		}
	}
	fw := Math_scalb(1.0, int32(q0))
	for i := jz; i >= 0; i-- {
		q[i] = float64(fw * float64(iq[i]))
		fw *= twon24
	}
	for i := jz; i >= 0; i-- {
		fw := 0.0
		for k := 0; k <= jp && k <= jz-i; k++ {
			fw += float64(piOver2[k] * q[i+k])
		}
		fq[jz-i] = fw
	}
	fw = 0.0
	for i := jz; i >= 0; i-- {
		fw += fq[i]
	}
	y0 := fw
	if ih != 0 {
		y0 = -fw
	}
	fw = fq[0] - fw
	for i := 1; i <= jz; i++ {
		fw += fq[i]
	}
	if ih != 0 {
		fw = -fw
	}
	return n & 7, y0, fw
}

var piOver2 = [8]float64{
	1.57079625129699707031e+00,
	7.54978941586159635335e-08,
	5.39030252995776476554e-15,
	3.28200341580791294123e-22,
	1.27065575308067607349e-29,
	1.22933308981111328932e-36,
	2.73370053816464559624e-44,
	2.16741683877804819444e-51,
}

// scalbn: x * 2^n, rounded once
func Math_scalb(x float64, n int32) float64 {
	hx := int64(bitsOf(x))
	k := int32(hx>>52) & 0x7ff
	if k == 0 {
		if hx&absMask == 0 {
			return x
		}
		x *= 1.80143985094819840000e+16
		hx = int64(bitsOf(x))
		k = int32(hx>>52)&0x7ff - 54
		if n < -50000 {
			return Math_copySign(0, x)
		}
	}
	if k == 0x7ff {
		return x + x
	}
	if n > 50000 {
		return Math_copySign(math.Inf(1), x)
	}
	k += n
	if k > 0x7fe {
		return Math_copySign(math.Inf(1), x)
	}
	if k > 0 {
		return fromBits(uint64(hx)&^(0x7ff<<52) | uint64(k)<<52)
	}
	if k <= -54 {
		return Math_copySign(0, x)
	}
	return float64(fromBits(uint64(hx)&^(0x7ff<<52)|uint64(k+54)<<52) * 5.55111512312578270212e-17)
}

var twoOverPi = [66]int32{
	0xA2F983, 0x6E4E44, 0x1529FC, 0x2757D1, 0xF534DD, 0xC0DB62,
	0x95993C, 0x439041, 0xFE5163, 0xABDEBB, 0xC561B7, 0x246E3A,
	0x424DD2, 0xE00649, 0x2EEA09, 0xD1921C, 0xFE1DEB, 0x1CB129,
	0xA73EE8, 0x8235F5, 0x2EBB44, 0x84E99C, 0x7026B4, 0x5F7E41,
	0x3991D6, 0x398353, 0x39F49C, 0x845F8B, 0xBDF928, 0x3B1FF8,
	0x97FFDE, 0x05980F, 0xEF2F11, 0x8B5A0A, 0x6D1F6D, 0x367ECF,
	0x27CB09, 0xB74F46, 0x3F669E, 0x5FEA2D, 0x7527BA, 0xC7EBE5,
	0xF17B3D, 0x0739F7, 0x8A5292, 0xEA6BFB, 0x5FB11F, 0x8D5D08,
	0x560330, 0x46FC7B, 0x6BABF0, 0xCFBC20, 0x9AF436, 0x1DA9E3,
	0x91615E, 0xE61B08, 0x659985, 0x5F14A0, 0x68408D, 0xFFD880,
	0x4D7327, 0x310606, 0x1556CA, 0x73A8C9, 0x60E27B, 0xC08C6B,
}

var npio2Hw = [32]int32{
	0x3FF921FB, 0x400921FB, 0x4012D97C, 0x401921FB, 0x401F6A7A, 0x4022D97C, 0x4025FDBB, 0x402921FB,
	0x402C463A, 0x402F6A7A, 0x4031475C, 0x4032D97C, 0x40346B9C, 0x4035FDBB, 0x40378FDB, 0x403921FB,
	0x403AB41B, 0x403C463A, 0x403DD85A, 0x403F6A7A, 0x40407E4C, 0x4041475C, 0x4042106C, 0x4042D97C,
	0x4043A28C, 0x40446B9C, 0x404534AC, 0x4045FDBB, 0x4046C6CB, 0x40478FDB, 0x404858EB, 0x404921FB,
}
