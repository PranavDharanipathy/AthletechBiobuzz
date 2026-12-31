package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim/simcode"
)

type FlywheelSpeedReaderTest struct {
	Reader *robot.FlywheelSpeedReader
	T      float64
}

func NewFlywheelSpeedReaderTest() *FlywheelSpeedReaderTest {
	return &FlywheelSpeedReaderTest{Reader: robot.NewFlywheelSpeedReader()}
}

const FlywheelSpeedReaderTest_DT float64 = 0.03

func (f *FlywheelSpeedReaderTest) Feed(first, second, seconds float64) float64 {
	out := jrt.Double_NaN
	for n := jrt.D2I(math.Ceil(seconds/FlywheelSpeedReaderTest_DT - 1e-9)); n > 0; n-- {
		f.T += FlywheelSpeedReaderTest_DT
		out = f.Reader.Update(f.T, first, second)
	}
	return out
}

func (f *FlywheelSpeedReaderTest) SecondNeverPlugged() {
	jrt.Assert_assertEquals_double_double_double(1400, f.Feed(1400, 0, 3), 1e-9)
	jrt.Assert_assertFalse_boolean(f.Reader.IsSecondPresent())
	jrt.Assert_assertFalse_boolean(f.Reader.IsSecondDead())
	jrt.Assert_assertFalse_boolean(f.Reader.UsingBoth())
	jrt.Assert_assertEquals_double_double_double(200, f.Feed(200, 0, 1), 1e-9)
}

func (f *FlywheelSpeedReaderTest) BothGoodAverage() {
	jrt.Assert_assertEquals_double_double_double(1400, f.Feed(1400, 1440, 0.2), 1e-9)
	jrt.Assert_assertFalse_boolean(f.Reader.IsSecondPresent())
	jrt.Assert_assertEquals_double_double_double(1420, f.Feed(1400, 1440, 0.3), 1e-9)
	jrt.Assert_assertTrue_boolean(f.Reader.IsSecondPresent())
	jrt.Assert_assertTrue_boolean(f.Reader.UsingBoth())
	// slow or apart: the first one
	jrt.Assert_assertEquals_double_double_double(100, f.Feed(100, 140, 0.1), 1e-9)
	jrt.Assert_assertEquals_double_double_double(1400, f.Feed(1400, 900, 0.1), 1e-9)
	jrt.Assert_assertFalse_boolean(f.Reader.UsingBoth())
}

func (f *FlywheelSpeedReaderTest) FirstDiesMidRun() {
	f.Feed(1400, 1440, 0.6)
	jrt.Assert_assertEquals_double_double_double(1440, f.Feed(0, 1440, FlywheelSpeedReaderTest_DT), 1e-9)
	jrt.Assert_assertFalse_boolean(f.Reader.IsFirstDead())
	jrt.Assert_assertEquals_double_double_double(1440, f.Feed(0, 1440, 0.15), 1e-9)
	jrt.Assert_assertTrue_boolean(f.Reader.IsFirstDead())
	jrt.Assert_assertFalse_boolean(f.Reader.IsSecondDead())
	// stays on the live one below 300 too
	jrt.Assert_assertEquals_double_double_double(200, f.Feed(0, 200, 0.3), 1e-9)
	jrt.Assert_assertTrue_boolean(f.Reader.IsFirstDead())
}

// a loose cable loses counts, it never adds any: half a window on encoder 1 used to give full power
func (f *FlywheelSpeedReaderTest) ALowReadingNeverWins() {
	f.Feed(1500, 1480, 0.6)
	jrt.Assert_assertEquals_double_double_double(1480, f.Feed(720, 1480, FlywheelSpeedReaderTest_DT), 1e-9)
	jrt.Assert_assertEquals_double_double_double(1500, f.Feed(1500, 740, FlywheelSpeedReaderTest_DT), 1e-9)
	jrt.Assert_assertEquals_double_double_double(1490, f.Feed(1500, 1480, FlywheelSpeedReaderTest_DT), 1e-9)
}

func (f *FlywheelSpeedReaderTest) SecondDies() {
	f.Feed(1400, 1440, 0.6)
	jrt.Assert_assertEquals_double_double_double(1400, f.Feed(1400, 0, FlywheelSpeedReaderTest_DT), 1e-9)
	jrt.Assert_assertEquals_double_double_double(1400, f.Feed(1400, 0, 0.15), 1e-9)
	jrt.Assert_assertTrue_boolean(f.Reader.IsSecondDead())
	jrt.Assert_assertFalse_boolean(f.Reader.IsFirstDead())
	jrt.Assert_assertFalse_boolean(f.Reader.UsingBoth())
}

func (f *FlywheelSpeedReaderTest) ComesBack() {
	f.Feed(1400, 1440, 0.6)
	f.Feed(0, 1440, 0.3)
	jrt.Assert_assertEquals_double_double_double(1440, f.Feed(1400, 1440, 0.2), 1e-9)
	jrt.Assert_assertTrue_boolean(f.Reader.IsFirstDead())
	jrt.Assert_assertEquals_double_double_double(1420, f.Feed(1400, 1440, 0.2), 1e-9)
	jrt.Assert_assertFalse_boolean(f.Reader.IsFirstDead())
	jrt.Assert_assertTrue_boolean(f.Reader.UsingBoth())
}

// shooter's cable out before START: they never got to agree
func (f *FlywheelSpeedReaderTest) FirstSilentFromTheStart() {
	jrt.Assert_assertEquals_double_double_double(0, f.Feed(0, 200, 0.5), 1e-9)
	jrt.Assert_assertEquals_double_double_double(1440, f.Feed(0, 1440, 0.15), 1e-9)
	jrt.Assert_assertTrue_boolean(f.Reader.IsFirstDead())
	jrt.Assert_assertFalse_boolean(f.Reader.IsSecondDead())
	jrt.Assert_assertEquals_Object_Object("FLYWHEEL: shooter encoder not reading, check its cable", f.Reader.DriverLine())
	jrt.Assert_assertEquals_double_double_double(200, f.Feed(0, 200, 0.3), 1e-9)
	jrt.Assert_assertEquals_double_double_double(1420, f.Feed(1400, 1440, 0.6), 1e-9)
	jrt.Assert_assertFalse_boolean(f.Reader.IsFirstDead())
	jrt.Assert_assertEquals_Object_Object("", f.Reader.DriverLine())
}

func (f *FlywheelSpeedReaderTest) SecondSilentFromTheStart() {
	jrt.Assert_assertEquals_double_double_double(1400, f.Feed(1400, 0, 0.6), 1e-9)
	jrt.Assert_assertEquals_Object_Object("", f.Reader.DriverLine())
	jrt.Assert_assertEquals_double_double_double(1400, f.Feed(1400, 0, 0.6), 1e-9)
	jrt.Assert_assertEquals_Object_Object("FLYWHEEL: shooter2 encoder not reading, check its cable", f.Reader.DriverLine())
	jrt.Assert_assertEquals_double_double_double(1420, f.Feed(1400, 1440, 0.6), 1e-9)
	jrt.Assert_assertEquals_Object_Object("", f.Reader.DriverLine())
}

func (f *FlywheelSpeedReaderTest) FirstSilentAndSecondBackwardStaysOnTheFirst() {
	jrt.Assert_assertEquals_double_double_double(0, f.Feed(0, -1440, 3), 1e-9)
	jrt.Assert_assertFalse_boolean(f.Reader.IsFirstDead())
	jrt.Assert_assertFalse_boolean(f.Reader.IsSecondPresent())
	jrt.Assert_assertEquals_Object_Object("FLYWHEEL: shooter and shooter2 encoders read different speeds, check both cables and directions", f.Reader.DriverLine())
}

func (f *FlywheelSpeedReaderTest) WrongSignSecondIsNeverUsed() {
	jrt.Assert_assertEquals_double_double_double(1400, f.Feed(1400, -1400, 3), 1e-9)
	jrt.Assert_assertFalse_boolean(f.Reader.IsSecondPresent())
	jrt.Assert_assertEquals_double_double_double(0, f.Feed(0, -1400, 1), 1e-9)
}

func (f *FlywheelSpeedReaderTest) NeverNanWithOneFiniteInput() {
	jrt.Assert_assertEquals_double_double_double(1400, f.Feed(jrt.Double_NaN, 1400, FlywheelSpeedReaderTest_DT), 1e-9)
	jrt.Assert_assertEquals_double_double_double(1400, f.Feed(1400, jrt.Double_NaN, FlywheelSpeedReaderTest_DT), 1e-9)
	f.Reader.Reset()
	jrt.Assert_assertFalse_boolean(f.Reader.IsSecondPresent())
	jrt.Assert_assertEquals_double_double_double(1400, f.Feed(1400, 1440, FlywheelSpeedReaderTest_DT), 1e-9)
}

func (f *FlywheelSpeedReaderTest) OverspeedCutsThePower() {
	first, second := NewFlywheelSpeedReaderTest_Motor(), NewFlywheelSpeedReaderTest_Motor()
	clock := simcode.NewSimClock()
	defer clock.Close()
	map_ := robot.NewHardwareMap()
	map_.SimVoltageSensor = func() float64 { return 12.5 }
	code := robot.NewFlywheel(first, second)
	code.SetVelocityPIDVSCoefficients(FlywheelBursts_copyCoefficients())
	code.InitVoltageSensor(map_)
	max_ := robot.FlywheelConstants_FLYWHEEL_MAX_SPEED
	code.SetVelocity(max_, true)

	f.Step(clock, code, first, second, max_-200)
	jrt.Assert_assertEquals_double_double_double(max_-200, code.GetRawVelocity(), 1)
	jrt.Assert_assertTrue_boolean(first.Power > 0)
	jrt.Assert_assertEquals_double_double_double(first.Power, second.Power, 0)

	f.Step(clock, code, first, second, max_+200)
	jrt.Assert_assertTrue_boolean(code.IsOverspeed())
	jrt.Assert_assertEquals_double_double_double(0, first.Power, 0)
	jrt.Assert_assertEquals_double_double_double(0, second.Power, 0)

	f.Step(clock, code, first, second, max_*0.96)
	jrt.Assert_assertTrue_boolean(code.IsOverspeed())
	jrt.Assert_assertEquals_double_double_double(0, first.Power, 0)

	f.Step(clock, code, first, second, max_*0.9)
	jrt.Assert_assertFalse_boolean(code.IsOverspeed())
	jrt.Assert_assertTrue_boolean(first.Power > 0)

	code.RunMotor(robot.Flywheel_RunningMotor_DISABLE)
	code.SetPower(0.5)
	jrt.Assert_assertEquals_double_double_double(0.5, second.Power, 0)
	f.Step(clock, code, first, second, max_+200)
	jrt.Assert_assertEquals_double_double_double(0, first.Power, 0)
	jrt.Assert_assertEquals_double_double_double(0, second.Power, 0)
	code.SetPower(0.5)
	code.SetPowers(0.5, 0.5)
	jrt.Assert_assertEquals_double_double_double(0, first.Power, 0)
	jrt.Assert_assertEquals_double_double_double(0, second.Power, 0)
}

func (f *FlywheelSpeedReaderTest) ActuatorNeedsTwoMotors() {
	motor := NewFlywheelSpeedReaderTest_Motor()
	FlywheelSpeedReaderTest_refused(nil, motor)
	FlywheelSpeedReaderTest_refused(motor, nil)
	FlywheelSpeedReaderTest_refused(motor, motor)
	other := NewFlywheelSpeedReaderTest_Motor()
	robot.NewFlywheelActuator(motor, other).SetPowers(0.1, 0.2)
	jrt.Assert_assertEquals_Object_Object(robot.FlywheelConstants_FLYWHEEL_MOTOR_2_DIRECTION, other.Direction)
	jrt.Assert_assertEquals_double_double_double(0.1, motor.Power, 0)
	jrt.Assert_assertEquals_double_double_double(0.2, other.Power, 0)
}

func FlywheelSpeedReaderTest_refused(first, second robot.DcMotorEx) {
	if e := jrt.Try(func() {
		robot.NewFlywheelActuator(first, second)
		jrt.Assert_fail()
	}); e != nil {
		if !e.Is(jrt.IllegalArgumentException_class) {
			panic(e)
		}
		jrt.Assert_assertTrue_boolean(jrt.String_contains(e.GetMessage(), "shooter2"))
	}
}

func (f *FlywheelSpeedReaderTest) Step(clock *simcode.SimClock, code *robot.Flywheel, first, second *FlywheelSpeedReaderTest_Motor, wheelSpeed float64) {
	f.T += FlywheelSpeedReaderTest_DT
	clock.Set(f.T)
	first.Velocity = wheelSpeed * robot.FlywheelConstants_FLYWHEEL_MOTOR_TO_WHEEL
	second.Velocity = float64(robot.FlywheelActuator_secondEncoderSign()) * first.Velocity
	code.Update()
}

type FlywheelSpeedReaderTest_Motor struct {
	Velocity, Power float64
	Direction       *robot.DcMotorSimple_Direction
	Mode            *robot.DcMotor_RunMode
}

func NewFlywheelSpeedReaderTest_Motor() *FlywheelSpeedReaderTest_Motor {
	return &FlywheelSpeedReaderTest_Motor{Direction: robot.DcMotorSimple_Direction_FORWARD, Mode: robot.DcMotor_RunMode_RUN_WITHOUT_ENCODER}
}

func (m *FlywheelSpeedReaderTest_Motor) GetVelocity() float64 {
	return m.Velocity
}

func (m *FlywheelSpeedReaderTest_Motor) GetCurrentPosition() int32 {
	return 0
}

func (m *FlywheelSpeedReaderTest_Motor) SetPower(power float64) {
	m.Power = power
}

func (m *FlywheelSpeedReaderTest_Motor) GetPower() float64 {
	return m.Power
}

func (m *FlywheelSpeedReaderTest_Motor) SetDirection(direction *robot.DcMotorSimple_Direction) {
	m.Direction = direction
}

func (m *FlywheelSpeedReaderTest_Motor) GetDirection() *robot.DcMotorSimple_Direction {
	return m.Direction
}

func (m *FlywheelSpeedReaderTest_Motor) SetMode(mode *robot.DcMotor_RunMode) {
	m.Mode = mode
}

func (m *FlywheelSpeedReaderTest_Motor) GetMode() *robot.DcMotor_RunMode {
	return m.Mode
}

func (m *FlywheelSpeedReaderTest_Motor) SetZeroPowerBehavior(zeroPowerBehavior *robot.DcMotor_ZeroPowerBehavior) {
}

func runFlywheelSpeedReaderTest(t *testing.T, name string, test func(*FlywheelSpeedReaderTest)) {
	t.Helper()
	jrt.RunTest(t, "FlywheelSpeedReaderTest."+name, func(r *jrt.TestRun) {
		c := NewFlywheelSpeedReaderTest()
		r.Test(func() { test(c) })
	})
}

func TestFlywheelSpeedReaderTest_firstDiesMidRun(t *testing.T) {
	runFlywheelSpeedReaderTest(t, "firstDiesMidRun", (*FlywheelSpeedReaderTest).FirstDiesMidRun)
}

func TestFlywheelSpeedReaderTest_comesBack(t *testing.T) {
	runFlywheelSpeedReaderTest(t, "comesBack", (*FlywheelSpeedReaderTest).ComesBack)
}

func TestFlywheelSpeedReaderTest_aLowReadingNeverWins(t *testing.T) {
	runFlywheelSpeedReaderTest(t, "aLowReadingNeverWins", (*FlywheelSpeedReaderTest).ALowReadingNeverWins)
}

func TestFlywheelSpeedReaderTest_firstSilentAndSecondBackwardStaysOnTheFirst(t *testing.T) {
	runFlywheelSpeedReaderTest(t, "firstSilentAndSecondBackwardStaysOnTheFirst", (*FlywheelSpeedReaderTest).FirstSilentAndSecondBackwardStaysOnTheFirst)
}

func TestFlywheelSpeedReaderTest_bothGoodAverage(t *testing.T) {
	runFlywheelSpeedReaderTest(t, "bothGoodAverage", (*FlywheelSpeedReaderTest).BothGoodAverage)
}

func TestFlywheelSpeedReaderTest_firstSilentFromTheStart(t *testing.T) {
	runFlywheelSpeedReaderTest(t, "firstSilentFromTheStart", (*FlywheelSpeedReaderTest).FirstSilentFromTheStart)
}

func TestFlywheelSpeedReaderTest_actuatorNeedsTwoMotors(t *testing.T) {
	runFlywheelSpeedReaderTest(t, "actuatorNeedsTwoMotors", (*FlywheelSpeedReaderTest).ActuatorNeedsTwoMotors)
}

func TestFlywheelSpeedReaderTest_neverNanWithOneFiniteInput(t *testing.T) {
	runFlywheelSpeedReaderTest(t, "neverNanWithOneFiniteInput", (*FlywheelSpeedReaderTest).NeverNanWithOneFiniteInput)
}

func TestFlywheelSpeedReaderTest_wrongSignSecondIsNeverUsed(t *testing.T) {
	runFlywheelSpeedReaderTest(t, "wrongSignSecondIsNeverUsed", (*FlywheelSpeedReaderTest).WrongSignSecondIsNeverUsed)
}

func TestFlywheelSpeedReaderTest_secondDies(t *testing.T) {
	runFlywheelSpeedReaderTest(t, "secondDies", (*FlywheelSpeedReaderTest).SecondDies)
}

func TestFlywheelSpeedReaderTest_secondSilentFromTheStart(t *testing.T) {
	runFlywheelSpeedReaderTest(t, "secondSilentFromTheStart", (*FlywheelSpeedReaderTest).SecondSilentFromTheStart)
}

func TestFlywheelSpeedReaderTest_overspeedCutsThePower(t *testing.T) {
	runFlywheelSpeedReaderTest(t, "overspeedCutsThePower", (*FlywheelSpeedReaderTest).OverspeedCutsThePower)
}

func TestFlywheelSpeedReaderTest_secondNeverPlugged(t *testing.T) {
	runFlywheelSpeedReaderTest(t, "secondNeverPlugged", (*FlywheelSpeedReaderTest).SecondNeverPlugged)
}
