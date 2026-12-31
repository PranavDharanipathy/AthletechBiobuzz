package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// the turret autotuner against sim turrets it doesn't know, from bad gains and a wrong model guess
type TurretAutotuneTest struct{}

func NewTurretAutotuneTest() *TurretAutotuneTest { return &TurretAutotuneTest{} }

const TurretAutotuneTest_H float64 = 0.001

func TurretAutotuneTest_tpd() float64 {
	return robot.ShooterConstants_TURRET_TICKS_PER_DEGREE
}

func TurretAutotuneTest_run(turret *sim.CrServoTurret, start []float64, seed int64) *robot.TurretAutotuneEngine {
	engine := robot.NewTurretAutotuneEngine(TurretAutotuneTest_tpd(), start, 8000, 1.0, 1.2)
	loops := jrt.NewRandom(seed)
	t, next := 0.0, 0.0
	for t < 3000 && !engine.IsDone() && !engine.IsFaulted() {
		if t >= next {
			engine.Update(t, turret.EncoderPosition())
			var v float64
			if !(t < TurretPlants_SERVO_WAKE) {
				v = engine.GetVolts()
			}
			turret.Command(turretSent(t), v, v)
			next += fmax(0.012, 0.0255+0.0069*loops.NextGaussian())
		}
		turret.Step(t, TurretAutotuneTest_H)
		t += TurretAutotuneTest_H
	}
	jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "TURRET autotune: %s after %.0f s%n", engine.GetStatus(), t)
	for h := range engine.GetHistory().All() {
		jrt.System_out.Println_String("    " + jrt.Str(h))
	}
	return engine
}

func TurretAutotuneTest_turret(gain, kinetic, breakaway, dead, startDelay float64, seed int64) *sim.CrServoTurret {
	p := sim.NewCrServoTurret_Params_double_double_double_double_double_double_double_double(gain, 0.046, dead, kinetic, breakaway, 0.44*TurretAutotuneTest_tpd(), 26233, 118456)
	p.StartDelay = startDelay
	p.CoastDecel = 71702
	p.NeutralDecel = 71702
	return sim.NewCrServoTurret(p, seed)
}

var TurretAutotuneTest_BAD = []float64{1.5, 1.5, 0, 0, 0, 0, 0, 0, 200, 0.05}

func (tat *TurretAutotuneTest) MeasuresTheTurretAndImproves() {
	plants := [][]float64{{11374.8, 2.02, 2.33, 0.036, 0.083}, {9566, 1.83, 1.93, 0.066, 0.11}}
	for k := range plants {
		q := plants[k]
		e := TurretAutotuneTest_run(TurretAutotuneTest_turret(q[0], q[1], q[2], q[3], q[4], int64(7+k)), TurretAutotuneTest_BAD, int64(3+k))
		jrt.Assert_assertTrue_String_boolean("finished: "+jrt.Str(e.GetStatus()), e.IsDone())
		jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "TURRET autotune plant %d: gain %.0f (true %.0f), friction %.2f / %.2f V (true %.2f / %.2f)%n", int32(k), e.GetGain(), q[0], e.GetKinetic(), e.GetBreakaway(), q[1], q[2])
		jrt.Assert_assertTrue_String_boolean("gain within 20%", math.Abs(e.GetGain()/q[0]-1) < 0.2)
		jrt.Assert_assertTrue_String_boolean("kinetic within 0.3 V", math.Abs(e.GetKinetic()-q[1]) < 0.3)
		jrt.Assert_assertTrue_String_boolean("breakaway within 0.3 V", math.Abs(e.GetBreakaway()-q[2]) < 0.3)
		jrt.Assert_assertTrue_String_boolean("better than it started", e.GetResults().Get("score_after").Unbox() < 0.8*e.GetResults().Get("score_before").Unbox())
		jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "TURRET match course plant %d: %.3f -> %.3f%n", int32(k), e.GetResults().Get("match_score_before"), e.GetResults().Get("match_score_after"))
		jrt.Assert_assertTrue_String_boolean("match course no worse", e.GetResults().Get("match_score_after").Unbox() <= e.GetResults().Get("match_score_before").Unbox())
	}
}

func (tat *TurretAutotuneTest) FromTheCurrentGains() {
	now := []float64{robot.TurretConstants_TURRET_KP_FAR, robot.TurretConstants_TURRET_KP_CLOSE, robot.TurretConstants_TURRET_KI_FAR, robot.TurretConstants_TURRET_KI_CLOSE, robot.TurretConstants_TURRET_KD_FAR, robot.TurretConstants_TURRET_KD_CLOSE, robot.TurretConstants_TURRET_K_HOLD_VOLTS, robot.TurretConstants_TURRET_FRICTION_DEADBAND_DEGREES, robot.TurretConstants_TURRET_MAX_I, robot.TurretConstants_TURRET_STRIBECK_DEGREES_PER_SECOND}
	e := TurretAutotuneTest_run(TurretAutotuneTest_turret(11374.8, 2.02, 2.33, 0.036, 0.083, 9), now, 9)
	jrt.Assert_assertTrue_String_boolean("finished: "+jrt.Str(e.GetStatus()), e.IsDone())
	jrt.Assert_assertTrue_String_boolean("no worse than it started", e.GetResults().Get("score_after").Unbox() <= e.GetResults().Get("score_before").Unbox())
}

func (tat *TurretAutotuneTest) CatchesADeadEncoder() {
	t := TurretAutotuneTest_turret(11374.8, 2.02, 2.33, 0.036, 0.083, 1)
	t.EncoderSign = 0
	e := TurretAutotuneTest_run(t, TurretAutotuneTest_BAD, 1)
	jrt.Assert_assertTrue_String_boolean("faulted", e.IsFaulted())
	jrt.Assert_assertTrue_String_boolean("turret stopped near home", math.Abs(t.Position())/TurretAutotuneTest_tpd() < 120)
}

// the robot as measured, servos asleep for the first 1.1 s: a plugged-in encoder must pass
func (tat *TurretAutotuneTest) PluggedInEncoderPasses() {
	for seed := int64(1); seed <= 4; seed++ {
		for _, sticky := range []float64{1, 1.15} {
			e := TurretAutotuneTest_run(sim.NewCrServoTurret(TurretPlants_params_double_double_double(1, 1, sticky), seed), TurretAutotuneTest_BAD, seed)
			encoderFault := e.IsFaulted() && jrt.String_contains(e.GetStatus(), "encoder")
			jrt.Assert_assertTrue_String_boolean("seed "+jrt.Str_long(seed)+" sticky "+jrt.Str_double(sticky)+": "+jrt.Str(e.GetStatus()), !encoderFault)
			jrt.Assert_assertTrue_String_boolean("both kicks passed", len(jrt.String_split_String_int(jrt.ToString(e.GetHistory()), "encoder ok", -1))-1 == 2)
		}
	}
}

// B during the match course keeps the step-move result
func (tat *TurretAutotuneTest) KeepsWhatsTunedWhenStoppedOnTheCourse() {
	turret := sim.NewCrServoTurret(TurretPlants_params_double_double(1, 1), 3)
	engine := robot.NewTurretAutotuneEngine(TurretAutotuneTest_tpd(), TurretAutotuneTest_BAD, 8000, 1.0, 1.2)
	t, next := 0.0, 0.0
	kept := false
	for t < 3000 && !engine.IsDone() && !engine.IsFaulted() {
		if t >= next {
			engine.Update(t, turret.EncoderPosition())
			if !kept && "MATCH" == engine.GetStage() {
				kept = engine.KeepEarly()
			}
			var v float64
			if !(t < TurretPlants_SERVO_WAKE) {
				v = engine.GetVolts()
			}
			turret.Command(turretSent(t), v, v)
			next += 0.025
		}
		turret.Step(t, TurretAutotuneTest_H)
		t += TurretAutotuneTest_H
	}
	jrt.Assert_assertTrue_String_boolean("kept", kept && engine.IsDone())
	jrt.Assert_assertTrue_String_boolean("has the gains", engine.GetResults().ContainsKey("kp_far") && engine.GetResults().ContainsKey("pulse_zone_degrees"))
}

func runTurretAutotuneTest(t *testing.T, name string, test func(*TurretAutotuneTest)) {
	t.Helper()
	jrt.RunTest(t, "TurretAutotuneTest."+name, func(r *jrt.TestRun) {
		c := NewTurretAutotuneTest()
		r.Test(func() { test(c) })
	})
}

func TestTurretAutotuneTest_pluggedInEncoderPasses(t *testing.T) {
	runTurretAutotuneTest(t, "pluggedInEncoderPasses", (*TurretAutotuneTest).PluggedInEncoderPasses)
}

func TestTurretAutotuneTest_measuresTheTurretAndImproves(t *testing.T) {
	runTurretAutotuneTest(t, "measuresTheTurretAndImproves", (*TurretAutotuneTest).MeasuresTheTurretAndImproves)
}

func TestTurretAutotuneTest_keepsWhatsTunedWhenStoppedOnTheCourse(t *testing.T) {
	runTurretAutotuneTest(t, "keepsWhatsTunedWhenStoppedOnTheCourse", (*TurretAutotuneTest).KeepsWhatsTunedWhenStoppedOnTheCourse)
}

func TestTurretAutotuneTest_catchesADeadEncoder(t *testing.T) {
	runTurretAutotuneTest(t, "catchesADeadEncoder", (*TurretAutotuneTest).CatchesADeadEncoder)
}

func TestTurretAutotuneTest_fromTheCurrentGains(t *testing.T) {
	runTurretAutotuneTest(t, "fromTheCurrentGains", (*TurretAutotuneTest).FromTheCurrentGains)
}
