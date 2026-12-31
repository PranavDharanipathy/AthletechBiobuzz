package simtest

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// the Flywheel Autotuner on made wheels, tuned to the table in ShooterConstants, with something breaking on the way
var madeWheels = []string{"free", "medium", "draggy", "catching"}

func madeWheel(kind string, seed int64) *WheelTuneEngineTest_Config {
	r := jrt.NewRandom(seed * (-7046029254386353131))
	u := func(a, b float64) float64 { return a + (b-a)*r.NextDouble() }
	c := NewWheelTuneEngineTest_Config()
	c.Seed = seed
	if kind == "draggy" || kind == "catching" {
		//what the 20280629-185133 run fitted, and its sag: 12.9 -> 10.4 V stalled
		c.Accel, c.Kv, c.Ks, c.Knee = 127*u(0.95, 1.05), 0.0025, -0.3, 1.9
		c.F0, c.F1, c.F2 = 2.27, 2.42, 0.65
		c.Stuck, c.Resistance, c.OpenVolts = 5.5, 0.17, u(12.6, 13.2)
		c.Wander, c.Warm = u(0.15, 0.35), u(0, 0.2)
		if kind == "catching" {
			c.Catches, c.CatchVolts = u(0.7, 2.5), u(3, 8)
		}
		return c
	}
	drag := either(kind == "free", u(0.5, 1.5), u(1.5, 4))
	still, linear := u(0.3, 0.6), u(0, 0.4)
	c.Accel, c.Kv, c.Ks, c.Knee = u(100, 145), u(0.0019, 0.0025), u(0.2, 0.6), u(1, 2.8)
	c.F0, c.F1, c.F2 = still*drag, linear*drag, (1-still-linear)*drag
	c.OpenVolts, c.Resistance, c.Stuck = u(12.4, 13.4), u(0.08, 0.2), u(0, 5)
	c.Wander, c.Warm = u(0.02, 0.12), u(0, 0.2)
	return c
}

type wheelFault struct {
	//where it breaks: holds, steps (after the first fit), check, passed (the step check is through)
	stage string
	does  func(r *WheelTuneEngineTest_Rig, m *WheelTuneEngineTest_Motor)
}

func (f *wheelFault) reached(e *robot.WheelTuneEngine) bool {
	switch f.stage {
	case "steps":
		return e.Stage == robot.WheelTuneEngine_Stage_STEPS && hasNote(e, "first fit")
	case "holds":
		return e.Stage == robot.WheelTuneEngine_Stage_HOLDS
	case "check":
		return e.Stage == robot.WheelTuneEngine_Stage_CHECK && !hasNote(e, "step check passed")
	}
	return hasNote(e, "step check passed")
}

// "" when judge is happy. Seeds differ in when it breaks too
func tuneMadeWheel(kind string, seed int64, motor int, fault *wheelFault, change func(e *robot.WheelTuneEngine, c *WheelTuneEngineTest_Config), judge func(e *robot.WheelTuneEngine, r *WheelTuneEngineTest_Rig) string) string {
	c := madeWheel(kind, seed)
	table := make([]float64, 0, 16)
	for v := range robot.ShooterConstants_FLYWHEEL_VELOCITIES.All() {
		table = append(table, v.Unbox())
	}
	if change != nil {
		change(nil, c)
	}
	run := NewWheelTuneEngineTest_Run(c)
	defer run.Close()
	e := robot.NewWheelTuneEngine(run.Flywheel, robot.FlywheelModel_fromConstants(), table)
	run.Engine = e
	e.Amps1 = func() float64 { return run.Rig.Amps(run.Rig.First) }
	e.Amps2 = func() float64 { return run.Rig.Amps(run.Rig.Second) }
	if change != nil {
		change(e, c)
	}
	since, happened := math.NaN(), fault == nil
	for run.Rig.Time < 400 && !run.Ended() {
		if !run.Tick() {
			continue
		}
		e.Update(run.Rig.Time)
		if happened || !fault.reached(e) {
			continue
		}
		if since != since {
			since = run.Rig.Time
		}
		if fault.stage == "passed" || run.Rig.Time-since > 0.7*float64(seed%8) {
			fault.does(run.Rig, either(motor == 1, run.Rig.First, run.Rig.Second))
			happened = true
		}
	}
	at := fmt.Sprintf("%s wheel, seed %d, motor %d: ", kind, seed, motor)
	if !happened && e.Stage == robot.WheelTuneEngine_Stage_FAILED {
		return tooEarly
	}
	if !happened {
		return at + "it never came to that: " + WheelTuneEngineTest_report(run) + "\n"
	}
	if !run.Ended() {
		return at + "never ends: " + WheelTuneEngineTest_report(run) + "\n"
	}
	if wrong := judge(e, run.Rig); wrong != "" {
		return at + wrong + "\n"
	}
	return ""
}

// it failed on its own before anything broke: no PASS, but nothing shown either
const tooEarly = "too early"

// most: how many of them may go wrong, 0 unless said why
func eachMadeWheel(kinds []string, seeds int, most int, try func(kind string, seed int64, motor int) string) {
	wrong, early := []string{}, 0
	for _, w := range atOnce(len(kinds)*seeds, func(i int32) string {
		return try(kinds[int(i)/seeds], int64(7000+int(i)%seeds), 1+int(i)%2)
	}) {
		if w == tooEarly {
			early++
		} else if w != "" {
			wrong = append(wrong, w)
		}
	}
	must(len(wrong) <= most, "%d of %d wrong:\n%s", len(wrong), len(kinds)*seeds, strings.Join(wrong, ""))
	must(early <= len(kinds)*seeds/50, "%d of %d failed before anything broke", early, len(kinds)*seeds)
}

func mustName(e *robot.WheelTuneEngine, says string) string {
	if e.Stage != robot.WheelTuneEngine_Stage_FAILED || e.Valid || e.Result().Get("valid") == "true" {
		return "it says PASS"
	}
	if !regexp.MustCompile(says).MatchString(e.Failure) {
		return "should say " + says + ", says: " + e.Failure
	}
	return ""
}

// nothing broken: PASS, and the numbers are the wheel's
func TestWheelTuneFaultsTest_healthyWheelsPass(t *testing.T) {
	promise(t, "WheelTuneFaultsTest.healthyWheelsPass", func() {
		healthy := func(kind string, seed int64, _ int) string {
			return tuneMadeWheel(kind, seed, 1, nil, nil, func(e *robot.WheelTuneEngine, r *WheelTuneEngineTest_Rig) string {
				if e.Stage != robot.WheelTuneEngine_Stage_DONE || !e.Valid {
					return "FAILED: " + e.Failure
				}
				off, most := e.Model.HoldVolts(1500, 0)-r.TrueHoldVolts(1500), either(kind == "catching", 1.5, either(kind == "draggy", 1.0, 0.4))
				return either(math.Abs(off) <= most, "", fmt.Sprintf("1500 takes %.2f V, it keeps %.2f V more", r.TrueHoldVolts(1500), off))
			})
		}
		eachMadeWheel([]string{"free", "medium", "draggy"}, 40, 0, healthy)
		//belts that catch up to 2.5 times a second: now and then one is too rough to tune. 398 of 400 passed before the fixes of 12-30 too
		eachMadeWheel([]string{"catching"}, 40, 1, healthy)
	})
}

// a power lead that comes off while it runs: 28 of 30 medium wheels passed with one motor cut in the holds, and the build would have taken it
func TestWheelTuneFaultsTest_aMotorWithoutPowerIsNamed(t *testing.T) {
	for _, stage := range []string{"steps", "holds", "check", "passed"} {
		t.Run(stage, func(t *testing.T) {
			promise(t, "WheelTuneFaultsTest.aMotorWithoutPowerIsNamed."+stage, func() {
				fault := &wheelFault{stage, func(_ *WheelTuneEngineTest_Rig, m *WheelTuneEngineTest_Motor) { m.PowerCut = true }}
				eachMadeWheel(madeWheels, 24, 0, func(kind string, seed int64, motor int) string {
					return tuneMadeWheel(kind, seed, motor, fault, nil, func(e *robot.WheelTuneEngine, _ *WheelTuneEngineTest_Rig) string {
						return mustName(e, fmt.Sprintf("motor %d", motor))
					})
				})
			})
		})
	}
}

// 5% of the counts missing, or 5% too many: a loose encoder cable or a belt that skips. They were compared once, after the steps
func TestWheelTuneFaultsTest_countsThatDriftApartAreNoticed(t *testing.T) {
	for _, stage := range []string{"holds", "check"} {
		for _, share := range []float64{-0.05, 0.05} {
			name := stage + either(share < 0, "Loses", "Slips")
			t.Run(name, func(t *testing.T) {
				promise(t, "WheelTuneFaultsTest.countsThatDriftApartAreNoticed."+name, func() {
					fault := &wheelFault{stage, func(r *WheelTuneEngineTest_Rig, m *WheelTuneEngineTest_Motor) {
						m.Slip, m.SlipFrom = share, r.Position
					}}
					eachMadeWheel(madeWheels, 12, 0, func(kind string, seed int64, motor int) string {
						return tuneMadeWheel(kind, seed, motor, fault, nil, func(e *robot.WheelTuneEngine, _ *WheelTuneEngineTest_Rig) string {
							return mustName(e, "encoder|belt")
						})
					})
				})
			})
		}
	}
}

// neither motor alone starts the real wheel, and then ALLOW_ONE_ENCODER was never asked
func TestWheelTuneFaultsTest_oneEncoderTunesTheDraggyWheelWhenAllowed(t *testing.T) {
	promise(t, "WheelTuneFaultsTest.oneEncoderTunesTheDraggyWheelWhenAllowed", func() {
		for _, allowed := range []bool{true, false} {
			eachMadeWheel([]string{"draggy", "free"}, 12, 0, func(kind string, seed int64, motor int) string {
				return tuneMadeWheel(kind, seed, motor, nil, func(e *robot.WheelTuneEngine, c *WheelTuneEngineTest_Config) {
					if e != nil {
						e.AllowOneEncoder = allowed
					}
					c.Fault = either(motor == 1, WheelTuneEngineTest_Fault_UNPLUGGED_ENCODER_1, WheelTuneEngineTest_Fault_UNPLUGGED_ENCODER_2)
				}, func(e *robot.WheelTuneEngine, _ *WheelTuneEngineTest_Rig) string {
					if !allowed {
						return mustName(e, fmt.Sprintf("encoder %d|encoder cable of '%s'", motor, either(motor == 1, "shooter", "shooter2")))
					}
					return either(e.Stage == robot.WheelTuneEngine_Stage_DONE && e.Valid, "", "FAILED: "+e.Failure)
				})
			})
		}
	})
}

// 20280629-185540: the drag fell ~5 V from one second to the next. After the last check that still was a PASS, 5 V wrong
func TestWheelTuneFaultsTest_aBeltThatLetsGoAtTheEndIsNoPass(t *testing.T) {
	promise(t, "WheelTuneFaultsTest.aBeltThatLetsGoAtTheEndIsNoPass", func() {
		fault := &wheelFault{"passed", func(r *WheelTuneEngineTest_Rig, _ *WheelTuneEngineTest_Motor) {
			r.C.F0, r.C.F1, r.C.F2 = 0.25*r.C.F0, 0.25*r.C.F1, 0.25*r.C.F2
		}}
		eachMadeWheel([]string{"draggy"}, 24, 0, func(kind string, seed int64, motor int) string {
			return tuneMadeWheel(kind, seed, motor, fault, nil, func(e *robot.WheelTuneEngine, _ *WheelTuneEngineTest_Rig) string {
				return mustName(e, "drags|belt")
			})
		})
	})
}

// both motors' red and black swapped: on the draggy wheel it said "stuck"
func TestWheelTuneFaultsTest_bothMotorsBackwardIsNamed(t *testing.T) {
	promise(t, "WheelTuneFaultsTest.bothMotorsBackwardIsNamed", func() {
		for _, kind := range []string{"draggy", "free"} {
			for seed := int64(1); seed <= 6; seed++ {
				tuneWith(madeWheel(kind, seed), func(r *WheelTuneEngineTest_Rig) {
					for _, m := range []*WheelTuneEngineTest_Motor{r.First, r.Second} {
						m.Mount, m.EncoderSign = -m.Mount, -m.EncoderSign
					}
				}, nil, nil, func(run *WheelTuneEngineTest_Run) {
					wrong := mustName(run.Engine, "both motors run backward")
					must(wrong == "", "%s wheel, seed %d: %s", kind, seed, wrong)
				})
			}
		}
	})
}

// PASS on 20280629-185133, and then the wheel sat at full power 150-330 ticks/s under its 33 in speed: now PASS says what's too fast for it
func TestWheelTuneFaultsTest_passSaysWhatTheWheelIsTooSlowFor(t *testing.T) {
	promise(t, "WheelTuneFaultsTest.passSaysWhatTheWheelIsTooSlowFor", func() {
		eachMadeWheel([]string{"free", "draggy"}, 12, 0, func(kind string, seed int64, motor int) string {
			return tuneMadeWheel(kind, seed, motor, nil, nil, func(e *robot.WheelTuneEngine, r *WheelTuneEngineTest_Rig) string {
				if !e.Valid {
					return e.Failure
				}
				said := e.ShortOf(robot.ShooterConstants_FLYWHEEL_DISTANCES, robot.ShooterConstants_FLYWHEEL_VELOCITIES)
				//both motors full on until it's as fast as it gets
				r.First.SetPower(1)
				r.Second.SetPower(1)
				for end := r.Time + 20; r.Time < end; {
					r.Step()
				}
				top := fmin(r.W, robot.FlywheelConstants_FLYWHEEL_MAX_SPEED)
				//a volt of drag, what the tuner lets it wander, is 200 ticks/s up there
				if math.Abs(e.Reach()-top) > 200 {
					return fmt.Sprintf("full power gives %.0f, it says %.0f", top, e.Reach())
				}
				if near := strings.Contains(said, "33 in"); near != (top < 1966) && math.Abs(top-1966) > 200 {
					return fmt.Sprintf("full power gives %.0f, 33 in needs 1966, it says %q", top, said)
				}
				return ""
			})
		})
	})
}

// at the end each motor runs alone: the one that's off draws nothing, and any failure there was put on its power cable
func TestWheelTuneFaultsTest_aMotorThatIsOffOnPurposeIsNotBlamed(t *testing.T) {
	promise(t, "WheelTuneFaultsTest.aMotorThatIsOffOnPurposeIsNotBlamed", func() {
		for _, stage := range []string{"check", "passed"} {
			fault := &wheelFault{stage, func(r *WheelTuneEngineTest_Rig, _ *WheelTuneEngineTest_Motor) {
				r.C.F0, r.C.F1, r.C.F2 = 0.25*r.C.F0, 0.25*r.C.F1, 0.25*r.C.F2
			}}
			eachMadeWheel([]string{"draggy"}, 12, 0, func(kind string, seed int64, motor int) string {
				return tuneMadeWheel(kind, seed, motor, fault, nil, func(e *robot.WheelTuneEngine, _ *WheelTuneEngineTest_Rig) string {
					return either(strings.Contains(e.Failure, "gets no power"), "both motors have power, says: "+e.Failure, "")
				})
			})
		}
	})
}
