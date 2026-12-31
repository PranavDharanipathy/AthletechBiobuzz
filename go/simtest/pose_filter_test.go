package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

type PoseFilterTest struct{}

func NewPoseFilterTest() *PoseFilterTest { return &PoseFilterTest{} }

func PoseFilterTest_drive(f *robot.PoseFilter, raw, t []float64, forward, left, turn, seconds float64) {
	dt := 0.03
	for i := int32(0); int64(i) < jrt.Math_round(seconds/dt); i++ {
		c, s := jrt.Math_cos(raw[2]+turn*dt/2), jrt.Math_sin(raw[2]+turn*dt/2)
		raw[0] += (c*forward - s*left) * dt
		raw[1] += (s*forward + c*left) * dt
		raw[2] += turn * dt
		t[0] += dt
		f.Update(raw[0], raw[1], raw[2], jrt.Math_cos(raw[2])*forward-jrt.Math_sin(raw[2])*left, jrt.Math_sin(raw[2])*forward+jrt.Math_cos(raw[2])*left, turn, t[0])
	}
}

// no skew, no glitches: what goes in comes out
func (pft *PoseFilterTest) CleanReadsPassThrough() {
	f := robot.NewPoseFilter(0, 0)
	raw := []float64{0, 0, 0}
	t := []float64{0}
	f.Update(0, 0, 0, 0, 0, 0, 0)
	PoseFilterTest_drive(f, raw, t, 40, 10, 2, 3)
	jrt.Assert_assertEquals_double_double_double(raw[0], f.X(), 0.01)
	jrt.Assert_assertEquals_double_double_double(raw[1], f.Y(), 0.01)
	jrt.Assert_assertEquals_double_double_double(raw[2], f.Heading(), 1e-9)
	jrt.Assert_assertEquals_long_long(0, int64(f.Glitches()))
}

// the measured pod skew: 100 in forward really went 1.8 in left, whichever way the robot faces
func (pft *PoseFilterTest) PodSkewIsTakenOut() {
	for h := -3.0; h <= 3; h += 0.5 {
		f := robot.NewPoseFilter(0.018, 0.027)
		raw := []float64{20, 30, h}
		t := []float64{0}
		f.Update(20, 30, h, 0, 0, 0, 0)
		PoseFilterTest_drive(f, raw, t, 50, 0, 0, 1.98)
		dx, dy := f.X()-20, f.Y()-30
		jrt.Assert_assertEquals_double_double_double(99, jrt.Math_cos(h)*dx+jrt.Math_sin(h)*dy, 1e-6)
		jrt.Assert_assertEquals_double_double_double(1.7819999999999998, -jrt.Math_sin(h)*dx+jrt.Math_cos(h)*dy, 1e-6)
	}
}

// one axis or all of them read exactly 0 for a loop or two (I2C): held, and what it drove meanwhile isn't lost
func (pft *PoseFilterTest) ZeroReadsAreHeld() {
	f := robot.NewPoseFilter(0, 0)
	raw := []float64{0, 0, 0}
	t := []float64{0}
	f.Update(0, 0, 0, 0, 0, 0, 0)
	PoseFilterTest_drive(f, raw, t, 40, 0, 0.5, 2)
	x, y := f.X(), f.Y()
	f.Update(0, 0, 0, 0, 0, 0, t[0]+0.03)
	jrt.Assert_assertTrue_boolean(f.IsBad())
	jrt.Assert_assertEquals_double_double_double(x, f.X(), 1e-9)
	f.Update(raw[0], 0, raw[2], 40, 0, 0.5, t[0]+0.06)
	jrt.Assert_assertEquals_double_double_double(y, f.Y(), 1e-9)
	t[0] += 0.09
	PoseFilterTest_drive(f, raw, t, 40, 0, 0.5, 1)
	jrt.Assert_assertFalse_boolean(f.IsBad())
	jrt.Assert_assertFalse_boolean(f.IsLost())
	jrt.Assert_assertEquals_double_double_double(raw[0], f.X(), 0.02)
	jrt.Assert_assertEquals_double_double_double(raw[1], f.Y(), 0.02)
}

// the Pinpoint rebooted: it counts from 0 again. The pose carries on from where it was and says it's only approximate
func (pft *PoseFilterTest) ARebootedPinpointCarriesOn() {
	f := robot.NewPoseFilter(0, 0)
	raw := []float64{0, 0, 0}
	t := []float64{0}
	f.Update(0, 0, 0, 0, 0, 0, 0)
	PoseFilterTest_drive(f, raw, t, 40, 0, 0, 2)
	x := f.X()
	again := []float64{0.4, 0.1, 0.01}
	PoseFilterTest_drive(f, again, t, 10, 0, 0, 1)
	jrt.Assert_assertTrue_boolean(f.IsLost())
	jrt.Assert_assertEquals_long_long(1, int64(f.Rebases()))
	jrt.Assert_assertTrue_String_boolean("it moves on from the last good pose: "+jrt.Str_double(x)+" -> "+jrt.Str_double(f.X()), f.X() > x && f.X() < x+12)
	f.Found()
	jrt.Assert_assertFalse_boolean(f.IsLost())
}

// dead (all zeros forever) never becomes a pose
func (pft *PoseFilterTest) ADeadPinpointIsNeverBelieved() {
	f := robot.NewPoseFilter(0, 0)
	raw := []float64{0, 0, 0}
	t := []float64{0}
	f.Update(0, 0, 0, 0, 0, 0, 0)
	PoseFilterTest_drive(f, raw, t, 40, 0, 0.3, 2)
	x := f.X()
	for range 300 {
		t[0] += 0.03
		f.Update(0, 0, 0, 0, 0, 0, t[0])
	}
	jrt.Assert_assertTrue_boolean(f.IsBad())
	jrt.Assert_assertEquals_double_double_double(x, f.X(), 1e-9)
	jrt.Assert_assertEquals_double_double_double(0, f.Vx(), 1e-9)
	jrt.Assert_assertTrue_boolean(f.BadSeconds(t[0]) > 8)
}

// the robot's own logs: every one of these had zeroed or jumped reads that went straight into the aim
func (pft *PoseFilterTest) LoggedGlitchesNeverReachThePose() {
	runs := []string{"20280612-025052", "20280611-230041", "20280611-233921", "20280612-003103", "20280612-094156", "20280612-010729"}
	seen, held := int32(0), int32(0)
	for _, bad := range atOnce(len(runs), func(i int32) jrt.Integer {
		dir := PoseFilterTest_find(runs[i])
		if dir == nil {
			return jrt.Integer{}
		}
		return jrt.Integer_valueOf(PoseFilterTest_replay(dir))
	}) {
		if !bad.Ok {
			continue
		}
		seen++
		held += bad.Unbox()
	}
	jrt.Assert_assertTrue_String_boolean("logs must be in the repo", seen >= 4)
	jrt.Assert_assertTrue_String_boolean("the logged glitches must be caught: "+jrt.Str_int(held), held >= 4)
}

func PoseFilterTest_find(run string) *jrt.File {
	dirs := jrt.NewFile_String("../logs/RobotLog").ListFiles()
	if dirs != nil {
		for _, d := range dirs {
			if jrt.String_startsWith_String(d.GetName(), run) {
				return d
			}
		}
	}
	return nil
}

func PoseFilterTest_replay(dir *jrt.File) int32 {
	names := jrt.NewArrayList[string]()
	for line := range jrt.Files_readAllLines(jrt.NewFile_File_String(dir, "channels.tsv").ToPath(), jrt.StandardCharsets_UTF_8).All() {
		p := jrt.String_split_String(line, "\t")
		if !jrt.String_equals_String(p[0], "index") {
			names.Add(jrt.Str(p[1]) + "." + jrt.Str(p[2]))
		}
	}
	n := names.Size()
	at := []int32{jrt.List_indexOf(names, "time.t"), jrt.List_indexOf(names, "pose.x"), jrt.List_indexOf(names, "pose.y"), jrt.List_indexOf(names, "pose.heading"), jrt.List_indexOf(names, "pose.vx"), jrt.List_indexOf(names, "pose.vy"), jrt.List_indexOf(names, "pose.omega")}
	log := replayColumns(dir, n, at...)
	f := robot.NewPoseFilter(0, 0)
	lastX, lastY, lastT, worst := 0.0, 0.0, 0.0, 0.0
	v := make([]float64, 7)
	for r := range log[0] {
		for k := range 7 {
			v[k] = log[k][r]
		}
		f.Update(v[1], v[2], jrt.Math_toRadians(v[3]), v[4], v[5], jrt.Math_toRadians(v[6]), v[0])
		// real steps run up to 6.3 in over 100 in/s x dt (the read's own timing jitter, seen on clean driving); glitches are 40+ in
		if r > 0 {
			worst = fmax(worst, jrt.Math_hypot(f.X()-lastX, f.Y()-lastY)-100*(v[0]-lastT))
		}
		lastX = f.X()
		lastY = f.Y()
		lastT = v[0]
	}
	jrt.System_out.Println_String("POSE FILTER " + jrt.Str(dir.GetName()) + ": " + jrt.Str_int(f.Glitches()) + " glitches, " + jrt.Str_int(f.Rebases()) + " restarts, worst step over 100 in/s " + jrt.Str_double(worst))
	jrt.Assert_assertTrue_String_boolean(jrt.Str(dir.GetName())+" let a jump through: "+jrt.Str_double(worst)+" in", worst < 7)
	jrt.Assert_assertTrue_String_boolean(jrt.Str(dir.GetName())+": clean driving mustn't be thrown away, "+jrt.Str_int(f.Glitches()), f.Glitches() <= 8)
	return f.Glitches()
}

func runPoseFilterTest(t *testing.T, name string, test func(*PoseFilterTest)) {
	t.Helper()
	jrt.RunTest(t, "PoseFilterTest."+name, func(r *jrt.TestRun) {
		c := NewPoseFilterTest()
		r.Test(func() { test(c) })
	})
}

func TestPoseFilterTest_zeroReadsAreHeld(t *testing.T) {
	runPoseFilterTest(t, "zeroReadsAreHeld", (*PoseFilterTest).ZeroReadsAreHeld)
}

func TestPoseFilterTest_aDeadPinpointIsNeverBelieved(t *testing.T) {
	runPoseFilterTest(t, "aDeadPinpointIsNeverBelieved", (*PoseFilterTest).ADeadPinpointIsNeverBelieved)
}

func TestPoseFilterTest_cleanReadsPassThrough(t *testing.T) {
	runPoseFilterTest(t, "cleanReadsPassThrough", (*PoseFilterTest).CleanReadsPassThrough)
}

func TestPoseFilterTest_loggedGlitchesNeverReachThePose(t *testing.T) {
	runPoseFilterTest(t, "loggedGlitchesNeverReachThePose", (*PoseFilterTest).LoggedGlitchesNeverReachThePose)
}

func TestPoseFilterTest_aRebootedPinpointCarriesOn(t *testing.T) {
	runPoseFilterTest(t, "aRebootedPinpointCarriesOn", (*PoseFilterTest).ARebootedPinpointCarriesOn)
}

func TestPoseFilterTest_podSkewIsTakenOut(t *testing.T) {
	runPoseFilterTest(t, "podSkewIsTakenOut", (*PoseFilterTest).PodSkewIsTakenOut)
}
