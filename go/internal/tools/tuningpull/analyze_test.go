package tuningpull

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	table     = "public class ShooterConstants {\r\n\r\n    public static List<Double> FLYWHEEL_DISTANCES = new ArrayList<>(Arrays.asList(33.0, 36.0));\r\n    public static List<Double> FLYWHEEL_VELOCITIES = new ArrayList<>(Arrays.asList(1490.0, 1467.0));\r\n    public static boolean SOTM_ENABLED = false;\r\n}\r\n"
	goodWheel = "shooter=two_motor_1_2\nkind=wheel\nvalid=true\naccel_per_volt=112.5\nkv=0.0021\nks=0.55\nfriction_f0=0.35\nfriction_f1=1.25\nfriction_f2=0.6\nsoftness=1.2\nkp_far=0.14\nkp_close=0.093\nkd=0.00036\n"
	turretRun = "key,value\nstatus,done\nticks_per_degree,68.27\ngain,10500\nkinetic_friction,2.1\nbreakaway_friction,2.4\nkp_far,4.2\nkp_close,7.1\nki_far,15\nki_close,18\nkd_far,0.3\nkd_close,0.5\nk_hold_volts,0.4\nfriction_deadband_degrees,0.8\nmax_i,1500\nstribeck_degrees_per_second,0.2\nscore_before,1.1\nscore_after,0.8\n"
)

type bench struct {
	t   *testing.T
	dir string
	p   Paths
}

func newBench(t *testing.T, change ...string) *bench {
	b := &bench{t: t, dir: t.TempDir()}
	d := func(s string) string { return filepath.Join(b.dir, s) }
	b.p = Paths{d("sessions"), d("TunedConstants.java"), d("REPORT.md"), d("turret"), d("drive"), d("accepted.csv"), d("fly"), d("ShooterConstants.java")}
	src, err := currentSource("nowhere/TunedConstants.java")
	if err != nil {
		t.Fatal(err)
	}
	a := newAnalyzer()
	a.readCurrent(src)
	a.putName("FLYWHEEL_AUTOTUNE", "")
	a.putName("FLYWHEEL_SHOT_TUNE", "")
	//the made runs are older than the robot's
	a.putName("TURRET_AUTOTUNE", "")
	a.putName("TURRET_CALIBRATION", "")
	for i := 0; i < len(change); i += 2 {
		a.put(change[i], change[i+1])
	}
	src, err = a.constantsSource()
	if err != nil {
		t.Fatal(err)
	}
	b.write("TunedConstants.java", src)
	b.write("ShooterConstants.java", table)
	return b
}

func (b *bench) write(name, text string) {
	b.t.Helper()
	p := filepath.Join(b.dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		b.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) read(name string) string {
	s, err := os.ReadFile(filepath.Join(b.dir, name))
	if err != nil {
		b.t.Fatal(err)
	}
	return string(s)
}

func (b *bench) analyze(want ...string) string {
	b.t.Helper()
	if _, err := Analyze(b.p); err != nil {
		b.t.Fatal(err)
	}
	s := b.read("TunedConstants.java")
	for _, w := range want {
		if !strings.Contains(s, " "+w+";\n") {
			b.t.Errorf("no %q in\n%s\n%s", w, s, b.read("REPORT.md"))
		}
	}
	return s
}

func (b *bench) flywheel(name, text string) { b.write("fly/agent/"+name+"/result.properties", text) }

func replace(s string, pairs ...string) string { return strings.NewReplacer(pairs...).Replace(s) }

// gains changed after the run stay, an older run never comes back, a newer one goes in
func TestAppliedWheelRunIsNotWrittenAgain(t *testing.T) {
	b := newBench(t, "FLYWHEEL_AUTOTUNE", `"99990101-110000"`, "FLYWHEEL_KP_CLOSE", "0.077")
	b.flywheel("99990101-100000", goodWheel)
	b.flywheel("99990101-110000", goodWheel)
	b.analyze("FLYWHEEL_KP_CLOSE = 0.077", `FLYWHEEL_AUTOTUNE = "99990101-110000"`)
	b.flywheel("99990101-120000", goodWheel)
	b.analyze("FLYWHEEL_KP_CLOSE = 0.093", `FLYWHEEL_AUTOTUNE = "99990101-120000"`)
}

func TestNewestGoodWheelRunWins(t *testing.T) {
	b := newBench(t)
	b.flywheel("99990101-100000", goodWheel)
	b.flywheel("99990101-110000", replace(goodWheel, "112.5", "900"))
	b.flywheel("99990101-120000", replace(goodWheel, "valid=true", "valid=false", "112.5", "130"))
	b.flywheel("99990101-130000", replace(goodWheel, "shooter=two_motor_1_2\n", "", "112.5", "140"))
	b.flywheel("99990101-140000", replace(goodWheel, "kd=0.00036\n", "", "112.5", "150"))
	b.analyze(`FLYWHEEL_AUTOTUNE = "99990101-100000"`, "FLYWHEEL_ACCEL_PER_VOLT = 112.5", "FLYWHEEL_KV = 0.0021", "FLYWHEEL_KS = 0.55", "FLYWHEEL_FRICTION_F0 = 0.35", "FLYWHEEL_FRICTION_F1 = 1.25", "FLYWHEEL_FRICTION_F2 = 0.6", "FLYWHEEL_SOFTNESS = 1.2", "FLYWHEEL_KP_FAR = 0.14", "FLYWHEEL_KP_CLOSE = 0.093", "FLYWHEEL_KD = 0.00036")
	if b.read("ShooterConstants.java") != table {
		t.Error("a wheel run changed the shot table")
	}
}

func shots(d, v string) string {
	return "shooter=two_motor_1_2\nkind=shots\nvalid=true\ndistances=" + d + "\nvelocities=" + v + "\n"
}

func TestShotRunRewritesOnlyTheTwoLists(t *testing.T) {
	b := newBench(t)
	b.flywheel("99990101-100000", shots("33,45,66", "1400.4,1500,1700"))
	b.flywheel("99990101-110000", shots("33,45", "1400,2600"))
	b.flywheel("99990101-120000", shots("45,33", "1400,1500"))
	b.analyze(`FLYWHEEL_SHOT_TUNE = "99990101-100000"`)
	if got, want := b.read("ShooterConstants.java"), replace(table, "33.0, 36.0", "33.0, 45.0, 66.0", "1490.0, 1467.0", "1400.4, 1500.0, 1700.0"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestAppliedShotRunIsNotWrittenAgain(t *testing.T) {
	b := newBench(t, "FLYWHEEL_SHOT_TUNE", `"99990101-100000"`)
	b.flywheel("99990101-100000", shots("33,45", "1400,1500"))
	b.analyze(`FLYWHEEL_SHOT_TUNE = "99990101-100000"`)
	if b.read("ShooterConstants.java") != table {
		t.Error("an applied shot run was written again")
	}
}

func TestTurretResultGoesIntoTunedConstants(t *testing.T) {
	b := newBench(t)
	b.write("turret/20280511-100000/result.csv", turretRun)
	b.write("turret/20280511-110000/result.csv", "key,value\nstatus,stopped\ngain,1\n")
	b.analyze("TURRET_GAIN = 10500", "TURRET_KP_CLOSE = 7.1", "TURRET_STRIBECK_DEGREES_PER_SECOND = 0.2", `TURRET_AUTOTUNE = "20280511-100000"`)
}

// a run made with TURRET_KP_SCALE 0.6 tuned kp as 0.6 x TunedConstants: stored unscaled, so TurretConstants' 0.6 doesn't apply twice
func TestScaledKpRunIsStoredUnscaled(t *testing.T) {
	b := newBench(t)
	b.write("turret/20280612-100000/result.csv", replace(turretRun, "kp_far,4.2", "kp_far,4.8", "kp_close,7.1", "kp_close,6.6")+"kp_scale,0.6\n")
	b.analyze("TURRET_KP_FAR = 8", "TURRET_KP_CLOSE = 11", "TURRET_KD_CLOSE = 0.5")
}

func TestTuneLoopGainsWinOverOlderAutotune(t *testing.T) {
	b := newBench(t)
	b.write("turret/20280511-100000/result.csv", turretRun)
	b.write("accepted.csv", "loop,first\nsht_session,20280512-090000\nTURRET_KP_CLOSE,10.64\nTURRET_KD_FAR,0.29\n")
	b.analyze("TURRET_KP_CLOSE = 10.64", "TURRET_KD_FAR = 0.29", "TURRET_GAIN = 10500", `TUNE_LOOP_SHT = "20280512-090000"`)
	b.write("accepted.csv", "loop,old\nsht_session,20280510-090000\nTURRET_KP_CLOSE,10.64\n")
	b.analyze("TURRET_KP_CLOSE = 7.1", `TUNE_LOOP_SHT = "20280510-090000"`)
	b.write("accepted.csv", "sht_session,2029\"0510-090000\nTURRET_KP_CLOSE,10.64\n")
	b.analyze("TURRET_KP_CLOSE = 7.1", `TUNE_LOOP_SHT = "20280510-090000"`)
}

// a NaN direction once passed the +-1 check and would have gone into the robot code
func TestNaNDirectionIsRefused(t *testing.T) {
	b := newBench(t)
	before := b.read("TunedConstants.java")
	b.write("turret/20280511-100000/result.csv", "status,calibrated\ncalibrated_ticks_per_degree,44.4\ncalibrated_aim_direction,NaN\ncalibrated_encoder_sign,1\ncalibrated_home_heading,0\n")
	if b.analyze() != before {
		t.Error("the constants changed")
	}
}

// a run from before the FRONT mark leaned on the code's home and got the aim direction backward (MISTAKES M9): never pulled
func TestCalibrationWithoutTheFrontMarkIsRefused(t *testing.T) {
	b := newBench(t, "TURRET_AIM_DIRECTION", "-1")
	before := b.read("TunedConstants.java")
	old := "status,calibrated\ncalibrated_ticks_per_degree,52\ncalibrated_aim_direction,1\ncalibrated_encoder_sign,1\n"
	b.write("turret/20280511-100000/result.csv", old)
	if b.analyze() != before {
		t.Error("the constants changed")
	}
	b.write("turret/20280511-100000/result.csv", old+"calibrated_home_heading,0\n")
	b.analyze("TURRET_AIM_DIRECTION = 1", "TURRET_TICKS_PER_DEGREE = 52")
}

// marks by eye never replace what the teeth make exactly, and put it back if something else is there
func TestMarksByEyeKeepTheGearsTicks(t *testing.T) {
	marked := "status,calibrated\ncalibrated_aim_direction,-1\ncalibrated_encoder_sign,1\ncalibrated_home_heading,0\nhome_error_degrees,2\ncalibrated_ticks_per_degree,"
	for _, c := range [][3]string{{"44.8", "43.483", "44.8"}, {"44.8", "46.5", "44.8"}, {"43.483", "45.9", "44.4444"}, {"23.7", "44.1", "44.4444"}, {"44.8", "11.1", "11.1"}} {
		b := newBench(t, "TURRET_TICKS_PER_DEGREE", c[0])
		b.write("turret/20280511-100000/result.csv", marked+c[1]+"\n")
		b.analyze("TURRET_TICKS_PER_DEGREE = "+c[2], "TURRET_AIM_DIRECTION = -1")
	}
}

// a servo that went during the tune, one that was out all along, FRONT marked at the back, a drive tuned against a wall: all said done or calibrated,
// all went into the code. Now the older good run stays
func TestRunsThatWentWrongAreNotUsed(t *testing.T) {
	b := newBench(t)
	b.write("turret/20280511-100000/result.csv", turretRun)
	good := b.analyze("TURRET_GAIN = 10500")
	gain := func(v string) string { return replace(turretRun, "gain,10500", "gain,"+v) }
	b.write("turret/20280512-100000/result.csv", gain("5300"))
	b.write("turret/20280512-110000/result.csv", replace(turretRun, "score_after,0.8", "score_after,30.8"))
	b.write("turret/20280512-120000/result.csv", "status,calibrated\nmessage,STOP: at INIT the turret pointed 180 deg\ncalibrated_ticks_per_degree,44.5\ncalibrated_aim_direction,1\ncalibrated_encoder_sign,1\ncalibrated_home_heading,180\nhome_error_degrees,180\n")
	b.write("drive/20280512-100000/result.csv", "status,done\nforward_ks,0.03\nforward_kv,0.0092\nstrafe_ks,0\nstrafe_kv,0.120825\nturn_ks,0.05\nturn_kv,0.1\n")
	if got := b.analyze(); got != good {
		t.Error("a run that went wrong changed the constants")
	}
	b.write("turret/20280512-130000/result.csv", gain("5300")+"slow_accepted,1.0\n")
	b.write("drive/20280512-110000/result.csv", "status,done\nforward_ks,0.03\nforward_kv,0.0092\nstrafe_ks,0.08\nstrafe_kv,0.0121\nturn_ks,0.05\nturn_kv,0.1\n")
	b.analyze("TURRET_GAIN = 5300", "DRIVE_STRAFE_KV = 0.0121", `DRIVE_AUTOTUNE = "20280512-110000"`)
}

// a broken file is skipped with a word about it, the older good one is used
func TestBrokenFilesNeverStopTheBuild(t *testing.T) {
	b := newBench(t)
	b.flywheel("99990101-100000", goodWheel)
	b.flywheel("99990101-110000", goodWheel+"x=\\u00zz\n")
	b.flywheel("99990101-120000", goodWheel+"x=\xff\xfe\n")
	b.write("turret/20280511-100000/result.csv", turretRun)
	b.write("turret/20280511-110000/result.csv", "status,done\nkp_far,\xff\n")
	b.write("drive/20280511-110000/result.csv", "status,done\xff\n")
	b.write("sessions/20280511-110000/loop.csv", "t,\xff\n")
	b.analyze(`FLYWHEEL_AUTOTUNE = "99990101-100000"`, `TURRET_AUTOTUNE = "20280511-100000"`)
	lines, err := Analyze(b.p)
	if got := strings.Count(strings.Join(lines, "\n"), "skipped: "); err != nil || got != 5 {
		t.Errorf("%d of 5 broken files named, %v: %q", got, err, lines)
	}
}

// a constant nobody knows would make TunedConstants.java not compile: the old files stay
func TestMissingConstantWritesNothing(t *testing.T) {
	b := newBench(t)
	b.write("TunedConstants.java", replace(b.read("TunedConstants.java"), "TURRET_MAX_I", "TURRET_MAX_J"))
	before := b.read("TunedConstants.java")
	b.flywheel("99990101-100000", goodWheel)
	b.flywheel("99990101-110000", shots("33,45", "1400,1500"))
	if _, err := Analyze(b.p); err == nil || !strings.Contains(err.Error(), "TURRET_MAX_I") {
		t.Errorf("%v", err)
	}
	if b.read("TunedConstants.java") != before || b.read("ShooterConstants.java") != table {
		t.Error("something was written")
	}
}

func TestFilterPortsMatchTheRobotsJava(t *testing.T) {
	if why := filtersOutdated(); why != "" {
		t.Fatal(why)
	}
}

func TestReadsTheRepoAsItIs(t *testing.T) {
	src, err := currentSource(DefaultPaths().Constants)
	if err != nil {
		t.Fatal(err)
	}
	a := newAnalyzer()
	a.readCurrent(src)
	again, err := a.constantsSource()
	if err != nil || again != src {
		t.Errorf("TunedConstants.java doesn't come out as it went in: %v\n%s", err, again)
	}
}
