package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
)

const promiseLoop = 0.025

// TurretSafety on an awake turret that has counted. Degrees and volts are + the way the travel's top end is
type safetyRig struct {
	s   *robot.TurretSafety
	now float64
}

func newSafetyRig() *safetyRig {
	r := &safetyRig{s: robot.NewTurretSafety()}
	r.at(0, 0)
	r.at(1, 0)
	r.now += robot.TurretConstants_TURRET_SERVO_WAKE_SECONDS
	r.at(0, 0)
	return r
}

func (r *safetyRig) at(degrees, volts float64) float64 {
	way := robot.ShooterConstants_TURRET_AIM_DIRECTION
	r.now += promiseLoop
	return way * r.s.Apply(r.now, way*volts, way*degrees*robot.ShooterConstants_TURRET_TICKS_PER_DEGREE, 0)
}

// loops for this long, or until it is cut
func (r *safetyRig) hold(degrees, volts, seconds float64) {
	for end := r.now + seconds; r.now < end-1e-9 && !r.s.Frozen; {
		r.at(degrees, volts)
	}
}

// enough for the slow cutoff, not for the fast one
func firmPush() float64 {
	return robot.TurretConstants_TURRET_BREAKAWAY_FRICTION + 0.5*(robot.TurretConstants_TURRET_FROZEN_ENCODER_OVER_BREAKAWAY_VOLTS+robot.TurretConstants_TURRET_FROZEN_ENCODER_FAST_OVER_BREAKAWAY_VOLTS)
}

func hardPush() float64 {
	return robot.TurretConstants_TURRET_BREAKAWAY_FRICTION + robot.TurretConstants_TURRET_FROZEN_ENCODER_FAST_OVER_BREAKAWAY_VOLTS + 1
}

// past an end + margin the wiring is next: only the way back
func TestTurretSafetyPromiseTest_pastEitherEndItOnlyDrivesBack(t *testing.T) {
	promise(t, "TurretSafetyPromiseTest.pastEitherEndItOnlyDrivesBack", func() {
		margin := robot.TurretConstants_TURRET_HARD_LIMIT_MARGIN_DEGREES
		for _, end := range []struct{ at, out float64 }{{robot.ShooterConstants_MAX_TURRET_POSITION_IN_DEGREES, 1}, {robot.ShooterConstants_MIN_TURRET_POSITION_IN_DEGREES, -1}} {
			r := newSafetyRig()
			past := end.at + end.out*(margin+1)
			must(r.at(end.at-end.out, 2*end.out) == 2*end.out, "inside the travel, near %.0f deg, it may go on", end.at)
			sent := r.at(past, 2*end.out)
			must(sent == 0, "at %.0f deg it still pushed %.1f V further out", past, sent)
			sent = r.at(past, -2*end.out)
			must(sent == -2*end.out, "at %.0f deg it must drive back: sent %.1f V", past, sent)
		}
	})
}

// until the encoder has really counted a push is capped; +-1 count of flicker isn't counting
func TestTurretSafetyPromiseTest_aSilentEncoderGetsACappedPush(t *testing.T) {
	promise(t, "TurretSafetyPromiseTest.aSilentEncoderGetsACappedPush", func() {
		cap := robot.TurretConstants_TURRET_BREAKAWAY_FRICTION + robot.TurretConstants_TURRET_UNCOUNTED_OVER_BREAKAWAY_VOLTS
		s := robot.NewTurretSafety()
		now := 0.0
		for k := range 20 {
			now += promiseLoop
			sent := s.Apply(now, float64(1-2*(k/5%2))*10, float64(k%2), 0)
			must(math.Abs(sent) <= cap+1e-9, "loop %d: %.2f V before the encoder ever counted (cap %.2f)", k, sent, cap)
		}
		s.Apply(now+promiseLoop, 0, 5*robot.ShooterConstants_TURRET_TICKS_PER_DEGREE, 0)
		sent := s.Apply(now+2*promiseLoop, 10, 6*robot.ShooterConstants_TURRET_TICKS_PER_DEGREE, 0)
		must(sent == 10, "it counts now, so nothing is capped: %.2f V", sent)
	})
}

// "not moving" is judged from where it last moved from, so a slow turret isn't a jam and a flickering jam is one
func TestTurretSafetyPromiseTest_aCreepIsNotAJamAndAFlickerIsNoMove(t *testing.T) {
	promise(t, "TurretSafetyPromiseTest.aCreepIsNotAJamAndAFlickerIsNoMove", func() {
		r := newSafetyRig()
		speed := 3 * robot.TurretConstants_TURRET_FROZEN_ENCODER_STILL_DEGREES / robot.TurretConstants_TURRET_FROZEN_ENCODER_FAST_SECONDS
		start := r.now
		for r.now < start+3 {
			r.at(speed*(r.now-start), hardPush())
			must(!r.s.Frozen, "cut after %.2f s though it turned at %.1f deg/s", r.now-start, speed)
		}
		r = newSafetyRig()
		start = r.now
		for k := 0; !r.s.Frozen; k++ {
			must(r.now < start+robot.TurretConstants_TURRET_FROZEN_ENCODER_SECONDS+0.1, "a jam with a flickering encoder was never cut")
			r.at(30+float64(k%2)/robot.ShooterConstants_TURRET_TICKS_PER_DEGREE, firmPush())
		}
		must(r.at(30, firmPush()) == 0, "cut means no push")
		must(r.s.GetLastVolts() == 0, "cut, but it says %.2f V went to the servos", r.s.GetLastVolts())
	})
}

// what the servos got is 0 from the very loop it is cut
func TestTurretSafetyPromiseTest_lastVoltsIsWhatTheServosGot(t *testing.T) {
	promise(t, "TurretSafetyPromiseTest.lastVoltsIsWhatTheServosGot", func() {
		way := robot.ShooterConstants_TURRET_AIM_DIRECTION
		r := newSafetyRig()
		for range 200 {
			sent := r.at(30, hardPush())
			must(way*r.s.GetLastVolts() == sent, "sent %.2f V, says %.2f V", sent, way*r.s.GetLastVolts())
		}
		must(r.s.Frozen, "a jam that lasts 5 s must be cut")
	})
}

// Y: everything starts over, the push before it doesn't count
func TestTurretSafetyPromiseTest_rearmingGivesTheWholeTimeAgain(t *testing.T) {
	promise(t, "TurretSafetyPromiseTest.rearmingGivesTheWholeTimeAgain", func() {
		r := newSafetyRig()
		most := robot.TurretConstants_TURRET_FROZEN_ENCODER_SECONDS
		r.hold(30, firmPush(), 0.7*most)
		must(!r.s.Frozen, "cut too early")
		r.s.Rearm()
		r.hold(30, firmPush(), 0.7*most)
		must(!r.s.Frozen, "cut %.2f s after re-arming, the push before it was still counted", 0.7*most)
		r.hold(30, firmPush(), most)
		must(r.s.Frozen, "still jammed: it must be cut again")
	})
}

// after a jam it won't push back into it until it has been well clear once
func TestTurretSafetyPromiseTest_noPushIntoTheJamUntilWellClear(t *testing.T) {
	promise(t, "TurretSafetyPromiseTest.noPushIntoTheJamUntilWellClear", func() {
		alive, fence, clear := robot.TurretConstants_TURRET_AUTO_REARM_DEGREES, robot.TurretConstants_TURRET_JAM_FENCE_DEGREES, robot.TurretConstants_TURRET_JAM_CLEAR_DEGREES
		for _, into := range []float64{1, -1} {
			r := newSafetyRig()
			jam := 30 * into
			r.hold(jam, into*hardPush(), 1)
			must(r.s.Frozen, "a jam must be cut")
			near := jam - into*0.5*(alive+fence)
			r.at(near, 0)
			must(!r.s.Frozen, "moved with nothing pushing: the encoder is alive, so it's on again")
			must(r.at(near, into) == 0, "it pushed back into the jam")
			must(r.at(near, -into) == -into, "away from the jam it may go")
			r.at(jam-into*0.5*(fence+clear), 0)
			must(r.at(jam-into*fence/3, into) == 0, "not well clear yet, so the jam still counts")
			r.at(jam-into*(clear+1), 0)
			must(r.at(jam-into*fence/3, into) == into, "it was %.0f deg clear, so the jam is over", clear+1)
		}
	})
}
