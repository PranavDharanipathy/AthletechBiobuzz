package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

type FlywheelBurstTest struct{}

func NewFlywheelBurstTest() *FlywheelBurstTest { return &FlywheelBurstTest{} }

func FlywheelBurstTest_base(observer, gate bool) *FlywheelBursts_Config {
	c := NewFlywheelBursts_Config()
	c.Observer = observer
	c.Gate = gate
	return c
}

func FlywheelBurstTest_print(name string, r *FlywheelBursts_Result) {
	jrt.System_out.Println_String(jrt.String_format_String_Array("%-34s %s", name, r.Summary()))
}

type FlywheelBurstTest_Change = func(c *FlywheelBursts_Config)

var (
	// the real wheel off from what the code assumes, every way the logs leave room for
	FlywheelBurstTest_CASES   = []string{"as modeled", "accel -27%", "accel +27%", "friction -40%", "friction +40%", "read age 25 ms", "balls +37%", "balls -26%", "loops 50 ms", "battery 12->9.8", "drive sags x2", "balls 0.12 s apart", "kv +5%", "kv -5%", "shoot 0.3 s after moving", "0.12 s apart, 10 V", "balls +58%", "battery 10 V", "10 V + sags + balls +37%"}
	FlywheelBurstTest_CHANGES = []FlywheelBurstTest_Change{
		func(c *FlywheelBursts_Config) {},
		func(c *FlywheelBursts_Config) { c.Accel *= 0.73 },
		func(c *FlywheelBursts_Config) { c.Accel *= 1.27 },
		func(c *FlywheelBursts_Config) { c.Friction(0.6) },
		func(c *FlywheelBursts_Config) { c.Friction(1.4) },
		func(c *FlywheelBursts_Config) { c.ReadAgeMax = 0.025 },
		func(c *FlywheelBursts_Config) { c.BallDrop *= 1.37 },
		func(c *FlywheelBursts_Config) { c.BallDrop *= 0.74 },
		func(c *FlywheelBursts_Config) { c.LoopMedian = 0.05 },
		func(c *FlywheelBursts_Config) {
			c.StartVolts = 12.0
			c.EndVolts = 9.8
		},
		func(c *FlywheelBursts_Config) {
			c.DriveAmps = 45
			c.DrivePerSecond = 1.0
		},
		func(c *FlywheelBursts_Config) { c.Interval = 0.12 },
		func(c *FlywheelBursts_Config) { c.Kv *= 1.05 },
		func(c *FlywheelBursts_Config) { c.Kv *= 0.95 },
		func(c *FlywheelBursts_Config) { c.Settle = 0.3 },
		func(c *FlywheelBursts_Config) {
			c.Interval = 0.12
			c.StartVolts = 10.5
			c.EndVolts = 9.8
		},
		func(c *FlywheelBursts_Config) { c.BallDrop *= 1.58 },
		func(c *FlywheelBursts_Config) {
			c.StartVolts = 10.3
			c.EndVolts = 9.6
		},
		func(c *FlywheelBursts_Config) {
			c.StartVolts = 10.3
			c.EndVolts = 9.6
			c.DriveAmps = 45
			c.DrivePerSecond = 1.0
			c.BallDrop *= 1.37
		},
	}
)

func (fbt *FlywheelBurstTest) Report() {
	for range atOnce(3*len(FlywheelBurstTest_CASES), func(i int32) bool {
		k, mode := i/3, i%3
		c := FlywheelBurstTest_base(mode > 0, mode == 2)
		FlywheelBurstTest_CHANGES[k](c)
		var v any
		if mode == 0 {
			v = "filter"
		} else {
			v = either[any](mode == 1, "observer", "obs+gate")
		}
		v2 := jrt.String_format_String_Array("%-18s %s", FlywheelBurstTest_CASES[k], v)
		FlywheelBurstTest_print(v2, FlywheelBursts_run_Config(c))
		return true
	}) {
	}
}

func (fbt *FlywheelBurstTest) ContactSpeedIsWhatTheBallGets() {
	err := make([]float64, 2)
	for mode := range int32(2) {
		contact := either(mode == 0, 0, robot.FlywheelConstants_FLYWHEEL_CONTACT_SECONDS)
		c := FlywheelBurstTest_base(true, false)
		c.Interval = 0.2
		// balls the observer can tell apart and a clean reading, as this plant always was: only the contact model is on trial
		c.DoubleShare = 0
		c.ReadNoise = 0
		c.Seconds = 200
		seen := jrt.NewArrayList[[]float64]()
		contacts := []int32{0}
		r := FlywheelBursts_run_Config_Tweak_Hook(c, func(f *robot.Flywheel, g *robot.FeedGate) {
			f.Observer.ContactSeconds = contact
			f.Observer.Lag = 0.035 // this plant reads ~35 ms late; main keeps the v1 FLYWHEEL_OBSERVER_LAG (0)
			// the code's model has this wheel's numbers
			f.GetModel().AccelPerVolt = c.Accel
			f.GetModel().Kv = c.Kv
			f.GetModel().Ks = c.Ks
			f.GetModel().F0 = c.F0
			f.GetModel().F1 = c.F1
			f.GetModel().F2 = c.F2
		}, func(t float64, f *robot.Flywheel, g *robot.FeedGate, open bool) {
			if f.GetContacts() != contacts[0] {
				contacts[0] = f.GetContacts()
				seen.Add([]float64{f.LastContactTime, f.LastContactError})
			}
		})
		sum := 0.0
		var n int32
		for i := range r.Balls.Size() {
			b := r.Balls.Get(i)
			for i2 := range seen.Size() {
				s := seen.Get(i2)
				if math.Abs(s[0]-b.Time) < 0.04 {
					sum += math.Abs(s[1] - b.Error)
					n++
					break
				}
			}
		}
		err[mode] = sum / float64(max(1, n))
		jrt.System_out.Println_String(jrt.String_format_String_Array("contact %.2f s: %d of %d balls matched, |code - truth| %.1f ticks/s", contact, n, r.Balls.Size(), err[mode]))
		jrt.Assert_assertTrue_boolean(float64(n) > 0.6*float64(r.Balls.Size()))
	}
	jrt.Assert_assertTrue_String_boolean(jrt.Str_double(err[1])+" vs "+jrt.Str_double(err[0]), err[1] < 0.85*err[0])
}

var (
	// exit gain -> the speed that hits the aim point at 47.5 in, from `shot_video.py fit` on the 2028-05-15 video (all of them fit it)
	FlywheelBurstTest_GAINS     = []float64{0.4, 0.6, 0.8, 1.0}
	FlywheelBurstTest_AIM_SPEED = []float64{1468.3, 1460.1, 1451.3, 1443.1}
)

const (
	FlywheelBurstTest_OLD_TABLE float64 = 1471.1
	FlywheelBurstTest_NEW_TABLE float64 = 1463.1
)

// what the robot ran in the video
var FlywheelBurstTest_OLD_GAINS = func(f *robot.Flywheel, g *robot.FeedGate) {
	f.GetCoefficients().KpClose = 0.072
	f.Kd = 0.0003
	f.BurstLiftShare = 0
}

func FlywheelBurstTest_atGain(k int32, observer bool, table float64) *FlywheelBursts_Config {
	// the balls, battery and loops of that same session's log (bb flywheel-fit)
	c := FlywheelBursts_Config_fitted()
	c.Observer = observer
	c.Below = 0.045 * FlywheelBurstTest_GAINS[k] * 1460
	c.Above = 0.032 * FlywheelBurstTest_GAINS[k] * 1460
	c.TableError = table - FlywheelBurstTest_AIM_SPEED[k]
	c.BallSpread = 6
	c.Seconds = 600
	return c
}

// the old controller and table against what the video saw: 8 of 41 first balls rim/long, 5 of 7 later (logged) balls out, on that
// session's balls (0.17 s apart). Later balls miss far more than first ones at every gain, as in the video. The new system misses
// less everywhere, but not 0: balls that close can't all be won back
func (fbt *FlywheelBurstTest) OldSystemMissesLikeTheVideo() {
	spreads := []float64{6, 14}
	gains := int32(len(FlywheelBurstTest_GAINS))
	for range atOnce(len(spreads)*len(FlywheelBurstTest_GAINS), func(i int32) bool {
		spread, k := spreads[i/gains], i%gains
		o := FlywheelBurstTest_atGain(k, false, FlywheelBurstTest_OLD_TABLE)
		n := FlywheelBurstTest_atGain(k, true, FlywheelBurstTest_NEW_TABLE)
		n.BallSpread = spread
		o.BallSpread = n.BallSpread
		// the old system frozen as the code had it when this test was written (HEAD before 2026-12-10's sudoxE flywheel apply), so
		// retuning today's robot can't change a replay of the old one
		old := FlywheelBursts_run_Config_Tweak_Hook(o, func(f *robot.Flywheel, g *robot.FeedGate) {
			FlywheelBurstTest_OLD_GAINS(f, g)
			f.GetCoefficients().KpFar = 0.111894
			f.GetCoefficients().Kv = 0.00459856
			f.GetCoefficients().Ks = 0.212549
			FlywheelBursts_oldModel(f, 119.747, 0.00459856, 0.212549, 1.15199)
			f.Observer.Lag = 0
			f.Observer.BallDrop = 95
		}, nil)
		now := FlywheelBursts_run_Config_Tweak_Hook(n, func(f *robot.Flywheel, g *robot.FeedGate) {
			// the new system with the model and feedforward of the wheel it runs on (this test's wheel is the old robot's; main's
			// accel / coast / kv / ks are sudoxE's since 2026-12-12), as the old side runs with its own frozen ones
			FlywheelBursts_oldModel(f, n.Accel, n.Kv, n.Ks, n.Coast)
			f.GetCoefficients().Kv = n.Kv
			f.GetCoefficients().Ks = n.Ks
		}, nil)
		oldRate, newRate := float64(old.Misses())/float64(old.Balls.Size()), float64(now.Misses())/float64(now.Balls.Size())
		jrt.System_out.Println_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "spread %2.0f, gain %.1f (window -%.0f/+%.0f): old system first balls %3.0f%% out, later %3.0f%% | new system %4.1f%% out (first %.1f%%, later %.1f%%)", spread, FlywheelBurstTest_GAINS[k], o.Below, o.Above, 100*old.MissRate(1), 100*old.MissRate(0), 100*newRate, 100*now.MissRate(1), 100*now.MissRate(0)))
		jrt.Assert_assertTrue_String_boolean("later balls "+jrt.Str_double(old.MissRate(0))+" first "+jrt.Str_double(old.MissRate(1)), old.MissRate(0) > old.MissRate(1)+0.1)
		jrt.Assert_assertTrue_String_boolean("new "+jrt.Str_double(newRate)+" old "+jrt.Str_double(oldRate), newRate < 0.85*oldRate)
		return true
	}) {
	}
	jrt.System_out.Println_String("video: first balls 20% out (8 of 41, half of them low-confidence rims), later logged balls 71% out (5 of 7)")
}

// the old robot's wheel: it has the power to recover between balls, so the tuner can be judged on misses
func (fbt *FlywheelBurstTest) ShtTunerFixesABadModelInOneSession() {
	c := FlywheelBursts_Config_geeg()
	c.Observer = true
	c.Gate = true
	r, contacts := FlywheelBurstTest_shtSession(c, true)
	n := r.Balls.Size()
	jrt.Assert_assertTrue_String_boolean("misses "+jrt.Str_int(r.Misses()), float64(r.Misses()) <= 0.01*float64(n))
	jrt.Assert_assertTrue_String_boolean("late misses "+jrt.Str_int(FlywheelBurstTest_lateMisses(r)), FlywheelBurstTest_lateMisses(r) <= 1)
	// from this start its gains move within the noise (the waiting swings +-20% a third); what matters is it never starves
	jrt.Assert_assertTrue_String_boolean("s/ball "+jrt.Str_double(r.SecondsPerBall()), r.SecondsPerBall() < 0.5)
	jrt.Assert_assertTrue_String_boolean("contacts "+jrt.Str_int(contacts)+" balls "+jrt.Str_int(n), float64(jrt.Math_abs_int(contacts-n)) <= 0.1*float64(n))
}

// balls 0.115 s apart are faster than the wheel wins its speed back: no gain fixes that, so the tuner is only held to not making it
// worse. One pair of sessions differs by +-3% on dice alone, so it's judged over 20
func (fbt *FlywheelBurstTest) ShtTunerDoesNoHarmOnTheRealWheel() {
	tunedMisses, tunedBalls, plainMisses, plainBalls := int32(0), int32(0), int32(0), int32(0)
	for i, r := range atOnce(40, func(i int32) *FlywheelBursts_Result {
		c := FlywheelBurstTest_base(true, true)
		c.Seed = int64(i/2 + 1)
		r, _ := FlywheelBurstTest_shtSession(c, i%2 == 0)
		return r
	}) {
		if i%2 == 0 {
			tunedMisses += r.Misses()
			tunedBalls += r.Balls.Size()
		} else {
			plainMisses += r.Misses()
			plainBalls += r.Balls.Size()
		}
	}
	jrt.System_out.Println_String(jrt.String_format_String_Array("SHT, 20 sessions: %d of %d miss tuning, %d of %d with the same bad start left alone", tunedMisses, tunedBalls, plainMisses, plainBalls))
	jrt.Assert_assertTrue_String_boolean(jrt.Str_int(tunedMisses)+" vs "+jrt.Str_int(plainMisses), float64(tunedMisses)/float64(tunedBalls) <= float64(plainMisses)/float64(plainBalls)+0.01)
}

// and how many balls the tuner saw
func FlywheelBurstTest_shtSession(c *FlywheelBursts_Config, tuning bool) (*FlywheelBursts_Result, int32) {
	c.Seconds = 900
	c.BurstsEvery = 5
	k := make([]*robot.FlywheelPIDVSCoefficients, 1)
	h := make([]*robot.HyperTune_FlywheelTune, 1)
	seen := make([]int32, 2)
	start := make([]float64, 2)
	heldAt := make([]float64, 3)
	r := FlywheelBursts_run_Config_Tweak_Hook(c, func(f *robot.Flywheel, g *robot.FeedGate) {
		f.GetModel().AccelPerVolt = c.Accel * 240 / 165
		f.Observer.Lag = 0
		f.GetCoefficients().KpClose = 0.015
		k[0] = f.GetCoefficients()
		h[0] = robot.NewHyperTune_FlywheelTune(k[0], f.Observer.Gain, f.Observer.Lag, f.GetModel().AccelPerVolt, f.Observer.LoadGain)
		start[0] = h[0].Shots.Value("kp_close")
		start[1] = h[0].Shots.Value("observer_lag")
	}, func(t float64, f *robot.Flywheel, g *robot.FeedGate, open bool) {
		h[0].Held(g.HeldSeconds)
		heldAt[min(2, jrt.D2I(3*t/c.Seconds))] = g.HeldSeconds
		h[0].Update_double_double_double_double_boolean(t, f.GetTargetVelocity(), f.GetCurrentVelocity(), f.GetRawVelocity(), f.IsFeeding())
		if f.GetContacts() != seen[0] {
			seen[0] = f.GetContacts()
			h[0].Contact(f.LastContactError, f.WindowBelow, f.WindowAbove)
		}
		if g.Starved != seen[1] {
			seen[1] = g.Starved
			h[0].Starved()
		}
		if tuning {
			h[0].Apply(f, k[0])
		}
	})
	tuner := h[0]
	n := r.Balls.Size()
	third := n / 3
	early, late := 0.0, 0.0
	for b := range third {
		early += math.Abs(r.Balls.Get(b).Error)
	}
	for b := n - third; b < n; b++ {
		late += math.Abs(r.Balls.Get(b).Error)
	}
	perThird := make([]int32, 3)
	for i := range r.Balls.Size() {
		b := r.Balls.Get(i)
		perThird[min(2, jrt.D2I(3*b.Time/c.Seconds))]++
	}
	jrt.System_out.Println_String(jrt.String_format_String_Array("SHT sim thirds: balls %d / %d / %d, gate held %.0f / %.0f / %.0f s", perThird[0], perThird[1], perThird[2], heldAt[0], heldAt[1]-heldAt[0], heldAt[2]-heldAt[1]))
	jrt.System_out.Println_String(jrt.String_format_String_Array("SHT sim: %d shot trials, %d kept; kp_close %.4f -> %.4f, accel %.0f, lag %.3f -> %.3f; |ball error| first third %.1f, last third %.1f; %d misses (%d in the last third); %d contacts seen of %d balls, %d presses starved, %.2f s/ball", tuner.Shots.Trials, tuner.Shots.Keeps, start[0], tuner.Shots.Knob("kp_close").Value, tuner.Shots.Knob("accel_per_volt").Value, start[1], tuner.Shots.Knob("observer_lag").Value, early/float64(third), late/float64(third), r.Misses(), FlywheelBurstTest_lateMisses(r), tuner.Contacts, n, tuner.StarvedBursts, r.SecondsPerBall()))
	// with the gate a bad model costs waiting, not misses: every ball still goes, few miss, and the tuner cuts the wait
	if tuning {
		jrt.Assert_assertTrue_String_boolean("trials "+jrt.Str_int(tuner.Shots.Trials), tuner.Shots.Trials >= 5)
	}
	jrt.Assert_assertTrue_String_boolean("balls "+jrt.Str_int(n), float64(n) >= 2.8499999999999996*c.Seconds/c.BurstsEvery)
	return r, tuner.Contacts
}

func FlywheelBurstTest_lateMisses(r *FlywheelBursts_Result) int32 {
	var n int32
	for b := 2 * r.Balls.Size() / 3; b < r.Balls.Size(); b++ {
		if r.Balls.Get(b).Miss() {
			n++
		}
	}
	return n
}

// the one-motor wheel of 2028-06-11/12 as the logs have it (count fit, speed as each ball hit): the Sim has to show the same slow
// later balls or it can't rank fixes. The gate held 1 later ball in 4 then: every run started out expecting balls 0.34 s apart and
// still believed 0.17-0.29 at the end (they come 0.115 apart), so it thought the wheel had time
func (fbt *FlywheelBurstTest) TheSimShowsTheSlowLaterBallsOfJune12() {
	FlywheelBurstTest_likeTheLogs("feed 2300, no gate", false, func(c *FlywheelBursts_Config) {}, -46, -71)
	FlywheelBurstTest_likeTheLogs("feed 2300, that gate", true, func(c *FlywheelBursts_Config) {}, -46, -74)
	FlywheelBurstTest_likeTheLogs("feed 860, no gate", false, func(c *FlywheelBursts_Config) {
		c.Interval = 0.175
		c.DoubleShare = 0
	}, -26, -30)
}

func FlywheelBurstTest_likeTheLogs(name string, gate bool, change FlywheelBurstTest_Change, second, third float64) {
	wait := robot.FlywheelConstants_FEED_GATE_WAIT_FOR_DIP
	oneEncoder := robot.FlywheelConstants_FLYWHEEL_CONTACT_DROP_ONE_ENCODER
	r := NewFlywheelBursts_Result()
	func() {
		defer func() {
			robot.FlywheelConstants_FEED_GATE_WAIT_FOR_DIP = wait
			robot.FlywheelConstants_FLYWHEEL_CONTACT_DROP_ONE_ENCODER = oneEncoder
		}()
		robot.FlywheelConstants_FEED_GATE_WAIT_FOR_DIP = false
		// the observer and gate as the robot ran them then
		robot.FlywheelConstants_FLYWHEEL_CONTACT_DROP_ONE_ENCODER = 45
		// runs as short as the robot's, each learning from the start again
		for _, one := range atOnce(8, func(i int32) *FlywheelBursts_Result {
			c := FlywheelBursts_Config_june12()
			c.Seed = int64(i + 1)
			c.Gate = gate
			c.Seconds = 150
			c.ContactSeconds = 0
			c.Below = 46
			c.Above = 31
			change(c)
			return FlywheelBursts_run_Config_Tweak_Hook(c, func(f *robot.Flywheel, g *robot.FeedGate) {
				f.Observer.Lag = 0.08
				f.Observer.Gain = 0.35
				f.Observer.BallDrop = 71
				f.FirstContactSeconds = 0.24
				f.BallIntervalSeconds = 0.34
				g.MaxHold = robot.FlywheelConstants_FEED_GATE_MAX_HOLD_SECONDS
			}, nil)
		}) {
			jrt.List_addAll(r.Balls, one.Balls)
		}
	}()
	jrt.System_out.Println_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "JUNE %s: sim ball 1/2/3 %+.0f / %+.0f / %+.0f ticks/s of %d balls; robot %+.0f / %+.0f", name, r.Median(1), r.Median(2), r.Median(3), r.Balls.Size(), second, third))
	jrt.Assert_assertEquals_String_double_double_double(jrt.Str(name)+", ball 1", 2, r.Median(1), 5)
	jrt.Assert_assertEquals_String_double_double_double(jrt.Str(name)+", ball 2", second, r.Median(2), 15)
	jrt.Assert_assertEquals_String_double_double_double(jrt.Str(name)+", ball 3", third, r.Median(3), 20)
}

func (fbt *FlywheelBurstTest) CellGeometryMatchesTheTool() {
	g := robot.NewCellGeometry()
	exit := robot.CellGeometry_aimZ() - 48.58
	jrt.Assert_assertTrue_boolean(g.Update(59.25, 56.53, false, 59.25, 20, exit, 72))
	jrt.Assert_assertEquals_double_double_double(0.0576, g.Slow, 0.001)
	jrt.Assert_assertEquals_double_double_double(0.0425, g.Fast, 0.001)
	jrt.Assert_assertEquals_double_double_double(216.90, g.AimSpeed, 0.1)
	jrt.Assert_assertTrue_boolean(g.Update(59.25, 87.47, true, 59.25, 130, exit, 72))
	jrt.Assert_assertEquals_double_double_double(0.0534, g.Slow, 0.001)
	jrt.Assert_assertEquals_double_double_double(0.0399, g.Fast, 0.001)
	jrt.Assert_assertTrue_boolean(g.Update(59.25, 87.47, true, 30, 110, exit, 72))
	jrt.Assert_assertEquals_double_double_double(0.0700, g.Slow, 0.001)
	jrt.Assert_assertEquals_double_double_double(0.0370, g.Fast, 0.001)
	jrt.Assert_assertEquals_double_double_double(52, g.ApproachDegrees, 1)
	// too close for a 72 deg arc
	g.Update(59.25, 56.53, false, 59.25, 45, exit, 72)
	jrt.Assert_assertTrue_boolean(g.Slow != g.Slow)
}

func runFlywheelBurstTest(t *testing.T, name string, test func(*FlywheelBurstTest)) {
	t.Helper()
	jrt.RunTest(t, "FlywheelBurstTest."+name, func(r *jrt.TestRun) {
		c := NewFlywheelBurstTest()
		r.Test(func() { test(c) })
	})
}

func TestFlywheelBurstTest_oldSystemMissesLikeTheVideo(t *testing.T) {
	runFlywheelBurstTest(t, "oldSystemMissesLikeTheVideo", (*FlywheelBurstTest).OldSystemMissesLikeTheVideo)
}

func TestFlywheelBurstTest_cellGeometryMatchesTheTool(t *testing.T) {
	runFlywheelBurstTest(t, "cellGeometryMatchesTheTool", (*FlywheelBurstTest).CellGeometryMatchesTheTool)
}

func TestFlywheelBurstTest_theSimShowsTheSlowLaterBallsOfJune12(t *testing.T) {
	runFlywheelBurstTest(t, "theSimShowsTheSlowLaterBallsOfJune12", (*FlywheelBurstTest).TheSimShowsTheSlowLaterBallsOfJune12)
}

func TestFlywheelBurstTest_report(t *testing.T) {
	runFlywheelBurstTest(t, "report", (*FlywheelBurstTest).Report)
}

func TestFlywheelBurstTest_shtTunerDoesNoHarmOnTheRealWheel(t *testing.T) {
	runFlywheelBurstTest(t, "shtTunerDoesNoHarmOnTheRealWheel", (*FlywheelBurstTest).ShtTunerDoesNoHarmOnTheRealWheel)
}

func TestFlywheelBurstTest_shtTunerFixesABadModelInOneSession(t *testing.T) {
	runFlywheelBurstTest(t, "shtTunerFixesABadModelInOneSession", (*FlywheelBurstTest).ShtTunerFixesABadModelInOneSession)
}

func TestFlywheelBurstTest_contactSpeedIsWhatTheBallGets(t *testing.T) {
	runFlywheelBurstTest(t, "contactSpeedIsWhatTheBallGets", (*FlywheelBurstTest).ContactSpeedIsWhatTheBallGets)
}
