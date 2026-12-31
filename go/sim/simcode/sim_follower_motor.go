package simcode

import (
	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// the second flywheel motor, on the first one's wheel (the wheel's physics already has both motors' torque, from the first one's
// power). Its encoder turns with the wheel, half a tick apart; its direction is taken as set right
type SimFollowerMotor struct {
	First     *SimFlywheelMotor
	Direction *robot.DcMotorSimple_Direction
	Mode      *robot.DcMotor_RunMode
	Power     float64
}

func NewSimFollowerMotor(first *SimFlywheelMotor) *SimFollowerMotor {
	return &SimFollowerMotor{Direction: robot.DcMotorSimple_Direction_FORWARD, Mode: robot.DcMotor_RunMode_RUN_WITHOUT_ENCODER, First: first}
}

const SimFollowerMotor_PHASE float64 = 0.5

func (s *SimFollowerMotor) GetVelocity() float64 {
	return float64(robot.FlywheelActuator_secondEncoderSign()) * s.First.Speed(SimFollowerMotor_PHASE)
}

func (s *SimFollowerMotor) GetCurrentPosition() int32 {
	return robot.FlywheelActuator_secondEncoderSign() * jrt.D2I(s.First.Count(SimFollowerMotor_PHASE))
}

func (s *SimFollowerMotor) SetPower(power float64) {
	s.Power = fmax(-1, fmin(1, power))
}

func (s *SimFollowerMotor) GetPower() float64 {
	return s.Power
}

func (s *SimFollowerMotor) SetDirection(direction *robot.DcMotorSimple_Direction) {
	s.Direction = direction
}

func (s *SimFollowerMotor) GetDirection() *robot.DcMotorSimple_Direction {
	return s.Direction
}

func (s *SimFollowerMotor) SetMode(mode *robot.DcMotor_RunMode) {
	s.Mode = mode
}

func (s *SimFollowerMotor) GetMode() *robot.DcMotor_RunMode {
	return s.Mode
}

func (s *SimFollowerMotor) SetZeroPowerBehavior(zeroPowerBehavior *robot.DcMotor_ZeroPowerBehavior) {}
