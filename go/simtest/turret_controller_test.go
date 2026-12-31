package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

type TurretControllerTest struct{}

func NewTurretControllerTest() *TurretControllerTest { return &TurretControllerTest{} }

const (
	TurretControllerTest_H    float64 = 0.0005
	TurretControllerTest_LOOP float64 = 0.025
)

func TurretControllerTest_tpd() float64 {
	return robot.ShooterConstants_TURRET_TICKS_PER_DEGREE
}

func TurretControllerTest_plant(seed int64) *sim.CrServoTurret {
	return TurretPlants_measured(seed)
}

// {settle s (within 1 deg for good), overshoot deg, final error deg}
func TurretControllerTest_step(degrees float64, seed int64) []float64 {
	turret := TurretControllerTest_plant(seed)
	c := robot.NewTurretController()
	c.ApplyConstants(TurretControllerTest_tpd())
	target, t, next, last, settled, overshoot := degrees*TurretControllerTest_tpd(), 0.0, 0.0, 0.0, jrt.Double_NaN, 0.0
	for t < 4 {
		if t >= next {
			volts := c.Update(t-last, target, 0, turret.EncoderPosition())
			last = t
			next += TurretControllerTest_LOOP
			turret.Command(turretSent(t), volts, volts)
		}
		turret.Step(t, TurretControllerTest_H)
		error_ := (target - turret.Position()) / TurretControllerTest_tpd()
		overshoot = fmax(overshoot, -jrt.Math_signum(degrees)*error_)
		if math.Abs(error_) > 1 {
			settled = jrt.Double_NaN
		} else if settled != settled {
			settled = t
		}
		t += TurretControllerTest_H
	}
	return []float64{settled, overshoot, (target - turret.Position()) / TurretControllerTest_tpd()}
}

// share of loops within 2 deg of a field direction while the robot spins at spin rad/s
func TurretControllerTest_spin(spin float64, cancel bool, seed int64) float64 {
	turret := TurretControllerTest_plant(seed)
	c := robot.NewTurretController()
	c.ApplyConstants(TurretControllerTest_tpd())
	t, next, last, aimed, n := 0.0, 0.0, 0.0, 0.0, 0.0
	for t < 6 {
		omega := spin * jrt.Math_sin(jrt.Math_PI*t/3)
		heading := spin * 3 / jrt.Math_PI * (1 - jrt.Math_cos(jrt.Math_PI*t/3))
		turret.SetRobotAcceleration(-jrt.Math_toDegrees(spin*jrt.Math_PI/3*jrt.Math_cos(jrt.Math_PI*t/3)) * TurretControllerTest_tpd())
		aim := -jrt.Math_toDegrees(heading) * TurretControllerTest_tpd()
		if t >= next {
			var v float64
			if cancel {
				v = -jrt.Math_toDegrees(omega) * TurretControllerTest_tpd()
			}
			volts := c.Update(t-last, aim, v, turret.EncoderPosition())
			last = t
			next += TurretControllerTest_LOOP
			turret.Command(turretSent(t), volts, volts)
			if t > 0.5 && math.Abs(aim-turret.Position()) < 2*TurretControllerTest_tpd() {
				aimed++
			}
			if t > 0.5 {
				n++
			}
		}
		turret.Step(t, TurretControllerTest_H)
		t += TurretControllerTest_H
	}
	return aimed / n
}

func (tct *TurretControllerTest) StepsAndSpin() {
	for _, deg := range []float64{10, 30, 90} {
		r := TurretControllerTest_step(deg, 1)
		jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "TURRET step %3.0f deg: settle %.2f s, overshoot %.1f deg, final %.2f deg%n", deg, r[0], r[1], r[2])
		jrt.Assert_assertTrue_String_boolean("reaches "+jrt.Str_double(deg), math.Abs(r[2]) < 2)
	}
	with := TurretControllerTest_spin(2, true, 2)
	without := TurretControllerTest_spin(2, false, 2)
	jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "TURRET spin 2 rad/s: on aim %.0f%% with spin cancel, %.0f%% without%n", 100*with, 100*without)
	jrt.Assert_assertTrue_String_boolean("spin cancel helps", with > without)
}

// encoder reads 0 while the turret really moves (unplugged/uncoupled): TurretBase's cutoff must stop it well short of a turn
// encoder unplugged from the start (cutoff waits TURRET_FROZEN_ENCODER_STARTUP_SECONDS) or mid-match after it counted (fast cutoff)
func TurretControllerTest_deadEncoder(deg, unplugAt float64) []float64 {
	turret := TurretControllerTest_plant(4)
	if unplugAt <= 0 {
		turret.EncoderSign = 0
	}
	c := robot.NewTurretController()
	c.ApplyConstants(TurretControllerTest_tpd())
	limits := NewTurretTuning_Limits()
	limits.Controller = c
	t := 0.0
	next := 0.0
	last := 0.0
	travel := 0.0
	from := 0.0
	var target float64
	if unplugAt > 0 {
		target = 20 * TurretControllerTest_tpd()
	} else {
		target = deg * TurretControllerTest_tpd()
	}
	cutAt := jrt.Double_NaN
	for t < unplugAt+4 {
		if unplugAt > 0 && t >= unplugAt && turret.EncoderSign != 0 {
			turret.EncoderSign = 0
			from = turret.Position()
			target = deg * TurretControllerTest_tpd()
		}
		if t >= next {
			position := turret.EncoderPosition()
			volts := limits.Apply(t, c.Update(t-last, target, 0, position), position)
			if limits.Frozen && cutAt != cutAt {
				cutAt = t
			}
			last = t
			next += TurretControllerTest_LOOP
			sent := either(t < TurretPlants_SERVO_WAKE, 0, volts)
			turret.Command(turretSent(t), sent, sent)
		}
		turret.Step(t, TurretControllerTest_H)
		if t >= unplugAt {
			travel = fmax(travel, math.Abs(turret.Position()-from)/TurretControllerTest_tpd())
		}
		t += TurretControllerTest_H
	}
	return []float64{float64(either[int32](limits.Frozen, 1, 0)), travel, cutAt - fmax(0, unplugAt)}
}

func (tct *TurretControllerTest) DeadEncoderIsCaught() {
	for _, deg := range []float64{5, 30, 117, -150} {
		start := TurretControllerTest_deadEncoder(deg, 0)
		mid := TurretControllerTest_deadEncoder(deg, 3)
		jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "TURRET dead encoder, target %.0f deg: unplugged from the start cut off after %.1f s (ran %.0f deg); mid-match cut off after %.1f s (ran %.0f deg)%n", deg, start[2], start[1], mid[2], mid[1])
		jrt.Assert_assertTrue_String_boolean("unplugged from the start caught", start[0] > 0 && start[2] < 3)
		jrt.Assert_assertTrue_String_boolean("unplugged from the start stopped inside the travel", start[1] < 180)
		jrt.Assert_assertTrue_String_boolean("unplugged mid-match caught", mid[0] > 0)
		jrt.Assert_assertTrue_String_boolean("mid-match stopped inside the travel", mid[1] < 180)
	}
}

func runTurretControllerTest(t *testing.T, name string, test func(*TurretControllerTest)) {
	t.Helper()
	jrt.RunTest(t, "TurretControllerTest."+name, func(r *jrt.TestRun) {
		c := NewTurretControllerTest()
		r.Test(func() { test(c) })
	})
}

func TestTurretControllerTest_deadEncoderIsCaught(t *testing.T) {
	runTurretControllerTest(t, "deadEncoderIsCaught", (*TurretControllerTest).DeadEncoderIsCaught)
}

func TestTurretControllerTest_stepsAndSpin(t *testing.T) {
	runTurretControllerTest(t, "stepsAndSpin", (*TurretControllerTest).StepsAndSpin)
}
