package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// a person with 4-ball bursts at 45, 66 and 33 in (study_flight.md). Truth uses the grid's own flight, so the rates are optimistic
type ShotTableFitTest struct{}

func NewShotTableFitTest() *ShotTableFitTest { return &ShotTableFitTest{} }

const ShotTableFitTest_SURFACE float64 = 2 * jrt.Math_PI * 1.4173228346456694 / 28

type ShotTableFitTest_Robot struct {
	Random                       *jrt.Random
	Angle, Gain, Exponent, Pivot float64
}

func NewShotTableFitTest_Robot(seed int64) *ShotTableFitTest_Robot {
	r := &ShotTableFitTest_Robot{}
	// mixed: the first number of close seeds is nearly the same, so every robot had the same hood
	r.Random = jrt.NewRandom(seed * (-7046029254386353131))
	r.Angle = 60 + 16*r.Random.NextDouble()
	r.Gain = 0.42 + 0.11*r.Random.NextDouble()
	r.Exponent = 1 + 0.07*r.Random.NextGaussian()
	r.Pivot = r.Launch(45, 0)
	return r
}

// launch in/s of aim (0), low (1), high (2)
func (r *ShotTableFitTest_Robot) Launch(distance float64, which int32) float64 {
	x := (r.Angle - robot.ShotLaunchGrid_ANGLE_MIN) / robot.ShotLaunchGrid_ANGLE_STEP
	y := (distance - robot.ShotLaunchGrid_DISTANCE_MIN) / robot.ShotLaunchGrid_DISTANCE_STEP
	a, d := jrt.D2I(x), min(jrt.D2I(y), int32(len(robot.ShotLaunchGrid_LAUNCH[0])-2))
	u, v := x-float64(a), y-float64(d)
	g := robot.ShotLaunchGrid_LAUNCH
	return (1-u)*((1-v)*g[a][d][which]+v*g[a][d+1][which]) + u*((1-v)*g[a+1][d][which]+v*g[a+1][d+1][which])
}

// true wheel ticks/s of a window edge
func (r *ShotTableFitTest_Robot) Edge(distance float64, which int32) float64 {
	return r.Pivot / (ShotTableFitTest_SURFACE * r.Gain) * jrt.Math_pow(r.Launch(distance, which)/r.Pivot, 1/r.Exponent)
}

func (r *ShotTableFitTest_Robot) Shoot(distance, wheel float64) []int32 {
	low, high := r.Edge(distance, 1), r.Edge(distance, 2)
	counts := make([]int32, 3)
	burst := 6 * r.Random.NextGaussian()
	for range 4 {
		speed := wheel*(1+0.01*r.Random.NextGaussian()) + burst + 12*r.Random.NextGaussian()
		var k int32
		if !(speed < low) {
			k = either[int32](speed > high, 2, 1)
		}
		if r.Random.NextDouble() < 0.04 {
			if k == 1 {
				k = either[int32](r.Random.NextBoolean(), 0, 2)
			} else {
				k = 1
			}
		}
		counts[k]++
	}
	return counts
}

// chance of the worst distance 33..66 going in with a table
func (r *ShotTableFitTest_Robot) Worst(fit *robot.ShotTableFit) float64 {
	worst := 1.0
	for distance := int32(33); distance <= 66; distance += 3 {
		wheel := fit.Velocity(float64(distance))
		sd := jrt.Math_hypot(0.01*wheel, 13.4)
		low, high := r.Edge(float64(distance), 1), r.Edge(float64(distance), 2)
		in, total := 0.0, 0.0
		for z := -3.0; z <= 3; z += 0.25 {
			p := jrt.Math_exp(-0.5 * z * z)
			speed := wheel + sd*z
			total += p
			if speed >= low && speed <= high {
				in += p
			}
		}
		worst = fmin(worst, in/total)
	}
	return worst
}

// the tuning rule: at each station until 3 of 4 went in and sd < 1.8%, 8 bursts at most
func ShotTableFitTest_tune(robot_ *ShotTableFitTest_Robot, fit *robot.ShotTableFit) int32 {
	var bursts int32
	for _, station := range []float64{45, 66, 33} {
		var last []int32
		for b := range int32(8) {
			if b > 0 && fit.Sd(station) < 0.018 && last[1] >= 3 {
				break
			}
			wheel := fit.Next(station)
			last = robot_.Shoot(station, wheel)
			jrt.Assert_assertTrue_boolean(fit.Add(station, wheel, last[0], last[1], last[2]))
			bursts++
		}
	}
	return bursts
}

func (s *ShotTableFitTest) ThreeStationsGiveAGoodTable() {
	//one fit for all robots, on purpose: it also tests Reset
	fit := robot.NewShotTableFit()
	robots, good, bursts, untuned := int32(200), int32(0), int32(0), int32(0)
	for i := range robots {
		robot_ := NewShotTableFitTest_Robot(int64(1000 + i))
		fit.Reset()
		if robot_.Worst(fit) >= 0.8 {
			untuned++
		}
		bursts += ShotTableFitTest_tune(robot_, fit)
		jrt.Assert_assertFalse_boolean(fit.AtEdge())
		if robot_.Worst(fit) >= 0.8 {
			good++
		}
	}
	jrt.System_out.Println_String("ShotTableFit: good " + jrt.Str_int(good) + "/" + jrt.Str_int(robots) + " untuned " + jrt.Str_int(untuned) + " bursts " + jrt.Str_double(float64(bursts)/float64(robots)))
	jrt.Assert_assertTrue_String_boolean("good robots "+jrt.Str_int(good)+"/"+jrt.Str_int(robots), float64(good) >= 0.85*float64(robots))
}

func (s *ShotTableFitTest) StartingTableAndReset() {
	fit := robot.NewShotTableFit()
	first := fit.Velocity(45)
	jrt.Assert_assertTrue_boolean(first > 1350 && first < 1650)
	jrt.Assert_assertTrue_boolean(fit.Sd(45) > 0.05)
	jrt.Assert_assertTrue_boolean(fit.Add(45, first, 4, 0, 0))
	jrt.Assert_assertTrue_boolean(fit.Next(45) > first)
	fit.Reset()
	jrt.Assert_assertEquals_double_double_double(first, fit.Velocity(45), 1e-9)
}

func (s *ShotTableFitTest) BadBurstsChangeNothing() {
	fit := robot.NewShotTableFit()
	first := fit.Velocity(45)
	jrt.Assert_assertFalse_boolean(fit.Add(20, 1500, 4, 0, 0))
	jrt.Assert_assertFalse_boolean(fit.Add(45, jrt.Double_NaN, 4, 0, 0))
	jrt.Assert_assertFalse_boolean(fit.Add(45, 0, 4, 0, 0))
	jrt.Assert_assertFalse_boolean(fit.Add(45, 1500, 0, 0, 0))
	jrt.Assert_assertFalse_boolean(fit.Add(45, 1500, -1, 4, 0))
	jrt.Assert_assertEquals_double_double_double(first, fit.Velocity(45), 1e-9)
}

func (s *ShotTableFitTest) ImpossibleCountsAreFlagged() {
	fit := robot.NewShotTableFit()
	for range 6 {
		fit.Add(45, 2600, 4, 0, 0)
	}
	jrt.Assert_assertTrue_boolean(fit.AtEdge())
}

func runShotTableFitTest(t *testing.T, name string, test func(*ShotTableFitTest)) {
	t.Helper()
	jrt.RunTest(t, "ShotTableFitTest."+name, func(r *jrt.TestRun) {
		c := NewShotTableFitTest()
		r.Test(func() { test(c) })
	})
}

func TestShotTableFitTest_threeStationsGiveAGoodTable(t *testing.T) {
	runShotTableFitTest(t, "threeStationsGiveAGoodTable", (*ShotTableFitTest).ThreeStationsGiveAGoodTable)
}

func TestShotTableFitTest_startingTableAndReset(t *testing.T) {
	runShotTableFitTest(t, "startingTableAndReset", (*ShotTableFitTest).StartingTableAndReset)
}

func TestShotTableFitTest_impossibleCountsAreFlagged(t *testing.T) {
	runShotTableFitTest(t, "impossibleCountsAreFlagged", (*ShotTableFitTest).ImpossibleCountsAreFlagged)
}

func TestShotTableFitTest_badBurstsChangeNothing(t *testing.T) {
	runShotTableFitTest(t, "badBurstsChangeNothing", (*ShotTableFitTest).BadBurstsChangeNothing)
}
