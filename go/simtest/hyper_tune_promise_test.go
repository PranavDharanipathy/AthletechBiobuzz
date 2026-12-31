package simtest

import (
	"testing"

	"biobuzz/gen/robot"
)

// close up the fast side of the window is much narrower than the slow side: a ball is judged by the side it was off to
func TestHyperTunePromiseTest_aBallIsJudgedByItsOwnSideOfTheWindow(t *testing.T) {
	promise(t, "HyperTunePromiseTest.aBallIsJudgedByItsOwnSideOfTheWindow", func() {
		for _, c := range []struct {
			below, above, off float64
			outside           int32
		}{{60, 20, -40, 0}, {60, 20, 40, 1}, {20, 60, 40, 0}, {20, 60, -40, 1}} {
			k := FlywheelBursts_copyCoefficients()
			f := robot.NewHyperTune_FlywheelTune(k, 0.35, 0.035, 165, 0.0005)
			now := 0.0
			for ; now < 1; now += 0.03 {
				f.Update_double_double_double_boolean(now, 1450, 1450, false)
			}
			f.Update_double_double_double_boolean(now, 1450, 1450, true)
			f.Contact(c.off, c.below, c.above)
			must(f.Contacts == 1, "the ball wasn't counted")
			must(f.Outside == c.outside, "%+.0f ticks/s with a window of -%.0f..+%.0f: outside %d, want %d", c.off, c.below, c.above, f.Outside, c.outside)
		}
	})
}
