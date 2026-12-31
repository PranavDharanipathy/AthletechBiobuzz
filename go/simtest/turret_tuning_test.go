package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// TURRET_TUNE=1 ./bb test TurretTuning: main's aim from real matches (Sim/out/turret-traces, bb turret-fit export) through the turret controller on the measured turret model, a stickier one and the one fitted from the logs
type TurretTuning struct{}

func NewTurretTuning() *TurretTuning { return &TurretTuning{} }

const TurretTuning_H float64 = 0.001

var TurretTuning_KNOBS = []string{"kpFar", "kpClose", "kiFar", "kiClose", "kdFar", "kdClose", "velFilter", "dFilter", "kHold", "deadband", "maxI", "stribeck"}

var TurretTuning_PLANTS = []string{"main model", "main model, sticky", "fitted", "fitted, fast"}

func TurretTuning_tpd() float64 {
	return robot.ShooterConstants_TURRET_TICKS_PER_DEGREE
}

func TurretTuning_plant(which int32, seed int64) *sim.CrServoTurret {
	var p *sim.CrServoTurret_Params
	if which <= 1 {
		p = TurretPlants_params_double_double_double(1, either(which == 1, 1.1, 1), either(which == 1, 1.13, 1))
	} else {
		p = sim.NewCrServoTurret_Params_double_double_double_double_double_double_double_double(9566*either(which == 3, 1.2, 1), 0.0289, 0.066, 2*0.9166, 2*0.9633, 0.44*TurretTuning_tpd(), 24490, 161700)
		p.StartDelay = 0.1097
		p.CoastDecel = 123300
		p.NeutralDecel = 123300
	}
	return sim.NewCrServoTurret(p, seed)
}

func TurretTuning_current() []float64 {
	return []float64{robot.TurretConstants_TURRET_KP_FAR, robot.TurretConstants_TURRET_KP_CLOSE, robot.TurretConstants_TURRET_KI_FAR, robot.TurretConstants_TURRET_KI_CLOSE, robot.TurretConstants_TURRET_KD_FAR, robot.TurretConstants_TURRET_KD_CLOSE, robot.TurretConstants_TURRET_VELOCITY_FILTER, robot.TurretConstants_TURRET_D_FILTER, robot.TurretConstants_TURRET_K_HOLD_VOLTS, robot.TurretConstants_TURRET_FRICTION_DEADBAND_DEGREES, robot.TurretConstants_TURRET_MAX_I, robot.TurretConstants_TURRET_STRIBECK_DEGREES_PER_SECOND}
}

func TurretTuning_controller(k []float64) *robot.TurretController {
	c := robot.NewTurretController()
	c.ApplyConstants(TurretTuning_tpd())
	c.KpFar = k[0]
	c.KpClose = k[1]
	c.KiFar = k[2]
	c.KiClose = k[3]
	c.KdFar = k[4]
	c.KdClose = k[5]
	c.KVelocityFilter = TurretTuning_clamp(k[6], 0.05, 1)
	c.KDFilter = TurretTuning_clamp(k[7], 0.05, 1)
	c.KHold = k[8]
	c.FrictionDeadband = fmax(0, k[9]) * TurretTuning_tpd()
	c.MinI = -k[10]
	c.MaxI = k[10]
	c.StribeckVelocity = fmax(1e-3, k[11]) * TurretTuning_tpd()
	return c
}

// TurretBase's own TurretSafety after the controller (no copy), then the servo range
type TurretTuning_Limits struct {
	Safety          *robot.TurretSafety
	Frozen, Counted bool
	Controller      *robot.TurretController
}

func NewTurretTuning_Limits() *TurretTuning_Limits {
	return &TurretTuning_Limits{Safety: robot.NewTurretSafety()}
}

func (l *TurretTuning_Limits) Apply(now, volts, position float64) float64 {
	if l.Controller != nil {
		l.Safety.LearnedFriction = l.Controller.FrictionTrim
	} else {
		l.Safety.LearnedFriction = 0
	}
	var v int32
	if l.Controller != nil {
		v = l.Controller.PulsesWithoutCounts
	}
	volts = l.Safety.Apply(now, volts, position, v)
	l.Frozen = l.Safety.Frozen
	l.Counted = l.Safety.Counted
	return fmax(-robot.TurretConstants_TURRET_NOMINAL_VOLTS, fmin(robot.TurretConstants_TURRET_NOMINAL_VOLTS, volts))
}

type TurretTuning_Trace struct {
	Name                   string
	T, Omega, Aim, AimRate []float64
	Aiming                 []bool
}

func NewTurretTuning_Trace() *TurretTuning_Trace { return &TurretTuning_Trace{Name: jrt.NullString} }

func TurretTuning_traces() *jrt.List[*TurretTuning_Trace] {
	out := jrt.NewArrayList[*TurretTuning_Trace]()
	files := jrt.NewFile_String("out/turret-traces").ListFiles()
	if files == nil {
		return out
	}
	jrt.Arrays_sort_ObjectArray(files)
	for _, f := range files {
		if !jrt.String_endsWith(f.GetName(), ".csv") {
			continue
		}
		rows := jrt.NewArrayList[[]float64]()
		func() {
			r := jrt.NewBufferedReader(jrt.NewFileReader(f))
			defer r.Close()
			r.ReadLine()
			var line string
			for {
				line = r.ReadLine()
				if !(line != jrt.NullString) {
					break
				}
				s := jrt.String_split_String(line, ",")
				v := make([]float64, len(s))
				for i := range s {
					v[i] = TurretTuning_parse(s[i])
				}
				rows.Add(v)
			}
		}()
		if rows.IsEmpty() || len(rows.Get(0)) < 7 {
			continue
		}
		tr := NewTurretTuning_Trace()
		tr.Name = f.GetName()
		n := rows.Size()
		tr.T = make([]float64, n)
		tr.Omega = make([]float64, n)
		tr.Aim = make([]float64, n)
		tr.AimRate = make([]float64, n)
		tr.Aiming = make([]bool, n)
		for i := range n {
			v := rows.Get(i)
			tr.T[i] = v[0]
			if jrt.Double_isNaN(v[2]) {
				tr.Omega[i] = 0
			} else {
				tr.Omega[i] = v[2]
			}
			tr.Aim[i] = v[3]
			if jrt.Double_isNaN(v[6]) {
				tr.AimRate[i] = 0
			} else {
				tr.AimRate[i] = v[6]
			}
			tr.Aiming[i] = !jrt.Double_isNaN(v[3]) && v[4] > 0.5 && v[5] < 0.5
		}
		out.Add(tr)
	}
	return out
}

func TurretTuning_parse(s string) float64 {
	var result float64
	if e := jrt.Try(func() { result = jrt.Double_parseDouble(s) }); e != nil {
		if !e.Is(jrt.NumberFormatException_class) {
			panic(e)
		}
		return jrt.Double_NaN
	}
	return result
}

var TurretTuning_buckets [][]float64

// main's Shooter: route the aim, feedforward = aim rate x TURRET_RATE_FEEDFORWARD_SCALE, 0 waiting at an end
// {share within 1 deg, share within 2 deg, rms deg, holding volt flips per s, froze 0/1}
func TurretTuning_replay(tr *TurretTuning_Trace, k []float64, which int32, seed int64) []float64 {
	turret := TurretTuning_plant(which, seed)
	c := TurretTuning_controller(k)
	limits := NewTurretTuning_Limits()
	limits.Controller = c
	route := robot.NewTurretRoute()
	min_ := robot.ShooterConstants_MIN_TURRET_POSITION_IN_DEGREES
	max_ := robot.ShooterConstants_MAX_TURRET_POSITION_IN_DEGREES
	dir := robot.ShooterConstants_TURRET_AIM_DIRECTION
	lastVolts, ee, n, in1, in2, flips, holdTime := 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0
	i := int32(1)
	next, sim_ := tr.T[1]-tr.T[0], 0.0
	for i < int32(len(tr.T)) {
		if sim_ >= next {
			dt := tr.T[i] - tr.T[i-1]
			position := turret.EncoderPosition()
			target, rate := 0.0, 0.0
			usable := tr.Aiming[i]
			if usable {
				tt := route.Update(tr.Aim[i], tr.AimRate[i], dir*position/TurretTuning_tpd(), min_, max_, robot.ShooterConstants_TURRET_SWING_MARGIN_DEGREES, sim_)
				target = dir * tt * TurretTuning_tpd()
				usable = !route.IsOutside(min_, max_)
				if usable {
					rate = dir * robot.TurretConstants_TURRET_RATE_FEEDFORWARD_SCALE * tr.AimRate[i] * TurretTuning_tpd()
				} else {
					rate = 0
				}
			} else {
				route.Reset()
			}
			volts := limits.Apply(sim_, c.Update(dt, target, rate, position), position)
			turret.Command(turretSent(sim_), volts, volts)
			if usable && sim_ > 1 {
				e := jrt.Math_IEEEremainder(tr.Aim[i]-dir*turret.Position()/TurretTuning_tpd(), 360)
				ee += fmin(e*e, 900)
				n++
				if math.Abs(e) < 1 {
					in1++
				}
				if math.Abs(e) < 2 {
					in2++
				}
				if TurretTuning_buckets != nil {
					ar := math.Abs(tr.Omega[i])
					var b int32
					if !(ar < 20) {
						if ar < 60 {
							b = 1
						} else {
							b = either[int32](ar < 150, 2, 3)
						}
					}
					TurretTuning_buckets[b][0]++
					if math.Abs(e) < 2 {
						TurretTuning_buckets[b][1]++
					}
					TurretTuning_buckets[b][2] += fmin(e*e, 900)
				}
			}
			if math.Abs(tr.Omega[i]) < 3 && math.Abs(target-turret.Position()) < 3*TurretTuning_tpd() {
				holdTime += dt
				if lastVolts*volts < 0 {
					flips++
				}
			}
			lastVolts = volts
			i++
			if i < int32(len(tr.T)) {
				next += tr.T[i] - tr.T[i-1]
			}
		}
		turret.Step(sim_, TurretTuning_H)
		sim_ += TurretTuning_H
	}
	var v float64
	if n > 0 {
		v = math.Sqrt(ee / n)
	} else {
		v = 99
	}
	return []float64{either(n > 0, in1/n, 0), either(n > 0, in2/n, 0), v, either(holdTime > 0, flips/holdTime, 0), float64(either[int32](limits.Frozen, 1, 0))}
}

// {settle s (stays within 1 deg), overshoot deg, final error deg, froze 0/1}
func TurretTuning_step(degrees float64, k []float64, which int32, seed int64) []float64 {
	turret := TurretTuning_plant(which, seed)
	c := TurretTuning_controller(k)
	limits := NewTurretTuning_Limits()
	limits.Controller = c
	loops := jrt.NewRandom(seed)
	target, t, next, last, settled, overshoot := degrees*TurretTuning_tpd(), 0.0, 0.0, 0.0, jrt.Double_NaN, 0.0
	for t < 3 {
		if t >= next {
			position := turret.EncoderPosition()
			volts := limits.Apply(t, c.Update(t-last, target, 0, position), position)
			last = t
			next += fmax(0.012, 0.0255+0.0069*loops.NextGaussian())
			turret.Command(turretSent(t), volts, volts)
		}
		turret.Step(t, TurretTuning_H)
		error_ := (target - turret.Position()) / TurretTuning_tpd()
		overshoot = fmax(overshoot, -jrt.Math_signum(degrees)*error_)
		if math.Abs(error_) > 1 {
			settled = jrt.Double_NaN
		} else if settled != settled {
			settled = t
		}
		t += TurretTuning_H
	}
	return []float64{either(settled != settled, 3, settled), overshoot, (target - turret.Position()) / TurretTuning_tpd(), float64(either[int32](limits.Frozen, 1, 0))}
}

var TurretTuning_STEPS = []float64{1.5, 3, 10, 30, 90, -45, 170}

func TurretTuning_cost(trs *jrt.List[*TurretTuning_Trace], k []float64, why *jrt.StringBuilder) float64 {
	total := 0.0
	for w := range TurretTuning_PLANTS {
		var line *jrt.StringBuilder
		if why != nil {
			line = jrt.NewStringBuilder()
		}
		total += TurretTuning_cost1(trs, k, int32(w), line) / float64(len(TurretTuning_PLANTS))
		if why != nil {
			why.Append_String(jrt.System_lineSeparator()).Append_String("      ").Append_String(TurretTuning_PLANTS[w]).Append_String(": ").Append_CharSequence(line.ToString())
		}
	}
	return total
}

func TurretTuning_cost1(trs *jrt.List[*TurretTuning_Trace], k []float64, which int32, why *jrt.StringBuilder) float64 {
	in1, in2, rms, flips, froze := 0.0, 0.0, 0.0, 0.0, 0.0
	for tr := range trs.All() {
		r := TurretTuning_replay(tr, k, which, 3)
		in1 += r[0] / float64(trs.Size())
		in2 += r[1] / float64(trs.Size())
		rms += r[2] / float64(trs.Size())
		flips += r[3] / float64(trs.Size())
		froze += r[4]
	}
	c := 10*(1-in2) + 5*(1-in1) + 0.2*rms + 0.3*flips + 20*froze
	settle, over, fin := 0.0, 0.0, 0.0
	for _, s := range TurretTuning_STEPS {
		r := TurretTuning_step(s, k, which, 5)
		settle += r[0] / float64(len(TurretTuning_STEPS))
		over = fmax(over, r[1])
		fin = fmax(fin, math.Abs(r[2]))
		froze += r[3]
	}
	c += 2*settle + 0.5*fmax(0, over-1) + 20*fmax(0, fin-0.5) + 20*froze
	if why != nil {
		why.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "matches: within 1 deg %.1f%%, within 2 deg %.1f%%, rms %.2f deg, holding volt flips %.2f/s | steps: settle %.2f s avg, worst overshoot %.2f deg, worst final %.2f deg | froze %.0f | cost %.3f", 100*in1, 100*in2, rms, flips, settle, over, fin, froze, c))
	}
	return c
}

func TurretTuning_clamp(x, lo, hi float64) float64 {
	return fmax(lo, fmin(hi, x))
}

func (self *TurretTuning) Tune() {
	jrt.Assume_assumeTrue_String_boolean("set TURRET_TUNE=1", "1" == jrt.System_getenv_String("TURRET_TUNE"))
	trs := TurretTuning_traces()
	jrt.Assume_assumeTrue_String_boolean("no traces in Sim/out/turret-traces (bb turret-fit export)", !trs.IsEmpty())
	best := TurretTuning_current()
	why := jrt.NewStringBuilder()
	bestCost := TurretTuning_cost(trs, best, why)
	jrt.System_out.Println_String("TURRET now:" + jrt.Str_Object(why))
	scale := []float64{1.5, 1.5, 2, 2, 0.15, 0.15, 0.2, 0.2, 0.2, 0.3, 500, 15}
	lo := []float64{0, 0, 0, 0, 0, 0, 0.05, 0.05, 0, 0, 0, 0}
	hi := []float64{30, 30, 40, 40, 2, 2, 1, 1, 1.5, 3, 20000, 200}
	rnd := jrt.NewRandom(11)
	rounds := jrt.Integer_parseInt_String(jrt.Map_getOrDefault(jrt.System_getenv(), "TURRET_ROUNDS", "8"))
	for round := range rounds {
		for j := range TurretTuning_KNOBS {
			for _, dir := range []float64{1, -1} {
				k := jrt.Array_clone(best)
				k[j] = TurretTuning_clamp(k[j]+dir*scale[j], lo[j], hi[j])
				c := TurretTuning_cost(trs, k, nil)
				if c < bestCost {
					bestCost = c
					best = k
					scale[j] *= 1.3
					break
				}
				if dir < 0 {
					scale[j] *= 0.6
				}
			}
		}
		for range 6 {
			k := jrt.Array_clone(best)
			for j := range k {
				k[j] = TurretTuning_clamp(k[j]+0.3*scale[j]*rnd.NextGaussian(), lo[j], hi[j])
			}
			c := TurretTuning_cost(trs, k, nil)
			if c < bestCost {
				bestCost = c
				best = k
			}
		}
		jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "TURRET round %d: cost %.3f%n", round, bestCost)
	}
	why.SetLength(0)
	TurretTuning_cost(trs, best, why)
	jrt.System_out.Println_String("TURRET final:" + jrt.Str_Object(why))
	knobs := jrt.NewStringBuilder_String("TURRET best:")
	for j := range TurretTuning_KNOBS {
		knobs.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, " %s=%.4g", TurretTuning_KNOBS[j], best[j]))
	}
	jrt.System_out.Println_Object(knobs)
	TurretTuning_buckets = array2[float64](4, 3)
	for tr := range trs.All() {
		TurretTuning_replay(tr, best, 0, 3)
	}
	names := []string{"|omega| < 20", "20-60", "60-150", "> 150 deg/s"}
	for b := range 4 {
		jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "TURRET main model, %-12s %5.1f%% of loops: within 2 deg %.1f%%, rms %.2f%n", names[b], 100*TurretTuning_buckets[b][0]/(TurretTuning_buckets[0][0]+TurretTuning_buckets[1][0]+TurretTuning_buckets[2][0]+TurretTuning_buckets[3][0]), 100*TurretTuning_buckets[b][1]/TurretTuning_buckets[b][0], math.Sqrt(TurretTuning_buckets[b][2]/TurretTuning_buckets[b][0]))
	}
	TurretTuning_buckets = nil
	for _, s := range TurretTuning_STEPS {
		r := TurretTuning_step(s, best, 0, 5)
		r1 := TurretTuning_step(s, best, 1, 5)
		jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "TURRET step %5.1f deg: main model settle %.2f s, overshoot %.2f, final %.2f | sticky settle %.2f s, final %.2f%n", s, r[0], r[1], r[2], r1[0], r1[2])
	}
}

func runTurretTuning(t *testing.T, name string, test func(*TurretTuning)) {
	t.Helper()
	jrt.RunTest(t, "TurretTuning."+name, func(r *jrt.TestRun) {
		c := NewTurretTuning()
		r.Test(func() { test(c) })
	})
}

func TestTurretTuning_tune(t *testing.T) { runTurretTuning(t, "tune", (*TurretTuning).Tune) }
