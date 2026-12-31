package manualfigures

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func deflate(b []byte) []byte {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(b)
	w.Close()
	return z.Bytes()
}

func object1(number, w, h int, filter string, data []byte) string {
	return fmt.Sprintf("%d 0 obj\r\n<< /Subtype /Image /Width %d /Height %d /Filter %s /Length %d >>\r\nstream\r\n%s\nendstream\nendobj\n", number, w, h, filter, len(data), data)
}

func gradient(w, h int) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			im.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), uint8((x + y) / 2), 255})
		}
	}
	return im
}

func packed(im *image.RGBA) []byte {
	var raw []byte
	for i := 0; i < len(im.Pix); i += 4 {
		raw = append(raw, im.Pix[i:i+3]...)
	}
	return raw
}

func load(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	im, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return im
}

func worst(a, b image.Image) int {
	w := 0
	for y := range a.Bounds().Dy() {
		for x := range a.Bounds().Dx() {
			r, g, bl, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			for _, d := range [3]int{int(r>>8) - int(r2>>8), int(g>>8) - int(g2>>8), int(bl>>8) - int(b2>>8)} {
				w = max(w, d, -d)
			}
		}
	}
	return w
}

func TestExtract(t *testing.T) {
	im := gradient(200, 160)
	raw := packed(im)
	var jpg bytes.Buffer
	jpeg.Encode(&jpg, im, &jpeg.Options{Quality: 95})
	// what a PNG file holds is what /Predictor 15 is
	var file bytes.Buffer
	png.Encode(&file, im)
	var idat []byte
	for b := file.Bytes()[8:]; len(b) > 0; {
		n := int(b[0])<<24 | int(b[1])<<16 | int(b[2])<<8 | int(b[3])
		if string(b[4:8]) == "IDAT" {
			idat = append(idat, b[8:8+n]...)
		}
		b = b[12+n:]
	}
	// a stream whose last byte is a line end: the Python cut it off and lost the figure
	nl := raw
	for i := 0; ; i++ {
		nl = bytes.Clone(raw)
		nl[0], nl[1] = byte(i), byte(i>>8)
		if z := deflate(nl); z[len(z)-1] == '\n' {
			break
		}
	}
	pdf := "%PDF-1.7\n" +
		object1(3, 200, 160, "/FlateDecode", deflate(raw)) +
		object1(4, 200, 160, "/DCTDecode", jpg.Bytes()) +
		object1(5, 200, 160, "/FlateDecode /Predictor 15", idat) +
		object1(6, 200, 160, "[/FlateDecode /DCTDecode]", deflate(jpg.Bytes())) +
		object1(7, 200, 160, "/FlateDecode", deflate(nl)) +
		object1(8, 200, 160, "/FlateDecode", deflate(raw[:len(raw)/3])) +
		object1(123456, 200, 160, "/FlateDecode", deflate(raw)) +
		object1(20, 100, 100, "/FlateDecode", deflate(raw)) + // small
		object1(21, 200, 160, "/FlateDecode", deflate(raw)[:50]) +
		object1(22, 200, 160, "/DCTDecode", jpg.Bytes()[:jpg.Len()/2]) +
		object1(23, 200, 160, "/JPXDecode", nil) +
		object1(3, 200, 160, "/FlateDecode", deflate(raw)) + // again
		"9 0 obj << /Subtype /Image /Width 200 /Height 160"
	dir := filepath.Join(t.TempDir(), "o u t é")
	in := filepath.Join(t.TempDir(), "man ual.pdf")
	if err := os.WriteFile(in, []byte(pdf), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := extract(in, dir)
	if n != 8 || err != nil {
		t.Fatal(n, err)
	}
	for name, off := range map[string]int{"obj00003": 0, "obj00004": 8, "obj00005": 0, "obj00006": 8, "obj00007": 255, "obj00008": 255, "obj123456": 0} {
		if d := worst(im, load(t, filepath.Join(dir, name+"_200x160.png"))); d > off {
			t.Errorf("%s is %d off", name, d)
		}
	}
	list, _ := os.ReadDir(dir)
	if len(list) != 8 {
		t.Error(list)
	}
	sheet := load(t, filepath.Join(dir, "sheet00.png"))
	if sheet.Bounds().Dx() != 1800 || sheet.Bounds().Dy() != 960 {
		t.Error(sheet.Bounds())
	}
	if d := worst(im, sheet.(interface {
		SubImage(image.Rectangle) image.Image
	}).SubImage(image.Rect(0, 26, 200, 186))); d != 0 {
		// SubImage keeps its own origin, so compare by hand
		for _, p := range []image.Point{{0, 0}, {199, 159}, {70, 33}} {
			if r, g, _, _ := sheet.At(p.X, p.Y+26).RGBA(); int(r>>8) != p.X || int(g>>8) != p.Y {
				t.Errorf("sheet %v is %d %d", p, r>>8, g>>8)
			}
		}
	}
}

func TestNothingToExtract(t *testing.T) {
	for _, text := range []string{"", "junk", "1 0 obj", "1 0 obj endobj", "1 0 obj /Subtype /Image endobj", "1 0 obj /Subtype /Image /Width 999999999999999999999 /Height 5 stream\nendobj"} {
		in := filepath.Join(t.TempDir(), "x.pdf")
		os.WriteFile(in, []byte(text), 0o644)
		if n, err := extract(in, t.TempDir()); n != 0 || err != nil {
			t.Errorf("%q: %d %v", text, n, err)
		}
	}
	if _, err := extract("nofile.pdf", t.TempDir()); err == nil {
		t.Error("no file and no error")
	}
}

// Pillow 12.2: Image.thumbnail((296, 210)) sizes, CMYK -> RGB
func TestLikePillow(t *testing.T) {
	for in, want := range map[[2]int][2]int{{30000, 2}: {296, 1}, {2, 30000}: {1, 210}, {151, 150}: {151, 150}, {297, 210}: {296, 209}, {296, 211}: {295, 210}, {1600, 1200}: {280, 210}, {1000, 800}: {262, 210}} {
		if w, h := thumbSize(in[0], in[1], 296, 210); w != want[0] || h != want[1] {
			t.Errorf("%v -> %d %d want %v", in, w, h, want)
		}
	}
	for in, want := range map[[4]byte][3]byte{{0, 0, 0, 0}: {255, 255, 255}, {255, 0, 128, 0}: {0, 255, 127}, {10, 200, 30, 100}: {149, 33, 137}, {1, 2, 3, 255}: {0, 0, 0}} {
		if r, g, b := cmyk(in[0], in[1], in[2], in[3]); [3]byte{r, g, b} != want {
			t.Errorf("%v -> %d %d %d want %v", in, r, g, b, want)
		}
	}
}
