package simtest

import (
	"math"
	"testing"

	"biobuzz/jrt"
	"biobuzz/sim"
	"biobuzz/sim/simcode"
)

type DriveCodeTest struct{}

func NewDriveCodeTest() *DriveCodeTest { return &DriveCodeTest{} }

var (
	DriveCodeTest_db   *sim.ProfileDb
	DriveCodeTest_rp   *sim.RobotParams
	DriveCodeTest_p    *sim.MecanumDrive_Params
	DriveCodeTest_tune *simcode.DriveCodeScenario_Tune
)

const DriveCodeTest_LOOP float64 = 0.03

var (
	// the same share of the sideways grip as 60 N was on the old plant (mu 0.9, 13 kg, strafe 0.8)
	DriveCodeTest_SHOVE_OF_GRIP = 60 / DriveCodeTest_sideGrip(0.9, 13, 0.8)
	DriveCodeTest_SHOVE         float64
)

func DriveCodeTest_sideGrip(mu, kg, strafe float64) float64 {
	return mu * kg * 9.80665 / jrt.Math_sqrt(2) * strafe
}

var DriveCodeTest_STILL = func(t float64, o []float64) { o[0], o[1], o[2] = 0, 0, 0 }

func DriveCodeTest_open() {
	dir := jrt.Files_createTempDirectory("drive-code-test")
	DriveCodeTest_db = sim.ProfileDb_open(dir.Resolve_String("p.db"))
	sim.MeasuredPlant_writeTo(DriveCodeTest_db, false)
	DriveCodeTest_db.FillExamples()
	DriveCodeTest_rp = sim.NewRobotParams(DriveCodeTest_db)
	DriveCodeTest_p = DriveCodeTest_rp.Drive()
	DriveCodeTest_SHOVE = DriveCodeTest_SHOVE_OF_GRIP * DriveCodeTest_sideGrip(DriveCodeTest_p.FrictionCoeff(), DriveCodeTest_p.MassKg(), DriveCodeTest_p.StrafeEfficiency())
	DriveCodeTest_tune = simcode.DriveCodeScenario_autotune(DriveCodeTest_p, DriveCodeTest_battery(), DriveCodeTest_LOOP, simcode.NewDriveCodeScenario_Noise(), 9, 300)
}

func DriveCodeTest_close() {
	DriveCodeTest_db.Close()
}

func DriveCodeTest_battery() *sim.Battery {
	return DriveCodeTest_rp.Battery(12.8)
}

func DriveCodeTest_shove(fx, fy, torque float64) simcode.DriveCodeScenario_Shove {
	return func(t float64, o []float64) {
		on := t > 1 && t < 2
		o[0] = either(on, fx, 0)
		o[1] = either(on, fy, 0)
		o[2] = either(on, torque, 0)
	}
}

func DriveCodeTest_maxTurn(tr *simcode.DriveCodeScenario_Trace) float64 {
	m := 0.0
	for i := range tr.Rows.Size() {
		r := tr.Rows.Get(i)
		m = fmax(m, math.Abs(r[3]))
	}
	return m
}

func DriveCodeTest_farthest(tr *simcode.DriveCodeScenario_Trace) float64 {
	m := -1e9
	for i := range tr.Rows.Size() {
		r := tr.Rows.Get(i)
		m = fmax(m, r[1])
	}
	return m
}

func (d *DriveCodeTest) AutotunerMeasuresTheDriveAndStaysInItsSpace() {
	jrt.Assert_assertTrue_String_boolean(DriveCodeTest_tune.Engine.GetStatus(), DriveCodeTest_tune.Engine.IsDone())
	truth := simcode.DriveCodeScenario_DriveModel_identify(DriveCodeTest_p, DriveCodeTest_battery(), DriveCodeTest_LOOP)
	c := DriveCodeTest_tune.Engine.GetController()
	for a := range int32(3) {
		jrt.Assert_assertEquals_String_double_double_double("axis "+jrt.Str_int(a)+" kV", truth.KV[a], c.KV[a], 0.1*truth.KV[a])
		jrt.Assert_assertTrue_String_boolean("axis "+jrt.Str_int(a)+" bandwidth "+jrt.Str_double(c.Bandwidth[a]), c.Bandwidth[a] >= 3)
	}
	jrt.Assert_assertTrue_String_boolean("travel "+jrt.Str_double(DriveCodeTest_tune.MaxTravel), DriveCodeTest_tune.MaxTravel < 40)
}

func (d *DriveCodeTest) HoldPushesBackAgainstShovesInEveryAxis() {
	c := DriveCodeTest_tune.Engine.GetController()
	n := simcode.NewDriveCodeScenario_Noise()
	open := simcode.DriveCodeScenario_maxDisplacement(simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), nil, DriveCodeTest_STILL, DriveCodeTest_shove(0, DriveCodeTest_SHOVE, 0), 4, DriveCodeTest_LOOP, n, 1), 1, 4)
	side := simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), c, DriveCodeTest_STILL, DriveCodeTest_shove(0, DriveCodeTest_SHOVE, 0), 4, DriveCodeTest_LOOP, n, 1)
	back := simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), c, DriveCodeTest_STILL, DriveCodeTest_shove(DriveCodeTest_SHOVE, 0, 0), 4, DriveCodeTest_LOOP, n, 2)
	jrt.Assert_assertTrue_String_boolean("side "+jrt.Str_double(simcode.DriveCodeScenario_maxDisplacement(side, 1, 4))+" vs open "+jrt.Str_double(open), simcode.DriveCodeScenario_maxDisplacement(side, 1, 4) < 0.2*open)
	jrt.Assert_assertTrue_String_boolean("back "+jrt.Str_double(simcode.DriveCodeScenario_maxDisplacement(back, 1, 4))+" vs open "+jrt.Str_double(open), simcode.DriveCodeScenario_maxDisplacement(back, 1, 4) < 0.2*open)
	end := side.At(4)
	jrt.Assert_assertTrue_String_boolean("came back to "+jrt.Str_double(jrt.Math_hypot(end[1], end[2])), jrt.Math_hypot(end[1], end[2]) < 1)
	openTwist := DriveCodeTest_maxTurn(simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), nil, DriveCodeTest_STILL, DriveCodeTest_shove(0, 0, 6), 4, DriveCodeTest_LOOP, n, 4))
	twist := DriveCodeTest_maxTurn(simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), c, DriveCodeTest_STILL, DriveCodeTest_shove(0, 0, 6), 4, DriveCodeTest_LOOP, n, 4))
	jrt.Assert_assertTrue_String_boolean("twist "+jrt.Str_double(jrt.Math_toDegrees(twist))+" vs open "+jrt.Str_double(jrt.Math_toDegrees(openTwist)), twist < 0.4*openTwist)
}

func (d *DriveCodeTest) AutotuneStaysInItsRoomAndHoldsOnEverySeed() {
	n := simcode.NewDriveCodeScenario_Noise()
	open := simcode.DriveCodeScenario_maxDisplacement(simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), nil, DriveCodeTest_STILL, DriveCodeTest_shove(0, DriveCodeTest_SHOVE, 0), 4, DriveCodeTest_LOOP, n, 1), 1, 4)
	for range atOnce(40, func(i int32) bool {
		seed := i + 1
		u := simcode.DriveCodeScenario_autotune(DriveCodeTest_p, DriveCodeTest_battery(), DriveCodeTest_LOOP, n, int64(seed), 300)
		jrt.Assert_assertTrue_String_boolean("seed "+jrt.Str_int(seed)+" "+jrt.Str(u.Engine.GetStatus()), u.Engine.IsDone())
		jrt.Assert_assertTrue_String_boolean("seed "+jrt.Str_int(seed)+" travelled "+jrt.Str_double(u.MaxTravel), u.MaxTravel < 40)
		side := simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), u.Engine.GetController(), DriveCodeTest_STILL, DriveCodeTest_shove(0, DriveCodeTest_SHOVE, 0), 4, DriveCodeTest_LOOP, n, 1)
		moved := simcode.DriveCodeScenario_maxDisplacement(side, 1, 4)
		jrt.Assert_assertTrue_String_boolean("seed "+jrt.Str_int(seed)+" side "+jrt.Str_double(moved)+" vs open "+jrt.Str_double(open), moved < 0.25*open)
		end := side.At(4)
		jrt.Assert_assertTrue_String_boolean("seed "+jrt.Str_int(seed)+" came back to "+jrt.Str_double(jrt.Math_hypot(end[1], end[2])), jrt.Math_hypot(end[1], end[2]) < 1)
		return true
	}) {
	}
}

func (d *DriveCodeTest) SlowDriveKeepsItsSpeedWhenPushedFromBehind() {
	tr := simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), DriveCodeTest_tune.Engine.GetController(), func(t float64, o []float64) {
		o[0] = 0.3
		o[1], o[2] = 0, 0
	}, func(t float64, o []float64) {
		o[0] = either(t > 2 && t < 3.5, DriveCodeTest_SHOVE, 0)
		o[1], o[2] = 0, 0
	}, 4.5, DriveCodeTest_LOOP, simcode.NewDriveCodeScenario_Noise(), 3)
	before, during := simcode.DriveCodeScenario_meanForward(tr, 1.2, 2), simcode.DriveCodeScenario_meanForward(tr, 2.2, 3.5)
	jrt.Assert_assertEquals_String_double_double_double("pushed "+jrt.Str_double(during)+" vs "+jrt.Str_double(before), before, during, 0.15*before)
}

func (d *DriveCodeTest) StopsLikeTheOldDriveAndNeverRollsBack() {
	full := func(t float64, o []float64) {
		o[0] = float64(either[int32](t < 1.5, 1, 0))
		o[1], o[2] = 0, 0
	}
	none := func(t float64, o []float64) { o[0], o[1], o[2] = 0, 0, 0 }
	open := simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), nil, full, none, 3.5, DriveCodeTest_LOOP, simcode.NewDriveCodeScenario_Noise(), 5)
	held := simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), DriveCodeTest_tune.Engine.GetController(), full, none, 3.5, DriveCodeTest_LOOP, simcode.NewDriveCodeScenario_Noise(), 5)
	openStop, stop := DriveCodeTest_farthest(open)-open.At(1.5)[1], DriveCodeTest_farthest(held)-held.At(1.5)[1]
	jrt.Assert_assertTrue_String_boolean("stop "+jrt.Str_double(stop)+" vs open "+jrt.Str_double(openStop), stop < openStop+1)
	jrt.Assert_assertTrue_String_boolean("rolled back "+jrt.Str_double(DriveCodeTest_farthest(held)-held.At(3.5)[1]), DriveCodeTest_farthest(held)-held.At(3.5)[1] < 0.5)
}

func (d *DriveCodeTest) RelocalizingDoesNotMakeItLunge() {
	n := simcode.NewDriveCodeScenario_Noise()
	n.JumpAt = 1
	n.JumpX = 20
	tr := simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), DriveCodeTest_tune.Engine.GetController(), DriveCodeTest_STILL, DriveCodeTest_shove(0, 0, 0), 4, DriveCodeTest_LOOP, n, 6)
	jrt.Assert_assertTrue_String_boolean("moved "+jrt.Str_double(simcode.DriveCodeScenario_maxDisplacement(tr, 0.5, 4)), simcode.DriveCodeScenario_maxDisplacement(tr, 0.5, 4) < 0.5)
}

func (d *DriveCodeTest) PinnedThenReleasedDoesNotLunge() {
	tr := simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), DriveCodeTest_tune.Engine.GetController(), func(t float64, o []float64) {
		o[0] = 0.4
		o[1], o[2] = 0, 0
	}, func(t float64, o []float64) {
		o[0] = float64(either[int32](t > 1 && t < 2.5, -400, 0))
		o[1], o[2] = 0, 0
	}, 4.5, DriveCodeTest_LOOP, simcode.NewDriveCodeScenario_Noise(), 7)
	cruise, peak := simcode.DriveCodeScenario_meanForward(tr, 0.6, 1), 0.0
	for i := range tr.Rows.Size() {
		r := tr.Rows.Get(i)
		if r[0] > 2.5 {
			peak = fmax(peak, r[7])
		}
	}
	jrt.Assert_assertTrue_String_boolean("after the pin "+jrt.Str_double(peak)+" vs cruise "+jrt.Str_double(cruise), peak < 1.3*cruise)
}

func (d *DriveCodeTest) NoisySensingGetsASofterHoldThatStillWorks() {
	bad := simcode.NewDriveCodeScenario_Noise().Scaled(4, 0.15)
	rough := simcode.DriveCodeScenario_autotune(DriveCodeTest_p, DriveCodeTest_battery(), 0.04, bad, 11, 300)
	jrt.Assert_assertTrue_String_boolean(rough.Engine.GetStatus(), rough.Engine.IsDone())
	c := rough.Engine.GetController()
	jrt.Assert_assertTrue_String_boolean("bandwidth "+jrt.Str_double(c.Bandwidth[0])+" vs clean "+jrt.Str_double(DriveCodeTest_tune.Engine.GetController().Bandwidth[0]), c.Bandwidth[0] <= DriveCodeTest_tune.Engine.GetController().Bandwidth[0])
	open := simcode.DriveCodeScenario_maxDisplacement(simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), nil, DriveCodeTest_STILL, DriveCodeTest_shove(0, DriveCodeTest_SHOVE, 0), 4, 0.04, bad, 1), 1, 4)
	side := simcode.DriveCodeScenario_maxDisplacement(simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), c, DriveCodeTest_STILL, DriveCodeTest_shove(0, DriveCodeTest_SHOVE, 0), 4, 0.04, bad, 1), 1, 4)
	jrt.Assert_assertTrue_String_boolean("side "+jrt.Str_double(side)+" vs open "+jrt.Str_double(open), side < 0.4*open)
	wander := simcode.DriveCodeScenario_maxDisplacement(simcode.DriveCodeScenario_run(DriveCodeTest_p, DriveCodeTest_battery(), c, DriveCodeTest_STILL, DriveCodeTest_shove(0, 0, 0), 4, 0.04, bad, 2), 0.5, 4)
	jrt.Assert_assertTrue_String_boolean("idle wander "+jrt.Str_double(wander), wander < 0.3)
}

func runDriveCodeTest(t *testing.T, name string, test func(*DriveCodeTest)) {
	t.Helper()
	jrt.RunTest(t, "DriveCodeTest."+name, func(r *jrt.TestRun) {
		c := NewDriveCodeTest()
		r.BeforeClass("DriveCodeTest", DriveCodeTest_open)
		r.AfterClass("DriveCodeTest", DriveCodeTest_close)
		r.Test(func() { test(c) })
	})
}

func TestDriveCodeTest_relocalizingDoesNotMakeItLunge(t *testing.T) {
	runDriveCodeTest(t, "relocalizingDoesNotMakeItLunge", (*DriveCodeTest).RelocalizingDoesNotMakeItLunge)
}

func TestDriveCodeTest_slowDriveKeepsItsSpeedWhenPushedFromBehind(t *testing.T) {
	runDriveCodeTest(t, "slowDriveKeepsItsSpeedWhenPushedFromBehind", (*DriveCodeTest).SlowDriveKeepsItsSpeedWhenPushedFromBehind)
}

func TestDriveCodeTest_noisySensingGetsASofterHoldThatStillWorks(t *testing.T) {
	runDriveCodeTest(t, "noisySensingGetsASofterHoldThatStillWorks", (*DriveCodeTest).NoisySensingGetsASofterHoldThatStillWorks)
}

func TestDriveCodeTest_stopsLikeTheOldDriveAndNeverRollsBack(t *testing.T) {
	runDriveCodeTest(t, "stopsLikeTheOldDriveAndNeverRollsBack", (*DriveCodeTest).StopsLikeTheOldDriveAndNeverRollsBack)
}

func TestDriveCodeTest_autotuneStaysInItsRoomAndHoldsOnEverySeed(t *testing.T) {
	runDriveCodeTest(t, "autotuneStaysInItsRoomAndHoldsOnEverySeed", (*DriveCodeTest).AutotuneStaysInItsRoomAndHoldsOnEverySeed)
}

func TestDriveCodeTest_autotunerMeasuresTheDriveAndStaysInItsSpace(t *testing.T) {
	runDriveCodeTest(t, "autotunerMeasuresTheDriveAndStaysInItsSpace", (*DriveCodeTest).AutotunerMeasuresTheDriveAndStaysInItsSpace)
}

func TestDriveCodeTest_pinnedThenReleasedDoesNotLunge(t *testing.T) {
	runDriveCodeTest(t, "pinnedThenReleasedDoesNotLunge", (*DriveCodeTest).PinnedThenReleasedDoesNotLunge)
}

func TestDriveCodeTest_holdPushesBackAgainstShovesInEveryAxis(t *testing.T) {
	runDriveCodeTest(t, "holdPushesBackAgainstShovesInEveryAxis", (*DriveCodeTest).HoldPushesBackAgainstShovesInEveryAxis)
}
