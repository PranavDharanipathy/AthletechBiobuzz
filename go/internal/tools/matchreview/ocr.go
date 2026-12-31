package matchreview

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	. "biobuzz/internal/tools/matchreview/pyfmt"
)

// pieces cuts a crop into normalised digit pictures, left to right
func pieces(im *Img) ([][]float32, error) {
	if im.W == 0 || im.H == 0 {
		return nil, errText("an overlay box is outside the frame")
	}
	g := gray(im)
	g = resizeCubic(g, g.W*3, g.H*3)
	th := otsu(g)
	b := newImg(g.W, g.H, 1)
	sum := 0
	for i, v := range g.Pix {
		if int(v) > th {
			b.Pix[i] = 255
			sum += 255
		}
	}
	if float64(sum)/float64(len(b.Pix)) > 127 {
		for i, v := range b.Pix {
			b.Pix[i] = 255 - v
		}
	}
	h := float64(b.H)
	var comps []blob
	for _, c := range components(b) {
		if 0.4*h <= float64(c.h) && float64(c.h) <= 0.98*h && float64(c.w) <= 1.2*float64(c.h) {
			comps = append(comps, c)
		}
	}
	slices.SortStableFunc(comps, func(a, c blob) int { return a.x - c.x })
	var out [][]float32
	for _, c := range comps {
		small := resizeArea(b.sub(c.x, c.y, c.w, c.h), glyphW, glyphH)
		p := make([]float32, len(small.Pix))
		for i, v := range small.Pix {
			p[i] = float32(v)
		}
		mean := sum32(p) / float32(len(p))
		sq := make([]float32, len(p))
		for i, v := range p {
			p[i] = v - mean
			sq[i] = p[i] * p[i]
		}
		div := float32(math.Sqrt(float64(sum32(sq)/float32(len(p))))) + float32(1e-6)
		for i := range p {
			p[i] /= div
		}
		out = append(out, p)
	}
	return out, nil
}

func readBox(im *Img, tmpl []template) (string, float64, error) {
	ps, err := pieces(im)
	if err != nil {
		return "", 0, err
	}
	text, conf := "", 1.0
	product := make([]float32, glyphW*glyphH)
	for _, p := range ps {
		best, score := "?", -1.0
		for _, t := range tmpl {
			top := float32(math.Inf(-1))
			for _, g := range t.stack {
				for i := range product {
					product[i] = g[i] * p[i]
				}
				top = max(top, sum32(product)/float32(len(product)))
			}
			if float64(top) > score {
				best, score = t.ch, float64(top)
			}
		}
		text += best
		conf = math.Min(conf, score)
	}
	if text == "" {
		conf = 0
	}
	return text, conf, nil
}

func boxPixels(b []float64, w, h int) (x, y, bw, bh int) {
	return int(b[0] * float64(w)), int(b[1] * float64(h)), max(1, int(b[2]*float64(w))), max(1, int(b[3]*float64(h)))
}

func crop(im *Img, b []float64) *Img {
	x, y, w, h := boxPixels(b, im.W, im.H)
	return im.sub(x, y, w, h)
}

func (r *review) overlay() (*Obj, error) {
	o, ok := r.o.Get("overlay").(*Obj)
	if !ok || len(o.Keys) == 0 {
		return nil, errText("set the overlay boxes first (overlay NAME --timer ... --red ... --blue ...)")
	}
	return o, nil
}

func overlayBox(o *Obj, key string) ([]float64, error) {
	a, _ := o.Get(key).([]any)
	if len(a) != 4 {
		return nil, errText("review.json has no overlay box " + ReprString(key))
	}
	out := make([]float64, 4)
	for i, v := range a {
		f, ok := Num(v)
		if !ok || math.IsNaN(f) || math.Abs(f) > 1e3 {
			return nil, errText("overlay box " + key + " is not four fractions")
		}
		out[i] = f
	}
	return out, nil
}

func cmdOverlay(e env, a Values) error {
	r, err := e.load(a.Str("name"))
	if err != nil {
		return err
	}
	o := NewObj()
	for _, k := range []string{"timer", "red", "blue"} {
		b, err := box(a.Str(k))
		if err != nil {
			return err
		}
		o.Set(k, []any{b[0], b[1], b[2], b[3]})
	}
	r.o.Set("overlay", o)
	if err := r.save(); err != nil {
		return err
	}
	fmt.Fprintf(e.out, "overlay boxes saved; next: glyphs %s T, then teach\n", a.Str("name"))
	return nil
}

func (r *review) still(k int, t float64) (*Img, error) {
	v, err := r.video(k)
	if err != nil {
		return nil, err
	}
	im, err := v.frameAt(t)
	if err == nil && im == nil {
		err = errText(F("no frame at %.1f", t))
	}
	return im, err
}

func cmdGlyphs(e env, a Values) error {
	r, err := e.load(a.Str("name"))
	if err != nil {
		return err
	}
	t := a.Float("t")
	im, err := r.still(a.Int("video"), t)
	if err != nil {
		return err
	}
	o, err := r.overlay()
	if err != nil {
		return err
	}
	var crops []*Img
	var labels []string
	for _, key := range o.Keys {
		b, err := overlayBox(o, key)
		if err != nil {
			return err
		}
		c := crop(im, b)
		ps, err := pieces(c)
		if err != nil {
			return err
		}
		crops = append(crops, c)
		labels = append(labels, fmt.Sprintf("%s: %d pieces", key, len(ps)))
	}
	path, err := tile(crops, labels, 1, r.file("glyphs-"+F("%.0f", t)+".png"), 360)
	if err != nil {
		return err
	}
	fmt.Fprintln(e.out, path)
	fmt.Fprintln(e.out, strings.Join(labels, "\n"))
	return nil
}

func cmdTeach(e env, a Values) error {
	r, err := e.load(a.Str("name"))
	if err != nil {
		return err
	}
	t := a.Float("t")
	im, err := r.still(a.Int("video"), t)
	if err != nil {
		return err
	}
	o, err := r.overlay()
	if err != nil {
		return err
	}
	path := r.file("glyphs.npz")
	tmpl, err := loadTemplates(path)
	if err != nil {
		return err
	}
	for _, item := range a.Strs("labels") {
		key, value, ok := strings.Cut(item, "=")
		if !ok || strings.Contains(value, "=") {
			return errText("labels are box=digits, got " + item)
		}
		b, err := overlayBox(o, key)
		if err != nil {
			return err
		}
		ps, err := pieces(crop(im, b))
		if err != nil {
			return err
		}
		chars := []rune(value)
		if len(ps) != len(chars) {
			return errText(fmt.Sprintf("%s has %d pieces, label %s has %d: adjust the box or pick another frame", key, len(ps), ReprString(value), len(chars)))
		}
		for i, ch := range chars {
			if ch < '0' || ch > '9' {
				return errText("digits only, got " + ReprString(value))
			}
			k := slices.IndexFunc(tmpl, func(x template) bool { return x.ch == string(ch) })
			if k < 0 {
				k, tmpl = len(tmpl), append(tmpl, template{ch: string(ch)})
			}
			tmpl[k].stack = append(tmpl[k].stack, ps[i])
		}
	}
	if len(tmpl) > 0 {
		if err := saveTemplates(path, tmpl); err != nil {
			return err
		}
	}
	var known []string
	for _, x := range tmpl {
		known = append(known, fmt.Sprintf("%s x%d", x.ch, len(x.stack)))
	}
	slices.Sort(known)
	fmt.Fprintln(e.out, "glyphs known: "+strings.Join(known, " "))
	return nil
}

func timerSeconds(text string) (int, bool, error) {
	if text == "" || strings.Contains(text, "?") {
		return 0, false, nil
	}
	split := max(len(text)-2, 0)
	m := 0
	var err error
	if split > 0 {
		if m, err = strconv.Atoi(text[:split]); err != nil {
			return 0, false, errText("the timer reads " + ReprString(text) + ": teach digits only")
		}
	}
	s, err := strconv.Atoi(text[split:])
	if err != nil {
		return 0, false, errText("the timer reads " + ReprString(text) + ": teach digits only")
	}
	return m*60 + s, true, nil
}

func cmdRead(e env, a Values) error {
	r, err := e.load(a.Str("name"))
	if err != nil {
		return err
	}
	tmpl, err := loadTemplates(r.file("glyphs.npz"))
	if err != nil {
		return err
	}
	if len(tmpl) == 0 {
		return errText("teach some glyphs first")
	}
	v, err := r.video(a.Int("video"))
	if err != nil {
		return err
	}
	fps := a.Float("fps")
	if !(fps > 0) || v.duration*fps > 2e6 {
		return errText("--fps must be above 0 and not absurd")
	}
	o, err := r.overlay()
	if err != nil {
		return err
	}
	var boxes [3][]float64
	for i, k := range []string{"timer", "red", "blue"} {
		if boxes[i], err = overlayBox(o, k); err != nil {
			return err
		}
	}
	var times []float64
	for t := 0.0; t < v.duration; t += 1.0 / fps {
		times = append(times, t)
	}
	lines := make([]string, len(times))
	scanned := make(chan error, 1)
	var all *frames
	go func() {
		var err error
		all, err = v.scan(0, math.Inf(1))
		scanned <- err
	}()
	first, err := v.frameAt(0)
	if err := errors.Join(err, <-scanned); err != nil {
		return err
	}
	if first != nil {
		// only the part of the frame that holds the boxes is converted and piped
		x0, y0, x1, y1 := first.W, first.H, 0, 0
		var at [3][4]int
		for i, b := range boxes {
			x, y, w, h := boxPixels(b, first.W, first.H)
			if x < 0 || y < 0 || x >= first.W || y >= first.H {
				return errText("an overlay box is outside the frame")
			}
			w, h = min(w, first.W-x), min(h, first.H-y)
			at[i] = [4]int{x, y, w, h}
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+w), max(y1, y+h)
		}
		filter := fmt.Sprintf("format=bgr24,crop=%d:%d:%d:%d:exact=1", x1-x0, y1-y0, x0, y0)
		err = v.grab(all, times, filter, func(k int, m *Img) error {
			lines[k] = ""
			if m == nil {
				return nil
			}
			var text [3]string
			conf := math.Inf(1)
			for i, p := range at {
				s, c, err := readBox(m.sub(p[0]-x0, p[1]-y0, p[2], p[3]), tmpl)
				if err != nil {
					return err
				}
				text[i], conf = s, math.Min(conf, c)
			}
			sec, ok, err := timerSeconds(text[0])
			if err != nil {
				return err
			}
			row := []string{F("%.2f", times[k]), "", "", "", F("%.2f", conf)}
			if ok {
				row[1] = strconv.Itoa(sec)
			}
			for i := 1; i < 3; i++ {
				if !strings.Contains(text[i], "?") {
					row[i+1] = text[i]
				}
			}
			var b strings.Builder
			CSVRow(&b, row...)
			lines[k] = b.String()
			return nil
		})
		if err != nil {
			return err
		}
	}
	path := r.file(fmt.Sprintf("overlay-%d.csv", a.Int("video")))
	var b strings.Builder
	CSVRow(&b, "t", "timer_s", "red", "blue", "conf")
	for _, l := range lines {
		b.WriteString(l)
	}
	if err := writeFile(path, b.String()); err != nil {
		return err
	}
	fmt.Fprintln(e.out, "-> "+path+"  (low conf rows: teach more glyphs from those times)")
	return nil
}
