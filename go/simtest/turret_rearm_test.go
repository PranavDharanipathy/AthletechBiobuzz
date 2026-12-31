package simtest

import (
	"fmt"
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/sim"
)

// a driver who presses Y half a second after every cutoff
type yPresser struct {
	fault          string // dead, backwards, jam: from the turn on
	aim            float64
	friction       float64
	free           float64 // s the jam lets go
	seconds, loop  float64
	seed           int64
	slow           bool
	safety         *robot.TurretSafety
	atCut, far     float64 // where the first cutoff left it, and the farthest after that
	backAt, before float64 // s from the jam letting go to being on the aim; farthest before the first Y
	presses        int
}

func (y *yPresser) run() {
	tpd := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE
	p := TurretPlants_params_double_double(1, y.friction)
	if y.slow {
		p.Gain, p.MaxSpeed, p.Bend = sim.MeasuredPlant_get("turret.weakGain"), sim.MeasuredPlant_get("turret.weakMaxSpeed")*tpd, 0
	}
	turret := sim.NewCrServoTurret(p, y.seed)
	if y.loop == 0 {
		y.loop = sim.MeasuredPlant_get("loop.median")
	}
	loop := sim.NewCodeLoop(y.loop, sim.CodeLoop_SPREAD, y.seed+5)
	c := robot.NewTurretController()
	c.ApplyConstants(tpd)
	y.safety = robot.NewTurretSafety()
	s := y.safety
	//it goes wrong somewhere on the way
	bad := 3.05 + 0.6*float64(y.seed*37%100)/100
	next, last, held, cutSince := 0.0, 0.0, 0.0, math.NaN()
	y.atCut, y.backAt = math.NaN(), math.NaN()
	for t := 0.0; t < y.seconds; t += 0.001 {
		if t >= next {
			next += loop.Next()
			aim, rate := 0.0, 0.0
			if t > 3 {
				aim = math.Copysign(min(math.Abs(y.aim), 150*(t-3)), y.aim)
				if aim != y.aim {
					rate = math.Copysign(150, y.aim)
				}
			}
			pos := turret.EncoderPosition()
			switch y.fault {
			case "backwards":
				pos = -pos
			case "dead":
				if t < bad {
					held = pos
				}
				pos = held
			}
			s.LearnedFriction = c.FrictionTrim
			kicking := s.Kicking
			v := s.Apply(t, c.Update(t-last, aim*tpd, rate*tpd, pos), pos, c.PulsesWithoutCounts)
			if kicking && !s.Kicking {
				c.Reset()
			}
			last = t
			if t > TurretPlants_SERVO_WAKE {
				turret.Command(turretSent(t), v, v)
			}
			if cut := s.Frozen || s.Speed.Backwards; !cut {
				cutSince = math.NaN()
			} else if math.IsNaN(cutSince) {
				cutSince = t
			} else if t-cutSince > 0.5 {
				if math.IsNaN(y.atCut) {
					y.atCut = turret.Position() / tpd
				}
				s.Rearm()
				c.Reset()
				y.presses++
				cutSince = math.NaN()
			}
		}
		turret.Jammed = y.fault == "jam" && t > bad && t < y.free
		turret.Step(t, 0.001)
		at := turret.Position() / tpd
		if math.IsNaN(y.atCut) {
			y.before = max(y.before, math.Abs(at))
		} else {
			y.far = max(y.far, math.Abs(at))
		}
		if y.fault == "jam" && t > y.free && math.IsNaN(y.backAt) && math.Abs(at-y.aim) < 3 {
			y.backAt = t - y.free
		}
	}
}

// each Y turned it another 30-80 deg: 20 s of pressing went round and round (1000 deg), three presses reached the chain. Now the presses go one way and
// back again, so however many there are it is never more than one test push away
func TestTurretRearmPromiseTest_yOnADeadEncoderStaysWithinOnePush(t *testing.T) {
	promise(t, "TurretRearmPromiseTest.yOnADeadEncoderStaysWithinOnePush", func() {
		most, presses := 0.0, 0
		for _, r := range atOnce(480, func(i int32) *yPresser {
			y := &yPresser{fault: "dead", aim: []float64{-155, -60, 60, 155}[i%4], friction: []float64{0.85, 1, 1.3}[i/4%3], loop: []float64{0, 0.055}[i/12%2], slow: i/24%4 == 3, seconds: 20, seed: int64(i/24) + 1}
			y.run()
			must(math.IsNaN(y.atCut) || y.far < math.Abs(y.atCut)+60, "aim %.0f, friction x%.2f, seed %d: the cutoff left it at %.0f deg, %d presses of Y took it to %.0f", y.aim, y.friction, y.seed, y.atCut, y.presses, y.far)
			must(!y.slow || !y.safety.Speed.Backwards, "seed %d: dead, not backwards", y.seed)
			return y
		}) {
			if !math.IsNaN(r.atCut) {
				most, presses = max(most, r.far-math.Abs(r.atCut)), max(presses, r.presses)
			}
		}
		fmt.Printf("TURRET Y on a dead encoder, 480 runs, up to %d presses: at most %.0f deg further than the cutoff left it\n", presses, most)
	})
}

// counting backwards: each press ran it 60-80 deg further, so Y does nothing until the OpMode starts again
func TestTurretRearmPromiseTest_yDoesNothingWhenItCountsBackwards(t *testing.T) {
	promise(t, "TurretRearmPromiseTest.yDoesNothingWhenItCountsBackwards", func() {
		for range atOnce(96, func(i int32) bool {
			y := &yPresser{fault: "backwards", aim: []float64{-155, -60, 60, 155}[i%4], friction: []float64{0.85, 1, 1.3}[i/4%3], seconds: 20, seed: int64(i/12) + 1}
			y.run()
			must(y.safety.Speed.Backwards && !y.safety.Rearm(), "seed %d: on again", y.seed)
			y.safety.Rebase()
			must(y.safety.Speed.Backwards, "seed %d: a new count origin brought it back", y.seed)
			must(y.presses > 5 && y.far < 110, "aim %.0f, seed %d: %d presses took it to %.0f deg", y.aim, y.seed, y.presses, y.far)
			return true
		}) {
		}
	})
}

// a jam that has let go: Y gets it back, on the aim
func TestTurretRearmPromiseTest_yGetsItBackAfterAJam(t *testing.T) {
	promise(t, "TurretRearmPromiseTest.yGetsItBackAfterAJam", func() {
		latest := 0.0
		for _, r := range atOnce(480, func(i int32) *yPresser {
			y := &yPresser{fault: "jam", aim: []float64{-155, -60, 60, 155}[i%4], friction: []float64{0.85, 1, 1.3}[i/4%3], loop: []float64{0, 0.055}[i/12%2], slow: i/24%4 == 3, seconds: 16, free: 5 + 4*float64(i%7)/7, seed: int64(i/24) + 1}
			y.run()
			must(y.backAt < 5, "aim %.0f, friction x%.2f, slow %v, seed %d: the jam let go at %.1f s, on the aim %.1f s later (%d presses)", y.aim, y.friction, y.slow, y.seed, y.free, y.backAt, y.presses)
			must(y.far < 165, "aim %.0f, seed %d: it got to %.0f deg", y.aim, y.seed, y.far)
			return y
		}) {
			latest = max(latest, r.backAt)
		}
		fmt.Printf("TURRET Y after a jam, 480 runs: on the aim %.1f s after it let go at the latest\n", latest)
	})
}

// one loop of 0.12-0.34 s (22 in 293000, logs) keeps the last volts going: dropped anywhere into a 200 deg turn to an end, how often does that reach the chain
// (18 deg past the left end)? Not never: 0.34 s in the worst place still does, at full speed
func TestTurretChainTest_oneLongLoopBeforeAnEndRarelyReachesTheChain(t *testing.T) {
	promise(t, "TurretChainTest.oneLongLoopBeforeAnEndRarelyReachesTheChain", func() {
		tpd := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE
		//encoder degrees: + is the turret's right
		ends := []float64{robot.ShooterConstants_TURRET_AIM_DIRECTION * robot.ShooterConstants_MAX_TURRET_POSITION_IN_DEGREES, robot.ShooterConstants_TURRET_AIM_DIRECTION * robot.ShooterConstants_MIN_TURRET_POSITION_IN_DEGREES}
		var past [2]float64
		var chain [2]int
		limits := []float64{0, robot.TurretConstants_TURRET_END_LONG_LOOP_SECONDS}
		for k, over := range atOnce(2880, func(k int32) float64 {
			i := k / 2
			end, speed, long := ends[i%2], []float64{0, 90, 180, 300}[i/2%4], []float64{0.2, 0.34}[i/8%2]
			step := []float64{0.033, 0.055, 0.075}[i/16%3]
			//the long loop comes after so much of the way
			when := 2 + 0.05*float64(i/48)
			turret := sim.NewCrServoTurret(TurretPlants_params_double_double(1, 1), int64(i))
			loop := sim.NewCodeLoop(step, 0.1, int64(i)+5)
			c, safety := robot.NewTurretController(), robot.NewTurretSafety()
			c.ApplyConstants(tpd)
			c.EndLongLoop = limits[k%2]
			from := end - math.Copysign(200, end)
			turret.Place_double(from * tpd)
			next, last, far := 0.0, 0.0, 0.0
			for t := 0.0; t < 6; t += 0.001 {
				if t >= next {
					next += min(loop.Next(), 0.1)
					if t >= when && last < when {
						next = t + long
					}
					aim, rate := from, 0.0
					if t > 2 {
						aim = end
						if speed > 0 && speed*(t-2) < 200 {
							aim, rate = from+math.Copysign(speed*(t-2), end), math.Copysign(speed, end)
						}
					}
					pos := turret.EncoderPosition()
					v := safety.Apply(t, c.Update(t-last, aim*tpd, rate*tpd, pos), pos, c.PulsesWithoutCounts)
					last = t
					if t > TurretPlants_SERVO_WAKE {
						turret.Command(turretSent(t), v, v)
					}
				}
				turret.Step(t, 0.001)
				far = max(far, math.Copysign(1, end)*turret.Position()/tpd)
			}
			must(far > math.Abs(end)-10, "aim at %.0f deg/s: it never got there, %.0f deg", speed, far)
			return far - math.Abs(end)
		}) {
			past[k%2] = max(past[k%2], over)
			if over > 18 {
				chain[k%2]++
			}
		}
		fmt.Printf("TURRET one loop of 0.2-0.34 s anywhere on the way to an end, 1440 turns: over 18 deg past it in %d (%.0f at most), without the speed limit in %d (%.0f)\n", chain[1], past[1], chain[0], past[0])
		must(chain[1]*5 < chain[0], "over 18 deg past the end in %d, without the limit in %d", chain[1], chain[0])
	})
}
