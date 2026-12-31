package tuneloop

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/repo"
	. "biobuzz/internal/tools/matchreview/pyfmt"
	"biobuzz/internal/tools/tuningpull"
)

// Constants is the path of a file in the robot's Constants folder.
func Constants(file string) string {
	return filepath.Join(logdirs.Root(), filepath.FromSlash(repo.TeamCode), "Constants", file)
}

// JavaField finds the text after `name =` up to the ; or , that ends it, and where it is.
func JavaField(src, name string) (text string, from, to int, ok bool) {
	m := regexp.MustCompile(`\b` + name + `\s*=\s*([^;,]+)`).FindStringSubmatchIndex(src)
	if m == nil {
		return "", 0, 0, false
	}
	return strings.TrimSpace(src[m[2]:m[3]]), m[2], m[3], true
}

func value(text string) float64 {
	if v, ok := Num(text); ok {
		return v
	}
	return math.NaN()
}

// Fmt is how a number goes into the Java: whole numbers plain, else 6 digits.
func Fmt(v float64) string {
	if v == math.RoundToEven(v) && math.Abs(v) < 1e9 {
		return strconv.FormatInt(int64(v), 10)
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return Float(v)
	}
	s := strconv.FormatFloat(v, 'g', 6, 64)
	if strings.Contains(s, "e") || !strings.Contains(s, ".") {
		return s
	}
	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}

// SetConstant rewrites `public static T KEY = ...;`. false: there is none.
func SetConstant(src, key, text string) (string, bool) {
	m := regexp.MustCompile(`public static \w+ ` + key + ` = ([^;]*);`).FindStringSubmatchIndex(src)
	if m == nil {
		return src, false
	}
	return src[:m[2]] + text + src[m[3]:], true
}

const tunedPrefix = "TunedConstants."

// the robot's numbers as the files say them now
type code struct {
	flywheel, tuned string
	shooter         string
	kpScale         float64 // TurretConstants' kp = scale x TunedConstants'
}

func loadCode() (*code, error) {
	c := &code{kpScale: 1}
	turret := ""
	for _, f := range []struct {
		name string
		to   *string
	}{{"FlywheelConstants.java", &c.flywheel}, {"TunedConstants.java", &c.tuned}, {"ShooterConstants.java", &c.shooter}, {"TurretConstants.java", &turret}} {
		s, err := logdirs.ReadText(Constants(f.name))
		if err != nil {
			return nil, err
		}
		*f.to = s
	}
	if m := regexp.MustCompile(`TURRET_KP_SCALE\s*=\s*([0-9.]+)`).FindStringSubmatch(turret); m != nil {
		if v := value(m[1]); v > 0 {
			c.kpScale = v
		}
	}
	return c, nil
}

const basisFile = "basis.txt"

// what the plan was made on: the runs in the code and its table
func (c *code) basis() string {
	out := ""
	for _, k := range []string{"FLYWHEEL_AUTOTUNE", "FLYWHEEL_SHOT_TUNE", "TURRET_AUTOTUNE"} {
		out += k + " " + c.marker(k) + "\n"
	}
	for _, m := range tableLists.FindAllString(c.shooter, -1) {
		out += m + "\n"
	}
	return out
}

var tableLists = regexp.MustCompile(`FLYWHEEL_(DISTANCES|VELOCITIES)\s*=\s*new ArrayList<>\(Arrays\.asList\([^)]*\)\)`)

func (c *code) marker(key string) string {
	text, _, _, _ := JavaField(c.tuned, key)
	return strings.Trim(text, "\"")
}

// kind -> why the gains this session kept don't belong into the code any more. They were tuned on top of a wheel and a turret run: a newer
// one of those is what counts, in the code already or pulled and waiting for the next build
func (c *code) stale(session string) map[string]string {
	from, _ := logdirs.ReadText(shtPath(session, "from.txt"))
	parts := strings.Fields(from)
	at := func(i int, key string) (applied, why string) {
		applied = c.marker(key)
		if !stampAt.MatchString(applied) {
			return "", ""
		}
		switch {
		case i < len(parts) && parts[i] != applied:
			return applied, "the SHT was played on " + parts[i] + ", the code has " + applied
		case i >= len(parts) && applied > session:
			return applied, applied + " in the code is newer than the SHT"
		}
		return applied, ""
	}
	out := map[string]string{}
	wheel, why := at(0, "FLYWHEEL_AUTOTUNE")
	if next := tuningpull.Waiting(logdirs.FlywheelAgent(), "wheel", wheel); why == "" && next != "" {
		why = "Flywheel Autotuner " + next + " goes in with the next build"
	}
	if why == "" {
		if format, err := logdirs.ReadText(shtPath(session, "format.txt")); err == nil && strings.TrimSpace(format) != shtFormat {
			why = "an SHT from before format " + shtFormat + " judged the observer by itself"
		}
	}
	out["flywheel"] = why
	turret, why := at(1, "TURRET_AUTOTUNE")
	if next := tuningpull.NewestTurret(logdirs.TurretAutotune()); why == "" && next > turret {
		why = "Turret Autotuner " + next + " goes in with the next build"
	}
	out["turret"] = why
	return out
}

// a number, followed into TunedConstants when it points there; NaN if the code has none
func (c *code) follow(text string) float64 {
	if key, ok := strings.CutPrefix(text, tunedPrefix); ok {
		text, _, _, _ = JavaField(c.tuned, key)
	}
	return value(text)
}

type span struct {
	text     string
	from, to int
}

var (
	coefficients = regexp.MustCompile(`(?s)FLYWHEEL_PIDVS_COEFFICIENTS\s*=\s*new FlywheelPIDVSCoefficients\((.*?)\);`)
	comment      = regexp.MustCompile(`//[^\n]*`)
	argument     = regexp.MustCompile(`[^,\s][^,]*`)
)

// FLYWHEEL_PIDVS_COEFFICIENTS' arguments in order, numbers or names
func coefficientSpans(src string) []span {
	m := coefficients.FindStringSubmatchIndex(src)
	if m == nil {
		return nil
	}
	list := comment.ReplaceAllStringFunc(src[m[2]:m[3]], func(s string) string { return strings.Repeat(" ", len(s)) })
	var out []span
	for _, a := range argument.FindAllStringIndex(list, -1) {
		text := strings.TrimSpace(list[a[0]:a[1]])
		out = append(out, span{text, m[2] + a[0], m[2] + a[0] + len(text)})
	}
	return out
}

// SHT knob -> where it lives: a FlywheelConstants field, or the nth FLYWHEEL_PIDVS_COEFFICIENTS argument (kpFar, kpClose, kiFar, kiClose, kd, ..., maxP)
type knob struct {
	name, field string
	argument    int
}

var flywheelKnobs = []knob{
	{"kp_far", "", 0},
	{"kp_close", "", 1},
	{"kd", "", 4},
	{"max_p", "", 12},
	{"observer_load_gain", "FLYWHEEL_OBSERVER_LOAD_GAIN", 0},
	{"accel_per_volt", "FLYWHEEL_ACCEL_PER_VOLT", 0},
	{"observer_lag", "FLYWHEEL_OBSERVER_LAG", 0},
	{"observer_gain", "FLYWHEEL_OBSERVER_GAIN", 0},
	{"burst_lift", "FLYWHEEL_BURST_LIFT_SHARE", 0},
	{"burst_feed", "FLYWHEEL_BURST_FEED_SHARE", 0},
}

var turretKnobs = []string{"turret_kp_close", "turret_kd_close", "turret_friction_deadband_degrees", "turret_pulse_over_breakaway_volts", "turret_pulse_wait_seconds", "turret_pulse_zone_degrees", "turret_kp_far", "turret_kd_far", "turret_friction_ramp_degrees_per_second", "turret_rate_feedforward_scale"}

func (k knob) find(src string) (span, bool) {
	if k.field != "" {
		text, from, to, ok := JavaField(src, k.field)
		return span{text, from, to}, ok
	}
	if s := coefficientSpans(src); k.argument < len(s) {
		return s[k.argument], true
	}
	return span{}, false
}

func (c *code) flywheelValue(k knob) float64 {
	s, ok := k.find(c.flywheel)
	if !ok && k.field != "" {
		s.text = tunedPrefix + k.field
	}
	return c.follow(s.text)
}

// a knob that points into TunedConstants is written there
func (c *code) setFlywheel(name string, v float64) error {
	for _, k := range flywheelKnobs {
		if k.name != name {
			continue
		}
		s, ok := k.find(c.flywheel)
		if !ok {
			return fmt.Errorf("FlywheelConstants has no %s: %s not written", or(k.field, "FLYWHEEL_PIDVS_COEFFICIENTS argument"), name)
		}
		if key, ok := strings.CutPrefix(s.text, tunedPrefix); ok {
			return c.setTuned(key, Fmt(v))
		}
		c.flywheel = c.flywheel[:s.from] + Fmt(v) + c.flywheel[s.to:]
		return nil
	}
	return fmt.Errorf("no flywheel knob %s", name)
}

func (c *code) setTuned(key, text string) error {
	src, ok := SetConstant(c.tuned, key, text)
	if !ok {
		return fmt.Errorf("TunedConstants has no %s: not written", key)
	}
	c.tuned = src
	return nil
}

// TunedConstants holds the kps without TURRET_KP_SCALE, the SHT tunes them with it
func (c *code) scale(knob string) float64 {
	if knob == "turret_kp_far" || knob == "turret_kp_close" {
		return c.kpScale
	}
	return 1
}

func (c *code) turretTuned(knob string) float64 {
	m := regexp.MustCompile(`\b` + strings.ToUpper(knob) + `\s*=\s*(-?[\d.eE-]+)`).FindStringSubmatch(c.tuned)
	if m == nil {
		return math.NaN()
	}
	return value(m[1])
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func writeJava(path, src string) error { return os.WriteFile(path, []byte(src), 0o644) }
