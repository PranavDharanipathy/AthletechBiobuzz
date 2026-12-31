package simtest

import (
	"math"
	"strings"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// the Turret Autotuner's CALIBRATE with a person who jogs (DPAD) until the turret really points left / right / back and presses A
type TurretCalibrationTest struct{}

func NewTurretCalibrationTest() *TurretCalibrationTest { return &TurretCalibrationTest{} }

const TurretCalibrationTest_H float64 = 0.001

type TurretCalibrationTest_Run struct {
	Engine       *robot.TurretAutotuneEngine
	WorstDegrees float64
	Seconds      float64
}

func NewTurretCalibrationTest_Run() *TurretCalibrationTest_Run { return &TurretCalibrationTest_Run{} }

// trueTpd: the encoder's real ticks per turret degree (the code assumes TurretAutotuneTest.tpd()); aim: +1 = more ticks is
// counterclockwise (seen from above); encoderSign: the encoder counts against the servos when -1
func TurretCalibrationTest_run_double_double_double_double(trueTpd, aim, encoderSign, limit float64) *TurretCalibrationTest_Run {
	return TurretCalibrationTest_run_double_double_double_double_double(trueTpd, aim, encoderSign, limit, robot.ShooterConstants_TURRET_HOME_HEADING_DEGREES)
}

// physicalHome: where the turret really points at INIT (the code's TURRET_HOME_HEADING_DEGREES may differ)
func TurretCalibrationTest_run_double_double_double_double_double(trueTpd, aim, encoderSign, limit, physicalHome float64) *TurretCalibrationTest_Run {
	codeTpd := TurretAutotuneTest_tpd()
	ratio := trueTpd / codeTpd
	turret := sim.NewCrServoTurret(TurretPlants_params_double_double(1, 1), 5)
	turret.EncoderSign = encoderSign
	e := robot.NewTurretAutotuneEngine(codeTpd, TurretAutotuneTest_BAD, 8000, 1.0, 1.2)
	e.Calibrate_ = true
	r := NewTurretCalibrationTest_Run()
	r.Engine = e
	// left / right side of the robot (+90 / -90 from its front) seen from home, then home
	home := physicalHome
	goals := []float64{jrt.Math_IEEEremainder(90-home, 360), jrt.Math_IEEEremainder(-90-home, 360), jrt.Math_IEEEremainder(-home, 360)}
	t, next, onGoalSince, lookAgain := 0.0, 0.0, jrt.Double_NaN, 0.0
	var mark int
	for t < limit && !e.IsDone() && !e.IsFaulted() && !e.IsCalibrationStop() {
		// counterclockwise turret degrees from home, what the person sees
		physical := aim * turret.Position() / codeTpd
		r.WorstDegrees = fmax(r.WorstDegrees, math.Abs(physical))
		if t >= next {
			next += 0.03
			var jog int32
			press := false
			if "CALIBRATE" == e.GetStage() {
				// the mark it asks for (it may ask for all three again)
				if _, ask, ok := strings.Cut(e.GetStatus(), "CALIBRATE "); ok {
					mark = int(ask[0] - '1')
				}
				// hold the pad while far, single taps (one loop, then watch it settle) when close, A once it's lined up
				err := goals[mark] - physical
				if math.Abs(err) > 6 {
					jog = jrt.D2I(jrt.Math_signum(err * aim))
					onGoalSince = jrt.Double_NaN
				} else if math.Abs(err) > 0.8 {
					onGoalSince = jrt.Double_NaN
					if t >= lookAgain {
						jog = jrt.D2I(jrt.Math_signum(err * aim))
						lookAgain = t + 0.45
					}
				} else if onGoalSince != onGoalSince {
					onGoalSince = t
				} else if t-onGoalSince > 0.3 {
					press = true
					onGoalSince = jrt.Double_NaN
				}
			}
			e.Input(jog, press)
			e.Update(t, float64(jrt.Math_round(turret.EncoderPosition()*ratio)))
			var v float64
			if !(t < TurretPlants_SERVO_WAKE) {
				v = e.GetVolts()
			}
			turret.Command(turretSent(t), v, v)
		}
		turret.Step(t, TurretCalibrationTest_H)
		t += TurretCalibrationTest_H
	}
	r.Seconds = t
	jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "CALIBRATE true %.2f ticks/deg, aim %+.0f, encoder %+.0f: %s after %.0f s, worst %.0f deg%n", trueTpd, aim, encoderSign, e.GetStage(), t, r.WorstDegrees)
	for h := range e.GetHistory().All() {
		jrt.System_out.Println_String("    " + jrt.Str(h))
	}
	return r
}

func (tct *TurretCalibrationTest) A1000CprEncoderIsMeasuredAndStopsBeforeBigMoves() {
	trueTpd := 1000.0 * 4 / 360
	r := TurretCalibrationTest_run_double_double_double_double(trueTpd, 1, 1, 600)
	jrt.Assert_assertTrue_String_boolean(r.Engine.GetStatus(), r.Engine.IsCalibrationStop())
	jrt.Assert_assertEquals_double_double_double(trueTpd, r.Engine.GetResults().Get("calibrated_ticks_per_degree").Unbox(), 0.02*trueTpd)
	jrt.Assert_assertTrue_String_boolean("it must not swing past the marks with a wrong scale: "+jrt.Str_double(r.WorstDegrees), r.WorstDegrees < 110)
}

// 2028-06-12 03:59: 43.48 vs the code's 44.44 (2.2%) stopped the run for a rebuild. Marks by eye are that far off (43.48, 44.67, 44.80, 44.88 for teeth and
// an encoder that make exactly 44.444), so a few percent keep tuning, on the gears' number. Off by more than any marks: another encoder or gear, marked twice, then a rebuild
func (tct *TurretCalibrationTest) MarksAFewPercentOffKeepTuningOnTheGears() {
	trueTpd := 0.97 * TurretAutotuneTest_tpd()
	r := TurretCalibrationTest_run_double_double_double_double(trueTpd, 1, 1, 60)
	for h := range r.Engine.GetHistory().All() {
		jrt.System_out.Println_String("  " + jrt.Str(h))
	}
	jrt.Assert_assertTrue_String_boolean("must not stop for a rebuild: "+jrt.Str(r.Engine.GetStatus()), !r.Engine.IsCalibrationStop() && !r.Engine.IsFaulted())
	jrt.Assert_assertEquals_double_double_double(trueTpd, r.Engine.GetResults().Get("calibrated_ticks_per_degree").Unbox(), 0.02*trueTpd)
	jrt.Assert_assertEquals_double_double_double(4000*4/360.0, r.Engine.GetTicksPerDegree(), 1e-9)

	trueTpd = 0.85 * TurretAutotuneTest_tpd()
	r = TurretCalibrationTest_run_double_double_double_double(trueTpd, 1, 1, 300)
	jrt.Assert_assertTrue_String_boolean("another gear must stop for a rebuild: "+jrt.Str(r.Engine.GetStatus()), r.Engine.IsCalibrationStop() && r.Engine.GetResults().ContainsKey("calibration_marked_twice"))
	jrt.Assert_assertEquals_double_double_double(trueTpd, r.Engine.GetResults().Get("calibrated_ticks_per_degree").Unbox(), 0.02*trueTpd)
}

func (tct *TurretCalibrationTest) AReversedEncoderIsFixedNotFaulted() {
	r := TurretCalibrationTest_run_double_double_double_double(TurretAutotuneTest_tpd(), 1, -1, 600)
	jrt.Assert_assertTrue_String_boolean(r.Engine.GetStatus(), r.Engine.IsCalibrationStop())
	jrt.Assert_assertEquals_double_double_double(-1, r.Engine.GetResults().Get("calibrated_encoder_sign").Unbox(), 0)
	jrt.Assert_assertEquals_double_double_double(TurretAutotuneTest_tpd(), r.Engine.GetResults().Get("calibrated_ticks_per_degree").Unbox(), 0.02*TurretAutotuneTest_tpd())
}

func (tct *TurretCalibrationTest) AReversedAimIsFound() {
	r := TurretCalibrationTest_run_double_double_double_double(TurretAutotuneTest_tpd(), -1, 1, 600)
	jrt.Assert_assertTrue_String_boolean(r.Engine.GetStatus(), r.Engine.IsCalibrationStop())
	jrt.Assert_assertEquals_double_double_double(-1, r.Engine.GetResults().Get("calibrated_aim_direction").Unbox(), 0)
}

// 2028-06-10: marks taken on a forward turret were read as home-back, flipping the aim; the turret turned with the robot
func (tct *TurretCalibrationTest) DirectionComesFromTheMarksNotTheCodesHome() {
	saved := robot.ShooterConstants_TURRET_HOME_HEADING_DEGREES
	defer func() { robot.ShooterConstants_TURRET_HOME_HEADING_DEGREES = saved }()
	robot.ShooterConstants_TURRET_HOME_HEADING_DEGREES = 180
	for _, aim := range []float64{1, -1} {
		r := TurretCalibrationTest_run_double_double_double_double_double(TurretAutotuneTest_tpd(), aim, 1, 600, 0)
		jrt.Assert_assertEquals_String_double_double_double("aim from the marks", aim, r.Engine.GetResults().Get("calibrated_aim_direction").Unbox(), 0)
		jrt.Assert_assertEquals_String_double_double_double("INIT heading measured", 0, r.Engine.GetResults().Get("calibrated_home_heading").Unbox(), 3)
		jrt.Assert_assertTrue_String_boolean("a turret not at the code's home must stop: "+jrt.Str(r.Engine.GetStatus()), r.Engine.IsCalibrationStop() && jrt.String_startsWith_String(r.Engine.GetStatus(), "STOP"))
	}
}

func (tct *TurretCalibrationTest) RightCodeCalibratesThenTunesToTheEnd() {
	r := TurretCalibrationTest_run_double_double_double_double(TurretAutotuneTest_tpd(), 1, 1, 3000)
	jrt.Assert_assertTrue_String_boolean(r.Engine.GetStatus(), r.Engine.IsDone())
	jrt.Assert_assertEquals_double_double_double(TurretAutotuneTest_tpd(), r.Engine.GetResults().Get("calibrated_ticks_per_degree").Unbox(), 0.02*TurretAutotuneTest_tpd())
	jrt.Assert_assertEquals_double_double_double(0, r.Engine.GetResults().Get("home_mark_degrees").Unbox(), 1)
	jrt.Assert_assertTrue_String_boolean("dead time measured", r.Engine.GetResults().Get("delay_seconds").Unbox() > 0)
	jrt.Assert_assertTrue_boolean(r.Engine.GetResults().ContainsKey("kp_far"))
}

func runTurretCalibrationTest(t *testing.T, name string, test func(*TurretCalibrationTest)) {
	t.Helper()
	jrt.RunTest(t, "TurretCalibrationTest."+name, func(r *jrt.TestRun) {
		c := NewTurretCalibrationTest()
		r.Test(func() { test(c) })
	})
}

func TestTurretCalibrationTest_rightCodeCalibratesThenTunesToTheEnd(t *testing.T) {
	runTurretCalibrationTest(t, "rightCodeCalibratesThenTunesToTheEnd", (*TurretCalibrationTest).RightCodeCalibratesThenTunesToTheEnd)
}

func TestTurretCalibrationTest_marksAFewPercentOffKeepTuningOnTheGears(t *testing.T) {
	runTurretCalibrationTest(t, "marksAFewPercentOffKeepTuningOnTheGears", (*TurretCalibrationTest).MarksAFewPercentOffKeepTuningOnTheGears)
}

func TestTurretCalibrationTest_aReversedAimIsFound(t *testing.T) {
	runTurretCalibrationTest(t, "aReversedAimIsFound", (*TurretCalibrationTest).AReversedAimIsFound)
}

func TestTurretCalibrationTest_a1000CprEncoderIsMeasuredAndStopsBeforeBigMoves(t *testing.T) {
	runTurretCalibrationTest(t, "a1000CprEncoderIsMeasuredAndStopsBeforeBigMoves", (*TurretCalibrationTest).A1000CprEncoderIsMeasuredAndStopsBeforeBigMoves)
}

func TestTurretCalibrationTest_directionComesFromTheMarksNotTheCodesHome(t *testing.T) {
	runTurretCalibrationTest(t, "directionComesFromTheMarksNotTheCodesHome", (*TurretCalibrationTest).DirectionComesFromTheMarksNotTheCodesHome)
}

func TestTurretCalibrationTest_aReversedEncoderIsFixedNotFaulted(t *testing.T) {
	runTurretCalibrationTest(t, "aReversedEncoderIsFixedNotFaulted", (*TurretCalibrationTest).AReversedEncoderIsFixedNotFaulted)
}
