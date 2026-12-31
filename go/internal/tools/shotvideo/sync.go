package shotvideo

import (
	"math"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"biobuzz/internal/robotlog"
)

func logTime(run *robotlog.Run, spec string) (float64, error) {
	if spec == "move" {
		t, ok, err := firstMove(run)
		if err == nil && !ok {
			err = die("the robot never moves in this run")
		}
		return t, err
	}
	kind, n, ok := strings.Cut(spec, ":")
	if ok && (kind == "ball" || kind == "open") {
		i, err := strconv.Atoi(strings.TrimSpace(n))
		if err != nil {
			return 0, die("not a number: %s", spec)
		}
		var times []float64
		if kind == "ball" {
			balls, err := findBalls(run)
			if err != nil {
				return 0, err
			}
			for _, b := range balls {
				times = append(times, b.logT)
			}
		} else if times, err = opens(run); err != nil {
			return 0, err
		}
		// Python list indexing: 0 is the last one
		i--
		if i < 0 {
			i += len(times)
		}
		if i < 0 || i >= len(times) {
			return 0, die("no %s: this run has %d", spec, len(times))
		}
		return times[i], nil
	}
	t, err := parseFloat(spec)
	if err != nil {
		return 0, die("not a log time: %s (seconds, 'move', 'ball:N' or 'open:N')", pyRepr(spec))
	}
	return t, nil
}

type match struct {
	n           int
	negRMS, off float64
	pairs       [][2]float64
}

func (m match) beats(o match) bool { return m.n > o.n || m.n == o.n && m.negRMS > o.negRMS }

// one offset's score: each event in turn takes the nearest ball nobody took yet, within tol
type voter struct {
	video, log []float64
	order      []int // the log's balls by time
	tol        float64
	used       []bool
	pairs      [][2]float64
	diffs      []float64
}

func (w *voter) vote(off float64) bool {
	clear(w.used)
	w.pairs, w.diffs = w.pairs[:0], w.diffs[:0]
	p := 0
	for _, vv := range w.video {
		reached := func(i int) bool { return vv-(w.log[w.order[i]]+off) <= w.tol }
		for p > 0 && reached(p-1) {
			p--
		}
		for p < len(w.order) && !reached(p) {
			p++
		}
		k, best := -1, math.Inf(1)
		for i := p; i < len(w.order); i++ {
			j := w.order[i]
			d := math.Abs(vv - (w.log[j] + off))
			if !(d <= w.tol) {
				break
			}
			if !w.used[j] && (d < best || d == best && j < k) {
				k, best = j, d
			}
		}
		if k >= 0 {
			w.used[k] = true
			w.pairs = append(w.pairs, [2]float64{vv, w.log[k]})
			w.diffs = append(w.diffs, vv-w.log[k])
		}
	}
	return len(w.pairs) > 0
}

func (w *voter) match() match {
	refined := median(w.diffs)
	for i, d := range w.diffs {
		w.diffs[i] = (d - refined) * (d - refined)
	}
	return match{n: len(w.pairs), negRMS: -math.Sqrt(pairwiseSum(w.diffs) / float64(len(w.diffs))), off: refined}
}

// best offset (video = log + offset) by voting: every video/log pair proposes one, the one most others agree with wins.
// The second answer is the best one that is really another offset.
func matchTimes(video, log []float64, tol float64) (*match, *match) {
	order := make([]int, len(log))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return log[order[i]] < log[order[j]] })
	newVoter := func() *voter {
		return &voter{video: video, log: log, order: order, tol: tol, used: make([]bool, len(log))}
	}
	tried := make([]match, len(video)*len(log))
	parallel(len(video), func(lo, hi int) {
		w := newVoter()
		for v := lo; v < hi; v++ {
			for l := range log {
				if w.vote(video[v] - log[l]) {
					tried[v*len(log)+l] = w.match()
				}
			}
		}
	})
	pick := func(ok func(m match) bool) int {
		best := -1
		for i, m := range tried {
			if m.n > 0 && ok(m) && (best < 0 || m.beats(tried[best])) {
				best = i
			}
		}
		return best
	}
	first := pick(func(match) bool { return true })
	if first < 0 {
		return nil, nil
	}
	best := tried[first]
	w := newVoter()
	w.vote(video[first/len(log)] - log[first%len(log)])
	best.pairs = w.pairs
	if second := pick(func(m match) bool { return math.Abs(m.off-best.off) > 3*tol }); second >= 0 {
		return &best, &tried[second]
	}
	return &best, nil
}

var zoneRx = regexp.MustCompile(` [A-Z]{2,5} `)

func parseStarted(s string) (time.Time, error) {
	return time.Parse("Mon Jan 2 15:04:05 2006", zoneRx.ReplaceAllString(s, " "))
}

func cmdSync(a *args) error {
	name := a.str("name")
	review, err := load(name)
	if err != nil {
		return err
	}
	entry, err := entryFor(review, a.str("run"))
	if err != nil {
		return err
	}
	run, err := openRun(entry.str("folder"))
	if err != nil {
		return err
	}
	byEar := a.bools["audio"]
	var sound *soundInfo
	if anchor := a.str("anchor"); anchor != "" {
		parts := strings.Split(anchor, "=")
		if len(parts) != 2 {
			return die("--anchor is VIDEO_S=LOG, not %s", pyRepr(anchor))
		}
		vt, err := parseFloat(parts[0])
		if err != nil {
			return die("--anchor: not a video time: %s", pyRepr(parts[0]))
		}
		lt, err := logTime(run, parts[1])
		if err != nil {
			return err
		}
		entry.set("offset", vt-lt)
		entry.set("how", "anchor video "+parts[0]+" = log "+parts[1]+" ("+ff(lt, 3)+")")
		printf("offset %s s from the anchor\n", fp(vt-lt, 3))
	} else {
		var events []float64
		tol := a.float("tol", 0)
		if byEar {
			if sound, err = soundOf(review); err != nil {
				return err
			}
			for _, p := range sound.peaks {
				events = append(events, p.t)
			}
			if tol == 0 {
				tol = 0.06
			}
		} else {
			if events, err = floats(a.str("events"), 0, "--events"); err != nil {
				return err
			}
			if tol == 0 {
				tol = 0.12
			}
		}
		balls, err := findBalls(run)
		if err != nil {
			return err
		}
		log := make([]float64, len(balls))
		for i, b := range balls {
			log[i] = b.logT
		}
		if w := a.str("window"); w != "" {
			r, err := floats(w, 2, "--window")
			if err != nil {
				return err
			}
			events = slices.DeleteFunc(events, func(t float64) bool { return !(r[0] <= t && t <= r[1]) })
		}
		// every event against every ball, for every event
		if float64(len(events))*float64(len(events))*float64(len(log)) > 5e10 {
			return die("%d events x %d balls is too much to try: narrow it with --window", len(events), len(log))
		}
		best, other := matchTimes(events, log, tol)
		if best == nil {
			return die("nothing lines up")
		}
		spread := ff(-best.negRMS*1000, 0)
		printf("offset %s s: %d of %d video events land on balls in the log (%d balls), spread %s ms\n", fp(best.off, 3), best.n, len(events), len(log), spread)
		for _, p := range best.pairs {
			printf("   video %8s  <->  log %8s   (%s ms)\n", ff(p[0], 3), ff(p[1], 3), fp(1000*(p[0]-p[1]-best.off), 0))
		}
		if other != nil {
			printf("next best: %s s with %d matches\n", fp(other.off, 3), other.n)
		}
		sure := best.n >= 3 && (other == nil || other.n <= best.n-2)
		by := "marked events"
		if byEar {
			by = "sound"
		}
		how := by + ", " + strconv.Itoa(best.n) + " matches, spread " + spread + " ms"
		if sure {
			println("sure")
		} else {
			println("NOT sure: add more events, or an anchor, and check it in the pictures")
			how += ", not sure"
		}
		entry.set("offset", best.off)
		entry.set("how", how)
		kept := []any{}
		if !byEar {
			for _, v := range events {
				kept = append(kept, v)
			}
		}
		review.set("sync_events", kept)
	}
	if err := save(name, review); err != nil {
		return err
	}
	rows, err := refreshShots(name, review)
	if err != nil {
		return err
	}
	synced := 0
	for _, r := range rows {
		if r["video_t"] != "" {
			synced++
		}
	}
	printf("%d balls now have video times (%s)\n", synced, shotsPath(name))
	if _, err := os.Stat(inFolder(name, "audio.png")); err == nil && review.obj("video").truth("audio") {
		if sound == nil {
			if sound, err = soundOf(review); err != nil {
				return err
			}
		}
		pic, err := audioPicture(name, review, sound)
		if err != nil {
			return err
		}
		println("redrawn with the balls on it:", pic)
	}
	// the other runs of the same robot boot share its clock: say where they should land
	offset, _ := offsetOf(entry)
	for _, other := range runEntries(review) {
		if _, has := offsetOf(other); other == entry || has {
			continue
		}
		a, err1 := parseStarted(other.str("started"))
		b, err2 := parseStarted(entry.str("started"))
		if err1 == nil && err2 == nil {
			d := a.Sub(b).Seconds()
			printf("  %s started %s s after this one by the robot clock: its offset should be about %s s (+-1.5)\n", other.str("name"), ff(d, 0), fp(offset+d, 1))
		}
	}
	return nil
}
