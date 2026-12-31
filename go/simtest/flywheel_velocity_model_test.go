package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

type FlywheelVelocityModelTest struct{}

func NewFlywheelVelocityModelTest() *FlywheelVelocityModelTest { return &FlywheelVelocityModelTest{} }

var (
	FlywheelVelocityModelTest_D = jrt.Arrays_asList(jrt.Double_valueOf(51.71503320693509), jrt.Double_valueOf(56.29514009214838), jrt.Double_valueOf(60.899456934836486), jrt.Double_valueOf(68.99167060900542), jrt.Double_valueOf(74.57368259902958), jrt.Double_valueOf(80.60268703640344), jrt.Double_valueOf(91.2495467341891), jrt.Double_valueOf(100.4429764662134))
	FlywheelVelocityModelTest_V = jrt.Arrays_asList(jrt.Double_valueOf(1300.0), jrt.Double_valueOf(1330.0), jrt.Double_valueOf(1380.0), jrt.Double_valueOf(1440.0), jrt.Double_valueOf(1455.0), jrt.Double_valueOf(1485.0), jrt.Double_valueOf(1590.0), jrt.Double_valueOf(1665.0))
)

// numpy.polyfit reference values
func (f *FlywheelVelocityModelTest) FitsTheTunedPointsLikeNumpy() {
	d, v := FlywheelVelocityModelTest_D, FlywheelVelocityModelTest_V
	line := robot.NewFlywheelVelocityModel()
	line.Fit(d, v, 1)
	for _, x := range []float64{55, 75, 95} {
		jrt.Assert_assertEquals_double_double_double(7.256031*x+925.236135, line.Evaluate(x), 1e-3)
	}
	jrt.Assert_assertEquals_double_double_double(12.6, line.Rms(), 0.1)
	quad := robot.NewFlywheelVelocityModel()
	quad.Fit(d, v, 2)
	for _, x := range []float64{55, 75, 95} {
		jrt.Assert_assertEquals_double_double_double(0.020858*x*x+4.099799*x+1039.175660, quad.Evaluate(x), 0.05)
	}
}

func (f *FlywheelVelocityModelTest) HoldsPastTheExtrapolationMargin() {
	d, v := FlywheelVelocityModelTest_D, FlywheelVelocityModelTest_V
	m := robot.NewFlywheelVelocityModel()
	top := m.Velocity(d, v, 1, 12, d.Get(d.Size()-1).Unbox()+12)
	jrt.Assert_assertEquals_double_double_double(top, m.Velocity(d, v, 1, 12, 300), 1e-9)
	bottom := m.Velocity(d, v, 1, 12, d.Get(0).Unbox()-12)
	jrt.Assert_assertEquals_double_double_double(bottom, m.Velocity(d, v, 1, 12, 0), 1e-9)
	jrt.Assert_assertTrue_boolean(bottom < v.Get(0).Unbox() && top > v.Get(v.Size()-1).Unbox())
}

func (f *FlywheelVelocityModelTest) RefitsOnlyWhenThePointsChange() {
	d, v := jrt.NewArrayList_Collection[jrt.Double](jrt.Arrays_asList(jrt.Double_valueOf(50.0), jrt.Double_valueOf(100.0))), jrt.NewArrayList_Collection[jrt.Double](jrt.Arrays_asList(jrt.Double_valueOf(1300.0), jrt.Double_valueOf(1700.0)))
	m := robot.NewFlywheelVelocityModel()
	jrt.Assert_assertEquals_double_double_double(1500, m.Velocity(d, v, 1, 12, 75), 1e-9)
	for k := range int32(100) {
		m.Velocity(d, v, 1, 12, 60+float64(k)*0.1)
	}
	jrt.Assert_assertEquals_long_long(1, int64(m.Fits))
	v.Set(1, jrt.Double_valueOf(1800.0))
	jrt.Assert_assertEquals_double_double_double(1550, m.Velocity(d, v, 1, 12, 75), 1e-9)
	jrt.Assert_assertEquals_long_long(2, int64(m.Fits))
}

var (
	// a sudoxE-shaped table (the 68 deg variant): dips at ~43 in; roots and dip from numpy.polyfit(D, V, 3)
	FlywheelVelocityModelTest_UD = jrt.Arrays_asList(jrt.Double_valueOf(33.0), jrt.Double_valueOf(36.0), jrt.Double_valueOf(39.0), jrt.Double_valueOf(42.0), jrt.Double_valueOf(45.0), jrt.Double_valueOf(48.0), jrt.Double_valueOf(51.0), jrt.Double_valueOf(54.0), jrt.Double_valueOf(57.0), jrt.Double_valueOf(60.0), jrt.Double_valueOf(63.0), jrt.Double_valueOf(66.0), jrt.Double_valueOf(69.0), jrt.Double_valueOf(72.0))
	FlywheelVelocityModelTest_UV = jrt.Arrays_asList(jrt.Double_valueOf(1507.0), jrt.Double_valueOf(1475.0), jrt.Double_valueOf(1461.0), jrt.Double_valueOf(1458.0), jrt.Double_valueOf(1461.0), jrt.Double_valueOf(1470.0), jrt.Double_valueOf(1481.0), jrt.Double_valueOf(1495.0), jrt.Double_valueOf(1511.0), jrt.Double_valueOf(1527.0), jrt.Double_valueOf(1545.0), jrt.Double_valueOf(1563.0), jrt.Double_valueOf(1582.0), jrt.Double_valueOf(1601.0))
)

func (f *FlywheelVelocityModelTest) ASpeedOnBothSidesOfTheDipPicksTheShotsSide() {
	m := robot.NewFlywheelVelocityModel()
	m.Velocity(FlywheelVelocityModelTest_UD, FlywheelVelocityModelTest_UV, 3, 2.5, 50)
	jrt.Assert_assertEquals_double_double_double(36.767, m.DistanceFor_double_double_double(1475, 2.5, 36), 0.01)
	jrt.Assert_assertEquals_double_double_double(50.285, m.DistanceFor_double_double_double(1475, 2.5, 50), 0.01)
	jrt.Assert_assertEquals_double_double_double(34.399, m.DistanceFor_double_double_double(1490, 2.5, 31), 0.01)
	jrt.Assert_assertEquals_double_double_double(53.512, m.DistanceFor_double_double_double(1490, 2.5, 70), 0.01)
	// a ball a little under the dip lands about at the dip, far under it can't reach the aim height anywhere
	jrt.Assert_assertEquals_double_double_double(43.1, m.DistanceFor_double_double_double(1459.36-15, 2.5, 44), 0.6)
	jrt.Assert_assertTrue_boolean(jrt.Double_isNaN(m.DistanceFor_double_double_double(1459.36-60, 2.5, 44)))
	jrt.Assert_assertTrue_boolean(jrt.Double_isNaN(m.DistanceFor_double_double_double(1700, 2.5, 50)))
}

func (f *FlywheelVelocityModelTest) ARisingTableLooksUpTheSameWithOrWithoutTheHint() {
	m := robot.NewFlywheelVelocityModel()
	m.Velocity(FlywheelVelocityModelTest_D, FlywheelVelocityModelTest_V, 1, 12, 70)
	for v := 1200.0; v <= 1800; v += 7 {
		for _, near := range []float64{40, 70, 110} {
			plain, hinted := m.DistanceFor_double_double(v, 12), m.DistanceFor_double_double_double(v, 12, near)
			if plain != plain {
				jrt.Assert_assertTrue_String_boolean(jrt.Str_double(v)+" "+jrt.Str_double(near), hinted != hinted)
			} else {
				jrt.Assert_assertEquals_String_double_double_double(jrt.Str_double(v)+" "+jrt.Str_double(near), plain, hinted, 1e-9)
			}
		}
	}
}

func (f *FlywheelVelocityModelTest) DegradesSafely() {
	m := robot.NewFlywheelVelocityModel()
	jrt.Assert_assertEquals_double_double_double(1400, m.Velocity(jrt.Arrays_asList(jrt.Double_valueOf(70.0)), jrt.Arrays_asList(jrt.Double_valueOf(1400.0)), 2, 12, 90), 1e-9)
	jrt.Assert_assertEquals_long_long(0, int64(m.Degree()))
	jrt.Assert_assertTrue_boolean(jrt.Double_isNaN(m.Velocity(jrt.NewArrayList[jrt.Double](), jrt.NewArrayList[jrt.Double](), 1, 12, 70)))
	jrt.Assert_assertEquals_double_double_double(1500, m.Velocity(jrt.Arrays_asList(jrt.Double_valueOf(50.0), jrt.Double_valueOf(jrt.Double_NaN), jrt.Double_valueOf(100.0)), jrt.Arrays_asList(jrt.Double_valueOf(1300.0), jrt.Double_valueOf(1450.0), jrt.Double_valueOf(1700.0)), 1, 12, 75), 1e-9)
}

func runFlywheelVelocityModelTest(t *testing.T, name string, test func(*FlywheelVelocityModelTest)) {
	t.Helper()
	jrt.RunTest(t, "FlywheelVelocityModelTest."+name, func(r *jrt.TestRun) {
		c := NewFlywheelVelocityModelTest()
		r.Test(func() { test(c) })
	})
}

func TestFlywheelVelocityModelTest_degradesSafely(t *testing.T) {
	runFlywheelVelocityModelTest(t, "degradesSafely", (*FlywheelVelocityModelTest).DegradesSafely)
}

func TestFlywheelVelocityModelTest_refitsOnlyWhenThePointsChange(t *testing.T) {
	runFlywheelVelocityModelTest(t, "refitsOnlyWhenThePointsChange", (*FlywheelVelocityModelTest).RefitsOnlyWhenThePointsChange)
}

func TestFlywheelVelocityModelTest_aSpeedOnBothSidesOfTheDipPicksTheShotsSide(t *testing.T) {
	runFlywheelVelocityModelTest(t, "aSpeedOnBothSidesOfTheDipPicksTheShotsSide", (*FlywheelVelocityModelTest).ASpeedOnBothSidesOfTheDipPicksTheShotsSide)
}

func TestFlywheelVelocityModelTest_aRisingTableLooksUpTheSameWithOrWithoutTheHint(t *testing.T) {
	runFlywheelVelocityModelTest(t, "aRisingTableLooksUpTheSameWithOrWithoutTheHint", (*FlywheelVelocityModelTest).ARisingTableLooksUpTheSameWithOrWithoutTheHint)
}

func TestFlywheelVelocityModelTest_fitsTheTunedPointsLikeNumpy(t *testing.T) {
	runFlywheelVelocityModelTest(t, "fitsTheTunedPointsLikeNumpy", (*FlywheelVelocityModelTest).FitsTheTunedPointsLikeNumpy)
}

func TestFlywheelVelocityModelTest_holdsPastTheExtrapolationMargin(t *testing.T) {
	runFlywheelVelocityModelTest(t, "holdsPastTheExtrapolationMargin", (*FlywheelVelocityModelTest).HoldsPastTheExtrapolationMargin)
}
