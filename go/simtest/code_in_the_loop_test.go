package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
	"biobuzz/sim/simcode"
)

type CodeInTheLoopTest struct {
	Dir *jrt.Path
	Db  *sim.ProfileDb
	Ctx *sim.SimContext
}

func NewCodeInTheLoopTest() *CodeInTheLoopTest { return &CodeInTheLoopTest{} }

func (c *CodeInTheLoopTest) Open() {
	c.Dir = jrt.Files_createTempDirectory("code-loop-test")
	c.Db = sim.ProfileDb_open(c.Dir.Resolve_String("p.db"))
	sim.MeasuredPlant_writeTo(c.Db, false)
	c.Db.FillExamples()
	c.Ctx = sim.NewSimContext(c.Db, c.Dir, false, false, 1, 10, jrt.NewPrintStream_OutputStream(jrt.NewByteArrayOutputStream()), "test")
	c.Ctx.Args = sim.NewArgs([]string{"--loop-ms", "15"})
}

func (c *CodeInTheLoopTest) Close() {
	c.Db.Close()
}

func (c *CodeInTheLoopTest) MatchAimNeverRunsPastTheTravel() {
	s := simcode.TurretScenario_setup(sim.NewRobotParams(c.Db), c.Ctx)
	s.Plant = TurretPlants_params_double_double(1, 1)
	for range atOnce(len(simcode.TurretScenario_MATCH_SPINS), func(i int32) bool {
		spin := simcode.TurretScenario_MATCH_SPINS[i]
		m := simcode.TurretScenario_matchSpin(s, simcode.TurretScenario_controller(s, nil), spin, 30, 4)
		jrt.Assert_assertTrue_String_boolean(jrt.Str_double(spin)+" rad/s travel "+jrt.Str_double(m.MaxTravelDeg)+", past an end "+jrt.Str_double(m.PastEndDeg), m.PastEndDeg < robot.TurretConstants_TURRET_HARD_LIMIT_MARGIN_DEGREES)
		jrt.Assert_assertTrue_String_boolean(jrt.Str_double(spin)+" rad/s swings "+jrt.Str_int(m.Swings), m.Swings >= 2)
		return true
	}) {
	}
}

func (c *CodeInTheLoopTest) MatchAimUsesTheWholeTravel() {
	s := simcode.TurretScenario_setup(sim.NewRobotParams(c.Db), c.Ctx)
	s.Plant = TurretPlants_params_double_double(1, 1)
	spins := []float64{1.5, 3}
	for range atOnce(len(spins), func(i int32) bool {
		spin := spins[i]
		m := simcode.TurretScenario_matchSpin(s, simcode.TurretScenario_controller(s, nil), spin, 30, 4)
		jrt.Assert_assertTrue_String_boolean(jrt.Str_double(spin)+" rad/s first swing at "+jrt.Str_double(m.FirstSwingDeg)+" of the "+jrt.Str_double(m.FirstSwingEndDeg)+" end", m.FirstSwingDeg > m.FirstSwingEndDeg-10)
		return true
	}) {
	}
}

func (c *CodeInTheLoopTest) AutotunerStopsOnAJammedTurret() {
	s := simcode.TurretScenario_setup(sim.NewRobotParams(c.Db), c.Ctx)
	jammed := sim.NewCrServoTurret(s.Plant, 1)
	jammed.Jammed = true
	e := simcode.TurretScenario_autotune(s, jammed, 60, 2)
	jrt.Assert_assertTrue_boolean(e.IsFaulted())
	jrt.Assert_assertTrue_boolean(math.Abs(jammed.Position())/s.Tpd < 0.1)
}

func (c *CodeInTheLoopTest) RobotFlywheelCodeSpinsUpAndHoldsSpeed() {
	s := simcode.FlywheelCodeScenario_setup(sim.NewRobotParams(c.Db), c.Ctx)
	r := simcode.FlywheelCodeScenario_spinUp(s, robot.ShooterConstants_FLYWHEEL_DEFAULT_SHOOT_VELOCITY, s.BatteryVolts, nil, 1)
	jrt.Assert_assertTrue_String_boolean("never settled", jrt.Double_isFinite(r.SettleS))
	jrt.Assert_assertTrue_String_boolean("overshoot "+jrt.Str_double(r.Overshoot), r.Overshoot < 100)
	jrt.Assert_assertTrue_String_boolean("ripple "+jrt.Str_double(r.RippleRms), r.RippleRms < 30)
	b := simcode.FlywheelCodeScenario_burst(s, robot.ShooterConstants_FLYWHEEL_DEFAULT_SHOOT_VELOCITY, s.BatteryVolts, false, nil, 1)
	jrt.Assert_assertEquals_long_long(int64(s.Balls), int64(b.ExitSpeeds.Size()))
	now := float64(jrt.System_nanoTime()) * 1e-9
	jrt.Assert_assertEquals_String_double_double_double("the sim gave the robot clock back", now, robot.Clock_seconds(), 1)
}

// balls hit 0.24 s after the blocker opens, then every 0.34 s (match logs): the flywheel learns that, and a push just before each
// one makes its dip smaller
func (c *CodeInTheLoopTest) FlywheelExpectsTheBall() {
	s := simcode.FlywheelCodeScenario_setup(sim.NewRobotParams(c.Db), c.Ctx)
	// the example ball is light: about the robot's real dip instead (~100, logs 2028-05-15; 80-100 in bursts of 2028-06). x9 was that until the Sim's wheel
	// and battery were measured, then 250 ticks/s with the power at its end, where nothing can help
	s.BallMass *= 4.5
	without := CodeInTheLoopTest_dip(s, 0)
	with := CodeInTheLoopTest_dip(s, 2)
	jrt.Assert_assertEquals_String_double_double_double("the dip isn't the robot's", 100, without, 20)
	jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "FLYWHEEL dip after each ball: %.1f ticks/s without the pre-kick, %.1f with 2 V%n", without, with)
	jrt.Assert_assertTrue_String_boolean("pre-kick helps: "+jrt.Str_double(with)+" vs "+jrt.Str_double(without), with < without)
}

func CodeInTheLoopTest_dip(s *simcode.FlywheelCodeScenario_Setup, preKick float64) float64 {
	target, sum := robot.ShooterConstants_FLYWHEEL_DEFAULT_SHOOT_VELOCITY, 0.0
	var n int32
	func() {
		rig := simcode.NewFlywheelCodeScenario_Rig(s, s.BatteryVolts, 3)
		defer rig.Close()
		rig.Code.SetVelocity(target, true)
		rig.Code.PreKickVolts = preKick
		rig.Code.FirstContactSeconds = 0.4
		rig.Code.BallIntervalSeconds = 0.5
		for rig.T < 3 {
			rig.Tick()
		}
		for burst := range int32(4) {
			open, watchUntil, low := rig.T, -1.0, jrt.Double_NaN
			contacts := []float64{open + 0.24, open + 0.58, open + 0.92, open + 1.26}
			var next int32
			for rig.T < open+1.6 {
				if rig.Tick() {
					rig.Code.SetFeeding(rig.T < open+1.4)
				}
				if rig.T < watchUntil {
					low = fmin(low, rig.TicksPerSecond())
				} else if low == low {
					if burst > 0 {
						sum += target - low
						n++
					}
					low = jrt.Double_NaN
				}
				if next < int32(len(contacts)) && rig.T >= contacts[next] {
					rig.Fire()
					next++
					watchUntil = rig.T + 0.15
					low = rig.TicksPerSecond()
				}
			}
			for rig.T < open+4 {
				if rig.Tick() {
					rig.Code.SetFeeding(false)
				}
			}
		}
		jrt.Assert_assertEquals_String_double_double_double("learned first contact", 0.24, rig.Code.FirstContactSeconds, 0.05)
		jrt.Assert_assertEquals_String_double_double_double("learned ball interval", 0.34, rig.Code.BallIntervalSeconds, 0.06)
	}()
	return sum / float64(n)
}

func runCodeInTheLoopTest(t *testing.T, name string, test func(*CodeInTheLoopTest)) {
	t.Helper()
	jrt.RunTest(t, "CodeInTheLoopTest."+name, func(r *jrt.TestRun) {
		c := NewCodeInTheLoopTest()
		r.Before(c.Open)
		r.After(c.Close)
		r.Test(func() { test(c) })
	})
}

func TestCodeInTheLoopTest_autotunerStopsOnAJammedTurret(t *testing.T) {
	runCodeInTheLoopTest(t, "autotunerStopsOnAJammedTurret", (*CodeInTheLoopTest).AutotunerStopsOnAJammedTurret)
}

func TestCodeInTheLoopTest_flywheelExpectsTheBall(t *testing.T) {
	runCodeInTheLoopTest(t, "flywheelExpectsTheBall", (*CodeInTheLoopTest).FlywheelExpectsTheBall)
}

func TestCodeInTheLoopTest_robotFlywheelCodeSpinsUpAndHoldsSpeed(t *testing.T) {
	runCodeInTheLoopTest(t, "robotFlywheelCodeSpinsUpAndHoldsSpeed", (*CodeInTheLoopTest).RobotFlywheelCodeSpinsUpAndHoldsSpeed)
}

func TestCodeInTheLoopTest_matchAimNeverRunsPastTheTravel(t *testing.T) {
	runCodeInTheLoopTest(t, "matchAimNeverRunsPastTheTravel", (*CodeInTheLoopTest).MatchAimNeverRunsPastTheTravel)
}

func TestCodeInTheLoopTest_matchAimUsesTheWholeTravel(t *testing.T) {
	runCodeInTheLoopTest(t, "matchAimUsesTheWholeTravel", (*CodeInTheLoopTest).MatchAimUsesTheWholeTravel)
}
