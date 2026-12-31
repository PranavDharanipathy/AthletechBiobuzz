package tuneloop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/proc"
	"biobuzz/internal/robotlog"
	. "biobuzz/internal/tools/matchreview/pyfmt"
)

const (
	shtFormat = "5"
	shtRemote = logdirs.RobotData + "/ShooterHyperTuning"
)

func loops() string { return filepath.Join(logdirs.Root(), "tuning-data", "tune-loop") }

func loopPath(name, file string) string { return filepath.Join(loops(), name, file) }

func reviewPath(name, file string) string {
	return filepath.Join(logdirs.Root(), "tuning-data", "video-reviews", name, file)
}

func shtPath(session, file string) string { return filepath.Join(logdirs.SHT(), session, file) }

func readJSON(path string) (*Obj, error) {
	text, err := logdirs.ReadText(path)
	if err != nil {
		return nil, err
	}
	v, err := Loads(text)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	o, ok := v.(*Obj)
	if !ok {
		return nil, fmt.Errorf("%s: not an object", path)
	}
	return o, nil
}

type loop struct{ *Obj }

func loadLoop(name string) (loop, error) {
	path := loopPath(name, "loop.json")
	if !logdirs.IsFile(path) {
		return loop{}, fmt.Errorf("no tune loop %s: run start first", ReprString(name))
	}
	o, err := readJSON(path)
	if err != nil {
		return loop{}, err
	}
	l := loop{o}
	if l.text("name") == "" || l.text("sht") == "" || l.text("run") == "" {
		return l, fmt.Errorf("%s: name, sht or run is missing", path)
	}
	return l, nil
}

func (l loop) save() error {
	path := loopPath(l.text("name"), "loop.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		return err
	}
	return WriteText(path, Dumps(l.Obj, 1, false))
}

func (l loop) text(key string) string { s, _ := l.Get(key).(string); return s }

func (l loop) reviews() []string {
	list, _ := l.Get("reviews").([]any)
	var out []string
	for _, r := range list {
		out = append(out, Str(r))
	}
	return out
}

func (l loop) checkpoints() []any { c, _ := l.Get("checkpoints").([]any); return c }

func (l loop) shots() ([]shot, error) {
	var out []shot
	for _, r := range l.reviews() {
		s, err := reviewShots(r)
		if err != nil {
			return nil, fmt.Errorf("review %s: %w", r, err)
		}
		out = append(out, s...)
	}
	return out, nil
}

var stampAt = regexp.MustCompile(`^\d{8}-\d{6}`)

func stamp(name string) (time.Time, bool) {
	t, err := time.Parse("20060102-150405", stampAt.FindString(filepath.Base(name)))
	return t, err == nil
}

func adb(timeout time.Duration, args ...string) (stdout, stderr string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, logdirs.ADB(), args...)
	proc.Hide(c)
	//a fresh adb server keeps our pipes open
	c.WaitDelay = 300 * time.Millisecond
	var out, bad bytes.Buffer
	c.Stdout, c.Stderr = &out, &bad
	err = c.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return logdirs.Universal(out.String()), strings.TrimSpace(logdirs.Universal(bad.String())), err
}

func pullSHT() error {
	list, bad, err := adb(20*time.Second, "shell", "ls", shtRemote)
	if err != nil {
		fmt.Printf("adb: no SHT sessions pulled (%s)\n", or(bad, err.Error()))
		return nil
	}
	if err := os.MkdirAll(logdirs.SHT(), 0o777); err != nil {
		return err
	}
	for _, name := range strings.Fields(list) {
		if have := logdirs.Size(shtPath(name, "loop.csv")); have >= 0 && logdirs.IsFile(shtPath(name, "findings.md")) {
			size, _, _ := adb(20*time.Second, "shell", "stat", "-c", "%s", shtRemote+"/"+name+"/loop.csv")
			if strings.TrimSpace(size) == strconv.FormatInt(have, 10) {
				continue
			}
		}
		if _, bad, err := adb(10*time.Minute, "pull", shtRemote+"/"+name, logdirs.SHT()); err != nil {
			fmt.Printf("couldn't pull SHT %s (%s)\n", name, or(bad, err.Error()))
			continue
		}
		fmt.Println("pulled SHT", name)
	}
	return nil
}

func shtSessions() []string {
	var out []string
	for _, d := range robotlog.Names(logdirs.SHT()) {
		if logdirs.Exists(shtPath(d, "loop.csv")) && logdirs.Exists(shtPath(d, "gains.csv")) {
			out = append(out, d)
		}
	}
	return out
}

// the robot-log run of an SHT session: made within 20 s of it
func pickRun(session string) string {
	t, ok := stamp(session)
	//what the hub's clock said, when the folder had to be named after the runs before it
	if clock, err := logdirs.ReadText(shtPath(session, "clock.txt")); err == nil {
		if c, fine := stamp(strings.TrimSpace(clock)); fine {
			t, ok = c, true
		}
	}
	best, run := 0.0, ""
	for _, r := range robotlog.Names(logdirs.Runs()) {
		s, dated := stamp(r)
		if d := math.Abs(s.Sub(t).Seconds()); ok && dated && d <= 20 && (run == "" || d < best) {
			best, run = d, r
		}
	}
	return run
}

// the temporal log already running when the run began
func pickTemporal(run string) string {
	t, ok := stamp(run)
	best, session := 0.0, ""
	for _, d := range robotlog.Names(logdirs.Temporal()) {
		s, dated := stamp(d)
		if !ok || !dated || !logdirs.Exists(filepath.Join(logdirs.Temporal(), d, "events.bin")) {
			continue
		}
		if lead := t.Sub(s).Seconds(); lead >= -5 && lead <= 900 && (session == "" || lead < best) {
			best, session = lead, d
		}
	}
	return session
}

// one video -> a synced shot-video review with its balls listed and an overview sheet
func review(out *bytes.Buffer, name, video, run, temporal string) error {
	step := func(must bool, args ...string) error {
		line := toolLine(args...)
		var err error
		if out == nil {
			fmt.Print(line)
			err = tool(os.Stdout, args...)
		} else {
			out.WriteString(line)
			err = tool(out, args...)
		}
		var exit *exec.ExitError
		if err != nil && (must || !errors.As(err, &exit)) {
			return err
		}
		return nil
	}
	if !logdirs.IsFile(reviewPath(name, "review.json")) {
		if err := step(true, "shot-video", "new", name, video, run); err != nil {
			return errors.New("shot_video new failed for " + video)
		}
	}
	steps := [][]string{{"shot-video", "audio", name}, {"shot-video", "sync", name, "--run", run, "--audio"}}
	if temporal != "" {
		steps = append(steps, []string{"shot-video", "link", name, "--run", run, temporal})
	}
	steps = append(steps, []string{"shot-video", "balls", name})
	for _, s := range steps {
		if err := step(false, s...); err != nil {
			return err
		}
	}
	r, err := readJSON(reviewPath(name, "review.json"))
	if err != nil {
		return err
	}
	v, _ := r.Get("video").(*Obj)
	duration, ok := Num(v.Get("duration"))
	if !ok {
		return fmt.Errorf("review %s has no video duration", name)
	}
	return step(false, "shot-video", "sheet", name, "--from", "0", "--to", F("%.1f", duration), "--fps", F("%.3f", min(0.5, 36/max(duration, 1))), "--cols", "6")
}

// the tools run in the repo's root, the video was named from wherever this was started
func fromHere(video string) string {
	if filepath.IsAbs(video) {
		return video
	}
	if full, err := filepath.Abs(video); err == nil && logdirs.IsFile(full) && !logdirs.IsFile(filepath.Join(logdirs.Root(), video)) {
		return full
	}
	return video
}

func start(a Values) error {
	name, videos := a.Str("name"), a.Strs("videos")
	if !a.Bool("no_pull") {
		for _, args := range [][]string{{"robotlog", "pull"}, {"temporal", "pull"}} {
			fmt.Print(toolLine(args...))
			//no robot is fine, it said so
			tool(os.Stdout, args...)
		}
		if err := pullSHT(); err != nil {
			return err
		}
	}
	sessions, session := shtSessions(), a.Str("sht")
	if session == "" && len(sessions) > 0 {
		session = sessions[len(sessions)-1]
	}
	if session == "" {
		return fmt.Errorf("no SHT session in %s: pull it (robot on adb) or give --sht", logdirs.SHT())
	}
	if !slices.Contains(sessions, session) {
		hit := ""
		for _, s := range sessions {
			if strings.Contains(s, session) {
				hit = s
			}
		}
		if hit == "" {
			return fmt.Errorf("no SHT session like %s", ReprString(session))
		}
		session = hit
	}
	format, _ := logdirs.ReadText(shtPath(session, "format.txt"))
	if format = strings.TrimSpace(format); format != shtFormat {
		fmt.Printf("warning: SHT %s is format %s, not %s: its gains may be an older layout\n", session, ReprString(format), shtFormat)
	}
	run := a.Str("run")
	if run == "" {
		run = pickRun(session)
	}
	if run == "" {
		return fmt.Errorf("no robot-log run within 20 s of SHT %s: give --run", session)
	}
	folder, err := robotlog.Find(run)
	if err != nil {
		return err
	}
	run = filepath.Base(folder)
	temporal := or(a.Str("temporal"), pickTemporal(run))
	fmt.Printf("SHT session %s, robot-log run %s, temporal log %s\n", session, run, or(temporal, "none"))

	names := []string{name}
	if len(videos) == 1 {
		if err := review(nil, name, fromHere(videos[0]), run, temporal); err != nil {
			return err
		}
	} else {
		//ffmpeg uses every core already, so two at a time
		names = make([]string, len(videos))
		outs, errs := make([]bytes.Buffer, len(videos)), make([]error, len(videos))
		slots := make(chan struct{}, 2)
		done := make([]chan struct{}, len(videos))
		for k := range videos {
			names[k], done[k] = name+"-"+string(rune('a'+k)), make(chan struct{})
		}
		go func() {
			for k, video := range videos {
				slots <- struct{}{}
				go func() {
					defer close(done[k])
					defer func() { <-slots }()
					errs[k] = review(&outs[k], names[k], fromHere(video), run, temporal)
				}()
			}
		}()
		for k := range videos {
			<-done[k]
			os.Stdout.Write(outs[k].Bytes())
		}
		if err := errors.Join(errs...); err != nil {
			return err
		}
	}

	list := func(s []string) []any {
		out := []any{}
		for _, x := range s {
			out = append(out, x)
		}
		return out
	}
	var temporalOrNone any
	if temporal != "" {
		temporalOrNone = temporal
	}
	l := loop{NewObj("name", name, "made", time.Now().Format("2006-01-02T15:04:05"), "sht", session, "run", run, "temporal", temporalOrNone,
		"reviews", list(names), "videos", list(videos), "checkpoints", []any{}, "status", "marking")}
	if err := l.save(); err != nil {
		return err
	}
	fmt.Printf(`
Tune loop %s started. Next (docs/TUNE_LOOP.md):
  1. check each sync: the `+"`shot`"+` strip of a few balls must show the ball leaving 0..+100 ms after its time
  2. mark every ball: bb shot-video shot / mark (spoiled bursts: say jam / hit / rattled in the note)
  3. a few pose checks: bb tune-loop checkpoint %[1]s VIDEO_S X Y
  4. bb tune-loop analyze %[1]s, then apply
`, name)
	return nil
}

func checkpoint(a Values) error {
	l, err := loadLoop(a.Str("name"))
	if err != nil {
		return err
	}
	review := a.Str("review")
	if review == "" {
		if r := l.reviews(); len(r) > 0 {
			review = r[0]
		} else {
			return errors.New("this loop has no review: give --review")
		}
	}
	list := append(l.checkpoints(), NewObj("video_t", a["t"], "x", a["x"], "y", a["y"], "heading", a["heading"], "review", review, "conf", a["conf"], "note", a.Str("note")))
	l.Set("checkpoints", list)
	if err := l.save(); err != nil {
		return err
	}
	fmt.Printf("checkpoint %d saved\n", len(list))
	return nil
}

func status(name string) error {
	names := []string{name}
	if name == "" {
		names = nil
		for _, d := range robotlog.Names(loops()) {
			if logdirs.IsFile(loopPath(d, "loop.json")) {
				names = append(names, d)
			}
		}
	}
	for _, n := range names {
		l, err := loadLoop(n)
		if err != nil {
			return err
		}
		shots, err := l.shots()
		if err != nil {
			return err
		}
		marked := 0
		for _, s := range shots {
			if s["outcome"] != "" {
				marked++
			}
		}
		fmt.Printf("%s: %s, SHT %s, run %s, %d/%d balls marked, %d checkpoints\n", n, Str(l.Get("status")), l.text("sht"), l.text("run"), marked, len(shots), len(l.checkpoints()))
	}
	return nil
}
