package matchreview

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"strings"
)

type colour [3]byte // BGR

func (m *Img) set(x, y int, c colour) {
	if x >= 0 && y >= 0 && x < m.W && y < m.H {
		copy(m.Pix[(y*m.W+x)*3:], c[:])
	}
}

func (m *Img) fill(x0, y0, x1, y1 int, c colour) {
	for y := max(y0, 0); y <= min(y1, m.H-1); y++ {
		for x := max(x0, 0); x <= min(x1, m.W-1); x++ {
			copy(m.Pix[(y*m.W+x)*3:], c[:])
		}
	}
}

func (m *Img) dot(x, y, thick int, c colour) {
	r := thick / 2
	m.fill(x-r, y-r, x+r, y+r, c)
}

// line is clipped to near the picture first: a wrong homography can put ends millions of pixels out
func (m *Img) line(x0, y0, x1, y1 int, c colour, thick int) {
	fx, fy := float64(x0), float64(y0)
	dx, dy := float64(x1)-fx, float64(y1)-fy
	lo, hi := 0.0, 1.0
	clip := func(p, q float64) bool {
		if p == 0 {
			return q >= 0
		}
		if t := q / p; p < 0 {
			lo = math.Max(lo, t)
		} else {
			hi = math.Min(hi, t)
		}
		return lo <= hi
	}
	if !clip(-dx, fx+4) || !clip(dx, float64(m.W+4)-fx) || !clip(-dy, fy+4) || !clip(dy, float64(m.H+4)-fy) {
		return
	}
	steps := int(math.Ceil(math.Max(math.Abs(dx), math.Abs(dy))*(hi-lo))) + 1
	for i := range steps + 1 {
		t := lo + (hi-lo)*float64(i)/float64(steps)
		m.dot(int(math.Round(fx+t*dx)), int(math.Round(fy+t*dy)), thick, c)
	}
}

func (m *Img) rect(x0, y0, x1, y1 int, c colour, thick int) {
	m.line(x0, y0, x1, y0, c, thick)
	m.line(x1, y0, x1, y1, c, thick)
	m.line(x1, y1, x0, y1, c, thick)
	m.line(x0, y1, x0, y0, c, thick)
}

func (m *Img) circle(x, y, radius int, c colour, thick int) {
	if x < -radius || y < -radius || x > m.W+radius || y > m.H+radius {
		return
	}
	for i := range radius * 8 {
		a := 2 * math.Pi * float64(i) / float64(radius*8)
		m.dot(x+int(math.Round(float64(radius)*math.Cos(a))), y+int(math.Round(float64(radius)*math.Sin(a))), thick, c)
	}
}

// 5x7 glyphs, one byte a row, high bit (16) on the left
var glyphs = func() map[rune][7]byte {
	out := map[rune][7]byte{}
	const all = "0:0e11131519110e 1:040c040404040e 2:0e11010204081f 3:1f02040201110e 4:02060a121f0202 5:1f101e0101110e 6:0608101e11110e " +
		"7:1f010204080808 8:0e11110e11110e 9:0e11110f01020c a:00000e010f110f b:10101619111" + "11e c:00000e1010110e d:01010d1311110f " +
		"e:00000e111f100e f:0609081c080808 g:000f110f01010e h:10101619111111 i:04000c0404040e j:0200060202120c k:10101214181412 " +
		"l:0c04040404040e m:00001a15151111 n:00001619111111 o:00000e1111110e p:00001e111e1010 q:00000d130f0101 r:00001619101010 " +
		"s:00000e100e011e t:08081c08080906 u:0000111111130d v:00001111110a04 w:0000111115150a x:0000110a040a11 y:000011110f010e " +
		"z:00001f0204081f .:00000000000c0c ,:000000000c0408 (:02040808080402 ):08040202020408 %:18190204081303 ::000c0c000c0c00 " +
		"-:0000001f000000 +:0004041f040400 _:0000000000001f ?:0e110102040004 /:00010204081000"
	for _, f := range strings.Fields(all) {
		var g [7]byte
		for i := range g {
			g[i] = hexByte(f[2+2*i])<<4 | hexByte(f[3+2*i])
		}
		out[rune(f[0])] = g
	}
	return out
}()

func hexByte(c byte) byte {
	if c <= '9' {
		return c - '0'
	}
	return c - 'a' + 10
}

// text with its baseline at y, lower case, 1 wide 2 tall so long labels fit
func (m *Img) text(x, y int, s string, c colour) {
	for _, r := range strings.ToLower(s) {
		if r != ' ' {
			g, ok := glyphs[r]
			if !ok {
				g = glyphs['?']
			}
			for row, bits := range g {
				for col := range 5 {
					if bits&(16>>col) != 0 {
						m.set(x+col, y-13+2*row, c)
						m.set(x+col, y-12+2*row, c)
					}
				}
			}
		}
		x += 6
	}
}

func savePNG(path string, m *Img) error {
	im := image.NewRGBA(image.Rect(0, 0, m.W, m.H))
	for i := range m.W * m.H {
		p, q := m.Pix[i*3:i*3+3], im.Pix[i*4:i*4+4]
		q[0], q[1], q[2], q[3] = p[2], p[1], p[0], 255
	}
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, im); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

// tile lays pictures out in a labelled grid; a missing one is a black cell
func tile(images []*Img, labels []string, cols int, path string, width int) (string, error) {
	if len(images) == 0 {
		return "", errText("no pictures to put in " + path)
	}
	cells := make([]*Img, len(images))
	parallel(len(images), func(i int) error {
		im := images[i]
		if im == nil || im.W == 0 || im.H == 0 {
			im = newImg(480, 270, 3)
		}
		s := float64(width) / float64(im.W)
		c := resizeLinear(im, width, max(1, int(float64(im.H)*s)))
		if c == im {
			c = &Img{c.W, c.H, 3, append([]byte(nil), c.Pix...)}
		}
		c.fill(0, 0, width, 22, colour{})
		c.text(4, 16, labels[i], colour{255, 255, 255})
		cells[i] = c
		return nil
	})
	high := 0
	for _, c := range cells {
		high = max(high, c.H)
	}
	n := (len(cells) + cols - 1) / cols * cols
	grid := newImg(width*cols, high*(n/cols), 3)
	for i, c := range cells {
		for y := range c.H {
			copy(grid.row((i/cols)*high + y)[(i%cols)*width*3:], c.row(y))
		}
	}
	return path, savePNG(path, grid)
}
