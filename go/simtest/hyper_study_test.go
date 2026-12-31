package simtest

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// what a stretch of bursts really did, and what the SHT made of it
type hyperPlay struct {
	balls, misses, asked, trigger float64
	costs                         []float64
}

func (p *hyperPlay) in() float64 { return (p.balls - p.misses) / p.asked }

// the SHT's flywheel tuner on made bursts, tuning or with its values left alone
func hyperRun(c *FlywheelBursts_Config, free, tuning bool, change func(*robot.HyperTune_FlywheelTune)) (*hyperPlay, *robot.HyperTune_FlywheelTune) {
	if free {
		c.F0, c.F1, c.F2 = 0.3, 0.4, 0.2
	}
	var tune *robot.HyperTune_FlywheelTune
	var contacts, starved, bursts int32
	p := &hyperPlay{}
	r := FlywheelBursts_run_Config_Tweak_Hook(c, func(f *robot.Flywheel, g *robot.FeedGate) {
		g.MaxHold = robot.FlywheelConstants_FEED_GATE_MAX_HOLD_SECONDS
		if free {
			m := robot.FlywheelModel_fromConstants()
			m.F0, m.F1, m.F2 = c.F0, c.F1, c.F2
			f.SetModel(m)
		}
		tune = robot.NewHyperTune_FlywheelTune(f.GetCoefficients(), f.Observer.Gain, f.Observer.Lag, f.GetModel().AccelPerVolt, f.Observer.LoadGain)
		if change != nil {
			change(tune)
		}
		if !tuning {
			//values that stay
			for _, o := range []*robot.OnlineTuner{tune.Stability, tune.Shots} {
				for _, k := range o.Knobs {
					k.Fixed_ = true
				}
			}
		}
		tune.Apply(f, f.GetCoefficients())
	}, func(t float64, f *robot.Flywheel, g *robot.FeedGate, open bool) {
		tune.Held(g.HeldSeconds)
		tune.Update_double_double_double_double_boolean(t, f.GetTargetVelocity(), f.GetCurrentVelocity(), f.GetRawVelocity(), f.IsFeeding())
		if f.GetContacts() != contacts {
			contacts = f.GetContacts()
			tune.Contact(f.LastContactError, f.WindowBelow, f.WindowAbove)
		}
		if g.Starved != starved {
			starved = g.Starved
			tune.Starved()
		}
		if tune.Bursts != bursts {
			bursts = tune.Bursts
			p.costs = append(p.costs, tune.LastShotCost)
		}
		tune.Apply(f, f.GetCoefficients())
	})
	p.balls, p.misses, p.asked, p.trigger = float64(r.Balls.Size()), float64(r.Misses()), float64(r.Bursts)*c.Balls, r.TriggerSeconds
	return p, tune
}

func hyperWheel(seed int64, seconds float64) *FlywheelBursts_Config {
	c := FlywheelBurstTest_base(true, true)
	c.Balls, c.BurstsEvery, c.Seconds, c.Seed = 4, 5, seconds, seed
	return c
}

func mean(v []float64) (m, se float64) {
	for _, x := range v {
		m += x / float64(len(v))
	}
	for _, x := range v {
		se += (x - m) * (x - m)
	}
	return m, math.Sqrt(se / float64(len(v)-1) / float64(len(v)))
}

// SHT_STUDY=<seeds> ./bb test HyperStudy -timeout 30m: every flywheel knob of the SHT held at values across its range, what the balls really do
// there against what the SHT's own score says. Same dice for every value
func TestHyperStudy_whatEachKnobIsWorth(t *testing.T) {
	jrt.RunTest(t, "HyperStudy.whatEachKnobIsWorth", func(r *jrt.TestRun) {
		r.Test(func() {
			n, _ := strconv.Atoi(os.Getenv("SHT_STUDY"))
			jrt.Assume_assumeTrue_String_boolean("set SHT_STUDY=24", n > 0)
			tune := hyperTuner().Flywheel
			type job struct {
				free  bool
				tuner int
				knob  string
				value float64
			}
			for _, wheel := range wheelsToTry {
				jobs := []job{{free: wheel.free}}
				for i, o := range []*robot.OnlineTuner{tune.Shots, tune.Stability} {
					for _, k := range o.Knobs {
						for _, v := range []float64{k.Min, k.Value - 2*k.Step, k.Value - k.Step, k.Value + k.Step, k.Value + 2*k.Step, k.Max} {
							if v >= k.Min && v <= k.Max && v != k.Value {
								jobs = append(jobs, job{wheel.free, i, k.Name, v})
							}
						}
					}
				}
				in, cost, wait := make([][]float64, len(jobs)), make([][]float64, len(jobs)), make([][]float64, len(jobs))
				for i, p := range atOnce(n*len(jobs), func(i int32) *hyperPlay {
					j := jobs[int(i)/n]
					p, _ := hyperRun(hyperWheel(int64(9000+int(i)%n), 240), j.free, false, func(h *robot.HyperTune_FlywheelTune) {
						if j.knob == "" {
							return
						}
						o := h.Shots
						if j.tuner == 1 {
							o = h.Stability
						}
						o.Knob(j.knob).Value = j.value
					})
					return p
				}) {
					j := int(i) / n
					m, _ := mean(p.costs)
					in[j], cost[j], wait[j] = append(in[j], 100*p.in()), append(cost[j], m), append(wait[j], p.trigger/p.balls)
				}
				a, _ := mean(in[0])
				b, _ := mean(cost[0])
				w, _ := mean(wait[0])
				fmt.Printf("%s wheel as it is: %.1f%% in of asked, SHT score %.1f, %.2f s a ball\n", wheel.name, a, b, w)
				for j := 1; j < len(jobs); j++ {
					di, dc, dw := make([]float64, n), make([]float64, n), make([]float64, n)
					for s := range n {
						di[s], dc[s], dw[s] = in[j][s]-in[0][s], cost[j][s]-cost[0][s], wait[j][s]-wait[0][s]
					}
					a, ea := mean(di)
					b, eb := mean(dc)
					w, _ := mean(dw)
					fmt.Printf("  %-15s %9.5g  in %+5.1f +-%.1f   score %+6.1f +-%.1f   s/ball %+.2f\n", jobs[j].knob, jobs[j].value, a, ea, b, eb, w)
				}
			}
		})
	})
}

// what the tuner can't know: balls that differ, a table that's off, a tired battery, slow loops
var hyperWorlds = []struct {
	name   string
	change FlywheelBurstTest_Change
}{
	{"as modeled", func(c *FlywheelBursts_Config) {}},
	{"balls scatter 10", func(c *FlywheelBursts_Config) { c.BallSpread = 10 }},
	{"scatter 10, table +10", func(c *FlywheelBursts_Config) { c.BallSpread, c.TableError = 10, 10 }},
	{"scatter 10, table -10", func(c *FlywheelBursts_Config) { c.BallSpread, c.TableError = 10, -10 }},
	{"10 V", func(c *FlywheelBursts_Config) { c.StartVolts, c.EndVolts = 10.3, 9.6 }},
	{"loops 50 ms", func(c *FlywheelBursts_Config) { c.LoopMedian = 0.05 }},
}

// SHT_SESSIONS=<seeds>: whole SHT sessions, from the code's gains and from a kp_close at 0.3 of it. The gains it ends with against the ones it
// began with, on bursts of their own. SHT_FROM = first seed, SHT_MINUTES
func TestHyperStudy_doesASessionHelp(t *testing.T) {
	jrt.RunTest(t, "HyperStudy.doesASessionHelp", func(r *jrt.TestRun) {
		r.Test(func() {
			n, _ := strconv.Atoi(os.Getenv("SHT_SESSIONS"))
			jrt.Assume_assumeTrue_String_boolean("set SHT_SESSIONS=60", n > 0)
			from, _ := strconv.Atoi(os.Getenv("SHT_FROM"))
			minutes, err := strconv.ParseFloat(os.Getenv("SHT_MINUTES"), 64)
			if err != nil {
				minutes = 15
			}
			for _, wheel := range wheelsToTry {
				for _, factor := range []float64{1, 0.3} {
					for _, world := range hyperWorlds {
						var before, gain, keeps, trials, kp, lift []float64
						worse := 0
						for _, x := range atOnce(n, func(i int32) [6]float64 {
							return hyperSession(int64(7000+from+int(i)), wheel.free, factor, minutes, 3000, world.change)
						}) {
							before, gain, keeps, trials = append(before, x[0]), append(gain, x[1]-x[0]), append(keeps, x[2]), append(trials, x[3])
							kp, lift = append(kp, x[4]), append(lift, x[5])
							if x[1] < x[0]-2 {
								worse++
							}
						}
						m := func(v []float64) float64 { x, _ := mean(v); return x }
						g, se := mean(gain)
						fmt.Printf("%-6s kp x%.1f %-21s %.1f%% in before, %+.1f +-%.1f after, %d of %d over 2 worse, %.1f of %.1f kept, kp %.3f lift %.2f\n", wheel.name, factor, world.name, m(before), g, se, worse, n, m(keeps), m(trials), m(kp), m(lift))
					}
				}
			}
		})
	})
}

func keptBy(from, to *robot.OnlineTuner) {
	for i, k := range from.Knobs {
		to.Knobs[i].Value = from.Kept(k)
	}
}

// in% with the gains it began with and with the ones it kept, how many it kept of how many tried, kp_close, burst_lift
func hyperSession(seed int64, free bool, factor, minutes, judged float64, world FlywheelBurstTest_Change) [6]float64 {
	wheel := func(seed int64, seconds float64) *FlywheelBursts_Config {
		c := hyperWheel(seed, seconds)
		world(c)
		return c
	}
	begin := func(h *robot.HyperTune_FlywheelTune) { h.Shots.Knob("kp_close").Value *= factor }
	_, h := hyperRun(wheel(seed, 60*minutes), free, true, begin)
	was, _ := hyperRun(wheel(seed+500000, judged), free, false, begin)
	is, _ := hyperRun(wheel(seed+500000, judged), free, false, func(now *robot.HyperTune_FlywheelTune) {
		keptBy(h.Shots, now.Shots)
		keptBy(h.Stability, now.Stability)
	})
	return [6]float64{100 * was.in(), 100 * is.in(), float64(h.Shots.Keeps), float64(h.Shots.Trials), h.Shots.Kept(h.Shots.Knob("kp_close")), h.Shots.Kept(h.Shots.Knob("burst_lift"))}
}
