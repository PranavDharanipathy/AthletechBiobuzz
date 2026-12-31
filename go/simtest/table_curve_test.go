package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/internal/tools/shotvideo"
	"biobuzz/jrt"
)

func boxes(v []float64) *jrt.List[jrt.Double] {
	out := jrt.NewArrayList[jrt.Double]()
	for _, x := range v {
		out.Add(jrt.Double_valueOf(x))
	}
	return out
}

func plain(l *jrt.List[jrt.Double]) (out []float64) {
	for x := range l.All() {
		out = append(out, x.Unbox())
	}
	return out
}

// bb shot-video fit thought the robot runs a cubic through the table, it runs degree 6 (or every point of a long table)
func TestTableCurveTest_shotVideoRunsTheTableAsTheRobotDoes(t *testing.T) {
	promise(t, "TableCurveTest.shotVideoRunsTheTableAsTheRobotDoes", func() {
		rnd := jrt.NewRandom(5)
		d, v := plain(robot.ShooterConstants_FLYWHEEL_DISTANCES), plain(robot.ShooterConstants_FLYWHEEL_VELOCITIES)
		same := func(name string, d, v []float64, degree int) {
			model := robot.NewFlywheelVelocityModel()
			curve, ok := shotvideo.NewCurve(d, v, degree)
			for x := d[0] - 2; x <= d[len(d)-1]+2; x += 0.25 {
				want := model.Velocity(boxes(d), boxes(v), int32(degree), 0.5, x)
				must(ok && math.Abs(curve.At(x, 0.5)-want) <= 1e-6, "%s at %.2f in: bb %.6f, robot %.6f", name, x, curve.At(x, 0.5), want)
			}
		}
		same("the robot's table", d, v, int(robot.ShooterConstants_FLYWHEEL_FIT_DEGREE))
		for range 60 {
			n := 2 + int(34*rnd.NextDouble())
			x, y := make([]float64, n), make([]float64, n)
			at := 30.0
			for i := range x {
				at += 0.5 + 2*rnd.NextDouble()
				x[i], y[i] = at, 1400+300*rnd.NextDouble()
			}
			same("a made table", x, y, int(8*rnd.NextDouble()))
		}
	})
}

// a table changed only where balls were seen is still one the robot can work with: right change there, none elsewhere, and the shot
// solver finds each distance again from its speed
func TestTableCurveTest_aTableChangedInOnePlaceStillWorks(t *testing.T) {
	promise(t, "TableCurveTest.aTableChangedInOnePlaceStillWorks", func() {
		d, v := plain(robot.ShooterConstants_FLYWHEEL_DISTANCES), plain(robot.ShooterConstants_FLYWHEEL_VELOCITIES)
		degree := robot.ShooterConstants_FLYWHEEL_FIT_DEGREE
		was := robot.NewFlywheelVelocityModel()
		for _, balls := range [][]float64{{36}, {45}, {48, 51, 54}, {66}, {45, 66}, {33, 45, 54, 66}} {
			for _, more := range []float64{-25, -10, 10, 25} {
				nd, nv, err := shotvideo.Shifted(d, v, int(degree), balls, more)
				must(err == nil, "%v", err)
				is := robot.NewFlywheelVelocityModel()
				at := func(x float64) float64 { return is.Velocity(boxes(nd), boxes(nv), degree, 0.5, x) }
				solver := robot.NewShotSolver(is)
				for x := 33.0; x <= 72; x += 0.5 {
					near := math.Inf(1)
					for _, b := range balls {
						near = min(near, math.Abs(b-x))
					}
					change := at(x) - was.Velocity(robot.ShooterConstants_FLYWHEEL_DISTANCES, robot.ShooterConstants_FLYWHEEL_VELOCITIES, degree, 0.5, x)
					must(near > 3 || math.Abs(change-more) <= 2.5, "balls at %v ask for %+.0f, at %.1f in it moved %+.1f", balls, more, x, change)
					must(near < 7 || math.Abs(change) <= 2.5, "balls at %v ask for %+.0f, at %.1f in nobody shot and it moved %+.1f", balls, more, x, change)
					miss := solver.MissInches(x, 0, 0, 0, at(x), robot.ShooterConstants_FLYWHEEL_FIT_EXTRAPOLATE_INCHES)
					must(math.Abs(miss) <= 0.6, "balls at %v, %+.0f: the robot thinks its own table misses by %.2f in at %.1f in", balls, more, miss, x)
				}
			}
		}
	})
}
