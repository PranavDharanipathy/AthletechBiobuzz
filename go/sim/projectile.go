package sim

import (
	"math"

	"biobuzz/jrt"
)

type Projectile_Ball struct {
	Name_      string
	MassKg_    float64
	DiameterM_ float64
	DragCoeff_ float64
	LiftCoeff_ float64
}

func NewProjectile_Ball(name string, massKg, diameterM, dragCoeff, liftCoeff float64) *Projectile_Ball {
	b := &Projectile_Ball{}
	if !jrt.Double_isFinite(massKg) || massKg <= 0 || !jrt.Double_isFinite(diameterM) || diameterM <= 0 || !jrt.Double_isFinite(dragCoeff) || dragCoeff < 0 || !jrt.Double_isFinite(liftCoeff) {
		panic(jrt.NewIllegalArgumentException("ball needs finite positive mass/diameter, nonnegative drag and finite lift"))
	}
	b.Name_ = name
	b.MassKg_ = massKg
	b.DiameterM_ = diameterM
	b.DragCoeff_ = dragCoeff
	b.LiftCoeff_ = liftCoeff
	return b
}

func (b *Projectile_Ball) Name() string { return b.Name_ }

func (b *Projectile_Ball) MassKg() float64 { return b.MassKg_ }

func (b *Projectile_Ball) DiameterM() float64 { return b.DiameterM_ }

func (b *Projectile_Ball) DragCoeff() float64 { return b.DragCoeff_ }

func (b *Projectile_Ball) LiftCoeff() float64 { return b.LiftCoeff_ }

func (b *Projectile_Ball) Equals(other any) bool {
	if b == other {
		return true
	}
	o, ok := other.(*Projectile_Ball)
	if !ok {
		return false
	}
	return jrt.Objects_equals(b.Name_, o.Name_) && jrt.Double_compare(b.MassKg_, o.MassKg_) == 0 && jrt.Double_compare(b.DiameterM_, o.DiameterM_) == 0 && jrt.Double_compare(b.DragCoeff_, o.DragCoeff_) == 0 && jrt.Double_compare(b.LiftCoeff_, o.LiftCoeff_) == 0
}

func (b *Projectile_Ball) HashCode() int32 {
	return jrt.Objects_hash(b.Name_, b.MassKg_, b.DiameterM_, b.DragCoeff_, b.LiftCoeff_)
}

func (b *Projectile_Ball) ToString() string {
	return "Ball[name=" + jrt.Str(b.Name_) + ", massKg=" + jrt.Str_double(b.MassKg_) + ", diameterM=" + jrt.Str_double(b.DiameterM_) + ", dragCoeff=" + jrt.Str_double(b.DragCoeff_) + ", liftCoeff=" + jrt.Str_double(b.LiftCoeff_) + "]"
}

func (b *Projectile_Ball) Radius() float64 { return b.DiameterM_ / 2 }

func (b *Projectile_Ball) Area() float64 { return jrt.Math_PI * b.DiameterM_ * b.DiameterM_ / 4 }

type Projectile_Outcome struct {
	jrt.Enum
}

var (
	Projectile_Outcome_MAKE    = &Projectile_Outcome{jrt.NewEnum("MAKE", 0)}
	Projectile_Outcome_SHORT   = &Projectile_Outcome{jrt.NewEnum("SHORT", 1)}
	Projectile_Outcome_LONG    = &Projectile_Outcome{jrt.NewEnum("LONG", 2)}
	Projectile_Outcome_LEFT    = &Projectile_Outcome{jrt.NewEnum("LEFT", 3)}
	Projectile_Outcome_RIGHT   = &Projectile_Outcome{jrt.NewEnum("RIGHT", 4)}
	Projectile_Outcome_TIMEOUT = &Projectile_Outcome{jrt.NewEnum("TIMEOUT", 5)}
)

func Projectile_Outcome_values() []*Projectile_Outcome {
	return []*Projectile_Outcome{Projectile_Outcome_MAKE, Projectile_Outcome_SHORT, Projectile_Outcome_LONG, Projectile_Outcome_LEFT, Projectile_Outcome_RIGHT, Projectile_Outcome_TIMEOUT}
}

func Projectile_Outcome_valueOf(name string) *Projectile_Outcome {
	for _, e := range Projectile_Outcome_values() {
		if e.Name() == name {
			return e
		}
	}
	panic(jrt.NewIllegalArgumentException("No enum constant org.athletech.sim.physics.Projectile.Outcome." + name))
}

type Projectile_Result struct {
	Outcome_       *Projectile_Outcome
	TimeS_         float64
	EndPoint_      *Vec3
	Along_         float64
	Lateral_       float64
	ApexZ_         float64
	EntrySpeed_    float64
	EntryAngleDeg_ float64
}

func NewProjectile_Result(outcome *Projectile_Outcome, timeS float64, endPoint *Vec3, along, lateral, apexZ, entrySpeed, entryAngleDeg float64) *Projectile_Result {
	return &Projectile_Result{
		Outcome_:       outcome,
		TimeS_:         timeS,
		EndPoint_:      endPoint,
		Along_:         along,
		Lateral_:       lateral,
		ApexZ_:         apexZ,
		EntrySpeed_:    entrySpeed,
		EntryAngleDeg_: entryAngleDeg,
	}
}

func (r *Projectile_Result) Outcome() *Projectile_Outcome { return r.Outcome_ }

func (r *Projectile_Result) TimeS() float64 { return r.TimeS_ }

func (r *Projectile_Result) EndPoint() *Vec3 { return r.EndPoint_ }

func (r *Projectile_Result) Along() float64 { return r.Along_ }

func (r *Projectile_Result) Lateral() float64 { return r.Lateral_ }

func (r *Projectile_Result) ApexZ() float64 { return r.ApexZ_ }

func (r *Projectile_Result) EntrySpeed() float64 { return r.EntrySpeed_ }

func (r *Projectile_Result) EntryAngleDeg() float64 { return r.EntryAngleDeg_ }

func (r *Projectile_Result) Equals(other any) bool {
	if r == other {
		return true
	}
	o, ok := other.(*Projectile_Result)
	if !ok {
		return false
	}
	return jrt.Objects_equals(r.Outcome_, o.Outcome_) && jrt.Double_compare(r.TimeS_, o.TimeS_) == 0 && jrt.Objects_equals(r.EndPoint_, o.EndPoint_) && jrt.Double_compare(r.Along_, o.Along_) == 0 && jrt.Double_compare(r.Lateral_, o.Lateral_) == 0 && jrt.Double_compare(r.ApexZ_, o.ApexZ_) == 0 && jrt.Double_compare(r.EntrySpeed_, o.EntrySpeed_) == 0 && jrt.Double_compare(r.EntryAngleDeg_, o.EntryAngleDeg_) == 0
}

func (r *Projectile_Result) HashCode() int32 {
	return jrt.Objects_hash(r.Outcome_, r.TimeS_, r.EndPoint_, r.Along_, r.Lateral_, r.ApexZ_, r.EntrySpeed_, r.EntryAngleDeg_)
}

func (r *Projectile_Result) ToString() string {
	return "Result[outcome=" + jrt.Str_Object(r.Outcome_) + ", timeS=" + jrt.Str_double(r.TimeS_) + ", endPoint=" + jrt.Str_Object(r.EndPoint_) + ", along=" + jrt.Str_double(r.Along_) + ", lateral=" + jrt.Str_double(r.Lateral_) + ", apexZ=" + jrt.Str_double(r.ApexZ_) + ", entrySpeed=" + jrt.Str_double(r.EntrySpeed_) + ", entryAngleDeg=" + jrt.Str_double(r.EntryAngleDeg_) + "]"
}

func (r *Projectile_Result) Made() bool { return r.Outcome_ == Projectile_Outcome_MAKE }

func Projectile_fly_Ball_Vec3_Vec3_Aperture(ball *Projectile_Ball, p0, v0 *Vec3, target *Aperture) *Projectile_Result {
	return Projectile_fly_Ball_Vec3_Vec3_Aperture_double_double_double(ball, p0, v0, target, Physics_AIR_DENSITY, 0.002, 4.0)
}

func Projectile_fly_Ball_Vec3_Vec3_Aperture_double_double_double(ball *Projectile_Ball, p0, v0 *Vec3, target *Aperture, airDensity, dt, maxT float64) *Projectile_Result {
	return Projectile_fly_Ball_Vec3_Vec3_Aperture_double_double_double_List(ball, p0, v0, target, airDensity, dt, maxT, nil)
}

func Projectile_fly_Ball_Vec3_Vec3_Aperture_double_double_double_List(ball *Projectile_Ball, p0, v0 *Vec3, target *Aperture, airDensity, dt, maxT float64, trace *jrt.List[*Vec3]) *Projectile_Result {
	if !jrt.Double_isFinite(dt) || dt <= 0 || !jrt.Double_isFinite(maxT) || maxT < 0 || !jrt.Double_isFinite(airDensity) || airDensity < 0 || !Projectile_finite(p0) || !Projectile_finite(v0) {
		panic(jrt.NewIllegalArgumentException("flight needs finite vectors, positive dt, nonnegative horizon and air density"))
	}
	if trace != nil {
		trace.Add(p0)
	}
	kd := 0.5 * airDensity * ball.DragCoeff() * ball.Area() / ball.MassKg()
	kl := 0.5 * airDensity * ball.LiftCoeff() * ball.Area() / ball.MassKg()
	x, y, z, vx, vy, vz := p0.X(), p0.Y(), p0.Z(), v0.X(), v0.Y(), v0.Z()
	apex := p0.Z()
	prevDist := target.SignedDistance(p0)
	horizontal := jrt.Math_hypot(v0.X(), v0.Y())
	travelX := 1.0
	if horizontal > 1e-9 {
		travelX = v0.X() / horizontal
	}
	travelY := 0.0
	if horizontal > 1e-9 {
		travelY = v0.Y() / horizontal
	}
	center, normal := *target.Center(), *target.Normal()
	radius := ball.Radius()
	//its direction over the ground is only wanted at the end: the last velocity that has one
	dirX, dirY, turned := 0.0, 0.0, false
	travel := func() *Vec2 {
		if turned {
			horizontal := jrt.Math_hypot(dirX, dirY)
			return NewVec2(dirX/horizontal, dirY/horizontal)
		}
		return NewVec2(travelX, travelY)
	}
	t := 0.0
	for t < maxT {
		prevX, prevY, prevZ := x, y, z
		step := fmin(dt, maxT-t)
		if t+step <= t {
			panic(jrt.NewIllegalArgumentException("timestep cannot advance flight time"))
		}
		h2, h6 := step/2, step/6
		ax1, ay1, az1 := projectileDrag(vx, vy, vz, kd)
		if kl != 0 {
			ax1, ay1, az1 = projectileLift(vx, vy, vz, kl, ax1, ay1, az1)
		}
		vx2, vy2, vz2 := vx+h2*ax1, vy+h2*ay1, vz+h2*az1
		ax2, ay2, az2 := projectileDrag(vx2, vy2, vz2, kd)
		if kl != 0 {
			ax2, ay2, az2 = projectileLift(vx2, vy2, vz2, kl, ax2, ay2, az2)
		}
		vx3, vy3, vz3 := vx+h2*ax2, vy+h2*ay2, vz+h2*az2
		ax3, ay3, az3 := projectileDrag(vx3, vy3, vz3, kd)
		if kl != 0 {
			ax3, ay3, az3 = projectileLift(vx3, vy3, vz3, kl, ax3, ay3, az3)
		}
		vx4, vy4, vz4 := vx+step*ax3, vy+step*ay3, vz+step*az3
		ax4, ay4, az4 := projectileDrag(vx4, vy4, vz4, kd)
		if kl != 0 {
			ax4, ay4, az4 = projectileLift(vx4, vy4, vz4, kl, ax4, ay4, az4)
		}
		x += h6 * (vx + 2*vx2 + 2*vx3 + vx4)
		y += h6 * (vy + 2*vy2 + 2*vy3 + vy4)
		z += h6 * (vz + 2*vz2 + 2*vz3 + vz4)
		vx += h6 * (ax1 + 2*ax2 + 2*ax3 + ax4)
		vy += h6 * (ay1 + 2*ay2 + 2*ay3 + ay4)
		vz += h6 * (az1 + 2*az2 + 2*az3 + az4)
		t += step
		apex = fmax(apex, z)
		if trace != nil {
			trace.Add(NewVec3(x, y, z))
		}
		if math.Abs(vx) > 2e-9 || math.Abs(vy) > 2e-9 {
			dirX, dirY, turned = vx, vy, true
		} else if horizontal := jrt.Math_hypot(vx, vy); horizontal > 1e-9 {
			dirX, dirY, turned = vx, vy, true
		}
		dist := (x-center.X_)*normal.X_ + (y-center.Y_)*normal.Y_ + (z-center.Z_)*normal.Z_
		normalVelocity := vx*normal.X_ + vy*normal.Y_ + vz*normal.Z_
		if prevDist <= 0 && dist > 0 && normalVelocity > 0 {
			f := -prevDist / (dist - prevDist)
			out := NewVec3(prevX+f*(x-prevX), prevY+f*(y-prevY), prevZ+f*(z-prevZ))
			if target.Overlaps(out, radius) {
				travel := travel()
				v := NewVec3(vx, vy, vz)
				rel := out.Minus(target.Center()).Xy()
				return NewProjectile_Result(Projectile_Outcome_SHORT, t-step+f*step, out, rel.Dot(travel), travel.Cross(rel), apex, v.Norm(), jrt.Double_NaN)
			}
		}
		if prevDist > 0 && dist <= 0 && normalVelocity < 0 {
			f := prevDist / (prevDist - dist)
			hit := NewVec3(prevX+f*(x-prevX), prevY+f*(y-prevY), prevZ+f*(z-prevZ))
			return Projectile_classify(ball, target, hit, NewVec3(vx, vy, vz), travel(), t-step+f*step, apex)
		}
		prevDist = dist
		if z <= radius {
			return Projectile_hitFloor(target, NewVec3(x, y, z), NewVec3(vx, vy, vz), travel(), t, apex)
		}
	}
	p := NewVec3(x, y, z)
	return NewProjectile_Result(Projectile_Outcome_TIMEOUT, t, p, jrt.Double_NaN, jrt.Double_NaN, apex, jrt.Double_NaN, jrt.Double_NaN)
}

func Projectile_classify(ball *Projectile_Ball, target *Aperture, hit, v *Vec3, travel *Vec2, t, apex float64) *Projectile_Result {
	rel := hit.Minus(target.Center()).Xy()
	along := rel.Dot(travel)
	lateral := travel.Cross(rel)
	speed := v.Norm()
	entry := jrt.Math_toDegrees(jrt.Math_asin(fmin(1, -v.Dot(target.Normal())/fmax(1e-9, speed))))
	if target.Fits(hit, ball.Radius()) {
		return NewProjectile_Result(Projectile_Outcome_MAKE, t, hit, along, lateral, apex, speed, entry)
	}
	l := target.Local(hit)
	tr := NewVec3(travel.X(), travel.Y(), 0)
	tu := tr.Dot(target.WidthAxis())
	th := tr.Dot(target.HeightAxis())
	tn := jrt.Math_hypot(tu, th)
	var longCoord float64
	if tn > 0.3 {
		longCoord = (l[0]*tu + l[1]*th) / tn
	} else {
		longCoord = l[1]
	}
	var o *Projectile_Outcome
	if math.Abs(lateral) > math.Abs(longCoord) {
		o = either(lateral > 0, Projectile_Outcome_LEFT, Projectile_Outcome_RIGHT)
	} else {
		o = either(longCoord > 0, Projectile_Outcome_LONG, Projectile_Outcome_SHORT)
	}
	return NewProjectile_Result(o, t, hit, along, lateral, apex, speed, entry)
}

func Projectile_hitFloor(target *Aperture, p, v *Vec3, travel *Vec2, t, apex float64) *Projectile_Result {
	rel := p.Minus(target.Center()).Xy()
	along := rel.Dot(travel)
	lateral := travel.Cross(rel)
	return NewProjectile_Result(either(along > 0, Projectile_Outcome_LONG, Projectile_Outcome_SHORT), t, p, along, lateral, apex, v.Norm(), jrt.Double_NaN)
}

func Projectile_finite(v *Vec3) bool {
	return v != nil && jrt.Double_isFinite(v.X()) && jrt.Double_isFinite(v.Y()) && jrt.Double_isFinite(v.Z())
}

// small enough to be inlined four times a step
func projectileDrag(vx, vy, vz, kd float64) (ax, ay, az float64) {
	k := kd * math.Sqrt(vx*vx+vy*vy+vz*vz)
	return -k * vx, -k * vy, -Physics_G - k*vz
}

func projectileLift(vx, vy, vz, kl, ax, ay, az float64) (float64, float64, float64) {
	sp := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if sp > 1e-9 {
		ux, uy, uz := vx/sp, vy/sp, vz/sp
		lx, ly, lz := -uz*ux, -uz*uy, 1-uz*uz
		ln := math.Sqrt(lx*lx + ly*ly + lz*lz)
		if ln > 1e-9 {
			f := kl * sp * sp / ln
			ax += f * lx
			ay += f * ly
			az += f * lz
		}
	}
	return ax, ay, az
}
