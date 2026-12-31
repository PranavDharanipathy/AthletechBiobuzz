package matchreview

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"biobuzz/internal/robotlog"
	. "biobuzz/internal/tools/matchreview/pyfmt"
)

// rows of a csv with a header; every column in need has to be there
func rows(path string, need ...string) ([]map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	all := CSVRows(string(data))
	if len(all) < 2 {
		return nil, nil
	}
	head := all[0]
	var out []map[string]string
	for _, rec := range all[1:] {
		if len(rec) == 0 {
			continue
		}
		for _, name := range need {
			if !slices.Contains(head, name) {
				return nil, errText(path + " has no column " + name)
			}
		}
		m := map[string]string{}
		for i, v := range rec {
			if i < len(head) {
				m[head[i]] = v
			}
		}
		out = append(out, m)
	}
	return out, nil
}

func cell(path string, line int, m map[string]string, key string) (float64, error) {
	f, ok := Num(m[key])
	if !ok {
		return 0, errText(fmt.Sprintf("%s row %d: %s is %s", path, line+1, key, ReprString(m[key])))
	}
	return f, nil
}

type point struct {
	t float64
	v int
}

// clusters split where the time jumps by more than gap
func clusters(points []point, gap float64) [][]point {
	var out [][]point
	start := 0
	for i := 1; i < len(points); i++ {
		if points[i].t-points[i-1].t > gap {
			out = append(out, points[start:i])
			start = i
		}
	}
	if len(points) > 0 {
		out = append(out, points[start:])
	}
	return out
}

// plausible keeps timer reads that agree with a neighbour
func plausible(d []point) []point {
	var out []point
	near := func(a, b point) bool { return abs(a.v-b.v) <= 2 && math.Abs(a.t-b.t) <= 4 }
	for k, p := range d {
		if k > 0 && near(p, d[k-1]) || k+1 < len(d) && near(p, d[k+1]) {
			out = append(out, p)
		}
	}
	return out
}

func abs(v int) int { return max(v, -v) }

func median(v []float64) float64 {
	v = slices.Clone(v)
	slices.Sort(v)
	n := len(v)
	if n%2 == 1 {
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}

// round2 is Python's round(x, 2)
func round2(x float64) float64 {
	f, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', 2, 64), 64)
	return f
}

func cmdMatches(e env, a Values) error {
	r, err := e.load(a.Str("name"))
	if err != nil {
		return err
	}
	k := a.Int("video")
	path := r.file(fmt.Sprintf("overlay-%d.csv", k))
	all, err := rows(path, "t", "timer_s", "conf")
	if err != nil {
		return err
	}
	var data []point
	for i, x := range all {
		if x["timer_s"] == "" {
			continue
		}
		conf, err := cell(path, i, x, "conf")
		if err != nil {
			return err
		}
		if !(conf > a.Float("min_conf")) {
			continue
		}
		t, err := cell(path, i, x, "t")
		if err != nil {
			return err
		}
		v, ok := Whole(x["timer_s"])
		if !ok {
			return errText(fmt.Sprintf("%s row %d: timer_s is %s", path, i+1, ReprString(x["timer_s"])))
		}
		data = append(data, point{t, v})
	}
	data = plausible(data)
	auto, tele := a.Int("auto"), a.Int("teleop")
	autoTop := tele + auto
	var autos []point
	for _, p := range data {
		if tele < p.v && p.v < autoTop {
			autos = append(autos, p)
		}
	}
	matches := r.matches()
	found := 0
	for _, c := range clusters(autos, 60) {
		if len(c) < 3 {
			continue
		}
		starts := make([]float64, len(c))
		for i, p := range c {
			starts[i] = p.t - float64(autoTop-p.v)
		}
		autoStart := median(starts) - 0.5
		var window []float64
		for _, p := range data {
			if autoStart+float64(auto) <= p.t && p.t <= autoStart+float64(auto)+30+float64(tele) && 0 < p.v && p.v < tele {
				window = append(window, p.t-float64(tele-p.v))
			}
		}
		start := round2(autoStart)
		m := NewObj("video", int64(k), "auto_start", start)
		tail := ", no TELEOP found"
		if len(window) >= 3 {
			ts := round2(median(window) - 0.5)
			m.Set("teleop_start", ts)
			m.Set("end", round2(ts+float64(tele)))
			tail = ", TELEOP from " + F("%.1f", ts) + " s"
		}
		key := ""
		for _, name := range matches.Keys {
			x, _ := matches.Get(name).(*Obj)
			video, ok := Num(x.Get("video"))
			if math.Abs(opt(x, "auto_start", -999)-start) < 20 && ok && video == float64(k) {
				key = name
				break
			}
		}
		if key == "" {
			n := len(matches.Keys) + 1
			// never write over a match added by hand
			for matches.Has(strconv.Itoa(n)) {
				n++
			}
			key = strconv.Itoa(n)
			matches.Set(key, NewObj())
		}
		old, ok := matches.Get(key).(*Obj)
		if !ok {
			return errText("review.json: match " + key + " is not a match")
		}
		for _, field := range m.Keys {
			old.Set(field, m.M[field])
		}
		found++
		fmt.Fprintf(e.out, "match %s: AUTO from video %s s%s\n", key, F("%.1f", start), tail)
	}
	if err := r.save(); err != nil {
		return err
	}
	fmt.Fprintf(e.out, "%d matches (timer %d:%02d -> %d:%02d AUTO, TELEOP %d s). Check each with sheet; tag ours with match --alliance/--label.\n",
		found, autoTop/60, autoTop%60, tele/60, tele%60, tele)
	return nil
}

func cmdMatch(e env, a Values) error {
	r, err := e.load(a.Str("name"))
	if err != nil {
		return err
	}
	key := strconv.Itoa(a.Int("k"))
	m, ok := r.matches().Get(key).(*Obj)
	if !ok {
		m = NewObj()
		r.matches().Set(key, m)
	}
	for _, field := range []string{"video", "auto_start", "teleop_start", "end", "auto_run", "teleop_run", "auto_lag", "teleop_lag", "alliance", "label"} {
		if v := a[field]; v != nil {
			if n, ok := v.(int); ok {
				v = int64(n)
			}
			m.Set(field, v)
		}
	}
	if err := r.save(); err != nil {
		return err
	}
	fmt.Fprintf(e.out, "match %s: %s\n", key, Repr(m))
	return nil
}

func openRun(m *Obj, key string) (*robotlog.Run, []robotlog.Event, error) {
	run, err := robotlog.OpenRun(Str(m.Get(key)))
	if err != nil {
		return nil, nil, errText(err.Error())
	}
	events, err := run.Events()
	return run, events, err
}

// autoZero is the log time of the auto's START
func autoZero(events []robotlog.Event) float64 {
	for _, e := range events {
		if e.Source == "auto" && strings.HasPrefix(e.What, "START") {
			return e.T
		}
	}
	return 0
}

func cmdTimeline(e env, a Values) error {
	r, err := e.load(a.Str("name"))
	if err != nil {
		return err
	}
	k := a.Int("k")
	m, err := r.match(k)
	if err != nil {
		return err
	}
	v0, err := need(m, "auto_start")
	if err != nil {
		return err
	}
	end := opt(m, "end", v0+160)
	lines := []string{fmt.Sprintf("# Match %d timeline", k), "", "Match time from AUTO start. Score changes from the overlay; our events from the logs.", ""}
	if _, err := need(m, "video"); err != nil {
		return err
	}
	path := r.file("overlay-" + Str(m.Get("video")) + ".csv")
	if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
		all, err := rows(path, "t", "conf", "red", "blue")
		if err != nil {
			return err
		}
		type seen struct {
			s, n int
			t    float64
			last *int
		}
		sides := []*seen{{}, {}}
		for i, x := range all {
			t, err := cell(path, i, x, "t")
			if err != nil {
				return err
			}
			if !(v0-2 <= t && t <= end+10) {
				continue
			}
			conf, err := cell(path, i, x, "conf")
			if err != nil {
				return err
			}
			if conf < 0.5 {
				continue
			}
			for j, side := range []string{"red", "blue"} {
				if x[side] == "" {
					continue
				}
				s, ok := Whole(x[side])
				if !ok {
					return errText(fmt.Sprintf("%s row %d: %s is %s", path, i+1, side, ReprString(x[side])))
				}
				p := sides[j]
				if p.n == 0 || p.s != s {
					p.s, p.t, p.n = s, t, 0
				}
				p.n++
				if p.n == 3 && (p.last == nil || s != *p.last) {
					if p.last != nil {
						lines = append(lines, fmt.Sprintf("- %6s s  %s %+d -> %d", F("%.1f", p.t-v0), strings.ToUpper(side), s-*p.last, s))
					}
					p.last = &s
				}
			}
		}
		final := func(p *seen) string {
			if p.last == nil {
				return "None"
			}
			return strconv.Itoa(*p.last)
		}
		lines = append(lines, fmt.Sprintf("- end (overlay, before penalties are posted): red %s, blue %s", final(sides[0]), final(sides[1])))
	}
	for _, label := range []string{"auto", "teleop"} {
		key := label + "_run"
		if !Truthy(m.Get(key)) {
			continue
		}
		_, events, err := openRun(m, key)
		if err != nil {
			return err
		}
		zero, offset := 0.0, opt(m, "teleop_start", v0)-v0+opt(m, "teleop_lag", 0)
		if label == "auto" {
			zero, offset = autoZero(events), opt(m, "auto_lag", 0)
		}
		lines = append(lines, "", fmt.Sprintf("## Our %s log (%s)", label, Str(m.Get(key))))
		for _, ev := range events {
			if ev.Source == "blaze" {
				continue
			}
			value := ""
			if ev.Value != "" && ev.Value != "NaN" {
				value = " " + ev.Value
			}
			lines = append(lines, fmt.Sprintf("- %6s s  %s %s%s", F("%.1f", ev.T-zero+offset), ev.Source, ev.What, value))
		}
	}
	out := r.file(fmt.Sprintf("match%d-timeline.md", k))
	if err := WriteText(out, strings.Join(lines, "\n")+"\n"); err != nil {
		return err
	}
	fmt.Fprintln(e.out, out)
	return nil
}
