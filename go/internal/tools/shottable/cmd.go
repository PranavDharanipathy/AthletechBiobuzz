// Package shottable is the distance -> wheel ticks/s table from geometry and its fit from counted bursts (was tools/shot_table.py).
package shottable

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"slices"
	"strings"
	"syscall"

	"biobuzz/internal/cli"
	fg "biobuzz/internal/tools/fieldgeometry"
	"biobuzz/internal/tools/fieldgeometry/py"
)

func init() {
	cli.Register("shot-table", "distance -> wheel speed table from geometry, fit from counted bursts, ShotLaunchGrid.java", Run)
}

const usage = `usage: bb shot-table [-h] [--angle ANGLE] [--angle-sd ANGLE_SD] [--exit EXIT]
                     [--eta ETA] [--angle-band ANGLE_BAND]
                     [--eta-band ETA_BAND]
                     {table,fit,next,grid} [file] [distance]
`

const help = usage + `
New shooter's distance -> WHEEL ticks/s table from geometry, and its fit from counted bursts (same rules as ShotTableFit.java).

  bb shot-table table                        starting table: launch angle unknown (58-76 deg), nothing counted
  bb shot-table table --angle 68 [--exit Z] [--eta 0.485] [--angle-band 4] [--eta-band 0.04]
  bb shot-table fit counts.csv [--angle A --angle-sd S]      counts.csv: distance,wheel,short,in,long (wheel = ticks/s at contact)
  bb shot-table next counts.csv DISTANCE [--angle A]         speed for the next burst there
  bb shot-table grid                         writes ShotLaunchGrid.java (angle x distance -> aim/lo/hi launch in/s)

Flight = bb field Flight (= BallFlight.java). eta = launch speed / wheel surface speed (rolling on a fixed hood = 0.5).
Nothing has been measured on the new shooter.

positional arguments:
  {table,fit,next,grid}
  file
  distance

options:
  -h, --help            show this help message and exit
  --angle ANGLE
  --angle-sd ANGLE_SD
  --exit EXIT
  --eta ETA
  --angle-band ANGLE_BAND
  --eta-band ETA_BAND
`

var parser = &py.Parser{Prog: "bb shot-table", Usage: usage, Help: help,
	Options: []py.Option{{Name: "--angle", Float: true}, {Name: "--angle-sd", Float: true}, {Name: "--exit", Float: true},
		{Name: "--eta", Float: true}, {Name: "--angle-band", Float: true}, {Name: "--eta-band", Float: true}},
	Positionals: []py.Positional{{Name: "cmd", Choices: []string{"table", "fit", "next", "grid"}},
		{Name: "file", Optional: true}, {Name: "distance", Optional: true, Float: true}}}

// Run is `bb shot-table`
func Run(argv []string) int {
	a, code, ok := parser.ParseAll(argv)
	if !ok {
		return code
	}
	if err := run(a); err != nil {
		var u usageError
		if errors.As(err, &u) {
			return parser.Error(string(u))
		}
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

type usageError string

func (e usageError) Error() string { return string(e) }

func javaLines(distances, wheel []float64) error {
	// never a NaN speed to paste into the robot code
	for i, x := range wheel {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return fmt.Errorf("no FLYWHEEL_ lines: no speed at %.0f in", distances[i])
		}
	}
	var d, w []string
	for _, x := range distances {
		d = append(d, py.F("%.1f", x))
	}
	for _, x := range wheel {
		w = append(w, py.F("%.1f", math.RoundToEven(x)+0))
	}
	fmt.Printf("FLYWHEEL_DISTANCES = new ArrayList<>(Arrays.asList(%s));\n", strings.Join(d, ", "))
	fmt.Printf("FLYWHEEL_VELOCITIES = new ArrayList<>(Arrays.asList(%s));\n", strings.Join(w, ", "))
	return nil
}

func angleTable(m *fg.Model, angle, exit, eta, angleBand, etaBand float64) error {
	for _, e := range []float64{eta - etaBand, eta, eta + etaBand} {
		if e == 0 {
			return errors.New("eta can't be 0 (--eta, --eta-band)")
		}
	}
	bandAngles := []float64{angle - angleBand, angle, angle + angleBand}
	all, err := allEdges(m, bandAngles, exit)
	if err != nil {
		return err
	}
	speed := func(c [4]float64, eta float64) float64 { return 0.5 * (c[1] + c[2]) / (surf * eta) }
	mid := all[1]
	shownExit := exit
	if math.IsNaN(shownExit) {
		shownExit = exitZ(angle)
	}
	fmt.Printf("angle %s exit %s in eta %s\n  in  wheel  band(angle+-%s, eta+-%s)  window      entry deg\n",
		py.F("%.1f", angle), py.F("%.1f", shownExit), py.F("%.3f", eta), py.F("%.0f", angleBand), py.F("%.2f", etaBand))
	var speeds []float64
	for k, d := range dists {
		speeds = append(speeds, speed(mid[k], eta))
		var others []float64
		for i := range bandAngles {
			for _, e := range []float64{eta - etaBand, eta, eta + etaBand} {
				if !math.IsNaN(all[i][k][1]) {
					others = append(others, speed(all[i][k], e))
				}
			}
		}
		if math.IsNaN(mid[k][1]) {
			fmt.Printf("%4.0f  no shot goes in\n", d)
			continue
		}
		fmt.Printf("%4.0f %s  %s..%s   %s..%s   %s\n", d, py.F("%6.0f", speed(mid[k], eta)), py.F("%5.0f", slices.Min(others)), py.F("%5.0f", slices.Max(others)),
			py.F("%4.0f", mid[k][1]/(surf*eta)), py.F("%4.0f", mid[k][2]/(surf*eta)), py.F("%+4.0f", mid[k][3]))
	}
	return javaLines(dists, speeds)
}

var countColumns = []string{"distance", "wheel", "short", "in", "long"}

// Python's repr of the exception it would have raised
func readError(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		var no syscall.Errno
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return "FileNotFoundError(2, 'No such file or directory')"
		case errors.Is(err, fs.ErrPermission) || isDir(pe.Path):
			return "PermissionError(13, 'Permission denied')"
		case errors.As(pe.Err, &no):
			return fmt.Sprintf("OSError(%d, %s)", int(no), py.Quote(no.Error()))
		}
		return "OSError(" + py.Quote(pe.Err.Error()) + ")"
	}
	return err.Error()
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func counts(path string) ([][5]float64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// Excel puts a BOM on; the Python then didn't find "distance"
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	// a lone \r ends a line too
	data = bytes.ReplaceAll(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n"))
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	header, err := r.Read()
	if err == io.EOF {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ValueError(%s)", py.Quote(err.Error()))
	}
	at := map[string]int{}
	for i, h := range header {
		at[h] = i
	}
	var rows [][5]float64
	for {
		rec, err := r.Read()
		if err == io.EOF {
			return rows, nil
		}
		if err != nil {
			return nil, fmt.Errorf("ValueError(%s)", py.Quote(err.Error()))
		}
		var row [5]float64
		for k, name := range countColumns {
			i, ok := at[name]
			if !ok {
				return nil, fmt.Errorf("KeyError(%s)", py.Quote(name))
			}
			if i >= len(rec) {
				return nil, errors.New(`TypeError("float() argument must be a string or a real number, not 'NoneType'")`)
			}
			if row[k], err = py.ParseFloat(rec[i]); err != nil {
				return nil, fmt.Errorf("ValueError(%s)", py.Quote(err.Error()))
			}
		}
		rows = append(rows, row)
	}
}

func run(a py.Args) error {
	cmd := a.Str["cmd"]
	angle := a.F("--angle", math.NaN())
	if cmd == "grid" || cmd == "table" && a.Has("--angle") {
		m, err := fg.Load()
		if err != nil {
			return err
		}
		if cmd == "grid" {
			from := math.NaN()
			if a.Has("file") {
				if from, err = py.ParseFloat(a.Str["file"]); err != nil || !(from >= 45 && from <= 70 && from == math.Trunc(from)) {
					return usageError("grid takes the flattest hood in whole degrees, 45 to 70")
				}
			}
			return writeGrid(m, from)
		}
		return angleTable(m, angle, a.F("--exit", math.NaN()), a.F("--eta", etaPrior), a.F("--angle-band", 4), a.F("--eta-band", 0.04))
	}
	if cmd != "table" && (!a.Has("file") || (cmd == "next" && !a.Has("distance"))) {
		need := "counts.csv"
		if cmd == "next" {
			need = "counts.csv DISTANCE"
		}
		return usageError(cmd + " needs " + need)
	}
	if a.Has("--angle") && a.F("--angle-sd", cadSD) == 0 {
		return errors.New("--angle-sd can't be 0")
	}
	if cmd == "next" && math.IsNaN(a.Float["distance"]) {
		return errors.New("the distance is not a number")
	}
	fit, err := NewFit(angle, a.F("--angle-sd", cadSD))
	if err != nil {
		return err
	}
	if cmd != "table" {
		rows, err := counts(a.Str["file"])
		if err != nil {
			return fmt.Errorf("cannot read %s (%s). It needs the header distance,wheel,short,in,long", a.Str["file"], readError(err))
		}
		for _, r := range rows {
			d, w, s, i, l := r[0], r[1], r[2], r[3], r[4]
			if !(31.5 <= d && d <= 73.5 && w > 0 && min(s, i, l) >= 0) {
				return fmt.Errorf("bad row: distance %s wheel %s counts %s/%s/%s", py.Repr(d), py.Repr(w), py.Repr(s), py.Repr(i), py.Repr(l))
			}
			fit.Add(d, w, s, i, l)
		}
		ang, angSD, eta, etaSD := fit.Mean()
		fmt.Printf("launch angle %s +- %s deg, eta %s +- %s\n", py.F("%.1f", ang), py.F("%.1f", angSD), py.F("%.3f", eta), py.F("%.3f", etaSD))
	}
	list := dists
	if cmd == "next" {
		list = []float64{a.Float["distance"]}
	}
	var speeds []float64
	for _, d := range list {
		v, sd, half := fit.At(d)
		speeds = append(speeds, v)
		fmt.Printf("%s in %s  sd %s (%s%%)  window +-%s\n", py.F("%5.1f", d), py.F("%6.0f", v), py.F("%3.0f", sd*v), py.F("%.1f", 100*sd), py.F("%.0f", half*v))
	}
	if cmd != "next" {
		return javaLines(dists, speeds)
	}
	return nil
}
