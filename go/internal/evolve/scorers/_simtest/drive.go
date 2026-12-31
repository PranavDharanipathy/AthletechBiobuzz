//go:build wire

package simtest

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"sync"

	"biobuzz/gen/robot"
	"biobuzz/internal/evolve/scorers"
	"biobuzz/jrt"
	"biobuzz/sim"
	"biobuzz/sim/simcode"
)

type drivePlant struct {
	drive   *sim.MecanumDrive_Params
	battery *sim.Battery
	//N, the same share of the grip as in DriveCodeTest
	shove float64
}

// DriveCodeTest.open without its autotune, and nothing left on the disk
var driveAsMeasured = sync.OnceValue(func() drivePlant {
	dir, err := os.MkdirTemp("", "evolve-drive")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	db := sim.ProfileDb_open(jrt.Paths_get(dir).Resolve_String("p.db"))
	defer db.Close()
	sim.MeasuredPlant_writeTo(db, false)
	db.FillExamples()
	rp := sim.NewRobotParams(db)
	p := rp.Drive()
	return drivePlant{p, rp.Battery(12.8), DriveCodeTest_SHOVE_OF_GRIP * DriveCodeTest_sideGrip(p.FrictionCoeff(), p.MassKg(), p.StrafeEfficiency())}
})

func driveWith(p *sim.MecanumDrive_Params, mass, grip float64) *sim.MecanumDrive_Params {
	return sim.NewMecanumDrive_Params(p.MassKg()*mass, p.MoiKgm2()*mass, p.WheelRadiusM(), p.TrackWidthM(), p.WheelbaseM(), p.GearRatio(), p.Motor(), p.FrictionCoeff()*grip, p.StrafeEfficiency(), p.RollingResistanceCoeff(), p.CurrentLimitA(), p.MaxPower(), p.Brake())
}

// Drivetrain.applyConstants, whose file the translator leaves out
func driveController() *robot.DriveController {
	c := robot.NewDriveController()
	get := func(n string) float64 { return javaConstants.Get("DrivetrainConstants." + n) }
	limit := func(x float64) float64 {
		if x > 0 {
			return x
		}
		return math.Inf(1)
	}
	for a := range 3 {
		part := func(n string) float64 { return get(fmt.Sprintf("%s[%d]", n, a)) }
		c.KS[a], c.KV[a], c.KA[a] = part("DRIVE_KS"), part("DRIVE_KV"), part("DRIVE_KA")
		c.MaxAccel[a], c.MaxDecel[a] = limit(part("DRIVE_MAX_ACCEL")), limit(part("DRIVE_MAX_DECEL"))
		c.Bandwidth[a], c.MaxIntegral[a] = part("DRIVE_BANDWIDTH"), get("DRIVE_MAX_INTEGRAL_POWER")
	}
	c.Damping, c.IntegralRatio, c.AccelFraction = get("DRIVE_DAMPING"), get("DRIVE_INTEGRAL_RATIO"), get("DRIVE_ACCEL_FRACTION")
	c.Leash[0], c.Leash[1], c.Leash[2] = get("DRIVE_LEASH_INCHES"), get("DRIVE_LEASH_INCHES"), jrt.Math_toRadians(get("DRIVE_LEASH_DEGREES"))
	return c
}

func driveHold(world string, seed int64) (scorers.Result, error) {
	plant := driveAsMeasured()
	p, volts, loop, noise := plant.drive, 12.8, DriveCodeTest_LOOP, simcode.NewDriveCodeScenario_Noise()
	switch world {
	case "low battery":
		volts = 11
	case "slippery":
		p = driveWith(p, 1, 0.7)
	case "heavier robot":
		p = driveWith(p, 1.25, 1)
	case "noisy slow loops":
		noise, loop = noise.Scaled(4, 0.15), 0.04
	}
	r := jrt.NewRandom(seed)
	between := func(lo, hi float64) float64 { return lo + (hi-lo)*r.NextDouble() }
	play := func(sticks, shove func(t float64, o []float64), seconds float64) *simcode.DriveCodeScenario_Trace {
		b := sim.NewBattery(volts, plant.battery.Resistance(), plant.battery.VocDropPerAh)
		return simcode.DriveCodeScenario_run(p, b, driveController(), sticks, shove, seconds, loop, noise, r.NextLong())
	}
	none := func(_ float64, o []float64) { o[0], o[1], o[2] = 0, 0, 0 }

	//shoved from anywhere, and twisted, for a second
	way, push, twist := between(0, 2*math.Pi), plant.shove*between(0.6, 1.1), between(-6, 6)
	tr := play(none, func(t float64, o []float64) {
		o[0], o[1], o[2] = 0, 0, 0
		if t > 1 && t < 2 {
			o[0], o[1], o[2] = push*jrt.Math_cos(way), push*jrt.Math_sin(way), twist
		}
	}, 4)
	moved := simcode.DriveCodeScenario_maxDisplacement(tr, 1, 4)
	turned := jrt.Math_toDegrees(DriveCodeTest_maxTurn(tr))
	end := tr.At(4)
	left := math.Hypot(end[1], end[2])
	shake := simcode.DriveCodeScenario_maxDisplacement(tr, 0.4, 1)

	//slow, pushed from behind
	slow := between(0.2, 0.4)
	tr = play(func(_ float64, o []float64) { o[0], o[1], o[2] = slow, 0, 0 }, func(t float64, o []float64) {
		o[0], o[1], o[2] = 0, 0, 0
		if t > 2 && t < 3.5 {
			o[0] = push
		}
	}, 3.5)
	faster := math.Abs(simcode.DriveCodeScenario_meanForward(tr, 2.2, 3.5) - simcode.DriveCodeScenario_meanForward(tr, 1.2, 2))

	//full stick let go
	stop := between(1, 1.6)
	tr = play(func(t float64, o []float64) {
		o[0], o[1], o[2] = 0, 0, 0
		if t < stop {
			o[0] = 1
		}
	}, none, 3.5)
	far := DriveCodeTest_farthest(tr)
	length, back := far-tr.At(stop)[1], far-tr.At(3.5)[1]

	//held back hard, then free. DriveCodeTest's 400 N doesn't pin it, it throws it backward, so nothing can lunge there
	tr = play(func(_ float64, o []float64) { o[0], o[1], o[2] = 0.4, 0, 0 }, func(t float64, o []float64) {
		o[0], o[1], o[2] = 0, 0, 0
		if t > 1 && t < 2.5 {
			o[0] = -1.3 * plant.shove
		}
	}, 4)
	peak := 0.0
	for row := range tr.Rows.All() {
		if row[0] > 2.5 {
			peak = math.Max(peak, row[7])
		}
	}
	lunge := peak / simcode.DriveCodeScenario_meanForward(tr, 0.6, 1)

	cost := moved + 2*left + 0.2*turned + 0.2*faster + 0.1*length + 2*back + 5*math.Max(0, lunge-1) + 5*shake
	return scorers.Result{Cost: cost, Metrics: map[string]float64{
		"shoved": moved, "left over": left, "twisted": turned, "pushed faster": faster, "stops in": length, "rolls back": back, "after a pin": lunge, "at rest": shake,
	}}, nil
}

func init() {
	scorers.Register(scorers.Scorer{
		Info: scorers.Info{Name: "drive-hold", Help: "the drive's pose hold with DrivetrainConstants: shoves and twists, a push from behind, a stop, a release after a pin",
			Worlds: []string{"nominal", "low battery", "slippery", "heavier robot", "noisy slow loops"},
			Metrics: []scorers.Metric{
				{Name: "shoved", Unit: "in", Better: -1},
				{Name: "left over", Unit: "in", Better: -1},
				{Name: "twisted", Unit: "deg", Better: -1},
				{Name: "pushed faster", Unit: "in/s", Better: -1},
				{Name: "stops in", Unit: "in", Better: -1, Guard: true, Slack: 1},
				{Name: "rolls back", Unit: "in", Better: -1, Guard: true, Slack: 0.2},
				{Name: "after a pin", Unit: "x cruise", Better: -1, Guard: true, Slack: 0.1},
				{Name: "at rest", Unit: "in", Better: -1, Guard: true, Slack: 0.05},
			},
			Knobs: driveKnobs(), Sim: []string{"DriveCodeTest", "DriveCodeScenario", "MecanumDrive"}},
		Run: driveHold,
	})
}

func driveKnobs() []string {
	var out []string
	for n := range javaConstants {
		if strings.HasPrefix(n, "DrivetrainConstants.DRIVE_") {
			out = append(out, n)
		}
	}
	for n := range robot.Vars {
		if strings.HasPrefix(n, "TunedConstants.DRIVE_") && n != "TunedConstants.DRIVE_AUTOTUNE" {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}
