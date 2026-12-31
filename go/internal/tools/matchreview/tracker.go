package matchreview

import "math"

// Template matching (normalised cross correlation) in place of cv2's MIL tracker, which can't be ported without
// OpenCV and picks random samples anyway. Matches on a shrunk copy, then a few full pixels around.
const (
	trackSide   = 40.0
	trackOK     = 0.45
	trackLearn  = 0.8
	trackBlend  = 0.1
	trackReach  = 0.6
	trackAnchor = 0.3
)

type tracker struct {
	x, y, w, h   int
	scale        float64
	first, later []float64
}

// sums is a summed area table of a piece of a gray frame, so any box of it is four look-ups
type sums struct {
	w, h   int // of the whole frame
	x, y   int // where the piece starts
	stride int
	at     []uint32
}

func sumsOf(g *Img, x0, y0, x1, y1 int) *sums {
	x0, y0 = min(max(x0, 0), g.W), min(max(y0, 0), g.H)
	x1, y1 = min(max(x1, x0), g.W), min(max(y1, y0), g.H)
	s := &sums{g.W, g.H, x0, y0, x1 - x0 + 1, make([]uint32, (x1-x0+1)*(y1-y0+1))}
	for y := y0; y < y1; y++ {
		up, row := s.at[(y-y0)*s.stride:], s.at[(y-y0+1)*s.stride:]
		var run uint32
		for i, v := range g.Pix[y*g.W+x0 : y*g.W+x1] {
			run += uint32(v)
			row[i+1] = up[i+1] + run
		}
	}
	return s
}

// patch samples a box of the frame at the tracker's size, zero mean, unit length; nil if flat
func patch(g *sums, x, y float64, w, h int, scale float64) []float64 {
	pw, ph := max(int(float64(w)*scale), 4), max(int(float64(h)*scale), 4)
	out := make([]float64, pw*ph)
	sx, sy := float64(w)/float64(pw), float64(h)/float64(ph)
	left, right := make([]int, pw), make([]int, pw)
	for i := range pw {
		left[i] = min(max(int(x+float64(i)*sx), 0), g.w-1)
		right[i] = min(max(int(x+float64(i+1)*sx), left[i]+1), g.w)
	}
	sum := 0.0
	for j := range ph {
		y0 := min(max(int(y+float64(j)*sy), 0), g.h-1)
		y1 := min(max(int(y+float64(j+1)*sy), y0+1), g.h)
		top, end := g.at[(y0-g.y)*g.stride:], g.at[(y1-g.y)*g.stride:]
		for i, x0 := range left {
			x1 := right[i]
			s := end[x1-g.x] - end[x0-g.x] - top[x1-g.x] + top[x0-g.x]
			out[j*pw+i] = float64(s) / float64((y1-y0)*(x1-x0))
			sum += out[j*pw+i]
		}
	}
	mean, norm := sum/float64(len(out)), 0.0
	for i := range out {
		out[i] -= mean
		norm += out[i] * out[i]
	}
	if norm < 1e-9 {
		return nil
	}
	norm = math.Sqrt(norm)
	for i := range out {
		out[i] /= norm
	}
	return out
}

func newTracker(im *Img, x, y, w, h int) (*tracker, error) {
	if w < 4 || h < 4 || x < 0 || y < 0 || x+w > im.W || y+h > im.H {
		return nil, errText("the box is not inside the frame")
	}
	t := &tracker{x: x, y: y, w: w, h: h, scale: min(1, trackSide/float64(max(w, h)))}
	t.first = patch(sumsOf(gray(im), x-1, y-1, x+w+1, y+h+1), float64(x), float64(y), w, h, t.scale)
	if t.first == nil {
		return nil, errText("the box is one flat colour: nothing to follow")
	}
	t.later = append([]float64(nil), t.first...)
	return t, nil
}

func (t *tracker) score(p []float64) float64 {
	if p == nil {
		return -1
	}
	a, b := 0.0, 0.0
	for i, v := range p {
		a += v * t.first[i]
		b += v * t.later[i]
	}
	return trackAnchor*a + (1-trackAnchor)*b
}

func (t *tracker) update(im *Img) ([4]int, bool) {
	step := max(int(math.Round(1/t.scale)), 1)
	reach := int(trackReach*float64(max(t.w, t.h)))/step + 1
	far := (reach + 1) * step
	g := sumsOf(gray(im), t.x-far-1, t.y-far-1, t.x+t.w+far+1, t.y+t.h+far+1)
	best, bx, by := -2.0, t.x, t.y
	// every place gets its score at once, then the first best in order wins, so it can't depend on timing
	search := func(places [][2]int) {
		scores := make([]float64, len(places))
		const piece = 64
		parallel((len(places)+piece-1)/piece, func(p int) error {
			for i := p * piece; i < min((p+1)*piece, len(places)); i++ {
				places[i][0], places[i][1] = min(max(places[i][0], 0), g.w-t.w), min(max(places[i][1], 0), g.h-t.h)
				scores[i] = t.score(patch(g, float64(places[i][0]), float64(places[i][1]), t.w, t.h, t.scale))
			}
			return nil
		})
		for i, s := range scores {
			if s > best {
				best, bx, by = s, places[i][0], places[i][1]
			}
		}
	}
	places := [][2]int{{t.x, t.y}}
	for j := -reach; j <= reach; j++ {
		for i := -reach; i <= reach; i++ {
			places = append(places, [2]int{t.x + i*step, t.y + j*step})
		}
	}
	search(places)
	places = nil
	for j := 1 - step; j < step; j++ {
		for i := 1 - step; i < step; i++ {
			places = append(places, [2]int{bx + i, by + j})
		}
	}
	search(places)
	if best < trackOK {
		return [4]int{t.x, t.y, t.w, t.h}, false
	}
	t.x, t.y = bx, by
	if best > trackLearn {
		p := patch(g, float64(bx), float64(by), t.w, t.h, t.scale)
		norm := 0.0
		for i := range t.later {
			t.later[i] += trackBlend * (p[i] - t.later[i])
			norm += t.later[i] * t.later[i]
		}
		for i := range t.later {
			t.later[i] /= math.Sqrt(norm)
		}
	}
	return [4]int{t.x, t.y, t.w, t.h}, true
}
