package simtest

import (
	"math"
	"testing"

	"biobuzz/jrt"
	"biobuzz/sim"
)

type PredictTest struct{}

func NewPredictTest() *PredictTest { return &PredictTest{} }

func PredictTest_launcher() *sim.Launcher {
	bare := sim.MotorSpec_fromRpm(0.144, 9.2, 6000, 0.25, 12)
	fp := sim.NewFlywheel_Params(0.0012, 0.048, 1, 2, bare, 0.005, 0.002, false)
	pollen := sim.NewProjectile_Ball("pollen", 0.02, 0.071, 0.5, 0)
	return sim.NewLauncher(sim.NewLauncher_Params(fp, 0.35, 0, 0, 30, 65, 4500, 100, 0.25, true, true, jrt.Collections_singletonMap[string, *sim.Launcher_BallFit]("pollen", sim.NewLauncher_BallFit(pollen, 0.5, 1.6))))
}

var PredictTest_CELL = sim.Aperture_oriented("cell", sim.NewVec3(0, 0, 1.25), 0, jrt.Math_toRadians(20), 0.508, 0.356, false)

func (pt *PredictTest) AimSolutionScoresAndNeedsMoreSpeedFartherAway() {
	l := PredictTest_launcher()
	near := sim.AimSolver_solve_Launcher_String_Aperture_double_double(l, "pollen", PredictTest_CELL, 1.2, 0)
	far := sim.AimSolver_solve_Launcher_String_Aperture_double_double(l, "pollen", PredictTest_CELL, 3.0, 0)
	jrt.Assert_assertTrue_boolean(near.Reachable() && far.Reachable())
	jrt.Assert_assertTrue_boolean(near.Nominal().Made() && far.Nominal().Made())
	jrt.Assert_assertTrue_String_boolean("rpm should rise with distance", far.Rpm() > near.Rpm())
	jrt.Assert_assertTrue_boolean(near.HoodDeg() >= 30 && near.HoodDeg() <= 65)
	jrt.Assert_assertTrue_boolean(near.SpeedLow() < near.ExitSpeed() && near.ExitSpeed() < near.SpeedHigh())
	jrt.Assert_assertFalse_String_boolean("20 m is out of reach", sim.AimSolver_solve_Launcher_String_Aperture_double_double(l, "pollen", PredictTest_CELL, 20, 0).Reachable())
}

func (pt *PredictTest) ShootingTableNeverJumpsArcsBetweenPoints() {
	l := PredictTest_launcher()
	d := make([]float64, 20)
	for i := range d {
		d[i] = 0.5 + 0.2*float64(i)
	}
	t := sim.AimSolver_solveTable(l, "pollen", PredictTest_CELL, d, 0, func(v float64) float64 { return 0.02 * v }, 1.0)
	jrt.Assert_assertEquals_long_long(int64(len(d)), int64(len(t.Solutions())))
	jrt.Assert_assertEquals_String_long_long("switch points come in pairs", 0, int64(t.SwitchPoints().Size()%2))
	lut := t.Lookup()
	jrt.Assert_assertTrue_boolean(lut.Size() > 5)
	for i := int32(1); i < lut.Size(); i++ {
		a, b := lut.Get(i-1), lut.Get(i)
		gap, jump := b.DistanceM()-a.DistanceM(), math.Abs(b.HoodDeg()-a.HoodDeg())
		jrt.Assert_assertTrue_String_boolean("distances ascend", gap > 0)
		jrt.Assert_assertTrue_String_boolean("hood jumps "+jrt.Str_double(jump)+" deg between "+jrt.Str_double(a.DistanceM())+" and "+jrt.Str_double(b.DistanceM()), jump <= sim.AimSolver_ARC_JUMP_DEG || gap < 0.002)
	}
	for _, s := range t.Solutions() {
		if s.Reachable() {
			jrt.Assert_assertTrue_boolean(s.Nominal().Made())
		}
	}
}

func (pt *PredictTest) NoErrorsMeansEveryShotScores() {
	l := PredictTest_launcher()
	s := sim.AimSolver_solve_Launcher_String_Aperture_double_double(l, "pollen", PredictTest_CELL, 2.0, 0)
	none := sim.Distribution_none("x", "")
	zero := sim.NewShotPredictor_Errors_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution(none, none, none, none, none, none, none)
	jrt.Assert_assertEquals_double_double_double(1.0, sim.ShotPredictor_predict(l, "pollen", PredictTest_CELL, s, 0, jrt.Double_NaN, zero, 200, sim.NewRng(1)).Probability(), 0)
	big := sim.NewShotPredictor_Errors_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution(sim.Distribution_normal("rpm", 0, 400, "rpm"), none, none, none, sim.Distribution_normal("aim", 0, 5, "deg"), none, none)
	p := sim.ShotPredictor_predict(l, "pollen", PredictTest_CELL, s, 0, jrt.Double_NaN, big, 2000, sim.NewRng(1)).Probability()
	jrt.Assert_assertTrue_String_boolean("large errors must cost makes: "+jrt.Str_double(p), p < 0.8)
}

func (pt *PredictTest) MoveTimesGrowWithDistanceAndStopOnTarget() {
	p := PhysicsTest_drive(0.9, 0.04, 0.8)
	t1 := sim.DriveTimePredictor_timeTo(p, func() *sim.Battery { return sim.NewBattery(13, 0.07, 0) }, 0.8, sim.DriveTimePredictor_Axis_FORWARD, 1).TimeS()
	t2 := sim.DriveTimePredictor_timeTo(p, func() *sim.Battery { return sim.NewBattery(13, 0.07, 0) }, 0.8, sim.DriveTimePredictor_Axis_FORWARD, 2).TimeS()
	tStrafe := sim.DriveTimePredictor_timeTo(p, func() *sim.Battery { return sim.NewBattery(13, 0.07, 0) }, 0.8, sim.DriveTimePredictor_Axis_STRAFE, 1).TimeS()
	jrt.Assert_assertTrue_boolean(t1 > 0.5 && t2 > t1 && t2 < 2*t1)
	jrt.Assert_assertTrue_String_boolean("strafing is slower", tStrafe > t1)
	weak := sim.DriveTimePredictor_timeTo(p, func() *sim.Battery { return sim.NewBattery(11.8, 0.07, 0) }, 0.8, sim.DriveTimePredictor_Axis_FORWARD, 2).TimeS()
	jrt.Assert_assertTrue_String_boolean("weaker battery, slower move", weak > t2)
}

func (pt *PredictTest) OdometryDriftsOnlyWithErrors() {
	perfect := sim.NewOdometryErrorModel_Params_double_double_double_double_double_double_double(0, 0, 0, 0, 0, jrt.Double_NaN, 0)
	noisy := sim.NewOdometryErrorModel_Params_double_double_double_double_double_double_double(0.01, 0.01, 0.05, 0.05, 0.005, jrt.Double_NaN, 0)
	a := sim.NewOdometryErrorModel(perfect, sim.NewRng(3), 0, 0, 0)
	b := sim.NewOdometryErrorModel(noisy, sim.NewRng(3), 0, 0, 0)
	x := 0.0
	for range 1000 {
		a.Step(0.01, 0, 0.001, 0.01, x, 0, 0)
		b.Step(0.01, 0, 0.001, 0.01, x, 0, 0)
		x += 0.01
	}
	jrt.Assert_assertEquals_double_double_double(jrt.Math_hypot(a.EstX(), a.EstY()), jrt.Math_hypot(b.EstX(), b.EstY()), 0.5)
	jrt.Assert_assertEquals_double_double_double(1.0, a.EstHeading(), 1e-9)
	jrt.Assert_assertTrue_boolean(math.Abs(b.EstHeading()-1.0) > 1e-6)
}

func runPredictTest(t *testing.T, name string, test func(*PredictTest)) {
	t.Helper()
	jrt.RunTest(t, "PredictTest."+name, func(r *jrt.TestRun) {
		c := NewPredictTest()
		r.Test(func() { test(c) })
	})
}

func TestPredictTest_aimSolutionScoresAndNeedsMoreSpeedFartherAway(t *testing.T) {
	runPredictTest(t, "aimSolutionScoresAndNeedsMoreSpeedFartherAway", (*PredictTest).AimSolutionScoresAndNeedsMoreSpeedFartherAway)
}

func TestPredictTest_moveTimesGrowWithDistanceAndStopOnTarget(t *testing.T) {
	runPredictTest(t, "moveTimesGrowWithDistanceAndStopOnTarget", (*PredictTest).MoveTimesGrowWithDistanceAndStopOnTarget)
}

func TestPredictTest_odometryDriftsOnlyWithErrors(t *testing.T) {
	runPredictTest(t, "odometryDriftsOnlyWithErrors", (*PredictTest).OdometryDriftsOnlyWithErrors)
}

func TestPredictTest_shootingTableNeverJumpsArcsBetweenPoints(t *testing.T) {
	runPredictTest(t, "shootingTableNeverJumpsArcsBetweenPoints", (*PredictTest).ShootingTableNeverJumpsArcsBetweenPoints)
}

func TestPredictTest_noErrorsMeansEveryShotScores(t *testing.T) {
	runPredictTest(t, "noErrorsMeansEveryShotScores", (*PredictTest).NoErrorsMeansEveryShotScores)
}
