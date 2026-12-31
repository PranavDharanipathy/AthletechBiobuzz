package shotvideo

import (
	"cmp"
	"encoding/binary"
	"math"
	"math/cmplx"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/robotlog"
)

const shooterGrep = `flywheel|shooter|turret|blocker|intake|fiArm|Tuner|sync|phase|shooterToggle|feeding`

func findTemporal(spec string) (string, error) {
	if logdirs.IsDir(spec) {
		return filepath.Abs(spec)
	}
	dir := logdirs.Temporal()
	var runs []string
	for _, d := range robotlog.Names(dir) {
		if logdirs.Exists(filepath.Join(dir, d, "events.bin")) {
			runs = append(runs, d)
		}
	}
	if spec != "last" && spec != "latest" {
		runs = slices.DeleteFunc(runs, func(r string) bool { return !strings.Contains(r, spec) })
	}
	if len(runs) == 0 {
		return "", die("no temporal log like %s in %s (bb temporal pull)", pyRepr(spec), dir)
	}
	return filepath.Join(dir, runs[len(runs)-1]), nil
}

type tkey struct {
	kind, name string
	labels     map[int]string
}

type event struct {
	t, value float64
	key      int32
}

type temporal struct {
	keys  map[int]tkey
	order []int // key ids in file order
	raw   []byte
	n     int
}

// int64 ns, int32 key, int32 aux, float64 value
const eventBytes = 24

func openTemporal(path string) (*temporal, error) {
	lines, err := logdirs.Lines(filepath.Join(path, "keys.tsv"))
	if err != nil {
		return nil, die("cannot read temporal log %s: %v", path, err)
	}
	tl := &temporal{keys: map[int]tkey{}}
	for i := 1; i < len(lines); i++ {
		p := strings.Split(lines[i], "\t")
		if len(p) < 3 {
			continue
		}
		id, err := strconv.Atoi(p[0])
		if err != nil || id < 0 || p[0][0] == '+' {
			continue
		}
		labels := map[int]string{}
		if len(p) > 3 && p[3] != "" {
			for _, item := range strings.Split(p[3], "|") {
				k, v, _ := strings.Cut(item, "=")
				if n, err := strconv.Atoi(k); err == nil && k[0] != '+' {
					labels[n] = v
				}
			}
		}
		if _, seen := tl.keys[id]; !seen {
			tl.order = append(tl.order, id)
		}
		tl.keys[id] = tkey{p[1], p[2], labels}
	}
	raw, err := logdirs.ReadBytes(filepath.Join(path, "events.bin"))
	if err != nil {
		return nil, die("cannot read temporal log %s: %v", path, err)
	}
	tl.raw, tl.n = raw, len(raw)/eventBytes // a cut-off last record is dropped
	for i := 1; i < tl.n; i++ {
		if tl.ns(i) < tl.ns(i-1) {
			tl.byTime()
			break
		}
	}
	return tl, nil
}

func (tl *temporal) ns(i int) int64 {
	return int64(binary.LittleEndian.Uint64(tl.raw[i*eventBytes:]))
}

// a big log is 200 MB and nearly always in order already: it stays as the bytes it came in, sorted only if it has to be
func (tl *temporal) byTime() {
	order := make([]int, tl.n)
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(tl.ns(a), tl.ns(b)) })
	sorted := make([]byte, tl.n*eventBytes)
	for i, from := range order {
		copy(sorted[i*eventBytes:], tl.raw[from*eventBytes:(from+1)*eventBytes])
	}
	tl.raw = sorted
}

func (tl *temporal) at(i int) event {
	b := tl.raw[i*eventBytes : (i+1)*eventBytes]
	return event{t: float64(int64(binary.LittleEndian.Uint64(b))) * 1e-9, key: int32(binary.LittleEndian.Uint32(b[8:])), value: math.Float64frombits(binary.LittleEndian.Uint64(b[16:]))}
}

func (tl *temporal) ids(kind, name string, rx *regexp.Regexp) []int {
	var out []int
	for _, id := range tl.order {
		k := tl.keys[id]
		if (kind == "" || k.kind == kind) && (name == "" || k.name == name) && (rx == nil || rx.MatchString(k.name)) {
			out = append(out, id)
		}
	}
	return out
}

func (tl *temporal) series(key int) (t, v []float64) {
	for i := range tl.n {
		if int(int32(binary.LittleEndian.Uint32(tl.raw[i*eventBytes+8:]))) == key {
			e := tl.at(i)
			t = append(t, e.t)
			v = append(v, e.value)
		}
	}
	return
}

// robot log seconds = temporal seconds + offset. Exact from the sync marks both logs get at the same instant
// (SHT tuner, Temporal Log Red); else from the flywheel speed, which both logged every loop
func linkTemporal(run *robotlog.Run, tl *temporal) (float64, string, error) {
	events, err := run.Events()
	if err != nil {
		return 0, "", err
	}
	type mark struct{ value, t float64 }
	var marks []mark
	for _, e := range events {
		if e.Source == "sync" && e.Value != "" && e.Value != "NaN" {
			v, err := parseFloat(e.Value)
			if err != nil {
				return 0, "", die("sync mark is not a number: %s", pyRepr(e.Value))
			}
			marks = append(marks, mark{v, e.T})
		}
	}
	if sync := tl.ids("phase", "sync", nil); len(marks) > 0 && len(sync) > 0 {
		st, sv := tl.series(sync[0])
		var diffs []float64
		if len(st) > 0 {
			for _, m := range marks {
				j := 0
				for i := range sv {
					if math.Abs(sv[i]-m.value) < math.Abs(sv[j]-m.value) {
						j = i
					}
				}
				if math.Abs(sv[j]-m.value) < 1e-3 {
					diffs = append(diffs, m.t-st[j])
				}
			}
		}
		if len(diffs) > 0 {
			lo, hi := minMax(diffs)
			return median(diffs), "sync marks (" + strconv.Itoa(len(diffs)) + ", spread " + ff(1000*(hi-lo), 1) + " ms)", nil
		}
	}
	keys := tl.ids("var", "", regexp.MustCompile(`\.flywheel\.currentVelocity$`))
	if len(keys) == 0 {
		return 0, "", die("no sync marks and no flywheel speed in this temporal log: cannot line it up")
	}
	tt, tv := tl.series(keys[0])
	rt, err := column(run, "time.t")
	if err != nil {
		return 0, "", err
	}
	rv, err := column(run, "flywheel.velocity")
	if err != nil {
		return 0, "", err
	}
	if len(tt) < 2 {
		return 0, "", die("too little flywheel speed in this temporal log to line it up")
	}
	if len(rt) < 2 {
		return 0, "", die("run %s has no frames", run.Folder)
	}
	const grid = 0.005
	resample := func(t, v []float64) ([]float64, error) {
		x := arange(t[0], t[len(t)-1], grid)
		if len(x) == 0 || len(x) > 4<<20 {
			return nil, die("cannot line up logs spanning %s s", ff(t[len(t)-1]-t[0], 0))
		}
		var real []float64
		for _, s := range v {
			if !math.IsNaN(s) {
				real = append(real, s)
			}
		}
		mean := pairwiseSum(real) / float64(len(real))
		out := make([]float64, len(x))
		for i, at := range x {
			j := max(0, min(len(t)-1, searchRight(t, at)-1))
			if y := v[j] - mean; finite(y) {
				out[i] = y
			}
		}
		return out, nil
	}
	a, err := resample(tt, tv)
	if err != nil {
		return 0, "", err
	}
	b, err := resample(rt, rv)
	if err != nil {
		return 0, "", err
	}
	n := 1
	for n < len(a)+len(b) {
		n <<= 1
	}
	plan := newFFT(n)
	fa, fb := make([]complex128, n), make([]complex128, n)
	for i, v := range a {
		fa[i] = complex(v, 0)
	}
	for i, v := range b {
		fb[i] = complex(v, 0)
	}
	plan.run(fa)
	plan.run(fb)
	// inverse: conjugate, forward, conjugate
	for i := range fa {
		fb[i] = cmplx.Conj(fb[i] * cmplx.Conj(fa[i]))
	}
	plan.run(fb)
	lag := 0
	for i := range fb {
		if real(fb[i]) > real(fb[lag]) {
			lag = i
		}
	}
	if lag > n/2 {
		lag -= n
	}
	// b(x) ~ a(x - lag*grid) -> robot time rt[0] + i grid = temporal time tt[0] + (i - lag) grid
	return rt[0] - tt[0] + float64(lag)*grid, "flywheel speed cross-correlation (+-" + ff(grid*1000, 0) + " ms)", nil
}

func cmdLink(a *args) error {
	name := a.str("name")
	review, err := load(name)
	if err != nil {
		return err
	}
	entry, err := entryFor(review, a.str("run"))
	if err != nil {
		return err
	}
	path, err := findTemporal(a.str("session"))
	if err != nil {
		return err
	}
	tl, err := openTemporal(path)
	if err != nil {
		return err
	}
	run, err := openRun(entry.str("folder"))
	if err != nil {
		return err
	}
	offset, how, err := linkTemporal(run, tl)
	if err != nil {
		return err
	}
	entry.set("temporal", newObj("path", path, "to_robot", offset, "how", how))
	if err := save(name, review); err != nil {
		return err
	}
	printf("%s: robot log time = temporal time %s s (%s)\n", filepath.Base(path), fp(offset, 4), how)
	if o, ok := offsetOf(entry); ok {
		printf("video time = temporal time %s s\n", fp(offset+o, 4))
	}
	return nil
}

func cmdAt(a *args) error {
	review, err := load(a.str("name"))
	if err != nil {
		return err
	}
	videoT, want := a.float("t", 0), a.str("run")
	var entry *obj
	var run *robotlog.Run
	var lt float64
	for _, e := range runEntries(review) {
		offset, synced := offsetOf(e)
		if !synced || !strings.Contains(e.str("name"), want) {
			continue
		}
		r, err := openRun(e.str("folder"))
		if err != nil {
			return err
		}
		t, err := column(r, "time.t")
		if err != nil {
			return err
		}
		if at := videoT - offset; len(t) > 0 && t[0]-1 <= at && at <= t[len(t)-1]+1 {
			entry, run, lt = e, r, at
			break
		}
	}
	if entry == nil {
		return die("no synced run covers video %s s", ff(videoT, 3))
	}
	link := entry.obj("temporal")
	t := run.Col("time.t")
	i := max(0, min(searchLeft(t, lt), len(t)-1))
	also := ""
	var tt float64
	if link != nil {
		tt = lt - link.num("to_robot")
		also = " = temporal " + ff(tt, 3) + " s"
	}
	printf("video %s s = %s log %s s%s\n", ff(videoT, 3), entry.str("name"), ff(lt, 3), also)
	for _, c := range []string{"pose.x", "pose.y", "pose.heading", "pose.speed", "pose.omega", "flywheel.target", "flywheel.velocity", "flywheel.raw_velocity", "flywheel.power",
		"blocker.clear", "blocker.flywheel_ready", "blocker.aim_ready", "intake.state", "turret.target", "turret.position", "turret.error",
		"shooter.shot_distance", "shooter.distance", "shooter.shot_miss", "power.battery_v"} {
		if run.Has(c) {
			printf("  %-24s %10s\n", c, ff(run.At(c, i), 2))
		}
	}
	if window := a.float("window", 0); link != nil && window > 0 {
		return temporalDump(link, tt, window, window, a, entry, lt-tt)
	}
	return nil
}

func temporalDump(link *obj, center, before, after float64, a *args, entry *obj, toRobot float64) error {
	tl, err := openTemporal(link.str("path"))
	if err != nil {
		return err
	}
	grep, kinds := shooterGrep, "var,phase,write"
	if a.has("grep") {
		grep = a.str("grep")
	}
	if a.has("kinds") {
		kinds = a.str("kinds")
	}
	var rx *regexp.Regexp
	if grep != "" {
		if rx, err = regexp.Compile(grep); err != nil {
			return die("bad --grep: %v", err)
		}
	}
	var only []string
	if kinds != "" {
		only = strings.Split(kinds, ",")
	}
	offset, synced := offsetOf(entry)
	last := map[int32]float64{}
	from := sort.Search(tl.n, func(i int) bool { return tl.at(i).t >= center-before })
	for i := from; i < tl.n; i++ {
		e := tl.at(i)
		if !(e.t <= center+after) {
			break
		}
		k, ok := tl.keys[int(e.key)]
		if !ok {
			k = tkey{kind: "?", name: "key" + strconv.Itoa(int(e.key))}
		}
		if only != nil && !slices.Contains(only, k.kind) || rx != nil && !rx.MatchString(k.name) {
			continue
		}
		if v, seen := last[e.key]; k.kind == "read" && seen && v == e.value {
			continue
		}
		last[e.key] = e.value
		text := ""
		if finite(e.value) && e.value == math.Trunc(e.value) && math.Abs(e.value) < 1<<53 {
			text = k.labels[int(e.value)]
		}
		if text == "" {
			text = fg(e.value, 6)
		}
		video := math.NaN()
		if synced {
			video = e.t + toRobot + offset
		}
		printf("  video %8s  temporal %9s  %7s ms  %-5s %-60s %s\n", ff(video, 3), ff(e.t, 4), fp(1000*(e.t-center), 0), k.kind, k.name, text)
	}
	return nil
}

func cmdTemporal(a *args) error {
	name, id := a.str("name"), a.str("ball")
	review, err := load(name)
	if err != nil {
		return err
	}
	rows, err := readShots(name)
	if err != nil {
		return err
	}
	r := findShot(rows, id)
	if r == nil {
		return die("no ball %s", id)
	}
	var entry *obj
	for _, e := range runEntries(review) {
		if e.str("name") == r["run"] {
			entry = e
			break
		}
	}
	if entry == nil {
		return die("run %s of ball %s is not in this review", r["run"], id)
	}
	link := entry.obj("temporal")
	if link == nil {
		return die("run %s has no temporal log linked (link %s --run %s SESSION)", entry.str("name"), name, entry.str("name"))
	}
	if _, err := os.Stat(link.str("path")); err != nil {
		return die("the linked temporal log is gone: %s", link.str("path"))
	}
	lt, err := num(r, "log_t")
	if err != nil {
		return err
	}
	contact := lt - link.num("to_robot")
	video := ""
	if r["video_t"] != "" {
		video = " = video " + r["video_t"]
	}
	printf("%s: contact at robot log %s s = temporal %s s%s; changes and reads that changed:\n", id, r["log_t"], ff(contact, 4), video)
	return temporalDump(link, contact, a.float("before", 0.4), a.float("after", 1.0), a, entry, link.num("to_robot"))
}
