package shotvideo

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"biobuzz/internal/robotlog"
)

func cmdNew(a *args) error {
	name := a.str("name")
	if err := os.MkdirAll(folder(name), 0o777); err != nil {
		return err
	}
	vid, err := probe(a.str("video"))
	if err != nil {
		return err
	}
	if a.bools["no-autorotate"] {
		vid.set("autorotate", false)
		if abs(int(vid.num("rotation")))%180 == 90 {
			w, h := vid.get("width"), vid.get("height")
			vid.set("width", h)
			vid.set("height", w)
		}
	}
	var runs []any
	for _, spec := range a.list {
		path, err := robotlog.Find(spec)
		if err != nil {
			return die("%v", err)
		}
		run, err := openRun(path)
		if err != nil {
			return err
		}
		meta, err := run.Meta()
		if err != nil {
			return err
		}
		full, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		runs = append(runs, newObj("name", filepath.Base(filepath.Clean(path)), "folder", full, "opmode", meta.Get("opmode", "?"), "started", meta.Get("started", "?"), "offset", nil))
	}
	table, err := currentTable()
	if err != nil {
		return err
	}
	review := newObj("name", name, "made", time.Now().Format("2006-01-02T15:04:05"), "video", vid, "runs", runs, "table", table.obj())
	if err := save(name, review); err != nil {
		return err
	}
	rows, err := refreshShots(name, review)
	if err != nil {
		return err
	}
	println(dumps(vid))
	for _, r := range runEntries(review) {
		printf("run %s (%s), robot clock says it started %s\n", r.str("name"), r.str("opmode"), r.str("started"))
	}
	if vid.truth("variable_frame_rate") {
		println("variable frame rate: every time here comes from the frame timestamps, never frame number / fps")
	}
	printf("%d balls in the logs -> %s\n", len(rows), shotsPath(name))
	return nil
}

func cmdBalls(a *args) error {
	review, err := load(a.str("name"))
	if err != nil {
		return err
	}
	rows, err := refreshShots(a.str("name"), review)
	if err != nil {
		return err
	}
	for _, r := range rows {
		videoT := r["video_t"]
		if videoT == "" {
			videoT = "-"
		}
		printf("%s  log %8s  video %8s  burst %3s #%s  dist %6s  target %5s  speed %5s (raw %5s)  dip %4s  turret err %5s  robot %4s in/s  %s %s\n",
			r["ball"], r["log_t"], videoT, r["burst"], r["in_burst"], r["distance"], r["target"], r["speed_at_contact"], r["raw_at_contact"],
			r["dip"], r["turret_error"], r["robot_speed"], r["outcome"], r["note"])
	}
	for k, run := range runEntries(review) {
		offset := "not synced"
		if o, ok := offsetOf(run); ok {
			offset = fp(o, 3) + " s (" + run.str("how") + ")"
		}
		printf("run R%d %s offset %s\n", k+1, run.str("name"), offset)
	}
	return nil
}

func soundOf(review *obj) (*soundInfo, error) { return videoOf(review).audioOnsets() }

func cmdAudio(a *args) error {
	name := a.str("name")
	review, err := load(name)
	if err != nil {
		return err
	}
	s, err := soundOf(review)
	if err != nil {
		return err
	}
	path := inFolder(name, "audio.tsv")
	var b strings.Builder
	b.WriteString("video_t\tstrength\n")
	for _, p := range s.peaks {
		b.WriteString(ff(p.t, 3) + "\t" + ff(p.z, 1) + "\n")
	}
	if err := writeText(path, b.String()); err != nil {
		return err
	}
	printf("%d onsets -> %s\n", len(s.peaks), path)
	pic, err := audioPicture(name, review, s)
	if err != nil {
		return err
	}
	println("picture ->", pic)
	return nil
}

func audioPicture(name string, review *obj, s *soundInfo) (string, error) {
	z := make([]float64, len(s.z))
	for i, v := range s.z {
		z[i] = min(v, 40)
	}
	return timeline(name, review, s.times, z, "sound onset strength (z)", "audio")
}

var (
	black = rgb{0, 0, 0}
	red   = rgb{220, 0, 0}
	blue  = rgb{0, 0, 230}
)

// signal over the whole video (rows of 30 s) with the log's balls drawn on as red ticks once synced
func timeline(name string, review *obj, times, values []float64, title, tag string) (string, error) {
	const span, w, h = 30.0, 1800, 130
	total := videoOf(review).duration
	if len(times) > 0 {
		total = times[len(times)-1]
	}
	rows := int(math.Ceil(total / span))
	if rows == 0 {
		rows = 1
	}
	if rows < 0 || rows > 2000 {
		return "", die("the video is too long for one picture (%.0f s)", total)
	}
	im := newCanvas(w, rows*h+30, 255, 255, 255)
	im.text(6, 6, title+"   (red = balls in the log at the synced offset, blue = sync events)", black, 14)
	top := 1.0
	if len(values) > 0 {
		top = math.Inf(-1)
		for _, v := range values {
			if !math.IsNaN(v) {
				top = max(top, v)
			}
		}
	}
	shots, err := readShots(name)
	if err != nil {
		return "", err
	}
	var balls, events []float64
	for _, r := range shots {
		if r["video_t"] != "" {
			t, err := num(r, "video_t")
			if err != nil {
				return "", err
			}
			balls = append(balls, t)
		}
	}
	for _, e := range review.list("sync_events") {
		if t, ok := number(e); ok {
			events = append(events, t)
		}
	}
	at := func(t float64) float64 { return 60 + t*float64(w-70)/span }
	for r := 0; r < rows; r++ {
		y0 := 30 + r*h
		t0 := float64(r) * span
		im.text(4, y0+2, ff(t0, 0)+" s", rgb{80, 80, 80}, 14)
		for s := 0; s <= 30; s++ {
			x := at(float64(s))
			im.line1(int(x), y0+h-18, int(x), y0+h-12, rgb{150, 150, 150})
			if s%5 == 0 {
				im.text(int(x-6), y0+h-12, strconv.Itoa(int(t0+float64(s))), rgb{120, 120, 120}, 11)
			}
		}
		var pts [][2]float64
		for i := searchLeft(times, t0); i < len(times) && times[i] < t0+span; i++ {
			y := float64(y0+h-20) - (values[i]/top)*float64(h-30)
			if !finite(y) {
				continue
			}
			pts = append(pts, [2]float64{at(times[i] - t0), y})
		}
		im.polyline(pts, black)
		for _, b := range balls {
			if t0 <= b && b < t0+span {
				im.vline(at(b-t0), float64(y0+4), float64(y0+h-20), 2, red)
			}
		}
		for _, e := range events {
			if t0 <= e && e < t0+span {
				im.vline(at(e-t0), float64(y0+4), float64(y0+20), 3, blue)
			}
		}
	}
	path := inFolder(name, tag+".png")
	return path, im.save(path)
}

func cmdMotion(a *args) error {
	name, roi, fps := a.str("name"), a.str("roi"), a.float("fps", 30)
	review, err := load(name)
	if err != nil {
		return err
	}
	v := videoOf(review)
	roiParts, err := v.roiFilter(roi, 96)
	if err != nil {
		return err
	}
	filters := append(append([]string{"fps=" + fg(fps, 6)}, roiParts...), "format=gray")
	var probed []frame
	var probeErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		probed, probeErr = v.grab(1.0, 1.2, 5, roi, 96, 0)
	}()
	cmd := append([]string{"-v", "error"}, v.norotate()...)
	x, err := v.pipe(append(cmd, "-i", v.path, "-vf", strings.Join(filters, ","), "-an", "-f", "rawvideo", "-")...)
	<-done
	if err != nil {
		return err
	}
	if probeErr != nil {
		return probeErr
	}
	if len(probed) == 0 {
		return die("could not read the box")
	}
	n := probed[0].im.w * probed[0].im.h
	frames := len(x) / n
	if frames == 0 {
		return die("no frames decoded")
	}
	act := make([]float64, frames)
	times := make([]float64, frames)
	for i := range times {
		times[i] = float64(i) / fps
		if i == 0 {
			continue
		}
		sum := 0
		for j := 0; j < n; j++ {
			sum += abs(int(x[i*n+j]) - int(x[(i-1)*n+j]))
		}
		act[i] = float64(float32(sum) / float32(n))
	}
	path := inFolder(name, "motion.tsv")
	var b strings.Builder
	b.WriteString("video_t\tchange\n")
	for i, t := range times {
		b.WriteString(ff(t, 3) + "\t" + ff(act[i], 2) + "\n")
	}
	if err := writeText(path, b.String()); err != nil {
		return err
	}
	review.set("motion_roi", roi)
	if err := save(name, review); err != nil {
		return err
	}
	pic, err := timeline(name, review, times, act, "picture change in "+roi, "motion")
	if err != nil {
		return err
	}
	printf("motion in %s -> %s, picture -> %s\n", roi, path, pic)
	return nil
}

type labeled struct {
	text string
	im   *canvas
}

func label(im *canvas, text string, size int) {
	w, h := textBox(text, size)
	im.rect(0, 0, w+8, h+6, black)
	im.text(4, 2, text, rgb{255, 255, 0}, size)
}

func tile(frames []labeled, cols int, path string) error {
	if len(frames) == 0 {
		return die("no frames there")
	}
	if cols < 1 {
		return die("--cols must be at least 1")
	}
	w, h := frames[0].im.w, frames[0].im.h
	rows := (len(frames) + cols - 1) / cols
	if int64(cols)*int64(w)*int64(rows)*int64(h) > 200e6 {
		return die("that sheet would be %d x %d pixels: a shorter range, lower --fps or --width", cols*w, rows*h)
	}
	sheet := newCanvas(cols*w, rows*h, 40, 40, 40)
	parallel(len(frames), func(lo, hi int) {
		for k := lo; k < hi; k++ {
			im := frames[k].im
			label(im, frames[k].text, max(12, w/22))
			sheet.paste(im, (k%cols)*w, (k/cols)*h)
		}
	})
	return sheet.save(path)
}

func roiSuffix(a *args) string {
	if a.str("roi") != "" {
		return "_roi"
	}
	return ""
}

// '%07.2f'
func zeroPad(x float64, width, prec int) string {
	s := ff(x, prec)
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	for len(sign)+len(s) < width {
		s = "0" + s
	}
	return sign + s
}

func cmdSheet(a *args) error {
	name := a.str("name")
	review, err := load(name)
	if err != nil {
		return err
	}
	start, end := a.float("from", 0), a.float("to", 0)
	frames, err := videoOf(review).grab(start, end, a.float("fps", 4), a.str("roi"), a.int("width", 480), 0)
	if err != nil {
		return err
	}
	shots, err := readShots(name)
	if err != nil {
		return err
	}
	var out []labeled
	for _, f := range frames {
		text := "v " + ff(f.t, 2)
		for _, r := range shots {
			if r["video_t"] == "" {
				continue
			}
			t, err := num(r, "video_t")
			if err != nil {
				return err
			}
			if d := f.t - t; -0.1 <= d && d <= 1.5 {
				text += "  " + r["ball"] + "+" + ff(d, 2)
				break
			}
		}
		out = append(out, labeled{text, f.im})
	}
	path := inFolder(name, "frames", "sheet_"+zeroPad(start, 7, 2)+"_"+zeroPad(end, 7, 2)+roiSuffix(a)+".png")
	if err := tile(out, a.int("cols", 4), path); err != nil {
		return err
	}
	printf("%s (%d frames)\n", path, len(out))
	return nil
}

func cmdFrame(a *args) error {
	name, at := a.str("name"), a.float("t", 0)
	review, err := load(name)
	if err != nil {
		return err
	}
	v, roi, width := videoOf(review), a.str("roi"), a.int("width", 0)
	// the first picture is nearly always the one: a whole 0.2 s of 4K is slow
	frames, err := v.grab(at, at+0.2, 0, roi, width, 1)
	if err != nil || len(frames) == 0 {
		frames, err = v.grab(at, at+0.2, 0, roi, width, 0)
	}
	if err != nil {
		return err
	}
	if len(frames) == 0 {
		return die("no frame at %s", ff(at, 3))
	}
	f := frames[0]
	label(f.im, "v "+ff(f.t, 3), max(14, f.im.w/40))
	path := inFolder(name, "frames", "frame_"+zeroPad(f.t, 8, 3)+roiSuffix(a)+".png")
	if err := f.im.save(path); err != nil {
		return err
	}
	println(path)
	return nil
}

func findShot(rows []row, ball string) row {
	for _, r := range rows {
		if r["ball"] == ball {
			return r
		}
	}
	return nil
}

func cmdShot(a *args) error {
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
	if r == nil || r["video_t"] == "" {
		return die("no synced ball %s (sync first)", id)
	}
	t, err := num(r, "video_t")
	if err != nil {
		return err
	}
	frames, err := videoOf(review).grab(t-a.float("before", 0.25), t+a.float("after", 1.6), 0, a.str("roi"), a.int("width", 360), 0)
	if err != nil {
		return err
	}
	step := a.int("step", 1)
	if step == 0 {
		return die("--step cannot be 0")
	}
	var out []labeled
	first := 0
	if step < 0 {
		first = len(frames) - 1
	}
	for i := first; i >= 0 && i < len(frames); i += step {
		f := frames[i]
		out = append(out, labeled{"v " + ff(f.t, 3) + "  " + fp(1000*(f.t-t), 0) + " ms", f.im})
	}
	path := inFolder(name, "frames", "shot_"+id+roiSuffix(a)+".png")
	if err := tile(out, a.int("cols", 6), path); err != nil {
		return err
	}
	printf("%s (%d frames)\n", path, len(out))
	printf("%s: distance %s in, speed at contact %s (target %s), turret error %s deg, robot %s in/s, ball %s of burst %s\n",
		id, r["distance"], r["speed_at_contact"], r["target"], r["turret_error"], r["robot_speed"], r["in_burst"], r["burst"])
	return nil
}

func cmdMark(a *args) error {
	outcome := a.str("outcome")
	known := false
	for _, o := range outcomes {
		known = known || o == outcome
	}
	if !known {
		return die("outcome must be one of %s", strings.Join(outcomes, ", "))
	}
	name, id := a.str("name"), a.str("ball")
	rows, err := readShots(name)
	if err != nil {
		return err
	}
	ids := strings.Split(id, ",")
	hit := false
	for _, r := range rows {
		for _, want := range ids {
			if r["ball"] == want {
				r["outcome"] = outcome
				r["conf"] = fg(a.float("conf", 1), 6)
				if note := a.str("note"); note != "" {
					r["note"] = note
				}
				hit = true
				break
			}
		}
	}
	if !hit {
		return die("no ball %s", id)
	}
	if err := writeShots(name, rows); err != nil {
		return err
	}
	println("marked", id, outcome)
	return nil
}

func cmdReport(a *args) error {
	name := a.str("name")
	review, err := load(name)
	if err != nil {
		return err
	}
	rows, err := readShots(name)
	if err != nil {
		return err
	}
	v := review.obj("video")
	rateKind := "constant frame rate"
	if v.truth("variable_frame_rate") {
		rateKind = "variable frame rate"
	}
	fpsText := "None"
	if f, ok := number(v.get("fps_median")); ok {
		fpsText = repr(f)
	}
	base := v.str("path")
	base = base[strings.LastIndexAny(base, `/\`)+1:]
	lines := []string{"# Video review " + name, "", "Video: `" + base + "` (" + ff(v.num("duration"), 0) + " s, " + fpsText + " fps median, " + rateKind + ")", ""}
	for k, r := range runEntries(review) {
		offset := "not synced"
		if o, ok := offsetOf(r); ok {
			offset = fp(o, 3) + " s, " + r.str("how")
		}
		lines = append(lines, "- R"+strconv.Itoa(k+1)+" `"+r.str("name")+"` ("+r.str("opmode")+"): offset "+offset)
	}
	lines = append(lines, "", "| ball | video s | dist in | target | speed at contact | turret err | robot in/s | outcome | note |", "|---|---|---|---|---|---|---|---|---|")
	for _, r := range rows {
		lines = append(lines, "| "+strings.Join([]string{r["ball"], r["video_t"], r["distance"], r["target"], r["speed_at_contact"], r["turret_error"], r["robot_speed"], r["outcome"], r["note"]}, " | ")+" |")
	}
	path := inFolder(name, "REPORT.md")
	if err := writeText(path, strings.Join(lines, "\n")+"\n"); err != nil {
		return err
	}
	println(path)
	return nil
}
