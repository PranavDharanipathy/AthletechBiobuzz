package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// 2028-06-12 02:24 auto: a sticky spell near +155 deg drove the friction trim to its 0.6 V max and the push length to 0.6 s; back on
// normal friction every pulse threw the turret ~10 deg and it rang +-10 deg ("tweaking" after the park): an overshooting push that left the
// pulse zone was never judged, so never shortened (before the fix: mean 5.9 deg, 12 deg throws over and over). After a sticky spell the
// first push may still throw once; from then on, holding small hops must not lurch
type TurretTrimRecoveryTest struct{}

func NewTurretTrimRecoveryTest() *TurretTrimRecoveryTest { return &TurretTrimRecoveryTest{} }

const TurretTrimRecoveryTest_H float64 = 0.0005

// {biggest swing past the target deg, mean |err| deg} on the normal turret after the sticky spell
func TurretTrimRecoveryTest_run(seed int64) []float64 {
	tpd, dir := TurretControllerTest_tpd(), robot.ShooterConstants_TURRET_AIM_DIRECTION
	sticky := sim.NewCrServoTurret(TurretPlants_params_double_double_double(1, 2.5, 2.5), seed)
	c := robot.NewTurretController()
	c.ApplyConstants(tpd)
	t, next, last, target := 0.0, 0.0, 0.0, dir*30*tpd
	sticky.Place_double(target - dir*3*tpd)
	turret := sticky
	over, errSum, trimAtSwitch, lengthAtSwitch := 0.0, 0.0, 0.0, 0.0
	var n int32
	r := jrt.NewRandom(seed)
	hopAt, hopped := 5.0, -9.0
	for t < 12 {
		if t >= 4 && turret == sticky {
			normal := sim.NewCrServoTurret(TurretPlants_params_double_double_double(1, 1, 1), seed)
			normal.Place_double(sticky.Position())
			trimAtSwitch = c.FrictionTrim
			lengthAtSwitch = c.PulseLength
			turret = normal
		}
		if t >= next {
			if t >= 4.5 && t > hopAt {
				target += float64(either[int32](r.NextBoolean(), 1, -1)) * (0.5 + 2.5*r.NextDouble()) * tpd
				hopAt = t + 0.8 + 0.6*r.NextDouble()
				hopped = t
			}
			pos := turret.EncoderPosition()
			cmd := c.Update(t-last, target, 0, pos)
			last = t
			next += 0.03
			power := fmax(-1, fmin(1, cmd/robot.TurretConstants_TURRET_NOMINAL_VOLTS))
			turret.Command(turretSent(t), power*robot.TurretConstants_TURRET_NOMINAL_VOLTS, power*robot.TurretConstants_TURRET_NOMINAL_VOLTS)
			// the first push after the switch still carries what the jam taught (one throw); what must not happen is it repeating
			if t > 5.5 && t-hopped > 0.3 {
				over = fmax(over, math.Abs(target-pos)/tpd)
				errSum += math.Abs(target-pos) / tpd
				n++
			}
		}
		turret.Step(t, TurretTrimRecoveryTest_H)
		t += TurretTrimRecoveryTest_H
	}
	return []float64{over, errSum / float64(max(1, n)), trimAtSwitch, lengthAtSwitch}
}

func (ttrt *TurretTrimRecoveryTest) NoLurchesAfterAStickySpell() {
	for seed := int64(1); seed <= 3; seed++ {
		x := TurretTrimRecoveryTest_run(seed)
		jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "TURRET after sticky spell seed %d: trim %.2f V, push %.2f s at the switch; biggest miss %.1f deg, mean %.2f deg%n", seed, x[2], x[3], x[0], x[1])
		// before the fix (no judging of a throw that leaves the zone): biggest 12.2 deg, mean 5.92 on seed 1; bounds set from that, not tuned to pass
		jrt.Assert_assertTrue_String_boolean("seed "+jrt.Str_long(seed)+" lurched "+jrt.Str_double(x[0])+" deg", x[0] < 8)
		jrt.Assert_assertTrue_String_boolean("seed "+jrt.Str_long(seed)+" mean "+jrt.Str_double(x[1])+" deg", x[1] < 1.5)
	}
}

func runTurretTrimRecoveryTest(t *testing.T, name string, test func(*TurretTrimRecoveryTest)) {
	t.Helper()
	jrt.RunTest(t, "TurretTrimRecoveryTest."+name, func(r *jrt.TestRun) {
		c := NewTurretTrimRecoveryTest()
		r.Test(func() { test(c) })
	})
}

func TestTurretTrimRecoveryTest_noLurchesAfterAStickySpell(t *testing.T) {
	runTurretTrimRecoveryTest(t, "noLurchesAfterAStickySpell", (*TurretTrimRecoveryTest).NoLurchesAfterAStickySpell)
}
