package fieldgeometry

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"biobuzz/internal/tools/fieldgeometry/font"
	"biobuzz/internal/tools/fieldgeometry/py"
)

func (m *Model) cmdMap(goal, out string) error {
	cell, err := m.Cell(goal)
	if err != nil {
		return err
	}
	angle, _, err := m.ShotConstants()
	if err != nil {
		return err
	}
	side := -1.0
	if cell.Center[1] > 72 {
		side = 1
	}
	const scale, worst = 6, 0.08
	type spot struct {
		x, y int
		w    Window
		err  error
	}
	var spots []*spot
	for gx := 2; gx < 144; gx += 4 {
		for gy := 2; gy < 144; gy += 4 {
			if float64(gy-72)*side >= 8 {
				spots = append(spots, &spot{x: gx, y: gy})
			}
		}
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, runtime.NumCPU())
	for _, s := range spots {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			s.w, s.err = m.Window(cell, float64(s.x), float64(s.y))
		})
	}
	wg.Wait()

	white, black := color.RGBA{255, 255, 255, 255}, color.RGBA{0, 0, 0, 255}
	im := image.NewRGBA(image.Rect(0, 0, 144*scale, 144*scale+40))
	// PIL's rectangle includes both corners
	rect := func(x0, y0, x1, y1 int, c color.RGBA) {
		draw.Draw(im, image.Rect(x0, y0, x1+1, y1+1), image.NewUniform(c), image.Point{}, draw.Src)
	}
	draw.Draw(im, im.Bounds(), image.NewUniform(white), image.Point{}, draw.Src)
	for _, s := range spots {
		if s.err != nil {
			return s.err
		}
		col := color.RGBA{120, 120, 120, 255}
		none := math.IsNaN(s.w.Lo)
		if !none {
			// green = room long, red = little room long
			room := math.Max(0, math.Min(1, (s.w.Hi-1)/worst))
			col = color.RGBA{uint8(int(255 * (1 - room))), uint8(int(200 * room)), 40, 255}
		}
		x0, y0 := s.x*scale-2*scale, (144-s.y)*scale-2*scale
		rect(x0, y0, x0+4*scale-1, y0+4*scale-1, col)
		if !none && s.x%12 == 2 && s.y%12 == 2 {
			font.Draw(im, x0+1, y0+3, py.F("+%.0f", 100*(s.w.Hi-1)), white, 1)
			font.Draw(im, x0+1, y0+13, py.F("-%.0f", 100*(1-s.w.Lo)), white, 1)
		}
	}
	cx, cy := cell.Center[0], cell.Center[1]
	rect(int(cx*scale-10*scale), int((144-cy)*scale-3), int(cx*scale+10*scale), int((144-cy)*scale+3), black)
	font.Draw(im, 6, 144*scale+7, goal+": % faster (top) / slower (bottom) than a center hit that still goes in. Red = little room long. Grey = no way in.", black, 1)
	font.Draw(im, 6, 144*scale+23, fmt.Sprintf("audience at the bottom; launch %s deg; drag + backspin lift (Flight)", py.F("%.0f", angle)), black, 1)
	if err := save(out, im); err != nil {
		return err
	}
	fmt.Println(out)
	return nil
}

func save(path string, im image.Image) error {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
		return errors.New("unknown file extension: " + ext + " (.png or .jpg)")
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if ext == ".png" {
		err = png.Encode(f, im)
	} else {
		err = jpeg.Encode(f, im, &jpeg.Options{Quality: 75})
	}
	return errors.Join(err, f.Close())
}
