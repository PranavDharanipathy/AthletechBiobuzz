package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// FlywheelObserver.updateCounts: the real wheel's log, and counts that lie
type FlywheelCountObserverTest struct{}

func NewFlywheelCountObserverTest() *FlywheelCountObserverTest { return &FlywheelCountObserverTest{} }

const (
	FlywheelCountObserverTest_POWER float64 = 0.75
	FlywheelCountObserverTest_VOLTS float64 = 12
)

// counts of both encoders at t, changed in place
type FlywheelCountObserverTest_Lie = func(t float64, counts []float64)

func FlywheelCountObserverTest_observer(accel, kv, ks, f0, f1, f2 float64) *robot.FlywheelObserver {
	o := robot.NewFlywheelObserver()
	o.Model.AccelPerVolt = accel
	o.Model.Kv = kv
	o.Model.Ks = ks
	o.Model.F0 = f0
	o.Model.F1 = f1
	o.Model.F2 = f2
	o.Lag = robot.FlywheelConstants_FLYWHEEL_OBSERVER_LAG
	o.Gain = robot.FlywheelConstants_FLYWHEEL_OBSERVER_GAIN
	o.LoadGain = robot.FlywheelConstants_FLYWHEEL_OBSERVER_LOAD_GAIN
	o.ContactDrop = robot.FlywheelConstants_FLYWHEEL_CONTACT_DROP
	return o
}

// worst error from `from` on, on a wheel with its own friction wander, 1 ms wrong dates and jittery loops
func FlywheelCountObserverTest_play(lie FlywheelCountObserverTest_Lie, from, seconds float64, o *robot.FlywheelObserver) []float64 {
	rnd := jrt.NewRandom(5)
	w, x, wander, nextLoop, worst, squares, h := 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.001
	var n int32
	counts := make([]float64, 2)
	for t := 0.0; t < seconds; t += h {
		wander += -wander*h/1.5 + 0.25*math.Sqrt(2*h/1.5)*rnd.NextGaussian()
		var v2 float64
		if w > 100 {
			v2 = o.Model.AccelPerVolt * wander
		}
		w = fmax(0, w+h*(o.Model.Acceleration(w, FlywheelCountObserverTest_POWER, FlywheelCountObserverTest_VOLTS, 0)-v2))
		x += w * h
		if t < nextLoop {
			continue
		}
		nextLoop = t + 0.022 + 0.015*rnd.NextDouble()
		date := t + 0.0007*rnd.NextGaussian()
		counts[0] = 2 * math.Floor(x/2)
		counts[1] = 2*math.Floor(x/2+0.4) + 14
		lie(t, counts)
		v := o.UpdateCounts(t+0.004, date, counts[0], counts[1], w, false)
		o.SetDrive(FlywheelCountObserverTest_POWER, FlywheelCountObserverTest_VOLTS)
		if t < from {
			continue
		}
		worst = fmax(worst, math.Abs(v-w))
		squares += (v - w) * (v - w)
		n++
	}
	return []float64{worst, math.Sqrt(squares / float64(n))}
}

func FlywheelCountObserverTest_real() *robot.FlywheelObserver {
	return FlywheelCountObserverTest_observer(126, 0.0022, 0.3, 1.6, 3.2, 0.5)
}

func FlywheelCountObserverTest_survives(what string, limit float64, lie FlywheelCountObserverTest_Lie) {
	e := FlywheelCountObserverTest_play(lie, 1.5, 6, FlywheelCountObserverTest_real())
	jrt.System_out.Println_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "COUNTS %-34s worst %.1f, rms %.1f ticks/s", what, e[0], e[1]))
	jrt.Assert_assertTrue_String_boolean(jrt.Str(what)+": "+jrt.Str_double(e[0]), e[0] < limit)
}

func (fcot *FlywheelCountObserverTest) LyingCountsNeverReachTheSpeed() {
	FlywheelCountObserverTest_survives("honest", 25, func(t float64, c []float64) {})
	FlywheelCountObserverTest_survives("encoder 1 jumps once", 25, func(t float64, c []float64) { c[0] += float64(either[int32](t > 3, 500, 0)) })
	FlywheelCountObserverTest_survives("encoder 2 jumps by 40", 25, func(t float64, c []float64) { c[1] -= float64(either[int32](t > 3, 40, 0)) })
	FlywheelCountObserverTest_survives("encoder 1 dies", 25, NewFlywheelCountObserverTest_Dead(0, 3, 99).Change)
	FlywheelCountObserverTest_survives("encoder 2 dies, comes back", 25, NewFlywheelCountObserverTest_Dead(1, 3, 4).Change)
	FlywheelCountObserverTest_survives("encoder 1 never counted", 25, func(t float64, c []float64) { c[0] = 0 })
	FlywheelCountObserverTest_survives("encoder 1 loses a fifth", 25, func(t float64, c []float64) { c[0] *= 0.8 })
	FlywheelCountObserverTest_survives("encoder 2 not a number", 25, func(t float64, c []float64) {
		if t > 3 {
			c[1] = jrt.Double_NaN
		}
	})
	FlywheelCountObserverTest_survives("encoder 1 garbage every 7th read", 25, (&FlywheelCountObserverTest_1{}).Change)
	FlywheelCountObserverTest_survives("one read of zeros (lost command)", 40, (&FlywheelCountObserverTest_2{}).Change)
	at := []float64{jrt.Double_NaN, 0}
	FlywheelCountObserverTest_survives("hub reset: both start from 0", 60, func(t float64, c []float64) {
		if t < 3 {
			return
		}
		if at[0] != at[0] {
			// exact ok: NaN test
			at[0] = c[0]
			at[1] = c[1]
		}
		c[0] -= at[0]
		c[1] -= at[1]
	})
}

type FlywheelCountObserverTest_Dead struct {
	Which    int32
	From, To float64
	Stuck    float64
}

func NewFlywheelCountObserverTest_Dead(which int32, from, to float64) *FlywheelCountObserverTest_Dead {
	return &FlywheelCountObserverTest_Dead{Stuck: jrt.Double_NaN, Which: which, From: from, To: to}
}

func (d *FlywheelCountObserverTest_Dead) Change(t float64, c []float64) {
	if t < d.From {
		return
	}
	if d.Stuck != d.Stuck {
		d.Stuck = c[d.Which] // exact ok: NaN test
	}
	// what it missed stays missed
	if t < d.To {
		c[d.Which] = d.Stuck
	} else {
		c[d.Which] = c[d.Which] - 1300
	}
}

// something really stops the wheel: both counts say so, and it has to believe them
func (fcot *FlywheelCountObserverTest) ARealStopIsBelieved() {
	o := FlywheelCountObserverTest_real()
	x, t := 0.0, 0.0
	o.SetDrive(FlywheelCountObserverTest_POWER, FlywheelCountObserverTest_VOLTS)
	for ; t < 1; t += 0.03 {
		x += 1400 * 0.03
		o.UpdateCounts(t, t, x, x, 1400, false)
		o.SetDrive(FlywheelCountObserverTest_POWER, FlywheelCountObserverTest_VOLTS)
	}
	for end := t + 0.25; t < end; t += 0.03 {
		o.UpdateCounts(t, t, x, x, 0, false)
		o.SetDrive(FlywheelCountObserverTest_POWER, FlywheelCountObserverTest_VOLTS)
	}
	jrt.Assert_assertTrue_String_boolean("still "+jrt.Str_double(o.Velocity), math.Abs(o.Velocity) < 60)
}

func (fcot *FlywheelCountObserverTest) StandsStillUnderASmallPush() {
	o := FlywheelCountObserverTest_real()
	for t := 0.0; t < 2; t += 0.03 {
		o.UpdateCounts(t, t, 10, 12, 0, false)
		o.SetDrive(0.2, FlywheelCountObserverTest_VOLTS)
	}
	jrt.Assert_assertEquals_double_double_double(0, o.Velocity, 40)
}

// speed from a parabola through the counts +-0.18 s around, only where the power didn't change
func (fcot *FlywheelCountObserverTest) CloserThanTheHubSpeedOnTheRealWheel() {
	dir := jrt.NewFile_String("../logs/RobotLog/20280629-175318-FlywheelAutotuner")
	names := jrt.NewArrayList[string]()
	for line := range jrt.Files_readAllLines(jrt.NewFile_File_String(dir, "channels.tsv").ToPath(), jrt.StandardCharsets_UTF_8).All() {
		p := jrt.String_split_String(line, "\t")
		if !jrt.String_equals_String(p[0], "index") {
			names.Add(jrt.Str(p[1]) + "." + jrt.Str(p[2]))
		}
	}
	data := jrt.ByteBuffer_wrap(sim.Csv_readBytes(jrt.NewFile_File_String(dir, "frames.bin").ToPath())).Order(jrt.ByteOrder_LITTLE_ENDIAN)
	width := names.Size()
	rows := data.Capacity() / 8 / width
	wanted := []string{"flywheel.count_time", "flywheel.count1", "flywheel.count2", "flywheel.raw_velocity", "flywheel.power", "flywheel.volts"}
	c := array2[float64](int32(len(wanted)), rows)
	for k := range wanted {
		for r := range rows {
			c[k][r] = data.GetDouble(8 * (r*width + jrt.List_indexOf(names, wanted[k])))
		}
	}

	// first with the wheel's own numbers, then with the guess the code had that day
	all := []*robot.FlywheelObserver{FlywheelCountObserverTest_real(), FlywheelCountObserverTest_real(), FlywheelCountObserverTest_observer(105, 0.0019, 0.6, 0.4, 0, 0.5), FlywheelCountObserverTest_observer(105, 0.0019, 0.6, 0.4, 0, 0.5)}
	squares := make([]float64, len(all))
	worst := make([]float64, len(all))
	var n int32
	for r := int32(2); r < rows; r++ {
		t := c[0][r]
		if !(t > c[0][r-1]) {
			continue
		}
		truth := FlywheelCountObserverTest_truth(c, r)
		if truth > 200 {
			n++
		}
		for k := range all {
			var v float64
			if k%2 == 0 {
				v = all[k].Update(t, c[3][r], false)
			} else {
				v = all[k].UpdateCounts(t, t, c[1][r], c[2][r], c[3][r], false)
			}
			all[k].SetDrive(c[4][r], c[5][r])
			if !(truth > 200) {
				continue
			}
			squares[k] += (v - truth) * (v - truth)
			worst[k] = fmax(worst[k], math.Abs(v-truth))
		}
	}
	for k := range all {
		squares[k] = math.Sqrt(squares[k] / float64(n))
	}
	jrt.System_out.Println_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "COUNTS on the 06-29 log, rms / worst: right numbers %.1f / %.1f -> %.1f / %.1f, that day's %.1f / %.1f -> %.1f / %.1f (%d samples)", squares[0], worst[0], squares[1], worst[1], squares[2], worst[2], squares[3], worst[3], n))
	jrt.Assert_assertTrue_boolean(n > 500)
	jrt.Assert_assertTrue_String_boolean("rms "+jrt.Str_double(squares[1]), squares[1] < 5 && squares[1] < 0.75*squares[0])
	jrt.Assert_assertTrue_String_boolean("wrong model rms "+jrt.Str_double(squares[3]), squares[3] < 12 && squares[3] < 0.35*squares[2])
}

func FlywheelCountObserverTest_truth(c [][]float64, r int32) float64 {
	t := c[0][r]
	s := make([]float64, 5)
	y := make([]float64, 3)
	for k := r - 1; k >= 0 && t-c[0][k] <= 0.25; k-- {
		if math.Abs(c[4][k]-c[4][r]) > 0.05 {
			return jrt.Double_NaN
		}
	}
	for k := r; k < int32(len(c[0])) && c[0][k]-t <= 0.18; k++ {
		if math.Abs(c[4][k]-c[4][r]) > 0.05 {
			return jrt.Double_NaN
		}
	}
	for k := max(0, r-20); k < min(int32(len(c[0])), r+20); k++ {
		u, x := (c[0][k]-t)/0.18, 0.5*(c[1][k]+c[2][k]-c[1][r]-c[2][r])
		if math.Abs(u) > 1 {
			continue
		}
		for p := range int32(5) {
			s[p] += jrt.Math_pow(u, float64(p))
		}
		for p := range int32(3) {
			y[p] += x * jrt.Math_pow(u, float64(p))
		}
	}
	d := FlywheelCountObserverTest_det(s[0], s[1], s[2], s[1], s[2], s[3], s[2], s[3], s[4])
	return FlywheelCountObserverTest_det(s[0], y[0], s[2], s[1], y[1], s[3], s[2], y[2], s[4]) / d / 0.18
}

func FlywheelCountObserverTest_det(a, b, c, d, e, f, g, h, i float64) float64 {
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

func runFlywheelCountObserverTest(t *testing.T, name string, test func(*FlywheelCountObserverTest)) {
	t.Helper()
	jrt.RunTest(t, "FlywheelCountObserverTest."+name, func(r *jrt.TestRun) {
		c := NewFlywheelCountObserverTest()
		r.Test(func() { test(c) })
	})
}

func TestFlywheelCountObserverTest_aRealStopIsBelieved(t *testing.T) {
	runFlywheelCountObserverTest(t, "aRealStopIsBelieved", (*FlywheelCountObserverTest).ARealStopIsBelieved)
}

func TestFlywheelCountObserverTest_lyingCountsNeverReachTheSpeed(t *testing.T) {
	runFlywheelCountObserverTest(t, "lyingCountsNeverReachTheSpeed", (*FlywheelCountObserverTest).LyingCountsNeverReachTheSpeed)
}

func TestFlywheelCountObserverTest_standsStillUnderASmallPush(t *testing.T) {
	runFlywheelCountObserverTest(t, "standsStillUnderASmallPush", (*FlywheelCountObserverTest).StandsStillUnderASmallPush)
}

func TestFlywheelCountObserverTest_closerThanTheHubSpeedOnTheRealWheel(t *testing.T) {
	runFlywheelCountObserverTest(t, "closerThanTheHubSpeedOnTheRealWheel", (*FlywheelCountObserverTest).CloserThanTheHubSpeedOnTheRealWheel)
}

type FlywheelCountObserverTest_1 struct {
	N int32
}

func (i *FlywheelCountObserverTest_1) Change(t float64, c []float64) {
	i.N++
	if i.N%7 == 0 {
		c[0] = -c[0] * float64(i.N)
	}
}

type FlywheelCountObserverTest_2 struct {
	Done bool
}

func (i *FlywheelCountObserverTest_2) Change(t float64, c []float64) {
	if t < 3 || i.Done {
		return
	}
	i.Done = true
	jrt.Arrays_fill_doubleArray_double(c, 0)
}
