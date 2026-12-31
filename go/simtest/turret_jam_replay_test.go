package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// 2028-06-10 22:45 WIPTest: the turret hit a hard stop twice (20.47 s: 275 deg/s to dead still at -5.3 deg under -2.2 V; 27.6 s:
// -9.5 deg under -5.7 V for 3+ s) and the dead-encoder cutoff never fired (the encoder flickered +-1 tick). Before 20.4 s it moved
// freely (0 -> -49 -> +100 deg). TurretSafety on the logged position and commanded volts
type TurretJamReplayTest struct{}

func NewTurretJamReplayTest() *TurretJamReplayTest { return &TurretJamReplayTest{} }

func (tjrt *TurretJamReplayTest) RealJamIsCutAndNormalMovingIsNot() {
	dir := jrt.NewFile_String("../logs/RobotLog/20280610-224527-WIPTest")
	names := jrt.NewArrayList[string]()
	for line := range jrt.Files_readAllLines(jrt.NewFile_File_String(dir, "channels.tsv").ToPath(), jrt.StandardCharsets_UTF_8).All() {
		p := jrt.String_split_String(line, "\t")
		if !jrt.String_equals_String(p[0], "index") {
			names.Add(jrt.Str(p[1]) + "." + jrt.Str(p[2]))
		}
	}
	n := names.Size()
	t, pos, volts := jrt.List_indexOf(names, "time.t"), jrt.List_indexOf(names, "turret.position"), jrt.List_indexOf(names, "turret.volts")
	data := jrt.ByteBuffer_wrap(sim.Csv_readBytes(jrt.NewFile_File_String(dir, "frames.bin").ToPath())).Order(jrt.ByteOrder_LITTLE_ENDIAN)
	rows := data.Capacity() / (8 * n)
	s := robot.NewTurretSafety()
	tpd, start, cutAt := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE, jrt.Double_NaN, jrt.Double_NaN
	for r := range rows {
		base := r * n * 8
		now := data.GetDouble(base + 8*t)
		if start != start {
			start = now
		}
		// the log's turret.position is in degrees, its volts are what was sent (no cutoff fired, so = the controller's)
		s.Apply(now-start+10, data.GetDouble(base+8*volts), float64(jrt.Math_round(data.GetDouble(base+8*pos)*tpd)), 0)
		if s.Frozen && cutAt != cutAt {
			cutAt = now
		}
	}
	jrt.System_out.Println_String("TURRET jam replay: cut at " + jrt.Str_double(cutAt) + " s (first jam from 20.47 s)")
	jrt.Assert_assertTrue_String_boolean("the first jam must be cut within ~0.5 s: "+jrt.Str_double(cutAt), cutAt == cutAt && cutAt <= 21.0)
	jrt.Assert_assertTrue_String_boolean("it must not cut while the turret moved freely before it: "+jrt.Str_double(cutAt), cutAt >= 20.47)
}

// re-arming into a jam that is still there must be cut again just as fast: the driver's Y can't turn into blind pushing
func (tjrt *TurretJamReplayTest) RearmIntoAStillJammedTurretIsCutAgain() {
	s := robot.NewTurretSafety()
	tpd, t := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE, 0.0
	for ; t < 2; t += 0.03 {
		s.Apply(t, 0, 0, 0)
	}
	cut := jrt.Double_NaN
	for ; t < 4 && !s.Frozen; t += 0.03 {
		s.Apply(t, -5, float64(jrt.Math_round(27*tpd+float64(either[int32](jrt.Math_random() < 0.5, 1, 0)))), 0)
	}
	cut = t
	jrt.Assert_assertTrue_String_boolean("the jam is cut", s.Frozen)
	s.Rearm()
	jrt.Assert_assertTrue_String_boolean("re-armed", !s.Frozen)
	again := t
	for ; t < again+2 && !s.Frozen; t += 0.03 {
		s.Apply(t, -5, float64(jrt.Math_round(27*tpd+float64(either[int32](jrt.Math_random() < 0.5, 1, 0)))), 0)
	}
	jrt.System_out.Println_String(jrt.String_format_String_Array("TURRET re-arm: first cut after %.2f s, cut again %.2f s after the re-arm", cut-2, t-again))
	jrt.Assert_assertTrue_String_boolean("cut again after the re-arm within 0.5 s: "+jrt.Str_double(t-again), s.Frozen && t-again <= 0.5)
}

// 2028-06-11 00:44 WIPTest: a stall at -179.4 deg latched the cutoff for 90 s while the robot's spin dragged the turret 7 deg
// (the encoder was alive). Moved >= 2 deg with no push: back on, but not pushing into the jam until 10 deg clear
func (tjrt *TurretJamReplayTest) AliveEncoderReArmsItselfAndStaysOutOfTheJam() {
	s := robot.NewTurretSafety()
	tpd, dir, t := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE, robot.ShooterConstants_TURRET_AIM_DIRECTION, 0.0
	// the real stall was at -179.4, 4.4 deg past the then -175 end (inside the hard-limit margin): kept relative to the end
	jam, push := dir*(robot.ShooterConstants_MIN_TURRET_POSITION_IN_DEGREES-4.4)*tpd, dir*(-2.3)
	for ; t < 2; t += 0.04 {
		s.Apply(t, 0, dir*(-150)*tpd, 0)
	}
	for ; t < 4 && !s.Frozen; t += 0.04 {
		s.Apply(t, push, jam, 0)
	}
	jrt.Assert_assertTrue_String_boolean("the stall is cut", s.Frozen)
	for end := t + 1; t < end; t += 0.04 {
		s.Apply(t, push, jam+float64(either[int32](jrt.Math_random() < 0.5, 1, 0)), 0)
	}
	jrt.Assert_assertTrue_String_boolean("still cut while nothing moves it", s.Frozen)
	moved := jam + dir*2.5*tpd
	t += 0.04
	s.Apply(t, 0, moved, 0)
	jrt.Assert_assertTrue_String_boolean("moved 2.5 deg with no push: alive, re-armed by itself", !s.Frozen && s.AutoRearms == 1)
	t += 0.04
	jrt.Assert_assertEquals_String_double_double_double("won't push back into the jam", 0, s.Apply(t, push, moved, 0), 1e-9)
	t += 0.04
	jrt.Assert_assertEquals_String_double_double_double("pushes away from it", -push, s.Apply(t, -push, moved, 0), 1e-9)
	clear_ := jam + dir*12*tpd
	t += 0.04
	s.Apply(t, 0, clear_, 0)
	t += 0.04
	jrt.Assert_assertEquals_String_double_double_double("12 deg clear: the fence is gone", push, s.Apply(t, push, clear_, 0), 1e-9)
}

func (tjrt *TurretJamReplayTest) DeadEncoderStaysCut() {
	s := robot.NewTurretSafety()
	t := 0.0
	for ; t < 2; t += 0.04 {
		s.Apply(t, 0, 0, 0)
	}
	for ; t < 4 && !s.Frozen; t += 0.04 {
		s.Apply(t, 3, 0, 0)
	}
	for end := t + 5; t < end; t += 0.04 {
		s.Apply(t, 3, 0, 0)
	}
	jrt.Assert_assertTrue_String_boolean("no counts ever: never re-armed", s.Frozen && s.AutoRearms == 0)
}

func runTurretJamReplayTest(t *testing.T, name string, test func(*TurretJamReplayTest)) {
	t.Helper()
	jrt.RunTest(t, "TurretJamReplayTest."+name, func(r *jrt.TestRun) {
		c := NewTurretJamReplayTest()
		r.Test(func() { test(c) })
	})
}

func TestTurretJamReplayTest_rearmIntoAStillJammedTurretIsCutAgain(t *testing.T) {
	runTurretJamReplayTest(t, "rearmIntoAStillJammedTurretIsCutAgain", (*TurretJamReplayTest).RearmIntoAStillJammedTurretIsCutAgain)
}

func TestTurretJamReplayTest_aliveEncoderReArmsItselfAndStaysOutOfTheJam(t *testing.T) {
	runTurretJamReplayTest(t, "aliveEncoderReArmsItselfAndStaysOutOfTheJam", (*TurretJamReplayTest).AliveEncoderReArmsItselfAndStaysOutOfTheJam)
}

func TestTurretJamReplayTest_deadEncoderStaysCut(t *testing.T) {
	runTurretJamReplayTest(t, "deadEncoderStaysCut", (*TurretJamReplayTest).DeadEncoderStaysCut)
}

func TestTurretJamReplayTest_realJamIsCutAndNormalMovingIsNot(t *testing.T) {
	runTurretJamReplayTest(t, "realJamIsCutAndNormalMovingIsNot", (*TurretJamReplayTest).RealJamIsCutAndNormalMovingIsNot)
}
