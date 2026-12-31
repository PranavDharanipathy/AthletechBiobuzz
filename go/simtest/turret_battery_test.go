package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// a match's battery drain (12.6 -> 10.5 V, dips while driving) with the turret holding a hopping aim: servo supply regulated or on
// the battery, friction as tuned or 15% off; the hold must stay on target with no lurches the whole way
type TurretBatteryTest struct{}

func NewTurretBatteryTest() *TurretBatteryTest { return &TurretBatteryTest{} }

const (
	TurretBatteryTest_H       float64 = 0.0005
	TurretBatteryTest_SECONDS float64 = 150
)

// per third of the match {mean |err| deg, biggest swing deg}
func TurretBatteryTest_run(servoOnBattery bool, frictionScale float64, seed int64) [][]float64 {
	tpd := TurretControllerTest_tpd()
	r := jrt.NewRandom(seed)
	turret := sim.NewCrServoTurret(TurretPlants_params_double_double_double(1, frictionScale, frictionScale), seed)
	c := robot.NewTurretController()
	c.ApplyConstants(tpd)
	base, t, next, last, hopAt, dipUntil, lastPos, dir, ext, hopped := 0.0, 0.0, 0.0, 0.0, 1.0, 0.0, jrt.Double_NaN, 0.0, jrt.Double_NaN, -10.0
	out := array2[float64](3, 3)
	for t < TurretBatteryTest_SECONDS {
		battery := 12.6 - 2.1*t/TurretBatteryTest_SECONDS - either(t < dipUntil, 0.8, 0)
		if t >= next {
			if t > hopAt {
				base += float64(either[int32](r.NextBoolean(), 1, -1)) * (0.5 + 10*r.NextDouble()*r.NextDouble()) * tpd
				hopAt += 1 + 3*r.NextDouble()
				hopped = t
				if r.NextDouble() < 0.3 {
					dipUntil = t + 0.5 + 1.5*r.NextDouble()
				}
			}
			pos := turret.EncoderPosition()
			cmd := c.Update(t-last, base+0.1*tpd*r.NextGaussian(), 0, pos)
			last = t
			next += 0.03 * (0.8 + 0.4*r.NextDouble())
			supply := either(robot.TurretConstants_TURRET_VOLTAGE_COMPENSATION, battery, robot.TurretConstants_TURRET_NOMINAL_VOLTS)
			power := fmax(-1, fmin(1, cmd/supply))
			servoVolts := power * either(servoOnBattery, battery, robot.TurretConstants_TURRET_NOMINAL_VOLTS)
			turret.Command(turretSent(t), servoVolts, servoVolts)
			third := jrt.D2I(fmin(2, t/(TurretBatteryTest_SECONDS/3)))
			// judge the hold once a hop has had time to land
			if t > 2 && t-hopped > 0.8 {
				out[third][0] += math.Abs(base-pos) / tpd
				out[third][2]++
				if !(lastPos != lastPos) && pos != lastPos {
					d := jrt.Math_signum(pos - lastPos)
					if d != dir {
						if !(ext != ext) {
							out[third][1] = fmax(out[third][1], math.Abs(lastPos-ext)/tpd)
						}
						ext = lastPos
						dir = d
					}
				}
				lastPos = pos
			} else {
				ext, lastPos = jrt.Double_NaN, jrt.Double_NaN
				dir = 0
			}
		}
		turret.Step(t, TurretBatteryTest_H)
		t += TurretBatteryTest_H
	}
	for _, o := range out {
		o[0] /= fmax(1, o[2])
	}
	return out
}

func (tbt *TurretBatteryTest) HoldsThroughTheDrain() {
	for _, onBattery := range []bool{false, true} {
		for _, fs := range []float64{1, 0.85, 1.15} {
			for seed := int64(1); seed <= 2; seed++ {
				x := TurretBatteryTest_run(onBattery, fs, seed)
				jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "TURRET drain servos %s friction x%.2f seed %d: err %.2f / %.2f / %.2f deg, biggest swing %.1f / %.1f / %.1f deg%n", either[any](onBattery, "battery", "regulated"), fs, seed, x[0][0], x[1][0], x[2][0], x[0][1], x[1][1], x[2][1])
				for k := range int32(3) {
					jrt.Assert_assertTrue_String_boolean("on target, third "+jrt.Str_int(k), x[k][0] < 2)
					jrt.Assert_assertTrue_String_boolean("no lurch, third "+jrt.Str_int(k), x[k][1] < 12)
				}
			}
		}
	}
}

func runTurretBatteryTest(t *testing.T, name string, test func(*TurretBatteryTest)) {
	t.Helper()
	jrt.RunTest(t, "TurretBatteryTest."+name, func(r *jrt.TestRun) {
		c := NewTurretBatteryTest()
		r.Test(func() { test(c) })
	})
}

func TestTurretBatteryTest_holdsThroughTheDrain(t *testing.T) {
	runTurretBatteryTest(t, "holdsThroughTheDrain", (*TurretBatteryTest).HoldsThroughTheDrain)
}
