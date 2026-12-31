package simtest

import (
	"testing"

	"biobuzz/gen/robot"
)

// minOpen is only for a shot being fired: without one a wheel off its speed is never "ready"
func TestShotGatePromiseTest_aWheelOffItsSpeedIsNotReady(t *testing.T) {
	promise(t, "ShotGatePromiseTest.aWheelOffItsSpeedIsNotReady", func() {
		g := robot.NewShotGate(20, 20, 40, 40, 0.05, 0.1, 0)
		now := 0.0
		for ; now < 0.2; now += 0.02 {
			g.Update(now, 1450, 1450, false)
		}
		must(g.IsReady(), "0.2 s at the speed")
		must(!g.Update(now, 1450, 1250, false), "200 ticks/s slow and still ready")
	})
}

// a shot being fired keeps it open for minOpen, then the wheel's speed counts again; a pulse ends by itself
func TestShotGatePromiseTest_firingHoldsItOpenOnlySoLong(t *testing.T) {
	promise(t, "ShotGatePromiseTest.firingHoldsItOpenOnlySoLong", func() {
		for _, pulse := range []float64{0, 0.2} {
			g := robot.NewShotGate(20, 20, 40, 40, 0.05, 0.1, pulse)
			now := 0.0
			for ; now < 0.2; now += 0.01 {
				g.Update(now, 1450, 1450, false)
			}
			start := now
			speed := either(pulse > 0, 1450.0, 1250.0)
			for g.Update(now, 1450, speed, true) {
				must(now < start+1, "firing at %.0f with pulse %.1f it stays open for ever", speed, pulse)
				now += 0.01
			}
			want := fmax(pulse, 0.1)
			must(now-start > want-0.011 && now-start < want+0.021, "firing at %.0f with pulse %.1f it was open for %.2f s, want %.2f", speed, pulse, now-start, want)
		}
	})
}
