package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// whatever the aim does, the turret is never sent past its travel, and inside it it points where the aim does
func TestTurretRoutePromiseTest_neverSentPastTheTravel(t *testing.T) {
	promise(t, "TurretRoutePromiseTest.neverSentPastTheTravel", func() {
		low, high, margin := robot.ShooterConstants_MIN_TURRET_POSITION_IN_DEGREES, robot.ShooterConstants_MAX_TURRET_POSITION_IN_DEGREES, robot.ShooterConstants_TURRET_SWING_MARGIN_DEGREES
		clamped := 0
		for seed := range 20 {
			random := jrt.NewRandom(int64(seed))
			route := robot.NewTurretRoute()
			aim, rate, turret := 360*random.NextDouble()-180, 0.0, 0.0
			for k := range 4000 {
				if k%40 == 0 {
					rate = either(random.NextDouble() < 0.3, 0, 60*random.NextGaussian())
				}
				aim += rate * promiseLoop
				turret = route.Update(aim, rate, turret, low, high, margin, float64(k)*promiseLoop)
				must(turret >= low && turret <= high, "seed %d, %.1f s: sent to %.1f deg, the travel is %.0f..%.0f", seed, float64(k)*promiseLoop, turret, low, high)
				if route.IsOutside(low, high) {
					clamped++
					continue
				}
				off := math.Remainder(turret-aim, 360)
				must(math.Abs(off) < 1e-6, "seed %d, %.1f s: %.1f deg isn't where the aim points", seed, float64(k)*promiseLoop, turret)
			}
		}
		must(clamped > 100, "the aim was hardly ever past an end (%d loops): this shows nothing", clamped)
	})
}

// a full turn takes most of a second: an aim that goes back and forth over the seam can't have it swing each time
func TestTurretRoutePromiseTest_neverTwoSwingsInARow(t *testing.T) {
	promise(t, "TurretRoutePromiseTest.neverTwoSwingsInARow", func() {
		low, high, margin := robot.ShooterConstants_MIN_TURRET_POSITION_IN_DEGREES, robot.ShooterConstants_MAX_TURRET_POSITION_IN_DEGREES, robot.ShooterConstants_TURRET_SWING_MARGIN_DEGREES
		route := robot.NewTurretRoute()
		pastTop := high + margin + 1
		//the same place as low - margin - 1, once it has swung
		pastBottom := low - margin - 1 + 360
		aim, turret, last := high-1, high-1, math.Inf(-1)
		swings := 0
		for k := range 800 {
			now := float64(k) * promiseLoop
			if k == 10 {
				aim = pastTop
			}
			turret = route.Update(aim, 0, turret, low, high, margin, now)
			if !route.HasSwung() {
				continue
			}
			must(now-last >= robot.TurretRoute_SWING_COOLDOWN-1e-9, "swung again after %.2f s", now-last)
			swings++
			last = now
			aim = either(aim == pastTop, pastBottom, pastTop)
		}
		must(swings >= 5, "only %d swings: it never leaves the end", swings)
	})
}
