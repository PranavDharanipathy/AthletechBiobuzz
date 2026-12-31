package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// "turns too much": after a robot turn-stop the turret ran 6-16 deg past (median 5.6-12.4 over 132-182 turns, WIPTests 23:00-23:45).
// The robot turns, then stops at ROBOT_ACCEL; the aim holds a field direction; the controller gets the aim rate fed forward as the Shooter does
type TurretTurnStopTest struct{}

func NewTurretTurnStopTest() *TurretTurnStopTest { return &TurretTurnStopTest{} }

const (
	TurretTurnStopTest_H           float64 = 0.0005
	TurretTurnStopTest_LOOP        float64 = 0.040
	TurretTurnStopTest_ROBOT_ACCEL float64 = 1400
	// aim rate noise from the Pinpoint while still (WIPTest 23:45): readings step ~2.5 deg/s apart, wander sd ~9
	TurretTurnStopTest_RATE_STEP   float64 = 2.5
	TurretTurnStopTest_RATE_WANDER float64 = 9
)

var (
	TurretTurnStopTest_plant = TurretPlants_params_double_double(1, 1)
	TurretTurnStopTest_CASES = [][]float64{{70, 300}, {-45, 200}, {30, 150}, {90, 340}, {-120, 250}, {20, 100}, {-60, 340}, {180, 320}}
)

type TurretTurnStopTest_Tweak = func(c *robot.TurretController)

func TurretTurnStopTest_robot(u, dist, top, ramp, cruise float64) []float64 {
	if u <= 0 {
		return []float64{0, 0}
	}
	if u < ramp {
		return []float64{0.5 * TurretTurnStopTest_ROBOT_ACCEL * u * u, TurretTurnStopTest_ROBOT_ACCEL * u}
	}
	if u < ramp+cruise {
		return []float64{0.5*top*ramp + top*(u-ramp), top}
	}
	if u < 2*ramp+cruise {
		r := 2*ramp + cruise - u
		return []float64{dist - 0.5*TurretTurnStopTest_ROBOT_ACCEL*r*r, TurretTurnStopTest_ROBOT_ACCEL * r}
	}
	return []float64{dist, 0}
}

// {overshoot deg past the final aim, s from the stop to within 2 deg for good, rms deg during the turn}
func TurretTurnStopTest_turnStop(degrees, rate float64, tweak TurretTurnStopTest_Tweak) []float64 {
	tpd := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE
	turret := sim.NewCrServoTurret(TurretTurnStopTest_plant, 1)
	c := robot.NewTurretController()
	c.ApplyConstants(tpd)
	if tweak != nil {
		tweak(c)
	}
	sgn := jrt.Math_signum(degrees)
	dist := math.Abs(degrees)
	top := fmin(rate, math.Sqrt(TurretTurnStopTest_ROBOT_ACCEL*dist))
	ramp := top / TurretTurnStopTest_ROBOT_ACCEL
	cruise := (dist - top*ramp) / top
	start := 1.5
	stop := start + 2*ramp + cruise
	t, next, last, overshoot, settled, sq, wander := 0.0, 0.0, 0.0, 0.0, jrt.Double_NaN, 0.0, 0.0
	var n int32
	rnd := jrt.NewRandom(7)
	for t < stop+2 {
		now := TurretTurnStopTest_robot(t-start, dist, top, ramp, cruise)
		aim := -sgn * now[0] * tpd
		if t >= next {
			wander += -0.1*wander + TurretTurnStopTest_RATE_STEP*rnd.NextGaussian()
			volts := c.Update(t-last, aim, (-sgn*now[1]+fmax(-TurretTurnStopTest_RATE_WANDER, fmin(TurretTurnStopTest_RATE_WANDER, wander)))*tpd, turret.EncoderPosition())
			last = t
			next += TurretTurnStopTest_LOOP
			turret.Command(turretSent(t), volts, volts)
			if t >= start && t < stop {
				e := (aim - turret.Position()) / tpd
				sq += e * e
				n++
			}
		}
		turret.Step(t, TurretTurnStopTest_H)
		if t >= stop {
			past := sgn * (-sgn*dist*tpd - turret.Position()) / tpd
			overshoot = fmax(overshoot, past)
			if math.Abs(past) > 2 {
				settled = jrt.Double_NaN
			} else if settled != settled {
				settled = t - stop
			}
		}
		t += TurretTurnStopTest_H
	}
	return []float64{overshoot, settled, math.Sqrt(sq / float64(max(1, n)))}
}

// 10 s holding a still aim with a noisy fed-forward rate: {rms deg, volt sign flips per s, largest swing deg}
func TurretTurnStopTest_hold(tweak TurretTurnStopTest_Tweak) []float64 {
	tpd := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE
	turret := sim.NewCrServoTurret(TurretTurnStopTest_plant, 3)
	c := robot.NewTurretController()
	c.ApplyConstants(tpd)
	if tweak != nil {
		tweak(c)
	}
	turret.Place_double(-0.6 * tpd)
	rnd := jrt.NewRandom(11)
	t, next, last, wander, sq, lastVolts, flips, worst := 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0
	var n int32
	for t < 12 {
		if t >= next {
			wander += -0.1*wander + TurretTurnStopTest_RATE_STEP*rnd.NextGaussian()
			volts := c.Update(t-last, 0, fmax(-TurretTurnStopTest_RATE_WANDER, fmin(TurretTurnStopTest_RATE_WANDER, wander))*tpd, turret.EncoderPosition())
			last = t
			next += TurretTurnStopTest_LOOP
			turret.Command(turretSent(t), volts, volts)
			if t > 2 {
				e := turret.Position() / tpd
				sq += e * e
				n++
				worst = fmax(worst, math.Abs(e))
				if volts*lastVolts < 0 {
					flips++
				}
			}
			if volts != 0 {
				lastVolts = volts // exact ok: 0 = not pushing
			}
		}
		turret.Step(t, TurretTurnStopTest_H)
		t += TurretTurnStopTest_H
	}
	return []float64{math.Sqrt(sq / float64(n)), flips / 10, worst}
}

func TurretTurnStopTest_summary(tweak TurretTurnStopTest_Tweak) string {
	o, worst, s, rms := 0.0, 0.0, 0.0, 0.0
	var unsettled int32
	for _, k := range TurretTurnStopTest_CASES {
		r := TurretTurnStopTest_turnStop(k[0], k[1], tweak)
		o += r[0] / float64(len(TurretTurnStopTest_CASES))
		worst = fmax(worst, r[0])
		if jrt.Double_isNaN(r[1]) {
			unsettled++
		} else {
			s += r[1]
		}
		rms += r[2] / float64(len(TurretTurnStopTest_CASES))
	}
	settledCount := int32(len(TurretTurnStopTest_CASES)) - unsettled
	h := TurretTurnStopTest_hold(tweak)
	return jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "overshoot mean %4.1f worst %4.1f deg, within 2 deg %.2f s (%d never), rms in the turn %.1f deg | hold rms %.2f deg, flips %.1f/s, worst %.1f", o, worst, either(settledCount > 0, s/float64(settledCount), jrt.Double_NaN), unsettled, rms, h[0], h[1], h[2])
}

func TurretTurnStopTest_stats(tweak TurretTurnStopTest_Tweak) []float64 {
	o, worst := 0.0, 0.0
	for _, k := range TurretTurnStopTest_CASES {
		r := TurretTurnStopTest_turnStop(k[0], k[1], tweak)
		o += r[0] / float64(len(TurretTurnStopTest_CASES))
		worst = fmax(worst, r[0])
	}
	h := TurretTurnStopTest_hold(tweak)
	return []float64{o, worst, h[0], h[1]}
}

func (ttst *TurretTurnStopTest) LeadHalvesTheTurnStopOvershootAndLeavesHoldingAlone() {
	off := func(c *robot.TurretController) { c.FeedLead = 0 }
	before := TurretTurnStopTest_stats(off)
	now := TurretTurnStopTest_stats(nil)
	jrt.System_out.Println_String("TURNSTOP lead off: " + TurretTurnStopTest_summary(off))
	jrt.System_out.Println_String("TURNSTOP as built: " + TurretTurnStopTest_summary(nil))
	jrt.Assert_assertTrue_String_boolean("mean overshoot at most 60% of no lead: "+jrt.Str_double(now[0])+" vs "+jrt.Str_double(before[0]), now[0] <= 0.6*before[0])
	jrt.Assert_assertTrue_String_boolean("worst overshoot better: "+jrt.Str_double(now[1])+" vs "+jrt.Str_double(before[1]), now[1] < before[1])
	jrt.Assert_assertTrue_String_boolean("holding no worse: rms "+jrt.Str_double(now[2])+" vs "+jrt.Str_double(before[2])+", flips "+jrt.Str_double(now[3])+" vs "+jrt.Str_double(before[3]), now[2] <= before[2]+0.05 && now[3] <= before[3]+0.2)
}

func (ttst *TurretTurnStopTest) Robust() {
	if jrt.System_getenv_String("TURNSTOP_SWEEP") == jrt.NullString {
		return
	}
	lead := func(c *robot.TurretController) {
		c.FeedLead = 0.12
		c.FeedLeadFilter = 1.0
	}
	names := []string{"gain x0.85", "gain x1.15", "sticky x1.25", "slow start 0.15 s"}
	ps := []*sim.CrServoTurret_Params{TurretPlants_params_double_double(0.85, 1), TurretPlants_params_double_double(1.15, 1), TurretPlants_params_double_double(1, 1.25), TurretPlants_params_double_double(1, 1)}
	ps[3].StartDelay = 0.15
	defer func() { TurretTurnStopTest_plant = TurretPlants_params_double_double(1, 1) }()
	for k := range ps {
		TurretTurnStopTest_plant = ps[k]
		v := jrt.Str(names[k])
		jrt.System_out.Println_String("TURNSTOP " + v + " now : " + TurretTurnStopTest_summary(nil))
		v2 := jrt.Str(names[k])
		jrt.System_out.Println_String("TURNSTOP " + v2 + " lead: " + TurretTurnStopTest_summary(lead))
	}
}

func (ttst *TurretTurnStopTest) Sweep() {
	if jrt.System_getenv_String("TURNSTOP_SWEEP") == jrt.NullString {
		return
	}
	for _, lead := range []float64{0, 0.04, 0.08, 0.12, 0.16} {
		for _, filter := range []float64{0.3, 0.6, 1} {
			l, f := lead, filter
			jrt.System_out.Println_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "TURNSTOP lead %.2f filter %.1f: ", lead, filter) + TurretTurnStopTest_summary(func(c *robot.TurretController) {
				c.FeedLead = l
				c.FeedLeadFilter = f
			}))
			if lead == 0 {
				break // exact ok: the off case once
			}
		}
	}
}

func runTurretTurnStopTest(t *testing.T, name string, test func(*TurretTurnStopTest)) {
	t.Helper()
	jrt.RunTest(t, "TurretTurnStopTest."+name, func(r *jrt.TestRun) {
		c := NewTurretTurnStopTest()
		r.Test(func() { test(c) })
	})
}

func TestTurretTurnStopTest_robust(t *testing.T) {
	runTurretTurnStopTest(t, "robust", (*TurretTurnStopTest).Robust)
}

func TestTurretTurnStopTest_leadHalvesTheTurnStopOvershootAndLeavesHoldingAlone(t *testing.T) {
	runTurretTurnStopTest(t, "leadHalvesTheTurnStopOvershootAndLeavesHoldingAlone", (*TurretTurnStopTest).LeadHalvesTheTurnStopOvershootAndLeavesHoldingAlone)
}

func TestTurretTurnStopTest_sweep(t *testing.T) {
	runTurretTurnStopTest(t, "sweep", (*TurretTurnStopTest).Sweep)
}
