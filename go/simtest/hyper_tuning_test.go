package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

type HyperTuningTest struct{}

func NewHyperTuningTest() *HyperTuningTest { return &HyperTuningTest{} }

func (htt *HyperTuningTest) OnlineTunerFindsTheBottomThroughNoise() {
	rnd := jrt.NewRandom(1)
	t := robot.NewOnlineTuner("bowl", 3, robot.NewOnlineTuner_Knob("a", 0, -5, 5, 1, 0.05), robot.NewOnlineTuner_Knob("b", 0, -5, 5, 1, 0.05))
	for range 600 {
		a, b := t.Value("a"), t.Value("b")
		cost := 1 + (a-3)*(a-3) + 2*(b+1)*(b+1)
		t.Submit(cost * (1 + 0.05*rnd.NextGaussian()))
		jrt.Assert_assertTrue_boolean(a >= -5 && a <= 5 && b >= -5 && b <= 5)
	}
	jrt.Assert_assertEquals_double_double_double(3, t.Value("a"), 0.6)
	jrt.Assert_assertEquals_double_double_double(-1, t.Value("b"), 0.5)
	jrt.Assert_assertTrue_boolean(t.Baseline < 0.5*t.FirstBaseline)
}

func (htt *HyperTuningTest) OnlineTunerDoesNotChaseNoise() {
	rnd := jrt.NewRandom(2)
	t := robot.NewOnlineTuner("flat", 3, robot.NewOnlineTuner_Knob("a", 1, 0, 2, 0.2, 0.01))
	for range 300 {
		t.Submit(10 * (1 + 0.01*rnd.NextGaussian()))
	}
	jrt.Assert_assertEquals_double_double_double(1, t.Value("a"), 0.25)
}

func (htt *HyperTuningTest) FlywheelTunerScoresBurstsAndSteadyWindows() {
	small := HyperTuningTest_burstCost(50)
	big := HyperTuningTest_burstCost(120)
	jrt.Assert_assertTrue_String_boolean("small dip "+jrt.Str_double(small)+" big dip "+jrt.Str_double(big), big > small && small > 0)
}

func HyperTuningTest_tuner() *robot.HyperTune_FlywheelTune {
	c := robot.FlywheelConstants_FLYWHEEL_PIDVS_COEFFICIENTS
	copy_ := robot.NewFlywheelPIDVSCoefficients(c.KpFar, c.KpClose, c.KiFar, c.KiClose, c.Kd, c.Kv, c.Ks, c.KsSignWidth, c.ISwitch, c.PSwitch, c.KISmash, c.MinP, c.MaxP, c.MinI, c.MaxI, c.MinD, c.MaxD)
	return robot.NewHyperTune_FlywheelTune(copy_, 0.35, 0.035, 165, 0.0005)
}

func HyperTuningTest_burstCost(dip float64) float64 {
	h := HyperTuningTest_run([]float64{10.2, 10.5, 10.8, 11.1}, []float64{dip, dip, dip, dip}, 10, 11.2, 0, 3)
	jrt.Assert_assertTrue_String_boolean("steady windows scored", !(h.LastSteadyCost != h.LastSteadyCost))
	jrt.Assert_assertEquals_long_long(1, int64(h.Bursts))
	jrt.Assert_assertEquals_long_long(4, int64(h.Balls))
	return h.LastShotCost
}

// balls hit at ballTimes and pull the wheel down over `spread` loops; after the feed the wheel can overshoot by `overshoot`
func HyperTuningTest_run(ballTimes, dips []float64, feedFrom, feedTo, overshoot float64, spread int32) *robot.HyperTune_FlywheelTune {
	h := HyperTuningTest_tuner()
	rnd := jrt.NewRandom(4)
	v, t, pull := 1450.0, 0.0, 0.0
	var left int32
	for k := int32(0); k < 1000; k, t = k+1, t+0.02 {
		feeding := t > feedFrom && t < feedTo
		for b := range ballTimes {
			if math.Abs(t-ballTimes[b]) < 0.01 {
				pull = dips[b] / float64(spread)
				left = spread
			}
		}
		if left > 0 {
			v -= pull
			left--
		} else {
			aim := 1450 + either(t > feedTo+0.4 && t < feedTo+0.7, overshoot, 0)
			v += (aim - v) * 0.15
		}
		h.Update_double_double_double_boolean(t, 1450, v+2*rnd.NextGaussian(), feeding)
	}
	return h
}

func (htt *HyperTuningTest) FlywheelTunerCountsEachBallOnceEvenLateOrSlow() {
	// a slow dip over 4 loops is one ball, and one landing 0.5 s after the blocker closed still counts
	h := HyperTuningTest_run([]float64{10.2, 11.7}, []float64{90, 90}, 10, 11.2, 0, 4)
	jrt.Assert_assertEquals_long_long(2, int64(h.Balls))
	jrt.Assert_assertEquals_long_long(1, int64(h.Bursts))
}

func (htt *HyperTuningTest) FlywheelTunerIgnoresOvershootAndScoresIt() {
	// settling down from an overshoot is not a ball, but the overshoot just after the burst costs
	calm := HyperTuningTest_run([]float64{10.2}, []float64{90}, 10, 10.4, 0, 2)
	over := HyperTuningTest_run([]float64{10.2}, []float64{90}, 10, 10.4, 60, 2)
	jrt.Assert_assertEquals_long_long(1, int64(over.Balls))
	jrt.Assert_assertTrue_String_boolean("overshoot "+jrt.Str_double(over.LastShotCost)+" vs calm "+jrt.Str_double(calm.LastShotCost), over.LastShotCost > calm.LastShotCost+10)
	jrt.Assert_assertTrue_String_boolean("overshoot "+jrt.Str_double(over.LastOvershoot), over.LastOvershoot > 30)
}

func (htt *HyperTuningTest) FlywheelTunerWeighsLaterBallsMore() {
	// the same slow-to-recover ball costs more as the third of a burst than as the first
	first := HyperTuningTest_run([]float64{10.2, 10.6, 11.0}, []float64{160, 60, 60}, 10, 11.2, 0, 2)
	third := HyperTuningTest_run([]float64{10.2, 10.6, 11.0}, []float64{60, 60, 160}, 10, 11.2, 0, 2)
	jrt.Assert_assertEquals_long_long(3, int64(first.Balls))
	jrt.Assert_assertEquals_long_long(3, int64(third.Balls))
	jrt.Assert_assertTrue_String_boolean("third "+jrt.Str_double(third.LastShotCost)+" vs first "+jrt.Str_double(first.LastShotCost), third.LastShotCost > first.LastShotCost)
}

// a knob that does nothing: noise alone used to get ~37% of trials kept at 15% noise (each keep also took the lucky low cost as the
// new baseline); now it measures longer when noisy and keeps under 15%
func (htt *HyperTuningTest) OnlineTunerSamplesMoreWhenNoisyAndRarelyKeepsNoise() {
	clean := HyperTuningTest_flat(0.002)
	noisy := HyperTuningTest_flat(0.15)
	cleanSamples, noisySamples := float64(clean[0])/float64(clean[1]), float64(noisy[0])/float64(noisy[1])
	jrt.Assert_assertTrue_String_boolean("samples clean "+jrt.Str_double(cleanSamples)+" noisy "+jrt.Str_double(noisySamples), noisySamples > cleanSamples+1)
	jrt.Assert_assertTrue_String_boolean("kept "+jrt.Str_int(noisy[2])+" of "+jrt.Str_int(noisy[1]), float64(noisy[2]) < 0.15*float64(noisy[1]))
}

// {submits, trials, keeps} on a cost no knob changes
func HyperTuningTest_flat(noise float64) []int32 {
	rnd := jrt.NewRandom(5)
	t := robot.NewOnlineTuner("flat", 2, robot.NewOnlineTuner_Knob("a", 1, 0, 2, 0.2, 0.01))
	var submits int32
	for t.Trials < 400 {
		t.Submit(10 * (1 + noise*rnd.NextGaussian()))
		submits++
	}
	return []int32{submits, t.Trials, t.Keeps}
}

// the real 2028-05-13 TeleOp, when its log is pulled: the tuner finds the balls bb shot-video finds (64)
func (htt *HyperTuningTest) FlywheelTunerFindsTheBallsInARealMatchLog() {
	run := jrt.NewFile_String("../logs/RobotLog/20280513-230945-RedTeleOp")
	jrt.Assume_assumeTrue_boolean(jrt.NewFile_File_String(run, "frames.bin").IsFile() || jrt.NewFile_File_String(run, "frames.bin.gz").IsFile())
	names := jrt.NewArrayList[string]()
	lines := jrt.Files_readAllLines(jrt.NewFile_File_String(run, "channels.tsv").ToPath(), jrt.StandardCharsets_UTF_8)
	for line := range jrt.List_subList(lines, 1, lines.Size()).All() {
		p := jrt.String_split_String(line, "\t")
		names.Add(jrt.Str(p[1]) + "." + jrt.Str(p[2]))
	}
	n := names.Size()
	time := jrt.List_indexOf(names, "time.t")
	target := jrt.List_indexOf(names, "flywheel.target")
	velocity, clear_ := jrt.List_indexOf(names, "flywheel.velocity"), jrt.List_indexOf(names, "blocker.clear")
	data := jrt.ByteBuffer_wrap(sim.Csv_readBytes(jrt.NewFile_File_String(run, "frames.bin").ToPath())).Order(jrt.ByteOrder_LITTLE_ENDIAN)
	h := HyperTuningTest_tuner()
	for row := int32(0); (row+1)*n*8 <= data.Capacity(); row++ {
		at := row * n * 8
		h.Update_double_double_double_boolean(data.GetDouble(at+8*time), data.GetDouble(at+8*target), data.GetDouble(at+8*velocity), data.GetDouble(at+8*clear_) == 1)
	}
	jrt.Assert_assertTrue_String_boolean("balls "+jrt.Str_int(h.Balls)+" bursts "+jrt.Str_int(h.Bursts), jrt.Math_abs_int(h.Balls-64) <= 6 && h.Bursts > 25)
}

// the battery running down makes every later sample cheaper (or dearer): judged against an old baseline that drift looks like a
// better knob; paired trials see the same drift on both halves
func (htt *HyperTuningTest) PairedTrialsDoNotKeepDrift() {
	paired := HyperTuningTest_driftKeeps(true)
	plain := HyperTuningTest_driftKeeps(false)
	jrt.Assert_assertTrue_String_boolean("paired kept "+jrt.Str_int(paired)+", plain "+jrt.Str_int(plain), paired <= 2 && plain > paired+3)
}

func HyperTuningTest_driftKeeps(paired bool) int32 {
	rnd := jrt.NewRandom(7)
	t := robot.NewOnlineTuner("drift", 2, robot.NewOnlineTuner_Knob("a", 1, 0, 2, 0.2, 0.01), robot.NewOnlineTuner_Knob("b", 1, 0, 2, 0.2, 0.01))
	t.Paired = paired
	for k := range int32(400) {
		t.Submit(20 - 0.03*float64(k) + 0.3*rnd.NextGaussian())
	}
	return t.Keeps
}

// balls the observer saw: one at the edge of its window costs far more than a centered one, and one past it is counted
func (htt *HyperTuningTest) FlywheelTunerScoresContactsAgainstTheirWindows() {
	centered := HyperTuningTest_contactCost(5)
	edge := HyperTuningTest_contactCost(-55)
	jrt.Assert_assertTrue_String_boolean("centered "+jrt.Str_double(centered)+" edge "+jrt.Str_double(edge), edge > 5*centered)
	h := HyperTuningTest_tuner()
	HyperTuningTest_contactBurst(h, -80)
	jrt.Assert_assertEquals_long_long(1, int64(h.Outside))
}

func HyperTuningTest_contactCost(error_ float64) float64 {
	h := HyperTuningTest_tuner()
	HyperTuningTest_contactBurst(h, error_)
	jrt.Assert_assertEquals_long_long(1, int64(h.Bursts))
	return h.LastShotCost
}

func HyperTuningTest_contactBurst(h *robot.HyperTune_FlywheelTune, error_ float64) {
	for t := 0.0; t < 4; t += 0.02 {
		feeding := t > 1 && t < 1.4
		h.Update_double_double_double_boolean(t, 1450, 1450, feeding)
		if math.Abs(t-1.3) < 0.01 {
			h.Contact(error_, 60, 40)
		}
	}
}

func (htt *HyperTuningTest) FindingsCallOutAPinnedKnob() {
	c := robot.FlywheelConstants_FLYWHEEL_PIDVS_COEFFICIENTS
	f := robot.NewHyperTune_FlywheelTune(c, 0.35, 0.035, 165, 0.0005)
	lag := f.Shots.Knob("observer_lag")
	lag.Value = lag.Max
	lag.Kept = 3
	lag.AtBound = 2
	md := robot.HyperTune_markdown_String_double_FlywheelTune_TurretTune_Ledger("test", 60, f, robot.NewHyperTune_TurretTune(), nil)
	jrt.Assert_assertTrue_String_boolean(md, jrt.String_contains(md, "observer_lag wants past its top"))
	jrt.Assert_assertTrue_String_boolean(md, jrt.String_contains(md, "loop order"))
}

// a shaky hold costs more than a still one, shaking while a shot is fed costs more again, and moving aims are scored apart
func (htt *HyperTuningTest) TurretTunerScoresHoldAndTrack() {
	still := HyperTuningTest_holdCost(0, false)
	shaky := HyperTuningTest_holdCost(3, false)
	shakyFeeding := HyperTuningTest_holdCost(3, true)
	jrt.Assert_assertTrue_String_boolean("still "+jrt.Str_double(still)+" shaky "+jrt.Str_double(shaky), shaky > 2*still)
	jrt.Assert_assertTrue_String_boolean("feeding counts more: "+jrt.Str_double(shakyFeeding)+" vs "+jrt.Str_double(shaky), shakyFeeding > shaky)
	h := robot.NewHyperTune_TurretTune()
	for k := range int32(200) {
		h.Update(float64(k)*0.02, 0.02, float64(20*k)*0.02, float64(20*k)*0.02-1.5, 20, 1, false)
	}
	jrt.Assert_assertEquals_double_double_double(1.5, h.LastTrackCost, 1e-6)
}

func HyperTuningTest_holdCost(shake float64, feeding bool) float64 {
	h := robot.NewHyperTune_TurretTune()
	for k := range int32(300) {
		t := float64(k) * 0.02
		pos := 0.4 + shake*jrt.Math_sin(2*jrt.Math_PI*4*t)
		h.Update(t, 0.02, 0, pos, 0, jrt.Math_cos(2*jrt.Math_PI*4*t), feeding && t > 1)
	}
	return h.LastHoldCost
}

func (htt *HyperTuningTest) LedgerTracksEveryBallAndBurst() {
	l := robot.NewHyperTune_Ledger()
	l.Target = 1450
	l.Raw = 1450
	l.WindowBelow = 50
	l.WindowAbove = 30
	l.Distance = 50
	balls, bursts := int32(0), int32(0)
	contacts := []float64{1.20, 1.45, 1.70}
	lastBurstBalls, lastDip, lastRecovery := -1.0, jrt.Double_NaN, jrt.Double_NaN
	var next int32
	for t := 0.0; t < 4; t += 0.02 {
		l.Now = t
		l.ShootTrigger = float64(either[int32](t >= 1 && t < 2, 1, 0))
		l.Feeding = t >= 1.05 && t < 1.9
		if next < int32(len(contacts)) && t >= contacts[next] {
			l.Contacts++
			l.ContactError = float64(either[int32](next == 0, -10, -70))
			l.TurretErrorDeg = float64(either[int32](next == 2, 20, 1))
			next++
		}
		since := 99.0
		if next > 0 {
			since = t - contacts[next-1]
		}
		if since < 0.08 {
			l.Raw = 1450 - 90*since/0.08
		} else if since < 0.2 {
			l.Raw = 1360 + 90*(since-0.08)/0.12
		} else {
			l.Raw = 1450
		}
		ready := l.Update()
		if ready&1 != 0 {
			balls++
			lastDip = l.DoneBallRow[9]
			lastRecovery = l.DoneBallRow[10]
		}
		if ready&2 != 0 {
			bursts++
			lastBurstBalls = l.BurstRow[4]
		}
	}
	jrt.Assert_assertEquals_long_long(3, int64(balls))
	jrt.Assert_assertEquals_long_long(1, int64(bursts))
	jrt.Assert_assertEquals_double_double_double(3, lastBurstBalls, 0)
	jrt.Assert_assertEquals_long_long(1, int64(l.PredictedIn))
	jrt.Assert_assertEquals_long_long(1, int64(l.AimLimited))
	jrt.Assert_assertEquals_long_long(2, int64(l.SpeedLimited))
	jrt.Assert_assertTrue_String_boolean("dip "+jrt.Str_double(lastDip), lastDip > 60 && lastDip < 100)
	jrt.Assert_assertTrue_String_boolean("recovery "+jrt.Str_double(lastRecovery), lastRecovery > 0.1 && lastRecovery < 0.4)
}

func runHyperTuningTest(t *testing.T, name string, test func(*HyperTuningTest)) {
	t.Helper()
	jrt.RunTest(t, "HyperTuningTest."+name, func(r *jrt.TestRun) {
		c := NewHyperTuningTest()
		r.Test(func() { test(c) })
	})
}

func TestHyperTuningTest_onlineTunerFindsTheBottomThroughNoise(t *testing.T) {
	runHyperTuningTest(t, "onlineTunerFindsTheBottomThroughNoise", (*HyperTuningTest).OnlineTunerFindsTheBottomThroughNoise)
}

func TestHyperTuningTest_pairedTrialsDoNotKeepDrift(t *testing.T) {
	runHyperTuningTest(t, "pairedTrialsDoNotKeepDrift", (*HyperTuningTest).PairedTrialsDoNotKeepDrift)
}

func TestHyperTuningTest_flywheelTunerIgnoresOvershootAndScoresIt(t *testing.T) {
	runHyperTuningTest(t, "flywheelTunerIgnoresOvershootAndScoresIt", (*HyperTuningTest).FlywheelTunerIgnoresOvershootAndScoresIt)
}

func TestHyperTuningTest_onlineTunerSamplesMoreWhenNoisyAndRarelyKeepsNoise(t *testing.T) {
	runHyperTuningTest(t, "onlineTunerSamplesMoreWhenNoisyAndRarelyKeepsNoise", (*HyperTuningTest).OnlineTunerSamplesMoreWhenNoisyAndRarelyKeepsNoise)
}

func TestHyperTuningTest_findingsCallOutAPinnedKnob(t *testing.T) {
	runHyperTuningTest(t, "findingsCallOutAPinnedKnob", (*HyperTuningTest).FindingsCallOutAPinnedKnob)
}

func TestHyperTuningTest_flywheelTunerScoresContactsAgainstTheirWindows(t *testing.T) {
	runHyperTuningTest(t, "flywheelTunerScoresContactsAgainstTheirWindows", (*HyperTuningTest).FlywheelTunerScoresContactsAgainstTheirWindows)
}

func TestHyperTuningTest_flywheelTunerFindsTheBallsInARealMatchLog(t *testing.T) {
	runHyperTuningTest(t, "flywheelTunerFindsTheBallsInARealMatchLog", (*HyperTuningTest).FlywheelTunerFindsTheBallsInARealMatchLog)
}

func TestHyperTuningTest_ledgerTracksEveryBallAndBurst(t *testing.T) {
	runHyperTuningTest(t, "ledgerTracksEveryBallAndBurst", (*HyperTuningTest).LedgerTracksEveryBallAndBurst)
}

func TestHyperTuningTest_flywheelTunerWeighsLaterBallsMore(t *testing.T) {
	runHyperTuningTest(t, "flywheelTunerWeighsLaterBallsMore", (*HyperTuningTest).FlywheelTunerWeighsLaterBallsMore)
}

func TestHyperTuningTest_turretTunerScoresHoldAndTrack(t *testing.T) {
	runHyperTuningTest(t, "turretTunerScoresHoldAndTrack", (*HyperTuningTest).TurretTunerScoresHoldAndTrack)
}

func TestHyperTuningTest_flywheelTunerCountsEachBallOnceEvenLateOrSlow(t *testing.T) {
	runHyperTuningTest(t, "flywheelTunerCountsEachBallOnceEvenLateOrSlow", (*HyperTuningTest).FlywheelTunerCountsEachBallOnceEvenLateOrSlow)
}

func TestHyperTuningTest_onlineTunerDoesNotChaseNoise(t *testing.T) {
	runHyperTuningTest(t, "onlineTunerDoesNotChaseNoise", (*HyperTuningTest).OnlineTunerDoesNotChaseNoise)
}

func TestHyperTuningTest_flywheelTunerScoresBurstsAndSteadyWindows(t *testing.T) {
	runHyperTuningTest(t, "flywheelTunerScoresBurstsAndSteadyWindows", (*HyperTuningTest).FlywheelTunerScoresBurstsAndSteadyWindows)
}
