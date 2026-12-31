package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// 4-ball bursts on sudoxE's measured wheel and feed: the gate that waits for the dip against the one that didn't. Seeds 701-705
// weren't used to pick its numbers
type FeedGateTest struct {
	Wait bool
}

func NewFeedGateTest() *FeedGateTest {
	return &FeedGateTest{Wait: robot.FlywheelConstants_FEED_GATE_WAIT_FOR_DIP}
}

type FeedGateTest_Change = func(c *FlywheelBursts_Config)

func (fgt *FeedGateTest) Restore() {
	robot.FlywheelConstants_FEED_GATE_WAIT_FOR_DIP = fgt.Wait
}

// misses / balls, balls in / balls asked for, trigger seconds a ball, balls out / asked, seconds an auto's shot takes
func FeedGateTest_play(gate, waitForDip bool, change FeedGateTest_Change) []float64 {
	robot.FlywheelConstants_FEED_GATE_WAIT_FOR_DIP = waitForDip
	out, misses, trigger, asked, shots := 0.0, 0.0, 0.0, 0.0, 0.0
	for _, r := range atOnce(5, func(i int32) *FlywheelBursts_Result {
		c := NewFlywheelBursts_Config()
		c.Gate = gate
		c.Balls = 4
		c.Seconds = 240
		c.Seed = int64(701 + i)
		change(c)
		return FlywheelBursts_run_Config_Tweak_Hook(c, func(f *robot.Flywheel, g *robot.FeedGate) {
			g.MaxHold = robot.FlywheelConstants_FEED_GATE_MAX_HOLD_SECONDS
		}, nil)
	}) {
		out += float64(r.Balls.Size())
		misses += float64(r.Misses())
		trigger += r.TriggerSeconds
		asked += float64(4 * r.Bursts)
		shots += r.ShotSeconds
	}
	return []float64{misses / out, (out - misses) / asked, trigger / out, out / asked, 4 * shots / asked}
}

var (
	FeedGateTest_NAMES   = []string{"as measured", "past the blocker 0.06 s", "past the blocker 0.18 s", "reopens 0.14 s", "reopens 0.30 s", "first ball 0.42 s", "10 V", "balls +37%", "accel -27%", "loops 50 ms", "balls scatter 14"}
	FeedGateTest_CHANGES = []FeedGateTest_Change{
		func(c *FlywheelBursts_Config) {},
		func(c *FlywheelBursts_Config) { c.Commit = 0.06 },
		func(c *FlywheelBursts_Config) { c.Commit = 0.18 },
		func(c *FlywheelBursts_Config) { c.ReopenContact = 0.14 },
		func(c *FlywheelBursts_Config) { c.ReopenContact = 0.30 },
		func(c *FlywheelBursts_Config) { c.FirstContact = 0.42 },
		func(c *FlywheelBursts_Config) {
			c.StartVolts = 10.3
			c.EndVolts = 9.6
		},
		func(c *FlywheelBursts_Config) { c.BallDrop *= 1.37 },
		func(c *FlywheelBursts_Config) { c.Accel *= 0.73 },
		func(c *FlywheelBursts_Config) { c.LoopMedian = 0.05 },
		func(c *FlywheelBursts_Config) { c.BallSpread = 14 },
	}
)

func (fgt *FeedGateTest) WaitingForTheDipPutsMoreBallsIn() {
	worse := jrt.NewStringBuilder()
	for k := range FeedGateTest_NAMES {
		free := FeedGateTest_play(false, false, FeedGateTest_CHANGES[k])
		old := FeedGateTest_play(true, false, FeedGateTest_CHANGES[k])
		now := FeedGateTest_play(true, true, FeedGateTest_CHANGES[k])
		line := jrt.String_format_String_Array("%-24s miss %.1f%% free, %.1f%% old, %.1f%% now | in of asked %.1f / %.1f / %.1f%% | s a ball %.2f / %.2f / %.2f", FeedGateTest_NAMES[k], 100*free[0], 100*old[0], 100*now[0], 100*free[1], 100*old[1], 100*now[1], free[2], old[2], now[2])
		jrt.System_out.Println_String("GATE " + line)
		if !(now[0] < old[0]) || !(now[1] > old[1]) {
			worse.Append_String(line).Append_char('\n')
		}
		if k == 0 {
			jrt.Assert_assertTrue_String_boolean(line, now[0] < 0.7*old[0] && now[2] < 0.5)
		}
	}
	jrt.Assert_assertTrue_String_boolean(worse.ToString(), worse.Length() == 0)
}

// AthletechRobot.shoot ends a shot after SHOT_FEED_SECONDS (1.5, 2 Tips) with the blocker open, or FEED_GATE_AUTO_EXTRA_SECONDS past it.
// A ball left inside plus the next 4 is a G407 foul. Autos run the waiting gate too since 2026-12-29
func (fgt *FeedGateTest) AnAutosShotGetsTheBallsOut() {
	feed := 1.5
	shot := func(c *FlywheelBursts_Config) {
		c.OpenSeconds = feed
		c.Press = feed + robot.FlywheelConstants_FEED_GATE_AUTO_EXTRA_SECONDS
	}
	old := FeedGateTest_play(true, false, shot)
	now := FeedGateTest_play(true, true, shot)
	jrt.System_out.Println_String(jrt.String_format_String_Array("GATE auto shot: out %.1f%% old, %.1f%% now, in %.1f%% / %.1f%%, %.2f / %.2f s", 100*old[3], 100*now[3], 100*old[1], 100*now[1], old[4], now[4]))
	jrt.Assert_assertTrue_String_boolean("in "+jrt.Str_double(now[1])+" old "+jrt.Str_double(old[1]), now[1] > old[1])
	jrt.Assert_assertTrue_String_boolean("out "+jrt.Str_double(now[3]), now[3] >= 0.99)
	jrt.Assert_assertTrue_String_boolean("seconds "+jrt.Str_double(now[4]), now[4] < 2.5)
}

func runFeedGateTest(t *testing.T, name string, test func(*FeedGateTest)) {
	t.Helper()
	jrt.RunTest(t, "FeedGateTest."+name, func(r *jrt.TestRun) {
		c := NewFeedGateTest()
		r.After(c.Restore)
		r.Test(func() { test(c) })
	})
}

func TestFeedGateTest_waitingForTheDipPutsMoreBallsIn(t *testing.T) {
	runFeedGateTest(t, "waitingForTheDipPutsMoreBallsIn", (*FeedGateTest).WaitingForTheDipPutsMoreBallsIn)
}

func TestFeedGateTest_anAutosShotGetsTheBallsOut(t *testing.T) {
	runFeedGateTest(t, "anAutosShotGetsTheBallsOut", (*FeedGateTest).AnAutosShotGetsTheBallsOut)
}
