package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

type HandoffTest struct{}

func NewHandoffTest() *HandoffTest { return &HandoffTest{} }

// the real 2028-05-15 auto: its last frame (written at Stop) is the Pinpoint's (0, 0, 0), which TeleOp took as the start pose
func HandoffTest_autoPoses(run string) [][]float64 {
	dir := jrt.NewFile_String("../logs/RobotLog/" + jrt.Str(run))
	names := jrt.NewArrayList[string]()
	for line := range jrt.Files_readAllLines(jrt.NewFile_File_String(dir, "channels.tsv").ToPath(), jrt.StandardCharsets_UTF_8).All() {
		p := jrt.String_split_String(line, "\t")
		if !jrt.String_equals_String(p[0], "index") {
			names.Add(jrt.Str(p[1]) + "." + jrt.Str(p[2]))
		}
	}
	n := names.Size()
	t := jrt.List_indexOf(names, "time.t")
	x, y, h := jrt.List_indexOf(names, "pose.x"), jrt.List_indexOf(names, "pose.y"), jrt.List_indexOf(names, "pose.heading")
	log := replayColumns(dir, n, t, x, y, h)
	out := make([][]float64, len(log[0]))
	for r := range out {
		out[r] = []float64{log[0][r], log[1][r], log[2][r], jrt.Math_toRadians(log[3][r])}
	}
	return out
}

func (ht *HandoffTest) RealAutoStopZeroIsNotHandedToTeleOp() {
	for _, run := range []string{"20280515-134152-RedPreloadPark", "20280515-141055-RedPreloadPark"} {
		p := HandoffTest_autoPoses(run)
		last, good := p[len(p)-1], p[len(p)-2]
		jrt.Assert_assertTrue_String_boolean(jrt.Str(run)+": the log must end on the Stop zero this test is about", last[1] == 0 && last[2] == 0 && last[3] == 0)
		s := robot.NewHandoffState()
		for _, f := range p {
			s.OfferPose(f[1], f[2], f[3], f[0])
		}
		jrt.System_out.Println_String(jrt.Str(run) + ": handed (" + jrt.Str_double(s.X) + ", " + jrt.Str_double(s.Y) + ", " + jrt.Str_double(jrt.Math_toDegrees(s.Heading)) + "), " + jrt.Str_int(s.RejectedPoses) + " rejected: " + jrt.Str(s.LastRejection))
		jrt.Assert_assertEquals_double_double_double(good[1], s.X, 1e-9)
		jrt.Assert_assertEquals_double_double_double(good[2], s.Y, 1e-9)
		jrt.Assert_assertEquals_double_double_double(good[3], s.Heading, 1e-9)
		jrt.Assert_assertEquals_String_long_long("only the Stop frame is bad in these runs", 1, int64(s.RejectedPoses))
	}
}

func (ht *HandoffTest) GlitchJumpsAreIgnoredButRealDrivingIsNot() {
	s := robot.NewHandoffState()
	t, x, y := 0.0, 20.0, 20.0
	for range 100 {
		t += 0.03
		x += 2.4
		jrt.Assert_assertTrue_String_boolean("80 in/s driving is real", s.OfferPose(x, y, 0.5, t))
	}
	jrt.Assert_assertTrue_String_boolean("a 60 in teleport in one loop is not", !s.OfferPose(x+60, y, 0.5, t+0.03))
	jrt.Assert_assertTrue_String_boolean("a half turn in one loop is not", !s.OfferPose(x, y, 0.5+jrt.Math_PI, t+0.03))
	jrt.Assert_assertEquals_double_double_double(x, s.X, 1e-9)
	jrt.Assert_assertTrue_boolean(!s.OfferPose(jrt.Double_NaN, y, 0, t+0.06))
}

func (ht *HandoffTest) TurretCountCarriesOverAndPowerCyclesAreCaught() {
	dir := int32(1)
	tpd := 4000.0 * 4 / 360
	min_, max_ := -215*tpd, 215*tpd
	rawAtAutoInit := int32(51234)
	offset := -rawAtAutoInit * dir
	s := robot.NewHandoffState()
	rawAtEnd := rawAtAutoInit + int32(jrt.Math_round(37*tpd))
	s.OfferTurret(float64(rawAtEnd*dir+offset), rawAtEnd, offset, 10)
	rawInTeleOp := rawAtEnd - int32(jrt.Math_round(12*tpd))
	jrt.Assert_assertEquals_String_double_double_double("moved 12 deg back by hand after the auto: TeleOp must see 25 deg", 25, s.TurretTicksNow(rawInTeleOp, dir, min_, max_)/tpd, 0.05)
	jrt.Assert_assertTrue_String_boolean("hub power cycled: raw reads 0, giving an impossible -1153 deg", jrt.Double_isNaN(s.TurretTicksNow(0, dir, min_, max_)))
}

func runHandoffTest(t *testing.T, name string, test func(*HandoffTest)) {
	t.Helper()
	jrt.RunTest(t, "HandoffTest."+name, func(r *jrt.TestRun) {
		c := NewHandoffTest()
		r.Test(func() { test(c) })
	})
}

func TestHandoffTest_glitchJumpsAreIgnoredButRealDrivingIsNot(t *testing.T) {
	runHandoffTest(t, "glitchJumpsAreIgnoredButRealDrivingIsNot", (*HandoffTest).GlitchJumpsAreIgnoredButRealDrivingIsNot)
}

func TestHandoffTest_realAutoStopZeroIsNotHandedToTeleOp(t *testing.T) {
	runHandoffTest(t, "realAutoStopZeroIsNotHandedToTeleOp", (*HandoffTest).RealAutoStopZeroIsNotHandedToTeleOp)
}

func TestHandoffTest_turretCountCarriesOverAndPowerCyclesAreCaught(t *testing.T) {
	runHandoffTest(t, "turretCountCarriesOverAndPowerCyclesAreCaught", (*HandoffTest).TurretCountCarriesOverAndPowerCyclesAreCaught)
}
