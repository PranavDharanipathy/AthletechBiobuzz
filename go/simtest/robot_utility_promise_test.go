package simtest

import (
	"fmt"
	"math"
	"testing"

	"biobuzz/gen/robot"
)

func TestMathUtilPromiseTest_approachNeverMovesAway(t *testing.T) {
	promise(t, "MathUtilPromiseTest.approachNeverMovesAway", func() {
		for _, from := range []float64{-3, 0, 0.2, 5} {
			for _, to := range []float64{-4, 0, 0.1, 6} {
				x := from
				for range 200 {
					next := robot.MathUtil_approach(x, to, 0.1)
					must(math.Abs(next-x) <= 0.1+1e-12, "from %.2f to %.2f: a step of %.2f", from, to, next-x)
					must(x == to || math.Abs(next-to) < math.Abs(x-to), "from %.2f to %.2f: it went from %.2f to %.2f", from, to, x, next)
					x = next
				}
				must(x == to, "from %.2f it never got to %.2f: %.2f", from, to, x)
			}
		}
	})
}

// power is -1..1 both ways, and nonsense volts are no power
func TestVoltageCompensatorPromiseTest_powerStaysInRange(t *testing.T) {
	promise(t, "VoltageCompensatorPromiseTest.powerStaysInRange", func() {
		v := robot.NewVoltageCompensator(0, 0, 12)
		v.AddSample(10, 0)
		for _, c := range [][2]float64{{5, 0.5}, {-5, -0.5}, {30, 1}, {-30, -1}, {math.NaN(), 0}, {math.Inf(-1), 0}} {
			got := v.ToPower(c[0])
			must(got == c[1], "%.0f V on a 10 V battery is power %.2f, not %.2f", c[0], c[1], got)
		}
	})
}

// more hubs than it has room for: the first ones keep their dates, the rest aren't dated, nothing breaks. clear: nobody is
func TestCountStampsPromiseTest_tooManyHubsBreakNothing(t *testing.T) {
	promiseThen(t, "CountStampsPromiseTest.tooManyHubsBreakNothing", func() {
		robot.CountStamps_clear()
		hub := func(k int32) string { return fmt.Sprintf("hub %d", k) }
		for round := range 3 {
			for k := range robot.CountStamps_HUBS + 2 {
				robot.CountStamps_put(hub(k), float64(10*round)+float64(k))
			}
		}
		for k := range robot.CountStamps_HUBS + 2 {
			at := robot.CountStamps_of(hub(k))
			must(at == 20+float64(k) || k >= robot.CountStamps_HUBS && at != at, "%s was read at %.0f, it says %.0f", hub(k), 20+float64(k), at)
		}
		robot.CountStamps_clear()
		at := robot.CountStamps_of(hub(0))
		must(at != at, "cleared, and it still has a date of the run before: %.0f", at)
	}, robot.CountStamps_clear)
}

// the opening is the same on both sides, and a ball has to clear every edge
func TestCellGeometryPromiseTest_aBallOnAnyEdgeIsOut(t *testing.T) {
	promise(t, "CellGeometryPromiseTest.aBallOnAnyEdgeIsOut", func() {
		ball := robot.CellGeometry_POLLEN_RADIUS
		for u := -14.0; u <= 14; u += 0.25 {
			for h := -4.0; h <= 18; h += 0.25 {
				in := robot.CellGeometry_inside(u, h, ball)
				must(in == robot.CellGeometry_inside(-u, h, ball), "%.2f in off the middle, %.2f up: in on one side, out on the other", u, h)
				if in {
					//20 wide, straight sides to 7.61, peak at 14 (docs/FIELD.md)
					must(math.Abs(u) <= 10-ball+1e-9 && h >= ball && h <= 14, "a ball %.2f in off the middle, %.2f up can't go in", u, h)
				}
			}
		}
		must(robot.CellGeometry_inside(0, robot.CellGeometry_AIM_H, ball), "the aim point goes in")
	})
}
