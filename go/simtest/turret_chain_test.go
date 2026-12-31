package simtest

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// The turret's drag chain from the CAD (Main Assy, 2026-12-30), MISTAKES M20: pins 0.709 in apart from the bracket on the robot (6.00 in out, right side) round
// the turret's ring (3.82) to the turret's end, which sits 20.1 deg to the LEFT of the bracket at home. So it runs out 40 deg sooner to the left (aim +).
func TestTurretChainTest_theTravelEndsBeforeTheChainDoes(t *testing.T) {
	const pitch, half, bracket, ring, tab = 0.709, 0.276, 6.00, 3.82, 20.1
	r := ring + half
	taut := func(links float64) float64 {
		return ((links*pitch-math.Sqrt(bracket*bracket-r*r))/r + math.Acos(r/bracket)) * 180 / math.Pi
	}
	// the fewest links that let it get where the logs show it moving freely: 201 deg to the right (aim -)
	links := 10.0
	for taut(links)+tab < 201 {
		links++
	}
	left, right := taut(links)-tab, taut(links)+tab
	min_, max_ := robot.ShooterConstants_MIN_TURRET_POSITION_IN_DEGREES, robot.ShooterConstants_MAX_TURRET_POSITION_IN_DEGREES
	promise(t, "TurretChainTest.theTravelEndsBeforeTheChainDoes", func() {
		must(links == 20, "%.0f links", links)
		must(max_ <= left+robot.TurretConstants_TURRET_HARD_LIMIT_MARGIN_DEGREES && max_ <= 165, "left (aim +): travel to %.0f, the chain ends at %.0f and first caught at 165 in the logs", max_, left)
		must(-min_ <= right, "right (aim -): travel to %.0f, the chain ends at %.0f", -min_, right)
		must(max_-min_ >= 360, "%.0f..%.0f leaves directions it can't aim in", min_, max_)
	})
}

// MatchLoadConstants isn't one of the classes the Sim runs, so out of the source
func matchLoadConstant(name string) float64 {
	text, err := os.ReadFile("../TeamCode/src/main/java/org/firstinspires/ftc/teamcode/Constants/MatchLoadConstants.java")
	must(err == nil, "%v", err)
	found := regexp.MustCompile(name + ` = (-?[0-9.]+);`).FindSubmatch(text)
	must(found != nil, "no %s in MatchLoadConstants", name)
	v, _ := strconv.ParseFloat(string(found[1]), 64)
	return v
}

// the tuners' match load swings the turret the same both ways: +-170 went past the left end, where the chain catches
func TestTurretChainTest_theMatchLoadStaysInTheTravel(t *testing.T) {
	promise(t, "TurretChainTest.theMatchLoadStaysInTheTravel", func() {
		side := math.Min(-robot.ShooterConstants_MIN_TURRET_POSITION_IN_DEGREES, robot.ShooterConstants_MAX_TURRET_POSITION_IN_DEGREES)
		reach := math.Abs(matchLoadConstant("TURRET_HOLD_DEGREES")) + matchLoadConstant("TURRET_SPAN_DEGREES")
		must(reach <= side-5, "it swings to %.0f, the travel ends at %.0f", reach, side)
	})
}

// and the turret itself, not only its aim: at +-155 ours coasted to 171 in 30 ms loops, one 15% faster to 189 in the 85-100 ms ones of the tuners that sleep.
// 900 runs of 5 min: ours, a faster and a half-speed one, no long loops, as many as the logs have (1 in 5000 of 0.12-0.34 s) and 25 times that
func TestTurretChainTest_theLoadedTurretStaysOffTheChain(t *testing.T) {
	promise(t, "TurretChainTest.theLoadedTurretStaysOffTheChain", func() {
		tpd := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE
		c := map[string]float64{}
		for _, n := range []string{"HOLD_DEGREES", "SPAN_DEGREES", "MOVE_SECONDS", "STILL_SECONDS", "RATE_MEDIAN", "RATE_SIGMA", "MAX_RATE"} {
			c[n] = matchLoadConstant("TURRET_" + n)
		}
		loops := []float64{0.02, 0.03, 0.055, 0.085, 0.1}
		most := [3]float64{}
		for i, far := range atOnce(900, func(i int32) float64 {
			seed, step, stalls := int64(i/45)+1, loops[i%5], []float64{0, 0.0002, 0.005}[i/5%3]
			p := TurretPlants_params_double_double(1, 1)
			switch i / 15 % 3 {
			case 1:
				p = TurretPlants_params_double_double(1.15, 0.85)
				p.MaxSpeed *= 1.15
			case 2:
				p.Gain, p.MaxSpeed = sim.MeasuredPlant_get("turret.weakGain"), sim.MeasuredPlant_get("turret.weakMaxSpeed")*tpd
			}
			turret, aim := sim.NewCrServoTurret(p, seed), robot.NewAimProfile(seed)
			control, safety := robot.NewTurretController(), robot.NewTurretSafety()
			control.ApplyConstants(tpd)
			//as MatchLoad's TurretLoad
			robot.AimProfile_fence(control, c["HOLD_DEGREES"], c["SPAN_DEGREES"], tpd)
			aim.Reset(0, c["HOLD_DEGREES"])
			loop := jrt.NewRandom(seed)
			next, last, far := 0.0, 0.0, 0.0
			for t := 0.0; t < 300; t += 0.001 {
				if t >= next {
					long, size := loop.NextDouble(), loop.NextDouble()
					next += step * math.Exp(sim.CodeLoop_SPREAD*loop.NextGaussian())
					if long < stalls {
						next = t + sim.CodeLoop_STALL_MIN + size*(sim.CodeLoop_STALL_MAX-sim.CodeLoop_STALL_MIN)
					}
					aim.Update(t, c["HOLD_DEGREES"], c["SPAN_DEGREES"], c["MOVE_SECONDS"], c["STILL_SECONDS"], c["RATE_MEDIAN"], c["RATE_SIGMA"], c["MAX_RATE"])
					at := turret.EncoderPosition()
					v := safety.Apply(t, control.Update(t-last, aim.Angle()*tpd, aim.Rate()*tpd, at), at, control.PulsesWithoutCounts)
					last = t
					if t > TurretPlants_SERVO_WAKE {
						turret.Command(turretSent(t), v, v)
					}
				}
				turret.Step(t, 0.001)
				far = max(far, math.Abs(turret.Position()/tpd))
			}
			must(far < robot.ShooterConstants_MAX_TURRET_POSITION_IN_DEGREES, "%.0f ms loops, %.4f long ones, turret %d, seed %d: it got to %.1f deg, the travel ends at %.0f", 1000*step, stalls, i/15%3, seed, far, robot.ShooterConstants_MAX_TURRET_POSITION_IN_DEGREES)
			must(far > 100, "it hardly moved: %.0f deg", far)
			return far
		}) {
			most[i/5%3] = max(most[i/5%3], far)
		}
		fmt.Printf("TURRET match load, farthest in 300 runs of 5 min each: %.0f deg without long loops, %.0f with the logs' share, %.0f with 25 times that\n", most[0], most[1], most[2])
	})
}
