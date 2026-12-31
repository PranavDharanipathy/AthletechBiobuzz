package simcode

import (
	"math"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

type SimFlywheelMotor struct {
	Physics_         *sim.Flywheel
	TicksPerMotorRev float64
	VelocityWindow   float64

	Direction             *robot.DcMotorSimple_Direction
	Mode                  *robot.DcMotor_RunMode
	Power                 float64
	MotorRevs             float64
	RingTime, RingTicks   []float64
	RingNewest, RingCount int32
	Now                   float64
}

func NewSimFlywheelMotor(physics *sim.Flywheel, ticksPerMotorRev, velocityWindow float64) *SimFlywheelMotor {
	s := &SimFlywheelMotor{
		Direction:        robot.DcMotorSimple_Direction_FORWARD,
		Mode:             robot.DcMotor_RunMode_RUN_WITHOUT_ENCODER,
		RingTime:         make([]float64, SimFlywheelMotor_RING),
		RingTicks:        make([]float64, SimFlywheelMotor_RING),
		RingNewest:       -1,
		Physics_:         physics,
		TicksPerMotorRev: ticksPerMotorRev,
		VelocityWindow:   fmax(velocityWindow, 1e-4),
	}
	physics.SetManualDuty(0)
	return s
}

const SimFlywheelMotor_RING int32 = 8192

func (s *SimFlywheelMotor) Physics() *sim.Flywheel {
	return s.Physics_
}

func (s *SimFlywheelMotor) Step(t, h float64, battery *sim.Battery, otherCurrentA float64) {
	s.Physics_.Step(h, battery, otherCurrentA)
	s.MotorRevs += s.Physics_.Rpm() / 60 * s.Physics_.Params().GearRatio() * h
	s.Now = t + h
	s.RingNewest = (s.RingNewest + 1) % SimFlywheelMotor_RING
	s.RingTime[s.RingNewest] = s.Now
	s.RingTicks[s.RingNewest] = s.MotorRevs * s.TicksPerMotorRev
	if s.RingCount < SimFlywheelMotor_RING {
		s.RingCount++
	}
}

func (s *SimFlywheelMotor) Sign() float64 {
	return float64(either[int32](s.Direction == robot.DcMotorSimple_Direction_FORWARD, 1, -1))
}

func (s *SimFlywheelMotor) GetCurrentPosition() int32 {
	// motor revs already carry the gear (step), so these are the motor's own ticks
	return jrt.D2I(s.Sign() * s.Count(0))
}

// whole ticks of an encoder on the same wheel that starts `phase` of a tick further on
func (s *SimFlywheelMotor) Count(phase float64) float64 {
	return math.Floor(s.MotorRevs*s.TicksPerMotorRev + phase)
}

func (s *SimFlywheelMotor) GetVelocity() float64 {
	return s.Sign() * s.Speed(0)
}

func (s *SimFlywheelMotor) Speed(phase float64) float64 {
	if s.RingCount < 2 {
		return 0
	}
	newest, oldest := s.RingNewest, s.RingNewest
	for k := int32(1); k < s.RingCount; k++ {
		i := (s.RingNewest - k + SimFlywheelMotor_RING) % SimFlywheelMotor_RING
		oldest = i
		if s.Now-s.RingTime[i] >= s.VelocityWindow {
			break
		}
	}
	span := s.RingTime[newest] - s.RingTime[oldest]
	if span <= 0 {
		return 0
	}
	// the hub counts whole ticks: 20 ticks/s a step over 50 ms
	return float64(jrt.Math_round((math.Floor(s.RingTicks[newest]+phase) - math.Floor(s.RingTicks[oldest]+phase)) / span))
}

func (s *SimFlywheelMotor) SetPower(power float64) {
	s.Power = fmax(-1, fmin(1, power))
	s.Physics_.SetManualDuty(s.Sign() * s.Power)
}

func (s *SimFlywheelMotor) GetPower() float64 {
	return s.Power
}

func (s *SimFlywheelMotor) SetDirection(direction *robot.DcMotorSimple_Direction) {
	s.Direction = direction
}

func (s *SimFlywheelMotor) GetDirection() *robot.DcMotorSimple_Direction {
	return s.Direction
}

func (s *SimFlywheelMotor) SetMode(mode *robot.DcMotor_RunMode) {
	s.Mode = mode
}

func (s *SimFlywheelMotor) GetMode() *robot.DcMotor_RunMode {
	return s.Mode
}

func (s *SimFlywheelMotor) SetZeroPowerBehavior(zeroPowerBehavior *robot.DcMotor_ZeroPowerBehavior) {}
