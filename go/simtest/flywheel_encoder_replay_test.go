package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// 2028-06-10 23:45 WIPTest: the flywheel read 1500 then exactly 0 from 130.53 s (current unchanged: the wheel kept spinning) and the
// controller pushed full power blind for 50 s. FlywheelEncoderCheck on every logged run's raw reading, power and target
type FlywheelEncoderReplayTest struct{}

func NewFlywheelEncoderReplayTest() *FlywheelEncoderReplayTest { return &FlywheelEncoderReplayTest{} }

func FlywheelEncoderReplayTest_check() *robot.FlywheelEncoderCheck {
	return robot.NewFlywheelEncoderCheck(robot.FlywheelConstants_FLYWHEEL_DEAD_DROP, robot.FlywheelConstants_FLYWHEEL_DEAD_STILL, robot.FlywheelConstants_FLYWHEEL_DEAD_POWER, robot.FlywheelConstants_FLYWHEEL_DEAD_SECONDS, robot.FlywheelConstants_FLYWHEEL_DEAD_BACK, robot.FlywheelConstants_FLYWHEEL_DEAD_BACK_SECONDS)
}

// time of the first death in a run, NaN if none, or null if the run has no flywheel channels
func FlywheelEncoderReplayTest_firstDeath(dir *jrt.File) jrt.Double {
	channels := jrt.NewFile_File_String(dir, "channels.tsv")
	if !channels.IsFile() {
		return jrt.Double{}
	}
	names := jrt.NewArrayList[string]()
	for line := range jrt.Files_readAllLines(channels.ToPath(), jrt.StandardCharsets_UTF_8).All() {
		p := jrt.String_split_String(line, "\t")
		if !jrt.String_equals_String(p[0], "index") && len(p) > 2 {
			names.Add(jrt.Str(p[1]) + "." + jrt.Str(p[2]))
		}
	}
	n := names.Size()
	t := jrt.List_indexOf(names, "time.t")
	raw := jrt.List_indexOf(names, "flywheel.raw_velocity")
	power, target := jrt.List_indexOf(names, "flywheel.power"), jrt.List_indexOf(names, "flywheel.target")
	if t < 0 || raw < 0 || power < 0 || target < 0 {
		return jrt.Double{}
	}
	log := replayColumns(dir, n, t, raw, power, target)
	c := FlywheelEncoderReplayTest_check()
	lastPower := 0.0
	end := log[0][len(log[0])-1]
	// the hub zeroes the count when the OpMode stops: a run's last frames read 0 with the wheel still spinning
	for r, now := range log[0] {
		if now > end-0.2 {
			break
		}
		reading, tg := log[1][r], log[3][r]
		if reading == reading && c.Update(now, reading, lastPower, either(tg == tg, tg, 0)) {
			return jrt.Double_valueOf(now) // exact ok: NaN test
		}
		pw := log[2][r]
		lastPower = either(pw == pw, pw, 0) // exact ok: NaN test
	}
	return jrt.Double_valueOf(jrt.Double_NaN)
}

func (f *FlywheelEncoderReplayTest) The2345DeathIsCaughtAndNoOtherRunTrips() {
	runs := jrt.NewFile_String("../logs/RobotLog").ListFiles_FileFilter(func(x *jrt.File) bool { return x.IsDirectory() })
	jrt.Arrays_sort_ObjectArray(runs)
	var checked int32
	trips := jrt.NewArrayList[string]()
	caught := jrt.Double_NaN
	for i, at := range atOnce(len(runs), func(i int32) jrt.Double { return FlywheelEncoderReplayTest_firstDeath(runs[i]) }) {
		run := runs[i]
		if !at.Ok {
			continue
		}
		checked++
		if jrt.String_equals_String(run.GetName(), "20280610-234544-WIPTest") {
			caught = at.Unbox()
		} else if !jrt.Box_isNaN(at) {
			trips.Add(jrt.Str(run.GetName()) + " at " + jrt.Str_Object(at))
		}
	}
	jrt.System_out.Println_String("FLYWHEEL encoder replay: " + jrt.Str_int(checked) + " runs, 23:45 caught at " + jrt.Str_double(caught) + " s, other trips " + jrt.Str_Object(trips))
	jrt.Assert_assertTrue_String_boolean("23:45 must be caught within 0.15 s of 130.53 s: "+jrt.Str_double(caught), caught >= 130.5 && caught <= 130.7)
	// real ones only: a one-reading dropout (05-12 22:01 spin-up: 1060 -> 0 -> 1620) and two hub resets on a flat battery (06-11 01:07 /
	// 01:12: a 0.3-0.6 s stall, then every count 0); 06-29 16:01, new shooter's first run: `shooter` counted nothing all 19 s at 0.56 power
	jrt.Assert_assertEquals_String_Object_Object("only the real reading deaths", "[20280512-220135-RedTeleOp at 0.9779587230000001, 20280611-010729-WIPTest at 109.31226152500001, 20280611-011255-WIPTest at 137.885688063, 20280611-213906-EasyBlueTeleOp at 566.3224443610001, 20280612-004738-BlueTeleOp at 234.33889112900002, 20280629-160102-WIPTest at 0.784718162]", jrt.ToString(trips))
}

func (f *FlywheelEncoderReplayTest) BallsAndSpinUpDontTripAndAReturningReadingRecovers() {
	c := FlywheelEncoderReplayTest_check()
	t, v := 0.0, 0.0
	for ; t < 1.5; t += 0.04 {
		v = fmin(1489, v+1500*0.04)
		jrt.Assert_assertTrue_String_boolean("spin-up from rest", !c.Update(t, either(t < 0.08, 0, v), 1.0, 1489))
	}
	for ball := int32(0); ball < 4; ball, t = ball+1, t+0.04 {
		jrt.Assert_assertTrue_String_boolean("ball dips", !c.Update(t, float64(1489-80*(ball+1)), 1.0, 1489))
	}
	t += 0.04
	jrt.Assert_assertTrue_String_boolean("1400 -> 0 in one reading", c.Update(t, 0, 1.0, 1489))
	for end := t + 0.4; t < end; t += 0.04 {
		jrt.Assert_assertTrue_String_boolean("still dead", c.Update(t, 0, 0.6, 1489))
	}
	for end := t + 0.6; t < end; t += 0.04 {
		c.Update(t, 1470, 0.6, 1489)
	}
	jrt.Assert_assertTrue_String_boolean("reading back near target for 0.5 s: closed loop again", !c.IsDead())
}

func runFlywheelEncoderReplayTest(t *testing.T, name string, test func(*FlywheelEncoderReplayTest)) {
	t.Helper()
	jrt.RunTest(t, "FlywheelEncoderReplayTest."+name, func(r *jrt.TestRun) {
		c := NewFlywheelEncoderReplayTest()
		r.Test(func() { test(c) })
	})
}

func TestFlywheelEncoderReplayTest_the2345DeathIsCaughtAndNoOtherRunTrips(t *testing.T) {
	runFlywheelEncoderReplayTest(t, "the2345DeathIsCaughtAndNoOtherRunTrips", (*FlywheelEncoderReplayTest).The2345DeathIsCaughtAndNoOtherRunTrips)
}

func TestFlywheelEncoderReplayTest_ballsAndSpinUpDontTripAndAReturningReadingRecovers(t *testing.T) {
	runFlywheelEncoderReplayTest(t, "ballsAndSpinUpDontTripAndAReturningReadingRecovers", (*FlywheelEncoderReplayTest).BallsAndSpinUpDontTripAndAReturningReadingRecovers)
}
