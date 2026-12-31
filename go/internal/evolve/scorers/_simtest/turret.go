//go:build wire

package simtest

import (
	"errors"
	"math"
	"sync"

	"biobuzz/gen/robot"
	"biobuzz/internal/evolve/scorers"
	"biobuzz/jrt"
	"biobuzz/sim"
)

type turretWorld struct {
	name string
	//times what was measured 2028-06-12
	gain, kinetic, breakaway float64
}

// how far off TurretTuning, TurretBatteryTest and TurretTurnStopTest have it. Not TurretTuning's two log-fitted plants: those are the May
// turret, with twice today's friction, and today's constants don't even start it
var turretWorlds = []turretWorld{{"as measured", 1, 1, 1}, {"sticky", 1, 1.1, 1.13}, {"slippery", 1, 0.85, 0.85}, {"weak", 0.85, 1, 1}, {"strong", 1.15, 1, 1}}

func turretNames() []string {
	var out []string
	for _, w := range turretWorlds {
		out = append(out, w.name)
	}
	return out
}

// TurretTuning only knows the measured turret: change what "measured" is while f runs
func onTurret(world string, f func() (scorers.Result, error)) (scorers.Result, error) {
	for _, w := range turretWorlds {
		if w.name != world {
			continue
		}
		gain, kinetic, breakaway := TurretPlants_GAIN, TurretPlants_KINETIC, TurretPlants_BREAKAWAY
		defer func() { TurretPlants_GAIN, TurretPlants_KINETIC, TurretPlants_BREAKAWAY = gain, kinetic, breakaway }()
		TurretPlants_GAIN, TurretPlants_KINETIC, TurretPlants_BREAKAWAY = gain*w.gain, kinetic*w.kinetic, breakaway*w.breakaway
		return f()
	}
	return scorers.Result{}, errors.New("no world " + world)
}

var turretKnobs = []string{
	"TunedConstants.TURRET_GAIN", "TunedConstants.TURRET_KINETIC_FRICTION", "TunedConstants.TURRET_BREAKAWAY_FRICTION",
	"TunedConstants.TURRET_KP_FAR", "TunedConstants.TURRET_KP_CLOSE", "TunedConstants.TURRET_KI_FAR", "TunedConstants.TURRET_KI_CLOSE", "TunedConstants.TURRET_KD_FAR", "TunedConstants.TURRET_KD_CLOSE",
	"TunedConstants.TURRET_K_HOLD_VOLTS", "TunedConstants.TURRET_FRICTION_DEADBAND_DEGREES", "TunedConstants.TURRET_MAX_I", "TunedConstants.TURRET_STRIBECK_DEGREES_PER_SECOND",
	"TunedConstants.TURRET_PULSE_OVER_BREAKAWAY_VOLTS", "TunedConstants.TURRET_PULSE_WAIT_SECONDS", "TunedConstants.TURRET_PULSE_ZONE_DEGREES", "TunedConstants.TURRET_FRICTION_RAMP_DEGREES_PER_SECOND", "TunedConstants.TURRET_RATE_FEEDFORWARD_SCALE",
	"TurretConstants.TURRET_GAIN", "TurretConstants.TURRET_KINETIC_FRICTION", "TurretConstants.TURRET_BREAKAWAY_FRICTION", "TurretConstants.TURRET_KP_SCALE",
	"TurretConstants.TURRET_KP_FAR", "TurretConstants.TURRET_KP_CLOSE", "TurretConstants.TURRET_P_SWITCH_DEGREES", "TurretConstants.TURRET_KI_FAR", "TurretConstants.TURRET_KI_CLOSE", "TurretConstants.TURRET_I_CLOSE_DEGREES", "TurretConstants.TURRET_I_ZONE_DEGREES",
	"TurretConstants.TURRET_KI_SMASH", "TurretConstants.TURRET_MAX_I", "TurretConstants.TURRET_KD_FAR", "TurretConstants.TURRET_KD_CLOSE", "TurretConstants.TURRET_D_SWITCH_DEGREES", "TurretConstants.TURRET_D_MIN_DEGREES", "TurretConstants.TURRET_D_MAX_DEGREES",
	"TurretConstants.TURRET_D_FILTER", "TurretConstants.TURRET_VELOCITY_FILTER", "TurretConstants.TURRET_K_HOLD_VOLTS", "TurretConstants.TURRET_HOLD_DECAY_DEGREES", "TurretConstants.TURRET_STRIBECK_DEGREES_PER_SECOND",
	"TurretConstants.TURRET_FRICTION_DEADBAND_DEGREES", "TurretConstants.TURRET_FRICTION_RELEASE_DEGREES", "TurretConstants.TURRET_FRICTION_RAMP_DEGREES_PER_SECOND", "TurretConstants.TURRET_FRICTION_FROM_VELOCITY", "TurretConstants.TURRET_STRIBECK_FROM_MEASURED",
	"TurretConstants.TURRET_PULSE_ENABLED", "TurretConstants.TURRET_PULSE_ZONE_DEGREES", "TurretConstants.TURRET_PULSE_AIM_RATE_DEGREES_PER_SECOND", "TurretConstants.TURRET_PULSE_STILL_DEGREES_PER_SECOND", "TurretConstants.TURRET_PULSE_ENTER_DEGREES_PER_SECOND",
	"TurretConstants.TURRET_PULSE_OVER_BREAKAWAY_VOLTS", "TurretConstants.TURRET_PULSE_SECONDS", "TurretConstants.TURRET_PULSE_MIN_SECONDS", "TurretConstants.TURRET_PULSE_MAX_SECONDS", "TurretConstants.TURRET_PULSE_LONGEST_SECONDS", "TurretConstants.TURRET_PULSE_NEAR_END_SECONDS",
	"TurretConstants.TURRET_PULSE_WAIT_SECONDS", "TurretConstants.TURRET_PULSE_NOISE_DEGREES", "TurretConstants.TURRET_PULSE_SCALE_DEGREES", "TurretConstants.TURRET_PULSE_MAX_SCALE", "TurretConstants.TURRET_PULSE_ENTRY_DEGREES", "TurretConstants.TURRET_PULSE_CUT_SHARE",
	"TurretConstants.TURRET_FRICTION_LEARN_STEP_VOLTS", "TurretConstants.TURRET_FRICTION_LEARN_MAX_VOLTS", "TurretConstants.TURRET_RATE_FEEDFORWARD_SCALE",
	"TurretConstants.TURRET_FEED_LEAD_SECONDS", "TurretConstants.TURRET_FEED_LEAD_FILTER", "TurretConstants.TURRET_FEED_LEAD_MIN_DEGREES_PER_SECOND", "TurretConstants.TURRET_PREDICT_SECONDS",
	"ShooterConstants.TURRET_SWING_MARGIN_DEGREES",
}

var turretMetrics = []scorers.Metric{
	{Name: "within 2 deg", Unit: "%", Better: 1},
	{Name: "within 1 deg", Unit: "%", Better: 1},
	{Name: "rms", Unit: "deg", Better: -1},
	{Name: "flips", Unit: "/s holding", Better: -1, Guard: true, Slack: 0.5},
	{Name: "settle", Unit: "s", Better: -1},
	{Name: "overshoot", Unit: "deg", Better: -1, Guard: true, Slack: 1},
	{Name: "final", Unit: "deg", Better: -1},
	{Name: "cut off", Better: -1, Guard: true},
}

// TurretTuning.cost1 for one course and moves of this seed's own sizes
func turretScore(tr *TurretTuning_Trace, seed int64) (scorers.Result, error) {
	k := TurretTuning_current()
	r := TurretTuning_replay(tr, k, 0, seed)
	sizes := jrt.NewRandom(seed ^ 0x57e9)
	settle, over, final, froze := 0.0, 0.0, 0.0, r[4]
	for i, d := range []float64{1.5, 5, 20, 70, 140} {
		d *= 0.7 + 0.6*sizes.NextDouble()
		if sizes.NextBoolean() {
			d = -math.Min(d, -robot.ShooterConstants_MIN_TURRET_POSITION_IN_DEGREES-10)
		}
		s := TurretTuning_step(d, k, 0, seed+int64(i))
		settle += s[0] / 5
		over, final, froze = math.Max(over, s[1]), math.Max(final, math.Abs(s[2])), froze+s[3]
	}
	cost := 10*(1-r[1]) + 5*(1-r[0]) + 0.2*r[2] + 0.3*r[3] + 2*settle + 0.5*math.Max(0, over-1) + 20*math.Max(0, final-0.5) + 20*froze
	return scorers.Result{Cost: cost, Metrics: map[string]float64{
		"within 2 deg": 100 * r[1], "within 1 deg": 100 * r[0], "rms": r[2], "flips": r[3], "settle": settle, "overshoot": over, "final": final, "cut off": froze,
	}}, nil
}

// a new course for every seed: AimProfile with the numbers AimProfileTest holds against the 2028-05-15 matches
func madeCourse(seed int64) *TurretTuning_Trace {
	const seconds = 40
	aim, loop := robot.NewAimProfile(seed), sim.NewCodeLoop(sim.MeasuredPlant_get("loop.median"), sim.CodeLoop_SPREAD, seed+3)
	tr := NewTurretTuning_Trace()
	for t := 0.0; t < seconds; t += loop.Next() {
		aim.Update(t, 0, 170, 0.32, 0.32, 72, 1.2, 360)
		tr.T = append(tr.T, t)
		tr.Aim = append(tr.Aim, aim.Angle())
		tr.AimRate = append(tr.AimRate, aim.Rate())
		tr.Omega = append(tr.Omega, -aim.Rate())
		tr.Aiming = append(tr.Aiming, true)
	}
	return tr
}

var realCourses = sync.OnceValue(func() []*TurretTuning_Trace {
	var out []*TurretTuning_Trace
	for tr := range TurretTuning_traces().All() {
		if len(tr.T) > 1 && tr.T[len(tr.T)-1]-tr.T[0] > 45 {
			out = append(out, tr)
		}
	}
	return out
})

// 40 s of a real match, any of them from any moment, half the time mirrored
func realCourse(seed int64) (*TurretTuning_Trace, error) {
	all := realCourses()
	if len(all) == 0 {
		return nil, errors.New("no traces in Sim/out/turret-traces (bb turret-fit export)")
	}
	r := jrt.NewRandom(seed * 7919)
	total := 0.0
	for _, tr := range all {
		total += tr.T[len(tr.T)-1] - tr.T[0] - 40
	}
	for try := 0; ; try++ {
		at := total * r.NextDouble()
		for _, tr := range all {
			long := tr.T[len(tr.T)-1] - tr.T[0] - 40
			if at > long {
				at -= long
				continue
			}
			from := 0
			for tr.T[from] < tr.T[0]+at {
				from++
			}
			to := from
			aiming := 0
			for to < len(tr.T) && tr.T[to] < tr.T[from]+40 {
				if tr.Aiming[to] {
					aiming++
				}
				to++
			}
			if aiming < (to-from)/2 && try < 200 {
				break
			}
			out := NewTurretTuning_Trace()
			out.Name, out.Aiming = tr.Name, tr.Aiming[from:to]
			side := 1.0
			if r.NextBoolean() {
				side = -1
			}
			for i := from; i < to; i++ {
				out.T = append(out.T, tr.T[i]-tr.T[from])
				out.Omega, out.Aim, out.AimRate = append(out.Omega, side*tr.Omega[i]), append(out.Aim, side*tr.Aim[i]), append(out.AimRate, side*tr.AimRate[i])
			}
			return out, nil
		}
	}
}

// the Turret Autotuner's result judged by a course it never saw, with its gains in the robot as the build's pull puts them there
func turretTuner(seed int64) (scorers.Result, error) {
	e := TurretAutotuneTest_run(TurretPlants_measured(seed), TurretAutotuneTest_BAD, seed)
	if !e.IsDone() {
		return scorers.Result{Cost: 30, Metrics: map[string]float64{"passed": 0, "within 2 deg": math.NaN()}}, nil
	}
	res := e.GetResults()
	for name, p := range map[string]*float64{
		"gain": &robot.TurretConstants_TURRET_GAIN, "kinetic_friction": &robot.TurretConstants_TURRET_KINETIC_FRICTION, "breakaway_friction": &robot.TurretConstants_TURRET_BREAKAWAY_FRICTION,
		"kp_far": &robot.TurretConstants_TURRET_KP_FAR, "kp_close": &robot.TurretConstants_TURRET_KP_CLOSE, "ki_far": &robot.TurretConstants_TURRET_KI_FAR, "ki_close": &robot.TurretConstants_TURRET_KI_CLOSE,
		"kd_far": &robot.TurretConstants_TURRET_KD_FAR, "kd_close": &robot.TurretConstants_TURRET_KD_CLOSE, "k_hold_volts": &robot.TurretConstants_TURRET_K_HOLD_VOLTS,
		"friction_deadband_degrees": &robot.TurretConstants_TURRET_FRICTION_DEADBAND_DEGREES, "max_i": &robot.TurretConstants_TURRET_MAX_I, "stribeck_degrees_per_second": &robot.TurretConstants_TURRET_STRIBECK_DEGREES_PER_SECOND,
		"pulse_over_breakaway_volts": &robot.TurretConstants_TURRET_PULSE_OVER_BREAKAWAY_VOLTS, "pulse_wait_seconds": &robot.TurretConstants_TURRET_PULSE_WAIT_SECONDS, "pulse_zone_degrees": &robot.TurretConstants_TURRET_PULSE_ZONE_DEGREES,
		"friction_ramp_degrees_per_second": &robot.TurretConstants_TURRET_FRICTION_RAMP_DEGREES_PER_SECOND, "rate_feedforward_scale": &robot.TurretConstants_TURRET_RATE_FEEDFORWARD_SCALE,
	} {
		if !res.ContainsKey(name) {
			return scorers.Result{}, errors.New("the autotuner has no " + name)
		}
		*p = res.Get(name).Unbox()
	}
	r, err := turretScore(madeCourse(seed^0x7a11), seed+1)
	r.Metrics = map[string]float64{"passed": 1, "within 2 deg": r.Metrics["within 2 deg"]}
	return r, err
}

func init() {
	scorers.Register(scorers.Scorer{
		Info: scorers.Info{Name: "turret-course", Help: "40 s of match-like aim, a new course for every seed, and moves of 1-180 deg, on the real TurretController and TurretSafety",
			Worlds: turretNames(), Metrics: turretMetrics, Knobs: turretKnobs, Sim: []string{"TurretTuning"}},
		Run: func(world string, seed int64) (scorers.Result, error) {
			return onTurret(world, func() (scorers.Result, error) { return turretScore(madeCourse(seed), seed) })
		},
	})
	scorers.Register(scorers.Scorer{
		Info: scorers.Info{Name: "turret-match", Help: "the same on 40 s pieces of the aim of logged matches (Sim/out/turret-traces)",
			Worlds: turretNames(), Metrics: turretMetrics, Knobs: turretKnobs, Sim: []string{"TurretTuning"}},
		Run: func(world string, seed int64) (scorers.Result, error) {
			tr, err := realCourse(seed)
			if err != nil {
				return scorers.Result{}, err
			}
			return onTurret(world, func() (scorers.Result, error) { return turretScore(tr, seed) })
		},
	})
	scorers.Register(scorers.Scorer{
		Info: scorers.Info{Name: "turret-autotuner", Help: "the Turret Autotuner from bad gains, its result driven over a course it never saw (mostly for bb evolve code)",
			Worlds: turretNames(),
			Metrics: []scorers.Metric{
				{Name: "passed", Better: 1, Guard: true, Slack: 0.02},
				{Name: "within 2 deg", Unit: "%", Better: 1},
			},
			Sim: []string{"TurretAutotuneTest", "TurretTuning"}},
		Run: func(world string, seed int64) (scorers.Result, error) {
			return onTurret(world, func() (scorers.Result, error) { return turretTuner(seed) })
		},
	})
}
