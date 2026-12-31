package sim

import (
	"math"

	"biobuzz/jrt"
)

type Vec3 struct {
	X_ float64
	Y_ float64
	Z_ float64
}

func NewVec3(x, y, z float64) *Vec3 { return &Vec3{X_: x, Y_: y, Z_: z} }

func (v *Vec3) X() float64 { return v.X_ }

func (v *Vec3) Y() float64 { return v.Y_ }

func (v *Vec3) Z() float64 { return v.Z_ }

func (v *Vec3) Equals(other any) bool {
	if v == other {
		return true
	}
	o, ok := other.(*Vec3)
	if !ok {
		return false
	}
	return jrt.Double_compare(v.X_, o.X_) == 0 && jrt.Double_compare(v.Y_, o.Y_) == 0 && jrt.Double_compare(v.Z_, o.Z_) == 0
}

func (v *Vec3) HashCode() int32 {
	return jrt.Objects_hash(v.X_, v.Y_, v.Z_)
}

func (v *Vec3) ToString() string {
	return "Vec3[x=" + jrt.Str_double(v.X_) + ", y=" + jrt.Str_double(v.Y_) + ", z=" + jrt.Str_double(v.Z_) + "]"
}

var (
	Vec3_ZERO = NewVec3(0, 0, 0)
	Vec3_UP   = NewVec3(0, 0, 1)
)

func (v *Vec3) Plus(o *Vec3) *Vec3 { return NewVec3(v.X_+o.X_, v.Y_+o.Y_, v.Z_+o.Z_) }

func (v *Vec3) Minus(o *Vec3) *Vec3 { return NewVec3(v.X_-o.X_, v.Y_-o.Y_, v.Z_-o.Z_) }

func (v *Vec3) Times(k float64) *Vec3 { return NewVec3(v.X_*k, v.Y_*k, v.Z_*k) }

func (v *Vec3) Dot(o *Vec3) float64 { return v.X_*o.X_ + v.Y_*o.Y_ + v.Z_*o.Z_ }

func (v *Vec3) Cross(o *Vec3) *Vec3 {
	return NewVec3(v.Y_*o.Z_-v.Z_*o.Y_, v.Z_*o.X_-v.X_*o.Z_, v.X_*o.Y_-v.Y_*o.X_)
}

func (v *Vec3) Norm() float64 { return math.Sqrt(v.X_*v.X_ + v.Y_*v.Y_ + v.Z_*v.Z_) }

func (v *Vec3) Normalized() *Vec3 {
	n := v.Norm()
	if n == 0 {
		return v
	}
	return v.Times(1 / n)
}

func (v *Vec3) Xy() *Vec2 { return NewVec2(v.X_, v.Y_) }
