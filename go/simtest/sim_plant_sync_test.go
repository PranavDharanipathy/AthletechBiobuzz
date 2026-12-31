package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// the Sim's turret must be the robot's latest measured one (MISTAKES.md M6: it was the old robot in old ticks, twice as fast per
// volt, and hid two real turret bugs). When a Turret Autotuner run moves TunedConstants past these bands, update TurretPlants from it
type SimPlantSyncTest struct{}

func NewSimPlantSyncTest() *SimPlantSyncTest { return &SimPlantSyncTest{} }

func (s *SimPlantSyncTest) SimTurretIsTheRobotsMeasuredTurret() {
	jrt.Assert_assertEquals_String_double_double_double("TurretPlants.GAIN vs the robot's TURRET_GAIN (Turret Autotuner "+jrt.Str(robot.TunedConstants_TURRET_AUTOTUNE)+")", robot.TunedConstants_TURRET_GAIN, TurretPlants_GAIN, 0.15*robot.TunedConstants_TURRET_GAIN)
	jrt.Assert_assertEquals_String_double_double_double("TurretPlants.KINETIC vs the robot's TURRET_KINETIC_FRICTION", robot.TunedConstants_TURRET_KINETIC_FRICTION, TurretPlants_KINETIC, 0.2*robot.TunedConstants_TURRET_KINETIC_FRICTION)
	jrt.Assert_assertEquals_String_double_double_double("TurretPlants.BREAKAWAY vs the robot's TURRET_BREAKAWAY_FRICTION", robot.TunedConstants_TURRET_BREAKAWAY_FRICTION, TurretPlants_BREAKAWAY, 0.2*robot.TunedConstants_TURRET_BREAKAWAY_FRICTION)
}

// the rest of the robot, same rule: the Sim's wheel, balls and gear are the ones the code was measured on
func (s *SimPlantSyncTest) SimFlywheelIsTheRobotsMeasuredFlywheel() {
	jrt.Assert_assertEquals_String_double_double_double("fly.accel vs FLYWHEEL_ACCEL_PER_VOLT", robot.FlywheelConstants_FLYWHEEL_ACCEL_PER_VOLT, sim.MeasuredPlant_get("fly.accel"), 0.15*robot.FlywheelConstants_FLYWHEEL_ACCEL_PER_VOLT)
	jrt.Assert_assertEquals_String_double_double_double("fly.kv vs FLYWHEEL_KV", robot.TunedConstants_FLYWHEEL_KV, sim.MeasuredPlant_get("fly.kv"), 0.15*robot.TunedConstants_FLYWHEEL_KV)
	jrt.Assert_assertEquals_String_double_double_double("fly.ks vs FLYWHEEL_KS", robot.TunedConstants_FLYWHEEL_KS, sim.MeasuredPlant_get("fly.ks"), 0.25)
	jrt.Assert_assertEquals_String_double_double_double("fly.f0 vs FLYWHEEL_FRICTION_F0", robot.FlywheelConstants_FLYWHEEL_FRICTION_F0, sim.MeasuredPlant_get("fly.f0"), 0.25)
	jrt.Assert_assertEquals_String_double_double_double("fly.f1 vs FLYWHEEL_FRICTION_F1", robot.FlywheelConstants_FLYWHEEL_FRICTION_F1, sim.MeasuredPlant_get("fly.f1"), 0.25)
	jrt.Assert_assertEquals_String_double_double_double("fly.f2 vs FLYWHEEL_FRICTION_F2", robot.FlywheelConstants_FLYWHEEL_FRICTION_F2, sim.MeasuredPlant_get("fly.f2"), 0.25)
	jrt.Assert_assertEquals_String_double_double_double("fly.ballDrop vs FLYWHEEL_BALL_DROP", robot.FlywheelConstants_FLYWHEEL_BALL_DROP, sim.MeasuredPlant_get("fly.ballDrop"), 10)
	jrt.Assert_assertEquals_String_double_double_double("cad.launcher.gear_ratio vs FLYWHEEL_MOTOR_TO_WHEEL", robot.FlywheelConstants_FLYWHEEL_MOTOR_TO_WHEEL, sim.MeasuredPlant_get("cad.launcher.gear_ratio"), 1e-9)
	jrt.Assert_assertEquals_String_double_double_double("fly.firstContact vs FLYWHEEL_FIRST_CONTACT_SECONDS", robot.FlywheelConstants_FLYWHEEL_FIRST_CONTACT_SECONDS, sim.MeasuredPlant_get("fly.firstContact"), 0.05)
	jrt.Assert_assertEquals_String_double_double_double("fly.interval vs FLYWHEEL_BALL_INTERVAL_SECONDS", robot.FlywheelConstants_FLYWHEEL_BALL_INTERVAL_SECONDS, sim.MeasuredPlant_get("fly.interval"), 0.03)
}

func (s *SimPlantSyncTest) SimTurretCountsLikeTheRobots() {
	jrt.Assert_assertEquals_String_double_double_double("turret.ticksPerDegree vs TURRET_TICKS_PER_DEGREE", robot.ShooterConstants_TURRET_TICKS_PER_DEGREE, sim.MeasuredPlant_get("turret.ticksPerDegree"), 0.1)
}

// the profile the game sim reads must be the same robot
func (s *SimPlantSyncTest) ProfileDbIsTheMeasuredRobot() {
	copy_ := jrt.Files_createTempFile("profile", ".db")
	shared := jrt.Paths_get("data/robot_profile.db")
	if !jrt.Files_isRegularFile(shared) {
		shared = jrt.Paths_get("Sim/data/robot_profile.db")
	}
	jrt.Files_copy(shared, copy_, jrt.StandardCopyOption_REPLACE_EXISTING)
	func() {
		db := sim.ProfileDb_open(copy_)
		defer db.Close()
		for _, prefix := range []string{"db.", "cad."} {
			for key := range sim.MeasuredPlant_profileKeys(prefix).All() {
				jrt.Assert_assertEquals_String_double_double_double(jrt.Str(key)+": run profile import-plant", sim.MeasuredPlant_get(jrt.Str(prefix)+jrt.Str(key)), db.Value(key).Unbox(), 1e-6)
			}
		}
	}()
	jrt.Files_deleteIfExists(copy_)
}

// MISTAKES M18: the profile's frame was the old robot's after the code had the new one
func (s *SimPlantSyncTest) SimFrameIsTheOutlineTheRobotCodeUses() {
	file := jrt.Paths_get("TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Constants/FieldConstants.java")
	if !jrt.Files_isRegularFile(file) {
		file = jrt.Paths_get("..").Resolve_Path(file)
	}
	code := jrt.NewString(jrt.Files_readAllBytes(file), jrt.StandardCharsets_UTF_8)
	jrt.Assert_assertEquals_String_double_double_double("cad.robot.length_m vs ROBOT_CENTER_TO_FRONT + BACK", (SimPlantSyncTest_inches(code, "FRONT")+SimPlantSyncTest_inches(code, "BACK"))*0.0254, sim.MeasuredPlant_get("cad.robot.length_m"), 0.003)
	jrt.Assert_assertEquals_String_double_double_double("cad.robot.width_m vs 2 x ROBOT_CENTER_TO_SIDE", 2*SimPlantSyncTest_inches(code, "SIDE")*0.0254, sim.MeasuredPlant_get("cad.robot.width_m"), 0.003)
}

func (s *SimPlantSyncTest) SimShooterCommandsWhatTheCodeCommands() {
	max_ := jrt.Collections_max(robot.ShooterConstants_FLYWHEEL_VELOCITIES).Unbox()
	jrt.Assert_assertEquals_String_double_double_double("cad.launcher.max_rpm vs FLYWHEEL_VELOCITIES", max_*60/28, sim.MeasuredPlant_get("cad.launcher.max_rpm"), 1)
	jrt.Assert_assertEquals_String_double_double_double("cad.launcher.wait_for_ready vs FEED_GATE", float64(either[int32](robot.FlywheelConstants_FEED_GATE, 1, 0)), sim.MeasuredPlant_get("cad.launcher.wait_for_ready"), 0)
}

// a geared example motor on the real 12:1 drove 6 in/s: every drive and launcher build number has to be the robot's
func (s *SimPlantSyncTest) SimNeverMixesExamplePartsIntoTheRobot() {
	have := jrt.NewHashSet_Collection[string](sim.MeasuredPlant_profileKeys("cad."))
	jrt.Set_addAll(have, sim.MeasuredPlant_profileKeys("db."))
	for _, part := range []string{"drive", "launcher"} {
		for _, k := range []string{"gear_ratio", "motor_free_speed_rpm", "motor_stall_torque_nm", "motor_stall_current_a", "motor_free_current_a", "motor_nominal_v"} {
			jrt.Assert_assertTrue_String_boolean("the plant file has no "+jrt.Str(part)+"."+jrt.Str(k), have.Contains(jrt.Str(part)+"."+jrt.Str(k)))
		}
	}
}

func SimPlantSyncTest_inches(code, side string) float64 {
	m := jrt.Pattern_compile("ROBOT_CENTER_TO_" + jrt.Str(side) + "\\s*=\\s*([0-9.]+)").Matcher(code)
	if !m.Find() {
		panic(jrt.NewAssertionError("FieldConstants has no ROBOT_CENTER_TO_" + jrt.Str(side)))
	}
	return jrt.Double_parseDouble(m.Group(1))
}

func runSimPlantSyncTest(t *testing.T, name string, test func(*SimPlantSyncTest)) {
	t.Helper()
	jrt.RunTest(t, "SimPlantSyncTest."+name, func(r *jrt.TestRun) {
		c := NewSimPlantSyncTest()
		r.Test(func() { test(c) })
	})
}

func TestSimPlantSyncTest_simShooterCommandsWhatTheCodeCommands(t *testing.T) {
	runSimPlantSyncTest(t, "simShooterCommandsWhatTheCodeCommands", (*SimPlantSyncTest).SimShooterCommandsWhatTheCodeCommands)
}

func TestSimPlantSyncTest_simTurretCountsLikeTheRobots(t *testing.T) {
	runSimPlantSyncTest(t, "simTurretCountsLikeTheRobots", (*SimPlantSyncTest).SimTurretCountsLikeTheRobots)
}

func TestSimPlantSyncTest_simFrameIsTheOutlineTheRobotCodeUses(t *testing.T) {
	runSimPlantSyncTest(t, "simFrameIsTheOutlineTheRobotCodeUses", (*SimPlantSyncTest).SimFrameIsTheOutlineTheRobotCodeUses)
}

func TestSimPlantSyncTest_simTurretIsTheRobotsMeasuredTurret(t *testing.T) {
	runSimPlantSyncTest(t, "simTurretIsTheRobotsMeasuredTurret", (*SimPlantSyncTest).SimTurretIsTheRobotsMeasuredTurret)
}

func TestSimPlantSyncTest_simFlywheelIsTheRobotsMeasuredFlywheel(t *testing.T) {
	runSimPlantSyncTest(t, "simFlywheelIsTheRobotsMeasuredFlywheel", (*SimPlantSyncTest).SimFlywheelIsTheRobotsMeasuredFlywheel)
}

func TestSimPlantSyncTest_simNeverMixesExamplePartsIntoTheRobot(t *testing.T) {
	runSimPlantSyncTest(t, "simNeverMixesExamplePartsIntoTheRobot", (*SimPlantSyncTest).SimNeverMixesExamplePartsIntoTheRobot)
}

func TestSimPlantSyncTest_profileDbIsTheMeasuredRobot(t *testing.T) {
	runSimPlantSyncTest(t, "profileDbIsTheMeasuredRobot", (*SimPlantSyncTest).ProfileDbIsTheMeasuredRobot)
}
