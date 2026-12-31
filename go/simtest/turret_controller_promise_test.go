package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
)

func newTurretController() (*robot.TurretController, float64) {
	c := robot.NewTurretController()
	tpd := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE
	c.ApplyConstants(tpd)
	return c, tpd
}

// a turret that hardly moves gets longer pushes, but none that the dead-encoder cutoff takes for a jam (0.6 s ones once were), and the
// next length stays bounded, so it doesn't jump away when it's free again
func TestTurretControllerPromiseTest_pushesAreNeverTakenForAJam(t *testing.T) {
	promise(t, "TurretControllerPromiseTest.pushesAreNeverTakenForAJam", func() {
		near := robot.TurretConstants_TURRET_FRICTION_DEADBAND_DEGREES
		for _, off := range []float64{near + 0.3, near + 1.5, near + 3, -near - 3} {
			c, tpd := newTurretController()
			safety := robot.NewTurretSafety()
			safety.Apply(0, 0, 10, 0)
			most := robot.TurretConstants_TURRET_PULSE_MAX_SECONDS * robot.TurretConstants_TURRET_PULSE_MAX_SCALE
			pushes, pushing := 0, false
			for k := range 1500 {
				//every push moves it one count, there and back: the encoder is alive
				position := float64(pushes % 2)
				volts := c.Update(0.01, off*tpd, 0, position)
				must(volts*off >= 0, "%.1f deg to go and it pushes %.2f V", off, volts)
				if volts != 0 && !pushing {
					pushes++
				}
				pushing = volts != 0
				must(c.PulseLength <= most+1e-9, "%d pushes without a move and the next one is to last %.2f s", pushes, c.PulseLength)
				safety.LearnedFriction = c.FrictionTrim
				safety.Apply(2+0.01*float64(k), volts, position, c.PulsesWithoutCounts)
				must(!safety.Frozen, "%.1f deg off, push %d was taken for a jam", off, pushes)
			}
			must(pushes > 10, "only %d pushes in 15 s with the turret %.1f deg off", pushes, off)
		}
	})
}

// between deadband and release it depends on where it comes from: not there yet = keep pushing, been there = leave it alone
func TestTurretControllerPromiseTest_releaseOnlyCountsOnceItWasThere(t *testing.T) {
	promise(t, "TurretControllerPromiseTest.releaseOnlyCountsOnceItWasThere", func() {
		c, tpd := newTurretController()
		c.PulseEnabled = false
		c.FrictionDeadband, c.FrictionRelease = 0.5*tpd, 2*tpd
		push := func(off float64) float64 {
			c.Update(0.03, off*tpd, 0, 0)
			return c.S
		}
		must(push(1.2) > 0, "1.2 deg short, never been closer: it gave up")
		must(push(0.2) == 0, "0.2 deg off is there")
		must(push(1.2) == 0, "drifted to 1.2 deg: it starts pushing again before the release")
		must(push(2.5) > 0, "2.5 deg off is past the release")
	})
}

// a reset (woke, re-armed, re-zeroed) starts the slope over too
func TestTurretControllerPromiseTest_resetForgetsTheSlope(t *testing.T) {
	promise(t, "TurretControllerPromiseTest.resetForgetsTheSlope", func() {
		c, tpd := newTurretController()
		c.PulseEnabled = false
		c.KDFilter = 0.3
		for k := range 20 {
			c.Update(0.03, 90*tpd, 0, 4*float64(k)*tpd)
		}
		must(c.D != 0, "no D on a fast move: this shows nothing")
		c.Reset()
		c.Update(0.03, 30*tpd, 0, 10*tpd)
		must(c.D == 0, "the first loop after a reset has a D of %.1f from before it", c.D)
	})
}

// the stick's command `delay` ago is what turns the robot now. Before the first command it knows: that one, not one from a run before
func TestSpinPredictorPromiseTest_onlyThisRunsCommandsCount(t *testing.T) {
	promise(t, "SpinPredictorPromiseTest.onlyThisRunsCommandsCount", func() {
		const full, tau, delay = 6, 0.13, 0.06
		s := robot.NewSpinPredictor()
		for k := range 100 {
			s.Record(0.03*float64(k), -1)
		}
		s.Reset()
		s.Record(10, 1)
		s.Predict(10, 0, 0.1, full, tau, delay)
		must(s.FutureOmega > 0 && s.HeadingChange > 0, "told to turn left it foresees %.2f rad/s", s.FutureOmega)
		//the same loop's command recorded again and again: the ones before it stay known
		s.Reset()
		s.Record(10, -1)
		for range 100 {
			s.Record(10.03, 1)
		}
		s.Predict(10.03, 0, 0.02, full, tau, delay)
		must(s.FutureOmega < 0, "0.03 s after the stick changed the robot still turns right, it foresees %.2f rad/s", s.FutureOmega)
	})
}

// the voltage it saves for "front" is one the encoder can give, wherever the count started
func TestTurretAbsolutePromiseTest_frontIsARealVoltage(t *testing.T) {
	promise(t, "TurretAbsolutePromiseTest.frontIsARealVoltage", func() {
		const top, perTick = 3.3, 360.0 / 4000
		for _, way := range []float64{1, -1} {
			for front := -9000.0; front <= 9000; front += 700 {
				tracker := robot.NewTurretAbsolute_Tracker()
				volts := func(ticks float64) float64 {
					shaft := way*ticks*perTick + 40
					return (shaft - 360*math.Floor(shaft/360)) / 360 * top
				}
				for ticks := front - 3000; ticks <= front+3000; ticks += 50 {
					tracker.Update(volts(ticks), top, ticks)
				}
				got := tracker.FrontVolts(front, top)
				must(got >= 0 && got <= top, "front at %.0f ticks: %.2f V, the encoder gives 0..%.1f", front, got, top)
				off := robot.TurretAbsolute_turretDegrees(volts(front), top, got, way)
				must(math.Abs(off) < 0.01, "at the front it says %.2f deg", off)
			}
		}
	})
}
