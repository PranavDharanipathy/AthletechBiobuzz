package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim/simcode"
)

// two-motor flywheel tuner results land in TunedConstants.FLYWHEEL_* and ShooterConstants' shot table, nothing else does
type FlywheelTuningPullTest struct {
	Dir, Runs, Out, Shooter *jrt.File
	Applied, AppliedWheel   string
}

func NewFlywheelTuningPullTest() *FlywheelTuningPullTest {
	return &FlywheelTuningPullTest{Applied: jrt.NullString, AppliedWheel: jrt.NullString}
}

const (
	FlywheelTuningPullTest_TABLE = "public class ShooterConstants {\r\n\r\n    public static List<Double> FLYWHEEL_DISTANCES = new ArrayList<>(Arrays.asList(33.0, 36.0));\r\n    public static List<Double> FLYWHEEL_VELOCITIES = new ArrayList<>(Arrays.asList(1490.0, 1467.0));\r\n    public static boolean SOTM_ENABLED = false;\r\n}\r\n"
	FlywheelTuningPullTest_GOOD  = "shooter=two_motor_1_2\nkind=wheel\nvalid=true\naccel_per_volt=112.5\nkv=0.0021\nks=0.55\nfriction_f0=0.35\nfriction_f1=1.25\nfriction_f2=0.6\nsoftness=1.2\nkp_far=0.14\nkp_close=0.093\nkd=0.00036\n"
)

func (ftpt *FlywheelTuningPullTest) SetUp() {
	ftpt.Applied = robot.TunedConstants_FLYWHEEL_SHOT_TUNE
	ftpt.AppliedWheel = robot.TunedConstants_FLYWHEEL_AUTOTUNE
	robot.TunedConstants_FLYWHEEL_SHOT_TUNE = ""
	robot.TunedConstants_FLYWHEEL_AUTOTUNE = ""
	ftpt.Dir = jrt.Files_createTempDirectory("flypull").ToFile()
	ftpt.Runs = jrt.NewFile_File_String(ftpt.Dir, "FlywheelAgent")
	ftpt.Out = jrt.NewFile_File_String(ftpt.Dir, "TunedConstants.java")
	ftpt.Shooter = jrt.NewFile_File_String(ftpt.Dir, "ShooterConstants.java")
	FlywheelTuningPullTest_write(ftpt.Shooter, FlywheelTuningPullTest_TABLE)
}

func (ftpt *FlywheelTuningPullTest) TearDown() {
	robot.TunedConstants_FLYWHEEL_SHOT_TUNE = ftpt.Applied
	robot.TunedConstants_FLYWHEEL_AUTOTUNE = ftpt.AppliedWheel
}

// gains changed after the run stay, an older run never comes back, a newer one goes in
func (ftpt *FlywheelTuningPullTest) AppliedWheelRunIsNotWrittenAgain() {
	kp := robot.TunedConstants_FLYWHEEL_KP_CLOSE
	defer func() { robot.TunedConstants_FLYWHEEL_KP_CLOSE = kp }()
	robot.TunedConstants_FLYWHEEL_AUTOTUNE = "99990101-110000"
	robot.TunedConstants_FLYWHEEL_KP_CLOSE = 0.077
	ftpt.Run("99990101-100000", FlywheelTuningPullTest_GOOD)
	ftpt.Run("99990101-110000", FlywheelTuningPullTest_GOOD)
	s := ftpt.Analyze()
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_KP_CLOSE = 0.077;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_AUTOTUNE = \"99990101-110000\";"))
	ftpt.Run("99990101-120000", FlywheelTuningPullTest_GOOD)
	s = ftpt.Analyze()
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_KP_CLOSE = 0.093;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_AUTOTUNE = \"99990101-120000\";"))
}

func (ftpt *FlywheelTuningPullTest) NewestGoodWheelRunWins() {
	ftpt.Run("99990101-100000", FlywheelTuningPullTest_GOOD)
	ftpt.Run("99990101-110000", jrt.String_replace_CharSequence_CharSequence(FlywheelTuningPullTest_GOOD, "112.5", "900"))
	ftpt.Run("99990101-120000", jrt.String_replace_CharSequence_CharSequence(jrt.String_replace_CharSequence_CharSequence(FlywheelTuningPullTest_GOOD, "valid=true", "valid=false"), "112.5", "130"))
	ftpt.Run("99990101-130000", jrt.String_replace_CharSequence_CharSequence(jrt.String_replace_CharSequence_CharSequence(FlywheelTuningPullTest_GOOD, "shooter=two_motor_1_2\n", ""), "112.5", "140"))
	ftpt.Run("99990101-140000", jrt.String_replace_CharSequence_CharSequence(jrt.String_replace_CharSequence_CharSequence(FlywheelTuningPullTest_GOOD, "kd=0.00036\n", ""), "112.5", "150"))
	s := ftpt.Analyze()
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_AUTOTUNE = \"99990101-100000\";"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_ACCEL_PER_VOLT = 112.5;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_KV = 0.0021;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_KS = 0.55;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_FRICTION_F0 = 0.35;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_FRICTION_F1 = 1.25;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_FRICTION_F2 = 0.6;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_SOFTNESS = 1.2;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_KP_FAR = 0.14;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_KP_CLOSE = 0.093;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_KD = 0.00036;"))
	jrt.Assert_assertEquals_Object_Object(FlywheelTuningPullTest_TABLE, FlywheelTuningPullTest_read(ftpt.Shooter))
}

func (ftpt *FlywheelTuningPullTest) ShotRunRewritesOnlyTheTwoLists() {
	ftpt.Run("99990101-100000", "shooter=two_motor_1_2\nkind=shots\nvalid=true\ndistances=33,45,66\nvelocities=1400.4,1500,1700\n")
	ftpt.Run("99990101-110000", "shooter=two_motor_1_2\nkind=shots\nvalid=true\ndistances=33,45\nvelocities=1400,2600\n")
	ftpt.Run("99990101-120000", "shooter=two_motor_1_2\nkind=shots\nvalid=true\ndistances=45,33\nvelocities=1400,1500\n")
	s := ftpt.Analyze()
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_SHOT_TUNE = \"99990101-100000\";"))
	jrt.Assert_assertEquals_Object_Object(jrt.String_replace_CharSequence_CharSequence(jrt.String_replace_CharSequence_CharSequence(FlywheelTuningPullTest_TABLE, "33.0, 36.0", "33.0, 45.0, 66.0"), "1490.0, 1467.0", "1400.4, 1500.0, 1700.0"), FlywheelTuningPullTest_read(ftpt.Shooter))
}

func (ftpt *FlywheelTuningPullTest) AppliedShotRunIsNotWrittenAgain() {
	robot.TunedConstants_FLYWHEEL_SHOT_TUNE = "99990101-100000"
	ftpt.Run("99990101-100000", "shooter=two_motor_1_2\nkind=shots\nvalid=true\ndistances=33,45\nvelocities=1400,1500\n")
	s := ftpt.Analyze()
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "FLYWHEEL_SHOT_TUNE = \"99990101-100000\";"))
	jrt.Assert_assertEquals_Object_Object(FlywheelTuningPullTest_TABLE, FlywheelTuningPullTest_read(ftpt.Shooter))
}

func (ftpt *FlywheelTuningPullTest) Run(name, text string) {
	FlywheelTuningPullTest_write(jrt.NewFile_File_String(ftpt.Runs, "agent/"+jrt.Str(name)+"/result.properties"), text)
}

func (ftpt *FlywheelTuningPullTest) Analyze() string {
	none := jrt.NewFile_File_String(ftpt.Dir, "none").GetPath()
	simcode.TuningAnalyzer_main([]string{none, ftpt.Out.GetPath(), jrt.NewFile_File_String(ftpt.Dir, "REPORT.md").GetPath(), none, none, none, ftpt.Runs.GetPath(), ftpt.Shooter.GetPath()})
	return FlywheelTuningPullTest_read(ftpt.Out)
}

func FlywheelTuningPullTest_read(f *jrt.File) string {
	return jrt.NewString(jrt.Files_readAllBytes(f.ToPath()), jrt.StandardCharsets_UTF_8)
}

func FlywheelTuningPullTest_write(f *jrt.File, text string) {
	f.GetParentFile().Mkdirs()
	jrt.Files_write(f.ToPath(), jrt.String_getBytes(text, jrt.StandardCharsets_UTF_8))
}

func runFlywheelTuningPullTest(t *testing.T, name string, test func(*FlywheelTuningPullTest)) {
	t.Helper()
	jrt.RunTest(t, "FlywheelTuningPullTest."+name, func(r *jrt.TestRun) {
		c := NewFlywheelTuningPullTest()
		r.Before(c.SetUp)
		r.After(c.TearDown)
		r.Test(func() { test(c) })
	})
}

func TestFlywheelTuningPullTest_newestGoodWheelRunWins(t *testing.T) {
	runFlywheelTuningPullTest(t, "newestGoodWheelRunWins", (*FlywheelTuningPullTest).NewestGoodWheelRunWins)
}

func TestFlywheelTuningPullTest_appliedWheelRunIsNotWrittenAgain(t *testing.T) {
	runFlywheelTuningPullTest(t, "appliedWheelRunIsNotWrittenAgain", (*FlywheelTuningPullTest).AppliedWheelRunIsNotWrittenAgain)
}

func TestFlywheelTuningPullTest_appliedShotRunIsNotWrittenAgain(t *testing.T) {
	runFlywheelTuningPullTest(t, "appliedShotRunIsNotWrittenAgain", (*FlywheelTuningPullTest).AppliedShotRunIsNotWrittenAgain)
}

func TestFlywheelTuningPullTest_shotRunRewritesOnlyTheTwoLists(t *testing.T) {
	runFlywheelTuningPullTest(t, "shotRunRewritesOnlyTheTwoLists", (*FlywheelTuningPullTest).ShotRunRewritesOnlyTheTwoLists)
}
