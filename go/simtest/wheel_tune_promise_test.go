package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// tunes the wheel, with something happening to the robot on the way: at is asked every loop and acts once
func tuneWith(c *WheelTuneEngineTest_Config, before func(r *WheelTuneEngineTest_Rig), now func(e *robot.WheelTuneEngine, r *WheelTuneEngineTest_Rig) bool, then func(r *WheelTuneEngineTest_Rig), judge func(r *WheelTuneEngineTest_Run)) {
	run := NewWheelTuneEngineTest_Run(c)
	defer run.Close()
	if before != nil {
		before(run.Rig)
	}
	happened := now == nil
	//Amps1 is asked for in MOTORS only, so the engine is stepped here instead of in Tune
	run.Engine = robot.NewWheelTuneEngine(run.Flywheel, robot.FlywheelModel_fromConstants(), WheelTuneEngineTest_TABLE)
	run.Engine.Amps1 = func() float64 { return run.Rig.Amps(run.Rig.First) }
	run.Engine.Amps2 = func() float64 { return run.Rig.Amps(run.Rig.Second) }
	for run.Rig.Time < WheelTuneEngineTest_LIMIT_SECONDS && !run.Ended() {
		if !run.Tick() {
			continue
		}
		run.Engine.Update(run.Rig.Time)
		if !happened && now(run.Engine, run.Rig) {
			happened = true
			then(run.Rig)
		}
	}
	must(happened, "it never came to that: %s", WheelTuneEngineTest_report(run))
	judge(run)
}

func hasNote(e *robot.WheelTuneEngine, begins string) bool {
	for line := range e.History.All() {
		if jrt.String_startsWith_String(line, begins) {
			return true
		}
	}
	return false
}

// as fitted on the 2028-06-29 17:53 run (theRealDraggingWheelTunes)
func realWheel() *WheelTuneEngineTest_Config {
	c := NewWheelTuneEngineTest_Config()
	c.Accel, c.Kv, c.Ks = 125, 0.0022, 0.3
	c.F0, c.F1, c.F2 = 1.6, 3.2, 0.5
	c.Stuck, c.Resistance, c.OpenVolts = 4, 0.2, 13.2
	return c
}

// a dragging wheel whose belt lets go in the open-loop part, as on 2028-06-29 18:58 (5 V less from one second to the next): the power
// that held 1500 now speeds it up for good, and nothing but the engine's own cut stops it
func TestWheelTunePromiseTest_aBeltThatLetsGoIsCutInTime(t *testing.T) {
	promise(t, "WheelTunePromiseTest.aBeltThatLetsGoIsCutInTime", func() {
		for seed := range 6 {
			c := realWheel()
			c.Seed = int64(seed + 1)
			atGo := 0.0
			tuneWith(c, nil, func(e *robot.WheelTuneEngine, r *WheelTuneEngineTest_Rig) bool {
				//the open-loop part comes after the first fit
				return hasNote(e, "first fit") && r.First.Power > 0.3 && r.W > 800
			}, func(r *WheelTuneEngineTest_Rig) {
				r.C.F0, r.C.F1 = 0.2, 0.1
				atGo = r.W
				r.Top = 0
			}, func(run *WheelTuneEngineTest_Run) {
				must(atGo < 1650, "seed %d: the belt let go at %.0f ticks/s, too late to show anything", seed, atGo)
				must(run.Rig.Top > 1800, "seed %d: the wheel only got to %.0f ticks/s, this shows nothing", seed, run.Rig.Top)
				must(run.Rig.Top <= robot.WheelTuneEngine_NEVER_ABOVE+30, "seed %d: the wheel got to %.0f ticks/s, %.0f is the limit", seed, run.Rig.Top, robot.WheelTuneEngine_NEVER_ABOVE)
			})
		}
	})
}

// a motor whose power lead falls off after the first test: the other one hides it, so each is tried alone again at the end. On the
// dragging wheel here, on one with little drag in FixedBugTest
func TestWheelTunePromiseTest_aMotorThatQuitsOnTheWayIsFound(t *testing.T) {
	promise(t, "WheelTunePromiseTest.aMotorThatQuitsOnTheWayIsFound", func() {
		for motor := 1; motor <= 2; motor++ {
			tuneWith(realWheel(), nil, func(e *robot.WheelTuneEngine, r *WheelTuneEngineTest_Rig) bool {
				return hasNote(e, "step check passed")
			}, func(r *WheelTuneEngineTest_Rig) {
				either(motor == 1, r.First, r.Second).PowerCut = true
			}, func(run *WheelTuneEngineTest_Run) {
				e := run.Engine
				must(e.Stage == robot.WheelTuneEngine_Stage_FAILED && !e.Valid, "motor %d has no power any more: %s", motor, WheelTuneEngineTest_report(run))
				must(jrt.String_contains(e.Failure, either(motor == 1, "motor 1", "motor 2")), "it's motor %d: %s", motor, e.Failure)
			})
		}
	})
}

// the drag of the warm wheel, measured in the holds, is in the numbers a match starts with
func TestWheelTunePromiseTest_theWarmWheelsDragIsKept(t *testing.T) {
	promise(t, "WheelTunePromiseTest.theWarmWheelsDragIsKept", func() {
		for _, more := range []float64{0, 0.7, -0.3} {
			c := NewWheelTuneEngineTest_Config()
			c.Warm = 0
			c.F0 = 0.8
			tuneWith(c, nil, func(e *robot.WheelTuneEngine, r *WheelTuneEngineTest_Rig) bool {
				return e.Stage == robot.WheelTuneEngine_Stage_HOLDS
			}, func(r *WheelTuneEngineTest_Rig) {
				r.C.F0 += more
			}, func(run *WheelTuneEngineTest_Run) {
				must(run.Engine.Stage == robot.WheelTuneEngine_Stage_DONE, "%.1f V more drag: %s", more, WheelTuneEngineTest_report(run))
				kept, truth := run.Engine.Model.HoldVolts(1450, 0), run.Rig.TrueHoldVolts(1450)
				must(math.Abs(kept-truth) < 0.25, "%.1f V more drag: 1450 takes %.2f V, it keeps %.2f", more, truth, kept)
			})
		}
	})
}

// the driver swaps what it names: power wires or encoder cable
func TestWheelTunePromiseTest_itNamesTheRightWires(t *testing.T) {
	promise(t, "WheelTunePromiseTest.itNamesTheRightWires", func() {
		says := func(run *WheelTuneEngineTest_Run, right, wrong string) {
			said := run.Engine.Failure
			must(run.Engine.Stage == robot.WheelTuneEngine_Stage_FAILED, "it must fail: %s", WheelTuneEngineTest_report(run))
			must(jrt.String_contains(said, right) && !jrt.String_contains(said, wrong), "should say %q, says: %s", right, said)
		}
		//its power wires swapped: it turns the wheel backward, and both encoders see that
		tuneWith(NewWheelTuneEngineTest_Config(), func(r *WheelTuneEngineTest_Rig) {
			r.First.Mount, r.First.EncoderSign = -r.First.Mount, -r.First.EncoderSign
		}, nil, nil, func(run *WheelTuneEngineTest_Run) { says(run, "power wires", "encoder cable") })
		tuneWith(WheelTuneEngineTest_broken(WheelTuneEngineTest_Fault_BACKWARD_ENCODER_1), nil, nil, nil, func(run *WheelTuneEngineTest_Run) { says(run, "encoder cable", "power wires") })
	})
}
