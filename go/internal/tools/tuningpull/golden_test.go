package tuningpull

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// testdata/java: what the old Java TuningAnalyzer wrote from exactly these made inputs (its own filters, not these ports).
// BB_DUMP=folder writes the inputs there to run something else on them.

func triangle(i, period int) float64 {
	return math.Abs(float64(i%period)-float64(period)/2) / (float64(period) / 2)
}

// a tuner session: the hub's readings change every 2nd or 3rd loop, the battery sags, a few rows are broken
func madeSession(seed, rows int) string {
	noise := func(i, mod int) float64 { return float64((i*7919+seed*104729)%mod) - float64(mod/2) }
	var b strings.Builder
	b.WriteString("t, loop_ms ,extra_read_ms,fw_raw,fw_target,fw_vel,shooter_on,blocker_clear,fw_hub_volts,tu_raw,tu_target,tu_target_vel,tu_error,tu_vel,tu_hub_volts\n")
	t := 3.0
	for i := range rows {
		ms := 27 + noise(i, 9)
		t += ms / 1000
		if i%700 == 699 {
			t += 0.8
		}
		k := i / 2
		if i%5 == 4 {
			k = i / 3
		}
		raw := math.Round(1450 + 40*triangle(i, 260) + noise(k, 47))
		on, clear := 1, 0
		if i%900 > 800 {
			on = 0
		}
		if i%500 < 6 {
			clear = 1
		}
		turret := math.Round((triangle(i, 330)-0.5)*3000 + noise(k, 91))
		volts := 12.6 - 1.4*triangle(i, 420)
		line := fmt.Sprintf("%.4f,%g,%.2f,%g,%d,%.2f,%d,%d,%.3f,%g,%d,%g,%.1f,%.3f,%.3f", t, ms+2, 1.5+triangle(i, 7), raw, 1470, 1470+noise(i, 61)/2, on, clear, volts+noise(i, 13)/200, turret,
			1000*(i/600), 20*triangle(i, 90), noise(i, 71), noise(i, 141)*1.7, volts-0.1+noise(i, 11)/300)
		switch {
		case i%401 == 100:
			line = line[:len(line)/2]
		case i%401 == 200:
			line += ",,"
		case i%401 == 300:
			line = "1_0" + line[1:]
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func madeInputs(write func(name, text string)) {
	for k := range 3 {
		name := fmt.Sprintf("logs/TunerTeleOp/2028060%d-100000/", k+1)
		write(name+"loop.csv", madeSession(k, 2300+k*400))
		write(name+"meta.csv", fmt.Sprintf("key,value\nseparate_turret_hub,%v\nflywheel_voltage_sample_period,0.0%d\nflywheel_voltage_filter_tau,0.05\nturret_ticks_per_degree,44.4\n", k == 1, k+2))
	}
	write("logs/TunerTeleOp/20280604-100000/loop.csv", madeSession(9, 120)) // too few rows
	write("logs/TurretAutotune/20280602-100000/result.csv", turretRun+"kp_scale,0.6\ncalibrated_ticks_per_degree,52.0005\ncalibrated_aim_direction,-1\ncalibrated_encoder_sign,1.0\ncalibrated_home_heading,0\n"+
		"absolute_front_volts,1.23456\nabsolute_sign,-1\nabsolute_shaft_degrees_per_tick,-0.0905\npulse_wait_seconds,-1\npulse_zone_degrees,7.25\nmatch_score_before,7\nmatch_score_after,6.5\n")
	write("logs/DriveAutotune/20280602-110000/result.csv", "status,done\nforward_ks,0.0123456789\nforward_kv,0.0166\nforward_ka,1e-7\nforward_max_accel,120.05\nforward_max_decel,0\nforward_bandwidth,6.5\nforward_max_speed,70\nstrafe_ks,-3\nturn_ks,0.05\nturn_kv,0.1\n")
	write("logs/FlywheelAgent/agent/99990101-100000/result.properties", goodWheel)
	write("logs/FlywheelAgent/agent/99990101-110000/result.properties", replace(goodWheel, "112.5", "900"))
	write("logs/FlywheelAgent/agent/99990101-120000/result.properties", shots("33.05, 45.15,66.25", "1400.45,1500.25,1700.05"))
	write("tuning-data/tune-loop/accepted.csv", "loop,first\nsht_session,20280603-090000\nTURRET_KP_CLOSE,10.64\nTURRET_KD_FAR,0.29\nTURRET_NOPE,3\nTURRET_KI_FAR,-1\n")
	b, err := os.ReadFile("testdata/java/before.TunedConstants.java")
	if err != nil {
		panic(err)
	}
	//its turret run was newer than the made one, which an older one can't replace any more
	before := regexp.MustCompile(`(TURRET_AUTOTUNE|TURRET_CALIBRATION) = "[^"]*"`).ReplaceAllString(strings.ReplaceAll(string(b), "\r\n", "\n"), `$1 = ""`)
	write("TunedConstants.java", before)
	write("ShooterConstants.java", table)
}

func TestWritesWhatTheJavaWrote(t *testing.T) {
	dir := t.TempDir()
	if d := os.Getenv("BB_DUMP"); d != "" {
		dir = d
	}
	madeInputs(func(name, text string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	if os.Getenv("BB_DUMP") != "" {
		return
	}
	d := func(s string) string { return filepath.Join(dir, filepath.FromSlash(s)) }
	p := Paths{d("logs/TunerTeleOp"), d("TunedConstants.java"), d("REPORT.md"), d("logs/TurretAutotune"), d("logs/DriveAutotune"), d("tuning-data/tune-loop/accepted.csv"), d("logs/FlywheelAgent"), d("ShooterConstants.java")}
	before, shooter := "", ""
	for i := range 5 {
		if i > 0 {
			//from the start again: the same every time
			os.WriteFile(p.Constants, []byte(before), 0o644)
			os.WriteFile(p.Shooter, []byte(shooter), 0o644)
		}
		b, _ := os.ReadFile(p.Constants)
		s, _ := os.ReadFile(p.Shooter)
		before, shooter = string(b), string(s)
		if lines, err := Analyze(p); err != nil {
			t.Fatal(err, lines)
		}
		for _, f := range []string{"TunedConstants.java", "ShooterConstants.java", "REPORT.md"} {
			got, _ := os.ReadFile(d(f))
			want, err := os.ReadFile("testdata/java/" + f)
			if err != nil {
				t.Fatal(err)
			}
			g, w := strings.Split(strings.ReplaceAll(string(got), "\r\n", "\n"), "\n"), strings.Split(strings.ReplaceAll(string(want), "\r\n", "\n"), "\n")
			for k := range max(len(g), len(w)) {
				if k >= len(g) || k >= len(w) || g[k] != w[k] {
					t.Fatalf("%s line %d:\n  go   %q\n  java %q", f, k+1, g[min(k, len(g)-1)], w[min(k, len(w)-1)])
				}
			}
		}
	}
}

// Java would have stopped the build here, the first Go wrote `= Double.NaN` into the robot code
func TestBrokenReadTimesNeverReachTheRobot(t *testing.T) {
	for _, bad := range []string{"NaN", "Infinity"} {
		b := newBench(t)
		b.write("sessions/20280601-100000/loop.csv", strings.Replace(madeSession(1, 2300), ",2.50,", ","+bad+",", 1))
		before := b.read("TunedConstants.java")
		after := b.analyze()
		for _, k := range []string{"FLYWHEEL_VOLTAGE_SAMPLE_PERIOD", "FLYWHEEL_VOLTAGE_FILTER_TAU", "TURRET_VOLTAGE_SAMPLE_PERIOD"} {
			line := func(s string) string { _, s, _ = strings.Cut(s, k); s, _, _ = strings.Cut(s, ";"); return s }
			if line(before) != line(after) {
				t.Errorf("%s: %s%s, was%s", bad, k, line(after), line(before))
			}
		}
		if strings.Contains(b.read("REPORT.md"), "Flywheel voltage filter") {
			t.Error("a fit on a broken read time")
		}
	}
}

// the Java took a sag of Infinity V for a trusted fit
func TestBrokenTimesAreNoVoltageFit(t *testing.T) {
	b := newBench(t)
	lines := strings.Split(madeSession(1, 2300), "\n")
	for _, i := range []int{40, 700} {
		_, rest, _ := strings.Cut(lines[i], ",")
		lines[i] = "NaN," + rest
	}
	b.write("sessions/20280601-100000/loop.csv", strings.Join(lines, "\n"))
	b.analyze()
	if r := b.read("REPORT.md"); !strings.Contains(r, "FLYWHEEL_VOLTAGE_SAMPLE_PERIOD kept: no trusted voltage sag") {
		t.Error(r)
	}
}

// NaN gaps sort past every number, as in Java
func TestNaNTimesDontMoveTheMedianGap(t *testing.T) {
	s := &session{columns: map[string][]float64{}, rows: 241}
	tt, raw := make([]float64, s.rows), make([]float64, s.rows)
	for i := range tt {
		tt[i], raw[i] = float64(i)*0.02, 100+float64(i)
		if i%10 == 9 {
			tt[i] = math.NaN()
		}
	}
	s.columns["t"], s.columns["x"] = tt, raw
	if got := hubUpdatePeriod([]*session{s}, "x"); math.Abs(got-0.02) > 1e-9 {
		t.Errorf("%v", got)
	}
}

func TestPropertiesLikeJava(t *testing.T) {
	for text, want := range map[string]string{
		"a=1\r\nb : 2\rc 3\n":                     "a=1|b=2|c=3",
		"  # no\n! no\n\n\ta\\=b = \\ x \n":       "a=b= x ",
		"a=1\\\n   2\\\\\nb=\\u0041\\t":           "a=12\\|b=A\t",
		"\\\n#not data\na=1":                      "a=1",
		"a=1\na=2\n=3":                            "a=2|=3",
		"sdk.dir=C\\:\\\\Users\\\\x y\\\\Sdk\r\n": `sdk.dir=C:\Users\x y\Sdk`,
	} {
		p, err := parseProperties(text)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, k := range p.keys {
			got = append(got, k+"="+p.m[k])
		}
		if g := strings.Join(got, "|"); g != want {
			t.Errorf("%q: %q, not %q", text, g, want)
		}
	}
	if _, err := parseProperties(`a=\u00zz`); err == nil {
		t.Error("a broken \\u went through")
	}
}

func TestRowsLikeJava(t *testing.T) {
	for line, want := range map[string]string{"1,2,3": "[1 2 3]", "1,2,3,,": "[1 2 3]", "1,,3": "[]", "1,2": "[]", "1,2,3,4": "[]", "": "[]", ",,,": "[]", " 1, 2f,NaN": "[1 2 NaN]", "1_0,2,3": "[]", "0x1p3d,-.5,+1e2": "[8 -0.5 100]", "1,2,nan": "[]"} {
		if got := fmt.Sprint(appendRow([]float64{}, line, 3)); got != want {
			t.Errorf("%q: %s, not %s", line, got, want)
		}
	}
}
