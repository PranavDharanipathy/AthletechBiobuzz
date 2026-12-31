package tuneloop

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/robotlog"
	"biobuzz/internal/tools/flywheelfit/np"
	. "biobuzz/internal/tools/matchreview/pyfmt"
)

const (
	minBursts = 8
	vetoShare = 0.25
)

var (
	spoiled    = regexp.MustCompile(`(?i)jam|hit|rattl|spoil|defend|double|stuck|bump|pushed`)
	proposed   = regexp.MustCompile(`proposed FLYWHEEL_VELOCITIES: .*`)
	burstCount = regexp.MustCompile(`(\d+) bursts scored`)
	tuners     = []string{"flywheel stability", "flywheel shots", "turret hold", "turret track"}
)

// everything the plan is made from, read and fitted at the same time
type evidence struct {
	loop      loop
	shots     []shot
	run       *robotlog.Run
	lag, corr float64
	aligned   bool
	pods      *podFit
	events    *table
	gains     *table
	bursts    int
	code      *code
	stale     map[string]string // kind -> why this session's gains are worth nothing now
	podX      float64
	podY      float64

	tableText   string
	tableOK     bool
	physicsText string
}

func gather(name string) (*evidence, error) {
	l, err := loadLoop(name)
	if err != nil {
		return nil, err
	}
	e := &evidence{loop: l}
	session, run := l.text("sht"), l.text("run")
	jobs := []func() error{
		func() (err error) { e.shots, err = l.shots(); return err },
		func() (err error) {
			if len(l.reviews()) == 0 {
				e.tableText = "no reviews"
				return nil
			}
			e.tableText, e.tableOK, err = capture("shot-video", "fit")
			return err
		},
		func() (err error) {
			e.physicsText, _, err = capture("flywheel-fit", "fit", run, "--no-save")
			return err
		},
		func() (err error) {
			if e.run, err = robotlog.OpenRun(run); err != nil {
				return err
			}
			if e.run.Rows == 0 {
				return fmt.Errorf("run %s is empty", run)
			}
			return nil
		},
		func() (err error) { e.events, err = readTable(shtPath(session, "events.csv")); return err },
		func() (err error) {
			if e.gains, err = readTable(shtPath(session, "gains.csv")); err == nil && !e.gains.has("t") {
				err = fmt.Errorf("SHT %s: gains.csv has no rows", session)
			}
			return err
		},
		func() (err error) { e.bursts, err = countBursts(session); return err },
		func() (err error) {
			if e.code, err = loadCode(); err == nil {
				e.stale = e.code.stale(session)
			}
			return err
		},
		func() error {
			src, err := logdirs.ReadText(Constants("DrivetrainConstants.java"))
			if err != nil {
				return err
			}
			if e.podX, err = readPod(src, "x"); err != nil {
				return err
			}
			e.podY, err = readPod(src, "y")
			return err
		},
	}
	var sht *table
	jobs = append(jobs, func() (err error) { sht, err = readTable(shtPath(session, "loop.csv")); return err })
	if err := together(jobs); err != nil {
		return nil, err
	}
	if n := len(e.events.head); n > 0 && e.events.n > 0 && !e.events.has("t", "tuner", "knob", "from", "to", "baseline_kept") {
		return nil, fmt.Errorf("SHT %s: events.csv misses columns", session)
	}
	return e, together([]func() error{
		func() error {
			if !sht.has("t", "fw_vel") || !e.run.Has("time.t") || !e.run.Has("flywheel.velocity") {
				return errors.New("no flywheel speed in the SHT's loop.csv or the robot log: they can't be lined up")
			}
			e.lag, e.corr, e.aligned = shtToLog(sht.cols["t"], sht.cols["fw_vel"], e.run.Col("time.t"), e.run.Col("flywheel.velocity"))
			return nil
		},
		func() (err error) { e.pods, err = fitPods(e.run); return err },
	})
}

func together(jobs []func() error) error {
	errs := make([]error, len(jobs))
	var wg sync.WaitGroup
	for i, job := range jobs {
		wg.Go(func() { errs[i] = job() })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func countBursts(session string) (int, error) {
	if p := shtPath(session, "bursts.csv"); logdirs.IsFile(p) {
		lines, err := logdirs.Lines(p)
		return max(0, len(lines)-1), err
	}
	if p := shtPath(session, "findings.md"); logdirs.IsFile(p) {
		text, err := logdirs.ReadText(p)
		if m := burstCount.FindStringSubmatch(text); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n, err
		}
		return 0, err
	}
	return 0, nil
}

type plan struct {
	name  string
	md    []string
	items []any
	notes []any
	pods  *Obj
}

func (p *plan) add(lines ...string) { p.md = append(p.md, lines...) }

func (p *plan) say(format string, args ...any) { p.add(fmt.Sprintf(format, args...)) }

func (p *plan) item(kind, key string, more ...any) {
	p.items = append(p.items, NewObj(append([]any{"kind", kind, "key", key}, more...)...))
}

func analyze(name string) error {
	e, err := gather(name)
	if err != nil {
		return err
	}
	session, run := e.loop.text("sht"), e.loop.text("run")
	if len(e.loop.reviews()) > 0 {
		fmt.Print(toolLine("shot-video", "fit"))
	}
	fmt.Print(toolLine("flywheel-fit", "fit", run, "--no-save"))

	p := &plan{name: name, items: []any{}, notes: []any{}}
	quoted := make([]string, 0, 4)
	for _, r := range e.loop.reviews() {
		quoted = append(quoted, "`"+r+"`")
	}
	p.add("# Tune loop "+name, "")
	p.say("SHT session `%s`, robot-log run `%s`, reviews %s. Analyzed %s.", session, run, strings.Join(quoted, ", "), time.Now().Format("2006-01-02T15:04"))
	p.add("")

	unmarked := p.balls(e)
	p.table(e, unmarked)
	vetoed := p.keeps(e)
	p.gains(e, vetoed, unmarked)
	p.turretAim(e)
	p.add("## Flywheel model", "")
	p.say("`bb flywheel-fit fit %s --no-save` -> `flywheel-fit.txt`. The wheel model comes from the Flywheel Autotuner (`bb flywheel-agent apply`): `bb flywheel-fit compare` shows where it is wrong; never edit it by hand.", run)
	p.add("")
	p.podOffsets(e)
	if err := p.poseChecks(e); err != nil {
		return err
	}

	var ready []string
	for _, i := range p.items {
		if o := i.(*Obj); Truthy(o.Get("ready")) {
			ready = append(ready, Str(o.Get("kind"))+" "+Str(o.Get("key")))
		}
	}
	p.add("## Apply", "", "Ready: "+or(strings.Join(ready, ", "), "nothing")+".", "", "`"+self+" apply "+name+"` (`--pods` for the pod offsets, after asking).", "")

	o := NewObj("loop", name, "sht", session, "run", run, "items", p.items, "notes", p.notes)
	if p.pods != nil {
		o.Set("pods", p.pods)
	}
	text := strings.Join(p.md, "\n")
	for _, f := range [][2]string{{basisFile, e.code.basis()}, {"table-fit.txt", e.tableText}, {"flywheel-fit.txt", e.physicsText}, {"PLAN.md", text}, {"plan.json", Dumps(o, 1, false)}} {
		if err := WriteText(loopPath(name, f[0]), f[1]); err != nil {
			return err
		}
	}
	e.loop.Set("status", "analyzed")
	if err := e.loop.save(); err != nil {
		return err
	}
	_, err = os.Stdout.WriteString(text + "\n")
	return err
}

// returns how many balls nobody has looked at yet
func (p *plan) balls(e *evidence) int {
	counts := map[string]int{}
	marked, unmarked := 0, 0
	for _, s := range e.shots {
		switch {
		case s.marked():
			marked++
			counts[s["outcome"]]++
		case s["outcome"] == "":
			unmarked++
		}
	}
	var list []string
	for _, o := range slices.Sorted(maps.Keys(counts)) {
		list = append(list, fmt.Sprintf("%s %d", o, counts[o]))
	}
	p.add("## Balls", "")
	p.say("%d balls logged, %d marked: %s.", len(e.shots), marked, or(strings.Join(list, ", "), "none"))
	p.add("")
	if unmarked > 0 {
		p.say("**%d balls are not marked yet.** Mark them before applying.", unmarked)
		p.add("")
		p.notes = append(p.notes, fmt.Sprintf("%d balls unmarked", unmarked))
	}
	return unmarked
}

func (p *plan) table(e *evidence, unmarked int) {
	moved := strings.TrimSpace(proposed.FindString(e.tableText))
	ready := e.tableOK && moved != "" && !strings.Contains(e.tableText, "no change:") && unmarked == 0
	p.item("table", "FLYWHEEL_VELOCITIES", "ready", ready, "why", or(moved, "see table-fit.txt"))
	what := "no change."
	if ready {
		what = "**will move** " + moved
	}
	p.add("## Flywheel table", "", "`bb shot-video fit` over every review, this loop's and older ones (`table-fit.txt`): "+what, "")
}

// every value the SHT kept, against what the video shows of the balls it was judged on
func (p *plan) keeps(e *evidence) (vetoed map[string]string) {
	vetoed = map[string]string{}
	found := "not found"
	if e.aligned {
		found = F("%+.3f s", e.lag)
	}
	p.add("## SHT keeps", "")
	p.say("SHT time -> log time: %s (flywheel speed cross-correlation %s). %d bursts.", found, F("%.2f", e.corr), e.bursts)
	p.add("", "| t | tuner | knob | from -> to | balls in the trial | spoiled | verdict |", "|---|---|---|---|---|---|---|")
	names := e.gains.head[1:]
	type ball struct {
		shot
		t float64
	}
	var balls []ball
	if e.aligned {
		for _, s := range e.shots {
			if t, ok := s.number("log_t"); ok && s["run"] == e.loop.text("run") && s.marked() {
				balls = append(balls, ball{s, t - e.lag})
			}
		}
	}
	last := map[int]float64{}
	c := e.events.cols
	for i := range e.events.n {
		t, tuner, k := c["t"][i], int(c["tuner"][i]), int(c["knob"][i])
		from := last[tuner]
		last[tuner] = t
		if !(c["baseline_kept"][i] > 0) {
			continue
		}
		name, who := strconv.Itoa(k), strconv.Itoa(tuner)
		if k >= 0 && k < len(names) {
			name = names[k]
		}
		if tuner >= 0 && tuner < len(tuners) {
			who = tuners[tuner]
		}
		inside := 0
		var bad []string
		for _, b := range balls {
			if from <= b.t && b.t <= t {
				inside++
				if b.shot["outcome"] == "blocked" || b.shot["outcome"] == "none" || spoiled.MatchString(b.shot["note"]) {
					bad = append(bad, b.shot["ball"])
				}
			}
		}
		verdict := "ok"
		if len(bad) > 0 && float64(len(bad)) >= vetoShare*float64(inside) {
			verdict = "VETOED"
			vetoed[name] = fmt.Sprintf("kept at %.0f s on %d balls, %d spoiled in the video (%s)", t, inside, len(bad), strings.Join(bad, ", "))
		}
		p.say("| %.0f | %s | %s | %s -> %s | %d | %d | %s |", t, who, name, Fmt(c["from"][i]), Fmt(c["to"][i]), inside, len(bad), verdict)
	}
	p.add("")
	if !e.aligned {
		p.add("No SHT-to-log alignment, so no keep could be checked against the video: SHT gains are **not ready**.", "")
	}
	if e.bursts < minBursts {
		p.say("Only %d bursts (< %d): SHT gains are **not ready**, play longer.", e.bursts, minBursts)
		p.add("")
	}
	return vetoed
}

func (p *plan) gains(e *evidence, vetoed map[string]string, unmarked int) {
	p.add("## Gains", "", "| knob | code | SHT start | SHT end | proposed | why |", "|---|---|---|---|---|---|")
	usable := e.aligned && e.bursts >= minBursts && unmarked == 0 && len(e.loop.reviews()) > 0
	for _, kind := range []string{"flywheel", "turret"} {
		if why := e.stale[kind]; why != "" {
			p.notes = append(p.notes, kind+": "+why)
		}
	}
	var differs []string
	row := func(kind, knob string, now float64) {
		col := e.gains.cols[knob]
		if len(col) == 0 {
			return
		}
		first, end := col[0], col[len(col)-1]
		//the SHT's logger keeps 9 decimals under 1, else 6
		rounding := 5.1e-7
		if math.Abs(now) < 1 {
			rounding = 5.1e-10
		}
		if math.Abs(first-now) > rounding {
			differs = append(differs, knob)
		}
		why, to := "SHT kept it", end
		switch veto, bad := vetoed[knob]; {
		case math.IsNaN(now):
			why, to = "the code has no number for it", now
		case math.IsNaN(end):
			why, to = "the SHT wrote no number", now
		case bad:
			why, to = "vetoed: "+veto, now
		case math.Abs(end-now) <= rounding:
			why, to = "same", now
		}
		if old := e.stale[kind]; old != "" && to != now {
			why, to = old, now
		}
		moves := !math.IsNaN(to) && to != now
		p.item(kind, knob, "from", now, "to", to, "ready", usable && moves, "why", why)
		shown := Fmt(to)
		if moves {
			shown = "**" + shown + "**"
		}
		p.say("| %s | %s | %s | %s | %s | %s |", knob, Fmt(now), Fmt(first), Fmt(end), shown, why)
	}
	for _, k := range flywheelKnobs {
		row("flywheel", k.name, e.code.flywheelValue(k))
	}
	for _, k := range turretKnobs {
		//as the robot runs it, which is what the SHT tunes
		row("turret", k, e.code.turretTuned(k)*e.code.scale(k))
	}
	from := "the code"
	if len(differs) > 0 {
		from = "an older session, not the code (" + strings.Join(differs, ", ") + " differed)"
	}
	p.add("", "The SHT session started from "+from+". After `apply` the next SHT starts from the code (`TunedConstants.TUNE_LOOP_SHT`).", "")
}

func (p *plan) turretAim(e *evidence) {
	var errors [2][]float64 // misses, scores
	left, right := 0, 0
	for _, s := range e.shots {
		which := 0
		switch s["outcome"] {
		case "left":
			left++
		case "right":
			right++
		case "score":
			which = 1
		default:
			continue
		}
		if v, ok := s.number("turret_error"); ok {
			errors[which] = append(errors[which], math.Abs(v))
		}
	}
	misses := np.Median(errors[0])
	p.add("## Turret aim", "")
	p.say("%d left, %d right misses. |turret error| at contact: misses %s deg, scores %s deg.", left, right, F("%.1f", misses), F("%.1f", np.Median(errors[1])))
	if left+right >= 3 && misses < 2 {
		side := "left"
		if right > left {
			side = "right"
		}
		p.say("Aim misses with the turret on target, mostly %s: the aim point is off (heading, pods, goal position), not the turret gains. Check the pods below and the pose checkpoints.", side)
	}
	p.add("")
}

func (p *plan) podOffsets(e *evidence) {
	f, x, y := e.pods, e.podX, e.podY
	p.add("## Pinpoint pods", "")
	if f == nil || f.turned < podMinTurnDegrees {
		turned := 0.0
		if f != nil {
			turned = f.turned
		}
		p.say("Not enough turning in place (%.0f deg, need %d): spin in place a few turns each way during the next SHT.", turned, podMinTurnDegrees)
		p.add("")
		return
	}
	nx, ny := x-f.forward, y+f.left
	sure := func(err, se float64) bool {
		return f.segments >= 3 && math.Abs(err) >= podMinChange && math.Abs(err) > 3*se
	}
	moveX, moveY := sure(f.forward, f.forwardSE), sure(f.left, f.leftSE)
	big := math.Abs(f.forward) > podMaxChange || math.Abs(f.left) > podMaxChange
	p.say("%d samples in %d turns in place, %.0f deg turned. While turning, the logged center slides %.2f +- %s in forward and %.2f +- %s in left per radian (residual %.1f in/s).", f.samples, f.segments, f.turned, f.forward, F("%.2f", f.forwardSE), f.left, F("%.2f", f.leftSE), f.residual)
	p.add("")
	if big {
		p.say("**Over %.0f in: not a small offset error.** Check the pod directions and the CAD offsets first (DEV_NOTES), not ready.", podMaxChange)
		p.add("")
	}
	yes := func(move bool) string {
		if move && !big {
			return "yes"
		}
		return "no"
	}
	p.add("| | code | fit | change |", "|---|---|---|---|")
	p.say("| xPodOffset (forward pod, left +) | %s | %.2f | %s |", Fmt(x), nx, yes(moveX))
	p.say("| yPodOffset (strafe pod, forward +) | %s | %.2f | %s |", Fmt(y), ny, yes(moveY))
	p.add("", "A robot that really turns about another point looks the same in the log. The video decides: in a turn in place it must stay put on its tiles. Pods are written only with `apply --pods`, after asking.", "")
	if (moveX || moveY) && !big {
		to := []any{x, y}
		if moveX {
			to[0] = round2(nx)
		}
		if moveY {
			to[1] = round2(ny)
		}
		p.item("pods", "xPodOffset,yPodOffset", "from", []any{x, y}, "to", to, "ready", true, "why", fmt.Sprintf("turns in place: %.2f / %.2f in per rad", f.forward, f.left))
	}
	p.pods = f.json()
}

func round2(v float64) float64 { return value(F("%.2f", v)) }

// where the video shows the robot against where the log had it
func (p *plan) poseChecks(e *evidence) error {
	checks := e.loop.checkpoints()
	if len(checks) == 0 {
		return nil
	}
	for _, c := range []string{"time.t", "pose.x", "pose.y", "pose.heading"} {
		if !e.run.Has(c) {
			return errors.New("the run has no " + c + ": the pose checkpoints can't be compared")
		}
	}
	t, x, y, h := e.run.Col("time.t"), e.run.Col("pose.x"), e.run.Col("pose.y"), e.run.Col("pose.heading")
	p.add("## Pose checks (video vs log)", "", "| video s | video x, y | log x, y | off (in) | heading off | note |", "|---|---|---|---|---|---|")
	for _, c := range checks {
		c, ok := c.(*Obj)
		if !ok {
			return errors.New("loop.json: a checkpoint isn't an object")
		}
		offset, ok, err := reviewOffset(Str(c.Get("review")), e.loop.text("run"))
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		vt, ok1 := Num(c.Get("video_t"))
		vx, ok2 := Num(c.Get("x"))
		vy, ok3 := Num(c.Get("y"))
		if !ok1 || !ok2 || !ok3 {
			return errors.New("loop.json: a checkpoint has no time or place")
		}
		k := 0
		for i := range t {
			if math.Abs(t[i]-(vt-offset)) < math.Abs(t[k]-(vt-offset)) {
				k = i
			}
		}
		heading := ""
		if want, ok := Num(c.Get("heading")); ok {
			off := math.Mod(h[k]-want+180, 360)
			if off < 0 {
				off += 360
			}
			heading = F("%+.0f", off-180)
		}
		p.say("| %.1f | %.0f, %.0f | %s, %s | %s | %s | %s |", vt, vx, vy, F("%.1f", x[k]), F("%.1f", y[k]), F("%.1f", math.Hypot(x[k]-vx, y[k]-vy)), heading, Str(c.Get("note")))
	}
	p.add("")
	return nil
}

func reviewOffset(review, run string) (offset float64, ok bool, err error) {
	r, err := readJSON(reviewPath(review, "review.json"))
	if err != nil {
		return 0, false, err
	}
	list, _ := r.Get("runs").([]any)
	for _, x := range list {
		if o, _ := x.(*Obj); Str(o.Get("name")) == run && o.Get("offset") != nil {
			offset, ok = Num(o.Get("offset"))
			return offset, ok, nil
		}
	}
	return 0, false, nil
}
