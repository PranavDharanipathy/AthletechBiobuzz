package matchreview

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	. "biobuzz/internal/tools/matchreview/pyfmt"
)

const fieldSize = 144.0

type mat3 [9]float64

// homography takes field inches to pixels: cv2.getPerspectiveTransform of the four corners
func homography(m *Obj) (mat3, error) {
	var h mat3
	corners, ok := m.Get("corners").([]any)
	if !ok {
		return h, errText("set the field corners first (field NAME K --corners ...)")
	}
	bad := errText("the field corners are not 4 usable x,y points")
	if len(corners) != 4 {
		return h, bad
	}
	src := [4][2]float64{{0, 0}, {fieldSize, 0}, {fieldSize, fieldSize}, {0, fieldSize}}
	var a [8][9]float64
	for i, c := range corners {
		p, _ := c.([]any)
		if len(p) != 2 {
			return h, bad
		}
		fx, ok1 := Num(p[0])
		fy, ok2 := Num(p[1])
		if !ok1 || !ok2 {
			return h, bad
		}
		X, Y := float64(float32(fx)), float64(float32(fy))
		x, y := src[i][0], src[i][1]
		a[i] = [9]float64{x, y, 1, 0, 0, 0, -x * X, -y * X, X}
		a[i+4] = [9]float64{0, 0, 0, x, y, 1, -x * Y, -y * Y, Y}
	}
	for c := range 8 {
		p := c
		for r := c + 1; r < 8; r++ {
			if math.Abs(a[r][c]) > math.Abs(a[p][c]) {
				p = r
			}
		}
		if !(math.Abs(a[p][c]) > 1e-9) {
			return h, bad
		}
		a[c], a[p] = a[p], a[c]
		for r := c + 1; r < 8; r++ {
			f := a[r][c] / a[c][c]
			for k := c; k < 9; k++ {
				a[r][k] -= float64(f * a[c][k])
			}
		}
	}
	h[8] = 1
	for r := 7; r >= 0; r-- {
		v := a[r][8]
		for k := r + 1; k < 8; k++ {
			v -= float64(a[r][k] * h[k])
		}
		h[r] = v / a[r][r]
	}
	return h, nil
}

func (h mat3) apply(x, y float64) (float64, float64) {
	w := h[6]*x + h[7]*y + h[8]
	return (h[0]*x + h[1]*y + h[2]) / w, (h[3]*x + h[4]*y + h[5]) / w
}

func (h mat3) inverse() (mat3, error) {
	a, b, c, d, e, f, g, i, j := h[0], h[1], h[2], h[3], h[4], h[5], h[6], h[7], h[8]
	det := a*(e*j-f*i) - b*(d*j-f*g) + c*(d*i-e*g)
	if det == 0 || math.IsNaN(det) {
		return h, errText("the field corners are not 4 usable x,y points")
	}
	out := mat3{e*j - f*i, c*i - b*j, b*f - c*e, f*g - d*j, a*j - c*g, c*d - a*f, d*i - e*g, b*g - a*i, a*e - b*d}
	for k := range out {
		out[k] /= det
	}
	return out, nil
}

func cmdField(e env, a Values) error {
	r, err := e.load(a.Str("name"))
	if err != nil {
		return err
	}
	want := errText("4 corners: field (0,0) (144,0) (144,144) (0,144), FieldConstants frame")
	parts := strings.Split(a.Str("corners"), ";")
	if len(parts) != 4 {
		return want
	}
	var pts []any
	for _, c := range parts {
		var p []any
		for _, v := range strings.Split(c, ",") {
			f, ok := Num(v)
			if !ok {
				return want
			}
			p = append(p, f)
		}
		if len(p) != 2 {
			return want
		}
		pts = append(pts, p)
	}
	k := a.Int("k")
	m, err := r.match(k)
	if err != nil {
		return err
	}
	m.Set("corners", pts)
	if err := r.save(); err != nil {
		return err
	}
	fmt.Fprintf(e.out, "field set for match %d; check the grid with track or follow\n", k)
	return nil
}

// pix is int(v), kept small enough to draw with
func pix(v float64) int { return int(math.Max(-1e7, math.Min(1e7, v))) }

func drawGrid(im *Img, h mat3) {
	yellow := colour{0, 255, 255}
	for i := 0.0; i < 145; i += 24 {
		for _, l := range [2][4]float64{{i, 0, i, fieldSize}, {0, i, fieldSize, i}} {
			x0, y0 := h.apply(l[0], l[1])
			x1, y1 := h.apply(l[2], l[3])
			if x0 == x0 && y0 == y0 && x1 == x1 && y1 == y1 {
				im.line(pix(x0), pix(y0), pix(x1), pix(y1), yellow, 1)
			}
		}
	}
}

type poses struct {
	t, x, y, heading []float64
	alliance         string
}

func logPoses(m *Obj, key string, isAuto bool) (poses, error) {
	var p poses
	run, events, err := openRun(m, key)
	if err != nil {
		return p, err
	}
	zero := 0.0
	if isAuto {
		zero = autoZero(events)
	}
	for i, name := range []string{"time.t", "pose.x", "pose.y", "pose.heading"} {
		if !run.Has(name) {
			return p, errText("run " + Str(m.Get(key)) + " has no " + name)
		}
		*[]*[]float64{&p.t, &p.x, &p.y, &p.heading}[i] = run.Col(name)
	}
	if len(p.t) == 0 {
		return p, errText("run " + Str(m.Get(key)) + " has no rows")
	}
	for i := range p.t {
		p.t[i] -= zero
	}
	meta, err := run.Meta()
	if err != nil {
		return p, err
	}
	p.alliance = meta.Get("alliance", "")
	return p, nil
}

func cmdTrack(e env, a Values) error {
	r, err := e.load(a.Str("name"))
	if err != nil {
		return err
	}
	k := a.Int("k")
	m, err := r.match(k)
	if err != nil {
		return err
	}
	h, err := homography(m)
	if err != nil {
		return err
	}
	vk, err := need(m, "video")
	if err != nil {
		return err
	}
	v, err := r.video(int(vk))
	if err != nil {
		return err
	}
	type part struct {
		period string
		v0     float64
		log    poses
	}
	var parts []part
	for _, period := range []string{"auto", "teleop"} {
		if !Truthy(m.Get(period + "_run")) {
			continue
		}
		if period == "teleop" && !m.Has("teleop_start") {
			return errText("match has no teleop_start")
		}
		start, err := need(m, period+"_start")
		if err != nil {
			return err
		}
		log, err := logPoses(m, period+"_run", period == "auto")
		if err != nil {
			return err
		}
		parts = append(parts, part{period, start + opt(m, period+"_lag", 0), log})
	}
	if len(parts) == 0 {
		return errText("set --auto-run / --teleop-run on the match (bb robotlog list)")
	}
	type shot struct {
		period    string
		ts, vt    float64
		x, y, hdg float64
		alliance  string
	}
	var shots []shot
	for _, p := range parts {
		steps, err := arange(0, p.log.t[len(p.log.t)-1], a.Float("every"), 0)
		if err != nil {
			return err
		}
		for _, ts := range steps {
			i, _ := slices.BinarySearch(p.log.t, ts)
			// a row with no pose can't be drawn
			if i >= len(p.log.t) || math.IsNaN(p.log.x[i]) || math.IsNaN(p.log.y[i]) {
				continue
			}
			shots = append(shots, shot{p.period, ts, p.v0 + ts, p.log.x[i], p.log.y[i], p.log.heading[i], p.log.alliance})
		}
	}
	base := r.file(fmt.Sprintf("match%d-track", k))
	var table strings.Builder
	CSVRow(&table, "period", "t_match", "t_video", "x", "y", "px", "py")
	var ims []*Img
	var labels, sheets []string
	flush := func() error {
		if len(ims) == 0 {
			return nil
		}
		path, err := tile(ims, labels, 3, fmt.Sprintf("%s-%02d.png", base, len(sheets)), 480)
		sheets = append(sheets, path)
		ims, labels = nil, nil
		return err
	}
	red := colour{0, 0, 255}
	// a sheet's worth at a time, so a long match doesn't sit in memory
	for start := 0; start < len(shots); start += 12 {
		batch := shots[start:min(start+12, len(shots))]
		times := make([]float64, len(batch))
		for i, s := range batch {
			times[i] = s.vt
		}
		frames, err := v.framesAt(times)
		if err != nil {
			return err
		}
		for i, s := range batch {
			im := frames[i]
			if im == nil {
				continue
			}
			px, py := h.apply(s.x, s.y)
			rad := s.hdg * (math.Pi / 180)
			hx, hy := h.apply(s.x+9*math.Cos(rad), s.y+9*math.Sin(rad))
			drawGrid(im, h)
			im.circle(pix(px), pix(py), 18, red, 3)
			if hx == hx && hy == hy {
				im.line(pix(px), pix(py), pix(hx), pix(hy), red, 3)
			}
			ims = append(ims, im)
			labels = append(labels, fmt.Sprintf("%s %ss (v %s) log (%s,%s) %s", s.period, F("%.0f", s.ts), F("%.1f", s.vt), F("%.0f", s.x), F("%.0f", s.y), s.alliance))
			CSVRow(&table, s.period, F("%.2f", s.ts), F("%.2f", s.vt), F("%.1f", s.x), F("%.1f", s.y), F("%.0f", px), F("%.0f", py))
			if len(ims) == 12 {
				if err := flush(); err != nil {
					return err
				}
			}
		}
	}
	if err := flush(); err != nil {
		return err
	}
	if err := writeFile(base+".csv", table.String()); err != nil {
		return err
	}
	for _, s := range sheets {
		fmt.Fprintln(e.out, s)
	}
	fmt.Fprintln(e.out, "red circle = where our log says we are. On our robot = synced and ours; off = sync, field corners, or odometry drift")
	return nil
}

func cmdFollow(e env, a Values) error {
	r, err := e.load(a.Str("name"))
	if err != nil {
		return err
	}
	k := a.Int("k")
	m, err := r.match(k)
	if err != nil {
		return err
	}
	h, err := homography(m)
	if err != nil {
		return err
	}
	inv, err := h.inverse()
	if err != nil {
		return err
	}
	vk, err := need(m, "video")
	if err != nil {
		return err
	}
	v, err := r.video(int(vk))
	if err != nil {
		return err
	}
	t0, fps, label := a.Float("t"), a.Float("fps"), a.Str("label")
	end := opt(m, "end", t0+30)
	if to, ok := a["to"].(float64); ok {
		end = to
	}
	var all *frames
	scanned := make(chan error, 1)
	go func() {
		var err error
		all, err = v.scan(t0, end)
		scanned <- err
	}()
	first, err := v.frameAt(t0)
	if err := errors.Join(err, <-scanned); err != nil {
		return err
	}
	if first == nil {
		return errText("no frame at " + F("%.1f", t0))
	}
	b, err := box(a.Str("box"))
	if err != nil {
		return err
	}
	if !(fps > 0) || (end-t0)*fps > 1e5 {
		return errText("--fps must be above 0 and the stretch not absurd")
	}
	tr, err := newTracker(first, int(b[0]), int(b[1]), int(b[2]), int(b[3]))
	if err != nil {
		return err
	}
	var times []float64
	for t := t0; t <= end; t += 1.0 / fps {
		times = append(times, t)
	}
	path := r.file(fmt.Sprintf("match%d-follow-%s.csv", k, label))
	var table strings.Builder
	CSVRow(&table, "t_video", "x", "y", "ok")
	var ims []*Img
	var labels []string
	every := max(1, int(5*fps))
	step := func(n int, im *Img) {
		box, ok := tr.update(im)
		if ok {
			x, y := inv.apply(float64(box[0])+float64(box[2])/2, float64(box[1]+box[3]))
			CSVRow(&table, F("%.2f", times[n]), F("%.1f", x), F("%.1f", y), "1")
		} else {
			CSVRow(&table, F("%.2f", times[n]), "", "", "0")
		}
		if len(ims) < 24 && n%every == 0 {
			shown := &Img{im.W, im.H, 3, slices.Clone(im.Pix)}
			state := "LOST"
			if ok {
				shown.rect(box[0], box[1], box[0]+box[2], box[1]+box[3], colour{255, 0, 255}, 3)
				state = "ok"
			}
			ims = append(ims, shown)
			labels = append(labels, fmt.Sprintf("%s %s %s", label, F("%.1f", times[n]), state))
		}
	}
	// frames a stretch at a time: the tracker needs them in order, and whole frames are big
	next, stretch := 0, 8*workers
	for next < len(times) {
		batch := times[next:min(next+stretch, len(times))]
		frames := make([]*Img, len(batch))
		if err := v.grab(all, batch, "null", func(n int, im *Img) error { frames[n] = im; return nil }); err != nil {
			return err
		}
		done := false
		for i, im := range frames {
			if im == nil {
				done = true
				break
			}
			step(next+i, im)
		}
		if done {
			break
		}
		next += len(batch)
	}
	if err := writeFile(path, table.String()); err != nil {
		return err
	}
	fmt.Fprintln(e.out, path)
	if len(ims) > 0 {
		sheet, err := tile(ims, labels, 4, strings.ReplaceAll(path, ".csv", ".png"), 480)
		if err != nil {
			return err
		}
		fmt.Fprintln(e.out, sheet)
	}
	fmt.Fprintln(e.out, "box bottom-center -> field inches; a tall robot leans away from the camera, so trust it to ~half a robot")
	return nil
}
