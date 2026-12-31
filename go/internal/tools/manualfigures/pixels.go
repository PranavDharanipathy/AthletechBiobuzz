package manualfigures

import (
	"image"
	"image/draw"
	"math"
)

// PIL's CMYK -> RGB
func cmyk(c, m, y, k byte) (byte, byte, byte) {
	nk := 255 - int(k)
	one := func(v byte) byte {
		t := int(v)*nk + 128
		return byte(max(0, nk-((t+t>>8)>>8)))
	}
	return one(c), one(m), one(y)
}

func rawRGB(raw []byte, w, h, n int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		p := out.Pix[i*4 : i*4+4]
		src := raw[i*n:]
		switch n {
		case 1:
			p[0], p[1], p[2] = src[0], src[0], src[0]
		case 3:
			p[0], p[1], p[2] = src[0], src[1], src[2]
		default:
			p[0], p[1], p[2] = cmyk(src[0], src[1], src[2], src[3])
		}
		p[3] = 255
	}
	return out
}

func jpegRGB(img image.Image) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	switch v := img.(type) {
	case *image.YCbCr:
		yccRGB(v, out)
	case *image.CMYK:
		for y := range b.Dy() {
			for x := range b.Dx() {
				c := v.CMYKAt(x, y)
				p := out.Pix[out.PixOffset(x, y):]
				p[0], p[1], p[2] = cmyk(c.C, c.M, c.Y, c.K)
				p[3] = 255
			}
		}
	default:
		draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	}
	return out
}

// libjpeg's "fancy" chroma upsampling and fixed point colour, which is what PIL shows
func yccRGB(v *image.YCbCr, out *image.RGBA) {
	w, h := out.Rect.Dx(), out.Rect.Dy()
	var hs, vs int
	switch v.SubsampleRatio {
	case image.YCbCrSubsampleRatio444:
		hs, vs = 1, 1
	case image.YCbCrSubsampleRatio422:
		hs, vs = 2, 1
	case image.YCbCrSubsampleRatio420:
		hs, vs = 2, 2
	case image.YCbCrSubsampleRatio440:
		hs, vs = 1, 2
	default:
		draw.Draw(out, out.Bounds(), v, v.Rect.Min, draw.Src)
		return
	}
	cw, ch := (w+hs-1)/hs, (h+vs-1)/vs
	cb, cr := upsample(v.Cb, v.CStride, cw, ch, w, h, hs, vs), upsample(v.Cr, v.CStride, cw, ch, w, h, hs, vs)
	clip := func(x int) byte { return byte(max(0, min(255, x))) }
	for y := range h {
		for x := range w {
			luma := int(v.Y[y*v.YStride+x])
			u, r := int(cb[y*w+x])-128, int(cr[y*w+x])-128
			p := out.Pix[y*out.Stride+x*4:]
			p[0] = clip(luma + (91881*r+32768)>>16)
			p[1] = clip(luma + (-22554*u-46802*r+32768)>>16)
			p[2] = clip(luma + (116130*u+32768)>>16)
			p[3] = 255
		}
	}
}

func upsample(src []byte, stride, cw, ch, w, h, hs, vs int) []byte {
	out := make([]byte, w*h)
	column := make([]int, cw)
	for y := range h {
		cy := y / vs
		near := cy
		if vs == 2 {
			if y%2 == 0 {
				near = max(0, cy-1)
			} else {
				near = min(ch-1, cy+1)
			}
		}
		for x := range cw {
			column[x] = int(src[cy*stride+x])
			if vs == 2 {
				column[x] = 3*column[x] + int(src[near*stride+x])
			}
		}
		for x := range w {
			cx := x / hs
			var val int
			switch {
			case hs == 1 && vs == 1:
				val = column[cx]
			case hs == 1:
				val = (column[cx] + 1 + y%2) >> 2
			default:
				other := max(0, cx-1)
				if x%2 == 1 {
					other = min(cw-1, cx+1)
				}
				if vs == 2 {
					val = (3*column[cx] + column[other] + 8 - x%2) >> 4
				} else {
					val = (3*column[cx] + column[other] + 1 + x%2) >> 2
				}
			}
			out[y*w+x] = byte(val)
		}
	}
	return out
}

// PIL thumbnail(): keep the aspect, only ever shrink
func thumbSize(w, h, boxW, boxH int) (int, int) {
	if boxW >= w && boxH >= h {
		return w, h
	}
	aspect := float64(w) / float64(h)
	pick := func(n float64, miss func(int) float64) int {
		lo, hi := int(math.Floor(n)), int(math.Ceil(n))
		if miss(hi) < miss(lo) {
			lo = hi
		}
		return max(lo, 1)
	}
	x, y := boxW, boxH
	if float64(x)/float64(y) >= aspect {
		x = pick(float64(y)*aspect, func(n int) float64 { return math.Abs(aspect - float64(n)/float64(boxH)) })
	} else {
		y = pick(float64(x)/aspect, func(n int) float64 {
			if n == 0 {
				return 0
			}
			return math.Abs(aspect - float64(boxW)/float64(n))
		})
	}
	return x, y
}

type taps struct {
	from int
	w    []float64
}

// bicubic (a = -0.5) widened by the shrink factor, like PIL
func kernel(in, out int) []taps {
	scale := float64(in) / float64(out)
	wide := math.Max(scale, 1)
	support := 2 * wide
	cubic := func(x float64) float64 {
		x = math.Abs(x)
		switch {
		case x < 1:
			return (1.5*x-2.5)*x*x + 1
		case x < 2:
			return (((x-5)*x+8)*x - 4) * -0.5
		}
		return 0
	}
	list := make([]taps, out)
	for i := range list {
		center := (float64(i) + 0.5) * scale
		from, to := max(0, int(center-support+0.5)), min(in, int(center+support+0.5))
		t := taps{from: from}
		total := 0.0
		for x := from; x < to; x++ {
			v := cubic((float64(x) - center + 0.5) / wide)
			t.w = append(t.w, v)
			total += v
		}
		for k := range t.w {
			if total != 0 {
				t.w[k] /= total
			}
		}
		list[i] = t
	}
	return list
}

func clip8(v float64) byte { return byte(math.Max(0, math.Min(255, math.Floor(v+0.5)))) }

func resize(src *image.RGBA, w, h int) *image.RGBA {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	if w == sw && h == sh {
		return src
	}
	mid := image.NewRGBA(image.Rect(0, 0, w, sh))
	across := kernel(sw, w)
	for y := range sh {
		for x, t := range across {
			var r, g, b float64
			for k, weight := range t.w {
				p := src.Pix[y*src.Stride+(t.from+k)*4:]
				r, g, b = r+weight*float64(p[0]), g+weight*float64(p[1]), b+weight*float64(p[2])
			}
			p := mid.Pix[y*mid.Stride+x*4:]
			p[0], p[1], p[2], p[3] = clip8(r), clip8(g), clip8(b), 255
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y, t := range kernel(sh, h) {
		for x := range w {
			var r, g, b float64
			for k, weight := range t.w {
				p := mid.Pix[(t.from+k)*mid.Stride+x*4:]
				r, g, b = r+weight*float64(p[0]), g+weight*float64(p[1]), b+weight*float64(p[2])
			}
			p := out.Pix[y*out.Stride+x*4:]
			p[0], p[1], p[2], p[3] = clip8(r), clip8(g), clip8(b), 255
		}
	}
	return out
}
