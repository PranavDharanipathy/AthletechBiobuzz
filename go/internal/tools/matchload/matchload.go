// Package matchload is bb match-load: Match Load Tuner sessions -> MatchLoadConstants, the duty every tuner loads the robot with (Tuners/Load/LOAD.md).
package matchload

import (
	"embed"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"biobuzz/internal/cli"
	"biobuzz/internal/logdirs"
	"biobuzz/internal/robotlog"
	"biobuzz/internal/tools/flywheelfit/np"
	. "biobuzz/internal/tools/matchreview/pyfmt"
	"biobuzz/internal/tools/tuneloop"
)

//go:embed help/*.help
var helpFiles embed.FS

func init() {
	cli.Register("match-load", "Match Load Tuner sessions -> MatchLoadConstants: list, show, apply", run)
}

const minSeconds = 60

// REF scales what AimProfile takes: MatchLoadMeter measures something else (its 0.1 s rate window merges short stills into moves).
// The defaults (0.32, 0.32, 72, 1.2) measure like the 2028-05-15 matches did (0.531 s, 0.359 s, 56.9 deg/s, 1.19; AimProfileTest),
// so a new measurement counts as measured / ref.
var constants = []struct {
	name, key  string
	ref, start float64 // 0: goes in as measured
	digits     int
	positive   bool // 0 or less means it wasn't measured
}{
	{"INTAKE_DUTY", "duty.INTAKE_DUTY", 0, 0, 3, false},
	{"INTAKE_CYCLE_SECONDS", "duty.INTAKE_CYCLE_SECONDS", 0, 0, 2, true},
	{"FLYWHEEL_VELOCITY", "duty.FLYWHEEL_VELOCITY", 0, 0, 0, true},
	{"TURRET_MOVE_SECONDS", "duty.turret_move_seconds", 0.531, 0.32, 3, false},
	{"TURRET_STILL_SECONDS", "duty.turret_still_seconds", 0.359, 0.32, 3, false},
	{"TURRET_RATE_MEDIAN", "duty.turret_rate_median", 56.9, 72, 1, false},
	{"TURRET_RATE_SIGMA", "duty.turret_rate_sigma", 1.19, 1.2, 3, false},
}

type session struct {
	name string
	r    map[string]string
}

func (s session) num(key string) float64 {
	if v, err := robotlog.ParseFloat(s.r[key]); err == nil {
		return v
	}
	return math.NaN()
}

func (s session) text(key string) string {
	if v, ok := s.r[key]; ok {
		return v
	}
	return "None"
}

func (s session) valid() bool { return s.r["valid"] == "true" && s.num("seconds") >= minSeconds }

func readSessions() ([]session, error) {
	var out []session
	for _, name := range robotlog.Names(logdirs.MatchLoad()) {
		path := filepath.Join(logdirs.MatchLoad(), name, "result.properties")
		if !logdirs.Exists(path) {
			continue
		}
		lines, err := logdirs.Lines(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		s := session{name, map[string]string{}}
		for _, l := range lines {
			if k, v, ok := strings.Cut(l, "="); ok {
				s.r[k] = v
			}
		}
		out = append(out, s)
	}
	return out, nil
}

func run(argv []string) int {
	help := func(name string) string {
		b, err := helpFiles.ReadFile("help/" + name + ".help")
		if err != nil {
			panic(err)
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	sub := func(name string, args ...Arg) *Parser {
		return &Parser{Name: name, Prog: "bb match-load " + name, Help: help(name), Args: args}
	}
	p := &Parser{Name: "match_load", Prog: "bb match-load", Help: help("root"), Subs: []*Parser{
		sub("list"),
		sub("show", Arg{Name: "session", Kind: 's', Nargs: '?'}),
		sub("apply", Arg{Name: "--last", Kind: 'i', Default: 0}, Arg{Name: "--voltage", Kind: 'b'}, Arg{Name: "--dry", Kind: 'b'}),
	}}
	cmd, a, code := p.Parse(argv, os.Stdout, os.Stderr)
	if code >= 0 {
		return code
	}
	found, err := readSessions()
	if err == nil {
		switch cmd {
		case "list":
			list(found)
		case "show":
			err = show(found, a.Str("session"))
		case "apply":
			err = apply(found, a.Int("last"), a.Bool("voltage"), a.Bool("dry"))
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func list(found []session) {
	if len(found) == 0 {
		fmt.Printf("no sessions in %s (run the Match Load Tuner, then bb logs move)\n", logdirs.MatchLoad())
	}
	for _, s := range found {
		ok, trusted := "short", ""
		if s.valid() {
			ok = "ok "
		}
		if s.r["fit.trusted"] == "true" {
			trusted = " (trusted)"
		}
		fmt.Printf("%s %s %s s | intake %s cycle %s | aim moving %s at %s deg/s | flywheel hold rms %s | turret hold rms %s track rms %s | loop %s ms | battery %s->%s V | fit period %s tau %s%s\n",
			s.name, ok, F("%5.0f", s.num("seconds")), s.text("duty.INTAKE_DUTY"), s.text("duty.INTAKE_CYCLE_SECONDS"), s.text("duty.turret_moving_share"), s.text("duty.turret_rate_median"),
			s.text("flywheel.rms_error"), s.text("turret.hold_rms_deg"), s.text("turret.track_rms_deg"), s.text("loop.mean_ms"), s.text("battery.start_v"), s.text("battery.min_v"),
			s.text("fit.FLYWHEEL_VOLTAGE_SAMPLE_PERIOD"), s.text("fit.FLYWHEEL_VOLTAGE_FILTER_TAU"), trusted)
	}
}

func show(found []session, name string) error {
	if len(found) == 0 {
		return errors.New("no sessions")
	}
	for _, s := range slices.Backward(found) {
		if !strings.Contains(s.name, name) {
			continue
		}
		path := filepath.Join(logdirs.MatchLoad(), s.name, "report.md")
		if !logdirs.Exists(path) {
			fmt.Println("no report.md in " + s.name)
			return nil
		}
		text, err := logdirs.ReadText(path)
		if err != nil {
			return err
		}
		fmt.Println(text)
		return nil
	}
	return fmt.Errorf("no session like %s", ReprString(name))
}

type change struct {
	key   string
	value float64
}

// each number's average over the sessions, weighted by play time
func pooled(found []session) (out []change) {
	for _, c := range constants {
		var sum, weight []float64
		for _, s := range found {
			if v, w := s.num(c.key), s.num("seconds"); np.Finite(v) && np.Finite(w) {
				sum, weight = append(sum, v*w), append(weight, w)
			}
		}
		if len(sum) == 0 {
			continue
		}
		v := np.PySum(sum) / np.PySum(weight)
		if c.ref != 0 {
			v = c.start * v / c.ref
		}
		//python's round()
		v, _ = strconv.ParseFloat(strconv.FormatFloat(v, 'f', c.digits, 64), 64)
		if !c.positive || v > 0 {
			out = append(out, change{c.name, v})
		}
	}
	return out
}

func write(file string, changes []change, dry bool) error {
	path := tuneloop.Constants(file)
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	src := string(b)
	for _, c := range changes {
		text := Float(c.value)
		if c.value == math.Trunc(c.value) {
			text = strconv.FormatFloat(c.value+0, 'f', 0, 64)
		}
		note := "  (NOT FOUND, skipped)"
		if m := regexp.MustCompile(`public static (?:double|int) ` + c.key + ` = ([^;]*);`).FindStringSubmatchIndex(src); m != nil {
			src, note = src[:m[2]]+text+src[m[3]:], ""
		}
		fmt.Printf("  %s %s = %s%s\n", file, c.key, Float(c.value), note)
	}
	if dry {
		return nil
	}
	return os.WriteFile(path, []byte(src), 0o644)
}

func apply(found []session, last int, voltage, dry bool) error {
	found = slices.DeleteFunc(found, func(s session) bool { return !s.valid() })
	switch {
	case last > 0:
		found = found[max(0, len(found)-last):]
	case last < 0:
		return errors.New("--last needs how many sessions, not less than none")
	}
	if len(found) == 0 {
		return fmt.Errorf("no valid session (>= %d s of play) in %s: nothing written", minSeconds, logdirs.MatchLoad())
	}
	names, seconds := make([]string, len(found)), make([]float64, len(found))
	for i, s := range found {
		names[i], seconds[i] = s.name, s.num("seconds")
	}
	fmt.Printf("%d sessions, %.0f s of play: %s\n", len(found), np.PySum(seconds), strings.Join(names, ", "))
	if err := write("MatchLoadConstants.java", pooled(found), dry); err != nil {
		return err
	}
	if voltage {
		if err := voltageFilter(found, dry); err != nil {
			return err
		}
	}
	if dry {
		fmt.Println("dry run: nothing written")
	} else {
		fmt.Println("written. Build and deploy; every tuner loads the robot with it from then on.")
	}
	return nil
}

func voltageFilter(found []session, dry bool) error {
	const period, tau = "FLYWHEEL_VOLTAGE_SAMPLE_PERIOD", "FLYWHEEL_VOLTAGE_FILTER_TAU"
	for _, s := range slices.Backward(found) {
		p, t := s.num("fit."+period), s.num("fit."+tau)
		//a NaN here once would have gone into the Java
		if s.r["fit.trusted"] != "true" || !np.Finite(p) || !np.Finite(t) {
			continue
		}
		fmt.Printf("  voltage filter from %s (rms %s V vs %s V now)\n", s.name, s.text("fit.rms_v"), s.text("fit.current_rms_v"))
		return write("FlywheelConstants.java", []change{{period, p}, {tau, t}}, dry)
	}
	fmt.Println("  no trusted voltage fit (needs >= 0.2 V of sag and a better fit than now): FlywheelConstants unchanged")
	return nil
}
