package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// found by the mutants (2026-12-30), fixed the same day

// WheelTuneEngine.check(), phases 3 and 4: `fast` (speed >= 1800) counts a motor as pushing (alone = 1000) even when the wheel was that
// fast before the motor was tried, so with little drag a dead motor passes on a later try and the run ends DONE, valid
func TestFixedBugTest_aDeadMotorPassesOnAWheelWithLittleDrag(t *testing.T) {
	for motor := 1; motor <= 2; motor++ {
		name := either(motor == 1, "motor1", "motor2")
		t.Run(name, func(t *testing.T) {
			promise(t, "FixedBugTest."+name, func() {
				tuneWith(NewWheelTuneEngineTest_Config(), nil, func(e *robot.WheelTuneEngine, r *WheelTuneEngineTest_Rig) bool {
					return hasNote(e, "step check passed")
				}, func(r *WheelTuneEngineTest_Rig) {
					either(motor == 1, r.First, r.Second).PowerCut = true
				}, func(run *WheelTuneEngineTest_Run) {
					e := run.Engine
					must(e.Stage == robot.WheelTuneEngine_Stage_FAILED && !e.Valid, "motor %d has no power any more: %s", motor, WheelTuneEngineTest_report(run))
					must(jrt.String_contains(e.Failure, name[:5]+" "+name[5:]), "%s", e.Failure)
				})
			})
		})
	}
}

// TurretController.reset() keeps measuredVelocity, so its first loop judges the error at position + 0.03 s x the speed from before
func TestFixedBugTest_resetKeepsTheOldTurretSpeed(t *testing.T) {
	promise(t, "FixedBugTest.resetKeepsTheOldTurretSpeed", func() {
		fresh, tpd := newTurretController()
		c, _ := newTurretController()
		for k := range 20 {
			c.Update(0.03, 90*tpd, 0, 6*float64(k)*tpd)
		}
		c.Reset()
		got, want := c.Update(0.03, 20*tpd, 0, 10*tpd), fresh.Update(0.03, 20*tpd, 0, 10*tpd)
		must(math.Abs(got-want) < 0.01, "10 deg to go, first loop after a reset: %.2f V, a new controller sends %.2f V", got, want)
	})
}

// PoseFilter: what counts as a jump grows with 135 t^2, so after 0.7 s without a good read one garbage read anywhere on the field is a pose
func TestFixedBugTest_oneGarbageReadAfterADropoutIsAPose(t *testing.T) {
	promise(t, "FixedBugTest.oneGarbageReadAfterADropoutIsAPose", func() {
		f, now := filterAt(40, 50, 1)
		for end := now + 0.75; now < end; now += 0.03 {
			f.Update(0, 0, 0, 0, 0, 0, now)
		}
		f.Update(90, 10, 1, 0, 0, 0, now)
		must(f.X() == 40 && f.Y() == 50, "standing still, 0.75 s of zeros, one read 64 in away: the pose is (%.0f, %.0f), lost %v", f.X(), f.Y(), f.IsLost())
	})
}
