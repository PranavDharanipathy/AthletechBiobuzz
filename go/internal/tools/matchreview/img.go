package matchreview

import (
	"math"
	"slices"
)

// Img is 8 bit, N channels (3 = BGR like OpenCV), row by row
type Img struct {
	W, H, N int
	Pix     []byte
}

func newImg(w, h, n int) *Img { return &Img{w, h, n, make([]byte, w*h*n)} }

func (m *Img) row(y int) []byte { return m.Pix[y*m.W*m.N : (y+1)*m.W*m.N] }

// sub copies a rectangle, cut to what is inside
func (m *Img) sub(x, y, w, h int) *Img {
	x0, y0 := min(max(x, 0), m.W), min(max(y, 0), m.H)
	x1, y1 := min(max(x+w, x0), m.W), min(max(y+h, y0), m.H)
	out := newImg(x1-x0, y1-y0, m.N)
	for r := range out.H {
		copy(out.row(r), m.row(y0 + r)[x0*m.N:])
	}
	return out
}

// gray is cvtColor BGR2GRAY
func gray(m *Img) *Img {
	if m.N == 1 {
		return m
	}
	out := newImg(m.W, m.H, 1)
	for i := range out.Pix {
		p := m.Pix[i*3 : i*3+3]
		out.Pix[i] = byte((int(p[0])*3735 + int(p[1])*19235 + int(p[2])*9798 + 1<<14) >> 15)
	}
	return out
}

func sat(v int) byte {
	return byte(min(max(v, 0), 255))
}

func round(v float64) int { return int(math.RoundToEven(v)) }

// taps: for each output position, k source indexes and their 2048-scaled weights
type taps struct {
	k    int
	at   []int
	gain []int
}

// linear and cubic the way cv2.resize places them; area = the INTER_AREA enlarging variant of linear
func resizeTaps(src, dst, k int, area, down bool) taps {
	inv := float64(dst) / float64(src)
	scale := 1 / inv
	t := taps{k, make([]int, dst*k), make([]int, dst*k)}
	for d := range dst {
		var s int
		var f float32
		if area {
			s = int(math.Floor(float64(d) * scale))
			f = float32(float64(d+1) - float64(s+1)*inv)
			if f <= 0 {
				f = 0
			} else {
				f -= float32(math.Floor(float64(f)))
			}
		} else {
			f = float32((float64(d)+0.5)*scale - 0.5)
			s = int(math.Floor(float64(f)))
			f -= float32(s)
		}
		var c [4]float32
		if k == 2 && !down {
			// cv2 only flattens the ends across a row, down the columns it just clips the rows
			if s < 0 {
				s, f = 0, 0
			}
			if s >= src-1 {
				s, f = src-1, 0
			}
			c[0], c[1] = 1-f, f
		} else if k == 2 {
			c[0], c[1] = 1-f, f
		} else {
			const a = float32(-0.75)
			x := f + 1
			c[0] = ((a*x-5*a)*x+8*a)*x - 4*a
			c[1] = ((a+2)*f-(a+3))*f*f + 1
			y := 1 - f
			c[2] = ((a+2)*y-(a+3))*y*y + 1
			c[3] = 1 - c[0] - c[1] - c[2]
			s--
		}
		for i := range k {
			t.at[d*k+i] = min(max(s+i, 0), src-1)
			t.gain[d*k+i] = round(float64(c[i] * 2048))
		}
	}
	return t
}

func resizeFixed(m *Img, w, h, k int, area bool) *Img {
	tx, ty := resizeTaps(m.W, w, k, area, false), resizeTaps(m.H, h, k, area, true)
	n := m.N
	rows := make([][]int, m.H)
	horizontal := func(y int) []int {
		if rows[y] == nil {
			src, out := m.row(y), make([]int, w*n)
			for x := range w {
				for c := range n {
					v := 0
					for i := range k {
						v += int(src[tx.at[x*k+i]*n+c]) * tx.gain[x*k+i]
					}
					out[x*n+c] = v
				}
			}
			rows[y] = out
		}
		return rows[y]
	}
	out := newImg(w, h, n)
	// cv2 does the cubic columns in float 8 bytes at a time and only the leftover in integers
	wide := w * n &^ 7
	for y := range h {
		var src [4][]int
		for i := range k {
			src[i] = horizontal(ty.at[y*k+i])
		}
		g := ty.gain[y*k : y*k+k]
		dst := out.row(y)
		for x := range dst {
			if k == 2 {
				dst[x] = sat((((g[0] * (src[0][x] >> 4)) >> 16) + ((g[1] * (src[1][x] >> 4)) >> 16) + 2) >> 2)
			} else if x < wide {
				const s = float32(1.0 / (2048 * 2048))
				v := float32(float32(src[3][x]) * float32(float32(g[3])*s))
				for i := 2; i >= 0; i-- {
					v = float32(float32(src[i][x])*float32(float32(g[i])*s)) + v
				}
				dst[x] = sat(round(float64(v)))
			} else {
				v := g[0]*src[0][x] + g[1]*src[1][x] + g[2]*src[2][x] + g[3]*src[3][x]
				dst[x] = sat((v + 1<<21) >> 22)
			}
		}
	}
	return out
}

func resizeLinear(m *Img, w, h int) *Img {
	if w == m.W && h == m.H {
		return m
	}
	return resizeFixed(m, w, h, 2, false)
}

func resizeCubic(m *Img, w, h int) *Img { return resizeFixed(m, w, h, 4, false) }

type share struct {
	s, d  int
	alpha float32
}

func areaTab(src, dst int, scale float64) []share {
	var tab []share
	for d := range dst {
		a := float64(d) * scale
		b := a + scale
		width := math.Min(scale, float64(src)-a)
		s1, s2 := int(math.Ceil(a)), int(math.Floor(b))
		s2 = min(s2, src-1)
		s1 = min(s1, s2)
		if float64(s1)-a > 1e-3 {
			tab = append(tab, share{s1 - 1, d, float32((float64(s1) - a) / width)})
		}
		for s := s1; s < s2; s++ {
			tab = append(tab, share{s, d, float32(1.0 / width)})
		}
		if b-float64(s2) > 1e-3 {
			tab = append(tab, share{s2, d, float32(math.Min(math.Min(b-float64(s2), 1), width) / width)})
		}
	}
	return tab
}

// resizeArea is INTER_AREA on one channel
func resizeArea(m *Img, w, h int) *Img {
	if w == m.W && h == m.H {
		return m
	}
	sx, sy := float64(m.W)/float64(w), float64(m.H)/float64(h)
	if sx < 1 || sy < 1 {
		return resizeFixed(m, w, h, 2, true)
	}
	out := newImg(w, h, 1)
	if m.W%w == 0 && m.H%h == 0 {
		ix, iy := m.W/w, m.H/h
		scale := 1 / float32(ix*iy)
		for y := range h {
			for x := range w {
				sum := 0
				for j := range iy {
					for _, v := range m.row(y*iy + j)[x*ix : x*ix+ix] {
						sum += int(v)
					}
				}
				if ix == 2 && iy == 2 {
					out.Pix[y*w+x] = byte((sum + 2) >> 2)
				} else {
					out.Pix[y*w+x] = sat(round(float64(float32(sum) * scale)))
				}
			}
		}
		return out
	}
	xs, ys := areaTab(m.W, w, sx), areaTab(m.H, h, sy)
	buf, sum := make([]float32, w), make([]float32, w)
	prev := -1
	flush := func() {
		for x, v := range sum {
			out.Pix[prev*w+x] = sat(round(float64(v)))
		}
	}
	for _, r := range ys {
		clear(buf)
		src := m.row(r.s)
		for _, c := range xs {
			buf[c.d] += float32(float32(src[c.s]) * c.alpha)
		}
		if r.d != prev {
			if prev >= 0 {
				flush()
			}
			prev = r.d
			for x := range sum {
				sum[x] = float32(r.alpha * buf[x])
			}
		} else {
			for x := range sum {
				sum[x] += float32(r.alpha * buf[x])
			}
		}
	}
	flush()
	return out
}

// otsu is cv2's THRESH_OTSU value
func otsu(m *Img) int {
	var hist [256]int
	for _, v := range m.Pix {
		hist[v]++
	}
	scale := 1.0 / float64(len(m.Pix))
	mu := 0.0
	for i, n := range hist {
		mu += float64(i) * float64(n)
	}
	mu *= scale
	const eps = 1.1920928955078125e-07
	mu1, q1, best, at := 0.0, 0.0, 0.0, 0
	for i, n := range hist {
		p := float64(n) * scale
		mu1 *= q1
		q1 += p
		q2 := 1 - q1
		if math.Min(q1, q2) < eps || math.Max(q1, q2) > 1-eps {
			continue
		}
		mu1 = (mu1 + float64(float64(i)*p)) / q1
		mu2 := (mu - float64(q1*mu1)) / q2
		if sigma := q1 * q2 * (mu1 - mu2) * (mu1 - mu2); sigma > best {
			best, at = sigma, i
		}
	}
	return at
}

type blob struct{ x, y, w, h int }

// components of the non zero pixels, 8 connected, in cv2's block scan order
func components(m *Img) []blob {
	seen := make([]bool, len(m.Pix))
	type found struct {
		blob
		order int
	}
	var out []found
	var stack []int
	for start, v := range m.Pix {
		if v == 0 || seen[start] {
			continue
		}
		seen[start] = true
		stack = append(stack[:0], start)
		x0, y0, x1, y1, order := m.W, m.H, 0, 0, len(m.Pix)
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			x, y := i%m.W, i/m.W
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
			order = min(order, (y/2)*m.W+x/2)
			for dy := max(y-1, 0); dy <= min(y+1, m.H-1); dy++ {
				for dx := max(x-1, 0); dx <= min(x+1, m.W-1); dx++ {
					if j := dy*m.W + dx; m.Pix[j] != 0 && !seen[j] {
						seen[j] = true
						stack = append(stack, j)
					}
				}
			}
		}
		out = append(out, found{blob{x0, y0, x1 - x0 + 1, y1 - y0 + 1}, order})
	}
	slices.SortStableFunc(out, func(a, b found) int { return a.order - b.order })
	blobs := make([]blob, len(out))
	for i, f := range out {
		blobs[i] = f.blob
	}
	return blobs
}

// sum32 is numpy's pairwise float32 sum, so means come out the same
func sum32(a []float32) float32 {
	n := len(a)
	if n < 8 {
		var r float32
		for _, v := range a {
			r += v
		}
		return r
	}
	if n <= 128 {
		var r [8]float32
		copy(r[:], a)
		i := 8
		for ; i < n-n%8; i += 8 {
			for j := range 8 {
				r[j] += a[i+j]
			}
		}
		res := float32(float32(r[0]+r[1])+float32(r[2]+r[3])) + float32(float32(r[4]+r[5])+float32(r[6]+r[7]))
		for ; i < n; i++ {
			res += a[i]
		}
		return res
	}
	half := n / 2
	half -= half % 8
	return sum32(a[:half]) + sum32(a[half:])
}
