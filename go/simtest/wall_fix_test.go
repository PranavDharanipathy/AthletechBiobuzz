package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// field 144 in the code's frame, walls 1.42 in, the CAD robot: 8.11 front, 7.62 back, 7.65 sides
type WallFixTest struct{}

func NewWallFixTest() *WallFixTest { return &WallFixTest{} }

var WallFixTest_TILT = jrt.Math_toRadians(15)

const WallFixTest_UP float64 = jrt.Math_PI / 2

func WallFixTest_walls() *robot.WallFix {
	return robot.NewWallFix(144, 1.42, 8.11, 7.62, 7.65)
}

func (wft *WallFixTest) InsideTheFieldNothingMoves() {
	for h := -4.0; h < 4; h += 0.1 {
		jrt.Assert_assertEquals_double_double_double(0, WallFixTest_walls().ShiftX(72, h), 0)
		jrt.Assert_assertEquals_double_double_double(0, WallFixTest_walls().ShiftY(72, h), 0)
	}
}

// LM3: the pose went 4-5 in through the walls
func (wft *WallFixTest) APoseThroughAWallComesBackIn() {
	jrt.Assert_assertEquals_double_double_double(4, WallFixTest_walls().ShiftX(5.039999999999999, 0), 1e-9)
	jrt.Assert_assertEquals_double_double_double(-5, WallFixTest_walls().ShiftX(134.47000000000003+5, 0), 1e-9)
	jrt.Assert_assertEquals_double_double_double(-5, WallFixTest_walls().ShiftY(134.47000000000003+5, WallFixTest_UP), 1e-9)
}

func (wft *WallFixTest) FlatOnAWallFixesHeadingAndThatAxisOnly() {
	w := WallFixTest_walls()
	jrt.Assert_assertTrue_boolean(w.Snap(60, 131, WallFixTest_UP+jrt.Math_toRadians(4), WallFixTest_TILT, 9))
	jrt.Assert_assertEquals_double_double_double(60, w.X, 1e-9)
	jrt.Assert_assertEquals_double_double_double(134.47000000000003, w.Y, 1e-9)
	jrt.Assert_assertEquals_double_double_double(WallFixTest_UP, w.Heading, 1e-9)
	// backed into the left wall
	jrt.Assert_assertTrue_boolean(w.Snap(12, 60, jrt.Math_toRadians(-3), WallFixTest_TILT, 9))
	jrt.Assert_assertEquals_double_double_double(1.42+7.62, w.X, 1e-9)
	jrt.Assert_assertEquals_double_double_double(60, w.Y, 1e-9)
	jrt.Assert_assertEquals_double_double_double(0, w.Heading, 1e-9)
}

// whole turns are kept: the pose's heading must not jump by 360
func (wft *WallFixTest) HeadingKeepsItsTurns() {
	w := WallFixTest_walls()
	jrt.Assert_assertTrue_boolean(w.Snap(60, 131, WallFixTest_UP+4*jrt.Math_PI+0.05, WallFixTest_TILT, 9))
	jrt.Assert_assertEquals_double_double_double(WallFixTest_UP+4*jrt.Math_PI, w.Heading, 1e-9)
}

func (wft *WallFixTest) RefusesWhatItCantTell() {
	w := WallFixTest_walls()
	jrt.Assert_assertFalse_String_boolean("mid field", w.Snap(72, 72, 0, WallFixTest_TILT, 9))
	jrt.Assert_assertFalse_String_boolean("tilted", w.Snap(60, 131, WallFixTest_UP+jrt.Math_toRadians(25), WallFixTest_TILT, 9))
	jrt.Assert_assertFalse_String_boolean("corner: either wall", w.Snap(10, 133, WallFixTest_UP, WallFixTest_TILT, 9))
}

func runWallFixTest(t *testing.T, name string, test func(*WallFixTest)) {
	t.Helper()
	jrt.RunTest(t, "WallFixTest."+name, func(r *jrt.TestRun) {
		c := NewWallFixTest()
		r.Test(func() { test(c) })
	})
}

func TestWallFixTest_headingKeepsItsTurns(t *testing.T) {
	runWallFixTest(t, "headingKeepsItsTurns", (*WallFixTest).HeadingKeepsItsTurns)
}

func TestWallFixTest_aPoseThroughAWallComesBackIn(t *testing.T) {
	runWallFixTest(t, "aPoseThroughAWallComesBackIn", (*WallFixTest).APoseThroughAWallComesBackIn)
}

func TestWallFixTest_insideTheFieldNothingMoves(t *testing.T) {
	runWallFixTest(t, "insideTheFieldNothingMoves", (*WallFixTest).InsideTheFieldNothingMoves)
}

func TestWallFixTest_refusesWhatItCantTell(t *testing.T) {
	runWallFixTest(t, "refusesWhatItCantTell", (*WallFixTest).RefusesWhatItCantTell)
}

func TestWallFixTest_flatOnAWallFixesHeadingAndThatAxisOnly(t *testing.T) {
	runWallFixTest(t, "flatOnAWallFixesHeadingAndThatAxisOnly", (*WallFixTest).FlatOnAWallFixesHeadingAndThatAxisOnly)
}
