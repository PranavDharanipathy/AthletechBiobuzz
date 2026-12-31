package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
)

const (
	gateLoop   = 0.02
	gateTarget = 1450
	gateFirst  = 0.3
	gateGap    = 0.115
)

type gateRig struct {
	*robot.FeedGate
	now float64
	// the wheel's speed when the next ball gets there
	speed func(balls int32) float64
	asked float64
}

func newGateRig(speed func(balls int32) float64) *gateRig {
	return &gateRig{FeedGate: robot.NewFeedGate(), speed: speed}
}

func (g *gateRig) loop(wanted bool) bool {
	g.now += gateLoop
	return g.Update(g.now, wanted, gateTarget, func(seconds float64, hits []float64, balls int32) float64 {
		g.asked = fmin(g.asked, seconds)
		for _, hit := range hits[:balls] {
			g.asked = fmin(g.asked, hit)
		}
		return g.speed(balls)
	}, math.NaN(), gateFirst, gateGap, 60, 40)
}

// the seconds of the next opening
func (g *gateRig) opening() float64 {
	for k := 0; !g.loop(true); k++ {
		must(k < 200, "it never opened")
	}
	start := g.now
	for g.loop(true) {
		must(g.now < start+5, "it never shut")
	}
	return g.now - start
}

// an opening that got no ball out makes the next ones longer, up to a limit; reset forgets that
func TestFeedGatePromiseTest_emptyOpeningsGrowUpToALimit(t *testing.T) {
	promise(t, "FeedGatePromiseTest.emptyOpeningsGrowUpToALimit", func() {
		//with a ball on its way it always wants to wait for the dip, and none ever comes
		g := newGateRig(func(balls int32) float64 { return either(balls > 0, gateTarget-1000.0, gateTarget) })
		g.Contacts = 0
		first := g.opening()
		most := first
		for range 12 {
			most = fmax(most, g.opening())
		}
		must(most > first+gateLoop, "12 empty openings and none got longer than %.2f s", first)
		must(most <= first+g.EmptyExtraMax+gateLoop+1e-9, "an opening of %.2f s after empty ones, the first was %.2f and the limit is +%.2f", most, first, g.EmptyExtraMax)
		must(g.asked >= 0, "it judged a ball %.2f s in the past", -g.asked)
		g.Reset()
		again := g.opening()
		must(math.Abs(again-first) < 1e-9, "after reset the first opening is %.2f s, it was %.2f", again, first)
	})
}

// forced = let go though the wheel wasn't there. A wheel that gets there in time isn't forced, one that never does is, after maxHold
func TestFeedGatePromiseTest_forcedOnlyWhenTheWheelNeverGotThere(t *testing.T) {
	promise(t, "FeedGatePromiseTest.forcedOnlyWhenTheWheelNeverGotThere", func() {
		for _, late := range []bool{false, true} {
			held := 0.0
			g := newGateRig(nil)
			g.MaxHold = 0.5
			g.speed = func(int32) float64 { return either(!late && held >= g.MaxHold-1e-9, gateTarget, gateTarget-500.0) }
			for !g.loop(true) {
				held += gateLoop
				must(held < 1, "it held a ball for %.2f s, the limit is %.2f", held, g.MaxHold)
			}
			must(held >= g.MaxHold-gateLoop, "it let a ball go after %.2f s with the wheel far off", held)
			want := either[int32](late, 1, 0)
			must(g.Forced == want, "wheel there: %v, forced %d times", !late, g.Forced)
		}
	})
}

// a press starves if it was long enough and no ball got out: once, whatever comes after it
func TestFeedGatePromiseTest_aStarvedPressCountsOnce(t *testing.T) {
	promise(t, "FeedGatePromiseTest.aStarvedPressCountsOnce", func() {
		ready := false
		g := newGateRig(func(int32) float64 { return either(ready, gateTarget, gateTarget-500.0) })
		press := func(seconds float64) {
			for range int(math.Round(seconds / gateLoop)) {
				g.loop(true)
			}
			for range 100 {
				g.loop(false)
			}
		}
		press(0.1)
		must(g.Starved == 0, "a tap isn't starved")
		must(math.Abs(g.HeldSeconds-0.08) < 0.021, "it held for about 0.1 s and says %.2f", g.HeldSeconds)
		press(1)
		must(g.Starved == 1, "one starved press counted %d times", g.Starved)
		press(0.1)
		must(g.Starved == 1, "a tap after it isn't starved: each press has its own time")
		ready = true
		press(1)
		must(g.Starved == 1, "balls got out, so this press wasn't starved")
	})
}
