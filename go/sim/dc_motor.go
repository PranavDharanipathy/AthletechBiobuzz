package sim

import (
	"math"

	"biobuzz/jrt"
)

type DcMotor struct {
	Spec_               *MotorSpec
	R, Kt, Kv, Friction float64
	Duty_               float64
	CurrentLimitA       float64
	Brake               bool
}

func NewDcMotor(spec *MotorSpec) *DcMotor {
	return &DcMotor{
		CurrentLimitA: jrt.Double_POSITIVE_INFINITY,
		Brake:         true,
		Spec_:         spec,
		R:             spec.Resistance(),
		Kt:            spec.Kt(),
		Kv:            spec.Kv(),
		Friction:      spec.FrictionTorque(),
	}
}

func (d *DcMotor) Spec() *MotorSpec { return d.Spec_ }

func (d *DcMotor) SetDuty(duty float64) {
	d.Duty_ = fmax(-1, fmin(1, duty))
}

func (d *DcMotor) Duty() float64 { return d.Duty_ }

func (d *DcMotor) SetCurrentLimit(amps float64) {
	d.CurrentLimitA = either(amps > 0, amps, jrt.Double_POSITIVE_INFINITY)
}

func (d *DcMotor) SetBrake(brake bool) { d.Brake = brake }

func (d *DcMotor) Current(busVolts, omega float64) float64 {
	if d.Duty_ == 0 && !d.Brake {
		return 0
	}
	i := (d.Duty_*busVolts - d.Kv*omega) / d.R
	return fmax(-d.CurrentLimitA, fmin(d.CurrentLimitA, i))
}

func (d *DcMotor) BatteryCurrent(windingCurrent float64) float64 {
	return d.Duty_ * windingCurrent
}

func (d *DcMotor) SpeedForTorque(busVolts, torque, from, dir float64) float64 {
	if d.Kv > 0 && d.Kt > 0 && d.R > 0 {
		for sg := int32(-1); sg <= 1; sg += 2 {
			w := (d.Duty_*busVolts - d.R*(torque+d.Friction*float64(sg))/d.Kt) / d.Kv
			if math.Abs(w) > 1e-9 && jrt.Math_signum(w) != float64(sg) {
				continue
			}
			if (w-from)*dir < -1e-9 {
				continue
			}
			if math.Abs((d.Duty_*busVolts-d.Kv*w)/d.R) > d.CurrentLimitA {
				continue
			}
			if d.Duty_ == 0 && !d.Brake {
				continue
			}
			return w
		}
	}
	step := fmax(1, d.Spec_.FreeSpeedRadPerSec())
	lo, hi := from, from+dir*step
	for g := int32(0); g < 30 && dir*(d.Torque(d.Current(busVolts, hi), hi)-torque) > 0; g++ {
		lo = hi
		hi += dir * step
	}
	for range 60 {
		mid := 0.5 * (lo + hi)
		if dir*(d.Torque(d.Current(busVolts, mid), mid)-torque) > 0 {
			lo = mid
		} else {
			hi = mid
		}
	}
	return 0.5 * (lo + hi)
}

func (d *DcMotor) Torque(windingCurrent, omega float64) float64 {
	t := d.Kt * windingCurrent
	if math.Abs(omega) > 1e-6 {
		return t - jrt.Math_copySign(d.Friction, omega)
	}
	if math.Abs(t) <= d.Friction {
		return 0
	}
	return t - jrt.Math_copySign(d.Friction, t)
}
