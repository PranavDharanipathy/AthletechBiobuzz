package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// TURRET_RINGING=1 ./bb test TurretMovingFit: the sudoxE turret's response WHILE MOVING (braking, reversing), which
// TurretPlants' still-start fit never saw. Windows of 0.3 s from every loop where the turret moved >= 60 deg/s: the plant starts at the
// logged position and speed, gets the logged volts at the logged times, and is scored on where it is at each later logged loop
type TurretMovingFit struct{}

func NewTurretMovingFit() *TurretMovingFit { return &TurretMovingFit{} }

var TurretMovingFit_RUNS = []string{"../logs/RobotLog/20280611-191533-BlueTeleOp", "../logs/RobotLog/20280611-181944-EasyBlueTeleOp"}

const (
	TurretMovingFit_H      float64 = 0.0005
	TurretMovingFit_WINDOW float64 = 0.3
)

var (
	TurretMovingFit_MAX_SPIN       = 1e9
	TurretMovingFit_CONSTANT_SPEED bool
)

type TurretMovingFit_Run struct {
	T, Pos, Vel, Volts, Omega []float64
	Rows                      int32
}

func NewTurretMovingFit_Run() *TurretMovingFit_Run { return &TurretMovingFit_Run{} }

func TurretMovingFit_read(path string) *TurretMovingFit_Run {
	dir := jrt.NewFile_String(path)
	names := jrt.NewArrayList[string]()
	for line := range jrt.Files_readAllLines(jrt.NewFile_File_String(dir, "channels.tsv").ToPath(), jrt.StandardCharsets_UTF_8).All() {
		p := jrt.String_split_String(line, "\t")
		if !jrt.String_equals_String(p[0], "index") {
			names.Add(jrt.Str(p[1]) + "." + jrt.Str(p[2]))
		}
	}
	n := names.Size()
	ti := jrt.List_indexOf(names, "time.t")
	pi := jrt.List_indexOf(names, "turret.position")
	vi := jrt.List_indexOf(names, "turret.raw_velocity")
	ui, oi := jrt.List_indexOf(names, "turret.volts"), jrt.List_indexOf(names, "pose.omega")
	d := jrt.ByteBuffer_wrap(sim.Csv_readBytes(jrt.NewFile_File_String(dir, "frames.bin").ToPath())).Order(jrt.ByteOrder_LITTLE_ENDIAN)
	r := NewTurretMovingFit_Run()
	r.Rows = d.Capacity() / (8 * n)
	r.T = make([]float64, r.Rows)
	r.Pos = make([]float64, r.Rows)
	r.Vel = make([]float64, r.Rows)
	r.Volts = make([]float64, r.Rows)
	r.Omega = make([]float64, r.Rows)
	for k := int32(0); k < r.Rows; k++ {
		b := k * n * 8
		r.T[k] = d.GetDouble(b + 8*ti)
		r.Pos[k] = d.GetDouble(b + 8*pi)
		r.Vel[k] = d.GetDouble(b + 8*vi)
		r.Volts[k] = d.GetDouble(b + 8*ui)
		r.Omega[k] = d.GetDouble(b + 8*oi)
	}
	return r
}

// rms deg over every window (each window scored at every logged loop inside it)
func TurretMovingFit_score(runs *jrt.List[*TurretMovingFit_Run], p *sim.CrServoTurret_Params) float64 {
	tpd, dir, sq := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE, robot.ShooterConstants_TURRET_AIM_DIRECTION, 0.0
	var n int32
	for r := range runs.All() {
		for a := int32(2); a < r.Rows-20; a += 2 {
			if math.Abs(r.Vel[a]) < 60 || math.Abs(r.Omega[a]) > TurretMovingFit_MAX_SPIN || !TurretMovingFit_finite(r.Pos[a]) || !TurretMovingFit_finite(r.Volts[a]) {
				continue
			}
			s := sim.NewCrServoTurret(p, 1)
			// the volts already on their way: the ones sent in the last dead time
			back := a
			for back > 0 && r.T[a]-r.T[back-1] < p.DeadTime {
				back--
			}
			s.Place_double_double_double(dir*r.Pos[a]*tpd, dir*r.Vel[a]*tpd, dir*r.Volts[max(0, back-1)])
			t := r.T[back]
			for k := back; k < a; k++ {
				s.Command(r.T[k], dir*r.Volts[k], dir*r.Volts[k])
			}
			t = r.T[a]
			bad := false
			for k := a; k < r.Rows-1 && r.T[k]-r.T[a] <= TurretMovingFit_WINDOW; k++ {
				if !TurretMovingFit_finite(r.Volts[k]) || r.T[k+1]-r.T[k] > 0.1 {
					bad = true
					break
				}
				s.Command(r.T[k], dir*r.Volts[k], dir*r.Volts[k])
				for t < r.T[k+1] {
					s.Step(t, TurretMovingFit_H)
					t += TurretMovingFit_H
				}
				var v float64
				if TurretMovingFit_CONSTANT_SPEED {
					v = r.Pos[a] + r.Vel[a]*(r.T[k+1]-r.T[a])
				} else {
					v = dir * s.Position() / tpd
				}
				e := v - r.Pos[k+1]
				sq += e * e
				n++
			}
			if bad {
				continue
			}
		}
	}
	return math.Sqrt(sq / float64(max(1, n)))
}

func TurretMovingFit_params(dead, tc, accel, coast float64) *sim.CrServoTurret_Params {
	// fitted from logs at 44.4444 ticks/deg (TurretPlants.FIT_TICKS_PER_DEGREE): the plant in ticks doesn't move with a recalibration
	tpd := TurretPlants_FIT_TICKS_PER_DEGREE
	p := sim.NewCrServoTurret_Params_double_double_double_double_double_double_double_double(TurretPlants_GAIN, tc, dead, TurretPlants_KINETIC, TurretPlants_BREAKAWAY, 0, TurretPlants_MAX_SPEED, accel*tpd)
	p.StartDelay = TurretPlants_START_DELAY
	p.Bends()
	p.CoastDecel = coast * tpd
	p.NeutralDecel = coast * tpd
	return p
}

func TurretMovingFit_finite(v float64) bool {
	return !(v != v) && !jrt.Double_isInfinite(v)
}

func (tmf *TurretMovingFit) Fit() {
	jrt.Assume_assumeTrue_String_boolean("set TURRET_RINGING=1", "1" == jrt.System_getenv_String("TURRET_RINGING"))
	runs := jrt.NewArrayList[*TurretMovingFit_Run]()
	for _, r := range TurretMovingFit_RUNS {
		runs.Add(TurretMovingFit_read(r))
	}
	if jrt.System_getenv_String("MAX_SPIN") != jrt.NullString {
		TurretMovingFit_MAX_SPIN = jrt.Double_parseDouble(jrt.System_getenv_String("MAX_SPIN"))
	} else {
		TurretMovingFit_MAX_SPIN = 1e9
	}
	TurretMovingFit_CONSTANT_SPEED = true
	jrt.System_out.Println_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "MOVING FIT: keeps its logged speed: rms %.2f deg (spin < %.0f deg/s)", TurretMovingFit_score(runs, TurretPlants_params_double_double(1, 1)), TurretMovingFit_MAX_SPIN))
	TurretMovingFit_CONSTANT_SPEED = false
	now := TurretMovingFit_score(runs, TurretPlants_params_double_double(1, 1))
	jrt.System_out.Println_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "MOVING FIT: TurretPlants as is (dead %.3f, tc %.3f, accel 1785, coast 1763): rms %.2f deg", TurretPlants_DEAD_TIME, TurretPlants_TIME_CONSTANT, now))
	best := jrt.Double_POSITIVE_INFINITY
	var arg []float64
	for _, dead := range []float64{0.024, 0.045, 0.06, 0.075, 0.09, 0.105, 0.12} {
		for _, tc := range []float64{0.03, 0.046, 0.07, 0.1} {
			for _, accel := range []float64{1200, 1785, 2500} {
				for _, coast := range []float64{900, 1763, 2600} {
					s := TurretMovingFit_score(runs, TurretMovingFit_params(dead, tc, accel, coast))
					if s < best {
						best = s
						arg = []float64{dead, tc, accel, coast}
					}
				}
			}
		}
	}
	jrt.System_out.Println_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "MOVING FIT: best dead %.3f tc %.3f accel %.0f coast %.0f: rms %.2f deg", arg[0], arg[1], arg[2], arg[3], best))
	for _, dead := range []float64{0.024, 0.045, 0.06, 0.075, 0.09, 0.105, 0.12} {
		jrt.System_out.Println_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "MOVING FIT:   dead %.3f (rest best): rms %.2f", dead, TurretMovingFit_score(runs, TurretMovingFit_params(dead, arg[1], arg[2], arg[3]))))
	}
}

func runTurretMovingFit(t *testing.T, name string, test func(*TurretMovingFit)) {
	t.Helper()
	jrt.RunTest(t, "TurretMovingFit."+name, func(r *jrt.TestRun) {
		c := NewTurretMovingFit()
		r.Test(func() { test(c) })
	})
}

func TestTurretMovingFit_fit(t *testing.T) { runTurretMovingFit(t, "fit", (*TurretMovingFit).Fit) }
