package sim

import (
	"math"

	"biobuzz/jrt"
)

type DriveTimePredictor_Axis struct {
	jrt.Enum
}

var (
	DriveTimePredictor_Axis_FORWARD = &DriveTimePredictor_Axis{jrt.NewEnum("FORWARD", 0)}
	DriveTimePredictor_Axis_STRAFE  = &DriveTimePredictor_Axis{jrt.NewEnum("STRAFE", 1)}
	DriveTimePredictor_Axis_TURN    = &DriveTimePredictor_Axis{jrt.NewEnum("TURN", 2)}
)

func DriveTimePredictor_Axis_values() []*DriveTimePredictor_Axis {
	return []*DriveTimePredictor_Axis{DriveTimePredictor_Axis_FORWARD, DriveTimePredictor_Axis_STRAFE, DriveTimePredictor_Axis_TURN}
}

func DriveTimePredictor_Axis_valueOf(name string) *DriveTimePredictor_Axis {
	for _, e := range DriveTimePredictor_Axis_values() {
		if e.Name() == name {
			return e
		}
	}
	panic(jrt.NewIllegalArgumentException("No enum constant org.athletech.sim.predict.DriveTimePredictor.Axis." + name))
}

const DriveTimePredictor_DT float64 = 0.002

type DriveTimePredictor_Move struct {
	TimeS_        float64
	PeakSpeed_    float64
	PeakCurrentA_ float64
	MinBusV_      float64
}

func NewDriveTimePredictor_Move(timeS, peakSpeed, peakCurrentA, minBusV float64) *DriveTimePredictor_Move {
	return &DriveTimePredictor_Move{TimeS_: timeS, PeakSpeed_: peakSpeed, PeakCurrentA_: peakCurrentA, MinBusV_: minBusV}
}

func (m *DriveTimePredictor_Move) TimeS() float64 { return m.TimeS_ }

func (m *DriveTimePredictor_Move) PeakSpeed() float64 { return m.PeakSpeed_ }

func (m *DriveTimePredictor_Move) PeakCurrentA() float64 { return m.PeakCurrentA_ }

func (m *DriveTimePredictor_Move) MinBusV() float64 { return m.MinBusV_ }

func (m *DriveTimePredictor_Move) Equals(other any) bool {
	if m == other {
		return true
	}
	o, ok := other.(*DriveTimePredictor_Move)
	if !ok {
		return false
	}
	return jrt.Double_compare(m.TimeS_, o.TimeS_) == 0 && jrt.Double_compare(m.PeakSpeed_, o.PeakSpeed_) == 0 && jrt.Double_compare(m.PeakCurrentA_, o.PeakCurrentA_) == 0 && jrt.Double_compare(m.MinBusV_, o.MinBusV_) == 0
}

func (m *DriveTimePredictor_Move) HashCode() int32 {
	return jrt.Objects_hash(m.TimeS_, m.PeakSpeed_, m.PeakCurrentA_, m.MinBusV_)
}

func (m *DriveTimePredictor_Move) ToString() string {
	return "Move[timeS=" + jrt.Str_double(m.TimeS_) + ", peakSpeed=" + jrt.Str_double(m.PeakSpeed_) + ", peakCurrentA=" + jrt.Str_double(m.PeakCurrentA_) + ", minBusV=" + jrt.Str_double(m.MinBusV_) + "]"
}

func DriveTimePredictor_timeTo(p *MecanumDrive_Params, battery func() *Battery, otherCurrentA float64, axis *DriveTimePredictor_Axis, amount float64) *DriveTimePredictor_Move {
	if amount <= 0 {
		return NewDriveTimePredictor_Move(0, 0, 0, jrt.Double_NaN)
	}
	lo, hi := 0.0, amount
	var best *DriveTimePredictor_Move
	bestErr := jrt.Double_POSITIVE_INFINITY
	for range 32 {
		sw := 0.5 * (lo + hi)
		out := make([]float64, 1)
		m := DriveTimePredictor_run(p, battery(), otherCurrentA, axis, sw, out)
		if out[0] < amount {
			lo = sw
		} else {
			hi = sw
		}
		err := math.Abs(out[0] - amount)
		if err < bestErr {
			bestErr = err
			best = m
		}
		if err < amount*1e-4 {
			break
		}
	}
	return best
}

func DriveTimePredictor_run(p *MecanumDrive_Params, battery *Battery, otherCurrentA float64, axis *DriveTimePredictor_Axis, switchAt float64, out []float64) *DriveTimePredictor_Move {
	d := NewMecanumDrive(p)
	d.Reset(0, 0, 0)
	t, peakV, peakI, minV := 0.0, 0.0, 0.0, jrt.Double_POSITIVE_INFINITY
	braking := false
	for t < 30 {
		pos, vel := DriveTimePredictor_positionOf(d, axis), DriveTimePredictor_velocityOf(d, axis)
		if !braking && pos >= switchAt {
			braking = true
		}
		if braking && vel <= 0 {
			break
		}
		cmd := float64(either[int32](braking, -1, 1))
		switch axis {
		case DriveTimePredictor_Axis_FORWARD:
			d.Drive(cmd, 0, 0)
		case DriveTimePredictor_Axis_STRAFE:
			d.Drive(0, cmd, 0)
		case DriveTimePredictor_Axis_TURN:
			d.Drive(0, 0, cmd)
		}
		d.Step(DriveTimePredictor_DT, battery, otherCurrentA)
		t += DriveTimePredictor_DT
		peakV = fmax(peakV, math.Abs(DriveTimePredictor_velocityOf(d, axis)))
		peakI = fmax(peakI, d.MotorCurrentTotal())
		minV = fmin(minV, d.BusVolts())
	}
	out[0] = DriveTimePredictor_positionOf(d, axis)
	return NewDriveTimePredictor_Move(t, peakV, peakI, minV)
}

func DriveTimePredictor_positionOf(d *MecanumDrive, axis *DriveTimePredictor_Axis) float64 {
	switch axis {
	case DriveTimePredictor_Axis_FORWARD:
		return d.X()
	case DriveTimePredictor_Axis_STRAFE:
		return d.Y()
	default:
		return d.Heading()
	}
}

func DriveTimePredictor_velocityOf(d *MecanumDrive, axis *DriveTimePredictor_Axis) float64 {
	switch axis {
	case DriveTimePredictor_Axis_FORWARD:
		return d.ForwardSpeed()
	case DriveTimePredictor_Axis_STRAFE:
		return d.LeftSpeed()
	default:
		return d.Omega()
	}
}
