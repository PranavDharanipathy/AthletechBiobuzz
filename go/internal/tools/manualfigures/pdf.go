package manualfigures

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"regexp"
	"strconv"
)

var (
	objectStart = regexp.MustCompile(`(\d+)[\t\n\v\f\r ]+0[\t\n\v\f\r ]+obj`)
	streamStart = regexp.MustCompile(`stream\r?\n`)
	widthKey    = regexp.MustCompile(`/Width[\t\n\v\f\r ]+(\d+)`)
	heightKey   = regexp.MustCompile(`/Height[\t\n\v\f\r ]+(\d+)`)
	predictor   = regexp.MustCompile(`/Predictor[\t\n\v\f\r ]+(\d+)`)
)

// a real JPEG that ends early or doesn't decode (the Python stopped there with a traceback)
var errBroken = errors.New("broken JPEG")

type object struct {
	number     int
	w, h       int
	head, data []byte
}

// every "N 0 obj ... endobj" that is an image at least 150 x 150 worth of pixels
func images(pdf []byte) []object {
	var out []object
	for at := 0; ; {
		loc := objectStart.FindSubmatchIndex(pdf[at:])
		if loc == nil {
			return out
		}
		body := pdf[at+loc[1]:]
		end := bytes.Index(body, []byte("endobj"))
		if end < 0 {
			return out
		}
		number, numberErr := strconv.Atoi(string(pdf[at+loc[2] : at+loc[3]]))
		body = body[:end]
		at += loc[1] + end + len("endobj")
		if numberErr != nil || !bytes.Contains(body, []byte("/Subtype")) || !bytes.Contains(body, []byte("/Image")) {
			continue
		}
		s := streamStart.FindIndex(body)
		if s == nil {
			continue
		}
		head, data := body[:s[0]], body[s[1]:]
		if i := bytes.LastIndex(body, []byte("endstream")); i >= s[1] {
			data = body[s[1]:i]
		}
		w, werr := intKey(widthKey, head)
		h, herr := intKey(heightKey, head)
		if werr != nil || herr != nil || w <= 0 || h <= 0 || w > 1<<16 || h > 1<<16 || w*h < 150*150 {
			continue
		}
		out = append(out, object{number, w, h, head, data})
	}
}

func intKey(r *regexp.Regexp, head []byte) (int, error) {
	m := r.FindSubmatch(head)
	if m == nil {
		return 0, errors.New("missing")
	}
	return strconv.Atoi(string(m[1]))
}

func inflate(data []byte) ([]byte, error) {
	z, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer z.Close()
	return io.ReadAll(z)
}

// RGB pixels of an object, or an error for the kinds that are skipped
func decode(o object) (*image.RGBA, error) {
	dct, flate := bytes.Contains(o.head, []byte("DCTDecode")), bytes.Contains(o.head, []byte("FlateDecode"))
	switch {
	case dct:
		data := o.data
		// [/FlateDecode /DCTDecode]
		if flate && !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
			var err error
			if data, err = inflate(data); err != nil {
				return nil, err
			}
		}
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			if _, bad := jpeg.DecodeConfig(bytes.NewReader(data)); bad == nil {
				err = fmt.Errorf("%w (%v)", errBroken, err)
			}
			return nil, err
		}
		return jpegRGB(img), nil
	case flate:
		raw, err := inflate(o.data)
		if err != nil {
			return nil, err
		}
		if m := predictor.FindSubmatch(o.head); m != nil {
			if p, _ := strconv.Atoi(string(m[1])); p >= 10 {
				if raw, err = unfilter(raw, o.w, o.h); err != nil {
					return nil, err
				}
			}
		}
		n := len(raw) / (o.w * o.h)
		if n != 1 && n != 3 && n != 4 {
			return nil, errors.New("not 8-bit gray, RGB or CMYK")
		}
		return rawRGB(raw, o.w, o.h, n), nil
	}
	return nil, errors.New("filter not handled")
}

// PNG row filters (/Predictor >= 10): each row is a filter byte + the row
func unfilter(raw []byte, w, h int) ([]byte, error) {
	stride := len(raw) / h
	row := stride - 1
	if stride*h > len(raw) || row < w || row%w != 0 {
		return nil, errors.New("bad predictor data")
	}
	bpp := row / w
	out := make([]byte, row*h)
	for y := range h {
		kind, in := raw[y*stride], raw[y*stride+1:(y+1)*stride]
		cur := out[y*row : (y+1)*row]
		for x, v := range in {
			var left, up, corner int
			if x >= bpp {
				left = int(cur[x-bpp])
			}
			if y > 0 {
				up = int(out[(y-1)*row+x])
				if x >= bpp {
					corner = int(out[(y-1)*row+x-bpp])
				}
			}
			add := 0
			switch kind {
			case 0:
			case 1:
				add = left
			case 2:
				add = up
			case 3:
				add = (left + up) / 2
			case 4:
				add = paeth(left, up, corner)
			default:
				return nil, errors.New("bad predictor row")
			}
			cur[x] = v + byte(add)
		}
	}
	return out, nil
}

func paeth(a, b, c int) int {
	p := a + b - c
	pa, pb, pc := max(p-a, a-p), max(p-b, b-p), max(p-c, c-p)
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}
