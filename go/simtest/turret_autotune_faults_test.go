package simtest

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// the Turret Autotuner on sudoxE's turret with something wrong. Its volts go straight to the servos (no TurretSafety), and the drag chain stops the turret
// at 165-183 deg left and past 200 right (REALITY.md)
type turretTrouble struct {
	name                string
	at                  string  // stage in which it happens
	after               float64 // s into it
	dead, jam, oneServo bool
	slow                bool // half speed from the start
	accept              bool // A on the question about it
	first               [3]float64
	then                [3]float64 // aim deg of the marks LEFT RIGHT FRONT, the first time and after that
	from                float64    // where it points at INIT
	hold                int32      // the pad held all through CALIBRATE
	seed                int64
	seconds             float64
	stiff               float64 // V the cables pull back with past 50 deg either way
	loop                float64 // s, 0 = as the robot's
}

// gains found in loops over 50 ms play worse in matches with such loops (ready +0.04 s at 55 ms, Sim), and that is known before the 15 min of tuning
func TestTurretAutotunePromiseTest_slowLoopsAreRefusedBeforeTheTuning(t *testing.T) {
	promise(t, "TurretAutotunePromiseTest.slowLoopsAreRefusedBeforeTheTuning", func() {
		loops := []float64{0.024, 0.033, 0.042, 0.055, 0.07, 0.09}
		for i, r := range atOnce(24, func(i int32) turretTroubleRun {
			return tuneTurret(turretTrouble{first: rightMarks, then: rightMarks, loop: loops[i%6], seed: int64(i/6) + 40})
		}) {
			ms := 1000 * loops[i%6]
			if ms < 50 {
				must(r.e.IsDone(), "%.0f ms loops: %s", ms, r.said())
				continue
			}
			must(r.e.IsFaulted() && strings.Contains(r.said(), "LOOPS ARE TOO SLOW"), "%.0f ms loops: %s", ms, r.said())
			must(r.seconds < 120, "%.0f ms loops: told only after %.0f s", ms, r.seconds)
			must(!r.e.KeepEarly(), "%.0f ms loops: B after that made it a tune", ms)
		}
	})
}

type turretTroubleRun struct {
	e               *robot.TurretAutotuneEngine
	seconds         float64
	left, right     float64 // farthest, deg from straight ahead
	pushed, against float64 // s of over 1 V while nothing counted / into the chain
	asked           bool
}

var rightMarks = [3]float64{90, -90, 0}

func tuneTurret(c turretTrouble) (r turretTroubleRun) {
	const h, chainLeft, chainRight = 0.001, 167.0, -205.0
	tpd := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE
	p := TurretPlants_params_double_double(1, 1)
	if c.slow {
		p.Gain, p.MaxSpeed, p.Bend = sim.MeasuredPlant_get("turret.weakGain"), sim.MeasuredPlant_get("turret.weakMaxSpeed")*tpd, 0
	}
	if c.seconds == 0 {
		c.seconds = 3000
	}
	turret := sim.NewCrServoTurret(p, c.seed)
	if c.stiff > 0 {
		turret.AddLanyard(50*tpd, 1, c.stiff/(2*tpd), c.stiff, 0)
		turret.AddLanyard(-50*tpd, -1, c.stiff/(2*tpd), c.stiff, 0)
	}
	if c.loop == 0 {
		c.loop = sim.MeasuredPlant_get("loop.median")
	}
	loop := sim.NewCodeLoop(c.loop, sim.CodeLoop_SPREAD, c.seed+5)
	hand := rand.New(rand.NewSource(c.seed))
	now := []float64{robot.TurretConstants_TURRET_KP_FAR, robot.TurretConstants_TURRET_KP_CLOSE, robot.TurretConstants_TURRET_KI_FAR, robot.TurretConstants_TURRET_KI_CLOSE, robot.TurretConstants_TURRET_KD_FAR, robot.TurretConstants_TURRET_KD_CLOSE, robot.TurretConstants_TURRET_K_HOLD_VOLTS, robot.TurretConstants_TURRET_FRICTION_DEADBAND_DEGREES, robot.TurretConstants_TURRET_MAX_I, robot.TurretConstants_TURRET_STRIBECK_DEGREES_PER_SECOND}
	e := robot.NewTurretAutotuneEngine(tpd, now, robot.TurretConstants_TURRET_GAIN, robot.TurretConstants_TURRET_KINETIC_FRICTION, robot.TurretConstants_TURRET_BREAKAWAY_FRICTION)
	e.Calibrate_ = true
	e.CodeAimDirection = -1
	r.e = e
	aim := func() float64 { return c.from - turret.Position()/tpd }
	stage, since, dead, frozen, volts := "", 0.0, false, 0.0, 0.0
	onIt, look, sets, step := math.NaN(), 0.0, 0, 0
	next := 0.0
	for r.seconds = 0; r.seconds < c.seconds && !e.IsDone() && !e.IsFaulted() && !e.IsCalibrationStop(); r.seconds += h {
		t := r.seconds
		if t >= next {
			next += loop.Next()
			if s := e.GetStage(); s != stage {
				stage, since = s, t
			}
			if c.at == stage && t-since >= c.after {
				if c.dead && !dead {
					dead, frozen = true, turret.EncoderPosition()
				}
				turret.Jammed = turret.Jammed || c.jam
				if c.oneServo {
					turret.LeftStrength = 0
				}
			}
			jog, press := int32(0), false
			if stage == "ASK" {
				r.asked = true
				if !c.accept {
					break
				}
				press = t-since > 1
			}
			if stage == "CALIBRATE" {
				if _, ask, ok := strings.Cut(e.GetStatus(), "CALIBRATE "); ok {
					if q := int(ask[0] - '1'); q != step {
						if q == 0 {
							sets++
						}
						step = q
					}
				}
				marks := c.first
				if sets > 0 {
					marks = c.then
				}
				if off := marks[step] - aim(); math.Abs(off) > 6 {
					jog, onIt = int32(-math.Copysign(1, off)), math.NaN()
				} else if math.Abs(off) > 0.8 {
					onIt = math.NaN()
					if t >= look {
						jog, look = int32(-math.Copysign(1, off)), t+0.45+0.1*hand.Float64()
					}
				} else if math.IsNaN(onIt) {
					onIt = t
				} else if t-onIt > 0.3 {
					press, onIt = true, math.NaN()
				}
				if c.hold != 0 {
					jog, press = c.hold, false
				}
			}
			e.Input(jog, press)
			pos := turret.EncoderPosition()
			if dead {
				pos = frozen
			}
			e.Update(t, pos)
			volts = max(-12, min(12, e.GetVolts()))
			if t < TurretPlants_SERVO_WAKE {
				turret.Command(turretSent(t), 0, 0)
			} else {
				turret.Command(turretSent(t), volts, volts)
			}
		}
		turret.Step(t, h)
		if a := aim(); a > chainLeft || a < chainRight {
			end := chainLeft
			if a < chainRight {
				end = chainRight
			}
			if volts*end < 0 && math.Abs(volts) > 1 {
				r.against += h
			}
			turret.Place_double((c.from - end) * tpd)
		}
		if (dead || turret.Jammed) && math.Abs(volts) > 1 {
			r.pushed += h
		}
		r.left, r.right = max(r.left, aim()), min(r.right, aim())
	}
	return
}

func (r *turretTroubleRun) said() string {
	return fmt.Sprintf("%s after %.0f s, %.0f deg left, %.0f right, pushed blind %.1f s, into the chain %.1f s: %s", r.e.GetStage(), r.seconds, r.left, -r.right, r.pushed, r.against, r.e.GetStatus())
}

// an encoder that died, or a jam, ended as DONE after 13-15 minutes of pushing, once into the chain at 5 V, and the build wrote the gains
func TestTurretAutotunePromiseTest_aDeadEncoderOrAJamStopsIt(t *testing.T) {
	promise(t, "TurretAutotunePromiseTest.aDeadEncoderOrAJamStopsIt", func() {
		var cases []turretTrouble
		for seed := int64(1); seed <= 4; seed++ {
			for _, at := range []string{"SPEED", "TUNE", "MATCH"} {
				after := []float64{0.4, 2.9, 7.3, 0.9}[seed-1]
				if at == "SPEED" { // six short ones, one after the other
					after = 0.2 * float64(seed)
				}
				cases = append(cases, turretTrouble{name: "encoder dead in " + at, at: at, after: after, dead: true, first: rightMarks, then: rightMarks, seed: seed},
					turretTrouble{name: "jammed in " + at, at: at, after: after, jam: true, first: rightMarks, then: rightMarks, seed: seed})
			}
		}
		for range atOnce(len(cases), func(i int32) bool {
			r := tuneTurret(cases[i])
			must(r.e.IsFaulted() && strings.Contains(r.e.GetStatus(), "nothing counted"), "%s, seed %d: %s", cases[i].name, cases[i].seed, r.said())
			must(r.against == 0 && r.pushed < 1.5, "%s, seed %d: %s", cases[i].name, cases[i].seed, r.said())
			return true
		}) {
		}
	})
}

// 20280610-204931 and 205838, both healthy: 7-8 deg short of where a speed hold starts it stood still for 3 s under 1.1 V (0.17-0.19 over its breakaway), then went on
// and tuned. The first stuck check called that an unplugged encoder
func TestTurretAutotunePromiseTest_aTurretStuckShortOfAHoldStillTunes(t *testing.T) {
	promise(t, "TurretAutotunePromiseTest.aTurretStuckShortOfAHoldStillTunes", func() {
		stiff := []float64{0.2, 0.25, 0.3, 0.35}
		for range atOnce(12, func(i int32) bool {
			r := tuneTurret(turretTrouble{first: rightMarks, then: rightMarks, seed: int64(i) + 1, stiff: stiff[i%4]})
			must(r.e.IsDone() && !r.asked && r.against == 0, "%.2f V stiffer past 50 deg, seed %d: %s", stiff[i%4], i+1, r.said())
			return true
		}) {
		}
	})
}

// a turret at half speed was tuned and saved without a word: every push twice as strong once it's well again
func TestTurretAutotunePromiseTest_aHalfSpeedTurretIsAskedAbout(t *testing.T) {
	promise(t, "TurretAutotunePromiseTest.aHalfSpeedTurretIsAskedAbout", func() {
		for range atOnce(6, func(i int32) bool {
			c := turretTrouble{first: rightMarks, then: rightMarks, seed: int64(i%3) + 1, slow: i < 3}
			r := tuneTurret(c)
			if !c.slow {
				must(!r.asked && r.e.IsDone(), "a good turret: %s", r.said())
				return true
			}
			must(r.asked && !r.e.GetResults().ContainsKey("kp_far"), "half speed: %s", r.said())
			c.accept = true
			r = tuneTurret(c)
			must(r.e.IsDone() && r.e.GetResults().ContainsKey("slow_accepted"), "half speed, A pressed: %s", r.said())
			return true
		}) {
		}
	})
}

// one wrong A went into the code with the next build: 23.7 ticks/deg for 44.4 (travel limits twice as far), or the aim turned round
func TestTurretAutotunePromiseTest_oneWrongMarkIsNeverTheAnswer(t *testing.T) {
	promise(t, "TurretAutotunePromiseTest.oneWrongMarkIsNeverTheAnswer", func() {
		cases := []turretTrouble{
			{name: "A too early on the first", first: [3]float64{0, -90, 0}},
			{name: "A too early on the second", first: [3]float64{90, 20, 0}},
			{name: "left and right swapped", first: [3]float64{-90, 90, 0}},
			{name: "front marked 40 deg off", first: [3]float64{90, -90, 40}},
			{name: "5 deg wide of the sides", first: [3]float64{92.5, -92.5, 0}},
			{name: "44 deg off at INIT", first: rightMarks, from: 44},
		}
		for i, r := range atOnce(len(cases), func(i int32) turretTroubleRun {
			cases[i].then, cases[i].seed, cases[i].seconds = rightMarks, int64(i)+1, 120
			return tuneTurret(cases[i])
		}) {
			got := r.e.GetResults().Get("calibrated_aim_direction")
			must(got.Ok && got.Unbox() == -1, "%s: aim direction %v, %s", cases[i].name, got, r.said())
			tpd := r.e.GetResults().Get("calibrated_ticks_per_degree").Unbox()
			must(math.Abs(tpd/robot.ShooterConstants_TURRET_TICKS_PER_DEGREE-1) < 0.05, "%s: %.2f ticks/deg, %s", cases[i].name, tpd, r.said())
			must(math.Abs(r.e.GetTicksPerDegree()-4000*4/360.0) < 1e-9, "%s: tunes on %.3f ticks/deg, the gears are 44.444", cases[i].name, r.e.GetTicksPerDegree())
			must(r.against == 0 && !r.e.IsCalibrationStop() && !r.e.IsFaulted(), "%s: %s", cases[i].name, r.said())
		}
		//the same wrong marks twice are taken: then it is the robot
		r := tuneTurret(turretTrouble{first: [3]float64{-90, 90, 0}, then: [3]float64{-90, 90, 0}, seed: 3})
		must(r.e.IsCalibrationStop() && r.e.GetResults().Get("calibrated_aim_direction").Unbox() == 1, "swapped twice: %s", r.said())
	})
}

// the pad held in CALIBRATE drove it into the chain and on, up to 4.5 V; with the encoder unplugged 186 deg round
func TestTurretAutotunePromiseTest_aHeldPadStopsShortOfTheChain(t *testing.T) {
	promise(t, "TurretAutotunePromiseTest.aHeldPadStopsShortOfTheChain", func() {
		for _, dead := range []bool{false, true} {
			for _, pad := range []int32{-1, 1} {
				r := tuneTurret(turretTrouble{at: "CALIBRATE", dead: dead, hold: pad, seed: 2, seconds: 40})
				must(r.against == 0 && r.left < 160 && r.right > -160, "encoder dead %v, pad %d: %s", dead, pad, r.said())
			}
		}
	})
}

// B before the match course has scored anything: no course scores in the result (the steps' were written there)
func TestTurretAutotunePromiseTest_keptEarlyHasNoCourseScore(t *testing.T) {
	promise(t, "TurretAutotunePromiseTest.keptEarlyHasNoCourseScore", func() {
		turret := sim.NewCrServoTurret(TurretPlants_params_double_double(1, 1), 3)
		e := robot.NewTurretAutotuneEngine(TurretAutotuneTest_tpd(), TurretAutotuneTest_BAD, 8000, 1.0, 1.2)
		for t, next := 0.0, 0.0; t < 3000 && !e.IsDone() && !e.IsFaulted(); t += 0.001 {
			if t >= next {
				e.Update(t, turret.EncoderPosition())
				if e.GetStage() == "MATCH" {
					must(e.KeepEarly(), "not kept: %s", e.GetStatus())
				}
				if t > TurretPlants_SERVO_WAKE {
					turret.Command(turretSent(t), e.GetVolts(), e.GetVolts())
				}
				next += 0.03
			}
			turret.Step(t, 0.001)
		}
		r := e.GetResults()
		must(e.IsDone() && r.ContainsKey("kp_far") && r.ContainsKey("score_after"), "%s", e.GetStatus())
		must(!r.ContainsKey("match_score_before") && !r.ContainsKey("match_score_after"), "course scores of a course never run: %s", jrt.ToString(r))
	})
}
