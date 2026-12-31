package simtest

import (
	"fmt"
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/sim"
)

// toward an end the controller slows down, for a long loop, to pushes the two cutoffs don't count: an encoder that died 10-22 deg before it was never cut, and
// the turret pushed on into the chain until the aim went elsewhere. The live turret, a stiff one too, must not be cut there
func TestTurretCutoffTest_aDeadEncoderBeforeAnEndIsCut(t *testing.T) {
	promise(t, "TurretCutoffTest.aDeadEncoderBeforeAnEndIsCut", func() {
		tpd, way := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE, robot.ShooterConstants_TURRET_AIM_DIRECTION
		latest := 0.0
		for _, after := range atOnce(1080, func(i int32) float64 {
			end := []float64{robot.ShooterConstants_MAX_TURRET_POSITION_IN_DEGREES, robot.ShooterConstants_MIN_TURRET_POSITION_IN_DEGREES}[i%2]
			left := []float64{4, 8, 10, 12, 14, 17, 20, 25, 40}[i/2%9]
			friction, dies := []float64{0.85, 1, 1.3}[i/18%3], i/54%2 == 0
			turret := sim.NewCrServoTurret(TurretPlants_params_double_double(1, friction), int64(i))
			loop := sim.NewCodeLoop([]float64{0.033, 0.055}[i/108%2], sim.CodeLoop_SPREAD, int64(i)+5)
			c, s := robot.NewTurretController(), robot.NewTurretSafety()
			c.ApplyConstants(tpd)
			from := end - math.Copysign(120, end)
			turret.Place_double(way * from * tpd)
			next, last, dead, held := 0.0, 0.0, math.NaN(), 0.0
			for now := 0.0; now < 9; now += 0.001 {
				if now >= next {
					next += loop.Next()
					aim, rate := from, 0.0
					if now > 2 {
						aim = end
						if done := 60 * (now - 2); i/216%2 == 1 && done < 120 {
							aim, rate = from+math.Copysign(done, end), math.Copysign(60, end)
						}
					}
					pos := turret.EncoderPosition()
					if dies && math.IsNaN(dead) && math.Abs(end-way*pos/tpd) < left {
						dead, held = now, pos
					}
					if !math.IsNaN(dead) {
						pos = held
					}
					s.LearnedFriction = c.FrictionTrim
					v := s.Apply(now, c.Update(now-last, way*aim*tpd, way*rate*tpd, pos), pos, c.PulsesWithoutCounts)
					last = now
					if s.Frozen {
						must(!math.IsNaN(dead), "end %.0f, friction x%.2f: a turret that works was cut at %.0f deg", end, friction, way*pos/tpd)
						return now - dead
					}
					if now > TurretPlants_SERVO_WAKE {
						turret.Command(turretSent(now), v, v)
					}
				}
				turret.Step(now, 0.001)
			}
			//held on the aim it needs no push, so there is nothing to cut
			must(math.IsNaN(dead) || math.Abs(end-way*held/tpd) < 1, "end %.0f, friction x%.2f: dead %.0f deg before it and never cut, the turret is at %.0f", end, friction, math.Abs(end-way*held/tpd), way*turret.Position()/tpd)
			return 0
		}) {
			latest = max(latest, after)
		}
		fmt.Printf("TURRET encoder dies 4-40 deg before an end, 540 runs: cut %.2f s later at the latest\n", latest)
	})
}

// the pulses' own cutoff comes between two pushes, with 0 V out: the first Y has to go back all the same, not on the way the dead encoder let it go
func TestTurretCutoffTest_theFirstYGoesBackAfterThePulsesCutItOff(t *testing.T) {
	promise(t, "TurretCutoffTest.theFirstYGoesBackAfterThePulsesCutItOff", func() {
		tpd := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE
		for _, side := range []float64{1, -1} {
			for _, off := range []float64{1, 2.5, 5} {
				c, s := robot.NewTurretController(), robot.NewTurretSafety()
				c.ApplyConstants(tpd)
				now, pushed := 0.0, 0.0
				for ; now < 60 && !s.Frozen; now += 0.033 {
					pos := 0.0
					if now < 1 {
						pos = 5 - 5*now
					}
					v := s.Apply(now, c.Update(0.033, side*off*tpd, 0, pos), pos, c.PulsesWithoutCounts)
					if now > 1.1 && v != 0 {
						pushed = v
					}
				}
				must(s.Frozen && pushed*side > 0, "%.1f deg off: the pulses never cut it", side*off)
				must(s.Rearm(), "Y refused")
				c.Reset()
				v := s.Apply(now, 0, 0, 0)
				must(v*side < 0, "%.1f deg off, it had pushed %.2f V: the first test push was %.2f V", side*off, pushed, v)
			}
		}
	})
}

// the match load paused in the middle of a push (dashboard switch): the first loop after it took the pause for one long push without a count
func TestTurretCutoffTest_aPauseIsNotAPush(t *testing.T) {
	promise(t, "TurretCutoffTest.aPauseIsNotAPush", func() {
		for _, over := range []float64{0.7, 3} {
			r := newSafetyRig()
			push := robot.TurretConstants_TURRET_BREAKAWAY_FRICTION + over
			r.hold(30, push, 0.1)
			must(!r.s.Frozen, "cut after 0.1 s")
			r.now += 5
			r.at(30, push)
			r.at(30, push)
			must(!r.s.Frozen, "%.1f V over: cut right after a pause of 5 s", over)
			r.hold(30, push, 1)
			must(r.s.Frozen, "%.1f V over: jammed after the pause, never cut", over)
		}
	})
}
