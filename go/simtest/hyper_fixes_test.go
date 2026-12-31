package simtest

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

func hyperTuner() *robot.HyperTune {
	c := FlywheelBursts_copyCoefficients()
	return robot.NewHyperTune(c, robot.FlywheelConstants_FLYWHEEL_OBSERVER_GAIN, robot.FlywheelConstants_FLYWHEEL_OBSERVER_LAG, robot.FlywheelConstants_FLYWHEEL_ACCEL_PER_VOLT, robot.FlywheelConstants_FLYWHEEL_OBSERVER_LOAD_GAIN)
}

// a kept change starts the next knob's trial at once, and that untested value was saved as kept too (20280515-132032: kp_close 0.108 saved at
// t 110, rejected at t 234). gains.csv, findings.md, the next SHT and tune-loop all read it
func TestFixedBugTest_theShtSavesOnlyWhatItKept(t *testing.T) {
	promise(t, "FixedBugTest.theShtSavesOnlyWhatItKept", func() {
		rnd := jrt.NewRandom(3)
		h := hyperTuner()
		for _, o := range h.Tuners() {
			kept := map[string]float64{}
			for _, k := range o.Knobs {
				kept[k.Name] = k.Value
			}
			first := o.Knobs[0]
			from, step := first.Value, first.Step
			//the first knob is better the higher it is, the others do nothing
			for range 200 {
				done := o.Submit(100 * math.Exp(-0.1*(o.Value(first.Name)-from)/step) * (1 + 0.01*rnd.NextGaussian()))
				if done && o.Last.Kept {
					kept[o.Last.Knob] = o.Last.To
				}
				for _, k := range o.Knobs {
					must(o.Kept(k) == kept[k.Name], "%s: %s %.4g goes into the file, what it kept is %.4g", o.Name, k.Name, o.Kept(k), kept[k.Name])
				}
			}
			must(o.Keeps > 0, "%s never kept anything: nothing was checked", o.Name)
			for _, k := range o.Knobs {
				row := "| " + k.Name + " | " + jrt.String_format_Locale_String_Array(jrt.Locale_US, "%.5g", kept[k.Name]) + " |"
				must(strings.Contains(h.Markdown_String_double("s", 1), row), "findings.md has no %q", row)
			}
		}
	})
}

// what the SHT turns has to change the shots or the holding: observer_load_gain and kp_far didn't any more, half of the stability trials
func TestFixedBugTest_everyFlywheelKnobOfTheShtDoesSomething(t *testing.T) {
	promise(t, "FixedBugTest.everyFlywheelKnobOfTheShtDoesSomething", func() {
		play := func(free bool, name string, value float64) (sum float64) {
			c := FlywheelBurstTest_base(true, true)
			c.Seconds, c.Balls, c.Seed = 60, 4, 5
			if free {
				c.F0, c.F1, c.F2 = 0.3, 0.4, 0.2
			}
			tune := hyperTuner().Flywheel
			r := FlywheelBursts_run_Config_Tweak_Hook(c, func(f *robot.Flywheel, g *robot.FeedGate) {
				if free {
					m := robot.FlywheelModel_fromConstants()
					m.F0, m.F1, m.F2 = c.F0, c.F1, c.F2
					f.SetModel(m)
				}
				for _, o := range []*robot.OnlineTuner{tune.Stability, tune.Shots} {
					for _, k := range o.Knobs {
						if k.Name == name {
							k.Value = value
						}
					}
				}
				tune.Apply(f, f.GetCoefficients())
			}, nil)
			for b := range r.Balls.All() {
				sum += b.Error * math.Sqrt(b.Time)
			}
			return sum + 1000*r.SteadyRms()
		}
		tune := hyperTuner().Flywheel
		for _, wheel := range wheelsToTry {
			for _, o := range []*robot.OnlineTuner{tune.Stability, tune.Shots} {
				for _, k := range o.Knobs {
					must(play(wheel.free, k.Name, k.Min) != play(wheel.free, k.Name, k.Max), "%s, %s wheel: %.4g and %.4g give the same balls to the last digit", k.Name, wheel.name, k.Min, k.Max)
				}
			}
		}
	})
}

// the gate shuts after every ball on purpose, so its waiting counts per ball: 4 balls aren't worse than 1 because they take 4 times as long
func TestFixedBugTest_aFullerBurstIsNotAWorseOne(t *testing.T) {
	promise(t, "FixedBugTest.aFullerBurstIsNotAWorseOne", func() {
		cost := func(balls int, waitPerBall float64) float64 {
			h := hyperTuner().Flywheel
			held, hit := 0.0, 0
			for now := 0.0; now < 6; now += 0.02 {
				h.Held(held)
				h.Update_double_double_double_boolean(now, 1450, 1450, now > 1 && now < 1.2+0.4*float64(balls))
				if hit < balls && now > 1.3+0.4*float64(hit) {
					hit++
					held += waitPerBall
					h.Contact(-20, 60, 40)
				}
			}
			must(h.Bursts == 1, "%d bursts", h.Bursts)
			return h.LastShotCost
		}
		one, four := cost(1, 0.2), cost(4, 0.2)
		must(math.Abs(one-four) < 0.05*one, "the same shots and wait a ball: 1 ball costs %.1f, 4 cost %.1f", one, four)
		must(cost(4, 0.4) > four+5, "waiting twice as long a ball costs nothing")
	})
}

// gains from before a new wheel or turret run aren't what this robot needs
func TestFixedBugTest_theShtStartsOverAfterANewAutotune(t *testing.T) {
	wheel, turret := robot.TunedConstants_FLYWHEEL_AUTOTUNE, robot.TunedConstants_TURRET_AUTOTUNE
	promiseThen(t, "FixedBugTest.theShtStartsOverAfterANewAutotune", func() {
		saved := robot.HyperTune_startedFrom()
		must(robot.HyperTune_startedFrom() == saved, "the same code has to go on from it")
		robot.TunedConstants_FLYWHEEL_AUTOTUNE = "20280701-101010"
		must(robot.HyperTune_startedFrom() != saved, "a new Flywheel Autotuner run")
		robot.TunedConstants_FLYWHEEL_AUTOTUNE = wheel
		robot.TunedConstants_TURRET_AUTOTUNE = "20280701-101010"
		must(robot.HyperTune_startedFrom() != saved, "a new Turret Autotuner run")
	}, func() {
		robot.TunedConstants_FLYWHEEL_AUTOTUNE, robot.TunedConstants_TURRET_AUTOTUNE = wheel, turret
	})
}

// the observer says how fast each ball was. With its own numbers on trial it judged itself: lag 0 scored 22 better while the same balls went
// in, and burst_lift wins on the wheel what it loses at the CELL when the table is a bit fast
func TestFixedBugTest_theShtTriesOnlyWhatItCanJudge(t *testing.T) {
	promise(t, "FixedBugTest.theShtTriesOnlyWhatItCanJudge", func() {
		rnd := jrt.NewRandom(6)
		o := hyperTuner().Flywheel.Shots
		was := map[string]float64{}
		for _, k := range o.Knobs {
			was[k.Name] = k.Value
		}
		for range 2000 {
			o.Submit(80 * math.Exp(0.5*rnd.NextGaussian()))
			for _, k := range o.Knobs {
				must(k.Name == "kp_close" || k.Value == was[k.Name], "%s was tried", k.Name)
			}
		}
		must(o.Trials > 50 && o.Value("kp_close") > 0, "%d trials of kp_close", o.Trials)
	})
}

func TestFixedBugTest_aTunerWithNothingToTryStandsStill(t *testing.T) {
	promise(t, "FixedBugTest.aTunerWithNothingToTryStandsStill", func() {
		for _, paired := range []bool{true, false} {
			o := robot.NewOnlineTuner("fixed", 2, robot.NewOnlineTuner_Knob("a", 1, 0, 2, 0.5, 0.1).Fixed(), robot.NewOnlineTuner_Knob("b", 1, 0, 2, 0.5, 0.1).Fixed())
			o.Paired = paired
			for i := range 100 {
				must(!o.Submit(float64(10+i%7)) && o.Trials == 0 && o.Value("a") == 1 && o.Value("b") == 1, "it tried something")
			}
		}
	})
}

// whole sessions in the Sim, 5 min of bursts each: a kp_close at a third of the code's is found and repaired, the code's own isn't ruined
func TestFixedBugTest_aShtSessionHelps(t *testing.T) {
	promise(t, "FixedBugTest.aShtSessionHelps", func() {
		const n = 24
		for _, c := range []struct {
			free          bool
			factor, least float64
		}{{true, 0.3, 8}, {true, 1, 1}, {false, 0.3, 2.5}, {false, 1, -0.5}} {
			gain := 0.0
			for _, x := range atOnce(n, func(i int32) [6]float64 {
				return hyperSession(int64(31000+i), c.free, c.factor, 5, 900, hyperWorlds[0].change)
			}) {
				gain += (x[1] - x[0]) / n
			}
			jrt.System_out.Println_String(fmt.Sprintf("free %v, kp_close x%.1f: %+.1f points more in after 5 min of SHT", c.free, c.factor, gain))
			must(gain >= c.least, "free wheel %v, kp_close x%.1f: %+.1f points more balls in after it, %.1f wanted", c.free, c.factor, gain, c.least)
		}
	})
}

func TestFixedBugTest_theShtSaysWhatItCannotDo(t *testing.T) {
	promise(t, "FixedBugTest.theShtSaysWhatItCannotDo", func() {
		h := hyperTuner()
		text := h.Markdown_String_double("s", 1)
		for _, want := range []string{"0 of 60 bursts, too few to trust", "only kp_close is tuned here", "Flywheel Autotuner", "| observer_lag | ", "not tuned here"} {
			must(strings.Contains(text, want), "findings.md doesn't say %q:\n%s", want, text)
		}
		rnd := jrt.NewRandom(2)
		for range 200 {
			h.Flywheel.Shots.Submit(80 * math.Exp(0.5*rnd.NextGaussian()))
		}
		must(h.Flywheel.Shots.Smallest() > 0.15, "bursts that differ by half, and it says it sees %.0f%%", 100*h.Flywheel.Shots.Smallest())
	})
}
