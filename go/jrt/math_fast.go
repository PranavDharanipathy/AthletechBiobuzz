package jrt

import "math"

// org.apache.commons.math3.util.FastMath 3.6.1, bit for bit

var (
	tanA = [16]float64{0, 0.1256551444530487, 0.25534194707870483, 0.3936265707015991, 0.5463024377822876, 0.7214844226837158, 0.9315965175628662,
		1.1974215507507324, 1.5574076175689697, 2.092571258544922, 3.0095696449279785, 5.041914939880371, 14.101419448852539, -18.430862426757812}
	tanB = [16]float64{0, -7.877917738262007e-9, -2.5857668567479893e-8, 5.2240336371356666e-9, 5.206150291559893e-8, 1.8307188599677033e-8, -5.7618793749770706e-8,
		7.848361555046424e-8, 1.0708593250394448e-7, 1.7827257129423813e-8, 2.893485277253286e-8, 3.1660099222737955e-7, 4.983191803254889e-7, -3.356118100840571e-7}
)

func highPart(d float64) float64 {
	if d > -2.2250738585072014e-308 && d < 2.2250738585072014e-308 {
		return d
	}
	return fromBits(bitsOf(d) &^ (1<<30 - 1))
}

func FastMath_atan2(y, x float64) float64 {
	if x != x || y != y {
		return Double_NaN
	}
	if y == 0 {
		invx, invy := 1/x, 1/y
		if invx == 0 {
			if x > 0 {
				return y
			}
			return Math_copySign(Math_PI, y)
		}
		if x < 0 || invx < 0 {
			if y < 0 || invy < 0 {
				return -Math_PI
			}
			return Math_PI
		}
		return float64(x * y)
	}
	if x == 0 || math.Abs(x) > math.MaxFloat64 || math.Abs(y) > math.MaxFloat64 {
		return fastAtan2Edge(y, x)
	}
	r := y / x
	if r > math.MaxFloat64 || r < -math.MaxFloat64 {
		return fastAtan(r, 0, x < 0)
	}
	ra := highPart(r)
	rb := r - ra
	xa := highPart(x)
	xb := x - xa
	rb += (y - float64(ra*xa) - float64(ra*xb) - float64(rb*xa) - float64(rb*xb)) / x
	t := ra + rb
	rb = -(t - ra - rb)
	ra = t
	if ra == 0 {
		ra = Math_copySign(0, y)
	}
	return fastAtan(ra, rb, x < 0)
}

func fastAtan2Edge(y, x float64) float64 {
	a := 1.5707963267948966
	switch {
	case math.IsInf(y, 0) && math.IsInf(x, 1):
		a = 0.7853981633974483
	case math.IsInf(y, 0) && math.IsInf(x, -1):
		a = 2.356194490192345
	case math.IsInf(y, 0) || x == 0:
	case x > 0:
		a = 0
	default:
		a = Math_PI
	}
	return Math_copySign(a, y)
}

func fastAtan(xa, xb float64, left bool) float64 {
	if xa == 0 {
		if left {
			return Math_copySign(Math_PI, xa)
		}
		return xa
	}
	neg := false
	if xa < 0 {
		xa, xb, neg = -xa, -xb, true
	}
	if xa > 1.633123935319537e16 {
		if neg != left {
			return -1.5707963267948966
		}
		return 1.5707963267948966
	}
	var i int
	if xa < 1 {
		i = int(float64((float64(-1.7168146928204135*xa*xa)+8.0)*xa) + 0.5)
	} else {
		o := 1 / xa
		i = int(-float64((float64(-1.7168146928204135*o*o)+8.0)*o) + 13.07)
	}
	ta, tb := tanA[i&15], tanB[i&15]
	ea := xa - ta
	eb := -(ea - xa + ta)
	eb += xb - tb
	t := ea + eb
	eb = -(t - ea - eb)
	ea = t

	t = float64(xa * 1073741824)
	ya := xa + t - t
	yb := xb + xa - ya
	xa = ya
	xb += yb
	if i == 0 {
		d := 1 / (1 + float64((xa+xb)*(ta+tb)))
		ya = float64(ea * d)
		yb = float64(eb * d)
	} else {
		t2 := float64(xa * ta)
		za := 1 + t2
		zb := -(za - 1 - t2)
		t2 = float64(xb*ta) + float64(xa*tb)
		t = za + t2
		zb += -(t - za - t2)
		za = t
		zb += float64(xb * tb)
		ya = ea / za
		t = float64(ya * 1073741824)
		yaa := (ya + t) - t
		yab := ya - yaa
		t = float64(za * 1073741824)
		zaa := (za + t) - t
		zab := za - zaa
		yb = (ea - float64(yaa*zaa) - float64(yaa*zab) - float64(yab*zaa) - float64(yab*zab)) / za
		yb += -ea * zb / za / za
		yb += eb / za
	}
	ea, eb = ya, yb
	e2 := float64(ea * ea)
	yb = 0.07490822288864472
	yb = float64(yb*e2) - 0.09088450866185192
	yb = float64(yb*e2) + 0.11111095942313305
	yb = float64(yb*e2) - 0.1428571423679182
	yb = float64(yb*e2) + 0.19999999999923582
	yb = float64(yb*e2) - 0.33333333333333287
	yb = float64(yb * e2 * ea)
	ya = ea
	t = ya + yb
	yb = -(t - ya - yb)
	ya = t
	yb += eb / (1 + float64(ea*ea))

	e8 := float64(float64(i) * 0.125)
	za := e8 + ya
	zb := -(za - e8 - ya)
	t = za + yb
	zb += -(t - za - yb)
	za = t
	r := za + zb
	if left {
		rb := -(r - za - zb)
		za = Math_PI - r
		zb = -(za - Math_PI + r)
		zb += 1.2246467991473532e-16 - rb
		r = za + zb
	}
	if neg != left {
		return -r
	}
	return r
}
