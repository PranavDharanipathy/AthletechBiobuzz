package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

type TurretRouteTest struct{}

func NewTurretRouteTest() *TurretRouteTest { return &TurretRouteTest{} }

// 20280512-221735-RedTeleOp: turret at -126, relocalize at the GARDEN, aim snaps to 130. It went for -200 then swung a full turn
func (trt *TurretRouteTest) RelocalizationGoesStraightToTheNewAim() {
	route := robot.NewTurretRoute()
	t := 0.0
	for range 20 {
		route.Update(-126, 0, -126, -200, 200, 5, t)
		t += 0.03
	}
	for range 40 {
		tt := route.Update(130.2, 0, -126, -200, 200, 5, t)
		jrt.Assert_assertEquals_double_double_double(130.2, tt, 1e-9)
		jrt.Assert_assertFalse_boolean(route.HasSwung())
		t += 0.03
	}
}

// the closed-form pick against trying every turn, turret anywhere (even past the ends on the hard-limit margin)
func (trt *TurretRouteTest) PickMatchesTryingEveryTurn() {
	rng := jrt.NewRandom(1)
	for range 200000 {
		aim := rng.NextDouble()*360 - 180
		now := rng.NextDouble()*440 - 220
		best := jrt.Double_NaN
		for k := int32(-3); k <= 3; k++ {
			c := aim + float64(360*k)
			if c < -200 || c > 200 {
				continue
			}
			if best != best || math.Abs(c-now) < math.Abs(best-now) {
				best = c
			}
		}
		jrt.Assert_assertEquals_double_double_double(best, robot.NewTurretRoute().Update(aim, 0, now, -200, 200, 5, 0), 1e-9)
	}
}

// a spin still follows round past +-180 instead of jumping back
func (trt *TurretRouteTest) SmoothSpinStillFollowsRound() {
	route := robot.NewTurretRoute()
	aim, t, tt := 150.0, 0.0, 0.0
	for range 15 {
		tt = route.Update(aim, 100, tt, -200, 200, 5, t)
		aim = either(aim+3 > 180, aim+3-360, aim+3)
		t += 0.03
	}
	jrt.Assert_assertEquals_double_double_double(192, tt, 1e-9)
}

func runTurretRouteTest(t *testing.T, name string, test func(*TurretRouteTest)) {
	t.Helper()
	jrt.RunTest(t, "TurretRouteTest."+name, func(r *jrt.TestRun) {
		c := NewTurretRouteTest()
		r.Test(func() { test(c) })
	})
}

func TestTurretRouteTest_pickMatchesTryingEveryTurn(t *testing.T) {
	runTurretRouteTest(t, "pickMatchesTryingEveryTurn", (*TurretRouteTest).PickMatchesTryingEveryTurn)
}

func TestTurretRouteTest_relocalizationGoesStraightToTheNewAim(t *testing.T) {
	runTurretRouteTest(t, "relocalizationGoesStraightToTheNewAim", (*TurretRouteTest).RelocalizationGoesStraightToTheNewAim)
}

func TestTurretRouteTest_smoothSpinStillFollowsRound(t *testing.T) {
	runTurretRouteTest(t, "smoothSpinStillFollowsRound", (*TurretRouteTest).SmoothSpinStillFollowsRound)
}
