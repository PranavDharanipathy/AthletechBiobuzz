package flywheelagent

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/robotlog"
	. "biobuzz/internal/tools/matchreview/pyfmt"
	"biobuzz/internal/tools/tuningpull"
)

var markers = map[string]string{"wheel": "FLYWHEEL_AUTOTUNE", "shots": "FLYWHEEL_SHOT_TUNE"}

var runName = regexp.MustCompile(`^\d{8}-\d{6}$`)

func constant(key string) string { return "FLYWHEEL_" + strings.ToUpper(key) }

type session struct {
	name, folder string
	keys         []string
	r            map[string]string
}

func (s *session) set(k, v string) {
	if _, ok := s.r[k]; !ok {
		s.keys = append(s.keys, k)
	}
	s.r[k] = v
}

func (s *session) get(key, def string) string {
	if v, ok := s.r[key]; ok {
		return v
	}
	return def
}

// logs/FlywheelAgent/<kind>/<time>/, oldest first
func readSessions() ([]session, error) {
	var out []session
	root := logdirs.FlywheelAgent()
	for _, kind := range robotlog.Names(root) {
		for _, name := range robotlog.Names(filepath.Join(root, kind)) {
			folder := filepath.Join(root, kind, name)
			if !logdirs.IsDir(folder) {
				continue
			}
			s := session{name: name, folder: folder, r: map[string]string{}}
			if logdirs.IsFile(filepath.Join(folder, "IGNORED")) {
				s.set("ignored", "true")
			}
			if path := filepath.Join(folder, "result.properties"); logdirs.IsFile(path) {
				b, err := os.ReadFile(path)
				if err != nil {
					return nil, err
				}
				for line := range strings.Lines(logdirs.Universal(string(b))) {
					if k, v, ok := strings.Cut(line, "="); ok && line[0] != '#' {
						s.set(strings.TrimSpace(k), strings.TrimSpace(v))
					}
				}
			}
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b session) int { return strings.Compare(a.name, b.name) })
	return out, nil
}

func number(text string) (float64, error) {
	v, err := robotlog.ParseFloat(text)
	if err != nil {
		return 0, fmt.Errorf("could not convert string to float: %s", ReprString(text))
	}
	return v, nil
}

func numbers(text string) ([]float64, error) {
	var out []float64
	for _, x := range strings.Split(text, ",") {
		v, err := number(x)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// the build's own limits, so both take and refuse the same runs. why this result must never reach the code, "" if it may
func (s *session) problem() string {
	_, ignored := s.r["ignored"]
	switch {
	case len(s.r) == 0:
		return "no result.properties: the session never finished"
	case s.name != "" && !runName.MatchString(s.name):
		return "its folder isn't named like a run (yyyymmdd-hhmmss)"
	case ignored:
		return "an IGNORED file is in its folder"
	case s.r["shooter"] != tuningpull.FlywheelShooter:
		return fmt.Sprintf("old shooter (shooter=%s, this robot is %s)", s.get("shooter", "not written"), tuningpull.FlywheelShooter)
	case s.r["valid"] != "true":
		why := s.r["failure"]
		if why == "" {
			why = "no reason written"
		}
		return fmt.Sprintf("valid=%s: %s", s.get("valid", "None"), why)
	}
	missing := func(key string) string { return "missing or unreadable key '" + key + "'" }
	switch s.r["kind"] {
	case "wheel":
		var bad []string
		for _, k := range tuningpull.WheelKeys {
			text, ok := s.r[k.Key]
			if !ok {
				return missing(k.Key)
			}
			v, err := number(text)
			if err != nil {
				return "missing or unreadable key " + err.Error()
			}
			if math.IsNaN(v) || math.IsInf(v, 0) || v < k.Lo || v > k.Hi {
				bad = append(bad, k.Key+"="+text)
			}
		}
		if bad != nil {
			return "impossible numbers: " + strings.Join(bad, ", ")
		}
	case "shots":
		var lists [2][]float64
		for i, key := range []string{"distances", "velocities"} {
			text, ok := s.r[key]
			if !ok {
				return missing(key)
			}
			v, err := numbers(text)
			if err != nil {
				return "missing or unreadable key " + err.Error()
			}
			lists[i] = v
		}
		d, v := lists[0], lists[1]
		rising, last := true, 0.0
		for _, x := range d {
			rising = rising && x > last
			last = x
		}
		if len(d) != len(v) || len(d) < 2 || !rising {
			return fmt.Sprintf("the table is broken: %d distances, %d speeds, distances must rise", len(d), len(v))
		}
		if d[0] < tuningpull.MinShotDistance || d[len(d)-1] > tuningpull.MaxShotDistance {
			return fmt.Sprintf("the table has distances outside %d..%d in", tuningpull.MinShotDistance, tuningpull.MaxShotDistance)
		}
		for _, x := range v {
			if !(tuningpull.MinShotSpeed <= x && x <= tuningpull.MaxShotSpeed) {
				return fmt.Sprintf("the table has speeds outside %d..%d ticks/s", tuningpull.MinShotSpeed, tuningpull.MaxShotSpeed)
			}
		}
	default:
		return "unknown kind=" + s.get("kind", "None")
	}
	return ""
}
