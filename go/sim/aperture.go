package sim

import (
	"math"

	"biobuzz/jrt"
)

type Aperture struct {
	Name_       string
	Center_     *Vec3
	Normal_     *Vec3
	WidthAxis_  *Vec3
	HeightAxis_ *Vec3
	Width_      float64
	Height_     float64
	Circular_   bool
}

func NewAperture(name string, center, normal, widthAxis, heightAxis *Vec3, width, height float64, circular bool) *Aperture {
	return &Aperture{Name_: name, Center_: center, Normal_: normal, WidthAxis_: widthAxis, HeightAxis_: heightAxis, Width_: width, Height_: height, Circular_: circular}
}

func (a *Aperture) Name() string { return a.Name_ }

func (a *Aperture) Center() *Vec3 { return a.Center_ }

func (a *Aperture) Normal() *Vec3 { return a.Normal_ }

func (a *Aperture) WidthAxis() *Vec3 { return a.WidthAxis_ }

func (a *Aperture) HeightAxis() *Vec3 { return a.HeightAxis_ }

func (a *Aperture) Width() float64 { return a.Width_ }

func (a *Aperture) Height() float64 { return a.Height_ }

func (a *Aperture) Circular() bool { return a.Circular_ }

func (a *Aperture) Equals(other any) bool {
	if a == other {
		return true
	}
	o, ok := other.(*Aperture)
	if !ok {
		return false
	}
	return jrt.Objects_equals(a.Name_, o.Name_) && jrt.Objects_equals(a.Center_, o.Center_) && jrt.Objects_equals(a.Normal_, o.Normal_) && jrt.Objects_equals(a.WidthAxis_, o.WidthAxis_) && jrt.Objects_equals(a.HeightAxis_, o.HeightAxis_) && jrt.Double_compare(a.Width_, o.Width_) == 0 && jrt.Double_compare(a.Height_, o.Height_) == 0 && a.Circular_ == o.Circular_
}

func (a *Aperture) HashCode() int32 {
	return jrt.Objects_hash(a.Name_, a.Center_, a.Normal_, a.WidthAxis_, a.HeightAxis_, a.Width_, a.Height_, a.Circular_)
}

func (a *Aperture) ToString() string {
	return "Aperture[name=" + jrt.Str(a.Name_) + ", center=" + jrt.Str_Object(a.Center_) + ", normal=" + jrt.Str_Object(a.Normal_) + ", widthAxis=" + jrt.Str_Object(a.WidthAxis_) + ", heightAxis=" + jrt.Str_Object(a.HeightAxis_) + ", width=" + jrt.Str_double(a.Width_) + ", height=" + jrt.Str_double(a.Height_) + ", circular=" + jrt.Str_boolean(a.Circular_) + "]"
}

func Aperture_oriented(name string, center *Vec3, facingYawRad, tiltFromUpRad, width, height float64, circular bool) *Aperture {
	cy, sy := jrt.Math_cos(facingYawRad), jrt.Math_sin(facingYawRad)
	st, ct := jrt.Math_sin(tiltFromUpRad), jrt.Math_cos(tiltFromUpRad)
	n := NewVec3(cy*st, sy*st, ct).Normalized()
	u := NewVec3(-sy, cy, 0)
	h := n.Cross(u).Normalized()
	return NewAperture(name, center, n, u, h, width, either(circular, width, height), circular)
}

func Aperture_circleFacingUp(name string, center *Vec3, diameter float64) *Aperture {
	return Aperture_oriented(name, center, 0, 0, diameter, diameter, true)
}

func (a *Aperture) SignedDistance(p *Vec3) float64 {
	return p.Minus(a.Center_).Dot(a.Normal_)
}

func (a *Aperture) Local(p *Vec3) []float64 {
	d := p.Minus(a.Center_)
	return []float64{d.Dot(a.WidthAxis_), d.Dot(a.HeightAxis_)}
}

func (a *Aperture) Fits(p *Vec3, radius float64) bool {
	l := a.Local(p)
	if a.Circular_ {
		return jrt.Math_hypot(l[0], l[1]) <= a.Width_/2-radius
	}
	return math.Abs(l[0]) <= a.Width_/2-radius && math.Abs(l[1]) <= a.Height_/2-radius
}

func (a *Aperture) Overlaps(p *Vec3, radius float64) bool {
	l := a.Local(p)
	if a.Circular_ {
		return jrt.Math_hypot(l[0], l[1]) <= a.Width_/2+radius
	}
	return math.Abs(l[0]) <= a.Width_/2+radius && math.Abs(l[1]) <= a.Height_/2+radius
}

func (a *Aperture) CenterHeight() float64 {
	return a.Center_.Z()
}
