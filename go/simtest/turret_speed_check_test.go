package simtest

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/internal/robotlog"
	"biobuzz/sim"
)

// the runs whose turret turned at 0.63-0.79 of its speed all through (steady speed on 3 V and more, and the hub's own speed reading: 264-280 deg/s where the others have 354-403)
var slowTurretRuns = []string{"20280612-003204", "20280612-004738", "20280612-115725", "20280612-124401", "20280612-124438", "20280612-124724", "20280612-124852", "20280612-124905", "20280612-141229"}

// it went slow at 97-131 s of this one
const turnedSlowRun = "20280611-182702"

func TestTurretSpeedCheckPromiseTest_itFindsTheHalfSpeedRunsAndNoOthers(t *testing.T) {
	promise(t, "TurretSpeedCheckPromiseTest.itFindsTheHalfSpeedRunsAndNoOthers", func() {
		var names []string
		for _, n := range robotlog.Names("../logs/RobotLog") {
			if n >= "20280611-174526" && n < "20280629" && !strings.Contains(n, "Tuner") {
				names = append(names, n)
			}
		}
		must(len(names) > 80, "only %d runs", len(names))
		type result struct {
			rows           int
			told           float64
			back           bool
			healed, judged bool
		}
		slow, said, judged := 0, 0, 0
		for i, r := range atOnce(len(names), func(i int32) result {
			run, err := robotlog.Open("../logs/RobotLog/" + names[i])
			must(err == nil, "%s: %v", names[i], err)
			tm, volts, pos := run.Col("time.t"), run.Col("turret.volts"), run.Col("turret.position")
			res := result{told: math.NaN()}
			if tm == nil || volts == nil || pos == nil {
				return res
			}
			c := robot.NewTurretSpeedCheck()
			for k := range tm {
				if math.IsNaN(volts[k]) || math.IsNaN(pos[k]) {
					continue
				}
				//a row has the volts of the loop before and the angle of now, as TurretSafety has them
				c.Update(tm[k], volts[k], pos[k])
				res.rows++
				if c.SlowTurret && math.IsNaN(res.told) {
					res.told = tm[k]
				}
				res.back = res.back || c.Backwards
				res.judged = res.judged || !math.IsNaN(c.Share)
			}
			return res
		}) {
			n := names[i]
			must(!r.back, "%s: says the encoder counts backwards", n)
			if r.judged {
				judged++
			}
			isSlow := false
			for _, s := range slowTurretRuns {
				isSlow = isSlow || strings.HasPrefix(n, s)
			}
			switch {
			case isSlow:
				slow++
				if !math.IsNaN(r.told) {
					said++
					must(r.told < 70, "%s: told only at %.0f s", n, r.told)
				}
			case strings.HasPrefix(n, turnedSlowRun):
				must(r.told > 97, "%s went slow after 97 s, told at %.0f s", n, r.told)
			default:
				must(math.IsNaN(r.told), "%s turns at full speed, told slow at %.0f s", n, r.told)
			}
		}
		fmt.Printf("TURRET speed check: %d of %d slow runs told, %d runs had a hard push\n", said, slow, judged)
		//two of them are 11 and 19 s long
		must(slow == 9 && said >= 7, "%d of %d slow runs told", said, slow)
	})
}

// volts through controller and TurretSafety, as TurretBase; the aim turns to 160 deg at this speed from 2 s on. Farthest it got, and when it was cut
func turretChasing(encoder, speed, seconds float64) (far, cut float64, safety *robot.TurretSafety) {
	tpd := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE
	c := robot.NewTurretController()
	c.ApplyConstants(tpd)
	safety = robot.NewTurretSafety()
	turret := sim.NewCrServoTurret(TurretPlants_params_double_double(1, 1), 3)
	turret.EncoderSign = encoder
	last, next := 0.0, 0.0
	cut = math.NaN()
	for t := 0.0; t < seconds; t += 0.0005 {
		if t >= next {
			aim, rate := 0.0, 0.0
			if t > 2 {
				aim, rate = min(160, speed*(t-2)), speed
				if aim == 160 {
					rate = 0
				}
			}
			pos := turret.EncoderPosition()
			v := safety.Apply(t, c.Update(t-last, aim*tpd, rate*tpd, pos), pos, c.PulsesWithoutCounts)
			last, next = t, t+0.033
			if t > TurretPlants_SERVO_WAKE {
				turret.Command(turretSent(t), v, v)
			}
			if math.IsNaN(cut) && (safety.Frozen || safety.Speed.Backwards) {
				cut = t
			}
		}
		turret.Step(t, 0.0005)
		far = max(far, math.Abs(turret.Position()/tpd))
	}
	return
}

// a reversed encoder ran it into the drag chain (183 deg) at speed and was cut only there
func TestTurretSpeedCheckPromiseTest_anEncoderCountingBackwardsStopsItBeforeTheChain(t *testing.T) {
	promise(t, "TurretSpeedCheckPromiseTest.anEncoderCountingBackwardsStopsItBeforeTheChain", func() {
		for _, speed := range []float64{60, 150, 300} {
			far, cut, s := turretChasing(-1, speed, 8)
			fmt.Printf("TURRET encoder backwards, aim at %.0f deg/s: cut at %.2f s, got to %.0f deg\n", speed, cut, far)
			must(s.Speed.Backwards && far < 150, "aim at %.0f deg/s: cut at %.2f s, turned %.0f deg", speed, cut, far)
			_, cut, s = turretChasing(1, speed, 8)
			must(math.IsNaN(cut) && !s.Speed.SlowTurret, "a good one, aim at %.0f deg/s: cut at %.2f s, slow %v", speed, cut, s.Speed.SlowTurret)
		}
	})
}
