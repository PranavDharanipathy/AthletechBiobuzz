package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/internal/tools/shottable"
	"biobuzz/jrt"
)

// `bb shot-table fit` is the Shot Tuner's own fit on counts typed by hand: the same table for the same balls. The tuner also allows for
// a wrong position (newPosition), the tool takes the distances as they are
func TestShotTableTool_isTheRobotsFit(t *testing.T) {
	promise(t, "ShotTableTool.isTheRobotsFit", func() {
		type burst struct {
			d, wheel        float64
			short, in, long int32
		}
		cases := [][]burst{
			{},
			//the robot's own, 2028-06-29
			{{45.4, 1472, 0, 4, 0}, {45.4, 1459, 0, 4, 0}, {66.3, 1582, 0, 1, 3}, {66.3, 1469, 0, 4, 0}, {33.1, 1950, 0, 4, 0}},
		}
		rnd := jrt.NewRandom(12)
		for range 6 {
			var c []burst
			for range 5 {
				b := burst{d: 33 + 39*rnd.NextDouble(), wheel: 1400 + 300*rnd.NextDouble()}
				for range 4 {
					switch u := rnd.NextDouble(); {
					case u < 0.2:
						b.short++
					case u < 0.8:
						b.in++
					default:
						b.long++
					}
				}
				c = append(c, b)
			}
			cases = append(cases, c)
		}
		for i, c := range cases {
			fit := robot.NewShotTableFit()
			tool, err := shottable.NewFit(math.NaN(), 1)
			must(err == nil, "%v", err)
			for _, b := range c {
				must(fit.Add(b.d, b.wheel, b.short, b.in, b.long), "%v", b)
				tool.Add(b.d, b.wheel, float64(b.short), float64(b.in), float64(b.long))
			}
			for d := 33.0; d <= 72; d += 3 {
				speed, sd, _ := tool.At(d)
				must(math.Abs(speed-fit.Velocity(d)) < 0.5 && math.Abs(sd-fit.Sd(d)) < 1e-4, "case %d at %.0f in: the tool says %.2f +-%.4f, the robot %.2f +-%.4f", i, d, speed, sd, fit.Velocity(d), fit.Sd(d))
			}
		}
	})
}
