package sim

import (
	"math"

	"biobuzz/jrt"
)

type MecanumDrive struct {
	P             *MecanumDrive_Params
	Motors        []*DcMotor
	K             float64
	TractionLimit float64

	X_, Y_, Heading_, Vx_, Vy_, Omega_ float64
	WheelCurrent                       []float64
	Slipping                           []bool
	WheelSlip_                         []float64
	BusVolts_, BatteryCurrent_         float64

	PushX, PushY, PushTorque float64
	rimAccel                 [4]float64
}

func NewMecanumDrive(p *MecanumDrive_Params) *MecanumDrive {
	md := &MecanumDrive{Motors: make([]*DcMotor, 4), WheelCurrent: make([]float64, 4), Slipping: make([]bool, 4), WheelSlip_: make([]float64, 4), P: p}
	for i := range 4 {
		md.Motors[i] = NewDcMotor(p.Motor())
		md.Motors[i].SetBrake(p.Brake())
		md.Motors[i].SetCurrentLimit(p.CurrentLimitA())
	}
	md.K = (p.TrackWidthM() + p.WheelbaseM()) / 2
	if p.FrictionCoeff() > 0 {
		md.TractionLimit = p.FrictionCoeff() * p.MassKg() * Physics_G / 4 / jrt.Math_sqrt(2)
	} else {
		md.TractionLimit = jrt.Double_POSITIVE_INFINITY
	}
	return md
}

const (
	MecanumDrive_FL int32 = 0
	MecanumDrive_FR int32 = 1
	MecanumDrive_BL int32 = 2
	MecanumDrive_BR int32 = 3
)

type MecanumDrive_Params struct {
	MassKg_                 float64
	MoiKgm2_                float64
	WheelRadiusM_           float64
	TrackWidthM_            float64
	WheelbaseM_             float64
	GearRatio_              float64
	Motor_                  *MotorSpec
	FrictionCoeff_          float64
	StrafeEfficiency_       float64
	RollingResistanceCoeff_ float64
	CurrentLimitA_          float64
	MaxPower_               float64
	Brake_                  bool
	SpinMassKg              float64 // rotors and wheels, felt at the rim: slows it like mass, puts no weight on the tiles
}

func NewMecanumDrive_Params(massKg, moiKgm2, wheelRadiusM, trackWidthM, wheelbaseM, gearRatio float64, motor *MotorSpec, frictionCoeff, strafeEfficiency, rollingResistanceCoeff, currentLimitA, maxPower float64, brake bool) *MecanumDrive_Params {
	p := &MecanumDrive_Params{}
	if !(massKg > 0) || !(moiKgm2 > 0) || !(wheelRadiusM > 0) || !(gearRatio > 0) {
		panic(jrt.NewIllegalArgumentException("mass, inertia, wheel radius and gear ratio must be positive"))
	}
	if !(strafeEfficiency > 0 && strafeEfficiency <= 1) {
		panic(jrt.NewIllegalArgumentException("strafe efficiency must be in (0, 1]"))
	}

	p.MassKg_ = massKg
	p.MoiKgm2_ = moiKgm2
	p.WheelRadiusM_ = wheelRadiusM
	p.TrackWidthM_ = trackWidthM
	p.WheelbaseM_ = wheelbaseM
	p.GearRatio_ = gearRatio
	p.Motor_ = motor
	p.FrictionCoeff_ = frictionCoeff
	p.StrafeEfficiency_ = strafeEfficiency
	p.RollingResistanceCoeff_ = rollingResistanceCoeff
	p.CurrentLimitA_ = currentLimitA
	p.MaxPower_ = maxPower
	p.Brake_ = brake
	return p
}

func (p *MecanumDrive_Params) MassKg() float64 { return p.MassKg_ }

func (p *MecanumDrive_Params) MoiKgm2() float64 { return p.MoiKgm2_ }

func (p *MecanumDrive_Params) WheelRadiusM() float64 { return p.WheelRadiusM_ }

func (p *MecanumDrive_Params) TrackWidthM() float64 { return p.TrackWidthM_ }

func (p *MecanumDrive_Params) WheelbaseM() float64 { return p.WheelbaseM_ }

func (p *MecanumDrive_Params) GearRatio() float64 { return p.GearRatio_ }

func (p *MecanumDrive_Params) Motor() *MotorSpec { return p.Motor_ }

func (p *MecanumDrive_Params) FrictionCoeff() float64 { return p.FrictionCoeff_ }

func (p *MecanumDrive_Params) StrafeEfficiency() float64 { return p.StrafeEfficiency_ }

func (p *MecanumDrive_Params) RollingResistanceCoeff() float64 { return p.RollingResistanceCoeff_ }

func (p *MecanumDrive_Params) CurrentLimitA() float64 { return p.CurrentLimitA_ }

func (p *MecanumDrive_Params) MaxPower() float64 { return p.MaxPower_ }

func (p *MecanumDrive_Params) Brake() bool { return p.Brake_ }

func (p *MecanumDrive_Params) Equals(other any) bool {
	if p == other {
		return true
	}
	o, ok := other.(*MecanumDrive_Params)
	if !ok {
		return false
	}
	return jrt.Double_compare(p.MassKg_, o.MassKg_) == 0 && jrt.Double_compare(p.MoiKgm2_, o.MoiKgm2_) == 0 && jrt.Double_compare(p.WheelRadiusM_, o.WheelRadiusM_) == 0 && jrt.Double_compare(p.TrackWidthM_, o.TrackWidthM_) == 0 && jrt.Double_compare(p.WheelbaseM_, o.WheelbaseM_) == 0 && jrt.Double_compare(p.GearRatio_, o.GearRatio_) == 0 && jrt.Objects_equals(p.Motor_, o.Motor_) && jrt.Double_compare(p.FrictionCoeff_, o.FrictionCoeff_) == 0 && jrt.Double_compare(p.StrafeEfficiency_, o.StrafeEfficiency_) == 0 && jrt.Double_compare(p.RollingResistanceCoeff_, o.RollingResistanceCoeff_) == 0 && jrt.Double_compare(p.CurrentLimitA_, o.CurrentLimitA_) == 0 && jrt.Double_compare(p.MaxPower_, o.MaxPower_) == 0 && p.Brake_ == o.Brake_
}

func (p *MecanumDrive_Params) HashCode() int32 {
	return jrt.Objects_hash(p.MassKg_, p.MoiKgm2_, p.WheelRadiusM_, p.TrackWidthM_, p.WheelbaseM_, p.GearRatio_, p.Motor_, p.FrictionCoeff_, p.StrafeEfficiency_, p.RollingResistanceCoeff_, p.CurrentLimitA_, p.MaxPower_, p.Brake_)
}

func (p *MecanumDrive_Params) ToString() string {
	return "Params[massKg=" + jrt.Str_double(p.MassKg_) + ", moiKgm2=" + jrt.Str_double(p.MoiKgm2_) + ", wheelRadiusM=" + jrt.Str_double(p.WheelRadiusM_) + ", trackWidthM=" + jrt.Str_double(p.TrackWidthM_) + ", wheelbaseM=" + jrt.Str_double(p.WheelbaseM_) + ", gearRatio=" + jrt.Str_double(p.GearRatio_) + ", motor=" + jrt.Str_Object(p.Motor_) + ", frictionCoeff=" + jrt.Str_double(p.FrictionCoeff_) + ", strafeEfficiency=" + jrt.Str_double(p.StrafeEfficiency_) + ", rollingResistanceCoeff=" + jrt.Str_double(p.RollingResistanceCoeff_) + ", currentLimitA=" + jrt.Str_double(p.CurrentLimitA_) + ", maxPower=" + jrt.Str_double(p.MaxPower_) + ", brake=" + jrt.Str_boolean(p.Brake_) + "]"
}

func (p *MecanumDrive_Params) TheoreticalTopSpeed() float64 {
	return p.Motor_.FreeSpeedRadPerSec() / p.GearRatio_ * p.WheelRadiusM_
}

func (md *MecanumDrive) Params() *MecanumDrive_Params { return md.P }

func (md *MecanumDrive) Reset(x, y, heading float64) {
	md.X_ = x
	md.Y_ = y
	md.Heading_ = heading
	md.Vx_, md.Vy_, md.Omega_ = 0, 0, 0
	md.rimAccel = [4]float64{}
}

func (md *MecanumDrive) Push(fieldX, fieldY, torqueCcw float64) {
	md.PushX = fieldX
	md.PushY = fieldY
	md.PushTorque = torqueCcw
}

func (md *MecanumDrive) SetPowers(fl, fr, bl, br float64) {
	cap_ := 1.0
	if md.P.MaxPower() > 0 {
		cap_ = md.P.MaxPower()
	}
	md.Motors[MecanumDrive_FL].SetDuty(fl * cap_)
	md.Motors[MecanumDrive_FR].SetDuty(fr * cap_)
	md.Motors[MecanumDrive_BL].SetDuty(bl * cap_)
	md.Motors[MecanumDrive_BR].SetDuty(br * cap_)
}

func (md *MecanumDrive) Drive(forward, strafeLeft, turnCcw float64) {
	fl := forward - strafeLeft - turnCcw
	fr := forward + strafeLeft + turnCcw
	bl := forward + strafeLeft - turnCcw
	br := forward - strafeLeft + turnCcw
	m := fmax(1, fmax(fmax(math.Abs(fl), math.Abs(fr)), fmax(math.Abs(bl), math.Abs(br))))
	md.SetPowers(fl/m, fr/m, bl/m, br/m)
}

func (md *MecanumDrive) Step(dt float64, battery *Battery, otherBatteryCurrentA float64) {
	c, s := jrt.Math_cos(md.Heading_), jrt.Math_sin(md.Heading_)
	vxr, vyr := c*md.Vx_+s*md.Vy_, -s*md.Vx_+c*md.Vy_
	eta := md.P.StrafeEfficiency()
	surface := []float64{
		vxr - vyr/eta - md.K*md.Omega_,
		vxr + vyr/eta + md.K*md.Omega_,
		vxr + vyr/eta - md.K*md.Omega_,
		vxr - vyr/eta + md.K*md.Omega_,
	}
	shaft := make([]float64, 4)
	for i := range 4 {
		shaft[i] = surface[i] / md.P.WheelRadiusM() * md.P.GearRatio()
	}

	md.BusVolts_ = battery.Solve(func(v float64) float64 {
		total := otherBatteryCurrentA
		for i := range int32(4) {
			_, cur := md.shaft(i, v, shaft[i])
			total += md.Motors[i].BatteryCurrent(cur)
		}
		return total
	})
	md.BatteryCurrent_ = battery.LastCurrent()

	f := make([]float64, 4)
	spin := 0.0
	for i := range int32(4) {
		w, cur := md.shaft(i, md.BusVolts_, shaft[i])
		md.WheelCurrent[i] = cur
		force := md.Motors[i].Torque(cur, w) * md.P.GearRatio() / md.P.WheelRadiusM()
		md.Slipping[i] = w != shaft[i]
		md.WheelSlip_[i] = (w - shaft[i]) / md.P.GearRatio() * md.P.WheelRadiusM()
		if md.Slipping[i] {
			f[i] = jrt.Math_copySign(md.TractionLimit, force)
		} else {
			f[i] = force
			spin += md.P.SpinMassKg / 4
		}
	}
	// sideways the wheels turn 1/eta faster
	spinLeft := spin / (eta * eta)
	mass, massLeft, moi := md.P.MassKg()+spin, md.P.MassKg()+spinLeft, md.P.MoiKgm2()+spin*md.K*md.K
	fx := f[MecanumDrive_FL] + f[MecanumDrive_FR] + f[MecanumDrive_BL] + f[MecanumDrive_BR]
	fy := eta * (-f[MecanumDrive_FL] + f[MecanumDrive_FR] + f[MecanumDrive_BL] - f[MecanumDrive_BR])
	tz := md.K * (-f[MecanumDrive_FL] + f[MecanumDrive_FR] - f[MecanumDrive_BL] + f[MecanumDrive_BR])
	fx += c*md.PushX + s*md.PushY
	fy += -s*md.PushX + c*md.PushY
	tz += md.PushTorque
	// the rotors go by the wheel speed, which also changes when the robot turns under its own velocity
	fx -= spin * md.Omega_ * vyr
	fy += spinLeft * md.Omega_ * vxr

	rr := md.P.RollingResistanceCoeff() * md.P.MassKg() * Physics_G
	sp := jrt.Math_hypot(vxr, vyr)
	if sp > 1e-4 {
		cap_ := fmin(rr, mass*sp/dt)
		fx -= cap_ * vxr / sp
		fy -= cap_ * vyr / sp
	} else {
		fn := jrt.Math_hypot(fx, fy)
		if fn <= rr {
			fx, fy = 0, 0
		} else {
			fx -= rr * fx / fn
			fy -= rr * fy / fn
		}
	}
	rrT := rr * md.K / 2
	if math.Abs(md.Omega_) > 1e-4 {
		tz -= jrt.Math_copySign(fmin(rrT, moi*math.Abs(md.Omega_)/dt), md.Omega_)
	} else if math.Abs(tz) <= rrT {
		tz = 0
	} else {
		tz -= jrt.Math_copySign(rrT, tz)
	}

	accelForward, accelLeft := fx/mass, fy/massLeft
	ax := c*accelForward - s*accelLeft
	ay := s*accelForward + c*accelLeft
	if md.P.SpinMassKg > 0 {
		af, al, aw := accelForward+md.Omega_*vyr, (accelLeft-md.Omega_*vxr)/eta, md.K*tz/moi
		md.rimAccel = [4]float64{af - al - aw, af + al + aw, af + al - aw, af - al + aw}
	}
	md.Vx_ += ax * dt
	md.Vy_ += ay * dt
	md.Omega_ += tz / moi * dt
	md.X_ += md.Vx_ * dt
	md.Y_ += md.Vy_ * dt
	md.Heading_ += md.Omega_ * dt
	battery.Drain(dt)
}

// its speed and current: a wheel that doesn't slip turns at noSlip
func (md *MecanumDrive) shaft(i int32, v, noSlip float64) (w, amps float64) {
	m := md.Motors[i]
	amps = m.Current(v, noSlip)
	f0 := m.Torque(amps, noSlip)*md.P.GearRatio()/md.P.WheelRadiusM() - md.P.SpinMassKg/4*md.rimAccel[i]
	if !(math.Abs(f0) > md.TractionLimit) {
		return noSlip, amps
	}
	dir := jrt.Math_signum(f0)
	w = m.SpeedForTorque(v, dir*md.TractionLimit*md.P.WheelRadiusM()/md.P.GearRatio(), noSlip, dir)
	return w, m.Current(v, w)
}

func (md *MecanumDrive) MoveTo(x, y float64) {
	md.X_ = x
	md.Y_ = y
}

func (md *MecanumDrive) Collide(nx, ny, restitution float64) float64 {
	n := jrt.Math_hypot(nx, ny)
	if n == 0 {
		return 0
	}
	nx /= n
	ny /= n
	vn := md.Vx_*nx + md.Vy_*ny
	if vn >= 0 {
		return 0
	}
	dv := -(1 + restitution) * vn
	md.Vx_ += dv * nx
	md.Vy_ += dv * ny
	return dv
}

func (md *MecanumDrive) X() float64 { return md.X_ }

func (md *MecanumDrive) Y() float64 { return md.Y_ }

func (md *MecanumDrive) Heading() float64 { return md.Heading_ }

func (md *MecanumDrive) Vx() float64 { return md.Vx_ }

func (md *MecanumDrive) Vy() float64 { return md.Vy_ }

func (md *MecanumDrive) Omega() float64 { return md.Omega_ }

func (md *MecanumDrive) ForwardSpeed() float64 {
	return jrt.Math_cos(md.Heading_)*md.Vx_ + jrt.Math_sin(md.Heading_)*md.Vy_
}

func (md *MecanumDrive) LeftSpeed() float64 {
	return -jrt.Math_sin(md.Heading_)*md.Vx_ + jrt.Math_cos(md.Heading_)*md.Vy_
}

func (md *MecanumDrive) Speed() float64 { return jrt.Math_hypot(md.Vx_, md.Vy_) }

func (md *MecanumDrive) BusVolts() float64 { return md.BusVolts_ }

func (md *MecanumDrive) BatteryCurrent() float64 { return md.BatteryCurrent_ }

func (md *MecanumDrive) MotorCurrentTotal() float64 {
	t := 0.0
	for _, c := range md.WheelCurrent {
		t += math.Abs(c)
	}
	return t
}

func (md *MecanumDrive) AnySlipping() bool {
	for _, b := range md.Slipping {
		if b {
			return true
		}
	}
	return false
}

func (md *MecanumDrive) WheelSlip(i int32) float64 { return math.Abs(md.WheelSlip_[i]) }

func (md *MecanumDrive) SlipSpeedMean() float64 {
	t := 0.0
	for _, s := range md.WheelSlip_ {
		t += math.Abs(s)
	}
	return t / 4
}
