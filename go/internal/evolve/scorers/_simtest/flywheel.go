//go:build wire

package simtest

import (
	"math"

	"biobuzz/gen/robot"
	"biobuzz/internal/evolve/scorers"
	"biobuzz/jrt"
)

type ballWorld struct {
	name   string
	change func(*FlywheelBursts_Config)
}

// the ways the robot can differ from what the code assumes, as FlywheelBurstTest, FeedGateTest and WheelTuneEngineTest have them
var ballWorlds = []ballWorld{
	{"nominal", func(*FlywheelBursts_Config) {}},
	{"dragging belts", func(c *FlywheelBursts_Config) {
		c.Friction(1.4)
		c.Catches, c.CatchVolts = 1, 4
	}},
	{"low battery", func(c *FlywheelBursts_Config) { c.StartVolts, c.EndVolts = 10.3, 9.6 }},
	{"heavier balls", func(c *FlywheelBursts_Config) { c.BallDrop *= 1.37 }},
	{"lighter balls", func(c *FlywheelBursts_Config) { c.BallDrop *= 0.74 }},
}

// s from one shot to the next (LM3 report): what a ball that doesn't go in costs
const shotCycle = 7.7

var flywheelKnobs = []string{
	"TunedConstants.FLYWHEEL_ACCEL_PER_VOLT", "TunedConstants.FLYWHEEL_KV", "TunedConstants.FLYWHEEL_KS", "TunedConstants.FLYWHEEL_SOFTNESS",
	"TunedConstants.FLYWHEEL_FRICTION_F0", "TunedConstants.FLYWHEEL_FRICTION_F1", "TunedConstants.FLYWHEEL_FRICTION_F2",
	"TunedConstants.FLYWHEEL_KP_FAR", "TunedConstants.FLYWHEEL_KP_CLOSE", "TunedConstants.FLYWHEEL_KD",
	"TunedConstants.FLYWHEEL_FILTER_MIN_BANDWIDTH", "TunedConstants.FLYWHEEL_FILTER_MAX_BANDWIDTH", "TunedConstants.FLYWHEEL_FILTER_SCORE_MEMORY", "TunedConstants.FLYWHEEL_FILTER_STALE_TIME",
	"FlywheelConstants.FLYWHEEL_ACCEL_PER_VOLT", "FlywheelConstants.FLYWHEEL_FRICTION_F0", "FlywheelConstants.FLYWHEEL_FRICTION_F1", "FlywheelConstants.FLYWHEEL_FRICTION_F2", "FlywheelConstants.FLYWHEEL_SOFTNESS",
	"FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS", "FlywheelConstants.FLYWHEEL_LOAD_OBSERVER_TIME", "FlywheelConstants.FLYWHEEL_MAX_LOAD_VOLTS",
	"FlywheelConstants.FLYWHEEL_VOLTAGE_SAMPLE_PERIOD", "FlywheelConstants.FLYWHEEL_VOLTAGE_FILTER_TAU",
	"FlywheelConstants.FLYWHEEL_OBSERVER", "FlywheelConstants.FLYWHEEL_OBSERVER_LAG", "FlywheelConstants.FLYWHEEL_OBSERVER_GAIN", "FlywheelConstants.FLYWHEEL_OBSERVER_LOAD_GAIN", "FlywheelConstants.FLYWHEEL_COUNT_OBSERVER",
	"FlywheelConstants.FLYWHEEL_CONTACT_DROP", "FlywheelConstants.FLYWHEEL_CONTACT_AFTER_CLOSE", "FlywheelConstants.FLYWHEEL_BALL_DROP",
	"FlywheelConstants.FLYWHEEL_FIRST_CONTACT_SECONDS", "FlywheelConstants.FLYWHEEL_BALL_INTERVAL_SECONDS",
	"FlywheelConstants.FLYWHEEL_BRAKE", "FlywheelConstants.FLYWHEEL_BRAKE_POWER", "FlywheelConstants.FLYWHEEL_BRAKE_ABOVE", "FlywheelConstants.FLYWHEEL_BRAKE_UNTIL",
	"FlywheelConstants.FLYWHEEL_FEED_BOOST_VOLTS", "FlywheelConstants.FLYWHEEL_SHOT_KICK_VOLTS", "FlywheelConstants.FLYWHEEL_SHOT_KICK_TIME", "FlywheelConstants.FLYWHEEL_SHOT_DETECT_DROP",
	"FlywheelConstants.FLYWHEEL_BURST_LIFT_SHARE", "FlywheelConstants.FLYWHEEL_BURST_FEED_SHARE", "FlywheelConstants.FLYWHEEL_BURST_FEED_LEAD",
	"FlywheelConstants.FLYWHEEL_PRE_KICK_VOLTS", "FlywheelConstants.FLYWHEEL_PRE_KICK_LEAD", "FlywheelConstants.FLYWHEEL_PRE_KICK_HOLD", "FlywheelConstants.FLYWHEEL_VELOCITY_MARGIN_OF_ERROR",
	"FlywheelConstants.FEED_GATE", "FlywheelConstants.FEED_GATE_MAX_HOLD_SECONDS", "FlywheelConstants.FEED_GATE_COMMIT", "FlywheelConstants.FEED_GATE_EARLY", "FlywheelConstants.FEED_GATE_WAIT_FOR_DIP",
	"FlywheelConstants.FEED_GATE_UNSEEN_MARGIN", "FlywheelConstants.FEED_GATE_REOPEN_CONTACT_SECONDS", "FlywheelConstants.FEED_GATE_FIRST_GUARD",
}

func bursts(world string, seed int64, auto bool) (scorers.Result, error) {
	c := NewFlywheelBursts_Config()
	c.Seed, c.Balls, c.Seconds = seed, 4, 240
	c.Gate, c.Observer = robot.FlywheelConstants_FEED_GATE, robot.FlywheelConstants_FLYWHEEL_OBSERVER
	if auto {
		//2 Tips: SHOT_FEED_SECONDS
		c.OpenSeconds = 1.5
		c.Press = c.OpenSeconds + robot.FlywheelConstants_FEED_GATE_AUTO_EXTRA_SECONDS
	}
	for _, w := range ballWorlds {
		if w.name == world {
			w.change(c)
		}
	}
	r := FlywheelBursts_run_Config_Tweak_Hook(c, func(_ *robot.Flywheel, g *robot.FeedGate) {
		g.MaxHold = robot.FlywheelConstants_FEED_GATE_MAX_HOLD_SECONDS
	}, nil)
	shots, out := float64(r.Bursts), float64(r.Balls.Size())
	in := out - float64(r.Misses())
	took := r.TriggerSeconds
	if auto {
		took = r.ShotSeconds
	}
	seconds := jrt.Double_NaN
	if out > 0 {
		seconds = took / out
	}
	return scorers.Result{Cost: (shotCycle*shots + took) / math.Max(in, 0.25), Metrics: map[string]float64{
		"in": in / shots, "out": out / shots, "wait": seconds, "error": r.Percentile(-1, 0.95), "hold": r.SteadyRms(),
	}}, nil
}

var burstMetrics = []scorers.Metric{
	{Name: "in", Unit: "of 4", Better: 1},
	//a ball left inside and 4 more is a G407 foul
	{Name: "out", Unit: "of 4", Better: 1, Guard: true, Slack: 0.04},
	{Name: "wait", Unit: "s a ball", Better: -1},
	{Name: "error", Unit: "ticks/s, p95", Better: -1},
	{Name: "hold", Unit: "ticks/s rms", Better: -1, Guard: true, Slack: 1},
}

func names(list []ballWorld) []string {
	out := make([]string, len(list))
	for i, w := range list {
		out[i] = w.name
	}
	return out
}

func init() {
	scorers.Register(scorers.Scorer{
		Info: scorers.Info{Name: "flywheel-bursts", Help: "TeleOp bursts of 4 on the real Flywheel and FeedGate: seconds of match for each ball that goes in, at 7.7 s a shot",
			Worlds: names(ballWorlds), Metrics: burstMetrics, Knobs: flywheelKnobs, Sim: []string{"FlywheelBursts"}},
		Run: func(world string, seed int64) (scorers.Result, error) { return bursts(world, seed, false) },
	})
	scorers.Register(scorers.Scorer{
		Info: scorers.Info{Name: "flywheel-auto-shot", Help: "the same with an auto's shot, which ends 1.5 s after the blocker opens (+ FEED_GATE_AUTO_EXTRA_SECONDS)",
			Worlds: names(ballWorlds), Metrics: burstMetrics, Knobs: append([]string{"FlywheelConstants.FEED_GATE_AUTO_EXTRA_SECONDS"}, flywheelKnobs...), Sim: []string{"FlywheelBursts"}},
		Run: func(world string, seed int64) (scorers.Result, error) { return bursts(world, seed, true) },
	})
	scorers.Register(scorers.Scorer{
		Info: scorers.Info{Name: "flywheel-autotuner", Help: "the Flywheel Autotuner on wheels it doesn't know: seconds until it's tuned right, 120 more if it fails or tunes it wrong",
			Worlds: []string{"any wheel", "dragging belts", "catching belts"},
			Metrics: []scorers.Metric{
				{Name: "passed", Better: 1, Guard: true, Slack: 0.02},
				{Name: "seconds", Unit: "s", Better: -1},
				{Name: "top", Unit: "ticks/s", Better: -1, Guard: true, Slack: 100},
			},
			Sim: []string{"WheelTuneEngineTest"}},
		Run: wheelTuner,
	})
}

func wheelTuner(world string, seed int64) (scorers.Result, error) {
	var c *WheelTuneEngineTest_Config
	hold := 0.4
	if world == "any wheel" {
		c = WheelTuneEngineTest_Config_random(seed)
	} else {
		//theRealDraggingWheelTunes, aWheelWhoseBeltsCatchTunes
		c = NewWheelTuneEngineTest_Config()
		c.Seed, c.Accel, c.Kv, c.Ks = seed, 125, 0.0022, 0.3
		c.F0, c.F1, c.F2, c.Stuck, c.Wander, c.Resistance = 1.6, 3.2, 0.5, 4, 0.25, 0.2
		c.OpenVolts = 12.5 + 0.7*float64(seed%2)
		hold = 0.6
	}
	if world == "catching belts" {
		c.Wander, c.Catches, c.CatchVolts = 0.3, 2.5, 4+4*float64(seed/2%2)
		//that test asks for a finished tune, no more: a catch while it measures moves the numbers
		hold = 1
	}
	run := NewWheelTuneEngineTest_Run(c)
	defer run.Close()
	e := run.Tune()
	ok := e.Stage == robot.WheelTuneEngine_Stage_DONE && e.Valid && run.Rig.Top <= WheelTuneEngineTest_TOP_SPEED
	took := run.Rig.Time
	if ok {
		accel := e.Model.Acceleration(1000, 1, 11.5, 0)/run.Rig.TrueAccel(1000, 11.5) - 1
		ok = math.Abs(e.Model.HoldVolts(1450, 0)-run.Rig.TrueHoldVolts(1450)) <= hold && math.Abs(accel) <= 0.3*hold
	}
	if ok && world == "any wheel" {
		ok = WheelTuneEngineTest_closedLoop(run) == ""
	}
	res := scorers.Result{Cost: took, Metrics: map[string]float64{"passed": 1, "seconds": took, "top": run.Rig.Top}}
	if !ok {
		res.Cost += 120
		res.Metrics["passed"] = 0
	}
	return res, nil
}
