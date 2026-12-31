package simtest

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/sim"
	"biobuzz/sim/simcode"
)

// what is wrong with the robot or its room while the Drivetrain Autotuner runs
type driveFault struct {
	name             string
	volts, otherAmps float64
	motor            [4]float64 // lf rf lb rb
	ahead, left      float64    // a wall that many in away
	deadFrom         float64    // the Pinpoint stands still from then on
	pod              float64    // strafe pod
	seed             int64
	says             string
}

func driveAsBuilt(name, says string) driveFault {
	return driveFault{name: name, volts: 13.1, motor: [4]float64{1, 1, 1, 1}, pod: 1, seed: 9, says: says}
}

func tuneFaulty(rp *sim.RobotParams, c driveFault) (*robot.DriveAutotuneEngine, float64) {
	e, travel, _ := tuneTimed(rp, c)
	return e, travel
}

func tuneTimed(rp *sim.RobotParams, c driveFault) (e *robot.DriveAutotuneEngine, travel, seconds float64) {
	const in, h = 39.3701, 0.001
	d := sim.NewMecanumDrive(rp.Drive())
	d.Reset(0, 0, 0)
	battery, rnd := rp.Battery(c.volts), rand.New(rand.NewSource(c.seed))
	loop := sim.NewCodeLoop(driveLoop, sim.CodeLoop_SPREAD, c.seed+3)
	n := simcode.NewDriveCodeScenario_Noise()
	e = robot.NewDriveAutotuneEngine()
	wheels, applied := make([]float64, 4), make([]float64, 4)
	var late [][5]float64
	var last [6]float64
	next, volts := 0.0, c.volts
	for t := 0.0; t < 200 && !e.IsDone() && !e.IsFaulted(); t += h {
		if t >= next {
			next += loop.Next()
			if battery.LastVolts() > 1 {
				volts += (battery.LastVolts() - volts) / 4
			}
			if c.deadFrom == 0 || t < c.deadFrom {
				g := rnd.NormFloat64
				last = [6]float64{d.X()*in + n.PositionIn*g(), c.pod*d.Y()*in + n.PositionIn*g(), math.Remainder(d.Heading()+n.HeadingRad*g(), 2*math.Pi), d.Vx()*in + n.VelocityIn*g(), c.pod*d.Vy()*in + n.VelocityIn*g(), d.Omega() + n.OmegaRad*g()}
			} else {
				last[3], last[4], last[5] = 0, 0, 0
			}
			e.Update(t, last[0], last[1], last[2], last[3], last[4], last[5], volts)
			u := e.GetPower()
			robot.DriveController_wheels(u[0], u[1], u[2], wheels)
			late = append(late, [5]float64{t + n.CommandDelay, wheels[0], wheels[1], wheels[2], wheels[3]})
		}
		for len(late) > 0 && t >= late[0][0] {
			copy(applied, late[0][1:])
			late = late[1:]
		}
		d.SetPowers(applied[0]*c.motor[0], applied[1]*c.motor[1], applied[2]*c.motor[2], applied[3]*c.motor[3])
		d.Step(h, battery, c.otherAmps)
		if c.ahead > 0 && d.X()*in > c.ahead {
			d.MoveTo(c.ahead/in, d.Y())
			d.Collide(-1, 0, 0)
		}
		if c.left > 0 && d.Y()*in > c.left {
			d.MoveTo(d.X(), c.left/in)
			d.Collide(0, -1, 0)
		}
		travel, seconds = max(travel, math.Hypot(d.X(), d.Y())*in), t
	}
	return
}

// a wall, a dead Pinpoint or something wired backwards ended as "done" (strafe kV 10x too big went into the code), or drove 72 in blind and blamed the room
func TestDriveAutotunePromiseTest_aWallOrABadSensorIsNeverATune(t *testing.T) {
	measuredRobot(t, "DriveAutotunePromiseTest.aWallOrABadSensorIsNeverATune", func(rp *sim.RobotParams) {
		var cases []driveFault
		add := func(name, says string, change func(*driveFault)) {
			c := driveAsBuilt(name, says)
			change(&c)
			cases = append(cases, c)
		}
		add("a wall 12 in to the left", "going left", func(c *driveFault) { c.left = 12 })
		add("a wall 12 in ahead", "going forward", func(c *driveFault) { c.ahead = 12 })
		add("a wall 2 in ahead", "forward", func(c *driveFault) { c.ahead = 2 })
		add("the Pinpoint dead from the start", "Pinpoint", func(c *driveFault) { c.deadFrom = 0.01 })
		add("every motor reversed", "the other way", func(c *driveFault) { c.motor = [4]float64{-1, -1, -1, -1} })
		add("the strafe pod reversed", "pod's direction", func(c *driveFault) { c.pod = -1 })
		add("a dead motor", "", func(c *driveFault) { c.motor[1] = 0 })
		for i, e := range atOnce(len(cases), func(i int32) *robot.DriveAutotuneEngine {
			e, travel := tuneFaulty(rp, cases[i])
			must(e.IsFaulted(), "%s: %s", cases[i].name, e.GetStatus())
			must(travel < 45, "%s: drove %.0f in", cases[i].name, travel)
			return e
		}) {
			must(strings.Contains(e.GetStatus(), cases[i].says), "%s, it says: %s", cases[i].name, e.GetStatus())
		}
	})
}

// the model is at 12 V: a half-empty battery or a match load made kV up to 1.7x as big, so the held robot drove a third slower
func TestDriveAutotunePromiseTest_theBatteryDoesNotMatter(t *testing.T) {
	measuredRobot(t, "DriveAutotunePromiseTest.theBatteryDoesNotMatter", func(rp *sim.RobotParams) {
		full, _ := tuneFaulty(rp, driveAsBuilt("13.1 V", ""))
		must(full.IsDone(), "13.1 V: %s", full.GetStatus())
		for range atOnce(18, func(i int32) bool {
			c := driveAsBuilt("", "")
			c.volts, c.otherAmps = []float64{12.6, 11, 11}[i%3], []float64{0, 0, 15}[i%3]
			c.seed = int64(20 + i/3)
			e, travel := tuneFaulty(rp, c)
			must(e.IsDone(), "%.1f V, %.0f A, seed %d: %s", c.volts, c.otherAmps, c.seed, e.GetStatus())
			must(travel < 40, "%.1f V: drove %.0f in", c.volts, travel)
			for a, name := range []string{"forward", "left", "turn"} {
				k, w := e.GetController(), full.GetController()
				must(math.Abs(k.KV[a]/w.KV[a]-1) < 0.12, "%s at %.1f V, %.0f A, seed %d: kV %.4f, on a full battery %.4f", name, c.volts, c.otherAmps, c.seed, k.KV[a], w.KV[a])
			}
			return true
		}) {
		}
	})
}

// it blamed the room ("something was in the way") when the Pinpoint died in a step, and dead in the last hold it ended as done
func TestDriveAutotunePromiseTest_aDeadPinpointIsNamed(t *testing.T) {
	measuredRobot(t, "DriveAutotunePromiseTest.aDeadPinpointIsNamed", func(rp *sim.RobotParams) {
		var ends [7]float64
		for i := range ends {
			c := driveAsBuilt("", "")
			c.seed = int64(30 + i)
			_, _, ends[i] = tuneTimed(rp, c)
		}
		for range atOnce(300, func(i int32) bool {
			c := driveAsBuilt("", "")
			c.seed = int64(30 + i%7)
			//up to 2 s before the end: the last look at the last hold is all that's left then
			c.deadFrom = 0.5 + (ends[i%7]-2.5)*float64(i)/300
			e, _ := tuneFaulty(rp, c)
			must(e.IsFaulted() && strings.Contains(e.GetStatus(), "Pinpoint"), "dead from %.2f of %.1f s: %s", c.deadFrom, ends[i%7], e.GetStatus())
			return true
		}) {
		}
	})
}

// a Pinpoint that dies on the way keeps its last pose: the full-power burst and brake then went on for 1.7 s, up to 129 in
func TestDriveAutotunePromiseTest_aPinpointDyingOnTheWayStopsIt(t *testing.T) {
	measuredRobot(t, "DriveAutotunePromiseTest.aPinpointDyingOnTheWayStopsIt", func(rp *sim.RobotParams) {
		most := 0.0
		for _, r := range atOnce(120, func(i int32) float64 {
			c := driveAsBuilt("", "")
			c.deadFrom, c.seed = 2+0.3*float64(i), int64(30+i%7)
			e, travel := tuneFaulty(rp, c)
			must(e.IsFaulted(), "dead from %.1f s: %s", c.deadFrom, e.GetStatus())
			must(travel < 60, "dead from %.1f s: drove %.0f in, %s", c.deadFrom, travel, e.GetStatus())
			return travel
		}) {
			most = max(most, r)
		}
		fmt.Printf("DRIVE tuner, Pinpoint dying at 2-38 s: drove %.0f in at most\n", most)
	})
}
