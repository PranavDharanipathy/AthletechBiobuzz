package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

type ShotTuneEngineTest struct {
	Now float64
}

func NewShotTuneEngineTest() *ShotTuneEngineTest { return &ShotTuneEngineTest{} }

var ShotTuneEngineTest_TABLE = []float64{33, 36, 39, 42, 45, 48, 51, 54, 57, 60, 63, 66, 69, 72}

func ShotTuneEngineTest_engine() *robot.ShotTuneEngine {
	return robot.NewShotTuneEngine(robot.NewShotTableFit(), ShotTuneEngineTest_TABLE)
}

// press, one contact per ball at `wheel` (NaN: none seen), let go, wait
func (stet *ShotTuneEngineTest) Shoot(e *robot.ShotTuneEngine, distance, wheel float64) {
	target := e.Speed(distance)
	e.Trigger(stet.Now, true, distance, target, true)
	if wheel == wheel {
		for range robot.ShotTuneEngine_BALLS {
			e.Contact(wheel)
		}
	}
	stet.Now += 1.5
	e.Trigger(stet.Now, true, distance, target, true)
	e.Trigger(stet.Now, false, distance, target, true)
	stet.Now += 1
	e.Trigger(stet.Now, false, distance, target, true)
}

func (stet *ShotTuneEngineTest) AsksForTheStationsAndRejectsOtherSpots() {
	e := ShotTuneEngineTest_engine()
	jrt.Assert_assertEquals_double_double_double(45, e.Wanted(), 0)
	jrt.Assert_assertTrue_boolean(jrt.String_startsWith_String(e.Instruction(51.2, true, true, 0, 0, 20), "DRIVE TO 45 in: now 51.2, go 6 in closer"))
	jrt.Assert_assertTrue_boolean(jrt.String_contains(e.Instruction(39, true, true, 0, 0, 20), "farther"))
	jrt.Assert_assertEquals_Object_Object("STOP the robot", e.Instruction(45, false, true, 0, 0, 20))
	jrt.Assert_assertTrue_boolean(jrt.String_startsWith_String(e.Instruction(45, true, true, 1400, 1480, 20), "WAIT: wheel"))
	jrt.Assert_assertTrue_boolean(jrt.String_startsWith_String(e.Instruction(48.9, true, true, 1480, 1480, 20), "LOAD 4"))
	stet.Shoot(e, 51.2, 1500)
	jrt.Assert_assertEquals_Object_Object(robot.ShotTuneEngine_Step_WAIT, e.Step())
	jrt.Assert_assertTrue_boolean(jrt.String_startsWith_String(e.Note(), "NOT COUNTED"))
	jrt.Assert_assertFalse_boolean(e.Submit(4, 0, 0, 0, 0))
}

func (stet *ShotTuneEngineTest) CountsNeedFourBallsAndKeepTheContactSpeed() {
	e := ShotTuneEngineTest_engine()
	target := e.Speed(46)
	stet.Shoot(e, 46, target-40)
	jrt.Assert_assertEquals_Object_Object(robot.ShotTuneEngine_Step_COUNT, e.Step())
	jrt.Assert_assertFalse_boolean(e.Submit(1, 1, 1, 0, 0))
	jrt.Assert_assertTrue_boolean(e.Submit(2, 2, 0, 0, 0))
	jrt.Assert_assertEquals_double_double_double(target-40, e.Bursts().Get(0).Wheel, 1e-9)
	jrt.Assert_assertEquals_double_double_double(46, e.Bursts().Get(0).Distance, 0)
	unseen := e.Speed(46)
	stet.Shoot(e, 46, jrt.Double_NaN)
	jrt.Assert_assertTrue_boolean(e.Submit(3, 1, 0, 0, 0))
	jrt.Assert_assertEquals_double_double_double(unseen, e.Bursts().Get(1).Wheel, 1e-9)
}

func (stet *ShotTuneEngineTest) WideAndStayedBallsNeverMoveTheSpeed() {
	e := ShotTuneEngineTest_engine()
	before := e.Speed(45)
	for range 3 {
		stet.Shoot(e, 45, before)
		jrt.Assert_assertTrue_boolean(e.Submit(0, 0, 0, 2, 2))
	}
	jrt.Assert_assertEquals_double_double_double(before, e.Speed(45), 1e-9)
	jrt.Assert_assertEquals_long_long(0, int64(e.StationBursts()))
	jrt.Assert_assertEquals_double_double_double(45, e.Wanted(), 0)
}

func (stet *ShotTuneEngineTest) EightBurstsWithNothingInFailsPlainly() {
	e := ShotTuneEngineTest_engine()
	for range robot.ShotTuneEngine_MAX_BURSTS {
		jrt.Assert_assertEquals_Object_Object(robot.ShotTuneEngine_Phase_STATION, e.Phase())
		stet.Shoot(e, 45, e.Speed(45))
		jrt.Assert_assertTrue_boolean(e.Submit(0, 4, 0, 0, 0))
	}
	jrt.Assert_assertEquals_Object_Object(robot.ShotTuneEngine_Phase_FAILED, e.Phase())
	jrt.Assert_assertTrue_boolean(jrt.String_startsWith_String(e.Instruction(45, true, true, 0, 0, 20), "FAILED"))
	jrt.Assert_assertNull_Object(e.Table())
	jrt.Assert_assertEquals_Object_Object("false", e.Result("").Get("valid"))
	jrt.Assert_assertTrue_boolean(e.Undo())
	jrt.Assert_assertEquals_Object_Object(robot.ShotTuneEngine_Phase_STATION, e.Phase())
}

// stations go in, then nothing does
func (stet *ShotTuneEngineTest) ATableThatMissesTheCheckIsNeverValid() {
	e := ShotTuneEngineTest_engine()
	var total int32
	for {
		ok := e.Phase() != robot.ShotTuneEngine_Phase_FAILED
		if ok {
			at := total
			total++
			ok = at < 40
		}
		if !(ok) {
			break
		}
		stet.Shoot(e, e.Wanted(), e.Speed(e.Wanted()))
		var v bool
		if e.StationsDone() {
			v = e.Submit(0, 2, 2, 0, 0)
		} else {
			v = e.Submit(4, 0, 0, 0, 0)
		}
		jrt.Assert_assertTrue_boolean(v)
	}
	jrt.Assert_assertEquals_Object_Object(robot.ShotTuneEngine_Phase_FAILED, e.Phase())
	jrt.Assert_assertTrue_String_boolean(e.Failure(), jrt.String_contains(e.Failure(), "missed the check"))
	jrt.Assert_assertEquals_Object_Object("false", e.Result("").Get("valid"))
	jrt.Assert_assertNull_Object(e.Table())
}

func (stet *ShotTuneEngineTest) ShotsTheFitCannotUseAreRefusedBeforeCounting() {
	e := ShotTuneEngineTest_engine()
	for e.Wanted() != 33 {
		stet.Shoot(e, e.Wanted(), e.Speed(e.Wanted()))
		jrt.Assert_assertTrue_boolean(e.Submit(4, 0, 0, 0, 0))
	}
	jrt.Assert_assertFalse_boolean(e.InRange(30.5))
	jrt.Assert_assertTrue_boolean(e.InRange(32))
	stet.Shoot(e, 30.5, 1450)
	jrt.Assert_assertEquals_Object_Object(robot.ShotTuneEngine_Step_WAIT, e.Step())
}

// a robot whose ball flight isn't the fit's: other drag, lift, mass, exit height, distance and wheel-to-ball law, slower later balls
type ShotTuneEngineTest_OtherRobot struct {
	Random                                                *jrt.Random
	Angle, Gain, Exit, Drag, Lift, Mass, Exponent, Offset float64
}

func NewShotTuneEngineTest_OtherRobot(seed int64) *ShotTuneEngineTest_OtherRobot {
	o := &ShotTuneEngineTest_OtherRobot{Random: jrt.NewRandom(seed * (-7046029254386353131))}
	o.Random.NextDouble()
	o.Angle = 60 + 16*o.Random.NextDouble()
	o.Gain = 0.42 + 0.11*o.Random.NextDouble()
	o.Exit = 10.24 + 2.7*jrt.Math_cos(jrt.Math_toRadians(o.Angle)) + o.Spread(0.7)
	o.Drag = 0.5 * (1 + o.Spread(0.3))
	o.Lift = 0.35 + o.Spread(0.15)
	o.Mass = 14 + 16*o.Random.NextDouble()
	o.Exponent = 1 + o.Spread(0.07)
	o.Offset = 1.5 * o.Random.NextGaussian()
	return o
}

func (o *ShotTuneEngineTest_OtherRobot) Spread(half float64) float64 {
	return half * (2*o.Random.NextDouble() - 1)
}

// -1 short / low, 0 in, 1 long / high. Own midpoint integrator, not BallFlight
func (o *ShotTuneEngineTest_OtherRobot) Fly(wheel, distance float64) int32 {
	speed := o.Gain * 2 * jrt.Math_PI * 1.4173228346456694 / 28 * 1500 * jrt.Math_pow(wheel/1500, o.Exponent)
	k, h := 0.5*1.2*jrt.Math_PI*jrt.Math_pow(0.035559999999999994, 2)/(o.Mass/1000)*0.0254, 0.005
	x, z, vx, vz := 0.0, o.Exit, speed*jrt.Math_cos(jrt.Math_toRadians(o.Angle)), speed*jrt.Math_sin(jrt.Math_toRadians(o.Angle))
	cos := jrt.Math_cos(jrt.Math_toRadians(30))
	sin := 0.5
	lipX, spin := distance+o.Offset-7.61*sin, 0.8*speed
	before := (lipX-x)*cos + (z-53.5)*sin
	for t := 0.0; t < 3 && z > 0; t += h {
		ax, az := o.AccelX(vx, vz, k, spin), o.AccelZ(vx, vz, k, spin)
		mx, mz, ox, oz := vx+0.5*h*ax, vz+0.5*h*az, x, z
		x += h * mx
		z += h * mz
		vx += h * o.AccelX(mx, mz, k, spin)
		vz += h * o.AccelZ(mx, mz, k, spin)
		after := (lipX-x)*cos + (z-53.5)*sin
		if before > 0 && after <= 0 {
			f := before / (before - after)
			px, pz := ox+f*(x-ox), oz+f*(z-oz)
			up, into := (px-lipX)*sin+(pz-53.5)*cos, vx*cos-vz*sin
			if up*into < 1.4*jrt.Math_hypot(vx, vz) {
				return -1
			}
			return either[int32]((14-up)*10/jrt.Math_hypot(10, 6.39) < 1.4, 1, 0)
		}
		before = after
	}
	return -1
}

func (o *ShotTuneEngineTest_OtherRobot) Lifted(v, k, spin float64) float64 {
	return k * o.Lift * (1 - jrt.Math_exp(-spin/v/0.3)) * v
}

func (o *ShotTuneEngineTest_OtherRobot) AccelX(vx, vz, k, spin float64) float64 {
	v := jrt.Math_hypot(vx, vz) + 1e-9
	return -k*o.Drag*v*vx - o.Lifted(v, k, spin)*vz
}

func (o *ShotTuneEngineTest_OtherRobot) AccelZ(vx, vz, k, spin float64) float64 {
	v := jrt.Math_hypot(vx, vz) + 1e-9
	return -386.09 - k*o.Drag*v*vz + o.Lifted(v, k, spin)*vx
}

func (o *ShotTuneEngineTest_OtherRobot) Chance(wheel, distance float64) float64 {
	in, total := 0.0, 0.0
	for s := -2.5; s <= 2.5; s += 0.5 {
		p := jrt.Math_exp(-0.5 * s * s)
		total += p
		if o.Fly(wheel+s*jrt.Math_hypot(0.01*wheel, 13.4), distance) == 0 {
			in += p
		}
	}
	return in / total
}

// one whole session. swapped = the person calls every short ball long and the other way round
func (stet *ShotTuneEngineTest) Play(e *robot.ShotTuneEngine, robot_ *ShotTuneEngineTest_OtherRobot, swapped bool) {
	r := robot_.Random
	for burst := int32(0); burst < 60 && e.Phase() != robot.ShotTuneEngine_Phase_DONE && e.Phase() != robot.ShotTuneEngine_Phase_FAILED; burst++ {
		distance := e.Wanted() + 3*r.NextDouble() - 1.5
		target := e.Speed(distance)
		counts := make([]int32, 3)
		e.Trigger(stet.Now, true, distance, target, true)
		for ball := range robot.ShotTuneEngine_BALLS {
			v2 := target + 12*r.NextGaussian()
			var v float64
			if ball > 0 {
				v = 50 * r.NextDouble()
			}
			wheel := v2 - v
			e.Contact(wheel + 8*r.NextGaussian())
			where := robot_.Fly(wheel*(1+0.01*r.NextGaussian()), distance)
			if r.NextDouble() < 0.04 {
				where = either[int32](where == 0, 1, 0)
			}
			counts[either(swapped, -where, where)+1]++
		}
		stet.Now += 1
		e.Trigger(stet.Now, false, distance, target, true)
		stet.Now += 1
		e.Trigger(stet.Now, false, distance, target, true)
		jrt.Assert_assertTrue_boolean(e.Submit(counts[1], counts[0], counts[2], 0, 0))
	}
}

func (stet *ShotTuneEngineTest) RobotsWithOtherPhysicsGetAGoodTable() {
	robots, done, good := int32(100), int32(0), int32(0)
	for _, worst := range atOnce(int(robots), func(i int32) float64 {
		robot_ := NewShotTuneEngineTest_OtherRobot(int64(i + 1))
		e := ShotTuneEngineTest_engine()
		NewShotTuneEngineTest().Play(e, robot_, false)
		if e.Phase() != robot.ShotTuneEngine_Phase_DONE {
			return jrt.Double_NaN
		}
		worst := 1.0
		for k := 0; k < len(e.Table()); k++ {
			d := e.TableDistances()[k]
			if d >= 36 && d <= 66 {
				worst = fmin(worst, robot_.Chance(e.Table()[k], d))
			}
		}
		return worst
	}) {
		if worst != worst {
			continue
		}
		done++
		if worst >= 0.75 {
			good++
		}
	}
	jrt.System_out.Println_String("ShotTuneEngine, other physics: done " + jrt.Str_int(done) + ", good " + jrt.Str_int(good) + " of " + jrt.Str_int(robots))
	jrt.Assert_assertTrue_String_boolean("done "+jrt.Str_int(done), done >= 90)
	jrt.Assert_assertTrue_String_boolean("good "+jrt.Str_int(good), good >= 80)
}

func (stet *ShotTuneEngineTest) SwappedShortAndLongRarelyGetsThrough() {
	var valid int32
	for _, said := range atOnce(60, func(i int32) string {
		e := ShotTuneEngineTest_engine()
		NewShotTuneEngineTest().Play(e, NewShotTuneEngineTest_OtherRobot(int64(i+1)), true)
		return e.Result("").Get("valid")
	}) {
		if "true" == said {
			valid++
		}
	}
	jrt.Assert_assertTrue_String_boolean("valid "+jrt.Str_int(valid), valid <= 6)
}

func (stet *ShotTuneEngineTest) ThreeStationsThenVerifyGiveATable() {
	e := ShotTuneEngineTest_engine()
	prior := robot.NewShotTableFit()
	var total int32
	for e.Phase() != robot.ShotTuneEngine_Phase_DONE && total < 30 {
		d := e.Wanted()
		truth := 1.04 * prior.Velocity(d)
		wheel := e.Speed(d)
		jrt.Assert_assertEquals_Object_Object("false", e.Result("").Get("valid"))
		jrt.Assert_assertFalse_boolean(jrt.String_isEmpty(e.Result("").Get("failure")))
		stet.Shoot(e, d, wheel)
		low, high := wheel < 0.975*truth, wheel > 1.025*truth
		jrt.Assert_assertTrue_boolean(e.Submit(either[int32](low || high, 0, 4), either[int32](low, 4, 0), either[int32](high, 4, 0), 0, 0))
		total++
	}
	jrt.Assert_assertEquals_Object_Object(robot.ShotTuneEngine_Phase_DONE, e.Phase())
	jrt.Assert_assertEquals_long_long(12, int64(e.VerifyBalls()))
	jrt.Assert_assertNotNull(e.Table())
	r := e.Result("run1")
	jrt.Assert_assertEquals_Object_Object("two_motor_1_2", r.Get("shooter"))
	jrt.Assert_assertEquals_Object_Object("shots", r.Get("kind"))
	jrt.Assert_assertEquals_Object_Object("true", r.Get("valid"))
	jrt.Assert_assertEquals_Object_Object("run1", r.Get("wheel_run"))
	jrt.Assert_assertEquals_Object_Object("45.0,66.0,33.0", r.Get("stations"))
	jrt.Assert_assertEquals_long_long(int64(len(ShotTuneEngineTest_TABLE)), int64(len(jrt.String_split_String(r.Get("velocities"), ","))))
	jrt.Assert_assertEquals_long_long(int64(total), int64(len(jrt.String_split_String(r.Get("shots"), ";"))))
}

func runShotTuneEngineTest(t *testing.T, name string, test func(*ShotTuneEngineTest)) {
	t.Helper()
	jrt.RunTest(t, "ShotTuneEngineTest."+name, func(r *jrt.TestRun) {
		c := NewShotTuneEngineTest()
		r.Test(func() { test(c) })
	})
}

func TestShotTuneEngineTest_asksForTheStationsAndRejectsOtherSpots(t *testing.T) {
	runShotTuneEngineTest(t, "asksForTheStationsAndRejectsOtherSpots", (*ShotTuneEngineTest).AsksForTheStationsAndRejectsOtherSpots)
}

func TestShotTuneEngineTest_eightBurstsWithNothingInFailsPlainly(t *testing.T) {
	runShotTuneEngineTest(t, "eightBurstsWithNothingInFailsPlainly", (*ShotTuneEngineTest).EightBurstsWithNothingInFailsPlainly)
}

func TestShotTuneEngineTest_robotsWithOtherPhysicsGetAGoodTable(t *testing.T) {
	runShotTuneEngineTest(t, "robotsWithOtherPhysicsGetAGoodTable", (*ShotTuneEngineTest).RobotsWithOtherPhysicsGetAGoodTable)
}

func TestShotTuneEngineTest_wideAndStayedBallsNeverMoveTheSpeed(t *testing.T) {
	runShotTuneEngineTest(t, "wideAndStayedBallsNeverMoveTheSpeed", (*ShotTuneEngineTest).WideAndStayedBallsNeverMoveTheSpeed)
}

func TestShotTuneEngineTest_aTableThatMissesTheCheckIsNeverValid(t *testing.T) {
	runShotTuneEngineTest(t, "aTableThatMissesTheCheckIsNeverValid", (*ShotTuneEngineTest).ATableThatMissesTheCheckIsNeverValid)
}

func TestShotTuneEngineTest_countsNeedFourBallsAndKeepTheContactSpeed(t *testing.T) {
	runShotTuneEngineTest(t, "countsNeedFourBallsAndKeepTheContactSpeed", (*ShotTuneEngineTest).CountsNeedFourBallsAndKeepTheContactSpeed)
}

func TestShotTuneEngineTest_shotsTheFitCannotUseAreRefusedBeforeCounting(t *testing.T) {
	runShotTuneEngineTest(t, "shotsTheFitCannotUseAreRefusedBeforeCounting", (*ShotTuneEngineTest).ShotsTheFitCannotUseAreRefusedBeforeCounting)
}

func TestShotTuneEngineTest_swappedShortAndLongRarelyGetsThrough(t *testing.T) {
	runShotTuneEngineTest(t, "swappedShortAndLongRarelyGetsThrough", (*ShotTuneEngineTest).SwappedShortAndLongRarelyGetsThrough)
}

func TestShotTuneEngineTest_threeStationsThenVerifyGiveATable(t *testing.T) {
	runShotTuneEngineTest(t, "threeStationsThenVerifyGiveATable", (*ShotTuneEngineTest).ThreeStationsThenVerifyGiveATable)
}
