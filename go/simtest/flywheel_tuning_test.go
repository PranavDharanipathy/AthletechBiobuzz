package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// FLYWHEEL_TUNE=1 ./bb test FlywheelTuning: small steps on the flywheel's gains, tried on the wheel, balls, battery
// and loops the robot logs show (bb flywheel-fit -> tuning-data/flywheel-fit/plant.properties) and on that wheel off every way
// the logs leave room for. Match setup (no feed gate), the gate checked after. Proposes; FlywheelConstants is changed by hand
type FlywheelTuning struct{}

func NewFlywheelTuning() *FlywheelTuning { return &FlywheelTuning{} }

var (
	FlywheelTuning_KNOBS = []string{"kp_close", "kp_far", "kd", "max_p", "observer_gain", "observer_lag"}
	FlywheelTuning_STEPS = []float64{0.8, 0.9, 1.1, 1.25}
)

type FlywheelTuning_Change = func(c *FlywheelBursts_Config)

var (
	FlywheelTuning_CASES   = []string{"as logged", "accel 130", "accel 200", "friction 40%", "battery 11.5->10.3", "drive sags x2", "balls 100", "loops 50 ms"}
	FlywheelTuning_CHANGES = []FlywheelTuning_Change{
		func(c *FlywheelBursts_Config) {},
		func(c *FlywheelBursts_Config) { c.Accel = 130 },
		func(c *FlywheelBursts_Config) { c.Accel = 200 },
		func(c *FlywheelBursts_Config) { c.Friction(0.4) },
		func(c *FlywheelBursts_Config) {
			c.StartVolts = 11.5
			c.EndVolts = 10.3
		},
		func(c *FlywheelBursts_Config) {
			c.DriveAmps = 45
			c.DrivePerSecond = 1.0
		},
		func(c *FlywheelBursts_Config) { c.BallDrop = 100 },
		func(c *FlywheelBursts_Config) { c.LoopMedian = 0.05 },
	}
)

func FlywheelTuning_current() []float64 {
	k := robot.FlywheelConstants_FLYWHEEL_PIDVS_COEFFICIENTS
	return []float64{k.KpClose, k.KpFar, k.Kd, k.MaxP, robot.FlywheelConstants_FLYWHEEL_OBSERVER_GAIN, robot.FlywheelConstants_FLYWHEEL_OBSERVER_LAG}
}

func FlywheelTuning_run_int_doubleArray_boolean(scenario int32, knobs []float64, gate bool) *FlywheelBursts_Result {
	return FlywheelTuning_run_int_doubleArray_boolean_double_long_double(scenario, knobs, gate, 300, 1, jrt.Double_NaN)
}

func FlywheelTuning_run_int_doubleArray_boolean_double_long_double(scenario int32, knobs []float64, gate bool, seconds float64, seed int64, interval float64) *FlywheelBursts_Result {
	// sudoxE; FLYWHEEL_PLANT=geeg: the old robot
	var c *FlywheelBursts_Config
	if "geeg" == jrt.System_getenv_String("FLYWHEEL_PLANT") {
		c = FlywheelBursts_Config_fitted()
	} else {
		c = NewFlywheelBursts_Config()
	}
	c.Observer = true
	c.Gate = gate
	c.Seconds = seconds
	c.Seed = seed
	FlywheelTuning_CHANGES[scenario](c)
	if interval == interval {
		c.Interval = interval
	}
	return FlywheelBursts_run_Config_Tweak_Hook(c, func(f *robot.Flywheel, g *robot.FeedGate) {
		f.GetCoefficients().KpClose = knobs[0]
		f.GetCoefficients().KpFar = knobs[1]
		f.Kd = knobs[2]
		f.MaxP = knobs[3]
		f.Observer.Gain = knobs[4]
		f.Observer.Lag = knobs[5]
	}, nil)
}

// a miss is worth 10 ticks/s of typical error; later balls are what recovery is about, so p95 counts as much as p50
func FlywheelTuning_score(r *FlywheelBursts_Result) float64 {
	return 10.0*float64(r.Misses())/float64(r.Balls.Size())*100 + r.Percentile(-1, 0.5) + r.Percentile(-1, 0.95) + 0.5*r.SteadyRms()
}

func FlywheelTuning_total(knobs, perCase []float64, misses []int32, gate bool) float64 {
	sum := 0.0
	for s := range FlywheelTuning_CASES {
		r := FlywheelTuning_run_int_doubleArray_boolean(int32(s), knobs, gate)
		x := FlywheelTuning_score(r)
		if perCase != nil {
			perCase[s] = x
		}
		if misses != nil {
			misses[s] = r.Misses()
		}
		sum += x
	}
	return sum
}

func (ft *FlywheelTuning) Search() {
	jrt.Assume_assumeTrue_String_boolean("set FLYWHEEL_TUNE=1", "1" == jrt.System_getenv_String("FLYWHEEL_TUNE"))
	start := FlywheelTuning_current()
	best := jrt.Array_clone(start)
	startCase := make([]float64, len(FlywheelTuning_CASES))
	startMisses := make([]int32, len(FlywheelTuning_CASES))
	startScore := FlywheelTuning_total(start, startCase, startMisses, false)
	bestScore := startScore
	log := jrt.NewStringBuilder()
	log.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "now: %s -> score %.1f%n", FlywheelTuning_describe(start), startScore))
	for range 2 {
		for k := range FlywheelTuning_KNOBS {
			for _, step := range FlywheelTuning_STEPS {
				trial := jrt.Array_clone(best)
				trial[k] = start[k] * step
				if trial[k] == best[k] {
					continue
				}
				s := FlywheelTuning_total(trial, nil, nil, false)
				if s < bestScore {
					bestScore = s
					best = trial
					log.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "  %s x%.2f -> %.1f%n", FlywheelTuning_KNOBS[k], step, s))
				}
			}
		}
	}
	bestCase := make([]float64, len(FlywheelTuning_CASES))
	bestMisses := make([]int32, len(FlywheelTuning_CASES))
	FlywheelTuning_total(best, bestCase, bestMisses, false)
	gateBefore := make([]int32, len(FlywheelTuning_CASES))
	gateAfter := make([]int32, len(FlywheelTuning_CASES))
	FlywheelTuning_total(start, nil, gateBefore, true)
	FlywheelTuning_total(best, nil, gateAfter, true)
	worse := false
	log.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "%-20s %8s %8s %6s %6s %10s%n", "case", "score", "->", "miss", "->", "gate miss"))
	for s := range FlywheelTuning_CASES {
		log.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "%-20s %8.1f %8.1f %6d %6d %4d -> %d%n", FlywheelTuning_CASES[s], startCase[s], bestCase[s], startMisses[s], bestMisses[s], gateBefore[s], gateAfter[s]))
		worse = bestMisses[s] > startMisses[s] || gateAfter[s] > gateBefore[s] || worse
	}
	worth := bestScore < 0.97*startScore && !worse
	log.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "best: %s -> score %.1f (%.0f%% better)%n", FlywheelTuning_describe(best), bestScore, 100*(1-bestScore/startScore)))
	log.Append_String(either(worth, "-> worth putting in FlywheelConstants\n", "-> keep the gains: under 3% better, or a case missed more\n"))
	jrt.System_out.Print_Object(log)
	out := jrt.NewFile_String("out/flywheel-tune.txt")
	out.GetParentFile().Mkdirs()
	var w jrt.Writer = jrt.NewOutputStreamWriter(jrt.NewFileOutputStream(out), jrt.Charset_forName("UTF-8"))
	defer w.Close()
	w.Write_String(log.ToString())
}

// FLYWHEEL_CANDIDATE=kp_close,kp_far,kd,max_p,observer_gain,observer_lag: the gains now against it, 3 seeds x 15 min a case, with
// and without the gate, and what spacing the balls further apart would do
func (ft *FlywheelTuning) Verify() {
	spec := jrt.System_getenv_String("FLYWHEEL_CANDIDATE")
	jrt.Assume_assumeTrue_String_boolean("set FLYWHEEL_CANDIDATE", spec != jrt.NullString)
	parts := jrt.String_split_String(spec, ",")
	start := FlywheelTuning_current()
	cand := make([]float64, len(parts))
	base := jrt.System_getenv_String("FLYWHEEL_BASE")
	if base != jrt.NullString {
		b := jrt.String_split_String(base, ",")
		for k := range b {
			start[k] = jrt.Double_parseDouble(jrt.String_trim(b[k]))
		}
	}
	for k := range parts {
		cand[k] = jrt.Double_parseDouble(jrt.String_trim(parts[k]))
	}
	jrt.System_out.Println_String("now:  " + FlywheelTuning_describe(start))
	jrt.System_out.Println_String("cand: " + FlywheelTuning_describe(cand))
	quick := "1" == jrt.System_getenv_String("FLYWHEEL_QUICK")
	var v []float64
	if quick {
		v = []float64{jrt.Double_NaN}
	} else {
		v = []float64{jrt.Double_NaN, 0.22, 0.30}
	}
	for _, interval := range v {
		for gate := int32(0); gate < either[int32](quick, 1, 2); gate++ {
			tot := make([]int32, 2)
			var balls int32
			spb := make([]float64, 2)
			row := jrt.NewStringBuilder()
			for s := range FlywheelTuning_CASES {
				m := make([]int32, 2)
				for seed := int64(1); seed <= 3; seed++ {
					for which := range int32(2) {
						r := FlywheelTuning_run_int_doubleArray_boolean_double_long_double(int32(s), either(which == 0, start, cand), gate == 1, 900, seed, interval)
						m[which] += r.Misses()
						spb[which] += r.SecondsPerBall()
						if which == 0 {
							balls += r.Balls.Size()
						}
					}
				}
				tot[0] += m[0]
				tot[1] += m[1]
				row.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, " %s %d->%d;", FlywheelTuning_CASES[s], m[0], m[1]))
			}
			var v2 any
			if interval == interval {
				v2 = jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "%.2f s", interval)
			} else {
				v2 = "as logged"
			}
			jrt.System_out.Println_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "VERIFY spacing %s, %s: misses %d -> %d of ~%d (%.1f%% -> %.1f%%), %.2f -> %.2f s/ball |%s", v2, either[any](gate == 1, "gate", "no gate"), tot[0], tot[1], balls, 100.0*float64(tot[0])/float64(balls), 100.0*float64(tot[1])/float64(balls), spb[0]/float64(3*int32(len(FlywheelTuning_CASES))), spb[1]/float64(3*int32(len(FlywheelTuning_CASES))), row))
		}
	}
}

func FlywheelTuning_describe(k []float64) string {
	return jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "kp_close %.4f, kp_far %.4f, kd %.5f, max_p %.2f, observer_gain %.3f, observer_lag %.4f", k[0], k[1], k[2], k[3], k[4], k[5])
}

func runFlywheelTuning(t *testing.T, name string, test func(*FlywheelTuning)) {
	t.Helper()
	jrt.RunTest(t, "FlywheelTuning."+name, func(r *jrt.TestRun) {
		c := NewFlywheelTuning()
		r.Test(func() { test(c) })
	})
}

func TestFlywheelTuning_search(t *testing.T) {
	runFlywheelTuning(t, "search", (*FlywheelTuning).Search)
}

func TestFlywheelTuning_verify(t *testing.T) {
	runFlywheelTuning(t, "verify", (*FlywheelTuning).Verify)
}
