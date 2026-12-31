package tuningpull

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	FlywheelShooter = "two_motor_1_2"
	MinShotSpeed    = 800
	MaxShotSpeed    = 2300
	//the grid of shots is 33-72 in, Shot Cam's page takes 30-75
	MinShotDistance = 30
	MaxShotDistance = 75
)

type flywheelRun struct {
	name, folder string
	r            *pairs
}

func (f *flywheelRun) get(key string) string { return trim(f.r.m[key]) }

// WheelKeys: what a wheel run writes, with the range it must be in (flywheel-agent refuses by the same ones)
var WheelKeys = []struct {
	Key    string
	Lo, Hi float64
}{
	{"accel_per_volt", 20, 500},
	{"kv", 0.0008, 0.009},
	{"ks", -0.3, 3},
	{"friction_f0", 0, 6},
	{"friction_f1", 0, 8},
	{"friction_f2", 0, 6},
	{"softness", 0.4, 1.8},
	{"kp_far", math.SmallestNonzeroFloat64, math.MaxFloat64},
	{"kp_close", math.SmallestNonzeroFloat64, math.MaxFloat64},
	{"kd", math.SmallestNonzeroFloat64, math.MaxFloat64},
}

// two-motor shooter sessions only, newest first. anything else was the old shooter
func flywheelRuns(dir string, warn warner) []*flywheelRun {
	dir = filepath.Join(dir, "agent")
	names := runs(dir)
	got := make([]*flywheelRun, len(names))
	bad := make([]error, len(names))
	parallel(len(names), func(i int) {
		result := filepath.Join(dir, names[i], "result.properties")
		//"20280629-185540 - Copy" would be the newest of all
		if !stamp.MatchString(names[i]) || !isFile(result) || isFile(filepath.Join(dir, names[i], "IGNORED")) {
			return
		}
		r, err := readProperties(result)
		if err != nil {
			bad[i] = err
			return
		}
		if run := (&flywheelRun{names[i], filepath.Join(dir, names[i]), r}); run.get("shooter") == FlywheelShooter {
			got[i] = run
		}
	})
	var out []*flywheelRun
	for i, run := range got {
		if bad[i] != nil {
			warn("flywheel run %s skipped: can't read result.properties (%v)", names[i], bad[i])
		}
		if run != nil {
			out = append(out, run)
		}
	}
	return out
}

const appliedFile = "APPLIED"

// MarkApplied notes in a run's folder which result went into the code: the tuner may save another one under the same name (Shot Cam's
// page does with every table)
func MarkApplied(folder string) error {
	sum, err := fileSum(filepath.Join(folder, "result.properties"))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, appliedFile), []byte(sum+"\n"), 0o644)
}

// Rewritten: this run is in the code, but not with the result that's there now
func Rewritten(folder string) bool {
	was, err := readText(filepath.Join(folder, appliedFile))
	if err != nil {
		return false
	}
	sum, err := fileSum(filepath.Join(folder, "result.properties"))
	return err == nil && trim(was) != sum
}

func (f *flywheelRun) old(applied string) bool {
	return f.name < applied || f.name == applied && !Rewritten(f.folder)
}

func (f *flywheelRun) trouble() string {
	if f.get("valid") != "true" {
		return "the tuner marked it not valid (" + f.get("failure") + ")"
	}
	if f.get("kind") == "shots" {
		_, _, bad := shotTable(f)
		return bad
	}
	for _, k := range WheelKeys {
		if v := parse(f.get(k.Key)); !finite(v) || v < k.Lo || v > k.Hi {
			return k.Key + " = '" + f.get(k.Key) + "' is missing or out of range"
		}
	}
	return ""
}

// Waiting is the run of this kind (wheel, shots) that the next build puts into the code that has "applied" now, "" if there is none
func Waiting(dir, kind, applied string) string {
	for _, run := range flywheelRuns(at(dir), func(string, ...any) {}) {
		if run.get("kind") != kind {
			continue
		}
		if run.old(applied) {
			return ""
		}
		if run.trouble() == "" {
			return run.name
		}
	}
	return ""
}

func (a *analyzer) skipFlywheel(run *flywheelRun, why string) {
	a.add("Flywheel run %s skipped: %s.", run.name, why)
	a.say("flywheel run %s skipped: %s", run.name, why)
}

// each wheel run is written once, so gains the tune loop or a person changed after it stay
func (a *analyzer) flywheelModel(all []*flywheelRun) {
	a.defaults(flywheelDefaults)
	applied := a.name("FLYWHEEL_AUTOTUNE")
	for _, run := range all {
		if run.get("kind") != "wheel" {
			continue
		}
		if run.old(applied) {
			a.add("Flywheel model and gains kept: %s is already in, nothing newer is usable.", applied)
			return
		}
		if why := run.trouble(); why != "" {
			a.skipFlywheel(run, why)
			continue
		}
		for _, k := range WheelKeys {
			a.putNumber("FLYWHEEL_"+strings.ToUpper(k.Key), parse(run.get(k.Key)))
		}
		a.putName("FLYWHEEL_AUTOTUNE", run.name)
		a.applied = append(a.applied, run.folder)
		a.add("**Flywheel model and gains** from %s: %s ticks/s2 per V, kv %s, ks %s.", run.name, run.get("accel_per_volt"), run.get("kv"), run.get("ks"))
		a.say("flywheel model and gains from %s", run.name)
		return
	}
	a.add("Flywheel model and gains kept: no usable two-motor wheel run pulled.")
}

func shotTable(run *flywheelRun) (d, v []string, bad string) {
	distances, velocities := split(run.get("distances")), split(run.get("velocities"))
	if len(distances) < 2 || len(distances) != len(velocities) {
		return nil, nil, "the shot table needs 2+ distances and one speed each, got " + number(float64(len(distances))) + " and " + number(float64(len(velocities)))
	}
	last := 0.0
	for i := range distances {
		raw, speed := parse(distances[i]), parse(velocities[i])
		distance := round(raw, 1)
		if !finite(raw) || distance <= last {
			return nil, nil, "distances must be numbers that rise, got '" + run.get("distances") + "'"
		}
		if distance < MinShotDistance || distance > MaxShotDistance {
			return nil, nil, "distance '" + trim(distances[i]) + "' is outside " + number(MinShotDistance) + "-" + number(MaxShotDistance)
		}
		if !finite(speed) || speed < MinShotSpeed || speed > MaxShotSpeed {
			return nil, nil, "speed '" + trim(velocities[i]) + "' is outside " + number(MinShotSpeed) + "-" + number(MaxShotSpeed)
		}
		last = distance
		d = append(d, fixed(distance, 1))
		v = append(v, fixed(speed, 1))
	}
	return d, v, ""
}

// each shot session is written into ShooterConstants once, so later hand edits to the table stay. The write waits until the rest is known good
func (a *analyzer) flywheelShots(all []*flywheelRun, shooter string) (write func() error) {
	nothing := func() error { return nil }
	applied := a.name("FLYWHEEL_SHOT_TUNE")
	for _, run := range all {
		if run.get("kind") != "shots" {
			continue
		}
		if run.old(applied) {
			return nothing
		}
		if why := run.trouble(); why != "" {
			a.skipFlywheel(run, why)
			continue
		}
		d, v, _ := shotTable(run)
		src, _ := readText(at(shooter))
		src, ok1 := replaceList(src, "FLYWHEEL_DISTANCES", strings.Join(d, ", "))
		src, ok2 := replaceList(src, "FLYWHEEL_VELOCITIES", strings.Join(v, ", "))
		if !ok1 || !ok2 {
			a.skipFlywheel(run, "couldn't find the FLYWHEEL_DISTANCES / FLYWHEEL_VELOCITIES lines in "+filepath.FromSlash(shooter))
			return nothing
		}
		a.putName("FLYWHEEL_SHOT_TUNE", run.name)
		a.applied = append(a.applied, run.folder)
		if m := launchAngle.FindStringSubmatch(src); m != nil {
			if now, fit := parse(m[1]), parse(run.get("angle")); math.Abs(fit-now) > 1.5 {
				a.add("**Hood angle:** %s fits %s deg, ShooterConstants.SHOT_LAUNCH_ANGLE_DEGREES is %s: change it (and SHOT_RISE_INCHES) by hand if the hood was moved.", run.name, fixed(fit, 1), number(now))
				a.say("shot run %s fits a hood of %s deg, the code has %s: by hand, if the hood was moved", run.name, fixed(fit, 1), number(now))
			}
		}
		a.add("**Shot table** from %s: %d distances written into ShooterConstants.", run.name, len(d))
		a.say("shot table from %s written into %s", run.name, filepath.FromSlash(shooter))
		return func() error {
			_, err := writeIfChanged(at(shooter), src)
			return err
		}
	}
	return nothing
}

var launchAngle = regexp.MustCompile(`SHOT_LAUNCH_ANGLE_DEGREES = ([0-9.]+)`)

func replaceList(source, name, list string) (string, bool) {
	m := regexp.MustCompile(`\b` + name + ` = new ArrayList<>\(Arrays\.asList\(([^)]*)\)\)`).FindStringSubmatchIndex(source)
	if m == nil {
		return source, false
	}
	return source[:m[2]] + list + source[m[3]:], true
}
