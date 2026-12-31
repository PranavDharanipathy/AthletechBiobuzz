package tuneloop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"biobuzz/internal/logdirs"
	. "biobuzz/internal/tools/matchreview/pyfmt"
)

const madeSession = "20280601-100005"

func withMarkers(t *testing.T, wheel, turret string) {
	t.Helper()
	src := strings.Replace(get(t, Constants("TunedConstants.java")), "public class TunedConstants {", "public class TunedConstants {\n    public static String FLYWHEEL_AUTOTUNE = \""+wheel+"\";\n    public static String FLYWHEEL_SHOT_TUNE = \"\";\n    public static String TURRET_AUTOTUNE = \""+turret+"\";", 1)
	put(t, Constants("TunedConstants.java"), src)
}

func gone(t *testing.T, path string) {
	t.Helper()
	t.Cleanup(func() { os.RemoveAll(path) })
}

const wheelRun = "shooter=two_motor_1_2\nkind=wheel\nvalid=true\naccel_per_volt=112.5\nkv=0.0021\nks=0.55\nfriction_f0=0.35\nfriction_f1=1.25\nfriction_f2=0.6\nsoftness=1.2\nkp_far=0.14\nkp_close=0.093\nkd=0.00036\n"
const turretRun = "status,done\nticks_per_degree,44.4\ngain,6000\nkp_far,4.2\nkp_close,7.1\n"

// what the SHT kept before a new Flywheel or Turret Autotuner run went over that run's numbers
func TestAnOldSessionNeverReplacesANewerAutotune(t *testing.T) {
	const before, after = "20280530-100000", "20280602-100000"
	for _, c := range []struct {
		name, wheel, turret, from string
		pulled                    string
		flywheel, turretReady     bool
	}{
		{"both older than the session", before, before, "", "", true, true},
		{"wheel tuned after it", after, before, "", "", false, true},
		{"turret tuned after it", before, after, "", "", true, false},
		{"the clock went back: played on the newest", after, after, after + " " + after, "", true, true},
		{"played on another wheel run", before, before, "20280529-100000 " + before, "", false, true},
		{"played on another turret run", before, before, before + " 20280529-100000", "", true, false},
		{"a new wheel run waits for the build", before, before, before + " " + before, "wheel", false, true},
		{"a new turret run waits for the build", before, before, before + " " + before, "turret", true, false},
		{"a bad wheel run waits", before, before, before + " " + before, "bad", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			fixture(t)
			withMarkers(t, c.wheel, c.turret)
			from := shtPath(madeSession, "from.txt")
			gone(t, from)
			os.Remove(from)
			if c.from != "" {
				put(t, from, c.from)
			}
			waiting := filepath.Join(logdirs.FlywheelAgent(), "agent", after)
			turret := filepath.Join(logdirs.TurretAutotune(), after)
			gone(t, waiting)
			gone(t, turret)
			switch c.pulled {
			case "wheel":
				put(t, filepath.Join(waiting, "result.properties"), wheelRun)
			case "bad":
				put(t, filepath.Join(waiting, "result.properties"), strings.Replace(wheelRun, "valid=true", "valid=false", 1))
			case "turret":
				put(t, filepath.Join(turret, "result.csv"), turretRun)
			}
			out := stdout(t, func() error { return analyze("L") })
			_, ready, _ := strings.Cut(out, "\nReady: ")
			ready, _, _ = strings.Cut(ready, "\n")
			if strings.Contains(ready, "flywheel ") != c.flywheel || strings.Contains(ready, "turret ") != c.turretReady {
				t.Errorf("ready: %s\n%s", ready, out)
			}
			kp := func() string {
				return javaValue(t, "FlywheelConstants.java", "TunedConstants.java", "FLYWHEEL_KP_CLOSE")
			}
			was := kp()
			stdout(t, func() error { return apply(Values{"name": "L", "only": "flywheel,turret"}) })
			if (kp() != was) != c.flywheel {
				t.Errorf("kp_close %s -> %s", was, kp())
			}
			if a := get(t, filepath.Join(loops(), "accepted.csv")); !strings.Contains(a, "\nfrom_turret,"+c.turret+"\n") {
				t.Error(a)
			}
		})
	}
}

// the number a constant has, in whichever of the files names it
func javaValue(t *testing.T, coefficients, tuned, key string) string {
	t.Helper()
	for _, s := range coefficientSpans(get(t, Constants(coefficients)))[1:2] {
		if !strings.HasPrefix(s.text, tunedPrefix) {
			return s.text
		}
	}
	text, _, _, _ := JavaField(get(t, Constants(tuned)), key)
	return text
}

// a plan is for the code it was made on: a run or a table that went in since makes it old
func TestAPlanForOtherCodeIsRefused(t *testing.T) {
	for _, change := range []string{"wheel", "table"} {
		fixture(t)
		withMarkers(t, "20280530-100000", "20280530-100000")
		shooter := get(t, Constants("ShooterConstants.java"))
		stdout(t, func() error { return analyze("L") })
		if change == "wheel" {
			src, ok := SetConstant(get(t, Constants("TunedConstants.java")), "FLYWHEEL_AUTOTUNE", `"20280602-100000"`)
			if !ok {
				t.Fatal("no marker")
			}
			put(t, Constants("TunedConstants.java"), src)
		} else {
			_, from, _, ok := JavaField(shooter, "FLYWHEEL_VELOCITIES")
			if !ok {
				t.Fatal("no table")
			}
			put(t, Constants("ShooterConstants.java"), shooter[:from]+strings.Replace(shooter[from:], "asList(", "asList(1999.0, ", 1))
		}
		before := get(t, Constants("TunedConstants.java")) + get(t, Constants("FlywheelConstants.java")) + get(t, Constants("ShooterConstants.java"))
		var err error
		stdout(t, func() error { err = apply(Values{"name": "L"}); return nil })
		if err == nil || !strings.Contains(err.Error(), "analyze again") {
			t.Errorf("%s changed since analyze: %v", change, err)
		}
		if get(t, Constants("TunedConstants.java"))+get(t, Constants("FlywheelConstants.java"))+get(t, Constants("ShooterConstants.java")) != before {
			t.Error("something was written")
		}
		put(t, Constants("ShooterConstants.java"), shooter)
	}
}

// a fit that leaves the table alone isn't a change, a fit that fails stops everything
func TestApplySaysOnlyWhatHappened(t *testing.T) {
	fixture(t)
	stdout(t, func() error { return analyze("L") })
	capture = func(args ...string) (string, bool, error) {
		return "proposed FLYWHEEL_VELOCITIES: [1440, 1475]  (was [1440, 1475])\n  no change: the balls went in\n", true, nil
	}
	if out := stdout(t, func() error { return apply(Values{"name": "L"}) }); strings.Contains(out[strings.LastIndex(out, "- 20"):], "FLYWHEEL_VELOCITIES") {
		t.Error("it says the table changed: " + out)
	}
	fixture(t)
	stdout(t, func() error { return analyze("L") })
	capture = func(args ...string) (string, bool, error) { return "the fit has no answer", false, nil }
	before := get(t, Constants("TunedConstants.java")) + get(t, Constants("FlywheelConstants.java"))
	var err error
	stdout(t, func() error { err = apply(Values{"name": "L"}); return nil })
	if err == nil || get(t, Constants("TunedConstants.java"))+get(t, Constants("FlywheelConstants.java")) != before {
		t.Errorf("the table fit failed and the rest went in (%v)", err)
	}
}

// the hub's clock went back: the session is named after the runs before it, the robot log by the clock
func TestTheRunIsFoundByTheClock(t *testing.T) {
	const session = "20280629-190001"
	gone(t, filepath.Join(logdirs.SHT(), session))
	gone(t, filepath.Join(logdirs.Runs(), "20261231-120003-ShooterHyperTuner"))
	put(t, shtPath(session, "clock.txt"), "20261231-120005")
	put(t, filepath.Join(logdirs.Runs(), "20261231-120003-ShooterHyperTuner", "x"), "")
	if r := pickRun(session); r != "20261231-120003-ShooterHyperTuner" {
		t.Errorf("%q", r)
	}
}
