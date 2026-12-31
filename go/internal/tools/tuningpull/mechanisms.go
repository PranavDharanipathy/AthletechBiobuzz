package tuningpull

import (
	"math"
	"path/filepath"
	"regexp"
	"strings"
)

type warner func(format string, a ...any)

// an autotuner's run folder with its result.csv
type tunerRun struct {
	name string
	r    *pairs
}

var tunerStamp = regexp.MustCompile(`^\d{8}-\d{6}(-[a-z]+)?$`)

// "" for a name that is no run ("none yet: ...")
func stampOf(name string) string {
	if tunerStamp.MatchString(name) {
		return name
	}
	return ""
}

// a run from before the one the code has goes in only if that one is here and was thrown out: on a computer without the newer runs the build
// put the old turret back
func (a *analyzer) notOlder(run *tunerRun, marker, dir string) *tunerRun {
	have := stampOf(a.name(marker))
	if run == nil || run.name >= have || isFile(filepath.Join(at(dir), have, "result.csv")) {
		return run
	}
	a.add("%s kept: %s is newer than %s, the newest usable one here.", marker, have, run.name)
	a.say("%s is older than %s in the code (%s), which isn't here: not used", run.name, have, marker)
	return nil
}

func finished(r *pairs) bool { return r.m["status"] == "done" }

// runs with an IGNORED file or an unreadable result never count
func eachRun(dir string, warn warner, visit func(run *tunerRun) (stop bool)) {
	for _, name := range runs(dir) {
		result := filepath.Join(dir, name, "result.csv")
		if !tunerStamp.MatchString(name) || !isFile(result) || isFile(filepath.Join(dir, name, "IGNORED")) {
			continue
		}
		r, err := readKeyValues(result, false)
		if err != nil {
			warn("%s skipped: %v", name, err)
			continue
		}
		if visit(&tunerRun{name, r}) {
			return
		}
	}
}

func newestRun(dir string, warn warner, good func(r *pairs) bool) (out *tunerRun) {
	eachRun(dir, warn, func(run *tunerRun) bool {
		if good(run.r) {
			out = run
		}
		return out != nil
	})
	return out
}

// NewestFinished is the folder of the newest finished tuner run in dir, "" if there is none
func NewestFinished(dir string) string {
	if run := newestRun(at(dir), func(string, ...any) {}, finished); run != nil {
		return run.name
	}
	return ""
}

// EachKeyValue reads a result.csv; of a key that is there twice the first counts
func EachKeyValue(path string, visit func(key, value string)) error {
	p, err := readKeyValues(at(path), false)
	if err != nil {
		return err
	}
	for _, k := range p.keys {
		visit(k, p.m[k])
	}
	return nil
}

// the teeth and the encoder: exact. Marks by eye were up to 2.2 % off
const (
	gearTicks = 4000 * 4 / 360.0
	markError = 0.10
)

// why a finished tune isn't the robot's, "" = fine. The tuners stop for these themselves since 2026-12-30; an older app doesn't
func turretTrouble(r *pairs) string {
	tpd, ok := parseDouble(r.m["ticks_per_degree"])
	if !ok {
		tpd = 68.27
	}
	if g := r.number("gain") / tpd; g > 0 && g < 95 && r.m["slow_accepted"] == "" {
		return "the turret turned at " + fixed(g, 0) + " deg/s per V, it does 125-150: one of its two servos was out"
	}
	if s := r.number("score_after"); s > 20 {
		return "it ended at " + fixed(s, 1) + " on the steps (2-8 is right): something broke during the run"
	}
	return ""
}

func driveTrouble(r *pairs) string {
	for _, x := range []struct {
		axis     string
		low, top float64
	}{{"forward", 40, 160}, {"strafe", 30, 160}, {"turn", 3, 20}} {
		ks, kv := r.number(x.axis+"_ks"), r.number(x.axis+"_kv")
		if !(kv > 0) {
			continue
		}
		if !(ks > 0) {
			ks = 0
		}
		if v := (1 - ks) / kv; v < x.low || v > x.top {
			return x.axis + " at full power would be " + fixed(v, 1) + ", this robot does " + fixed(x.low, 0) + "-" + fixed(x.top, 0) + ": a wall was in the way?"
		}
	}
	return ""
}

func calibrationTrouble(r *pairs) string {
	if home := r.number("home_error_degrees"); math.Abs(home) > 45 {
		return "FRONT was marked " + fixed(home, 0) + " deg from where the turret pointed at INIT (the tuner said STOP)"
	}
	return ""
}

func usable(name string, warn warner, why string) bool {
	if why != "" {
		warn("%s NOT USED: %s", name, why)
	}
	return why == ""
}

// newest finished run in today's format, and the newest that calibrated (stopping right after CALIBRATE keeps the calibration)
func turretRuns(dir string, warn warner) (tuned, calibrated *tunerRun) {
	eachRun(dir, warn, func(run *tunerRun) bool {
		status := run.r.m["status"]
		if tuned == nil && status == "done" && run.r.has("kp_far") && usable(run.name, warn, turretTrouble(run.r)) {
			tuned = run
		}
		if calibrated == nil && (status == "done" || status == "calibrated" || status == "stopped") && run.r.has("calibrated_ticks_per_degree") && usable(run.name, warn, calibrationTrouble(run.r)) {
			calibrated = run
		}
		return tuned != nil && calibrated != nil
	})
	return tuned, calibrated
}

// NewestTurret is the turret run the next build uses, "" if none is here
func NewestTurret(dir string) string {
	if tuned, _ := turretRuns(at(dir), func(string, ...any) {}); tuned != nil {
		return tuned.name
	}
	return ""
}

func (a *analyzer) driveModel(run *tunerRun) {
	if run == nil {
		a.add("Drivetrain model kept: no finished Drivetrain Autotuner run pulled yet.")
		return
	}
	for _, axis := range []string{"forward", "strafe", "turn"} {
		for _, field := range []string{"ks", "kv", "ka", "max_accel", "max_decel", "bandwidth"} {
			v := run.r.number(axis + "_" + field)
			if !finite(v) || v <= 0 {
				v = 0
			}
			key := "DRIVE_" + strings.ToUpper(axis+"_"+field)
			if v > 0 || field == "ks" {
				a.putNumber(key, v)
			} else {
				a.add("%s kept: the autotuner didn't measure it.", key)
			}
		}
	}
	a.putName("DRIVE_AUTOTUNE", run.name)
	t := run.r.text
	a.add("**Drivetrain model** from Drivetrain Autotuner %s: top speed %s / %s in/s, %s rad/s; hold bandwidth %s / %s / %s rad/s.", run.name, t("forward_max_speed"), t("strafe_max_speed"), t("turn_max_speed"), t("forward_bandwidth"), t("strafe_bandwidth"), t("turn_bandwidth"))
}

func plusOrMinusOne(v float64) bool { return math.Abs(math.Abs(v)-1) < 1e-9 }

func (a *analyzer) turretCalibration(run *tunerRun) {
	a.defaults(turretDefaults)
	if run == nil {
		a.add("Turret calibration kept: no Turret Autotuner run has calibrated yet.")
		return
	}
	var v [3]float64
	for i, k := range []string{"calibrated_ticks_per_degree", "calibrated_aim_direction", "calibrated_encoder_sign"} {
		x, ok := parseDouble(run.r.m[k])
		if !ok {
			a.add("Turret calibration kept: %s has a bad calibration.", run.name)
			return
		}
		v[i] = x
	}
	tpd, aim, sign := v[0], v[1], v[2]
	//older runs judged the direction from the code's home, not a front mark (MISTAKES M9): never written again
	if !run.r.has("calibrated_home_heading") {
		a.add("Turret calibration kept: %s is from before the FRONT mark (its direction leaned on the code's home).", run.name)
		return
	}
	if !finite(tpd) || tpd < 2 || tpd > 500 || !plusOrMinusOne(aim) || !plusOrMinusOne(sign) {
		a.add("Turret calibration kept: %s calibration out of range.", run.name)
		return
	}
	//only another encoder or gear replaces the exact number, like the tuner decides (43.48 by eye once went into the code: 5 deg off at 165)
	if math.Abs(tpd/gearTicks-1) > markError {
		a.putNumber("TURRET_TICKS_PER_DEGREE", tpd)
	} else {
		if now := a.current["TURRET_TICKS_PER_DEGREE"]; !(math.Abs(now/gearTicks-1) <= 0.02) {
			a.putNumber("TURRET_TICKS_PER_DEGREE", round(gearTicks, 4))
		}
		a.add("Turret ticks/deg: the gears' %s. %s measured %s, marks by eye.", fixed(gearTicks, 4), run.name, fixed(tpd, 3))
	}
	a.putNumber("TURRET_AIM_DIRECTION", aim)
	a.putNumber("TURRET_ENCODER_SIGN", sign)
	a.putName("TURRET_CALIBRATION", run.name)
	a.add("**Turret calibration** from Turret Autotuner %s: %s ticks/deg, aim direction %s, encoder sign %s.", run.name, fixed(tpd, 3), signed(aim, 0), signed(sign, 0))

	//absolute (analog) home: shaft degrees per tick must be the encoder's own 360 / 4000 (within 15%) or the fit is junk
	front, absSign, perTick := run.r.number("absolute_front_volts"), run.r.number("absolute_sign"), run.r.number("absolute_shaft_degrees_per_tick")
	if finite(front) && plusOrMinusOne(absSign) && math.Abs(math.Abs(perTick)/(360.0/4000)-1) < 0.15 {
		a.putNumber("TURRET_ABSOLUTE_FRONT_VOLTS", front)
		a.putNumber("TURRET_ABSOLUTE_SIGN", absSign)
		a.add("**Turret absolute home** from %s: forward at %s V, direction %s (%s shaft deg/tick).", run.name, fixed(front, 3), signed(absSign, 0), fixed(perTick, 4))
	} else if run.r.has("absolute_front_volts") {
		a.add("Turret absolute home kept: %s fit off (%s shaft deg per tick, expected %s).", run.name, fixed(perTick, 4), fixed(360.0/4000, 4))
	}
}

var (
	turretKeys = strings.Fields("gain kinetic_friction breakaway_friction kp_far kp_close ki_far ki_close kd_far kd_close k_hold_volts friction_deadband_degrees max_i stribeck_degrees_per_second")
	courseKeys = strings.Fields("pulse_over_breakaway_volts pulse_wait_seconds pulse_zone_degrees friction_ramp_degrees_per_second rate_feedforward_scale")
)

func (a *analyzer) turretModel(run *tunerRun) {
	if run == nil {
		a.add("Turret kept: no finished Turret Autotuner run pulled yet.")
		return
	}
	got := map[string]float64{}
	for _, key := range turretKeys {
		v := run.r.number(key)
		if !finite(v) || v < 0 || (key == "gain" && v <= 0) {
			a.add("Turret kept: %s has a bad %s.", run.name, key)
			return
		}
		got[key] = v
	}
	//runs with kp_scale tuned the kp as TurretConstants scales them: store them unscaled (older runs: 1)
	if scale := run.r.number("kp_scale"); finite(scale) && scale > 0 {
		got["kp_far"] /= scale
		got["kp_close"] /= scale
	}
	for _, key := range turretKeys {
		a.putNumber("TURRET_"+strings.ToUpper(key), got[key])
	}
	//from the match course; runs before it have none, so those keep what's there
	for _, key := range courseKeys {
		if v := run.r.number(key); finite(v) && v >= 0 {
			a.putNumber("TURRET_"+strings.ToUpper(key), v)
		}
	}
	a.putName("TURRET_AUTOTUNE", run.name)
	tpd, ok := parseDouble(run.r.m["ticks_per_degree"])
	if !ok {
		tpd = 68.27
	}
	course := ""
	if run.r.has("match_score_after") {
		course = ", match course " + run.r.text("match_score_before") + " -> " + run.r.text("match_score_after")
	}
	a.add("**Turret** from Turret Autotuner %s: %s deg/s per V, friction %s / %s V, score %s -> %s%s.", run.name, fixed(got["gain"]/tpd, 1), fixed(got["kinetic_friction"], 2), fixed(got["breakaway_friction"], 2), run.r.text("score_before"), run.r.text("score_after"), course)
}

// the tune loop's video-reviewed turret gains stay until a newer autotuner run
func (a *analyzer) reviewed(path string, turret *tunerRun) {
	if !isFile(at(path)) {
		return
	}
	r, err := readKeyValues(at(path), false)
	if err != nil {
		a.say("%s skipped: %v", path, err)
		return
	}
	sht := r.m["sht_session"]
	//a quote would end the Java string early
	if sht == "" || strings.ContainsAny(sht, "\"\\") {
		a.add("Tune loop ignored: %s has no sht_session.", filepath.FromSlash(path))
		return
	}
	a.putName("TUNE_LOOP_SHT", sht)
	//the turret run the session was played on, if it wrote that down: names lie when the hub's clock went back
	base := sht
	if from := stampOf(r.m["from_turret"]); from != "" {
		base = from
	}
	if turret != nil && turret.name > base {
		a.add("Tune loop %s (SHT %s) not applied to the turret: Turret Autotuner %s is newer.", r.text("loop"), sht, turret.name)
		return
	}
	applied := 0
	for _, key := range r.keys {
		if _, known := a.values[key]; !known || !strings.HasPrefix(key, "TURRET_") {
			continue
		}
		if v := r.number(key); finite(v) && v >= 0 {
			a.putNumber(key, v)
			applied++
		}
	}
	a.add("**Tune loop** %s (SHT %s, video-reviewed): %d turret gains.", r.text("loop"), sht, applied)
}
