// Package fieldgeometry is the field and the ball in the air (was tools/field_geometry.py, docs/FIELD.md).
package fieldgeometry

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"biobuzz/internal/repo"
	"biobuzz/internal/tools/fieldgeometry/py"
)

const (
	G              = 386.09
	PollenDiameter = 2.8
	HiveTiltDeg    = 30.0 // Fig 9-10
	OpeningBottomZ = 53.5 // Fig 9-10
)

// the opening looking into the CELL (Fig 9-11)
var Pentagon = [][2]float64{{-10, 0}, {10, 0}, {10, 7.61}, {0, 14}, {-10, 7.61}}

// vars so the sums round like Python's, not like Go's exact constants
var (
	bottomZ   float64 = OpeningBottomZ
	aimHeight float64 = 7.61 // the aim point: top middle of the pentagon's rectangle, under the roof

	tilt = py.Radians(HiveTiltDeg)
	AimZ = bottomZ + float64(aimHeight*math.Cos(tilt))
)

var Sides = []string{"RED_SCORING", "RED_AUDIENCE", "BLUE_SCORING", "BLUE_AUDIENCE"}

// Model is ShooterConstants + FieldConstants as they were at Load
type Model struct {
	Shooter, field string
	mu             sync.Mutex
	flights        map[[2]float64]*Flight
}

func ConstantsFile(name string) string {
	return filepath.FromSlash(repo.Path(repo.TeamCode, "Constants", name))
}

func Load() (*Model, error) {
	s, err := os.ReadFile(ConstantsFile("ShooterConstants.java"))
	if err != nil {
		return nil, err
	}
	f, err := os.ReadFile(ConstantsFile("FieldConstants.java"))
	if err != nil {
		return nil, err
	}
	return New(string(s), string(f)), nil
}

// New is Load on the text of ShooterConstants and FieldConstants
func New(shooter, field string) *Model {
	return &Model{Shooter: shooter, field: field, flights: map[[2]float64]*Flight{}}
}

var patterns sync.Map

func pattern(expr string) *regexp.Regexp {
	if r, ok := patterns.Load(expr); ok {
		return r.(*regexp.Regexp)
	}
	r := regexp.MustCompile(expr)
	patterns.Store(expr, r)
	return r
}

func find(src, expr, what string) (float64, error) {
	m := pattern(expr).FindStringSubmatch(src)
	if m == nil {
		return 0, fmt.Errorf("no %s in the Constants", what)
	}
	return py.ParseFloat(m[1])
}

// Constant is a ShooterConstants number (true/false = 1/0), def if it isn't there
func (m *Model) Constant(name string, def float64) (float64, error) {
	g := pattern(`\b` + regexp.QuoteMeta(name) + `\s*=\s*([-0-9.eE]+|true|false)`).FindStringSubmatch(m.Shooter)
	switch {
	case g == nil:
		return def, nil
	case g[1] == "true":
		return 1, nil
	case g[1] == "false":
		return 0, nil
	}
	return py.ParseFloat(g[1])
}

// launch angle (deg) and aim height above the exit
func (m *Model) ShotConstants() (angle, rise float64, err error) {
	angle, err = find(m.Shooter, `SHOT_LAUNCH_ANGLE_DEGREES\s*=\s*([0-9.]+)`, "SHOT_LAUNCH_ANGLE_DEGREES")
	if err != nil {
		return
	}
	rise, err = find(m.Shooter, `SHOT_RISE_INCHES\s*=\s*([0-9.]+)`, "SHOT_RISE_INCHES")
	return
}

func (m *Model) Goals() (map[string][2]float64, error) {
	out := map[string][2]float64{}
	for _, side := range Sides {
		color, cell, _ := strings.Cut(side, "_")
		var p [2]float64
		for k, axis := range []string{"X", "Y"} {
			name := color + "_GOAL_" + cell + "_" + axis
			v, err := find(m.field, name+`\s*=\s*([-0-9.]+)`, name)
			if err != nil {
				return nil, err
			}
			p[k] = v
		}
		out[side] = p
	}
	return out, nil
}

func (m *Model) Cell(name string) (*Cell, error) {
	g, err := m.Goals()
	if err != nil {
		return nil, err
	}
	p, ok := g[name]
	if !ok {
		return nil, errors.New("no goal " + py.Quote(name) + " (" + strings.Join(Sides, ", ") + ")")
	}
	return NewCell(name, p[0], p[1]), nil
}

// distances and wheel ticks/s
func (m *Model) FlywheelTable() (ds, vs []float64, err error) {
	list := func(name string) ([]float64, error) {
		g := pattern(name + `\s*=\s*new ArrayList<>\(Arrays\.asList\(([^)]*)\)\)`).FindStringSubmatch(m.Shooter)
		if g == nil {
			return nil, errors.New("no " + name + " in ShooterConstants")
		}
		var out []float64
		for _, x := range strings.Split(g[1], ",") {
			v, err := py.ParseFloat(x)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	}
	if ds, err = list("FLYWHEEL_DISTANCES"); err != nil {
		return
	}
	vs, err = list("FLYWHEEL_VELOCITIES")
	return
}
