package simtest

import (
	"fmt"
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/sim"
)

type pushHold struct {
	miss, friction float64
	shortest       bool // an overshoot has just cut its pushes to the shortest
	dead           bool // the encoder stops counting as the aim hops
}

// the pulse hold after the aim hops: s until it is cut off (NaN = never), how far off it ends, how far it turned
func (h pushHold) run(seed int64) (cut, off, turned float64) {
	tpd := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE
	turret := sim.NewCrServoTurret(TurretPlants_params_double_double(1, h.friction), seed)
	loop := sim.NewCodeLoop(sim.MeasuredPlant_get("loop.median"), sim.CodeLoop_SPREAD, seed+5)
	c, safety := robot.NewTurretController(), robot.NewTurretSafety()
	c.ApplyConstants(tpd)
	last, next, aim, from := 0.0, 0.0, 0.0, 0.0
	cut = math.NaN()
	for t := 0.0; t < 16; t += 0.001 {
		if t >= next {
			if aim == 0 && t > 4 {
				from = turret.EncoderPosition()
				aim = from/tpd + h.miss
				if h.shortest {
					c.PulseLength = c.PulseMin
				}
			}
			pos := turret.EncoderPosition()
			if h.dead && t > 4 {
				pos = from
			}
			v := safety.Apply(t, c.Update(t-last, aim*tpd, 0, pos), pos, c.PulsesWithoutCounts)
			last, next = t, next+loop.Next()
			if t > TurretPlants_SERVO_WAKE {
				turret.Command(turretSent(t), v, v)
			}
			if safety.Frozen && math.IsNaN(cut) {
				cut = t - 4
			}
		}
		turret.Step(t, 0.001)
	}
	return cut, math.Abs(aim - turret.Position()/tpd), math.Abs(turret.Position()-from) / tpd
}

// 8 pushes from 0.03 s up moved nothing on a stiff spot, and that was read as a dead encoder: in 10 of 900 made matches a good turret stood still until Y was pressed
func TestTurretShortPushPromiseTest_tooShortAPushIsNoDeadEncoder(t *testing.T) {
	promise(t, "TurretShortPushPromiseTest.tooShortAPushIsNoDeadEncoder", func() {
		for _, friction := range []float64{1, 1.1, 1.2, 1.3, 1.35} {
			for _, miss := range []float64{1.1, 1.6, 3} {
				for range atOnce(12, func(i int32) bool {
					cut, off, _ := pushHold{miss: miss, friction: friction, shortest: true}.run(int64(i) + 1)
					must(math.IsNaN(cut), "%.1f deg off, friction x%.2f, seed %d: a good turret cut off after %.1f s", miss, friction, i+1, cut)
					must(off < 1.5, "%.1f deg off, friction x%.2f, seed %d: it stays %.2f deg off", miss, friction, i+1, off)
					return true
				}) {
				}
			}
		}
	})
}

// each push at a dead encoder is a hard one when the aim is 4 deg off: 8 of them turned it 99-125 deg before the cutoff
func TestTurretShortPushPromiseTest_aDeadEncoderInAHoldIsCutSoon(t *testing.T) {
	promise(t, "TurretShortPushPromiseTest.aDeadEncoderInAHoldIsCutSoon", func() {
		latest, most := 0.0, 0.0
		for _, friction := range []float64{0.85, 1, 1.2} {
			for _, miss := range []float64{1.6, 4, 7} {
				for _, shortest := range []bool{false, true} {
					for _, r := range atOnce(12, func(i int32) [2]float64 {
						cut, _, turned := pushHold{miss: miss, friction: friction, shortest: shortest, dead: true}.run(int64(i) + 1)
						must(cut < 4, "%.1f deg off, friction x%.2f, seed %d: cut after %.1f s", miss, friction, i+1, cut)
						must(turned < 80, "%.1f deg off, friction x%.2f, seed %d: it turned %.0f deg blind", miss, friction, i+1, turned)
						return [2]float64{cut, turned}
					}) {
						latest, most = max(latest, r[0]), max(most, r[1])
					}
				}
			}
		}
		fmt.Printf("TURRET encoder dead in a hold: cut after %.1f s at most, turned %.0f deg at most\n", latest, most)
	})
}
