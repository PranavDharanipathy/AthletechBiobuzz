package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
	"biobuzz/sim/simcode"
)

// one Drivetrain Autotuner run on the sim's drive, facing this way at the start; and which way it ends up facing, all turns counted
func autotuneFacing(p *sim.MecanumDrive_Params, battery *sim.Battery, heading float64) (*robot.DriveAutotuneEngine, float64) {
	const h, delay = 0.001, 0.12
	d := sim.NewMecanumDrive(p)
	d.Reset(0, 0, heading)
	e := robot.NewDriveAutotuneEngine()
	inch := 1 / 0.0254
	var late [][5]float64
	wheels, applied, next := make([]float64, 4), [5]float64{}, 0.0
	for t := 0.0; t < 200 && !e.IsDone() && !e.IsFaulted(); t += h {
		if t >= next {
			next += driveLoop
			//the Pinpoint's heading, -pi..pi
			e.Update(t, d.X()*inch, d.Y()*inch, math.Remainder(d.Heading(), 2*math.Pi), d.Vx()*inch, d.Vy()*inch, d.Omega(), 12.5)
			u := e.GetPower()
			robot.DriveController_wheels(u[0], u[1], u[2], wheels)
			late = append(late, [5]float64{t + delay, wheels[0], wheels[1], wheels[2], wheels[3]})
		}
		for len(late) > 0 && t >= late[0][0] {
			applied, late = late[0], late[1:]
		}
		d.SetPowers(applied[1], applied[2], applied[3], applied[4])
		d.Step(h, battery, 0)
	}
	return e, d.Heading()
}

func measuredRobot(t *testing.T, name string, test func(rp *sim.RobotParams)) {
	t.Helper()
	promise(t, name, func() {
		db := sim.ProfileDb_open(jrt.Files_createTempDirectory("drive-autotune-promise").Resolve_String("p.db"))
		defer db.Close()
		sim.MeasuredPlant_writeTo(db, false)
		db.FillExamples()
		test(sim.NewRobotParams(db))
	})
}

// 10 to 90 % of the way through a full-power push, on a drive without noise or delay: what the hold uses the number for. In a turn the tires slip for 40 ms only,
// then the motors are the limit (50 over the first 0.1 s, 61 in the best single ms), and the robot's logs have 31.5 rad/s^2 over the first 0.1 s of 83 hard turns
func hardestPush(rp *sim.RobotParams, a int32) float64 {
	d, battery := sim.NewMecanumDrive(rp.Drive()), rp.Battery(12.8)
	d.Reset(0, 0, 0)
	u, w := make([]float64, 3), make([]float64, 4)
	u[a] = 1
	robot.DriveController_wheels(u[0], u[1], u[2], w)
	var v []float64
	for range 260 {
		d.SetPowers(w[0], w[1], w[2], w[3])
		d.Step(0.001, battery, 0)
		v = append(v, simcode.DriveCodeScenario_axisSpeed(d, a))
	}
	top, from, to := v[len(v)-1], 0, 0
	for k, x := range v {
		if x < 0.1*top {
			from = k + 1
		}
		if x < 0.9*top {
			to = k + 1
		}
	}
	return (v[to] - v[from]) / (0.001 * float64(to-from))
}

// the hold never asks for more than the tires give, so what they give has to be measured right
func TestDriveAutotunePromiseTest_itMeasuresTheTraction(t *testing.T) {
	measuredRobot(t, "DriveAutotunePromiseTest.itMeasuresTheTraction", func(rp *sim.RobotParams) {
		truth := simcode.DriveCodeScenario_DriveModel_identify(rp.Drive(), rp.Battery(12.8), driveLoop)
		e, _ := autotuneFacing(rp.Drive(), rp.Battery(12.8), 0)
		must(e.IsDone(), "%s", e.GetStatus())
		c := e.GetController()
		for a, name := range []string{"forward", "left", "turn"} {
			most := hardestPush(rp, int32(a))
			must(math.Abs(c.MaxAccel[a]/most-1) < 0.2, "%s: most acceleration %.0f, the robot's is %.0f", name, c.MaxAccel[a], most)
			//never more than the best single ms, and driving straight, where it's the tires all the way, that best ms itself
			must(c.MaxAccel[a] < 1.2*truth.MaxAccel[a] && (a == 2 || c.MaxAccel[a] > 0.8*truth.MaxAccel[a]), "%s: most acceleration %.0f, its best ms %.0f", name, c.MaxAccel[a], truth.MaxAccel[a])
			must(math.Abs(c.MaxDecel[a]/truth.MaxDecel[a]-1) < 0.2, "%s: most braking %.0f, the robot's is %.0f", name, c.MaxDecel[a], truth.MaxDecel[a])
		}
	})
}

// a robot started facing the other way (the heading jumps from pi to -pi there) is tuned the same
func TestDriveAutotunePromiseTest_theWayItFacesDoesNotMatter(t *testing.T) {
	measuredRobot(t, "DriveAutotunePromiseTest.theWayItFacesDoesNotMatter", func(rp *sim.RobotParams) {
		want, turned := autotuneFacing(rp.Drive(), rp.Battery(12.8), 0)
		must(want.IsDone(), "facing 0: %s", want.GetStatus())
		//its last shoves are at the seam then
		seam := math.Remainder(math.Pi-turned, 2*math.Pi)
		for _, heading := range []float64{seam - 0.02, seam + 0.02, math.Pi / 2} {
			got, _ := autotuneFacing(rp.Drive(), rp.Battery(12.8), heading)
			must(got.IsDone(), "facing %.2f: %s", heading, got.GetStatus())
			for a, name := range []string{"forward", "left", "turn"} {
				x, y := got.GetController(), want.GetController()
				must(math.Abs(x.KV[a]/y.KV[a]-1) < 0.05 && math.Abs(x.Bandwidth[a]/y.Bandwidth[a]-1) < 0.3, "%s, facing %.2f: kV %.4f, bandwidth %.1f. Facing 0: %.4f, %.1f", name, heading, x.KV[a], x.Bandwidth[a], y.KV[a], y.Bandwidth[a])
			}
		}
	})
}
