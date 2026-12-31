package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

type ShotSolverTest struct {
	Model                                           *robot.FlywheelVelocityModel
	Solver                                          *robot.ShotSolver
	Still                                           *robot.BallFlight // Window's, its table is the same at every distance
	SotmBefore, PhysicsBefore                       bool
	LiftBefore, DragBefore, AngleBefore, RiseBefore float64
}

func NewShotSolverTest() *ShotSolverTest { return &ShotSolverTest{} }

var (
	ShotSolverTest_D = jrt.Arrays_asList(jrt.Double_valueOf(36.0), jrt.Double_valueOf(42.0), jrt.Double_valueOf(51.0), jrt.Double_valueOf(53.0), jrt.Double_valueOf(58.8), jrt.Double_valueOf(66.0), jrt.Double_valueOf(76.0))
	ShotSolverTest_V = jrt.Arrays_asList(jrt.Double_valueOf(1450.0), jrt.Double_valueOf(1450.0), jrt.Double_valueOf(1460.0), jrt.Double_valueOf(1485.0), jrt.Double_valueOf(1520.0), jrt.Double_valueOf(1560.0), jrt.Double_valueOf(1620.0))
)

const ShotSolverTest_EXTRAPOLATE float64 = 12

func (sst *ShotSolverTest) SetUp() {
	sst.SotmBefore = robot.ShooterConstants_SOTM_ENABLED
	sst.PhysicsBefore = robot.ShooterConstants_SHOT_PHYSICS
	sst.LiftBefore = robot.ShooterConstants_SHOT_LIFT_MAX
	sst.DragBefore = robot.ShooterConstants_SHOT_DRAG_COEFF
	sst.AngleBefore = robot.ShooterConstants_SHOT_LAUNCH_ANGLE_DEGREES
	sst.RiseBefore = robot.ShooterConstants_SHOT_RISE_INCHES
	robot.ShooterConstants_SOTM_ENABLED = true
	robot.ShooterConstants_SHOT_PHYSICS = true
	// the hood these distances and D / V were written for; the robot's own hood: the tests ending in AtTheRobotsHood
	robot.ShooterConstants_SHOT_LAUNCH_ANGLE_DEGREES = 72
	robot.ShooterConstants_SHOT_RISE_INCHES = 49.02
	sst.Model = robot.NewFlywheelVelocityModel()
	sst.Model.Velocity(ShotSolverTest_D, ShotSolverTest_V, 1, ShotSolverTest_EXTRAPOLATE, 50)
	sst.Solver = robot.NewShotSolver(sst.Model)
}

func (sst *ShotSolverTest) Restore() {
	robot.ShooterConstants_SOTM_ENABLED = sst.SotmBefore
	robot.ShooterConstants_SHOT_PHYSICS = sst.PhysicsBefore
	robot.ShooterConstants_SHOT_LIFT_MAX = sst.LiftBefore
	robot.ShooterConstants_SHOT_DRAG_COEFF = sst.DragBefore
	robot.ShooterConstants_SHOT_LAUNCH_ANGLE_DEGREES = sst.AngleBefore
	robot.ShooterConstants_SHOT_RISE_INCHES = sst.RiseBefore
}

func (sst *ShotSolverTest) RobotsHood() {
	robot.ShooterConstants_SHOT_LAUNCH_ANGLE_DEGREES = sst.AngleBefore
	robot.ShooterConstants_SHOT_RISE_INCHES = sst.RiseBefore
	sst.Model.Velocity(robot.ShooterConstants_FLYWHEEL_DISTANCES, robot.ShooterConstants_FLYWHEEL_VELOCITIES, robot.ShooterConstants_FLYWHEEL_FIT_DEGREE, robot.ShooterConstants_FLYWHEEL_FIT_EXTRAPOLATE_INCHES, 50)
}

func (sst *ShotSolverTest) StillShotsAreAtTheAimHeightAtTheRobotsHood() {
	sst.RobotsHood()
	f := robot.NewBallFlight()
	check := robot.NewBallFlight()
	for d := 33.0; d <= 72; d += 0.75 {
		speed := f.StillSpeed(d)
		jrt.Assert_assertTrue_String_boolean("no shot at "+jrt.Str_double(d), check.HeightAt(speed, d))
		jrt.Assert_assertEquals_String_double_double_double("height at "+jrt.Str_double(d), check.AimZ, check.Z, 0.03)
		jrt.Assert_assertEquals_double_double_double(d, sst.Solver.EquivalentDistance(d, 0, 0, 0), 1e-9)
		jrt.Assert_assertEquals_String_double_double_double("miss at "+jrt.Str_double(d), 0, sst.Solver.MissInches(d, 0, 0, 0, sst.Model.Evaluate(d), robot.ShooterConstants_FLYWHEEL_FIT_EXTRAPOLATE_INCHES), 0.6)
	}
}

func (sst *ShotSolverTest) MovingShotsGoThroughTheGoalAtTheRobotsHood() {
	sst.RobotsHood()
	worst := 0.0
	solved, tried := int32(0), int32(0)
	check := robot.NewBallFlight()
	for dist := 36.0; dist <= 70; dist += 8 {
		for a := int32(0); a < 360; a += 30 {
			for speed := 0.0; speed <= 60; speed += 20 {
				vx, vy := speed*jrt.Math_cos(jrt.Math_toRadians(float64(a))), speed*jrt.Math_sin(jrt.Math_toRadians(float64(a)))
				sst.Solver.EquivalentDistance(dist, 0, vx, vy)
				tried++
				if !sst.Solver.Converged {
					continue
				}
				solved++
				jrt.Assert_assertTrue_boolean(check.AtRange(sst.Solver.LaunchSpeed, sst.Solver.Heading, vx, vy, 1, 0, dist))
				worst = fmax(worst, jrt.Math_hypot(check.Z-check.AimZ, check.Y))
			}
		}
	}
	jrt.System_out.Println_String("ROBOTS HOOD moving shots: " + jrt.Str_int(solved) + " of " + jrt.Str_int(tried) + " solved, worst " + jrt.Str_double(worst) + " in off")
	jrt.Assert_assertTrue_String_boolean("worst "+jrt.Str_double(worst)+" in", worst < 0.05)
}

// Shot Tuner 20280629-185540: the robot's table has to agree with the balls it shot
func (sst *ShotSolverTest) TheTableAgreesWithTheBallsAtTheRobotsHood() {
	sst.RobotsHood()
	wentIn := [][]float64{{45.4, 1472}, {45.4, 1459}, {66.3, 1469}}
	for _, b := range wentIn {
		window := sst.Window(b[0])
		jrt.Assert_assertTrue_String_boolean(jrt.Str_double(b[1])+" at "+jrt.Str_double(b[0])+" in, window "+jrt.Str_double(window[0])+".."+jrt.Str_double(window[1]), b[1] > window[0] && b[1] < window[1])
	}
	jrt.Assert_assertTrue_boolean(1582 > sst.Window(66.3)[1])
	// under 34 in CellGeometry has no window (the middle of the opening is out of reach, higher up goes in)
	jrt.Assert_assertEquals_double_double_double(1950, sst.Model.Evaluate(33.1), 25)
	for d := 34.0; d <= 72; d += 0.25 {
		window := sst.Window(d)
		wheel, middle, half := sst.Model.Evaluate(d), 0.5*(window[0]+window[1]), 0.5*(window[1]-window[0])
		jrt.Assert_assertTrue_String_boolean(jrt.Str_double(wheel)+" at "+jrt.Str_double(d)+" in, window "+jrt.Str_double(window[0])+".."+jrt.Str_double(window[1]), math.Abs(wheel-middle) < 0.4*half)
	}
}

// wheel speeds that go in, straight on: the still shot's speed at exit gain 0.5, and what the CELL allows either side
func (sst *ShotSolverTest) Window(d float64) []float64 {
	if sst.Still == nil {
		sst.Still = robot.NewBallFlight()
	}
	f := sst.Still
	f.Configure_double(jrt.Double_NaN)
	g := robot.NewCellGeometry_BallFlight(f)
	exit := robot.CellGeometry_aimZ() - robot.ShooterConstants_SHOT_RISE_INCHES
	jrt.Assert_assertTrue_boolean(g.Update(59.25, 87.47, true, 59.25, 87.47+d, exit, robot.ShooterConstants_SHOT_LAUNCH_ANGLE_DEGREES))
	wheel := f.StillSpeed(d) / 0.5 / (2 * jrt.Math_PI * 1.4173228346456694 / 28)
	return []float64{wheel * (1 - g.Slow), wheel * (1 + g.Fast)}
}

func (sst *ShotSolverTest) MovingShotsComeDownOnTheGoal() {
	worst := 0.0
	solved, unsolvable := int32(0), int32(0)
	check := robot.NewBallFlight()
	type shot struct {
		dist, speed, vx, vy, launchSpeed, heading float64
		a                                         int32
		converged                                 bool
	}
	var shots []shot
	for dist := 36.0; dist <= 70; dist += 8 {
		for a := int32(0); a < 360; a += 30 {
			for speed := 0.0; speed <= 60; speed += 20 {
				vx, vy := speed*jrt.Math_cos(jrt.Math_toRadians(float64(a))), speed*jrt.Math_sin(jrt.Math_toRadians(float64(a)))
				// each solve starts from the last one, so these stay in order
				sst.Solver.EquivalentDistance(dist, 0, vx, vy)
				shots = append(shots, shot{dist, speed, vx, vy, sst.Solver.LaunchSpeed, sst.Solver.Heading, a, sst.Solver.Converged})
			}
		}
	}
	fastest := check.StillSpeed(sst.Model.MaxDistance() + ShotSolverTest_EXTRAPOLATE)
	for i, best := range atOnce(len(shots), func(i int32) float64 {
		if shots[i].converged {
			return 0
		}
		return ShotSolverTest_closestAnyLaunch(robot.NewBallFlight(), shots[i].dist, shots[i].vx, shots[i].vy, fastest)
	}) {
		s := shots[i]
		if !s.converged {
			jrt.Assert_assertTrue_String_boolean("no solution at "+jrt.Str_double(s.dist)+" in, "+jrt.Str_int(s.a)+" deg, "+jrt.Str_double(s.speed)+" in/s, but a launch comes down "+jrt.Str_double(best)+" in away", best > 0.25)
			unsolvable++
			continue
		}
		jrt.Assert_assertTrue_boolean(check.ToHeight(s.launchSpeed, s.heading, s.vx, s.vy, check.AimZ))
		worst = fmax(worst, jrt.Math_hypot(check.X-s.dist, check.Y))
		solved++
	}
	jrt.Assert_assertTrue_String_boolean("worst landing error "+jrt.Str_double(worst)+" in", worst < 0.05)
	jrt.Assert_assertTrue_String_boolean(jrt.Str_int(solved)+" solved, "+jrt.Str_int(unsolvable)+" not", solved > 150)
}

func ShotSolverTest_closestAnyLaunch(f *robot.BallFlight, dist, vx, vy, fastest float64) float64 {
	best, bs, bd, slowest := jrt.Double_POSITIVE_INFINITY, 0.0, 0.0, f.SlowestSpeed
	for s := slowest; s <= fastest; s += 4 {
		for deg := -90.0; deg <= 90; deg += 2 {
			if f.ToHeight(s, jrt.Math_toRadians(deg), vx, vy, f.AimZ) && jrt.Math_hypot(f.X-dist, f.Y) < best {
				best = jrt.Math_hypot(f.X-dist, f.Y)
				bs = s
				bd = deg
			}
		}
	}
	for span := 4.0; span > 0.01; span /= 4 {
		cs, cd := bs, bd
		for s := fmax(slowest, cs-span); s <= fmin(fastest, cs+span); s += span / 8 {
			for deg := cd - span/2; deg <= cd+span/2; deg += span / 16 {
				if f.ToHeight(s, jrt.Math_toRadians(deg), vx, vy, f.AimZ) && jrt.Math_hypot(f.X-dist, f.Y) < best {
					best = jrt.Math_hypot(f.X-dist, f.Y)
					bs = s
					bd = deg
				}
			}
		}
	}
	return best
}

func (sst *ShotSolverTest) FlywheelSpeedFollowsTheMotion() {
	still := sst.Solver.EquivalentDistance(55, 0, 0, 0)
	jrt.Assert_assertEquals_double_double_double(55, still, 1e-9)
	toward := sst.Solver.EquivalentDistance(55, 0, 40, 0)
	away := sst.Solver.EquivalentDistance(55, 0, -40, 0)
	across := sst.Solver.EquivalentDistance(55, 0, 0, 40)
	jrt.Assert_assertTrue_String_boolean(jrt.Str_double(toward)+" "+jrt.Str_double(still), toward < still-20)
	jrt.Assert_assertTrue_String_boolean(jrt.Str_double(away)+" "+jrt.Str_double(still), away > still+20)
	jrt.Assert_assertTrue_String_boolean(jrt.Str_double(across)+" "+jrt.Str_double(still), across > still+5)
	sst.Solver.EquivalentDistance(55, 0, 0, 40)
	jrt.Assert_assertTrue_String_boolean(jrt.Str_double(jrt.Math_toDegrees(sst.Solver.Heading))+" deg", sst.Solver.Heading < -0.05)
}

func (sst *ShotSolverTest) MissMatchesWhereTheBallReallyComesDown() {
	vx, vy, gx, gy := 25.0, -30.0, 50.0, 20.0
	d := sst.Solver.EquivalentDistance(gx, gy, vx, vy)
	right := sst.Model.Velocity(ShotSolverTest_D, ShotSolverTest_V, 1, ShotSolverTest_EXTRAPOLATE, d)
	check := robot.NewBallFlight()
	g := jrt.Math_hypot(gx, gy)
	for off := -60.0; off <= 60; off += 20 {
		miss := sst.Solver.MissInches(gx, gy, vx, vy, right+off, ShotSolverTest_EXTRAPOLATE)
		s := check.StillSpeed(sst.Model.DistanceFor_double_double(right+off, ShotSolverTest_EXTRAPOLATE))
		jrt.Assert_assertTrue_boolean(check.ToHeight(s, sst.Solver.Heading, vx, vy, check.AimZ))
		jrt.Assert_assertEquals_String_double_double_double("off "+jrt.Str_double(off), ((check.X-gx)*gx+(check.Y-gy)*gy)/g, miss, 1e-6)
		sideways := ((check.X-gx)*(-gy) + (check.Y-gy)*gx) / g
		// moving robot: a speed error also shifts it sideways (flight time), but far less than along the line
		jrt.Assert_assertTrue_String_boolean("off "+jrt.Str_double(off)+" sideways "+jrt.Str_double(sideways)+" vs miss "+jrt.Str_double(miss), math.Abs(sideways) <= 0.25*math.Abs(miss)+0.05)
		if off > 0 {
			jrt.Assert_assertTrue_String_boolean("off "+jrt.Str_double(off)+" should be long: "+jrt.Str_double(miss), miss > 0)
		}
		if off < 0 {
			jrt.Assert_assertTrue_String_boolean("off "+jrt.Str_double(off)+" should be short: "+jrt.Str_double(miss), miss < 0)
		}
	}
	jrt.Assert_assertTrue_boolean(math.Abs(sst.Solver.MissInches(gx, gy, vx, vy, right, ShotSolverTest_EXTRAPOLATE)) < 0.01)
	jrt.Assert_assertTrue_boolean(math.Abs(sst.Solver.MissInches(gx, gy, vx, vy, right+40, ShotSolverTest_EXTRAPOLATE)) > robot.ShooterConstants_SHOT_MISS_TOLERANCE_INCHES)
}

func (sst *ShotSolverTest) StillShotIsThePlainFit() {
	sst.Solver.EquivalentDistance(50, 0, 0, 0)
	miss := sst.Solver.MissInches(50, 0, 0, 0, sst.Model.Velocity(ShotSolverTest_D, ShotSolverTest_V, 1, ShotSolverTest_EXTRAPOLATE, 50), ShotSolverTest_EXTRAPOLATE)
	jrt.Assert_assertEquals_double_double_double(0, miss, 1e-4)
	jrt.Assert_assertTrue_boolean(jrt.Double_isNaN(sst.Solver.MissInches(50, 0, 0, 0, 5000, ShotSolverTest_EXTRAPOLATE)))
}

func (sst *ShotSolverTest) PhysicsOffIsTheOldDragFreeArc() {
	robot.ShooterConstants_SHOT_PHYSICS = false
	f := robot.NewBallFlight()
	th := jrt.Math_toRadians(robot.ShooterConstants_SHOT_LAUNCH_ANGLE_DEGREES)
	rise, g := robot.ShooterConstants_SHOT_RISE_INCHES, robot.BallFlight_G
	for d := 36.0; d <= 80; d += 4 {
		t := math.Sqrt(2 * (d*jrt.Math_tan(th) - rise) / g)
		speed := d / t / jrt.Math_cos(th)
		jrt.Assert_assertEquals_String_double_double_double("time at "+jrt.Str_double(d), t, f.StillTime(d), 1e-3)
		jrt.Assert_assertEquals_String_double_double_double("speed at "+jrt.Str_double(d), speed, f.StillSpeed(d), 0.1)
	}
}

func (sst *ShotSolverTest) DragSlowsItAndBackspinHoldsItUp() {
	robot.ShooterConstants_SHOT_LIFT_MAX = 0
	robot.ShooterConstants_SHOT_DRAG_COEFF = 0
	none := robot.NewBallFlight()
	robot.ShooterConstants_SHOT_DRAG_COEFF = sst.DragBefore
	drag := robot.NewBallFlight()
	robot.ShooterConstants_SHOT_LIFT_MAX = sst.LiftBefore
	both := robot.NewBallFlight()
	d := 50.0
	jrt.Assert_assertTrue_String_boolean(jrt.Str_double(drag.StillSpeed(d))+" vs "+jrt.Str_double(none.StillSpeed(d)), drag.StillSpeed(d) > none.StillSpeed(d)+1)
	jrt.Assert_assertTrue_String_boolean(jrt.Str_double(both.StillSpeed(d))+" vs "+jrt.Str_double(drag.StillSpeed(d)), both.StillSpeed(d) > drag.StillSpeed(d)+1)
	jrt.Assert_assertTrue_String_boolean(jrt.Str_double(both.StillTime(d))+" vs "+jrt.Str_double(drag.StillTime(d)), both.StillTime(d) > drag.StillTime(d))
	jrt.Assert_assertTrue_String_boolean(jrt.Str_double(drag.StillTime(d))+" vs "+jrt.Str_double(none.StillTime(d)), drag.StillTime(d) > none.StillTime(d))
	robot.ShooterConstants_SHOT_PHYSICS = false
	plain := sst.Solver.EquivalentDistance(d, 0, 0, 40)
	robot.ShooterConstants_SHOT_PHYSICS = true
	real_ := sst.Solver.EquivalentDistance(d, 0, 0, 40)
	jrt.Assert_assertTrue_String_boolean(jrt.Str_double(plain)+" vs "+jrt.Str_double(real_), math.Abs(plain-real_) > 0.2)
}

func (sst *ShotSolverTest) StillShotsFrom24To90AreAtTheAimHeight() {
	f := robot.NewBallFlight()
	check := robot.NewBallFlight()
	for d := 24.0; d <= 90; d += 0.75 {
		speed := f.StillSpeed(d)
		jrt.Assert_assertTrue_String_boolean("no shot at "+jrt.Str_double(d), check.HeightAt(speed, d))
		jrt.Assert_assertEquals_String_double_double_double("height at "+jrt.Str_double(d), check.AimZ, check.Z, 0.03)
		jrt.Assert_assertEquals_String_double_double_double("distance back at "+jrt.Str_double(d), d, f.StillDistance_double_double(speed, d), 0.6)
	}
	// U shaped: closer than the slowest shot it needs more speed again, and comes in rising
	jrt.Assert_assertTrue_boolean(f.StillSpeed(24) > f.SlowestSpeed+2)
	jrt.Assert_assertTrue_boolean(f.StillSpeed(40) > f.SlowestSpeed+2)
	jrt.Assert_assertTrue_boolean(f.StillEntry(24) > robot.CellGeometry_STEEP_RISE_DEGREES)
	jrt.Assert_assertTrue_boolean(f.StillEntry(45) < -30)
	both := f.StillSpeed(25)
	jrt.Assert_assertEquals_double_double_double(25, f.StillDistance_double_double(both, 25), 0.1)
	jrt.Assert_assertTrue_boolean(f.StillDistance_double_double(both, 40) > 30)
	jrt.Assert_assertTrue_boolean(f.StillDistance_double(both) > 30)
}

func (sst *ShotSolverTest) CloseShotMissIsHeightAtTheGoal() {
	f := robot.NewBallFlight()
	d, v := jrt.NewArrayList[jrt.Double](), jrt.NewArrayList[jrt.Double]()
	for x := 24.0; x <= 30; x += 1.5 {
		d.Add(jrt.Double_valueOf(x))
		v.Add(jrt.Double_valueOf(7 * f.StillSpeed(x)))
	}
	sst.Model.Velocity(d, v, 3, ShotSolverTest_EXTRAPOLATE, 26)
	robot.ShooterConstants_SOTM_ENABLED = false
	jrt.Assert_assertEquals_double_double_double(26, sst.Solver.EquivalentDistance(26, 0, 0, 0), 1e-9)
	right := sst.Model.Velocity(d, v, 3, ShotSolverTest_EXTRAPOLATE, 26)
	jrt.Assert_assertEquals_double_double_double(0, sst.Solver.MissInches(26, 0, 0, 0, right, ShotSolverTest_EXTRAPOLATE), 0.5)
}

// numbers from bb field window: entries near the peak and rising
func (sst *ShotSolverTest) CellGeometryMatchesTheToolUpClose() {
	exit := robot.CellGeometry_aimZ() - 49.02
	cases := [][]float64{{0, 26, 0.0495, 0.0417}, {0, 30, 0.0600, 0.0440}, {20, 25, 0.0629, 0.0372}, {0, 45, 0.0516, 0.0387}}
	for _, c := range cases {
		g := robot.NewCellGeometry()
		jrt.Assert_assertTrue_boolean(g.Update(59.25, 87.47, true, 59.25-c[0], 87.47+c[1], exit, 72))
		jrt.Assert_assertEquals_double_double_double(c[2], g.Slow, 0.001)
		jrt.Assert_assertEquals_double_double_double(c[3], g.Fast, 0.001)
		jrt.Assert_assertEquals_Object_Object(c[1] == 26 && c[0] == 0, g.SteepRise)
	}
}

func runShotSolverTest(t *testing.T, name string, test func(*ShotSolverTest)) {
	t.Helper()
	jrt.RunTest(t, "ShotSolverTest."+name, func(r *jrt.TestRun) {
		c := NewShotSolverTest()
		r.Before(c.SetUp)
		r.After(c.Restore)
		r.Test(func() { test(c) })
	})
}

func TestShotSolverTest_missMatchesWhereTheBallReallyComesDown(t *testing.T) {
	runShotSolverTest(t, "missMatchesWhereTheBallReallyComesDown", (*ShotSolverTest).MissMatchesWhereTheBallReallyComesDown)
}

func TestShotSolverTest_cellGeometryMatchesTheToolUpClose(t *testing.T) {
	runShotSolverTest(t, "cellGeometryMatchesTheToolUpClose", (*ShotSolverTest).CellGeometryMatchesTheToolUpClose)
}

func TestShotSolverTest_movingShotsComeDownOnTheGoal(t *testing.T) {
	runShotSolverTest(t, "movingShotsComeDownOnTheGoal", (*ShotSolverTest).MovingShotsComeDownOnTheGoal)
}

func TestShotSolverTest_flywheelSpeedFollowsTheMotion(t *testing.T) {
	runShotSolverTest(t, "flywheelSpeedFollowsTheMotion", (*ShotSolverTest).FlywheelSpeedFollowsTheMotion)
}

func TestShotSolverTest_stillShotsAreAtTheAimHeightAtTheRobotsHood(t *testing.T) {
	runShotSolverTest(t, "stillShotsAreAtTheAimHeightAtTheRobotsHood", (*ShotSolverTest).StillShotsAreAtTheAimHeightAtTheRobotsHood)
}

func TestShotSolverTest_dragSlowsItAndBackspinHoldsItUp(t *testing.T) {
	runShotSolverTest(t, "dragSlowsItAndBackspinHoldsItUp", (*ShotSolverTest).DragSlowsItAndBackspinHoldsItUp)
}

func TestShotSolverTest_stillShotsFrom24To90AreAtTheAimHeight(t *testing.T) {
	runShotSolverTest(t, "stillShotsFrom24To90AreAtTheAimHeight", (*ShotSolverTest).StillShotsFrom24To90AreAtTheAimHeight)
}

func TestShotSolverTest_closeShotMissIsHeightAtTheGoal(t *testing.T) {
	runShotSolverTest(t, "closeShotMissIsHeightAtTheGoal", (*ShotSolverTest).CloseShotMissIsHeightAtTheGoal)
}

func TestShotSolverTest_physicsOffIsTheOldDragFreeArc(t *testing.T) {
	runShotSolverTest(t, "physicsOffIsTheOldDragFreeArc", (*ShotSolverTest).PhysicsOffIsTheOldDragFreeArc)
}

func TestShotSolverTest_theTableAgreesWithTheBallsAtTheRobotsHood(t *testing.T) {
	runShotSolverTest(t, "theTableAgreesWithTheBallsAtTheRobotsHood", (*ShotSolverTest).TheTableAgreesWithTheBallsAtTheRobotsHood)
}

func TestShotSolverTest_movingShotsGoThroughTheGoalAtTheRobotsHood(t *testing.T) {
	runShotSolverTest(t, "movingShotsGoThroughTheGoalAtTheRobotsHood", (*ShotSolverTest).MovingShotsGoThroughTheGoalAtTheRobotsHood)
}

func TestShotSolverTest_stillShotIsThePlainFit(t *testing.T) {
	runShotSolverTest(t, "stillShotIsThePlainFit", (*ShotSolverTest).StillShotIsThePlainFit)
}
