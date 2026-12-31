package sim

import (
	"math"

	"biobuzz/jrt"
)

type Flywheel struct {
	P              *Flywheel_Params
	Motors         []*DcMotor
	Omega          float64
	TargetOmega    float64
	BusVolts_      float64
	WindingCurrent float64
	ManualDuty     float64
}

func NewFlywheel(p *Flywheel_Params) *Flywheel {
	f := &Flywheel{ManualDuty: jrt.Double_NaN, P: p, Motors: make([]*DcMotor, p.MotorCount())}
	for i := range f.Motors {
		f.Motors[i] = NewDcMotor(p.Motor())
		f.Motors[i].SetBrake(false)
	}
	return f
}

type Flywheel_Params struct {
	MoiKgm2_             float64
	RadiusM_             float64
	GearRatio_           float64
	MotorCount_          int32
	Motor_               *MotorSpec
	FrictionTorqueNm_    float64
	KpPerRpm_            float64
	VoltageCompensation_ bool
}

func NewFlywheel_Params(moiKgm2, radiusM, gearRatio float64, motorCount int32, motor *MotorSpec, frictionTorqueNm, kpPerRpm float64, voltageCompensation bool) *Flywheel_Params {
	p := &Flywheel_Params{}
	if !(moiKgm2 > 0) || !(radiusM > 0) || !(gearRatio > 0) || motorCount < 1 {
		panic(jrt.NewIllegalArgumentException("flywheel inertia, radius, gear ratio and motor count must be positive"))
	}

	p.MoiKgm2_ = moiKgm2
	p.RadiusM_ = radiusM
	p.GearRatio_ = gearRatio
	p.MotorCount_ = motorCount
	p.Motor_ = motor
	p.FrictionTorqueNm_ = frictionTorqueNm
	p.KpPerRpm_ = kpPerRpm
	p.VoltageCompensation_ = voltageCompensation
	return p
}

func (p *Flywheel_Params) MoiKgm2() float64 { return p.MoiKgm2_ }

func (p *Flywheel_Params) RadiusM() float64 { return p.RadiusM_ }

func (p *Flywheel_Params) GearRatio() float64 { return p.GearRatio_ }

func (p *Flywheel_Params) MotorCount() int32 { return p.MotorCount_ }

func (p *Flywheel_Params) Motor() *MotorSpec { return p.Motor_ }

func (p *Flywheel_Params) FrictionTorqueNm() float64 { return p.FrictionTorqueNm_ }

func (p *Flywheel_Params) KpPerRpm() float64 { return p.KpPerRpm_ }

func (p *Flywheel_Params) VoltageCompensation() bool { return p.VoltageCompensation_ }

func (p *Flywheel_Params) Equals(other any) bool {
	if p == other {
		return true
	}
	o, ok := other.(*Flywheel_Params)
	if !ok {
		return false
	}
	return jrt.Double_compare(p.MoiKgm2_, o.MoiKgm2_) == 0 && jrt.Double_compare(p.RadiusM_, o.RadiusM_) == 0 && jrt.Double_compare(p.GearRatio_, o.GearRatio_) == 0 && p.MotorCount_ == o.MotorCount_ && jrt.Objects_equals(p.Motor_, o.Motor_) && jrt.Double_compare(p.FrictionTorqueNm_, o.FrictionTorqueNm_) == 0 && jrt.Double_compare(p.KpPerRpm_, o.KpPerRpm_) == 0 && p.VoltageCompensation_ == o.VoltageCompensation_
}

func (p *Flywheel_Params) HashCode() int32 {
	return jrt.Objects_hash(p.MoiKgm2_, p.RadiusM_, p.GearRatio_, p.MotorCount_, p.Motor_, p.FrictionTorqueNm_, p.KpPerRpm_, p.VoltageCompensation_)
}

func (p *Flywheel_Params) ToString() string {
	return "Params[moiKgm2=" + jrt.Str_double(p.MoiKgm2_) + ", radiusM=" + jrt.Str_double(p.RadiusM_) + ", gearRatio=" + jrt.Str_double(p.GearRatio_) + ", motorCount=" + jrt.Str_int(p.MotorCount_) + ", motor=" + jrt.Str_Object(p.Motor_) + ", frictionTorqueNm=" + jrt.Str_double(p.FrictionTorqueNm_) + ", kpPerRpm=" + jrt.Str_double(p.KpPerRpm_) + ", voltageCompensation=" + jrt.Str_boolean(p.VoltageCompensation_) + "]"
}

func (p *Flywheel_Params) FreeSpeedRpm() float64 {
	return Physics_radPerSecToRpm(p.Motor_.FreeSpeedRadPerSec() / p.GearRatio_)
}

func (f *Flywheel) Params() *Flywheel_Params { return f.P }

func (f *Flywheel) SetTargetRpm(rpm float64) { f.TargetOmega = Physics_rpmToRadPerSec(fmax(0, rpm)) }

func (f *Flywheel) TargetRpm() float64 { return Physics_radPerSecToRpm(f.TargetOmega) }

func (f *Flywheel) Rpm() float64 { return Physics_radPerSecToRpm(f.Omega) }

func (f *Flywheel) SetRpm(rpm float64) { f.Omega = Physics_rpmToRadPerSec(rpm) }

func (f *Flywheel) BusVolts() float64 { return f.BusVolts_ }

func (f *Flywheel) MotorCurrent() float64 { return f.WindingCurrent * float64(len(f.Motors)) }

func (f *Flywheel) BatteryCurrent() float64 {
	return f.Motors[0].Duty() * f.WindingCurrent * float64(len(f.Motors))
}

func (f *Flywheel) Feedforward(busV float64) float64 {
	m := f.P.Motor()
	motorOmega := f.TargetOmega * f.P.GearRatio()
	torquePerMotor := f.P.FrictionTorqueNm() / (float64(f.P.MotorCount()) * f.P.GearRatio())
	current := (torquePerMotor + m.FrictionTorque()) / m.Kt()
	volts := m.Kv()*motorOmega + current*m.Resistance()
	var ref float64
	if f.P.VoltageCompensation() {
		ref = fmax(1, busV)
	} else {
		ref = m.NominalVolts()
	}
	return either(f.TargetOmega <= 0, 0, volts/ref)
}

func (f *Flywheel) FeedforwardDuty(busV float64) float64 {
	return f.Feedforward(busV)
}

func (f *Flywheel) SetManualDuty(duty float64) {
	f.ManualDuty = duty
}

func (f *Flywheel) Command(busV float64) {
	var duty float64
	if !(f.ManualDuty != f.ManualDuty) {
		duty = f.ManualDuty
	} else if !(f.TargetOmega <= 0) {
		duty = f.Feedforward(busV) + f.P.KpPerRpm()*Physics_radPerSecToRpm(f.TargetOmega-f.Omega)
	}
	duty = fmax(0, fmin(1, duty))
	for _, m := range f.Motors {
		m.SetDuty(duty)
	}
}

func (f *Flywheel) BatteryCurrentAt(v float64) float64 {
	f.Command(v)
	motorOmega := f.Omega * f.P.GearRatio()
	total := 0.0
	for _, m := range f.Motors {
		total += m.BatteryCurrent(m.Current(v, motorOmega))
	}
	return total
}

func (f *Flywheel) Step(dt float64, battery *Battery, otherBatteryCurrentA float64) {
	v := battery.Solve(func(volts float64) float64 { return otherBatteryCurrentA + f.BatteryCurrentAt(volts) })
	f.StepAt(dt, v)
	battery.Drain(dt)
}

func (f *Flywheel) StepAt(dt, busV float64) {
	f.BusVolts_ = busV
	f.Command(busV)
	motorOmega := f.Omega * f.P.GearRatio()
	torque := 0.0
	f.WindingCurrent = 0
	for _, m := range f.Motors {
		c := m.Current(busV, motorOmega)
		f.WindingCurrent = c
		torque += m.Torque(c, motorOmega) * f.P.GearRatio()
	}
	if math.Abs(f.Omega) > 1e-6 {
		torque -= jrt.Math_copySign(f.P.FrictionTorqueNm(), f.Omega)
	} else if math.Abs(torque) <= f.P.FrictionTorqueNm() {
		torque = 0
	}
	f.Omega += torque / f.P.MoiKgm2() * dt
	if f.Omega < 0 {
		f.Omega = 0
	}
}

type Flywheel_Shot struct {
	ExitSpeed_  float64
	OmegaAfter_ float64
}

func NewFlywheel_Shot(exitSpeed, omegaAfter float64) *Flywheel_Shot {
	return &Flywheel_Shot{ExitSpeed_: exitSpeed, OmegaAfter_: omegaAfter}
}

func (s *Flywheel_Shot) ExitSpeed() float64 { return s.ExitSpeed_ }

func (s *Flywheel_Shot) OmegaAfter() float64 { return s.OmegaAfter_ }

func (s *Flywheel_Shot) Equals(other any) bool {
	if s == other {
		return true
	}
	o, ok := other.(*Flywheel_Shot)
	if !ok {
		return false
	}
	return jrt.Double_compare(s.ExitSpeed_, o.ExitSpeed_) == 0 && jrt.Double_compare(s.OmegaAfter_, o.OmegaAfter_) == 0
}

func (s *Flywheel_Shot) HashCode() int32 {
	return jrt.Objects_hash(s.ExitSpeed_, s.OmegaAfter_)
}

func (s *Flywheel_Shot) ToString() string {
	return "Shot[exitSpeed=" + jrt.Str_double(s.ExitSpeed_) + ", omegaAfter=" + jrt.Str_double(s.OmegaAfter_) + "]"
}

func Flywheel_shotFrom(omegaBefore, radiusM, moiKgm2, ballMassKg, exitSpeedRatio, energyLossFactor float64) *Flywheel_Shot {
	after, v := omegaBefore, 0.0
	for range 4 {
		mid := 0.5 * (omegaBefore + after)
		v = exitSpeedRatio * mid * radiusM
		e := energyLossFactor * 0.5 * ballMassKg * v * v
		after = math.Sqrt(fmax(0, omegaBefore*omegaBefore-2*e/moiKgm2))
	}
	return NewFlywheel_Shot(v, after)
}

func (f *Flywheel) Fire(ballMassKg, exitSpeedRatio, energyLossFactor float64) float64 {
	s := Flywheel_shotFrom(f.Omega, f.P.RadiusM(), f.P.MoiKgm2(), ballMassKg, exitSpeedRatio, energyLossFactor)
	f.Omega = s.OmegaAfter()
	return s.ExitSpeed()
}
