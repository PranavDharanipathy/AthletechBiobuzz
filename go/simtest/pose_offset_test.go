package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

type PoseOffsetTest struct{}

func NewPoseOffsetTest() *PoseOffsetTest { return &PoseOffsetTest{} }

// 06-12 12:44 TeleOp: raw Pinpoint at (-118.3, 22.7, 176.2 deg), relocalized to the blue GARDEN (134.9, 134.5, 90)
func (p *PoseOffsetTest) RelocalizationLandsExactlyAndMotionCarriesOn() {
	o := robot.NewPoseOffset()
	rx, ry, rh := -118.3, 22.7, jrt.Math_toRadians(176.2)
	o.Set(rx, ry, rh, 134.9, 134.5, jrt.Math_toRadians(90))
	jrt.Assert_assertEquals_double_double_double(134.9, o.X(rx, ry), 1e-9)
	jrt.Assert_assertEquals_double_double_double(134.5, o.Y(rx, ry), 1e-9)
	jrt.Assert_assertEquals_double_double_double(90, jrt.Math_toDegrees(o.Heading(rh)), 1e-9)
	// the robot drives 10 in straight forward in its own frame: raw moves along raw heading 176.2, field along 90
	nx, ny := rx+10*jrt.Math_cos(rh), ry+10*jrt.Math_sin(rh)
	jrt.Assert_assertEquals_double_double_double(134.9, o.X(nx, ny), 1e-9)
	jrt.Assert_assertEquals_double_double_double(144.5, o.Y(nx, ny), 1e-9)
	// velocity forward at 20 in/s in raw becomes +y in the field
	vx, vy := 20*jrt.Math_cos(rh), 20*jrt.Math_sin(rh)
	jrt.Assert_assertEquals_double_double_double(0, o.Vx(vx, vy), 1e-9)
	jrt.Assert_assertEquals_double_double_double(20, o.Vy(vx, vy), 1e-9)
}

func (p *PoseOffsetTest) SecondRelocalizationReplacesTheFirst() {
	o := robot.NewPoseOffset()
	o.Set(5, 5, 0, 100, 100, 1)
	rx, ry, rh := 37.0, -12.0, 2.5
	o.Set(rx, ry, rh, 20, 30, -0.4)
	jrt.Assert_assertEquals_double_double_double(20, o.X(rx, ry), 1e-9)
	jrt.Assert_assertEquals_double_double_double(30, o.Y(rx, ry), 1e-9)
	jrt.Assert_assertEquals_double_double_double(-0.4, o.Heading(rh), 1e-9)
	o.Clear()
	jrt.Assert_assertEquals_double_double_double(rx, o.X(rx, ry), 1e-12)
	jrt.Assert_assertEquals_double_double_double(ry, o.Y(rx, ry), 1e-12)
}

func runPoseOffsetTest(t *testing.T, name string, test func(*PoseOffsetTest)) {
	t.Helper()
	jrt.RunTest(t, "PoseOffsetTest."+name, func(r *jrt.TestRun) {
		c := NewPoseOffsetTest()
		r.Test(func() { test(c) })
	})
}

func TestPoseOffsetTest_relocalizationLandsExactlyAndMotionCarriesOn(t *testing.T) {
	runPoseOffsetTest(t, "relocalizationLandsExactlyAndMotionCarriesOn", (*PoseOffsetTest).RelocalizationLandsExactlyAndMotionCarriesOn)
}

func TestPoseOffsetTest_secondRelocalizationReplacesTheFirst(t *testing.T) {
	runPoseOffsetTest(t, "secondRelocalizationReplacesTheFirst", (*PoseOffsetTest).SecondRelocalizationReplacesTheFirst)
}
