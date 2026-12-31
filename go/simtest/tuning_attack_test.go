package simtest

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"biobuzz/gen/robot"
)

// what 200 + 600 made tuning sessions with a power lead off at a random moment found (evolution/flywheel.md F63)

// not turning for half a second at the start cut the wheel until the OpMode was started again, cable plugged in or not, B or not
func TestFixedBugTest_aWheelThatDidNotTurnIsTriedAgain(t *testing.T) {
	promise(t, "FixedBugTest.aWheelThatDidNotTurnIsTriedAgain", func() {
		for _, said := range atOnce(12, func(i int32) string {
			run := NewWheelTuneEngineTest_Run(madeWheel("draggy", int64(400+i)))
			defer run.Close()
			lead := either(i%2 == 0, run.Rig.First, run.Rig.Second)
			lead.PowerCut = true
			byHand := i%4 >= 2
			f := run.Flywheel
			f.Reset()
			loops, pushed, told := 0, 0, 0
			back := 20 + 0.7*float64(i)
			for run.Rig.Time < back+9 {
				lead.PowerCut = run.Rig.Time < back
				if !run.Tick() {
					continue
				}
				//byHand: B twice right after plugging it in
				off := byHand && run.Rig.Time > back && run.Rig.Time < back+0.5
				f.SetVelocity(either(off, 0, 1450.0), false)
				f.Update()
				if run.Rig.Time > 2 && run.Rig.Time < back {
					loops++
					pushed += either(f.GetPower() > 0, 1, 0)
					told += either(strings.Contains(f.GetWheelFault(), "not turning"), 1, 0)
				}
				if byHand && run.Rig.Time > back+0.6 && run.Rig.Time < back+0.8 && f.GetPower() == 0 {
					return fmt.Sprintf("wheel %d: switched off and on, and still cut", i)
				}
			}
			if told < loops || float64(pushed) > 0.2*float64(loops) {
				return fmt.Sprintf("wheel %d with a lead off: told in %d of %d loops, pushed in %d", i, told, loops, pushed)
			}
			if math.Abs(run.Rig.W-1450) > 100 || f.GetWheelFault() != "" || f.IsEncoderDead() {
				return fmt.Sprintf("wheel %d, plugged in 9 s ago: %.0f ticks/s, says %q", i, run.Rig.W, f.GetWheelFault())
			}
			return ""
		}) {
			must(said == "", "%s", said)
		}
		//counting backward is wired wrong: never again by itself
		withFlywheel(func(f *sentFlywheel) {
			f.SetVelocity(1450, true)
			f.loops(16, func(k int) float64 { return -math.Min(900, 300*float64(k)) })
			for range 600 {
				f.loop(-900)
				must(f.first.power == 0 && f.GetWheelFault() != "", "%.0f s after it counted backward it sends %.2f, says %q", f.now, f.first.power, f.GetWheelFault())
			}
		})
	})
}

func slowEngine() (*ShotTuneEngineTest, *robot.ShotTuneEngine) {
	return NewShotTuneEngineTest(), ShotTuneEngineTest_engine()
}

// while the cable was off nobody asked if the wheel is slow. The first question after it took all that time for being slow: 15 of 600 sessions
// failed the moment the cable was in
func TestFixedBugTest_pluggingInDoesNotEndTheSession(t *testing.T) {
	promise(t, "FixedBugTest.pluggingInDoesNotEndTheSession", func() {
		_, e := slowEngine()
		wanted, now := e.Speed(45), 0.0
		for ; now < 1; now += 0.03 {
			e.Reaching(now, 1, wanted-300, wanted)
		}
		now += 25
		for wheel := wanted - 450; wheel < wanted; wheel += 12 {
			e.Reaching(now, 1, wheel, wanted)
			now += 0.03
		}
		must(e.Phase() == robot.ShotTuneEngine_Phase_STATION && e.Wanted() == 45 && e.Note() == "" && e.Speed(45) == wanted, "%v, wants %.0f in, %s %s", e.Phase(), e.Wanted(), e.Failure(), e.Note())
	})
}

// the checks only waited: "WAIT: wheel 2027, needs 2250" until the driver gave up
func TestFixedBugTest_aCheckTheWheelIsTooSlowForMovesOrEnds(t *testing.T) {
	promise(t, "FixedBugTest.aCheckTheWheelIsTooSlowForMovesOrEnds", func() {
		for _, near := range []bool{true, false} {
			hand, e := slowEngine()
			//a hood like ours: 38 in takes much more than 54
			for _, b := range [][4]float64{{45.4, 1472, 4, 0}, {45.4, 1459, 4, 0}, {66.3, 1582, 1, 3}, {66.3, 1469, 4, 0}} {
				hand.Shoot(e, b[0], b[1])
				must(e.Submit(int32(b[2]), 0, int32(b[3]), 0, 0), "refused: %s", e.Note())
			}
			for range 30 {
				if e.StationsDone() && (near || e.Wanted() == 54) {
					break
				}
				hand.Shoot(e, e.Wanted(), e.Speed(e.Wanted()))
				must(e.Submit(4, 0, 0, 0, 0), "refused: %s", e.Note())
			}
			at, needs := e.Wanted(), e.Speed(e.Wanted())
			must(e.Phase() == robot.ShotTuneEngine_Phase_VERIFY && (at < 45) == near, "%v at %.0f in", e.Phase(), at)
			most := needs - 65
			for end := hand.Now + 100; hand.Now < end && e.Phase() == robot.ShotTuneEngine_Phase_VERIFY; hand.Now += 0.03 {
				target := e.Speed(e.Wanted())
				e.Reaching(hand.Now, either(most < target, 1.0, 0.8), fmin(most, target), target)
			}
			if !near {
				must(e.Phase() == robot.ShotTuneEngine_Phase_FAILED && strings.Contains(e.Failure(), "Charged battery"), "%v at %.0f in, %q", e.Phase(), e.Wanted(), e.Failure())
				continue
			}
			must(e.Phase() == robot.ShotTuneEngine_Phase_VERIFY && e.Speed(e.Wanted()) <= most+60 && strings.Contains(e.Note(), "can't do"), "%v, wants %.0f at %.0f in, the wheel does %.0f. %s %s", e.Phase(), e.Speed(e.Wanted()), e.Wanted(), most, e.Failure(), e.Note())
		}
	})
}

// a flat hood: 36 in needs more than the wheel has, and what's left at 33 in (hoods that can shoot from there) says less again. The table took
// 33 in alone and the session failed after 7-8 good bursts with "need a wheel faster than 2250"
func TestFixedBugTest_aFlatHoodKeepsItsTable(t *testing.T) {
	promise(t, "FixedBugTest.aFlatHoodKeepsItsTable", func() {
		//distance, wheel, in, short, long
		for _, shots := range [][][5]float64{
			{{47.1, 1506, 4}, {47.2, 1498, 3, 1}, {43.3, 1496, 0, 4}, {44.2, 1610, 4}, {64.4, 1455, 4}, {64.5, 1424, 3, 1}, {40.7, 1771, 4}, {36.9, 2195, 4}},
			{{46.5, 1494, 1, 3}, {46.1, 1597, 4}, {64.5, 1693, 0, 0, 3}, {64.6, 1521, 3}, {64.4, 1514, 3, 0, 1}, {64.5, 1486, 4}, {38.2, 2127, 4}},
		} {
			hand, e := slowEngine()
			e.Relocalizes = true
			for k, b := range shots {
				if e.WantsRelocalize() {
					e.Relocalized(0.5, 100)
				}
				//the tuner sends it there; what counts is where it shot from
				hand.Shoot(e, b[0], b[1])
				must(e.Submit(int32(b[2]), int32(b[3]), int32(b[4]), int32(4-b[2]-b[3]-b[4]), 0), "burst %d refused: %s", k, e.Note())
			}
			must(e.Phase() == robot.ShotTuneEngine_Phase_VERIFY, "%v wants %.0f in: %s", e.Phase(), e.Wanted(), e.Failure())
			d, v := e.TableDistances(), e.Table()
			must(d[0] >= 36 && d[0] <= 45 && d[len(d)-1] >= 66, "the table goes from %.0f to %.0f in: %.0f", d[0], d[len(d)-1], v)
		}
	})
}

// a wheel that tops out at 1400: every ball short, and the driver was sent to check the hood and the aim
func TestFixedBugTest_nothingInOnASlowWheelBlamesTheWheel(t *testing.T) {
	promiseThen(t, "FixedBugTest.nothingInOnASlowWheelBlamesTheWheel", func() {
		for _, top := range []float64{1400, math.Inf(1)} {
			hand, e := slowEngine()
			robot.ShotTuneEngine_wheelTop = top
			for range 8 {
				hand.Shoot(e, 45, fmin(top, e.Speed(45)))
				must(e.Submit(0, 4, 0, 0, 0), "refused: %s", e.Note())
			}
			slow := strings.Contains(e.Failure(), "this wheel only does about 1400")
			must(e.Phase() == robot.ShotTuneEngine_Phase_FAILED && slow == (top == 1400) && strings.Contains(e.Failure(), "hood") != slow, "top %.0f: %q", top, e.Failure())
		}
	}, func() { robot.ShotTuneEngine_wheelTop = math.Inf(1) })
}

// plugged in again on new belts: holding takes under 0.7 A, and the line stayed until the next time the wheel sped up
func TestFixedBugTest_thePowerLineGoesWhenBothPullAgain(t *testing.T) {
	promise(t, "FixedBugTest.thePowerLineGoesWhenBothPullAgain", func() {
		c, now := robot.NewFlywheelPowerCheck(), 0.0
		see := func(n int, a, b float64) string {
			for range n {
				now += 0.2
				c.Update_double_double_double_double_double_double(now, 0.5, a, now, b, now)
			}
			return c.Line()
		}
		must(strings.Contains(see(30, 3, 0.01), "'shooter2'"), "not named: %q", c.Line())
		must(see(5, 0.4, 0.01) != "", "still off, and it's quiet")
		must(see(2, 0.4, 0.35) == "", "both pull again: %q", c.Line())
	})
}
