package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// 2028-06-11 autos: the preload swing to -154 deg landed 2-4 deg short and the pulse hold never got it in (pushes at breakaway + 0.17 V
// that didn't move it, jitter read as motion), so the shot waited out its 2.5 s. A stickier turret near the end must still get within
// the aim gate's 1 deg (as tuned: inside 2 s; 15-30% stickier: inside 4 s, it was never in 4 s before)
type TurretStuckShortTest struct{}

func NewTurretStuckShortTest() *TurretStuckShortTest { return &TurretStuckShortTest{} }

const TurretStuckShortTest_H float64 = 0.0005

func TurretStuckShortTest_secondsToOnTarget(frictionScale float64, seed int64) float64 {
	tpd := TurretControllerTest_tpd()
	turret := sim.NewCrServoTurret(TurretPlants_params_double_double_double(1, frictionScale, frictionScale), seed)
	c := robot.NewTurretController()
	c.ApplyConstants(tpd)
	target, t, next, last, insideSince := robot.ShooterConstants_TURRET_AIM_DIRECTION*(-154)*tpd, 0.0, 0.0, 0.0, jrt.Double_NaN
	for t < 4 {
		if t >= next {
			pos := turret.EncoderPosition()
			cmd := c.Update(t-last, target, 0, pos)
			last = t
			next += 0.03
			power := fmax(-1, fmin(1, cmd/robot.TurretConstants_TURRET_NOMINAL_VOLTS))
			turret.Command(turretSent(t), power*robot.TurretConstants_TURRET_NOMINAL_VOLTS, power*robot.TurretConstants_TURRET_NOMINAL_VOLTS)
			if math.Abs(target-pos)/tpd <= robot.TurretConstants_TURRET_AIM_GATE_ENTER_DEGREES {
				if insideSince != insideSince {
					insideSince = t
				}
				if t-insideSince >= 0.2 {
					return insideSince
				}
			} else {
				insideSince = jrt.Double_NaN
			}
		}
		turret.Step(t, TurretStuckShortTest_H)
		t += TurretStuckShortTest_H
	}
	return jrt.Double_POSITIVE_INFINITY
}

func (tsst *TurretStuckShortTest) StickyTurretStillGetsOnTargetForTheShot() {
	for _, fs := range []float64{1, 1.15, 1.3} {
		for seed := int64(1); seed <= 3; seed++ {
			s := TurretStuckShortTest_secondsToOnTarget(fs, seed)
			jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "TURRET stuck-short friction x%.2f seed %d: within 1 deg after %.2f s%n", fs, seed, s)
			// as tuned: inside 2 s (the old controller never got in within 4 s); stickier: still in, never stuck short
			jrt.Assert_assertTrue_String_boolean("friction x"+jrt.Str_double(fs)+" seed "+jrt.Str_long(seed)+" took "+jrt.Str_double(s)+" s", s < either(fs == 1, 2.0, 4.0))
		}
	}
}

func runTurretStuckShortTest(t *testing.T, name string, test func(*TurretStuckShortTest)) {
	t.Helper()
	jrt.RunTest(t, "TurretStuckShortTest."+name, func(r *jrt.TestRun) {
		c := NewTurretStuckShortTest()
		r.Test(func() { test(c) })
	})
}

func TestTurretStuckShortTest_stickyTurretStillGetsOnTargetForTheShot(t *testing.T) {
	runTurretStuckShortTest(t, "stickyTurretStillGetsOnTargetForTheShot", (*TurretStuckShortTest).StickyTurretStillGetsOnTargetForTheShot)
}
