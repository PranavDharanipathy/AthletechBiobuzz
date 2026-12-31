package flywheelfit

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/robotlog"
	"biobuzz/internal/tools/flywheelfit/np"
)

var (
	horizons  = []float64{0.3, 1.0, 3.0}
	biasLimit = map[float64]float64{0.3: 10, 1.0: 20, 3.0: 35}
	rmsLimit  = map[float64]float64{0.3: 20, 1.0: 35, 3.0: 60}
)

func outDir() string {
	return filepath.Join(logdirs.Root(), "tuning-data", "flywheel-fit")
}

// key=value lines, none if the file isn't there
func properties(path string) (map[string]string, error) {
	out := map[string]string{}
	if !logdirs.IsFile(path) {
		return out, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(logdirs.Universal(string(raw)), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out, nil
}

// the text after `name =` up to the ; or , that ends it
func javaField(src, name string) (string, bool) {
	m := regexp.MustCompile(`\b` + name + `\s*=\s*([^;,]+)`).FindStringSubmatch(src)
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

type constants struct{ flywheel, tuned string }

func readConstants() (constants, error) {
	dir := filepath.Join(logdirs.Root(), "TeamCode", "src", "main", "java", "org", "firstinspires", "ftc", "teamcode", "Constants")
	var c constants
	for _, f := range []struct {
		name string
		to   *string
	}{{"FlywheelConstants.java", &c.flywheel}, {"TunedConstants.java", &c.tuned}} {
		raw, err := os.ReadFile(filepath.Join(dir, f.name))
		if err != nil {
			return c, err
		}
		*f.to = logdirs.Universal(string(raw))
	}
	return c, nil
}

func (c constants) follow(text string) (float64, bool) {
	if field, ok := strings.CutPrefix(text, "TunedConstants."); ok {
		text, _ = javaField(c.tuned, field)
	}
	v, err := robotlog.ParseFloat(text)
	return v, err == nil
}

func (c constants) value(name string) (float64, bool) {
	text, ok := javaField(c.flywheel, name)
	if !ok {
		text = "TunedConstants." + name
	}
	return c.follow(text)
}

var (
	coefficients = regexp.MustCompile(`(?s)FLYWHEEL_PIDVS_COEFFICIENTS\s*=\s*new FlywheelPIDVSCoefficients\((.*?)\);`)
	lineComment  = regexp.MustCompile(`//[^\n]*`)
	argument     = regexp.MustCompile(`[^,\s][^,]*`)
)

// argument i of FLYWHEEL_PIDVS_COEFFICIENTS
func (c constants) coefficient(i int) (float64, bool) {
	m := coefficients.FindStringSubmatch(c.flywheel)
	if m == nil {
		return 0, false
	}
	args := argument.FindAllString(lineComment.ReplaceAllString(m[1], " "), -1)
	if i >= len(args) {
		return 0, false
	}
	return c.follow(strings.TrimRight(args[i], " \t\r\n\f\v"))
}

type labelled struct {
	label string
	m     model
}

// from TunedConstants / FlywheelConstants
func codeModel() (labelled, error) {
	c, err := readConstants()
	if err != nil {
		return labelled{}, err
	}
	var v [7]float64
	var have [7]bool
	v[0], have[0] = c.value("FLYWHEEL_ACCEL_PER_VOLT")
	v[1], have[1] = c.coefficient(5)
	v[2], have[2] = c.coefficient(6)
	for i, n := range []string{"FLYWHEEL_FRICTION_F0", "FLYWHEEL_FRICTION_F1", "FLYWHEEL_FRICTION_F2", "FLYWHEEL_SOFTNESS"} {
		v[3+i], have[3+i] = c.value(n)
	}
	if !slices.Contains(have[:], false) {
		return labelled{"code", fromValues(v)}, nil
	}
	coast, ok := c.value("FLYWHEEL_COAST_VOLTS")
	if !ok || !have[0] || !have[1] || !have[2] {
		return labelled{}, quit("FlywheelConstants / TunedConstants lack the wheel constants")
	}
	return labelled{"code (old-shooter model)", model{accel: v[0], kv: v[1], ks: v[2], coast: coast, old: true}}, nil
}

var stampRe = regexp.MustCompile(`^\d{8}-\d{6}`)

func stamp(name string) (time.Time, bool) {
	t, err := time.Parse("20060102-150405", stampRe.FindString(filepath.Base(name)))
	return t, err == nil
}

func number(p map[string]string, key string) (float64, bool) {
	s, ok := p[key]
	if !ok {
		return 0, false
	}
	v, err := robotlog.ParseFloat(s)
	return v, err == nil
}

// the result of the tuner session that started within 30 s of the run
func sessionModel(run string) (*labelled, error) {
	at, ok := stamp(run)
	if !ok {
		return nil, nil
	}
	root := filepath.Join(logdirs.FlywheelAgent(), "agent")
	for _, s := range robotlog.Names(root) {
		t, ok := stamp(s)
		if !ok || math.Abs(t.Sub(at).Seconds()) > 30 {
			continue
		}
		p, err := properties(filepath.Join(root, s, "result.properties"))
		if err != nil {
			return nil, err
		}
		if _, two := p["friction_f0"]; two {
			var v [7]float64
			for i, n := range names {
				if v[i], ok = number(p, n); !ok {
					return nil, nil
				}
			}
			m := fromValues(v)
			if _, has := p["load_volts"]; has {
				load, ok := number(p, "load_volts")
				if !ok {
					return nil, nil
				}
				if np.Finite(load) {
					m.load = load
				}
			}
			return &labelled{"session result", m}, nil
		}
		m := model{old: true}
		for _, f := range []struct {
			key string
			to  *float64
		}{{"accel_per_volt", &m.accel}, {"kv", &m.kv}, {"ks", &m.ks}, {"coast_volts", &m.coast}} {
			if *f.to, ok = number(p, f.key); !ok {
				return nil, nil
			}
		}
		return &labelled{"session result (old-shooter model)", m}, nil
	}
	return nil, nil
}

func regime(p []float64, rise, horizon float64) string {
	lo, hi := slices.Min(p), slices.Max(p)
	if lo < -0.001 {
		return "braking"
	}
	if hi <= 0.001 {
		return "coasting"
	}
	limit := np.PyMax(40, 100*horizon)
	switch {
	case rise > limit:
		return "spin-up"
	case rise < -limit:
		return "slowing"
	}
	return "holding"
}

func (d *data) freeWindows(mask []bool, horizon float64) []*segment {
	var out []*segment
	for _, st := range stretches(mask, d.t, horizon) {
		lo, hi := st.a, st.b
		for i := lo; ; {
			j := np.Left(d.t[lo:hi], d.t[i]+horizon) + lo
			if j >= hi {
				break
			}
			w0, w1 := d.speedAt(i, lo, hi), d.speedAt(j, lo, hi)
			if w0 > 200 && d.t[j]-d.t[i] <= horizon+0.3 {
				s := d.segment(i, j+1)
				s.w0, s.w1 = w0, w1
				s.regime = regime(s.p, w1-w0, horizon)
				out = append(out, s)
			}
			if j <= i {
				break
			}
			i = j
		}
	}
	return out
}

// real - model at the end of each window, by regime in the order met, "all" last (+ = the real wheel is faster)
type byRegime struct {
	keys []string
	e    map[string][]float64
}

func windowErrors(m *model, segs []*segment) byRegime {
	ends := make([]float64, len(segs))
	np.Parallel(len(segs), func(i int) {
		_, w := m.fly(segs[i])
		ends[i] = segs[i].w1 - w[len(w)-1]
	})
	out := byRegime{e: map[string][]float64{}}
	for i, s := range segs {
		if _, ok := out.e[s.regime]; !ok {
			out.keys = append(out.keys, s.regime)
		}
		out.e[s.regime] = append(out.e[s.regime], ends[i])
	}
	var all []float64
	for _, k := range out.keys {
		all = append(all, out.e[k]...)
	}
	out.keys = append(out.keys, "all")
	out.e["all"] = all
	return out
}

// table[i] is one model's errors at horizons[i]
func verdict(table []byRegime) string {
	var wrong []string
	named := map[string]bool{}
	seen := false
	for i, by := range table {
		h := horizons[i]
		for _, name := range by.keys {
			e := by.e[name]
			if name == "all" || len(e) < 3 {
				continue
			}
			seen = true
			bias, text := np.Mean(e), ""
			if math.Abs(bias) > biasLimit[h] {
				side := "slower"
				if bias > 0 {
					side = "faster"
				}
				text = np.Sprintf("%s (real wheel %.0f %s after %g s)", name, math.Abs(bias), side, h)
			} else if rms(e) > rmsLimit[h] {
				text = np.Sprintf("%s (scatter %.0f rms after %g s)", name, rms(e), h)
			}
			if text != "" && !named[name] {
				named[name] = true
				wrong = append(wrong, text)
			}
		}
	}
	if !seen {
		return "not enough data to say"
	}
	if len(wrong) > 0 {
		return "the model is wrong in " + strings.Join(wrong, ", ")
	}
	var others []string
	for _, by := range table {
		for _, k := range by.keys {
			if (k == "spin-up" || k == "holding") && len(by.e[k]) >= 3 {
				return "the model is right"
			}
			if k != "all" && !slices.Contains(others, k) {
				others = append(others, k)
			}
		}
	}
	slices.Sort(others)
	return "not enough to say: no powered windows were judged (only " + strings.Join(others, ", ") + ")"
}

// the first time that belongs to the run: a hub's first count time can be minutes old
func (d *data) began() float64 {
	i := 0
	for i+1 < len(d.t) && d.t[i+1]-d.t[i] > 60 {
		i++
	}
	return d.t[i]
}

// the Autotuner's log goes on for minutes after it's done
func (d *data) ended() float64 {
	last := len(d.t) - 1
	for i := last; d.new && !everyRow && i >= 0; i-- {
		if d.good[i] {
			return d.t[i]
		}
	}
	return d.t[last]
}

type scored struct {
	key     string
	horizon float64
	rms     float64
}

func compareRun(name string) (string, []scored, error) {
	var text strings.Builder
	out := func(format string, args ...any) { text.WriteString(np.Sprintf(format, args...)) }
	d, err := load(name)
	if err != nil {
		return "", nil, err
	}
	mask := slices.Clone(d.good)
	var fitted []*segment
	var where string
	if rows, ok := d.identifyRows(); ok {
		clear(mask[:rows.b])
		fitted, where = []*segment{d.segment(rows.a, rows.b)}, "after IDENTIFY (the fresh fit saw only IDENTIFY)"
	} else {
		from := d.began()
		end := from + float64(0.65*(d.ended()-from))
		early := make([]bool, len(mask))
		for i := range mask {
			early[i] = d.good[i] && d.t[i] < end
			mask[i] = mask[i] && d.t[i] >= end
		}
		fitted = d.powered(early)
		where = "in the last 35% of the run (the fresh fit saw only the first 65%)"
	}
	code, err := codeModel()
	if err != nil {
		return "", nil, err
	}
	models := []labelled{code}
	session, err := sessionModel(d.name)
	if err != nil {
		return "", nil, err
	}
	if session != nil {
		models = append(models, *session)
	}
	if len(fitted) > 0 {
		q, _ := newProblem(fitted).fit(100, 0.0021, false)
		models = append(models, labelled{"fresh fit", unpack(q)})
	}
	out("%s: judged on ball-free windows %s\n", d.title(), where)
	frees := make([][]*segment, len(horizons))
	np.Parallel(len(horizons), func(i int) { frees[i] = d.freeWindows(mask, horizons[i]) })
	if len(frees[0]) == 0 {
		out("  nothing left to judge on\n")
		return text.String(), nil, nil
	}
	var total []scored
	for _, l := range models {
		table := make([]byRegime, len(horizons))
		for i := range horizons {
			table[i] = windowErrors(&l.m, frees[i])
		}
		out("  %s: %s\n", l.label, describe(&l.m))
		for _, reg := range []string{"all", "spin-up", "holding", "slowing", "coasting", "braking"} {
			any := false
			for _, t := range table {
				any = any || len(t.e[reg]) > 0
			}
			if !any {
				continue
			}
			var cells []string
			for i, h := range horizons {
				cell := np.Sprintf("%g s: -", h)
				if e := table[i].e[reg]; len(e) > 0 {
					cell = np.Sprintf("%g s: %+4.0f / %3.0f (%d)", h, np.Mean(e), rms(e), len(e))
				}
				cells = append(cells, np.Sprintf("%-22s", cell))
			}
			out("    %-8s %s\n", reg, strings.Join(cells, " | "))
		}
		out("    -> %s\n", verdict(table))
		key, _, _ := strings.Cut(l.label, " (")
		for i, h := range horizons {
			if e := table[i].e["all"]; len(e) > 0 {
				total = append(total, scored{key, h, rms(e)})
			}
		}
	}
	return text.String(), total, nil
}

func cmdCompare(runs []string) error {
	texts := make([]string, len(runs))
	totals := make([][]scored, len(runs))
	errs := make([]error, len(runs))
	np.Parallel(len(runs), func(i int) { texts[i], totals[i], errs[i] = compareRun(runs[i]) })
	var keys []string
	by := map[string]map[float64][]float64{}
	for i := range runs {
		if errs[i] != nil {
			return errs[i]
		}
		os.Stdout.WriteString(texts[i])
		for _, s := range totals[i] {
			if by[s.key] == nil {
				by[s.key] = map[float64][]float64{}
				keys = append(keys, s.key)
			}
			by[s.key][s.horizon] = append(by[s.key][s.horizon], s.rms)
		}
	}
	say("cells: bias (real - model) / rms in ticks/s (windows)\n")
	if len(runs) > 1 {
		say("over all runs, rms of each run's rms:\n")
		for _, k := range keys {
			var parts []string
			for _, h := range horizons {
				if v := by[k][h]; len(v) > 0 {
					parts = append(parts, np.Sprintf("%g s: %.0f (%d runs)", h, rms(v), len(v)))
				}
			}
			say("  %-15s %s\n", k, strings.Join(parts, ", "))
		}
	}
	return nil
}
