package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
)

// one good reading isn't a repaired cable: closed loop only after BACK_SECONDS of them
func TestFlywheelEncoderCheckPromiseTest_oneGoodReadingIsNotEnough(t *testing.T) {
	promise(t, "FlywheelEncoderCheckPromiseTest.oneGoodReadingIsNotEnough", func() {
		c := FlywheelEncoderReplayTest_check()
		c.Update(0, 1450, 0.5, 1450)
		must(c.Update(0.03, 0, 0.5, 1450), "1450 to 0 in one reading is a dead encoder")
		now := 0.03
		for k := range 40 {
			now += 0.03
			must(c.Update(now, either(k%4 == 3, 0.0, 1450.0), 0.5, 1450), "a loose cable (every 4th reading 0) counts as repaired after %.2f s", now-0.03)
		}
		since := now
		for c.Update(now, 1450, 0.5, 1450) {
			now += 0.03
			must(now < since+c.BackSeconds+0.1, "good readings for %.2f s and still dead", now-since)
		}
		must(now-since > c.BackSeconds-0.1, "alive again after only %.2f s of good readings", now-since)
	})
}

// an encoder that lost counts is out until it has turned with the wheel; standing still shows nothing
func TestFlywheelCountsPromiseTest_standingStillProvesNothing(t *testing.T) {
	promise(t, "FlywheelCountsPromiseTest.standingStillProvesNothing", func() {
		const room = 40
		c := robot.NewFlywheelCounts()
		now, position, lost := 0.0, 0.0, 0.0
		c.Start(now, 0, 0, 0)
		step := func(speed float64) {
			now += 0.03
			position += speed * 0.03
			c.Update(now, position-lost, position, position, room)
		}
		for range 30 {
			step(1450)
		}
		must(c.Uses(0) && c.Uses(1), "both turn with the wheel")
		lost = 500
		step(1450)
		must(!c.Uses(0) && c.Uses(1), "the first one missed 500 ticks and is still used")
		for range 100 {
			step(0)
		}
		must(!c.Uses(0), "the first one is back in though the wheel hasn't moved")
		for range 30 {
			step(1450)
		}
		must(c.Uses(0) && c.Uses(1), "it has turned with the wheel for 0.9 s and is still out")
	})
}

// neither fits the model any more: the speed the counts themselves show, from one of them if the other gives nothing
func TestFlywheelCountsPromiseTest_oneEncoderCanInsistAlone(t *testing.T) {
	promise(t, "FlywheelCountsPromiseTest.oneEncoderCanInsistAlone", func() {
		for dead := range 3 {
			c := robot.NewFlywheelCounts()
			c.Start(0, 0, 0, 0)
			insisted := math.NaN()
			for k := 1; k <= 40; k++ {
				now := 0.03 * float64(k)
				count := []float64{900 * now, 900 * now}
				if dead < 2 {
					count[dead] = math.NaN()
				}
				//the model thinks 1450
				c.Update(now, count[0], count[1], 1450*now, 30)
				if c.Insisted == c.Insisted {
					insisted = c.Insisted
				}
			}
			must(math.Abs(insisted-900) < 1, "encoder without counts: %d (2 = none). The wheel does 900, insisted on %.0f", dead, insisted)
		}
	})
}

// waits are in loops that really ran: one long hiccup can't decide on its own
func TestFlywheelSpeedReaderPromiseTest_oneLongLoopDecidesNothing(t *testing.T) {
	promise(t, "FlywheelSpeedReaderPromiseTest.oneLongLoopDecidesNothing", func() {
		r := robot.NewFlywheelSpeedReader()
		r.Update(0, 1450, 1450)
		r.Update(2, 1450, 1450)
		must(!r.IsSecondPresent(), "one 2 s loop and the second encoder is trusted")
		now := 2.0
		for range 20 {
			now += 0.03
			r.Update(now, 1450, 1450)
		}
		must(r.IsSecondPresent() && r.UsingBoth(), "they agree for 0.6 s")
		for range 10 {
			now += 0.03
			r.Update(now, 1450, 0)
		}
		must(r.IsSecondDead(), "0.3 s of 0 while the other one turns")
		now += 0.03
		r.Update(now, 1450, 1450)
		r.Update(now+2, 1450, 1450)
		must(!r.UsingBoth(), "one 2 s loop and the dead encoder counts again")
	})
}

func steadyObserver() *robot.FlywheelObserver {
	o := robot.NewFlywheelObserver()
	o.Model.Set(robot.FlywheelModel_fromConstants())
	o.Lag = robot.FlywheelConstants_FLYWHEEL_OBSERVER_LAG
	o.Gain = robot.FlywheelConstants_FLYWHEEL_OBSERVER_GAIN
	o.LoadGain = robot.FlywheelConstants_FLYWHEEL_OBSERVER_LOAD_GAIN
	o.ContactDrop = robot.FlywheelConstants_FLYWHEEL_CONTACT_DROP
	o.BallDrop = robot.FlywheelConstants_FLYWHEEL_BALL_DROP
	return o
}

// a dip no ball can make (a belt catching, a lost reading) doesn't teach it what a ball takes: the feed gate counts on that
func TestFlywheelObserverPromiseTest_aHugeDipIsNotABall(t *testing.T) {
	promise(t, "FlywheelObserverPromiseTest.aHugeDipIsNotABall", func() {
		for _, dip := range []struct {
			ticks  float64
			learns bool
		}{{70, true}, {700, false}} {
			o := steadyObserver()
			volts := 12.5
			power := o.Model.HoldVolts(1450, 0) / volts
			now := 0.0
			o.SetDrive(power, volts)
			for ; now < 1; now += 0.03 {
				o.Update(now, 1450, true)
				o.SetDrive(power, volts)
			}
			before := o.BallDrop
			for end := now + 0.3; now < end; now += 0.03 {
				o.Update(now, 1450-dip.ticks, true)
				o.SetDrive(power, volts)
			}
			must((o.BallDrop != before) == dip.learns, "a dip of %.0f: ball drop %.1f, it was %.1f", dip.ticks, o.BallDrop, before)
			must(o.BallDrop > 20 && o.BallDrop < 150, "a ball takes %.0f ticks/s?", o.BallDrop)
		}
	})
}

// after a reset the past is empty: the old run's speeds aren't what the wheel did a moment ago
func TestFlywheelObserverPromiseTest_resetForgetsThePast(t *testing.T) {
	promise(t, "FlywheelObserverPromiseTest.resetForgetsThePast", func() {
		for loops := 30; loops < 100; loops++ {
			o := steadyObserver()
			now := 0.0
			for range loops {
				now += 0.02
				o.Update(now, 1450, true)
			}
			o.Reset()
			for range 3 {
				now += 0.02
				o.Update(now, 300, true)
				must(math.Abs(o.Innovation) < 30, "%d loops at 1450, reset, now 300: it expected %.0f", loops, o.LastPast)
			}
			must(o.Contacts == 0, "it saw a ball in the reset")
		}
	})
}
