package sim

import "biobuzz/jrt"

type Vec2 struct {
	X_ float64
	Y_ float64
}

func NewVec2(x, y float64) *Vec2 { return &Vec2{X_: x, Y_: y} }

func (v *Vec2) X() float64 { return v.X_ }

func (v *Vec2) Y() float64 { return v.Y_ }

func (v *Vec2) Equals(other any) bool {
	if v == other {
		return true
	}
	o, ok := other.(*Vec2)
	if !ok {
		return false
	}
	return jrt.Double_compare(v.X_, o.X_) == 0 && jrt.Double_compare(v.Y_, o.Y_) == 0
}

func (v *Vec2) HashCode() int32 {
	return jrt.Objects_hash(v.X_, v.Y_)
}

func (v *Vec2) ToString() string {
	return "Vec2[x=" + jrt.Str_double(v.X_) + ", y=" + jrt.Str_double(v.Y_) + "]"
}

var Vec2_ZERO = NewVec2(0, 0)

func Vec2_polar(length, angleRad float64) *Vec2 {
	return NewVec2(length*jrt.Math_cos(angleRad), length*jrt.Math_sin(angleRad))
}

func (v *Vec2) Plus(o *Vec2) *Vec2 { return NewVec2(v.X_+o.X_, v.Y_+o.Y_) }

func (v *Vec2) Minus(o *Vec2) *Vec2 { return NewVec2(v.X_-o.X_, v.Y_-o.Y_) }

func (v *Vec2) Times(k float64) *Vec2 { return NewVec2(v.X_*k, v.Y_*k) }

func (v *Vec2) Dot(o *Vec2) float64 { return v.X_*o.X_ + v.Y_*o.Y_ }

func (v *Vec2) Cross(o *Vec2) float64 { return v.X_*o.Y_ - v.Y_*o.X_ }

func (v *Vec2) Norm() float64 { return jrt.Math_hypot(v.X_, v.Y_) }

func (v *Vec2) Angle() float64 { return jrt.Math_atan2(v.Y_, v.X_) }

func (v *Vec2) Rotate(angleRad float64) *Vec2 {
	c, s := jrt.Math_cos(angleRad), jrt.Math_sin(angleRad)
	return NewVec2(c*v.X_-s*v.Y_, s*v.X_+c*v.Y_)
}
