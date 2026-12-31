package tuningpull

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// a copied or renamed folder sorted after every run and became the newest
func TestOnlyRunFoldersCount(t *testing.T) {
	b := newBench(t)
	b.flywheel("99990101-100000", goodWheel)
	for _, name := range []string{"99990101-100000 - Copy", "old", "99990101-090000-try2", "99990101-10000"} {
		b.flywheel(name, replace(goodWheel, "112.5", "140"))
	}
	b.write("turret/20280511-100000/result.csv", turretRun)
	b.write("turret/20280511-100000 - Copy/result.csv", replace(turretRun, "gain,10500", "gain,9000"))
	b.write("turret/keep/result.csv", replace(turretRun, "gain,10500", "gain,9000"))
	b.analyze(`FLYWHEEL_AUTOTUNE = "99990101-100000"`, "FLYWHEEL_ACCEL_PER_VOLT = 112.5", `TURRET_AUTOTUNE = "20280511-100000"`, "TURRET_GAIN = 10500")
}

// a computer without the newest runs (logs not pulled there) put the old turret and drive back into the code
func TestAnOlderRunNeverReplacesANewerOneThatIsntHere(t *testing.T) {
	calibration := "calibrated_ticks_per_degree,44.4\ncalibrated_aim_direction,1\ncalibrated_encoder_sign,1\ncalibrated_home_heading,0\n"
	drive := "status,done\nforward_ks,0.03\nforward_kv,0.0092\nstrafe_ks,0.08\nstrafe_kv,0.0121\nturn_ks,0.05\nturn_kv,0.1\n"
	const newer = `"20280601-100000"`
	b := newBench(t, "TURRET_AUTOTUNE", newer, "TURRET_CALIBRATION", newer, "DRIVE_AUTOTUNE", newer, "TURRET_AIM_DIRECTION", "-1", "SESSIONS", `"20280601-090000 20280601-100000"`)
	before := b.read("TunedConstants.java")
	b.write("turret/20280511-100000/result.csv", turretRun+calibration)
	b.write("drive/20280511-100000/result.csv", drive)
	b.write("sessions/20280511-100000/loop.csv", madeSession(1, 2300))
	if got := b.analyze(); got != before {
		t.Error("runs from before the ones in the code changed it")
	}
	if r := b.read("REPORT.md"); strings.Count(r, "20280601-100000 is newer") != 3 || !strings.Contains(r, "TunerTeleOp values kept") {
		t.Errorf("nobody says why:\n%s", r)
	}
	//here, and thrown out by hand: then the older one is what's left
	b.write("turret/20280601-100000/result.csv", turretRun)
	b.write("turret/20280601-100000/IGNORED", "")
	b.analyze("TURRET_GAIN = 10500", `TURRET_AUTOTUNE = "20280511-100000"`, "TURRET_AIM_DIRECTION = 1")
	b.write("drive/20280602-100000/result.csv", drive)
	b.analyze("DRIVE_STRAFE_KV = 0.0121", `DRIVE_AUTOTUNE = "20280602-100000"`)
}

// the reviewed gains of a session belong to the turret run it was played on, whatever the clock said
func TestTuneLoopKnowsItsTurretRun(t *testing.T) {
	b := newBench(t)
	b.write("turret/20280612-100000/result.csv", turretRun)
	accepted := "loop,x\nsht_session,20270101-090000\nfrom_turret,20280612-100000\nTURRET_KP_CLOSE,10.64\n"
	b.write("accepted.csv", accepted)
	b.analyze("TURRET_KP_CLOSE = 10.64", "TURRET_GAIN = 10500")
	b.write("turret/20280612-110000/result.csv", replace(turretRun, "kp_close,7.1", "kp_close,8.2"))
	b.analyze("TURRET_KP_CLOSE = 8.2")
	//that newer run is in the code, but not on this computer
	b = newBench(t, "TURRET_AUTOTUNE", `"20280612-110000"`, "TURRET_KP_CLOSE", "8.2")
	b.write("accepted.csv", accepted)
	b.analyze("TURRET_KP_CLOSE = 8.2", `TURRET_AUTOTUNE = "20280612-110000"`)
}

func shotcam(first float64) string {
	var d, v []string
	for k := range 27 {
		d = append(d, fmt.Sprintf("%.1f", 33+1.5*float64(k)))
		v = append(v, fmt.Sprintf("%.1f", first+float64(k)))
	}
	return shots(strings.Join(d, ","), strings.Join(v, ",")) + "failure=\nangle=59.12\nexit_gain=0.5012\nverify_in=11\nverify_balls=12\nwheel_run=x\nsource=shotcam\n"
}

// Shot Cam's page saves its next table into the same folder. A build in between took the first one and never the second
func TestTheNextTableOfTheSameSessionGoesIn(t *testing.T) {
	b := newBench(t)
	const run = "99990101-100000"
	b.flywheel(run, shotcam(1430))
	b.analyze(`FLYWHEEL_SHOT_TUNE = "` + run + `"`)
	if !strings.Contains(b.read("ShooterConstants.java"), "asList(1430.0, 1431.0") {
		t.Fatal("the first table isn't in")
	}
	//by hand, and built again: it stays
	hand := replace(b.read("ShooterConstants.java"), "1430.0", "1433.0")
	b.write("ShooterConstants.java", hand)
	b.analyze()
	if b.read("ShooterConstants.java") != hand {
		t.Error("the same result went in twice")
	}
	b.flywheel(run, shotcam(1450))
	b.analyze()
	if !strings.Contains(b.read("ShooterConstants.java"), "asList(1450.0, 1451.0") {
		t.Error("the session's second table never got in")
	}
	b.flywheel(run, replace(shotcam(1460), "valid=true", "valid=false"))
	b.analyze()
	if !strings.Contains(b.read("ShooterConstants.java"), "asList(1450.0, 1451.0") {
		t.Error("an invalid table replaced a valid one")
	}
	//the wheel the same way
	b.flywheel("99990101-110000", goodWheel)
	b.analyze("FLYWHEEL_ACCEL_PER_VOLT = 112.5")
	b.flywheel("99990101-110000", replace(goodWheel, "112.5", "118.5"))
	b.analyze("FLYWHEEL_ACCEL_PER_VOLT = 118.5")
}

func TestATableFromNowhereIsRefused(t *testing.T) {
	b := newBench(t)
	b.flywheel("99990101-100000", shots("33,45,66", "1400,1500,1700"))
	b.flywheel("99990101-110000", shots("3.3,45,66", "1400,1500,1700"))
	b.flywheel("99990101-120000", shots("33,45,660", "1400,1500,1700"))
	b.analyze(`FLYWHEEL_SHOT_TUNE = "99990101-100000"`)
}

func TestAnotherHoodIsSaid(t *testing.T) {
	b := newBench(t)
	b.write("ShooterConstants.java", table+"    public static double SHOT_LAUNCH_ANGLE_DEGREES = 59, SHOT_RISE_INCHES = 48.46;\n")
	b.flywheel("99990101-100000", shotcam(1430))
	b.analyze()
	if strings.Contains(b.read("REPORT.md"), "Hood angle") {
		t.Error("59.12 is our 59")
	}
	b.flywheel("99990101-110000", replace(shotcam(1430), "59.12", "63.40"))
	b.analyze()
	if !strings.Contains(b.read("REPORT.md"), "99990101-110000 fits 63.4 deg") {
		t.Error(b.read("REPORT.md"))
	}
}

func TestWaitingIsWhatTheBuildTakes(t *testing.T) {
	rnd := rand.New(rand.NewSource(3))
	for range 60 {
		b := newBench(t)
		marker := ""
		for k := range 5 {
			name := fmt.Sprintf("99990101-1%d0000", k)
			text := []string{goodWheel, replace(goodWheel, "112.5", "900"), replace(goodWheel, "valid=true", "valid=false"), shots("33,45", "1400,1500"), shots("33,45", "1400,2900"), "shooter=old\nkind=wheel\nvalid=true\n"}[rnd.Intn(6)]
			b.flywheel(name, text)
			if rnd.Intn(5) == 0 {
				b.write("fly/agent/"+name+"/IGNORED", "")
			}
			if rnd.Intn(5) == 0 {
				marker = name
			}
		}
		src := b.read("TunedConstants.java")
		for _, key := range []string{"FLYWHEEL_AUTOTUNE", "FLYWHEEL_SHOT_TUNE"} {
			src = replace(src, key+` = ""`, key+` = "`+marker+`"`)
		}
		b.write("TunedConstants.java", src)
		wheel, table := Waiting(b.p.Flywheel, "wheel", marker), Waiting(b.p.Flywheel, "shots", marker)
		if wheel == "" {
			wheel = marker
		}
		if table == "" {
			table = marker
		}
		b.analyze(`FLYWHEEL_AUTOTUNE = "`+wheel+`"`, `FLYWHEEL_SHOT_TUNE = "`+table+`"`)
	}
}

// the robot's own logs as they are: a build changes nothing that's in the code now
func TestARealBuildKeepsTheCode(t *testing.T) {
	p := DefaultPaths()
	if !isFile(filepath.Join(at(p.Flywheel), "agent", "20280629-185133", "result.properties")) {
		t.Skip("no robot logs here")
	}
	b := newBench(t)
	real := p
	real.Constants, real.Report, real.Shooter = b.p.Constants, b.p.Report, b.p.Shooter
	for from, to := range map[string]string{p.Constants: "TunedConstants.java", p.Shooter: "ShooterConstants.java"} {
		s, err := os.ReadFile(at(from))
		if err != nil {
			t.Fatal(err)
		}
		b.write(to, string(s))
	}
	before, table := b.read("TunedConstants.java"), b.read("ShooterConstants.java")
	if _, err := Analyze(real); err != nil {
		t.Fatal(err)
	}
	if b.read("TunedConstants.java") != before || b.read("ShooterConstants.java") != table {
		t.Error("the build changes the constants")
	}
	//and with only an older turret run here
	may := ""
	eachRun(at(p.Turret), t.Logf, func(run *tunerRun) bool {
		if run.name < newAnalyzerFrom(before).name("TURRET_AUTOTUNE") && finished(run.r) && run.r.has("kp_far") && turretTrouble(run.r) == "" {
			may = filepath.Join(at(p.Turret), run.name, "result.csv")
		}
		return may != ""
	})
	if s, err := os.ReadFile(may); err == nil {
		b.write("turret/"+filepath.Base(filepath.Dir(may))+"/result.csv", string(s))
		real.Turret = b.p.Turret
		if _, err := Analyze(real); err != nil {
			t.Fatal(err)
		}
		if b.read("TunedConstants.java") != before {
			t.Errorf("%s replaced the newer turret run", may)
		}
	}
}

func newAnalyzerFrom(source string) *analyzer {
	a := newAnalyzer()
	a.readCurrent(source)
	return a
}
