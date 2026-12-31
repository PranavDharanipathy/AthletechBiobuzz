package matchreview

import (
	"math/rand/v2"
	"path/filepath"
	"testing"
)

func noisy(w, h, n int) *Img {
	m := newImg(w, h, n)
	r := rand.New(rand.NewPCG(3, 4))
	for i := range m.Pix {
		m.Pix[i] = byte(100 + r.IntN(40) + 60*(i/3%w/8%2))
	}
	return m
}

func BenchmarkTile(b *testing.B) {
	ims, labels := make([]*Img, 48), make([]string, 48)
	for i := range ims {
		ims[i], labels[i] = noisy(1962, 840, 3), "v0 10.0s"
	}
	for b.Loop() {
		if _, err := tile(ims, labels, 4, filepath.Join(b.TempDir(), "x.png"), 480); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReadBox(b *testing.B) {
	m := noisy(130, 60, 3)
	var tmpl []template
	for _, c := range "0123456789" {
		t := template{ch: string(c)}
		for range 3 {
			g := make([]float32, glyphW*glyphH)
			for i := range g {
				g[i] = float32(i%7) - 3
			}
			t.stack = append(t.stack, g)
		}
		tmpl = append(tmpl, t)
	}
	for b.Loop() {
		readBox(m, tmpl)
	}
}

func BenchmarkTrack(b *testing.B) {
	m := noisy(1962, 840, 3)
	t, err := newTracker(m, 900, 400, 200, 180)
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		t.update(m)
	}
}
