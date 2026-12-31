package shottable

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"biobuzz/internal/repo"
	fg "biobuzz/internal/tools/fieldgeometry"
	"biobuzz/internal/tools/fieldgeometry/py"
)

func gridFile() string {
	return filepath.FromSlash(repo.Path(repo.TeamCode, "Systems", "Flywheel", "ShotLaunchGrid.java"))
}

// every (angle, distance), spread over the cores, same order back. exit NaN = exitZ(angle)
func allEdges(m *fg.Model, angs []float64, exit float64) ([][][4]float64, error) {
	out := make([][][4]float64, len(angs))
	errs := make([]error, len(angs)*len(dists))
	var wg sync.WaitGroup
	slots := make(chan struct{}, runtime.NumCPU())
	for i, a := range angs {
		out[i] = make([][4]float64, len(dists))
		x := exit
		if math.IsNaN(x) {
			x = exitZ(a)
		}
		for k, d := range dists {
			slots <- struct{}{}
			wg.Go(func() {
				defer func() { <-slots }()
				out[i][k], errs[i*len(dists)+k] = edges(m, a, x, d)
			})
		}
	}
	wg.Wait()
	return out, errors.Join(errs...)
}

func number(x float64) string {
	if math.IsNaN(x) {
		return "Double.NaN"
	}
	return py.F("%.1f", x)
}

var angleMin = regexp.MustCompile(`ANGLE_MIN = ([0-9.]+)`)

// the flattest hood the file has
func lowest() float64 {
	src, _ := os.ReadFile(gridFile())
	if at := angleMin.FindSubmatch(src); at != nil {
		if v, err := strconv.ParseFloat(string(at[1]), 64); err == nil {
			return v
		}
	}
	return 58
}

// from: the flattest hood, NaN = the one it has now
func writeGrid(m *fg.Model, from float64) error {
	if math.IsNaN(from) {
		from = lowest()
	}
	angles = span(from, steepest, 1)
	all, err := allEdges(m, angles, math.NaN())
	if err != nil {
		return err
	}
	var rows []string
	for i, a := range angles {
		var java, shown []string
		for _, c := range all[i] {
			java = append(java, "{"+number(c[0])+", "+number(c[1])+", "+number(c[2])+"}")
			if math.IsNaN(c[1]) {
				shown = append(shown, "-")
			} else {
				shown = append(shown, py.F("%.0f", c[0])+"/"+py.F("%.0f", c[1])+"/"+py.F("%.0f", c[2]))
			}
		}
		rows = append(rows, "            {"+strings.Join(java, ", ")+"},")
		fmt.Printf("%.0f: %s\n", a, strings.Join(shown, " "))
	}
	text := []string{"package org.firstinspires.ftc.teamcode.Systems.Flywheel;", "",
		"//made by: bb shot-table grid. dont edit",
		"//[angle][distance][aim, lo, hi] launch speed in in/s, straight on",
		"public final class ShotLaunchGrid {", "",
		fmt.Sprintf("    public static final double ANGLE_MIN = %.1f, ANGLE_STEP = 1.0, DISTANCE_MIN = %.1f, DISTANCE_STEP = 3.0;", angles[0], dists[0]), "",
		"    public static final double[][][] LAUNCH = {"}
	text = append(text, rows...)
	text = append(text, "    };", "", "    private ShotLaunchGrid() {}", "}", "")
	if err := os.WriteFile(gridFile(), []byte(strings.Join(text, "\n")), 0o644); err != nil {
		return err
	}
	fmt.Println("wrote " + gridFile())
	return nil
}

var gridNumber = regexp.MustCompile(`Double\.NaN|[0-9]+\.[0-9]+`)

// [angle][distance][aim, lo, hi]
func readGrid() ([][][3]float64, error) {
	path := gridFile()
	src, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf(`no %s: run "bb shot-table grid" first`, path)
	}
	if err != nil {
		return nil, err
	}
	_, body, ok := strings.Cut(string(src), "LAUNCH = {")
	body, _, ok2 := strings.Cut(body, "private ShotLaunchGrid")
	if !ok || !ok2 {
		return nil, fmt.Errorf("%s: no LAUNCH table: run grid again", path)
	}
	angles = span(lowest(), steepest, 1)
	var v []float64
	for _, x := range gridNumber.FindAllString(body, -1) {
		f := math.NaN()
		if x != "Double.NaN" {
			if f, err = strconv.ParseFloat(x, 64); err != nil {
				return nil, err
			}
		}
		v = append(v, f)
	}
	if want := len(angles) * len(dists) * 3; len(v) != want {
		return nil, fmt.Errorf("%s has %d numbers, not the expected %d: run grid again", path, len(v), want)
	}
	out := make([][][3]float64, len(angles))
	for i := range out {
		for k := range dists {
			out[i] = append(out[i], [3]float64(v[(i*len(dists)+k)*3:]))
		}
	}
	return out, nil
}
