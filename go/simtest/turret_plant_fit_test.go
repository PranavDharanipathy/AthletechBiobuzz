package simtest

import (
	"math"
	"testing"

	"biobuzz/jrt"
	"biobuzz/sim"
)

// fits sudoxE's turret top speed, acceleration, coast, time constant and dead time (never measured: TurretPlants carried the old
// robot's) by replaying logged volts through CrServoTurret from still starts and matching the logged encoder. TURRET_PLANT_FIT=1
type TurretPlantFit struct{}

func NewTurretPlantFit() *TurretPlantFit { return &TurretPlantFit{} }

var (
	// today's turret only (06-12 04:46 Autotuner: 151 deg/s per V; the 06-10 WIPTests 23:00/23:25/23:45 were the 126 deg/s turret),
	// each with the ticks/deg its degrees were logged at
	TurretPlantFit_RUNS                 = []string{"20280612-052712-WIPTest"}
	TurretPlantFit_RUN_TICKS_PER_DEGREE = []float64{44.8}
)

const (
	TurretPlantFit_H      float64 = 0.001
	TurretPlantFit_WINDOW float64 = 1.0
)

// rows: t, position deg, volts, robot omega deg/s
func TurretPlantFit_windows() *jrt.List[[][]float64] {
	out := jrt.NewArrayList[[][]float64]()
	for run := range TurretPlantFit_RUNS {
		name := TurretPlantFit_RUNS[run]
		runTpd := TurretPlantFit_RUN_TICKS_PER_DEGREE[run]
		dir := jrt.NewFile_String("../logs/RobotLog/" + jrt.Str(name))
		names := jrt.NewArrayList[string]()
		for line := range jrt.Files_readAllLines(jrt.NewFile_File_String(dir, "channels.tsv").ToPath(), jrt.StandardCharsets_UTF_8).All() {
			p := jrt.String_split_String(line, "\t")
			if !jrt.String_equals_String(p[0], "index") && len(p) > 2 {
				names.Add(jrt.Str(p[1]) + "." + jrt.Str(p[2]))
			}
		}
		n := names.Size()
		col := []int32{jrt.List_indexOf(names, "time.t"), jrt.List_indexOf(names, "turret.position"), jrt.List_indexOf(names, "turret.volts"), jrt.List_indexOf(names, "pose.omega"), jrt.List_indexOf(names, "turret.raw_velocity"), jrt.List_indexOf(names, "turret.encoder_frozen")}
		data := jrt.ByteBuffer_wrap(sim.Csv_readBytes(jrt.NewFile_File_String(dir, "frames.bin").ToPath())).Order(jrt.ByteOrder_LITTLE_ENDIAN)
		rows := data.Capacity() / (8 * n)
		all := array2[float64](rows, 6)
		for r := range rows {
			for k := range 6 {
				if col[k] < 0 {
					all[r][k] = 0
				} else {
					all[r][k] = data.GetDouble(r*n*8 + 8*col[k])
				}
			}
		}
		var r int32
		for r < rows {
			still := math.Abs(all[r][4]) < 3 && math.Abs(all[r][2]) < 0.05 && all[r][5] == 0 // exact ok: 0/1 flag
			if !still {
				r++
				continue
			}
			e := r
			peak := 0.0
			ok := true
			for e < rows && all[e][0]-all[r][0] < TurretPlantFit_WINDOW {
				ok = jrt.Double_isFinite(all[e][1]) && jrt.Double_isFinite(all[e][2]) && all[e][5] == 0 && ok // exact ok: 0/1 flag
				peak = fmax(peak, math.Abs(all[e][4]))
				e++
			}
			if ok && peak > 60 && e < rows {
				w := make([][]float64, e-r)
				for k := r; k < e; k++ {
					w[k-r] = []float64{all[k][0] - all[r][0], all[k][1], all[k][2], all[k][3], runTpd}
				}
				out.Add(w)
				r = e
			} else {
				r++
			}
		}
	}
	return out
}

// {maxSpeed deg/s, maxAccel deg/s^2, coast deg/s^2, tau s, dead s, robot coupling -1/0/1}
func TurretPlantFit_cost(q []float64, ws *jrt.List[[][]float64]) float64 {
	// plant numbers in degrees at TurretPlants.FIT_TICKS_PER_DEGREE; logged degrees at their run's ticks/deg
	tpd, sum := TurretPlants_FIT_TICKS_PER_DEGREE, 0.0
	var count int32
	for w := range ws.All() {
		p := sim.NewCrServoTurret_Params_double_double_double_double_double_double_double_double(TurretPlants_GAIN, q[3], q[4], TurretPlants_KINETIC, TurretPlants_BREAKAWAY, 0, q[0]*tpd, q[1]*tpd)
		p.StartDelay = fmax(q[4], TurretPlants_START_DELAY)
		p.CoastDecel = q[2] * tpd
		p.NeutralDecel = q[2] * tpd
		t := sim.NewCrServoTurret(p, 1)
		logTpd := w[0][4]
		t.Place_double(w[0][1] * logTpd)
		now := 0.0
		for k := range w {
			t.Command(w[k][0], w[k][2], w[k][2])
			alpha := 0.0
			if k > 0 && w[k][0] > w[k-1][0] {
				alpha = (w[k][3] - w[k-1][3]) / (w[k][0] - w[k-1][0])
			}
			t.SetRobotAcceleration(q[5] * alpha * tpd)
			var until float64
			if k+1 < len(w) {
				until = w[k+1][0]
			} else {
				until = w[k][0] + 0.04
			}
			for now < until {
				t.Step(now, TurretPlantFit_H)
				now += TurretPlantFit_H
			}
			if k+1 < len(w) {
				e := t.Position()/logTpd - w[k+1][1]
				sum += e * e
				count++
			}
		}
	}
	return math.Sqrt(sum / float64(count))
}

func (tpf *TurretPlantFit) Fit() {
	jrt.Assume_assumeTrue_String_boolean("set TURRET_PLANT_FIT=1", "1" == jrt.System_getenv_String("TURRET_PLANT_FIT"))
	ws := TurretPlantFit_windows()
	tpdOld := TurretPlants_MAX_SPEED / 44.4444
	_ = tpdOld
	q := []float64{TurretPlants_MAX_SPEED / 44.4444, TurretPlants_MAX_ACCELERATION / 44.4444, TurretPlants_COAST_DECELERATION / 44.4444, TurretPlants_TIME_CONSTANT, TurretPlants_DEAD_TIME, 0}
	v := q[0]
	v2 := q[1]
	v3 := q[2]
	v4 := q[3]
	v5 := q[4]
	jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "PLANTFIT %d windows; TurretPlants now: speed %.0f accel %.0f coast %.0f tau %.3f dead %.3f -> rms %.2f deg%n", ws.Size(), v, v2, v3, v4, v5, TurretPlantFit_cost(q, ws))
	for _, c := range []float64{-1, 1} {
		r := jrt.Array_clone(q)
		r[5] = c
		jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "PLANTFIT robot coupling %+.0f: rms %.2f deg%n", c, TurretPlantFit_cost(r, ws))
	}
	steps := [][]float64{{60, 20}, {400, 100}, {300, 80}, {0.02, 0.005}, {0.02, 0.005}}
	best := TurretPlantFit_cost(q, ws)
	for _, coupling := range []float64{0, -1, 1} {
		r := jrt.Array_clone(q)
		r[5] = coupling
		b := TurretPlantFit_cost(r, ws)
		for round := range int32(4) {
			for k := range int32(5) {
				step := steps[k][0] / float64(jrt.Shl_int(1, round))
				moved := true
				for moved {
					moved = false
					for _, dir := range []float64{1, -1} {
						s := jrt.Array_clone(r)
						s[k] = fmax(either(k >= 3, 0.001, 10), s[k]+dir*step)
						c := TurretPlantFit_cost(s, ws)
						if c < b-1e-4 {
							b = c
							r = s
							moved = true
						}
					}
				}
			}
		}
		jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "PLANTFIT coupling %+.0f fitted: speed %.0f deg/s, accel %.0f deg/s^2, coast %.0f deg/s^2, tau %.3f s, dead %.3f s -> rms %.2f deg (was %.2f)%n", coupling, r[0], r[1], r[2], r[3], r[4], b, best)
	}
}

func runTurretPlantFit(t *testing.T, name string, test func(*TurretPlantFit)) {
	t.Helper()
	jrt.RunTest(t, "TurretPlantFit."+name, func(r *jrt.TestRun) {
		c := NewTurretPlantFit()
		r.Test(func() { test(c) })
	})
}

func TestTurretPlantFit_fit(t *testing.T) { runTurretPlantFit(t, "fit", (*TurretPlantFit).Fit) }
