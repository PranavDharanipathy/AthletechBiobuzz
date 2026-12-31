package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// LM3 (2026-12-12) audit: one test per logic bug found
type MatchFixesTest struct{}

func NewMatchFixesTest() *MatchFixesTest { return &MatchFixesTest{} }

// an aim resting 3 deg past the end sat clamped there "on target": it must swing to the same way round, once
func (m *MatchFixesTest) AnAimParkedPastAnEndSwings() {
	for past := 0.6; past < 30; past += 0.7 {
		route := robot.NewTurretRoute()
		turret, target, t := 195.0, 0.0, 0.0
		var swings int32
		last := jrt.Double_NaN
		for i := range int32(300) {
			aim := either(i < 20, 195, 200+past)
			target = route.Update(either(aim > 180, aim-360, aim), 0, turret, -165, 200, 5, t)
			to := fmax(-165, fmin(200, target))
			if last == last && math.Abs(to-last) > 90 {
				swings++
			}
			last = to
			turret += fmax(-9, fmin(9, to-turret))
			t += 0.03
		}
		jrt.Assert_assertEquals_String_long_long("past "+jrt.Str_double(past), 1, int64(swings))
		jrt.Assert_assertEquals_String_double_double_double("past "+jrt.Str_double(past), 200+past-360, turret, 0.01)
	}
}

// a wheel that never gets into the window: the gate lets one ball go after maxHold instead of eating the trigger press
func (m *MatchFixesTest) TheFeedGateNeverHoldsForever() {
	g := robot.NewFeedGate()
	g.MaxHold = 0.8
	first := jrt.Double_NaN
	for t := 0.0; t < 3; t += 0.03 {
		open := g.Update(t, true, 1500, func(s float64, hits []float64, balls int32) float64 { return 1350 }, jrt.Double_NaN, 0.34, 0.15, 40, 40)
		if open && first != first {
			first = t
		}
	}
	jrt.Assert_assertEquals_double_double_double(0.8, first, 0.07)
	jrt.Assert_assertTrue_boolean(g.Forced >= 1)
	judged := robot.NewFeedGate()
	for t := 0.0; t < 3; t += 0.03 {
		jrt.Assert_assertFalse_boolean(judged.Update(t, true, 1500, func(s float64, hits []float64, balls int32) float64 { return 1350 }, jrt.Double_NaN, 0.34, 0.15, 40, 40))
	}
}

// full sticks: no wheel past full power
func (m *MatchFixesTest) WheelsNeverPassFullPower() {
	for f := -1.0; f <= 1; f += 0.25 {
		for l := -1.0; l <= 1; l += 0.25 {
			for w := -1.0; w <= 1; w += 0.25 {
				d := robot.DriveController_divisor(f, l, w)
				jrt.Assert_assertTrue_boolean(d >= 1)
				jrt.Assert_assertTrue_boolean((math.Abs(f)+math.Abs(l)+math.Abs(w))/d <= 1+1e-9)
			}
		}
	}
	jrt.Assert_assertEquals_double_double_double(1, robot.DriveController_divisor(0.3, 0.2, 0.1), 0)
}

// a turret learned to be 0.5 V stickier, pushed 0.7 V over the constant: not a jam. A real jam is still cut
func (m *MatchFixesTest) AStickierTurretIsNotCutAsJammed() {
	s := robot.NewTurretSafety()
	s.LearnedFriction = 0.5
	jrt.Assert_assertFalse_boolean(MatchFixesTest_cut(s, 0.7, 1))
	jrt.Assert_assertTrue_boolean(MatchFixesTest_cut(robot.NewTurretSafety(), 0.7, 1))
	s = robot.NewTurretSafety()
	s.LearnedFriction = 0.5
	jrt.Assert_assertTrue_boolean(MatchFixesTest_cut(s, 2, 0.4))
}

func MatchFixesTest_cut(s *robot.TurretSafety, over, seconds float64) bool {
	for i := range int32(200) {
		s.Apply(float64(i)*0.03, float64(either[int32](i > 60, 2, 0)), float64(i*20), 0)
	}
	at := 200 * 0.03
	for t := 0.0; t < seconds; t += 0.03 {
		s.Apply(at+t, robot.TurretConstants_TURRET_BREAKAWAY_FRICTION+over, 4000, 0)
	}
	return s.Frozen
}

// the pulses must end before the cutoff calls them a jam
func (m *MatchFixesTest) PulsesAreShorterThanTheCutoff() {
	hardest := robot.TurretConstants_TURRET_PULSE_OVER_BREAKAWAY_VOLTS * robot.TurretConstants_TURRET_PULSE_MAX_SCALE
	jrt.Assert_assertTrue_String_boolean("only the slow cutoff may count them: "+jrt.Str_double(hardest), hardest < robot.TurretConstants_TURRET_FROZEN_ENCODER_FAST_OVER_BREAKAWAY_VOLTS)
	jrt.Assert_assertTrue_String_boolean("plus a slow loop", robot.TurretConstants_TURRET_PULSE_LONGEST_SECONDS+0.05 < robot.TurretConstants_TURRET_FROZEN_ENCODER_SECONDS)
}

func (m *MatchFixesTest) TurretScaleIsTheGearsWhenTheCalibrationAgrees() {
	jrt.Assert_assertEquals_double_double_double(4000*4/360.0, robot.ShooterConstants_TURRET_TICKS_PER_DEGREE, 0.8887999999999999)
}

func runMatchFixesTest(t *testing.T, name string, test func(*MatchFixesTest)) {
	t.Helper()
	jrt.RunTest(t, "MatchFixesTest."+name, func(r *jrt.TestRun) {
		c := NewMatchFixesTest()
		r.Test(func() { test(c) })
	})
}

func TestMatchFixesTest_turretScaleIsTheGearsWhenTheCalibrationAgrees(t *testing.T) {
	runMatchFixesTest(t, "turretScaleIsTheGearsWhenTheCalibrationAgrees", (*MatchFixesTest).TurretScaleIsTheGearsWhenTheCalibrationAgrees)
}

func TestMatchFixesTest_aStickierTurretIsNotCutAsJammed(t *testing.T) {
	runMatchFixesTest(t, "aStickierTurretIsNotCutAsJammed", (*MatchFixesTest).AStickierTurretIsNotCutAsJammed)
}

func TestMatchFixesTest_pulsesAreShorterThanTheCutoff(t *testing.T) {
	runMatchFixesTest(t, "pulsesAreShorterThanTheCutoff", (*MatchFixesTest).PulsesAreShorterThanTheCutoff)
}

func TestMatchFixesTest_wheelsNeverPassFullPower(t *testing.T) {
	runMatchFixesTest(t, "wheelsNeverPassFullPower", (*MatchFixesTest).WheelsNeverPassFullPower)
}

func TestMatchFixesTest_theFeedGateNeverHoldsForever(t *testing.T) {
	runMatchFixesTest(t, "theFeedGateNeverHoldsForever", (*MatchFixesTest).TheFeedGateNeverHoldsForever)
}

func TestMatchFixesTest_anAimParkedPastAnEndSwings(t *testing.T) {
	runMatchFixesTest(t, "anAimParkedPastAnEndSwings", (*MatchFixesTest).AnAimParkedPastAnEndSwings)
}
