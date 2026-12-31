package fieldgeometry

import (
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"sync"

	"biobuzz/internal/cli"
	"biobuzz/internal/tools/fieldgeometry/py"
)

func init() {
	cli.Register("field", "CELL opening: speed window from a spot, map over the field, launch angle fit", Run)
}

const topUsage = "usage: bb field [-h] {fit-angle,window,map} ...\n"

const topHelp = topUsage + `
BIOBUZZ field geometry (Competition Manual TU09, section 9 figures; field CAD is the official version, +-1 in) and what the
CELL's pentagon opening does to a shot. Numbers and where each one comes from: docs/FIELD.md.

  bb field window X Y [--goal RED_SCORING] [--angle 72] [--exit-height 11.5]
        the speeds (as a ratio of the speed that hits the opening's center) that go in from turret position X, Y
  bb field map [--goal RED_SCORING] [-o map.png]
        the same over the field: how much faster / slower than a center hit still scores, and the approach angle
  bb field fit-angle
        the launch angle that best explains the flywheel table, drag-free and with drag + backspin lift

Frame: Pedro inches, (0,0) the audience-left corner, x toward blue, y away from the audience, z up from the tiles.

positional arguments:
  {fit-angle,window,map}
    fit-angle           launch angle that best explains the flywheel table,
                        drag-free and with physics

options:
  -h, --help            show this help message and exit
`

const windowUsage = `usage: bb field window [-h] [--goal GOAL] [--angle ANGLE]
                                [--exit-height EXIT_HEIGHT]
                                x y
`

const fitUsage = `usage: bb field fit-angle [-h] [--min MIN] [--max MAX] [--step STEP]
                                   [--wheel-radius WHEEL_RADIUS]
`

var parsers = map[string]*py.Parser{
	"window": {Prog: "bb field window", Usage: windowUsage, Help: windowUsage + `
positional arguments:
  x
  y

options:
  -h, --help            show this help message and exit
  --goal GOAL
  --angle ANGLE
  --exit-height EXIT_HEIGHT
`, Options: []py.Option{{Name: "--goal"}, {Name: "--angle", Float: true}, {Name: "--exit-height", Float: true}},
		Positionals: []py.Positional{{Name: "x", Float: true}, {Name: "y", Float: true}}},
	"map": {Prog: "bb field map", Usage: "usage: bb field map [-h] [--goal GOAL] [-o O]\n", Help: `usage: bb field map [-h] [--goal GOAL] [-o O]

options:
  -h, --help   show this help message and exit
  --goal GOAL
  -o O
`, Options: []py.Option{{Name: "--goal"}, {Name: "-o"}}},
	"fit-angle": {Prog: "bb field fit-angle", Usage: fitUsage, Help: fitUsage + `
options:
  -h, --help            show this help message and exit
  --min MIN
  --max MAX
  --step STEP
  --wheel-radius WHEEL_RADIUS
                        flywheel wheel radius, in (72 mm wheels; check the
                        CAD)
`, Options: []py.Option{{Name: "--min", Float: true}, {Name: "--max", Float: true}, {Name: "--step", Float: true}, {Name: "--wheel-radius", Float: true}}},
}

// Run is `bb field`
func Run(argv []string) int {
	top := &py.Parser{Prog: "bb field", Usage: topUsage, Help: topHelp,
		Positionals: []py.Positional{{Name: "cmd", Rest: true, Choices: []string{"fit-angle", "window", "map"}}}}
	t, code, ok := top.Parse(argv)
	if !ok {
		return code
	}
	cmd := t.Str["cmd"]
	a, code, ok := parsers[cmd].Parse(t.Rest)
	if !ok {
		return code
	}
	if extra := append(t.Extra, a.Extra...); len(extra) > 0 {
		return top.Error("unrecognized arguments: " + strings.Join(extra, " "))
	}
	m, err := Load()
	if err == nil {
		switch cmd {
		case "window":
			err = m.cmdWindow(a)
		case "map":
			err = m.cmdMap(a.S("--goal", "RED_SCORING"), a.S("-o", "cell_window_map.png"))
		default:
			err = m.cmdFitAngle(a.F("--min", 55), a.F("--max", 85), a.F("--step", 0.5), a.F("--wheel-radius", 1.42))
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func (m *Model) cmdWindow(a py.Args) error {
	goal := a.S("--goal", "RED_SCORING")
	cell, err := m.Cell(goal)
	if err != nil {
		return err
	}
	x, y := a.Float["x"], a.Float["y"]
	exit, angle := a.F("--exit-height", math.NaN()), a.F("--angle", math.NaN())
	if math.IsInf(angle, 0) {
		return errors.New("--angle has to be finite")
	}
	w, err := m.WindowAt(cell, x, y, exit, angle, PollenDiameter/2)
	if err != nil {
		return err
	}
	// a typed nan is a nan, not "from the Constants"
	if a.Has("--exit-height") && math.IsNaN(exit) || a.Has("--angle") && math.IsNaN(angle) {
		w.Lo, w.Hi, w.Speed = math.NaN(), math.NaN(), math.NaN()
	}
	d := py.Hypot(cell.Center[0]-x, cell.Center[1]-y)
	fmt.Printf("%s from (%s, %s): %s in away, %s deg off straight-on, center hit at %s in/s\n",
		goal, py.F("%.1f", x), py.F("%.1f", y), py.F("%.1f", d), py.F("%.0f", w.Approach), py.F("%.0f", w.Speed))
	fmt.Printf("goes in from %s%% slow to %s%% fast\n", py.F("%.1f", 100*(1-w.Lo)), py.F("%.1f", 100*(w.Hi-1)))
	_, rise, err := m.ShotConstants()
	if err != nil {
		return err
	}
	// the Python took --exit-height 0 / --angle 0 as not given here, but not in the window itself
	a0, _, err := m.ShotConstants()
	if err != nil {
		return err
	}
	if !a.Has("--exit-height") || exit == 0 {
		exit = cell.Center[2] - rise
	}
	if angle == 0 {
		angle = a0
	}
	for _, r := range []float64{w.Lo, 1, w.Hi} {
		c, ok, err := m.Crossing(cell, x, y, exit, angle, w.Speed*r)
		if err != nil {
			return err
		}
		if ok {
			fmt.Printf("  x%s crosses the opening %s in across, %s in up (peak 14, shoulders 7.61)\n", py.F("%.3f", r), py.F("%.1f", c.U), py.F("%.1f", c.H))
		}
	}
	return nil
}

// the launch angle that makes launch speed most nearly proportional to wheel speed over the flywheel table
func (m *Model) cmdFitAngle(lo, hi, step, wheel float64) error {
	ds, vs, err := m.FlywheelTable()
	if err != nil {
		return err
	}
	var rows []string
	for i := range min(len(ds), len(vs)) {
		rows = append(rows, fmt.Sprintf("%.0f in %.0f", ds[i], vs[i]))
	}
	fmt.Println("flywheel table: " + strings.Join(rows, ", "))
	if step == 0 || wheel == 0 {
		return errors.New("--step and --wheel-radius can't be 0")
	}
	count := (hi - lo) / step
	if math.IsNaN(count) || count > 1e5 {
		return errors.New("that's too many angles")
	}
	n := max(0, int(count)+1)
	for _, physics := range []bool{false, true} {
		type try struct {
			cv, angle, mean float64
			s               []float64
			err             error
		}
		tries := make([]try, n)
		var wg sync.WaitGroup
		slots := make(chan struct{}, runtime.NumCPU())
		for k := range n {
			slots <- struct{}{}
			wg.Go(func() {
				defer func() { <-slots }()
				t := &tries[k]
				t.angle = lo + float64(float64(k)*step)
				f, err := m.NewFlight(FlightOptions{Angle: t.angle, Exit: math.NaN(), Physics: &physics, NoTable: true})
				if err != nil {
					t.err = err
					return
				}
				s := make([]float64, len(ds))
				for i, d := range ds {
					s[i] = f.ExactSpeed(d, math.NaN())
					if math.IsNaN(s[i]) {
						return
					}
				}
				r := make([]float64, min(len(s), len(vs)))
				for i := range r {
					r[i] = s[i] / vs[i]
				}
				t.mean = py.Sum(r) / float64(len(r))
				var sq py.Adder
				for _, x := range r {
					sq.Add((x - t.mean) * (x - t.mean))
				}
				t.cv = math.Sqrt(sq.Value()/float64(len(r))) / t.mean
				t.s = s
			})
		}
		wg.Wait()
		var best *try
		for k := range tries {
			t := &tries[k]
			if t.err != nil {
				return t.err
			}
			if t.s != nil && (best == nil || t.cv < best.cv) {
				best = t
			}
		}
		if best == nil {
			name := "drag-free"
			if physics {
				name = "physics"
			}
			fmt.Println(name + ": no angle reaches every table distance")
			continue
		}
		kind := "drag-free"
		if physics {
			kind = "physics (drag, backspin lift)"
		}
		// surface speed of the wheel per wheel tick/s (the table is wheel ticks/s, 28 a turn)
		var pi float64 = math.Pi
		surface := 2 * pi * wheel / 28
		fmt.Printf("%s: best launch angle %s deg (launch speed / wheel speed spread %s%%); launch speed = %s in/s per tick/s = %s of the wheel surface\n",
			kind, py.F("%.1f", best.angle), py.F("%.2f", 100*best.cv), py.F("%.4f", best.mean), py.F("%.2f", best.mean/surface))
		speeds := make([]string, len(best.s))
		for i, x := range best.s {
			speeds[i] = fmt.Sprintf("%.0f", x)
		}
		fmt.Println("   launch speeds: " + strings.Join(speeds, ", "))
	}
	return nil
}
