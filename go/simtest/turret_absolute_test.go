package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// the encoder's analog output, 4 shaft turns per turret turn: home exact from it, whatever the turret's angle at INIT (by eye moved
// 5-10 deg run to run, 2028-06-10/11). Calibrated once by tracking it against the counts while CALIBRATE jogs the turret
type TurretAbsoluteTest struct{}

func NewTurretAbsoluteTest() *TurretAbsoluteTest { return &TurretAbsoluteTest{} }

const (
	TurretAbsoluteTest_MAX float64 = 3.3
	TurretAbsoluteTest_TPD float64 = 44.4444
	TurretAbsoluteTest_CPR float64 = 4000
)

// what the analog reads with the turret at code-frame degrees deg: shaft = analogDir * aim * 4 * deg + frontShaft
func TurretAbsoluteTest_volts(deg, analogDir, aim, frontShaft float64, noise *jrt.Random) float64 {
	shaft := analogDir*aim*4*deg + frontShaft
	w := shaft - 360*math.Floor(shaft/360)
	return w/360*TurretAbsoluteTest_MAX + 0.004*noise.NextGaussian()
}

func (tat *TurretAbsoluteTest) CalibratedThenEveryInitIsExact() {
	noise := jrt.NewRandom(3)
	for _, aim := range []float64{-1, 1} {
		for _, analogDir := range []float64{-1, 1} {
			for _, frontShaft := range []float64{10, 200, 355} {
				t := robot.NewTurretAbsolute_Tracker()
				// CALIBRATE: from INIT (8 deg off by eye) jog to LEFT (+90), RIGHT (-90 via front) and FRONT; ticks = aim * deg * tpd from INIT
				init_, ticks0 := 8.0, 0.0
				path := make([]float64, 400)
				for k := range path {
					if k < 100 {
						path[k] = 8 + float64((90-8)*int32(k))/100.0
					} else if k < 300 {
						path[k] = 90 - float64(180*int32(k-100))/200.0
					} else {
						path[k] = -90 + float64(90*int32(k-300))/100.0
					}
				}
				for _, deg := range path {
					t.Update(TurretAbsoluteTest_volts(deg, analogDir, aim, frontShaft, noise), TurretAbsoluteTest_MAX, aim*(deg-init_)*TurretAbsoluteTest_TPD+ticks0)
				}
				frontTicks := aim * (0 - init_) * TurretAbsoluteTest_TPD
				jrt.Assert_assertEquals_String_double_double_double("shaft deg per tick is the encoder's own", analogDir*360/TurretAbsoluteTest_CPR/TurretAbsoluteTest_TPD*44.4444*(TurretAbsoluteTest_CPR/4000), math.Abs(t.Slope())*jrt.Math_signum(analogDir), 0.005)
				frontVolts, sign := t.FrontVolts(frontTicks, TurretAbsoluteTest_MAX), jrt.Math_signum(t.Slope())*aim
				for _, at := range []float64{-40, -12.5, -3, 0, 2.2, 7, 31, 44} {
					sum := 0.0
					for range 25 {
						sum += TurretAbsoluteTest_volts(at, analogDir, aim, frontShaft, noise)
					}
					got := robot.TurretAbsolute_turretDegrees(sum/25, TurretAbsoluteTest_MAX, frontVolts, sign)
					jrt.Assert_assertTrue_String_boolean(jrt.String_format_String_Array("aim %+.0f analog %+.0f front %.0f: INIT at %.1f read %.2f", aim, analogDir, frontShaft, at, got), math.Abs(got-at) < 0.3)
				}
			}
		}
	}
}

func runTurretAbsoluteTest(t *testing.T, name string, test func(*TurretAbsoluteTest)) {
	t.Helper()
	jrt.RunTest(t, "TurretAbsoluteTest."+name, func(r *jrt.TestRun) {
		c := NewTurretAbsoluteTest()
		r.Test(func() { test(c) })
	})
}

func TestTurretAbsoluteTest_calibratedThenEveryInitIsExact(t *testing.T) {
	runTurretAbsoluteTest(t, "calibratedThenEveryInitIsExact", (*TurretAbsoluteTest).CalibratedThenEveryInitIsExact)
}
