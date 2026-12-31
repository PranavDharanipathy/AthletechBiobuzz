package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// The app keeps running between OpModes, so whatever one of these keeps in a static is still there in the next one (an auto's in the
// TeleOp). Each is played through once alone, then two new ones at once, one a bit behind the other: all three have to say the same
func TestCleanStartPromiseTest_nothingIsLeftFromTheRunBefore(t *testing.T) {
	promise(t, "CleanStartPromiseTest.nothingIsLeftFromTheRunBefore", func() {
		const loops = 300
		for _, c := range []struct {
			name string
			// a new one, and what it says in loop k
			start func() func(k int) float64
		}{
			{"FeedGate", feedGateRun},
			{"FlywheelObserver", observerRun},
			{"FlywheelObserver on counts", countObserverRun},
			{"Encoder's filter", encoderRun},
			{"DriveController", driveRun},
			{"TurretController", turretRun},
			{"TurretSafety", safetyRun},
			{"TurretRoute", routeRun},
			{"SpinPredictor", spinRun},
			{"PoseFilter", poseRun},
		} {
			alone := make([]float64, loops)
			said := map[float64]bool{}
			run := c.start()
			for k := range alone {
				alone[k] = run(k)
				said[alone[k]] = true
			}
			must(len(said) > 1, "%s always says the same: this shows nothing", c.name)
			first, second := c.start(), c.start()
			same := func(which string, k int, got float64) {
				must(math.Float64bits(got) == math.Float64bits(alone[k]), "%s, the %s new one, loop %d: %v, the run alone said %v", c.name, which, k, got, alone[k])
			}
			const behind = 13
			for k := range loops {
				same("first", k, first(k))
				if k >= behind {
					same("second", k-behind, second(k-behind))
				}
			}
		}
	})
}

func feedGateRun() func(int) float64 {
	contacts := int32(0)
	g := newGateRig(func(balls int32) float64 { return gateTarget - 70*float64(balls) })
	return func(k int) float64 {
		g.Configure(contacts)
		if g.loop(k%80 < 60) && k%9 == 0 {
			contacts++
		}
		return g.PredictedError + g.HeldSeconds + float64(g.Holds) + either(g.Open, 1000.0, 0)
	}
}

func observerRun() func(int) float64 {
	o, noise := steadyObserver(), jrt.NewRandom(5)
	return func(k int) float64 {
		o.SetDrive(0.5, 12)
		o.Update(0.03*float64(k), 1450+10*noise.NextGaussian()-either(k%50 < 3, 90.0, 0), k%100 < 60)
		return o.Velocity + 1000*o.Load + o.BallDrop
	}
}

func countObserverRun() func(int) float64 {
	o, noise := steadyObserver(), jrt.NewRandom(6)
	position := 0.0
	return func(k int) float64 {
		now, speed := 0.03*float64(k), 1450+10*noise.NextGaussian()-either(k%50 < 3, 90.0, 0)
		position += 0.03 * speed
		o.SetDrive(0.5, 12)
		//now and then a read that comes late, and from loop 200 an encoder that skips
		count := 2 * math.Floor(position/2)
		o.UpdateCounts(now+0.004, now, count+either(k%37 == 0, 30.0, 0), count-either(k > 200, 500.0, 0), speed, k%100 < 60)
		return o.Velocity + 1000*o.Load + o.BallDrop
	}
}

func encoderRun() func(int) float64 {
	e, noise := robot.NewEncoder(&sentMotor{sign: 1}), jrt.NewRandom(7)
	return func(k int) float64 {
		return e.UpdateFilteredVelocity_double_double(0.03*float64(k), 1450-300*math.Exp(-float64(k)/20)+15*noise.NextGaussian())
	}
}

func driveRun() func(int) float64 {
	c := robot.NewDriveController()
	command := make([]float64, 3)
	x, v := 0.0, 0.0
	return func(k int) float64 {
		command[0], command[2] = either(k%120 < 60, 0.5, 0), either(k%90 < 30, 0.2, 0)
		c.Update(driveLoop, command, x, 0, 0.1, v, 0, 0, 12)
		v += 0.2 * (60*c.Power[0] - v)
		x += v * driveLoop
		return c.Power[0] + 10*c.Power[1] + 100*c.Power[2]
	}
}

func turretRun() func(int) float64 {
	c, tpd := newTurretController()
	position := 0.0
	return func(k int) float64 {
		volts := c.Update(promiseLoop, either(k%100 < 50, 3.0, 60.0)*tpd, 0, position)
		if math.Abs(volts) > 1 {
			position += math.Copysign(math.Abs(volts)-1, volts) * 2 * tpd
		}
		return volts
	}
}

func safetyRun() func(int) float64 {
	r := newSafetyRig()
	return func(k int) float64 {
		if k%100 == 99 {
			r.s.Rearm()
		}
		return r.at(20+float64(k%100/50), firmPush())
	}
}

func routeRun() func(int) float64 {
	r := robot.NewTurretRoute()
	turret := 0.0
	return func(k int) float64 {
		aim := 250 * math.Sin(float64(k)/40)
		turret = r.Update(aim, 250*math.Cos(float64(k)/40)/40/promiseLoop, turret, robot.ShooterConstants_MIN_TURRET_POSITION_IN_DEGREES, robot.ShooterConstants_MAX_TURRET_POSITION_IN_DEGREES, robot.ShooterConstants_TURRET_SWING_MARGIN_DEGREES, float64(k)*promiseLoop)
		return turret
	}
}

func spinRun() func(int) float64 {
	s := robot.NewSpinPredictor()
	return func(k int) float64 {
		now := promiseLoop * float64(k)
		//the first look comes before the first command
		if k > 0 {
			s.Record(now, math.Sin(float64(k)/10))
		}
		if !s.Has(now, 1) {
			return -1
		}
		s.Predict(now, 0, 0.1, 6, 0.13, 0.06)
		return s.FutureOmega
	}
}

func poseRun() func(int) float64 {
	f := robot.NewPoseFilter(0.018, 0.027)
	return func(k int) float64 {
		x := 20 + 0.9*float64(k)
		f.Update(either(k%40 == 20, 0, x), 30, 0.5, 30, 0, 0, 0.03*float64(k))
		return f.X() + 1000*f.Y() + float64(f.Glitches())
	}
}
