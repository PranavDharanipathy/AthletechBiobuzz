package tuningpull

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"biobuzz/internal/repo"
)

type analyzer struct {
	values  map[string]string
	current map[string]float64
	report  []string
	applied []string // run folders whose result goes in
	log     []string
}

func newAnalyzer() *analyzer {
	return &analyzer{values: map[string]string{}, current: map[string]float64{}}
}

func (a *analyzer) put(key, value string)           { a.values[key] = value }
func (a *analyzer) putNumber(key string, v float64) { a.put(key, number(v)) }
func (a *analyzer) putName(key, name string)        { a.put(key, "\""+name+"\"") }
func (a *analyzer) name(key string) string          { return strings.ReplaceAll(a.values[key], "\"", "") }

func (a *analyzer) add(format string, args ...any) {
	a.report = append(a.report, "- "+fmt.Sprintf(format, args...))
}

func (a *analyzer) say(format string, args ...any) {
	a.log = append(a.log, "tuning: "+fmt.Sprintf(format, args...))
}

// keeps what the code has now
func (a *analyzer) keep(key, why string) {
	if v, ok := a.current[key]; ok {
		a.putNumber(key, v)
	}
	if why != "" {
		a.add("%s kept: %s.", key, why)
	}
}

func (a *analyzer) keepAll(why string, keys ...string) {
	for i, k := range keys {
		if i > 0 {
			why = ""
		}
		a.keep(k, why)
	}
}

var constant = regexp.MustCompile(`(?m)^\s*public static (String|double) (\w+) = ([^;]*);`)

func (a *analyzer) readCurrent(source string) {
	for _, m := range constant.FindAllStringSubmatch(source, -1) {
		typ, key, value := m[1], m[2], m[3]
		if typ == "String" {
			a.put(key, value)
			continue
		}
		v, ok := parseDouble(strings.TrimPrefix(value, "Double."))
		if !ok {
			a.say("can't read TunedConstants.%s = %s, left as it is", key, value)
			a.put(key, value)
			continue
		}
		a.current[key] = v
		a.putNumber(key, v)
	}
}

// what a TunedConstants from before a mechanism's keys existed starts with
var (
	flywheelDefaults = [][2]string{
		{"FLYWHEEL_AUTOTUNE", `""`}, {"FLYWHEEL_ACCEL_PER_VOLT", "105"}, {"FLYWHEEL_KV", "0.0019"}, {"FLYWHEEL_KS", "0.6"},
		{"FLYWHEEL_FRICTION_F0", "1.6"}, {"FLYWHEEL_FRICTION_F1", "3.2"}, {"FLYWHEEL_FRICTION_F2", "0.5"}, {"FLYWHEEL_SOFTNESS", "1"},
		{"FLYWHEEL_KP_FAR", "0.15"}, {"FLYWHEEL_KP_CLOSE", "0.1"}, {"FLYWHEEL_KD", "0.00039"}, {"FLYWHEEL_SHOT_TUNE", `""`},
	}
	turretDefaults = [][2]string{{"TURRET_ABSOLUTE_FRONT_VOLTS", "Double.NaN"}, {"TURRET_ABSOLUTE_SIGN", "0"}}
)

func (a *analyzer) defaults(d [][2]string) {
	for _, kv := range d {
		if _, ok := a.values[kv[0]]; !ok {
			a.put(kv[0], kv[1])
		}
	}
}

// name:S is a String, "" an empty line
var layout = strings.Split(`SESSIONS:S||LOOP_TIME_MS|`+
	`|FLYWHEEL_VOLTAGE_SAMPLE_PERIOD|FLYWHEEL_VOLTAGE_FILTER_TAU|`+
	`|TURRET_VOLTAGE_SAMPLE_PERIOD|TURRET_VOLTAGE_FILTER_TAU|`+
	`|FLYWHEEL_FILTER_MIN_BANDWIDTH|FLYWHEEL_FILTER_MAX_BANDWIDTH|FLYWHEEL_FILTER_SCORE_MEMORY|FLYWHEEL_FILTER_STALE_TIME|`+
	`|TURRET_FILTER_MIN_BANDWIDTH|TURRET_FILTER_MAX_BANDWIDTH|TURRET_FILTER_SCORE_MEMORY|TURRET_FILTER_STALE_TIME|`+
	`|SHOT_GATE_ENTER_BAND|SHOT_GATE_HOLD_BAND|SHOT_GATE_DWELL|`+
	`|FLYWHEEL_AUTOTUNE:S|FLYWHEEL_ACCEL_PER_VOLT|FLYWHEEL_KV|FLYWHEEL_KS|FLYWHEEL_FRICTION_F0|FLYWHEEL_FRICTION_F1|FLYWHEEL_FRICTION_F2|FLYWHEEL_SOFTNESS|FLYWHEEL_KP_FAR|FLYWHEEL_KP_CLOSE|FLYWHEEL_KD|FLYWHEEL_SHOT_TUNE:S|`+
	`|TURRET_TICKS_PER_DEGREE|TURRET_AIM_DIRECTION|TURRET_ENCODER_SIGN|TURRET_CALIBRATION:S|TURRET_ABSOLUTE_FRONT_VOLTS|TURRET_ABSOLUTE_SIGN|`+
	`|TURRET_GAIN|TURRET_KINETIC_FRICTION|TURRET_BREAKAWAY_FRICTION|TURRET_KP_FAR|TURRET_KP_CLOSE|TURRET_KI_FAR|TURRET_KI_CLOSE|TURRET_KD_FAR|TURRET_KD_CLOSE|TURRET_K_HOLD_VOLTS|TURRET_FRICTION_DEADBAND_DEGREES|TURRET_MAX_I|TURRET_STRIBECK_DEGREES_PER_SECOND|TURRET_PULSE_OVER_BREAKAWAY_VOLTS|TURRET_PULSE_WAIT_SECONDS|TURRET_PULSE_ZONE_DEGREES|TURRET_FRICTION_RAMP_DEGREES_PER_SECOND|TURRET_RATE_FEEDFORWARD_SCALE|TURRET_AUTOTUNE:S|TUNE_LOOP_SHT:S|`+
	`|DRIVE_FORWARD_KS|DRIVE_FORWARD_KV|DRIVE_FORWARD_KA|DRIVE_FORWARD_MAX_ACCEL|DRIVE_FORWARD_MAX_DECEL|DRIVE_FORWARD_BANDWIDTH`+
	`|DRIVE_STRAFE_KS|DRIVE_STRAFE_KV|DRIVE_STRAFE_KA|DRIVE_STRAFE_MAX_ACCEL|DRIVE_STRAFE_MAX_DECEL|DRIVE_STRAFE_BANDWIDTH`+
	`|DRIVE_TURN_KS|DRIVE_TURN_KV|DRIVE_TURN_KA|DRIVE_TURN_MAX_ACCEL|DRIVE_TURN_MAX_DECEL|DRIVE_TURN_BANDWIDTH|DRIVE_AUTOTUNE:S|`+
	`|LOOP_TIME_P95_MS|FLYWHEEL_VIBRATION_RMS|TURRET_VIBRATION_RMS`, "|")

// a constant nothing knows a value for can't be written: the robot code wouldn't compile
func (a *analyzer) constantsSource() (string, error) {
	var b strings.Builder
	b.WriteString("package org.firstinspires.ftc.teamcode.Constants;\n\n//generated every build, don't edit\npublic class TunedConstants {\n\n")
	var missing []string
	for _, key := range layout {
		if key == "" {
			b.WriteByte('\n')
			continue
		}
		key, isString := strings.CutSuffix(key, ":S")
		typ := "double"
		if isString {
			typ = "String"
		}
		value, ok := a.values[key]
		if !ok {
			missing = append(missing, key)
		}
		fmt.Fprintf(&b, "    public static %s %s = %s;\n", typ, key, value)
	}
	b.WriteString("}\n")
	if missing != nil {
		return "", fmt.Errorf("no value for %s", strings.Join(missing, ", "))
	}
	return b.String(), nil
}

func (a *analyzer) reportText(sessions []*session) string {
	var b strings.Builder
	b.WriteString("# Tuning report\n\nFrom TunerTeleOp sessions:")
	for _, s := range sessions {
		fmt.Fprintf(&b, " %s (%d rows)", s.name, s.rows)
	}
	b.WriteString("\n\nWritten into `TeamCode/.../Constants/TunedConstants.java`. The flywheel model, gains and shot table come from the two-motor flywheel tuners, the turret model from the Turret Autotuner.\n\n")
	for _, line := range a.report {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// Paths are the analyzer's inputs and outputs; relative ones are in the repo.
type Paths struct {
	Sessions, Constants, Report, Turret, Drive, Accepted, Flywheel, Shooter string
}

func DefaultPaths() Paths {
	c := repo.TeamCode + "/Constants/"
	return Paths{"logs/TunerTeleOp", c + "TunedConstants.java", "tuning-data/REPORT.md", "logs/TurretAutotune", "logs/DriveAutotune", "tuning-data/tune-loop/accepted.csv", "logs/FlywheelAgent", c + "ShooterConstants.java"}
}

func at(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return repo.Path(p)
}

// the constants as they are now: the file to be written, else the repo's, else the last commit's
func currentSource(path string) (string, error) {
	src, err := readText(at(path))
	if err == nil {
		return src, nil
	}
	rel := DefaultPaths().Constants
	if s, e := readText(repo.Path(rel)); e == nil {
		return s, nil
	}
	if s, e := repo.Git("show", "HEAD:"+rel); e == nil && s != "" {
		return s, nil
	}
	return "", err
}

// Analyze turns the pulled tuner runs into TunedConstants.java, the ShooterConstants shot table and the report. It returns what it did, a line each.
func Analyze(p Paths) ([]string, error) {
	return analyze(p, func() (string, error) { return currentSource(p.Constants) })
}

// AnalyzeFrom starts from this TunedConstants.java instead of the file's (the tests: from the values the robot code runs with)
func AnalyzeFrom(p Paths, constants string) ([]string, error) {
	return analyze(p, func() (string, error) { return constants, nil })
}

func analyze(p Paths, current func() (string, error)) ([]string, error) {
	a := newAnalyzer()
	var sessions []*session
	var turret, calibration, drive *tunerRun
	var flywheel []*flywheelRun
	loads := []func(*analyzer){
		func(a *analyzer) { sessions = loadSessions(at(p.Sessions), a.say) },
		func(a *analyzer) { turret, calibration = turretRuns(at(p.Turret), a.say) },
		func(a *analyzer) {
			eachRun(at(p.Drive), a.say, func(run *tunerRun) bool {
				if finished(run.r) && usable(run.name, a.say, driveTrouble(run.r)) {
					drive = run
				}
				return drive != nil
			})
		},
		func(a *analyzer) { flywheel = flywheelRuns(at(p.Flywheel), a.say) },
	}
	logs := make([]*analyzer, len(loads))
	parallel(len(loads), func(i int) {
		logs[i] = newAnalyzer()
		loads[i](logs[i])
	})
	for _, l := range logs {
		a.log = append(a.log, l.log...)
	}

	if len(sessions) == 0 && turret == nil && calibration == nil && drive == nil && !isFile(at(p.Accepted)) && len(flywheel) == 0 {
		a.say("no TunerTeleOp sessions or Turret / Drivetrain / Flywheel tuner results, TunedConstants left alone")
		return a.log, nil
	}
	src, err := current()
	if err != nil {
		return a.log, fmt.Errorf("no TunedConstants to start from (%w)", err)
	}
	a.readCurrent(src)
	if len(sessions) > 0 {
		have := a.name("SESSIONS")
		newest := stampOf(have[strings.LastIndexAny(have, ", ")+1:])
		if now := sessions[len(sessions)-1].name; newest > now && !isFile(filepath.Join(at(p.Sessions), newest, "loop.csv")) {
			a.add("TunerTeleOp values kept: they come from %s, newer than %s, the newest one here.", newest, now)
			a.say("TunerTeleOp session %s is older than %s in the code, which isn't here: not used", now, newest)
		} else {
			a.sessions(sessions)
		}
	}
	was := a.name("TURRET_AUTOTUNE")
	a.driveModel(a.notOlder(drive, "DRIVE_AUTOTUNE", p.Drive))
	a.turretCalibration(a.notOlder(calibration, "TURRET_CALIBRATION", p.Turret))
	a.turretModel(a.notOlder(turret, "TURRET_AUTOTUNE", p.Turret))
	if turret == nil && stampOf(was) != "" {
		//its run isn't here, but it's what the code has
		turret = &tunerRun{name: was}
	}
	a.reviewed(p.Accepted, turret)
	a.flywheelModel(flywheel)
	shots := a.flywheelShots(flywheel, p.Shooter)

	constants, err := a.constantsSource()
	if err != nil {
		return a.log, err
	}
	if err := shots(); err != nil {
		return a.log, err
	}
	changed, err := writeIfChanged(at(p.Constants), constants)
	if err != nil {
		return a.log, err
	}
	for _, folder := range a.applied {
		if err := MarkApplied(folder); err != nil {
			a.say("couldn't note in %s that it's in the code: %v", folder, err)
		}
	}
	if _, err := writeIfChanged(at(p.Report), a.reportText(sessions)); err != nil {
		return a.log, err
	}
	what := "unchanged"
	if changed {
		what = "UPDATED"
	}
	a.say("%d session(s), TunedConstants %s, see %s", len(sessions), what, filepath.FromSlash(p.Report))
	return a.log, nil
}
