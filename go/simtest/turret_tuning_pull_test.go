package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim/simcode"
)

// a finished Turret Autotuner result.csv lands in TunedConstants.TURRET_*, a stopped one doesn't
type TurretTuningPullTest struct{}

func NewTurretTuningPullTest() *TurretTuningPullTest { return &TurretTuningPullTest{} }

func (t *TurretTuningPullTest) ResultGoesIntoTunedConstants() {
	dir := jrt.Files_createTempDirectory("turretpull").ToFile()
	runs := jrt.NewFile_File_String(dir, "turret")
	TurretTuningPullTest_write(jrt.NewFile_File_String(runs, "20280511-100000/result.csv"), "key,value\nstatus,done\nticks_per_degree,68.27\ngain,10500\nkinetic_friction,2.1\nbreakaway_friction,2.4\nkp_far,4.2\nkp_close,7.1\nki_far,15\nki_close,18\nkd_far,0.3\nkd_close,0.5\nk_hold_volts,0.4\nfriction_deadband_degrees,0.8\nmax_i,1500\nstribeck_degrees_per_second,0.2\nscore_before,1.1\nscore_after,0.8\n")
	TurretTuningPullTest_write(jrt.NewFile_File_String(runs, "20280511-110000/result.csv"), "key,value\nstatus,stopped\ngain,1\n")
	out := jrt.NewFile_File_String(dir, "TunedConstants.java")
	simcode.TuningAnalyzer_main([]string{jrt.NewFile_File_String(dir, "none").GetPath(), out.GetPath(), jrt.NewFile_File_String(dir, "REPORT.md").GetPath(), runs.GetPath(), jrt.NewFile_File_String(dir, "none").GetPath(), jrt.NewFile_File_String(dir, "none.csv").GetPath()})
	s := jrt.NewString(jrt.Files_readAllBytes(out.ToPath()), jrt.StandardCharsets_UTF_8)
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "TURRET_GAIN = 10500;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "TURRET_KP_CLOSE = 7.1;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "TURRET_STRIBECK_DEGREES_PER_SECOND = 0.2;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "TURRET_AUTOTUNE = \"20280511-100000\";"))
	jrt.Assert_assertFalse_String_boolean(s, jrt.String_contains(s, "TURRET_GAIN = 1;"))
	jrt.Assert_assertFalse_String_boolean(s, jrt.String_contains(s, "TURRET_GAIN = 2;"))
}

// a run made with TURRET_KP_SCALE 0.6 tuned kp as 0.6 x TunedConstants: stored unscaled, so TurretConstants' 0.6 doesn't apply twice
func (t *TurretTuningPullTest) ScaledKpRunIsStoredUnscaled() {
	dir := jrt.Files_createTempDirectory("turretscale").ToFile()
	runs := jrt.NewFile_File_String(dir, "turret")
	TurretTuningPullTest_write(jrt.NewFile_File_String(runs, "20280612-100000/result.csv"), "key,value\nstatus,done\nticks_per_degree,44.44\ngain,5600\nkinetic_friction,0.9\nbreakaway_friction,0.9\nkp_far,4.8\nkp_close,6.6\nki_far,15\nki_close,13\nkd_far,0.19\nkd_close,0.46\nk_hold_volts,0.48\nfriction_deadband_degrees,0.96\nmax_i,1500\nstribeck_degrees_per_second,0.2\nkp_scale,0.6\nscore_before,1.1\nscore_after,0.8\n")
	out := jrt.NewFile_File_String(dir, "TunedConstants.java")
	simcode.TuningAnalyzer_main([]string{jrt.NewFile_File_String(dir, "none").GetPath(), out.GetPath(), jrt.NewFile_File_String(dir, "REPORT.md").GetPath(), runs.GetPath(), jrt.NewFile_File_String(dir, "none").GetPath(), jrt.NewFile_File_String(dir, "none.csv").GetPath()})
	s := jrt.NewString(jrt.Files_readAllBytes(out.ToPath()), jrt.StandardCharsets_UTF_8)
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "TURRET_KP_FAR = 8;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "TURRET_KP_CLOSE = 11;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "TURRET_KD_CLOSE = 0.46;"))
}

func (t *TurretTuningPullTest) TuneLoopGainsWinOverOlderAutotune() {
	dir := jrt.Files_createTempDirectory("tuneloop").ToFile()
	runs := jrt.NewFile_File_String(dir, "turret")
	TurretTuningPullTest_write(jrt.NewFile_File_String(runs, "20280511-100000/result.csv"), "key,value\nstatus,done\nticks_per_degree,68.27\ngain,10500\nkinetic_friction,2.1\nbreakaway_friction,2.4\nkp_far,4.2\nkp_close,7.1\nki_far,15\nki_close,18\nkd_far,0.3\nkd_close,0.5\nk_hold_volts,0.4\nfriction_deadband_degrees,0.8\nmax_i,1500\nstribeck_degrees_per_second,0.2\nscore_before,1.1\nscore_after,0.8\n")
	accepted := jrt.NewFile_File_String(dir, "accepted.csv")
	out := jrt.NewFile_File_String(dir, "TunedConstants.java")
	args := []string{jrt.NewFile_File_String(dir, "none").GetPath(), out.GetPath(), jrt.NewFile_File_String(dir, "REPORT.md").GetPath(), runs.GetPath(), jrt.NewFile_File_String(dir, "none").GetPath(), accepted.GetPath()}

	TurretTuningPullTest_write(accepted, "loop,first\nsht_session,20280512-090000\nTURRET_KP_CLOSE,10.64\nTURRET_KD_FAR,0.29\n")
	simcode.TuningAnalyzer_main(args)
	s := jrt.NewString(jrt.Files_readAllBytes(out.ToPath()), jrt.StandardCharsets_UTF_8)
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "TURRET_KP_CLOSE = 10.64;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "TURRET_KD_FAR = 0.29;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "TURRET_GAIN = 10500;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "TUNE_LOOP_SHT = \"20280512-090000\";"))

	TurretTuningPullTest_write(accepted, "loop,old\nsht_session,20280510-090000\nTURRET_KP_CLOSE,10.64\n")
	simcode.TuningAnalyzer_main(args)
	s = jrt.NewString(jrt.Files_readAllBytes(out.ToPath()), jrt.StandardCharsets_UTF_8)
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "TURRET_KP_CLOSE = 7.1;"))
	jrt.Assert_assertTrue_String_boolean(s, jrt.String_contains(s, "TUNE_LOOP_SHT = \"20280510-090000\";"))
}

func TurretTuningPullTest_write(f *jrt.File, text string) {
	f.GetParentFile().Mkdirs()
	jrt.Files_write(f.ToPath(), jrt.String_getBytes(text, jrt.StandardCharsets_UTF_8))
}

func runTurretTuningPullTest(t *testing.T, name string, test func(*TurretTuningPullTest)) {
	t.Helper()
	jrt.RunTest(t, "TurretTuningPullTest."+name, func(r *jrt.TestRun) {
		c := NewTurretTuningPullTest()
		//the made runs are from May, the code's own is newer and an older run doesn't replace it any more
		tuned, calibrated := robot.TunedConstants_TURRET_AUTOTUNE, robot.TunedConstants_TURRET_CALIBRATION
		r.After(func() {
			robot.TunedConstants_TURRET_AUTOTUNE, robot.TunedConstants_TURRET_CALIBRATION = tuned, calibrated
		})
		robot.TunedConstants_TURRET_AUTOTUNE, robot.TunedConstants_TURRET_CALIBRATION = "", ""
		r.Test(func() { test(c) })
	})
}

func TestTurretTuningPullTest_scaledKpRunIsStoredUnscaled(t *testing.T) {
	runTurretTuningPullTest(t, "scaledKpRunIsStoredUnscaled", (*TurretTuningPullTest).ScaledKpRunIsStoredUnscaled)
}

func TestTurretTuningPullTest_tuneLoopGainsWinOverOlderAutotune(t *testing.T) {
	runTurretTuningPullTest(t, "tuneLoopGainsWinOverOlderAutotune", (*TurretTuningPullTest).TuneLoopGainsWinOverOlderAutotune)
}

func TestTurretTuningPullTest_resultGoesIntoTunedConstants(t *testing.T) {
	runTurretTuningPullTest(t, "resultGoesIntoTunedConstants", (*TurretTuningPullTest).ResultGoesIntoTunedConstants)
}
