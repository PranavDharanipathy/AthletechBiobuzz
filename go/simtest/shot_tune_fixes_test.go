package simtest

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// a robot near ours: hood 58-63 and exit gain .47-.52 as the 20280629-185540 run fitted them, balls as other teams' videos have them
// (24.9 g, drag .44, next to no lift)
func robotLikeOurs(seed int64, hoodFrom, hoodTo float64) *ShotTuneEngineTest_OtherRobot {
	o := &ShotTuneEngineTest_OtherRobot{Random: jrt.NewRandom(seed * (-7046029254386353131))}
	o.Random.NextDouble()
	o.Angle = hoodFrom + (hoodTo-hoodFrom)*o.Random.NextDouble()
	o.Gain = 0.47 + 0.05*o.Random.NextDouble()
	o.Exit = 10.24 + 2.7*jrt.Math_cos(jrt.Math_toRadians(o.Angle)) + o.Spread(0.5)
	o.Drag = 0.44 + o.Spread(0.11)
	o.Lift = -0.1 + 0.1*o.Random.NextGaussian()
	o.Mass = 24.9 + o.Random.NextGaussian()
	o.Exponent = 1 + o.Spread(0.05)
	o.Offset = o.Random.NextGaussian()
	return o
}

// the best any speed can do there
func (o *ShotTuneEngineTest_OtherRobot) best(distance float64) float64 {
	best := 0.0
	for wheel := 1200.0; wheel <= 2250; wheel += 15 {
		best = fmax(best, o.Chance(wheel, distance))
	}
	return best
}

// sessions that failed, tables with a distance 36-66 in under 70% of the best possible
func tuneLikeOurs(n int, hoodFrom, hoodTo float64) (failed, bad int, why string) {
	for _, said := range atOnce(n, func(i int32) string {
		r := robotLikeOurs(int64(500+i), hoodFrom, hoodTo)
		e := ShotTuneEngineTest_engine()
		NewShotTuneEngineTest().Play(e, r, false)
		if e.Phase() != robot.ShotTuneEngine_Phase_DONE {
			return "FAILED " + e.Failure()
		}
		for k, d := range e.TableDistances() {
			if best := 0.0; d >= 36 && d <= 66 {
				if best = r.best(d); best > 0.3 && r.Chance(e.Table()[k], d) < 0.7*best {
					return fmt.Sprintf("bad at %.0f in (hood %.1f)", d, r.Angle)
				}
			}
		}
		return ""
	}) {
		if strings.HasPrefix(said, "FAILED") {
			failed++
			why += "\n" + said
		} else if said != "" {
			bad++
			why += "\n" + said
		}
	}
	return failed, bad, why
}

// the launch grid began at a 58 deg hood and ours fits as 59.4 +-1.2: half the chance had nowhere to go. And 8 bursts with nothing in at 33 in, the
// narrowest window there is, threw the session away. 400 robots like ours, before -> now: failed 20 -> 1, a distance under 70% of the best 64 -> 23
func TestFixedBugTest_ourHoodIsNotAtTheGridsEdge(t *testing.T) {
	promise(t, "FixedBugTest.ourHoodIsNotAtTheGridsEdge", func() {
		failed, bad, why := tuneLikeOurs(100, 58, 63)
		jrt.System_out.Println_String(fmt.Sprintf("SHOT TUNER, robots like ours: %d failed, %d with a bad distance", failed, bad))
		must(failed <= 1 && bad <= 10, "%d failed, %d have a bad distance:%s", failed, bad, why)
	})
}

// 20280629-185540 t 425-455: target 1946, full power, 1613-1793, and it said "WAIT: wheel 1700, needs 1946" for 30 s. The driver never heard that
// it can't get there. Now the station moves to where the wheel is fast enough and the table is cut there
func TestFixedBugTest_theShotTunerGivesUpASpeedTheWheelHasnt(t *testing.T) {
	top := robot.ShotTuneEngine_wheelTop
	promiseThen(t, "FixedBugTest.theShotTunerGivesUpASpeedTheWheelHasnt", func() {
		//that run's own bursts
		near := func() (*robot.ShotTuneEngine, *ShotTuneEngineTest) {
			robot.ShotTuneEngine_wheelTop = math.Inf(1)
			hand, e := NewShotTuneEngineTest(), ShotTuneEngineTest_engine()
			for _, b := range [][4]float64{{45.4, 1472, 4, 0}, {45.4, 1459, 4, 0}, {66.3, 1582, 1, 3}, {66.3, 1469, 4, 0}} {
				hand.Shoot(e, b[0], b[1])
				must(e.Submit(int32(b[2]), 0, int32(b[3]), 0, 0), "refused: %s", e.Note())
			}
			must(e.Wanted() == 33, "after them it wants %.0f in", e.Wanted())
			return e, hand
		}
		//as fast as it went that evening, and a wheel too slow for any close shot
		for _, stuck := range []float64{1760, 1560} {
			e, hand := near()
			wanted := e.Speed(33)
			must(wanted > 1850, "33 in needs %.0f here, that shows nothing", wanted)
			//still speeding up at full power: wait
			now := hand.Now
			for speed := 1200.0; speed < wanted-70; speed += 6 {
				now += 0.03
				e.Reaching(now, 1, speed, wanted)
				must(e.Speed(33) == wanted && e.Wanted() == 33, "it gave up at %.0f though the wheel still speeds up", speed)
			}
			//stuck under it, but not at full power, or with the target just set: not the wheel's fault
			for range 200 {
				now += 0.03
				e.Reaching(now, 0.8, wanted-250, wanted)
			}
			must(e.Wanted() == 33, "it gave up without full power")
			from := now
			for e.Wanted() == 33 && now < from+20 {
				now += 0.03
				e.Reaching(now, 1, stuck+10*math.Sin(3*now), wanted)
			}
			must(e.Wanted() > 33 && now-from > 2 && now-from < 8, "at full power and stuck at %.0f for %.1f s: it wants %.0f in", stuck, now-from, e.Wanted())
			must(e.Speed(e.Wanted()) <= stuck, "it asks for %.0f, the wheel does %.0f", e.Speed(e.Wanted()), stuck)
			must(strings.Contains(e.Note(), "can't"), "%.0f of %.0f, the driver isn't told: %q, %v %s", stuck, wanted, e.Note(), e.Phase(), e.Failure())
			for range 40 {
				if e.Phase() != robot.ShotTuneEngine_Phase_STATION {
					break
				}
				hand.Shoot(e, e.Wanted(), e.Speed(e.Wanted()))
				must(e.Submit(4, 0, 0, 0, 0), "refused: %s", e.Note())
			}
			must(e.Phase() == robot.ShotTuneEngine_Phase_VERIFY, "it ends as %v: %s", e.Phase(), e.Failure())
			for k, v := range e.Table() {
				must(v <= stuck, "the table has %.0f at %.0f in, the wheel does %.0f", v, e.TableDistances()[k], stuck)
			}
		}
		//a wheel that can't even do the easy distances is a failure in plain words, not a wait for ever
		e, _ := near()
		for k := range 1000 {
			e.Reaching(1000+0.03*float64(k), 1, 1000, e.Speed(33))
		}
		must(e.Phase() == robot.ShotTuneEngine_Phase_FAILED && strings.Contains(e.Failure(), "Charged battery"), "a wheel that only does 1000: %v %q", e.Phase(), e.Failure())
	}, func() { robot.ShotTuneEngine_wheelTop = top })
}

// wheelTop is static, so it outlives the OpMode: a slow wheel's limit from the last session would cut the next one's table (new belts, or
// a wheel result that can't be read)
func TestFixedBugTest_aSlowWheelIsForgottenInTheNextSession(t *testing.T) {
	top := robot.ShotTuneEngine_wheelTop
	promiseThen(t, "FixedBugTest.aSlowWheelIsForgottenInTheNextSession", func() {
		fresh := func() float64 {
			ShotTuneEngineTest_engine()
			return robot.ShotTuneEngine_maxSpeed()
		}
		robot.ShotTuneEngine_wheelTop = math.Inf(1)
		want := fresh()
		robot.ShotTuneEngine_wheelTop = 1500
		got := fresh()
		must(got == want, "the next session stops at %.0f, not %.0f", got, want)
	}, func() { robot.ShotTuneEngine_wheelTop = top })
}
