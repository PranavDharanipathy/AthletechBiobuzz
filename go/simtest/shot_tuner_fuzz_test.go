package simtest

import (
	"fmt"
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// anything pressed at any time: undo, throwing away, half a corner, the wheel stuck and back. It never breaks, never counts a burst without a
// checked position, and what it calls valid went in at the check
func TestShotTuneRightTest_anyButtonsAtAnyTime(t *testing.T) {
	promise(t, "ShotTuneRightTest.anyButtonsAtAnyTime", func() {
		done := 0
		for _, said := range atOnce(300, func(i int32) string {
			r := jrt.NewRandom((int64(i) + 1) * (-7046029254386353131))
			r.NextDouble()
			truth := robotLikeOurs(int64(9000+i), 58, 63)
			hand, e := NewShotTuneEngineTest(), ShotTuneEngineTest_engine()
			e.Relocalizes = true
			begun := false
			at := func(what string) string {
				return fmt.Sprintf("session %d after %d bursts, %s: %v, wants %.0f in, %s", i, e.Bursts().Size(), what, e.Phase(), e.Wanted(), e.Failure())
			}
			for range 500 {
				if e.Phase() == robot.ShotTuneEngine_Phase_DONE {
					break
				}
				speed := e.Speed(e.Wanted())
				if speed != speed || speed > robot.ShotTuneEngine_maxSpeed() {
					return at(fmt.Sprintf("speed %.0f", speed))
				}
				switch what := r.NextDouble(); {
				case what < 0.02:
					e.CornerBegun()
					begun = true
				case what < 0.05 || what < 0.6 && e.WantsRelocalize():
					e.CornerBegun()
					e.Relocalized(fmax(0, 1+1.5*r.NextGaussian()), 400*r.NextDouble())
					begun = false
				case what < 0.08:
					e.Undo()
					if begun && !e.WantsRelocalize() && e.Phase() != robot.ShotTuneEngine_Phase_FAILED {
						return at("an undo with half a corner lets it shoot")
					}
				case what < 0.1:
					e.Driven(400)
				case what < 0.16:
					//stuck, sometimes for good
					stuck := speed - 400*r.NextDouble()
					for end := hand.Now + 60*r.NextDouble()*r.NextDouble(); hand.Now < end; hand.Now += 0.05 {
						target := e.Speed(e.Wanted())
						e.Reaching(hand.Now, either(stuck < target, 1.0, 0.7), fmin(stuck, target), target)
					}
				case what < 0.2:
					hand.Now += 0.05
					e.Trigger(hand.Now, true, e.Wanted()+10*r.NextGaussian(), speed, r.NextBoolean())
				default:
					distance := e.Wanted() + 3*r.NextDouble() - 1.5
					target, n, open := e.Speed(distance), e.Bursts().Size(), e.MayShoot()
					hand.Now += 5
					e.Trigger(hand.Now, false, distance, target, true)
					hand.Now++
					e.Trigger(hand.Now, false, distance, target, true)
					hand.Shoot(e, distance, target)
					c := [3]int32{}
					for range 4 {
						c[1+truth.Fly(target*(1+0.01*r.NextGaussian()), distance)]++
					}
					if r.NextDouble() < 0.05 {
						e.Discard()
						continue
					}
					if ok := e.Submit(c[1], c[0], c[2], 0, 0); ok && !open {
						return at("a burst counted that it mustn't shoot")
					} else if ok && e.Bursts().Size() != n+1 {
						return at("a burst got lost")
					}
				}
				must(e.Instruction(e.Wanted(), true, true, speed, speed, 20) != "", "%s", at("no word to the driver"))
				//a wheel too slow for any shot fails before the first burst: nothing to undo
				if e.Phase() == robot.ShotTuneEngine_Phase_FAILED && !e.Undo() {
					break
				}
			}
			valid := e.Result("x").Get("valid") == "true"
			if valid != (e.Phase() == robot.ShotTuneEngine_Phase_DONE) {
				return at("valid but not done")
			}
			if !valid {
				return ""
			}
			if e.Table() == nil || float64(e.VerifyIn()) < 0.66*float64(e.VerifyBalls()) || e.VerifyBalls() < 1 {
				return at("DONE without a check")
			}
			for k, v := range e.Table() {
				if math.IsNaN(v) || v > robot.ShotTuneEngine_maxSpeed() || v < 1000 {
					return at(fmt.Sprintf("%.0f at %.0f in", v, e.TableDistances()[k]))
				}
			}
			return "done"
		}) {
			if said == "done" {
				done++
				continue
			}
			must(said == "", "%s", said)
		}
		must(done > 200, "only %d of 300 get through", done)
	})
}
