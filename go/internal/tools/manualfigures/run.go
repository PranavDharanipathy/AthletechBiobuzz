// Package manualfigures pulls every figure out of the Competition Manual PDF (was tools/manual_figures.py).
package manualfigures

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"biobuzz/internal/cli"
	"biobuzz/internal/repo"
	"biobuzz/internal/tools/fieldgeometry/font"
)

func init() {
	cli.Register("manual-figures", "every figure of the Competition Manual PDF as PNGs + labeled contact sheets", Run)
}

const usage = `Pull every figure out of the Competition Manual PDF (no PDF library needed) so they can be looked at locally.

  bb manual-figures MANUAL.pdf [OUT]      OUT defaults to tuning-data/manual-figures (git-ignored)

Writes obj<NNNNN>_<w>x<h>.png per image plus sheet<NN>.png contact sheets labeled with the object number. The HIVE / CELL
figures of TU09 were objects 634 (Fig 9-7), 640 (9-8), 644 (9-9), 646 (9-10), 651 (9-11), 655 (FLOWER), 676 (AprilTags);
other versions renumber them, so find them on the sheets. Get the PDF from https://ftc-resources.firstinspires.org/ftc/game/manual.
`

// Run is `bb manual-figures MANUAL.pdf [OUT]`
func Run(argv []string) int {
	if len(argv) < 1 {
		fmt.Fprint(os.Stderr, usage, "\n")
		return 1
	}
	out := ""
	if len(argv) > 1 {
		out = argv[1]
	} else {
		out = filepath.FromSlash(repo.Path("tuning-data", "manual-figures"))
	}
	count, err := extract(argv[0], out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("%d figures -> %s\n", count, out)
	return 0
}

func parallel(n int, f func(int)) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, min(runtime.NumCPU(), 8))
	for i := range n {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			f(i)
		})
	}
	wg.Wait()
}

func save(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	// only looked at locally: the default level takes 4x the time for a little less disk
	err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(w, img)
	return errors.Join(err, w.Flush(), f.Close())
}

func extract(pdf, out string) (int, error) {
	data, err := os.ReadFile(pdf)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return 0, err
	}
	objects := images(data)
	// an updated PDF can hold one object twice: same name, one worker, the later good one wins
	groups := [][]int{}
	group := map[string]int{}
	names := make([]string, len(objects))
	for i, o := range objects {
		names[i] = fmt.Sprintf("obj%05d_%dx%d.png", o.number, o.w, o.h)
		g, seen := group[names[i]]
		if !seen {
			g = len(groups)
			group[names[i]] = g
			groups = append(groups, nil)
		}
		groups[g] = append(groups[g], i)
	}
	// only a thumbnail is kept, so a big manual doesn't eat the RAM
	thumbs := make([]*image.RGBA, len(groups))
	ok := make([]bool, len(objects))
	broken := make([]string, len(objects))
	errs := make([]error, len(groups))
	parallel(len(groups), func(g int) {
		var img *image.RGBA
		for _, i := range groups[g] {
			next, err := decode(objects[i])
			if err == nil {
				img, ok[i] = next, true
			} else if errors.Is(err, errBroken) {
				broken[i] = fmt.Sprintf("%s: %v, skipped", names[i], err)
			}
		}
		if img == nil {
			return
		}
		errs[g] = save(filepath.Join(out, names[groups[g][0]]), img)
		w, h := thumbSize(img.Rect.Dx(), img.Rect.Dy(), 296, 210)
		thumbs[g] = resize(img, w, h)
	})
	if err := errors.Join(errs...); err != nil {
		return 0, err
	}
	for _, b := range broken {
		if b != "" {
			fmt.Fprintln(os.Stderr, b)
		}
	}
	var shown []string
	for i := range objects {
		if ok[i] {
			shown = append(shown, names[i])
		}
	}
	red := color.RGBA{255, 0, 0, 255}
	sheets := (len(shown) + 23) / 24
	errs = make([]error, sheets)
	parallel(sheets, func(s int) {
		sheet := image.NewRGBA(image.Rect(0, 0, 6*300, 4*240))
		draw.Draw(sheet, sheet.Bounds(), image.White, image.Point{}, draw.Src)
		for i, n := range shown[s*24 : min(len(shown), s*24+24)] {
			im := thumbs[group[n]]
			x, y := (i%6)*300, (i/6)*240
			draw.Draw(sheet, im.Bounds().Add(image.Pt(x, y+26)), im, image.Point{}, draw.Src)
			font.Draw(sheet, x+2, y+4, n[3:8], red, 3)
		}
		errs[s] = save(filepath.Join(out, fmt.Sprintf("sheet%02d.png", s)), sheet)
	})
	return len(shown), errors.Join(errs...)
}
