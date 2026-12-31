package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

type AimProfileTest struct{}

func NewAimProfileTest() *AimProfileTest { return &AimProfileTest{} }

// the load's aim against the 2028-05-15 match TeleOps (9 runs, 2317 s), both measured by MatchLoadMeter
const AimProfileTest_LOOP float64 = 0.0285

func AimProfileTest_profile() *robot.AimProfile {
	return robot.NewAimProfile(1)
}

func AimProfileTest_step(a *robot.AimProfile, t float64) {
	a.Update(t, 0, 170, 0.32, 0.32, 72, 1.2, 360)
}

func (apt *AimProfileTest) MeasuredLikeAMatchLogItLooksLikeTheMatch() {
	real_ := robot.NewMatchLoadMeter(10, 50, 1, 0.02, 0.04)
	MatchLoadMeterTest_feedAll(real_)
	want := real_.Finish()
	for range atOnce(3, func(i int32) bool {
		a := robot.NewAimProfile(int64(i + 1))
		m := robot.NewMatchLoadMeter(10, 50, 1, 0.02, 0.04)
		for t := 0.0; t < 1800; t += AimProfileTest_LOOP {
			AimProfileTest_step(a, t)
			m.T = t
			m.TurretTarget = a.Angle()
			m.TurretPosition = a.Angle()
			m.Add()
		}
		r := m.Finish()
		AimProfileTest_close(want, r, "duty.turret_moving_share", 0.04)
		AimProfileTest_close(want, r, "duty.turret_rate_median", 8)
		AimProfileTest_close(want, r, "duty.turret_rate_sigma", 0.2)
		AimProfileTest_close(want, r, "duty.turret_move_seconds", 0.1)
		AimProfileTest_close(want, r, "duty.turret_still_seconds", 0.08)
		return true
	}) {
	}
}

func AimProfileTest_close(want, got *jrt.Map[string, string], key string, tolerance float64) {
	jrt.Assert_assertEquals_String_double_double_double(key, jrt.Double_parseDouble(want.Get(key)), jrt.Double_parseDouble(got.Get(key)), tolerance)
}

func (apt *AimProfileTest) StaysInsideItsSpanAndUnderItsTopRate() {
	a := AimProfileTest_profile()
	moved := false
	for t := 0.0; t < 1800; t += AimProfileTest_LOOP {
		AimProfileTest_step(a, t)
		jrt.Assert_assertTrue_boolean(math.Abs(a.Angle()) <= 170+1e-9)
		jrt.Assert_assertTrue_boolean(math.Abs(a.Rate()) <= 360+1e-9)
		moved = a.IsMoving() || moved
	}
	jrt.Assert_assertTrue_boolean(moved)
}

func (apt *AimProfileTest) SameSeedSameTraceAndResetReplays() {
	a := AimProfileTest_profile()
	b := AimProfileTest_profile()
	first := make([]float64, 2000)
	for k := range int32(2000) {
		AimProfileTest_step(a, float64(k)*AimProfileTest_LOOP)
		AimProfileTest_step(b, float64(k)*AimProfileTest_LOOP)
		jrt.Assert_assertEquals_double_double_double(a.Angle(), b.Angle(), 0)
		first[k] = a.Angle()
	}
	a.Reset(1000, 0)
	for k := range int32(2000) {
		AimProfileTest_step(a, 1000+float64(k)*AimProfileTest_LOOP)
		jrt.Assert_assertEquals_double_double_double(first[k], a.Angle(), 1e-6)
	}
}

func (apt *AimProfileTest) NoMoveTimeOrNoSpanHoldsTheCenter() {
	a := AimProfileTest_profile()
	for t := 0.0; t < 60; t += AimProfileTest_LOOP {
		a.Update(t, 12, 170, 0, 0.32, 56, 1.2, 360)
		jrt.Assert_assertEquals_double_double_double(12, a.Angle(), 0)
		jrt.Assert_assertFalse_boolean(a.IsMoving())
	}
	b := AimProfileTest_profile()
	for t := 0.0; t < 60; t += AimProfileTest_LOOP {
		b.Update(t, -30, 0, 0.5, 0.32, 56, 1.2, 360)
		jrt.Assert_assertEquals_double_double_double(-30, b.Angle(), 0)
		jrt.Assert_assertEquals_double_double_double(0, b.Rate(), 0)
	}
}

func (apt *AimProfileTest) ALongGapIsCaughtUpWithoutLeavingTheSpan() {
	a := AimProfileTest_profile()
	AimProfileTest_step(a, 0)
	AimProfileTest_step(a, 600)
	jrt.Assert_assertTrue_boolean(math.Abs(a.Angle()) <= 170+1e-9)
}

func runAimProfileTest(t *testing.T, name string, test func(*AimProfileTest)) {
	t.Helper()
	jrt.RunTest(t, "AimProfileTest."+name, func(r *jrt.TestRun) {
		c := NewAimProfileTest()
		r.Test(func() { test(c) })
	})
}

func TestAimProfileTest_staysInsideItsSpanAndUnderItsTopRate(t *testing.T) {
	runAimProfileTest(t, "staysInsideItsSpanAndUnderItsTopRate", (*AimProfileTest).StaysInsideItsSpanAndUnderItsTopRate)
}

func TestAimProfileTest_noMoveTimeOrNoSpanHoldsTheCenter(t *testing.T) {
	runAimProfileTest(t, "noMoveTimeOrNoSpanHoldsTheCenter", (*AimProfileTest).NoMoveTimeOrNoSpanHoldsTheCenter)
}

func TestAimProfileTest_sameSeedSameTraceAndResetReplays(t *testing.T) {
	runAimProfileTest(t, "sameSeedSameTraceAndResetReplays", (*AimProfileTest).SameSeedSameTraceAndResetReplays)
}

func TestAimProfileTest_measuredLikeAMatchLogItLooksLikeTheMatch(t *testing.T) {
	runAimProfileTest(t, "measuredLikeAMatchLogItLooksLikeTheMatch", (*AimProfileTest).MeasuredLikeAMatchLogItLooksLikeTheMatch)
}

func TestAimProfileTest_aLongGapIsCaughtUpWithoutLeavingTheSpan(t *testing.T) {
	runAimProfileTest(t, "aLongGapIsCaughtUpWithoutLeavingTheSpan", (*AimProfileTest).ALongGapIsCaughtUpWithoutLeavingTheSpan)
}
