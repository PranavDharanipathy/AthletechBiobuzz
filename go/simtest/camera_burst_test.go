package simtest

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

// a person, a Driver Station, a laptop and a robot round the real CameraBurst. What the finger really does is kept apart from what the
// packets say: every permit is held against the finger
type burstRig struct {
	b    *robot.CameraBurst
	pads *robot.CameraBurst_Pads
	now  float64

	// the finger, and when it last went down
	finger            bool
	fingerAt, wentUp  float64
	padID             int32
	heardStamp        int64
	stamp             int64
	nextPad, nextBeat float64
	beat              float64 // the SDK's 100 ms on its 40 ms tick
	radio             bool
	loses             func() bool // this pad packet doesn't arrive
	lost              bool
	onItsWay          []latePacket
	late              func() float64 // a lost packet comes after all, this much later; < 0: never

	cable    bool
	nextWant float64
	seen     float64 // tx of the newest STATE the laptop has
	session  string
	burst    int32
	balls    int32
	dist     float64
	speed    float64
	eyes     bool
	stop     bool
	mute     bool

	page                                bool
	other, still, onTarget              bool
	turret, distance, wheel, top, volts float64
	x, y, heading                       float64
	fault                               string
	gamepad                             float64 // what gamepad1 says when a dashboard writes it, else NaN
	steps                               []string
	stepAt                              float64
	last                                string
	permits, starts                     int
	startedAt                           float64
	was                                 bool
	why                                 string
}

type latePacket struct {
	at      float64
	id      int32
	stamp   int64
	trigger float64
}

func newBurstRig() *burstRig {
	r := &burstRig{beat: 0.12, padID: 3, radio: true, cable: true, session: "s1", burst: 1, balls: 4, dist: 45, speed: 1460, eyes: true, page: true, still: true, onTarget: true,
		distance: 45, wheel: 1460, top: 2250, volts: 12, x: 60, y: 118, heading: 270, gamepad: math.NaN(), now: 100, fingerAt: -1e9, wentUp: -1e9}
	r.restart("s1")
	r.nextPad, r.nextBeat, r.nextWant, r.seen = r.now, r.now, r.now, r.now
	r.packet(false)
	return r
}

func (r *burstRig) restart(session string) {
	r.b = robot.NewCameraBurst(session)
	r.pads = robot.NewCameraBurst_Pads()
	r.was = false
}

func (r *burstRig) press(down bool) {
	if down == r.finger {
		return
	}
	r.finger = down
	r.stamp += 7
	if down {
		r.fingerAt = r.now
	} else {
		r.wentUp = r.now
	}
	r.nextPad = min(r.nextPad, r.now+0.04)
}

func (r *burstRig) packet(other bool) {
	v := 0.0
	if r.finger {
		v = 1
	}
	r.pads.Packet(r.now, 1, r.padID, r.stamp, v, other)
	r.heardStamp = r.stamp
}

// the Driver Station until the next loop: a pad every 40 ms while it's held or changed within 1 s, a heartbeat every 100 ms
func (r *burstRig) station(until float64) {
	for {
		for k := 0; k < len(r.onItsWay); k++ {
			if p := r.onItsWay[k]; p.at <= min(r.nextPad, r.nextBeat, until) {
				r.pads.Packet(max(p.at, r.now), 1, p.id, p.stamp, p.trigger, false)
				r.onItsWay = append(r.onItsWay[:k], r.onItsWay[k+1:]...)
				k--
			}
		}
		t := min(r.nextPad, r.nextBeat)
		if t > until {
			return
		}
		r.now = max(r.now, t)
		if r.nextPad <= r.nextBeat {
			if r.radio && (r.finger || r.now-max(r.fingerAt, r.wentUp) < 1) {
				r.lost = !r.lost && r.loses != nil && r.loses()
				if !r.lost {
					r.packet(false)
				} else if r.late != nil {
					if d := r.late(); d >= 0 {
						p := latePacket{r.now + d, r.padID, r.stamp, 0}
						if r.finger {
							p.trigger = 1
						}
						r.onItsWay = append(r.onItsWay, p)
					}
				}
			}
			r.nextPad += 0.04
		} else {
			if r.radio && (r.loses == nil || !r.loses()) {
				r.pads.Heard(r.now)
			}
			r.nextBeat += r.beat
		}
	}
}

func (r *burstRig) want() {
	if r.cable && !r.mute {
		r.b.Want(r.seen, r.session, r.burst, r.balls, r.dist, r.speed, r.eyes, r.stop)
	}
}

func (r *burstRig) loop(dt float64) bool {
	end := r.now + dt
	r.station(end)
	r.now = end
	if r.now >= r.nextWant {
		r.want()
		r.nextWant = r.now + 0.1
	}
	before := r.b.Step().Name()
	if r.page {
		r.b.Update(r.now, r.pads.Trigger(), r.now-r.pads.PacketAt(), r.pads.UpUntil(), r.other, r.still, r.onTarget, r.turret, r.distance, r.wheel, r.top, r.volts, r.x, r.y, r.heading, r.fault)
	} else {
		g := r.pads.Trigger()
		if r.gamepad == r.gamepad {
			g = r.gamepad
		} else if g != g {
			g = 0
		}
		r.b.ByHand(r.now, r.pads.Trigger(), g)
	}
	if r.cable {
		r.seen = r.now + 0.002
	}
	if s := r.b.Step().Name(); s != before || s != r.last {
		if s != "SHOOT" {
			r.stepAt = r.now
		}
		r.last = s
		r.steps = append(r.steps, s)
	}
	r.judge()
	return r.b.Permit()
}

func (r *burstRig) fail(format string, a ...any) {
	if r.why == "" {
		r.why = fmt.Sprintf("t %.3f %s: ", r.now, r.b.Step().Name()) + fmt.Sprintf(format, a...)
	}
}

// never true without a finger that really went down after READY began, whatever the packets, the laptop and the clocks did
func (r *burstRig) judge() {
	p := r.b.Permit()
	if p && !r.was {
		r.starts++
		r.startedAt = r.now
		if r.fingerAt < r.stepAt {
			r.fail("started by a press from %.3f, READY began at %.3f", r.fingerAt, r.stepAt)
		}
	}
	if p {
		r.permits++
		if !r.page {
			r.fail("permit on a by-hand page")
		}
		if !r.finger && r.now-r.wentUp > 0.25+0.31 {
			r.fail("finger up for %.3f s", r.now-r.wentUp)
		}
		if r.b.Step().Name() != "SHOOT" {
			r.fail("permit outside SHOOT")
		}
		if r.now-r.startedAt > 8.31 {
			r.fail("shooting for %.1f s", r.now-r.startedAt)
		}
	}
	r.was = p
}

func (r *burstRig) run(seconds float64) {
	for end := r.now + seconds; r.now < end; {
		r.loop(0.028)
	}
}

func (r *burstRig) until(step string, seconds float64) bool {
	for end := r.now + seconds; r.now < end; {
		r.loop(0.028)
		if r.b.Step().Name() == step {
			return true
		}
	}
	return false
}

func (r *burstRig) is(step string) { jrt.Assert_assertEquals_Object_Object(step, r.b.Step().Name()) }

func (r *burstRig) fine() { jrt.Assert_assertEquals_Object_Object("", r.why) }

func rigAt(step string) *burstRig {
	r := newBurstRig()
	switch step {
	case "WAIT_LAPTOP":
		r.cable = false
	case "DRIVE":
		r.distance = 52
	case "AIM":
		r.wheel = 1300
	case "FAULT":
		r.fault = "TURRET CUT OFF: free it, then Y"
	}
	if !slices.Contains([]string{"SHOOT", "SETTLE", "JUDGE", "DONE"}, step) {
		jrt.Assert_assertTrue_String_boolean(step, r.until(step, 3))
		if step != "READY" {
			r.run(0.5)
		}
		r.is(step)
		return r
	}
	jrt.Assert_assertTrue_boolean(r.until("READY", 3))
	r.run(0.4)
	r.press(true)
	jrt.Assert_assertTrue_boolean(r.until("SHOOT", 0.2))
	r.run(0.5)
	if step == "SHOOT" {
		return r
	}
	r.press(false)
	jrt.Assert_assertTrue_boolean(r.until("SETTLE", 0.2))
	if step == "SETTLE" {
		return r
	}
	jrt.Assert_assertTrue_boolean(r.until("JUDGE", 2))
	if step == "JUDGE" {
		return r
	}
	r.b.Table(1, true, []float64{33, 45, 72}, []float64{1900, 1460, 1500})
	jrt.Assert_assertTrue_boolean(r.b.Confirm(1))
	r.b.Saved(1, "")
	r.is("DONE")
	return r
}

type stopCause struct {
	name, end string
	do, undo  func(*burstRig)
	// seconds from the cause to shut, with loops of 28 ms
	within float64
}

var stopCauses = []stopCause{
	{"trigger let go", "trigger let go", func(r *burstRig) { r.press(false) }, func(r *burstRig) {}, 0.1},
	{"radio lost, finger down", "Driver Hub or gamepad lost", func(r *burstRig) { r.radio = false }, func(r *burstRig) { r.radio = true }, 0.32},
	{"pad unplugged", "trigger let go", func(r *burstRig) { r.pads.Packet(r.now, 1, -2, r.stamp+1, 0, false); r.radio = false }, func(r *burstRig) { r.radio = true }, 0.03},
	{"another button", "a stick or another button", func(r *burstRig) { r.other = true }, func(r *burstRig) { r.other = false }, 0.03},
	{"STOP", "STOP on the laptop", func(r *burstRig) { r.stop = true }, func(r *burstRig) { r.stop = false }, 0.14},
	{"cable pulled, connection closed", "laptop silent or unplugged", func(r *burstRig) { r.cable = false; r.b.Gone() }, func(r *burstRig) { r.cable = true }, 0.03},
	{"laptop asleep", "laptop silent or unplugged", func(r *burstRig) { r.mute = true }, func(r *burstRig) { r.mute = false }, 0.46},
	{"vision frozen", "the laptop doesn't see the HIVE", func(r *burstRig) { r.eyes = false }, func(r *burstRig) { r.eyes = true }, 0.14},
	{"WANTs stuck in the cable", "laptop silent or unplugged", func(r *burstRig) {
		r.seen -= 5
		r.b.Want(r.seen, r.session, r.burst, 4, 45, 1460, true, false)
		r.mute = true
	}, func(r *burstRig) { r.mute = false }, 0.46},
	{"robot pushed", "the robot moved", func(r *burstRig) { r.x += 1.2 }, func(r *burstRig) {}, 0.03},
	{"robot turned", "the robot moved", func(r *burstRig) { r.heading += 2.5 }, func(r *burstRig) {}, 0.03},
	{"turret off", "turret off the aim", func(r *burstRig) { r.turret = -4.5 }, func(r *burstRig) { r.turret = 0 }, 0.03},
	{"turret aim unknown", "turret off the aim", func(r *burstRig) { r.turret = math.NaN() }, func(r *burstRig) { r.turret = 0 }, 0.03},
	{"a fault", "FLYWHEEL OVERSPEED", func(r *burstRig) { r.fault = "FLYWHEEL OVERSPEED" }, func(r *burstRig) { r.fault = "" }, 0.03},
	{"battery", "BATTERY 9.4 V: charge it", func(r *burstRig) { r.volts = 9.4 }, func(r *burstRig) { r.volts = 12 }, 0.03},
	{"position unknown", "the robot moved", func(r *burstRig) { r.x = math.NaN() }, func(r *burstRig) { r.x = 60 }, 0.03},
	{"all balls seen", "all seen", func(r *burstRig) { r.burst = 0 }, func(r *burstRig) { r.burst = 1 }, 0.14},
	{"8 s", "time is up", func(r *burstRig) { r.run(7.7) }, func(r *burstRig) {}, 8.05},
}

func TestCameraBurstTest_everyStopCauseShutsForGood(t *testing.T) {
	jrt.RunTest(t, "CameraBurstTest.everyStopCauseShutsForGood", func(run *jrt.TestRun) {
		run.Test(func() {
			for _, c := range stopCauses {
				r := rigAt("SHOOT")
				from := r.now
				c.do(r)
				for r.loop(0.028) {
					if r.now-from > c.within {
						break
					}
				}
				jrt.Assert_assertFalse_String_boolean(c.name, r.b.Permit())
				jrt.Assert_assertTrue_String_boolean(fmt.Sprintf("%s: shut after %.3f s", c.name, r.now-from), r.now-from <= c.within)
				jrt.Assert_assertEquals_String_Object_Object(c.name, c.end, r.b.EndReason())
				// gone again with the finger still down: the same burst never goes on, nor does a new one
				c.undo(r)
				starts := r.starts
				r.run(3)
				r.burst = 2
				r.run(12)
				jrt.Assert_assertEquals_String_long_long(c.name+": went on", int64(starts), int64(r.starts))
				// a new press does
				r.x, r.heading, r.fault = 60, 270, ""
				r.press(false)
				r.run(0.5)
				jrt.Assert_assertTrue_String_boolean(c.name+": READY for a new burst", r.b.Step().Name() == "READY" || r.until("READY", 15))
				r.run(0.4)
				r.press(true)
				r.run(0.3)
				jrt.Assert_assertEquals_String_long_long(c.name+": a new press", int64(starts+1), int64(r.starts))
				r.fine()
			}
		})
	})
}

func TestCameraBurstTest_everyStopCauseOnEveryStep(t *testing.T) {
	jrt.RunTest(t, "CameraBurstTest.everyStopCauseOnEveryStep", func(run *jrt.TestRun) {
		run.Test(func() {
			for _, step := range []string{"WAIT_LAPTOP", "DRIVE", "AIM", "READY", "SETTLE", "JUDGE", "DONE", "FAULT"} {
				for _, c := range stopCauses {
					for _, held := range []bool{false, true} {
						r := rigAt(step)
						starts := r.starts
						if c.name == "8 s" {
							continue
						}
						c.do(r)
						r.burst = max(r.burst, 2)
						if c.name == "all balls seen" {
							r.burst = 0
						}
						r.press(held || c.name == "radio lost, finger down")
						// the finger goes down in the same loop as the cause, before any packet could say so
						for range 40 {
							jrt.Assert_assertFalse_String_boolean(step+" "+c.name, r.loop(0.028) && c.name != "robot pushed" && c.name != "robot turned" && c.name != "trigger let go")
						}
						if held && (c.name == "robot pushed" || c.name == "robot turned" || c.name == "trigger let go") {
							// not in the way outside a burst: only READY may have started one
							jrt.Assert_assertTrue_String_boolean(step+" "+c.name, r.starts == starts || step == "READY")
						} else {
							jrt.Assert_assertEquals_String_long_long(step+" "+c.name, int64(starts), int64(r.starts))
						}
						r.fine()
					}
				}
			}
		})
	})
}

// "surely up until" is never later than the finger really went down: pads on a 40 ms tick, beats every 120 ms, up to two pad packets
// lost in a row, beats lost, the radio gone for up to 0.6 s
func TestCameraBurstTest_upIsNeverBelievedTooLong(t *testing.T) {
	jrt.RunTest(t, "CameraBurstTest.upIsNeverBelievedTooLong", func(run *jrt.TestRun) {
		run.Test(func() {
			presses, known := 0, 0
			for i := range 3000 {
				rng := rand.New(rand.NewPCG(uint64(i), 11))
				pads := robot.NewCameraBurst_Pads()
				tick, beat, change := rng.Float64()*0.04, rng.Float64()*0.12, 1.0
				finger, downAt, changedAt, stamp, lost, outUntil := false, -1.0, 0.0, int64(0), 0, 0.0
				seen := -1.0
				for now := 0.0; now < 20; {
					now = min(tick, beat, change)
					switch now {
					case change:
						finger = !finger
						changedAt = now
						stamp++
						if finger {
							downAt = now
							presses++
						}
						change += 0.05 + 2.5*rng.Float64()*rng.Float64()
						if rng.IntN(3) == 0 {
							outUntil = now + 0.6*rng.Float64() - 0.2
						}
					case tick:
						tick += 0.04
						if !finger && now-changedAt > 1 || now < outUntil {
							continue
						}
						if lost < 2 && rng.IntN(4) == 0 {
							lost++
							continue
						}
						lost = 0
						v := 0.0
						if finger {
							v = 1
						}
						pads.Packet(now, 1, 3, stamp, v, false)
					case beat:
						beat += 0.12
						if now >= outUntil && rng.IntN(8) > 0 {
							pads.Heard(now)
						}
					}
					if u := pads.UpUntil(); finger && u > 0 {
						jrt.Assert_assertTrue_String_boolean(fmt.Sprintf("seed %d: finger down at %.3f, believed up until %.3f", i, downAt, u), u <= downAt)
						if seen != downAt {
							seen = downAt
							known++
						}
					}
				}
			}
			fmt.Printf("%d presses, %d of them clean\n", presses, known)
			jrt.Assert_assertTrue_boolean(known > presses/4)
		})
	})
}

// the blocker stood open all that time and nobody could shut it: whatever the pad and the laptop say now, it's over
func TestCameraBurstTest_aHungLoopEndsIt(t *testing.T) {
	jrt.RunTest(t, "CameraBurstTest.aHungLoopEndsIt", func(run *jrt.TestRun) {
		run.Test(func() {
			r := rigAt("SHOOT")
			r.nextWant = r.now
			jrt.Assert_assertTrue_String_boolean("0.29 s goes on", r.loop(0.29))
			r.run(0.2)
			r.nextWant = r.now
			jrt.Assert_assertFalse_String_boolean("0.32 s", r.loop(0.32))
			jrt.Assert_assertEquals_Object_Object("the robot's loop hung", r.b.EndReason())
			starts := r.starts
			r.burst = 2
			r.run(12)
			jrt.Assert_assertEquals_String_long_long("finger still down", int64(starts), int64(r.starts))

			// nor does a press start one that was first seen after such a gap
			r = rigAt("READY")
			r.run(0.4)
			r.press(true)
			r.nextWant = r.now
			jrt.Assert_assertFalse_boolean(r.loop(0.32))
			r.run(3)
			jrt.Assert_assertEquals_long_long(0, int64(r.starts))
			r.press(false)
			r.run(0.5)
			r.press(true)
			r.run(0.3)
			jrt.Assert_assertEquals_long_long(1, int64(r.starts))
			r.fine()
		})
	})
}

func TestCameraBurstTest_onlyAFreshPressStarts(t *testing.T) {
	jrt.RunTest(t, "CameraBurstTest.onlyAFreshPressStarts", func(run *jrt.TestRun) {
		run.Test(func() {
			ready := func() *burstRig {
				r := rigAt("READY")
				r.run(0.4)
				jrt.Assert_assertEquals_Object_Object("HOLD RIGHT TRIGGER", r.b.Line())
				return r
			}
			none := func(what string, r *burstRig, seconds float64) {
				starts := r.starts
				r.run(seconds)
				jrt.Assert_assertEquals_String_long_long(what, int64(starts), int64(r.starts))
				r.fine()
			}

			r := newBurstRig()
			r.press(true)
			none("held from INIT on", r, 10)
			jrt.Assert_assertEquals_Object_Object("LET GO, then hold RIGHT TRIGGER", r.b.Line())

			r = rigAt("AIM")
			r.press(true)
			r.wheel = 1460
			none("held since AIM", r, 5)

			r = ready()
			r.radio = false
			r.run(0.6)
			r.press(true)
			r.run(1.5)
			r.radio = true
			none("pressed while the radio was gone", r, 3)

			r = ready()
			r.pads.Packet(r.now, 1, -2, r.stamp, 0, false)
			r.gamepad = 1
			for k := range 40 {
				r.pads.Packet(r.now+0.001, 1, -2, r.stamp+int64(k), 1, false)
				jrt.Assert_assertFalse_boolean(r.loop(0.028))
			}
			none("made-up packets with a trigger", r, 1)

			r = ready()
			for range 60 {
				r.pads.Packet(r.now+0.001, 1, -1, r.stamp, 1, false)
				jrt.Assert_assertFalse_boolean(r.loop(0.028))
			}

			r = ready()
			r.pads.Packet(r.now+0.001, 1, 9, 5, 1, false)
			jrt.Assert_assertFalse_String_boolean("another pad, already held", r.loop(0.028))

			r = ready()
			r.pads.Packet(r.now+0.001, 2, 3, r.stamp, 1, false)
			jrt.Assert_assertFalse_String_boolean("gamepad 2", r.loop(0.028))

			r = ready()
			r.pads.Packet(r.now+0.001, 1, 3, r.stamp-1, 1, false)
			jrt.Assert_assertFalse_String_boolean("a packet from before", r.loop(0.028))

			// one stray that was lost for a while, held, and as new as any
			r = ready()
			r.pads.Packet(r.now+0.001, 1, 3, r.stamp+50, 1, false)
			none("one stray", r, 3)

			r = ready()
			r.other = true
			r.press(true)
			r.run(0.3)
			r.other = false
			none("a press with a stick in its way is used up", r, 2)

			// slowly pulled, seen half way: still one press
			r = ready()
			r.press(true)
			r.pads.Packet(r.now+0.001, 1, 3, r.stamp, 0.15, false)
			r.run(0.2)
			jrt.Assert_assertEquals_long_long(1, int64(r.starts))
			// and let go half way is let go
			r.pads.Packet(r.now+0.001, 1, 3, r.stamp, 0.15, false)
			jrt.Assert_assertFalse_boolean(r.loop(0.001))
			r.fine()

			for _, change := range []string{"speed", "burst", "wheel", "moved off", "laptop back"} {
				r = ready()
				r.press(true)
				switch change {
				case "speed":
					r.speed = 1465
				case "burst":
					r.burst = 3
				case "wheel":
					r.wheel = 1300
				case "moved off":
					r.distance = 60
				case "laptop back":
					r.b.Gone()
				}
				// the change is there before the packet
				r.want()
				r.loop(0.001)
				r.wheel, r.distance = 1460, 45
				none("READY left by "+change+" with the finger down", r, 4)
			}
		})
	})
}

func TestCameraBurstTest_pageChangesAndRestarts(t *testing.T) {
	jrt.RunTest(t, "CameraBurstTest.pageChangesAndRestarts", func(run *jrt.TestRun) {
		run.Test(func() {
			// to a by-hand page with the finger down: nothing until it was up
			r := rigAt("SHOOT")
			r.page = false
			r.b.LeavePage(r.now)
			for range 100 {
				r.loop(0.028)
				jrt.Assert_assertFalse_boolean(r.b.ByHand(r.now, r.pads.Trigger(), 1))
				jrt.Assert_assertFalse_boolean(r.b.Permit())
			}
			// gamepad1 says up but the last packet down, and the other way round
			jrt.Assert_assertFalse_boolean(r.b.ByHand(r.now, 1, 0))
			jrt.Assert_assertFalse_boolean(r.b.ByHand(r.now, 0, 1))
			r.press(false)
			r.run(0.2)
			jrt.Assert_assertTrue_boolean(r.b.ByHand(r.now, r.pads.Trigger(), 0))
			// stays, as the by-hand pages always were
			jrt.Assert_assertTrue_boolean(r.b.ByHand(r.now, 1, 1))
			// back with the finger down
			r.press(true)
			r.run(0.1)
			r.b.LeavePage(r.now)
			r.page = true
			r.burst = 2
			starts := r.starts
			r.run(12)
			jrt.Assert_assertEquals_long_long(int64(starts), int64(r.starts))

			// OpMode started again, finger down all the time, the laptop still sends the old session, then the new one
			r = rigAt("SHOOT")
			r.restart("s2")
			starts = r.starts
			r.burst = 7
			r.run(3)
			r.is("WAIT_LAPTOP")
			r.session = "s2"
			r.run(12)
			jrt.Assert_assertEquals_long_long(int64(starts), int64(r.starts))
			r.fine()
		})
	})
}

func TestCameraBurstTest_wishesThatDontCount(t *testing.T) {
	jrt.RunTest(t, "CameraBurstTest.wishesThatDontCount", func(run *jrt.TestRun) {
		run.Test(func() {
			never := func(what string, set func(*burstRig)) {
				r := newBurstRig()
				set(r)
				for range 200 {
					r.loop(0.028)
					jrt.Assert_assertFalse_String_boolean(what, r.b.Step().Name() == "READY")
				}
			}
			never("another session", func(r *burstRig) { r.session = "s0" })
			never("no balls", func(r *burstRig) { r.balls = 0 })
			never("five balls", func(r *burstRig) { r.balls = 5 })
			never("number 0", func(r *burstRig) { r.burst = 0 })
			never("speed NaN", func(r *burstRig) { r.speed = math.NaN() })
			never("too fast for the wheel", func(r *burstRig) { r.top = 1400 })
			never("top unknown", func(r *burstRig) { r.top = math.NaN() })
			never("13 % over the table", func(r *burstRig) { r.speed = 1468 * 1.13; r.wheel = r.speed })
			never("13 % under the table", func(r *burstRig) { r.speed = 1468 * 0.87; r.wheel = r.speed })
			never("distance unknown", func(r *burstRig) { r.distance = math.NaN() })
			never("4.1 in off", func(r *burstRig) { r.distance = 49.1 })
			never("out of range", func(r *burstRig) { r.distance, r.dist = 76, 74 })
			never("moving", func(r *burstRig) { r.still = false })
			never("turret aiming", func(r *burstRig) { r.onTarget = false })
			never("battery 10.4", func(r *burstRig) { r.volts = 10.4 })
			never("battery unknown", func(r *burstRig) { r.volts = math.NaN() })
			never("wheel 26 off", func(r *burstRig) { r.wheel = 1486.1 })
			never("wheel unknown", func(r *burstRig) { r.wheel = math.NaN() })
			never("blind", func(r *burstRig) { r.eyes = false })
			never("stopped", func(r *burstRig) { r.stop = true })
			never("a STATE from the future", func(r *burstRig) {
				r.mute = true
				for k := range 100 {
					r.b.Want(1e9+float64(k), "s1", 1, 4, 45, 1460, true, false)
				}
			})
			never("seen NaN", func(r *burstRig) { r.mute = true; r.b.Want(math.NaN(), "s1", 1, 4, 45, 1460, true, false) })

			// a number is shot once, a smaller one never
			r := rigAt("JUDGE")
			r.run(12)
			jrt.Assert_assertEquals_long_long(1, int64(r.b.Spent()))
			jrt.Assert_assertFalse_boolean(r.b.Step().Name() == "READY")
			r.burst = 5
			jrt.Assert_assertTrue_boolean(r.until("READY", 3))
			r.burst = 4
			r.run(1)
			jrt.Assert_assertTrue_boolean(r.until("READY", 3))
			// STOP uses up what was wished for. 5 was never shot, so it still can be
			r.stop = true
			r.run(0.3)
			r.stop = false
			r.run(3)
			jrt.Assert_assertEquals_long_long(4, int64(r.b.Spent()))
			jrt.Assert_assertFalse_boolean(r.b.Step().Name() == "READY")
			r.burst = 5
			jrt.Assert_assertTrue_boolean(r.until("READY", 3))
		})
	})
}

func TestCameraBurstTest_theWheel(t *testing.T) {
	jrt.RunTest(t, "CameraBurstTest.theWheel", func(run *jrt.TestRun) {
		run.Test(func() {
			r := rigAt("DRIVE")
			same := func(what string, v float64) {
				jrt.Assert_assertEquals_String_double_double_double(what, v, r.b.Speed(), 0)
			}
			same("asked", 1460)
			r.speed = 900
			r.run(0.3)
			same("never under 1200", 1200)
			r.speed = 9999
			r.run(0.3)
			same("never over the wheel's top", 2250)
			r.top = 2100
			r.run(0.3)
			same("nor its measured one", 2100)
			r.speed = math.NaN()
			r.run(0.3)
			same("NaN", 0)
			r.speed = 1460
			r.run(0.3)
			r.cable = false
			r.run(9)
			same("laptop silent 9 s", 1460)
			r.run(1.5)
			same("laptop silent 10.5 s", 0)
			r = rigAt("SHOOT")
			r.speed = 1500
			r.run(0.3)
			same("frozen in a burst", 1460)
			r.press(false)
			r.run(0.3)
			r.is("SETTLE")
			same("and in SETTLE", 1460)
			r = rigAt("READY")
			r.stop = true
			r.run(0.2)
			same("STOP", 0)
			r = rigAt("FAULT")
			same("a fault", 0)
		})
	})
}

func TestCameraBurstTest_tables(t *testing.T) {
	jrt.RunTest(t, "CameraBurstTest.tables", func(run *jrt.TestRun) {
		run.Test(func() {
			var d, v []float64
			for x := 33.0; x <= 72; x += 1.5 {
				d, v = append(d, x), append(v, 1430.04+0.55*(x-50)*(x-50))
			}
			r := rigAt("DRIVE")
			r.b.Table(3, true, d, v)
			jrt.Assert_assertEquals_Object_Object("", r.b.TableProblem())
			echo := r.b.Echo()
			jrt.Assert_assertEquals_long_long(79, int64(len(echo)))
			for k := range v {
				jrt.Assert_assertEquals_double_double_double(math.Round(v[k]*10)/10, echo[3*k], 1e-9)
			}
			r.b.Table(3, true, d[:5], v[:5])
			jrt.Assert_assertEquals_String_long_long("the same id again changes nothing", 27, int64(r.b.Distances().Size()))
			jrt.Assert_assertFalse_boolean(r.b.Confirm(2))
			jrt.Assert_assertTrue_boolean(r.b.Confirm(3))
			jrt.Assert_assertFalse_String_boolean("once", r.b.Confirm(3))
			r.b.Saved(3, "card full")
			jrt.Assert_assertEquals_long_long(0, int64(r.b.SavedId()))
			jrt.Assert_assertEquals_Object_Object("card full", r.b.TableProblem())

			with := func(k int, x float64, of []float64) []float64 {
				c := slices.Clone(of)
				c[k] = x
				return c
			}
			bad := func(what string, d, v []float64) {
				r := rigAt("DRIVE")
				r.b.Table(1, true, d, v)
				jrt.Assert_assertTrue_String_boolean(what, r.b.TableProblem() != "" && len(r.b.Echo()) == 0 && !r.b.Confirm(1))
				jrt.Assert_assertTrue_String_boolean(what, r.b.Distances().IsEmpty())
			}
			bad("one point", d[:1], v[:1])
			bad("not one speed each", d, v[1:])
			bad("a distance twice", with(4, d[3], d), v)
			bad("same after rounding", with(4, d[3]+0.04, d), v)
			bad("NaN", d, with(4, math.NaN(), v))
			bad("NaN distance", with(4, math.NaN(), d), v)
			bad("infinite", d, with(4, math.Inf(1), v))
			bad("under 800", d, with(12, 799, v))
			bad("over 2250", d, with(0, 2251, v))
			bad("too close", with(0, 29.9, d), v)
			bad("too far", with(26, 75.1, d), v)
			bad("a second dip", d, with(20, v[19]-5, v))
			long := make([]float64, 41)
			for k := range long {
				long[k] = 31 + float64(k)
			}
			bad("41 points", long, make([]float64, 41))

			// not while a burst hangs on the old one
			for _, step := range []string{"READY", "SHOOT", "SETTLE"} {
				r := rigAt(step)
				r.b.Table(1, true, d, v)
				jrt.Assert_assertEquals_String_long_long(step, 0, int64(r.b.EchoId()))
			}
			r = rigAt("DRIVE")
			r.b.Table(1, true, d, v)
			r.distance = 45
			jrt.Assert_assertTrue_boolean(r.until("READY", 3))
			jrt.Assert_assertFalse_String_boolean("no saving in a burst", r.b.Confirm(1))
		})
	})
}

func gapsOfTheTunerRun() []float64 {
	dir := jrt.NewFile_String("../logs/RobotLog/20280629-185540-FlywheelInterpolationTuner")
	lines := jrt.Files_readAllLines(jrt.NewFile_File_String(dir, "channels.tsv").ToPath(), jrt.StandardCharsets_UTF_8)
	at := replayColumns(dir, lines.Size()-1, 0)[0]
	gaps := make([]float64, 0, len(at))
	for k := 1; k < len(at); k++ {
		gaps = append(gaps, at[k]-at[k-1])
	}
	return gaps
}

// every way to lose the person or the laptop, with the loop times the tuner really had
func TestCameraBurstTest_shutsInTimeOnLoggedLoops(t *testing.T) {
	jrt.RunTest(t, "CameraBurstTest.shutsInTimeOnLoggedLoops", func(run *jrt.TestRun) {
		run.Test(func() {
			gaps := gapsOfTheTunerRun()
			longest := slices.Max(gaps)
			jrt.Assert_assertTrue_boolean(len(gaps) > 10000 && longest > 0.1 && longest < 0.3)
			rng := rand.New(rand.NewPCG(1, 2))
			for _, c := range []struct {
				name  string
				do    func(*burstRig)
				usual float64 // DESIGN 8's words, for 95 in 100
				limit float64 // and the longest loop on top of the rule itself
			}{
				{"let go", func(r *burstRig) { r.press(false) }, 0.1, 0.04},
				{"Driver Hub lost", func(r *burstRig) { r.radio = false }, 0.35, 0.25},
				{"cable pulled, nobody notices", func(r *burstRig) { r.cable = false }, 0.5, 0.4},
			} {
				var took []float64
				for range 1500 {
					r := rigAt("SHOOT")
					k := rng.IntN(len(gaps) - 200)
					for range 10 {
						r.loop(gaps[k])
						k++
					}
					if !r.b.Permit() {
						continue
					}
					// somewhere inside the loop
					within := rng.Float64() * gaps[k]
					r.station(r.now + within)
					from := r.now
					c.do(r)
					rest := max(gaps[k]-within, 1e-4)
					for r.loop(rest) {
						k++
						rest = gaps[k]
					}
					took = append(took, r.now-from)
					r.fine()
				}
				slices.Sort(took)
				p95 := took[len(took)*95/100]
				fmt.Printf("%s: %d times, half %.3f s, 95 %% %.3f s, longest %.3f s\n", c.name, len(took), took[len(took)/2], p95, took[len(took)-1])
				jrt.Assert_assertTrue_String_boolean(c.name, len(took) > 1000)
				jrt.Assert_assertTrue_String_boolean(fmt.Sprintf("%s: 95 %% within %.3f s", c.name, p95), p95 <= c.usual)
				jrt.Assert_assertTrue_String_boolean(fmt.Sprintf("%s: longest %.3f s", c.name, took[len(took)-1]), took[len(took)-1] <= c.limit+longest+1e-6)
			}
		})
	})
}

// everything at once, at random: the finger, the radio, made-up and late packets, pads swapped, a dashboard, the cable, old and
// doubled WANTs, restarts, pages, hung loops, a robot that is pushed
func TestCameraBurstTest_nothingShootsWithoutThePerson(t *testing.T) {
	jrt.RunTest(t, "CameraBurstTest.nothingShootsWithoutThePerson", func(run *jrt.TestRun) {
		run.Test(func() {
			type result struct {
				why           string
				starts, loops int
			}
			starts, loops := 0, 0
			for i, got := range atOnce(400, func(i int32) result {
				rng := rand.New(rand.NewPCG(uint64(i), 77))
				r := newBurstRig()
				r.loses = func() bool { return rng.IntN(10) == 0 }
				r.late = func() float64 { return 0.3*rng.Float64() - 0.1 }
				n := 0
				var old [][3]float64 // seen, burst, speed
				for ; n < 6000 && r.why == ""; n++ {
					chance := func(p float64) bool { return rng.Float64() < p }
					if chance(0.03) {
						r.press(!r.finger)
					}
					if chance(0.004) {
						r.radio = !r.radio
					}
					if !r.radio && chance(0.05) {
						r.radio = true
					}
					if chance(0.004) {
						r.padID = 3 + rng.Int32N(2)
					}
					if chance(0.01) {
						// made up by the Driver Station, or not its own: whatever they say, no finger
						r.pads.Packet(r.now, 1, -1-rng.Int32N(2), r.stamp+int64(rng.IntN(9)-4), float64(rng.IntN(2)), false)
					}
					if chance(0.01) && !r.finger && r.heardStamp > 0 {
						// from before the newest that came, and it says held
						r.pads.Packet(r.now, 1, r.padID, r.heardStamp-1-int64(rng.IntN(20)), 1, false)
					}
					if chance(0.01) {
						r.pads.Packet(r.now, 2, 5, 1, 1, false)
					}
					if chance(0.004) {
						r.cable = !r.cable
						if !r.cable && chance(0.5) {
							r.b.Gone()
						}
					}
					if !r.cable && chance(0.05) {
						r.cable = true
					}
					old = append(old, [3]float64{r.seen, float64(r.burst), r.speed})
					if chance(0.02) {
						o := old[rng.IntN(len(old))]
						r.b.Want(o[0], r.session, int32(o[1])+rng.Int32N(3), 4, r.dist, o[2], true, false)
					}
					if chance(0.02) {
						r.b.Want(r.now*rng.Float64()*3, "s1", rng.Int32N(1000)-5, rng.Int32N(6), 30+45*rng.Float64(), 3000*rng.Float64(), chance(0.5), chance(0.1))
					}
					if chance(0.02) || r.b.Step().Name() == "JUDGE" && chance(0.1) {
						r.burst = r.b.Spent() + 1
					}
					r.stop = chance(0.002) || r.stop && chance(0.8)
					r.eyes = !chance(0.004)
					r.other = chance(0.002)
					r.turret = 2 * rng.NormFloat64() * rng.Float64()
					r.wheel = r.speed + 20*rng.NormFloat64()*rng.Float64()
					if chance(0.002) {
						r.x += rng.Float64() * 3
					}
					if chance(0.001) {
						r.fault = "FLYWHEEL OVERSPEED"
					} else if chance(0.1) {
						r.fault = ""
					}
					if r.page && chance(0.001) {
						r.page = false
						r.b.LeavePage(r.now)
						r.stepAt = r.now
					} else if !r.page && chance(0.05) {
						r.page = true
					}
					if chance(0.0005) {
						s := fmt.Sprint("s", n)
						r.restart(s)
						r.heardStamp, r.onItsWay = 0, nil
						r.session = s
						r.stepAt = r.now
					}
					dt := 0.02 + 0.02*rng.Float64()
					if chance(0.01) {
						dt = rng.Float64() * 0.6
					}
					r.loop(dt)
				}
				return result{r.why, r.starts, n}
			}) {
				jrt.Assert_assertEquals_String_Object_Object(fmt.Sprint("seed ", i), "", got.why)
				starts += got.starts
				loops += got.loops
			}
			fmt.Printf("%d loops, %d bursts\n", loops, starts)
			// or it proves nothing
			jrt.Assert_assertTrue_boolean(starts > 2000)
		})
	})
}

// the other side of being strict: on a radio that loses packets a person who does it right gets the burst
func TestCameraBurstTest_aPersonGetsTheirBurst(t *testing.T) {
	jrt.RunTest(t, "CameraBurstTest.aPersonGetsTheirBurst", func(run *jrt.TestRun) {
		run.Test(func() {
			for _, c := range []struct {
				loss, least float64
			}{{0, 1}, {0.02, 0.99}, {0.1, 0.9}} {
				rng, good := rand.New(rand.NewPCG(9, uint64(100*c.loss))), 0
				for range 1000 {
					r := newBurstRig()
					r.loses = func() bool { return rng.Float64() < c.loss }
					r.wheel = 1300
					r.run(5 * rng.Float64())
					r.wheel = 1460
					for r.b.Step().Name() != "READY" || r.b.Line() != "HOLD RIGHT TRIGGER" {
						r.loop(0.028)
					}
					r.run(0.15 + 3*rng.Float64())
					r.press(true)
					r.run(0.3)
					good += r.starts
					r.fine()
				}
				fmt.Printf("%.0f %% lost: %d of 1000 presses shoot\n", 100*c.loss, good)
				jrt.Assert_assertTrue_boolean(float64(good) >= 1000*c.least)
			}
		})
	})
}

func parseWant(s string) *robot.ShotWire_Want {
	return robot.ShotWire_parse([]byte(s), 0, int32(len(s)))
}

const goodWant = `{"v":1,"session":"s1","app":"a","seq":118,"seen":812.409870,"eyes":1,"stop":0,"burst":4,"balls":4,"dist":54.0,"speed":1455.0,"side":"right","l1":"DRIVE TO 54 in","l2":"3 IN, 1 SHORT","table_id":2,"ok":1,"echo_ok":0,"d":[33,45.5,7.2e1],"s":[1900, 1460 ,1500],"shots":"45.0:1460:0:4:0:0:0"}`

func TestShotWireTest_want(t *testing.T) {
	jrt.RunTest(t, "ShotWireTest.want", func(run *jrt.TestRun) {
		run.Test(func() {
			w := parseWant(goodWant)
			got := fmt.Sprint(w.Session, w.App, w.Seq, w.Seen, w.Eyes, w.Stop, w.Burst, w.Balls, w.Distance, w.Speed, w.Side, w.Line1, w.Line2, w.TableId, w.Ok, w.EchoOk, w.D, w.S, w.Shots)
			jrt.Assert_assertEquals_Object_Object(fmt.Sprint("s1", "a", 118, 812.40987, true, false, 4, 4, 54.0, 1455.0, "right", "DRIVE TO 54 in", "3 IN, 1 SHORT", 2, true, 0, []float64{33, 45.5, 72}, []float64{1900, 1460, 1500}, "45.0:1460:0:4:0:0:0"), got)

			least := `{"v":1,"session":"","seq":0,"seen":0,"eyes":0,"stop":0}`
			w = parseWant(least)
			jrt.Assert_assertTrue_boolean(w != nil && w.Burst == 0 && w.Speed != w.Speed && w.Distance != w.Distance && len(w.D) == 0 && !w.Eyes)
			for _, key := range []string{`"v":1`, `"session":""`, `"seq":0`, `"seen":0`, `"eyes":0`, `"stop":0`} {
				cut := strings.NewReplacer(","+key, "", key+",", "").Replace(least)
				jrt.Assert_assertTrue_String_boolean(cut, cut != least && parseWant(cut) == nil)
			}
			// only a plain 0 goes on, only a plain 1 sees
			jrt.Assert_assertTrue_boolean(parseWant(strings.Replace(least, `"stop":0`, `"stop":0.5`, 1)).Stop)
			jrt.Assert_assertFalse_boolean(parseWant(strings.Replace(least, `"eyes":0`, `"eyes":2`, 1)).Eyes)
			for _, bad := range []string{
				"", "{", "{}", "[]", "x", least + "}", least + least, strings.Replace(least, `"seen":0`, `"seen":NaN`, 1), strings.Replace(least, `"seen":0`, `"seen":1e999`, 1),
				strings.Replace(least, `"stop":0`, `"stop":0,"stop":0`, 1), strings.Replace(least, `"stop":0`, `"stop":{}`, 1), strings.Replace(least, `"stop":0`, `"stop":false`, 1), strings.Replace(least, `"stop":0`, `"stop":null`, 1),
				strings.Replace(least, `"seen":0`, `"seen":"0"`, 1), strings.Replace(least, `"seen":0`, `"seen":0x10`, 1), strings.Replace(least, `"seen":0`, `"seen":1d`, 1), strings.Replace(least, `"v":1`, `"v":2`, 1),
				strings.Replace(goodWant, "[33,", "[33,,", 1), strings.Replace(goodWant, "[33,", "[null,", 1), strings.Replace(goodWant, `"right"`, "\"ri\x07ght\"", 1), strings.Replace(goodWant, `"right"`, "\"r\xc3\xa9\"", 1),
				strings.Replace(goodWant, `"right"`, `"\u12"`, 1), strings.Replace(goodWant, `"right"`, `"right`, 1), strings.Replace(goodWant, `"shots":"`, `"shots":"`+strings.Repeat("x", 4096), 1),
			} {
				jrt.Assert_assertTrue_String_boolean(bad, parseWant(bad) == nil)
			}
			jrt.Assert_assertEquals_Object_Object("r?t", parseWant(strings.Replace(goodWant, `"right"`, `"r\u00e9t"`, 1)).Side)
			jrt.Assert_assertTrue_boolean(math.IsNaN(parseWant(strings.Replace(goodWant, `"dist":54.0`, `"dist":null`, 1)).Distance))
			long := parseWant(strings.Replace(goodWant, "DRIVE TO 54 in", strings.Repeat("W", 200), 1))
			jrt.Assert_assertEquals_long_long(60, int64(len(long.Line1)))

			// between two loops a STOP and a blind moment aren't lost
			stop, blind, last := parseWant(goodWant), parseWant(goodWant), parseWant(goodWant)
			stop.Stop, blind.Eyes, last.Burst = true, false, 9
			m := robot.ShotWire_merge(robot.ShotWire_merge(robot.ShotWire_merge(nil, stop), blind), last)
			jrt.Assert_assertTrue_boolean(m.Stop && !m.Eyes && m.Burst == 9)
		})
	})
}

func TestShotWireTest_hundredThousandBrokenLines(t *testing.T) {
	jrt.RunTest(t, "ShotWireTest.hundredThousandBrokenLines", func(run *jrt.TestRun) {
		run.Test(func() {
			rng := rand.New(rand.NewPCG(5, 6))
			good := 0
			r := rigAt("READY")
			for k := range 100000 {
				var line []byte
				if k%2 == 0 {
					line = make([]byte, rng.IntN(300))
					for i := range line {
						line[i] = byte(rng.IntN(256))
					}
				} else {
					line = []byte(goodWant)
					for range 1 + rng.IntN(4) {
						i := rng.IntN(len(line))
						switch rng.IntN(3) {
						case 0:
							line[i] = byte(rng.IntN(256))
						case 1:
							line = append(line[:i], line[i+1:]...)
						default:
							line = append(line[:i], line[min(i+rng.IntN(40), len(line)-1):]...)
						}
					}
				}
				w := robot.ShotWire_parse(line, 0, int32(len(line)))
				if w == nil {
					continue
				}
				good++
				jrt.Assert_assertTrue_boolean(w.Seen == w.Seen && !math.IsInf(w.Seen, 0) && w.Burst >= 0 && len(w.Line1) <= 60)
				r.b.Want(w.Seen, w.Session, w.Burst, w.Balls, w.Distance, w.Speed, w.Eyes, w.Stop)
				if len(w.D) > 0 {
					r.b.Table(w.TableId, w.Ok, w.D, w.S)
				}
				jrt.Assert_assertFalse_boolean(r.loop(0.001))
			}
			fmt.Printf("%d of 100000 were still a WANT\n", good)
			jrt.Assert_assertTrue_boolean(good > 1000 && r.starts == 0)
			r.fine()
		})
	})
}

func TestShotWireTest_state(t *testing.T) {
	jrt.RunTest(t, "ShotWireTest.state", func(run *jrt.TestRun) {
		run.Test(func() {
			s := robot.NewShotWire_State()
			s.Alliance, s.Step, s.End, s.Fault, s.Line = "RED", "READY", `a "quoted" \ one`, "b\x01c", "HOLD RIGHT TRIGGER"
			s.T, s.X, s.Y, s.Heading, s.TurretX, s.TurretY = 812.4021134, 60.1204, -0.0004, 270.3, 60.118, 118.334
			s.Turret, s.TurretError, s.Distance, s.Phi, s.OnTarget, s.Still = -1.25, 0.31, 45.3, 2.1, true, true
			s.Target, s.Wheel, s.Count1, s.Count2, s.CountTime, s.Power = 1468, 1465.25, 120034, 120031, 812.3988, 0.4125
			s.BlockerTime, s.Trigger, s.PadMs, s.Battery, s.Top, s.PoseAge, s.SinceRelocalized, s.LoopMs = 790.1, math.NaN(), math.Inf(1), 12.1, 2250, 81, 120, 28.13
			s.Burst, s.Spent, s.Contacts, s.TableSaved, s.EchoId, s.Echo = 3, 2, 8, 1, 2, []float64{1966, 1700.12349}
			copied := robot.NewShotWire_State()
			copied.Copy(s)
			text := func(s *robot.ShotWire_State) string {
				b := jrt.NewStringBuilder()
				robot.ShotWire_write(b, s, "18c2f0a1b3", 412, 812.40987, 118, 812.371002)
				return b.ToString()
			}
			jrt.Assert_assertEquals_Object_Object(`{"v":1,"session":"18c2f0a1b3","n":412,"t":812.402113,"tx":812.409870,"rx_seq":118,"rx_t":812.371002,"alliance":"RED","step":"READY","burst":3,"spent":2,"end":"a \"quoted\" \\ one","x":60.120,"y":0.000,"h":270.300,"vx":0.00,"vy":0.00,"om":0.00,"tx_in":60.118,"ty_in":118.334,"turret":-1.250,"turret_err":0.310,"dist":45.300,"phi":2.10,"on":1,"still":1,"target":1468.0,"wheel":1465.3,"c1":120034.0,"c2":120031.0,"ct":812.398800,"power":0.413,"contacts":8,"permit":0,"blocker":0,"open_t":790.100000,"trigger":null,"pad_ms":null,"battery":12.10,"top":2250,"pose_age":81.0,"pose_in":120,"loop_ms":28.1,"fault":"b?c","line":"HOLD RIGHT TRIGGER","table_saved":1,"table_bad":"","echo_id":2,"echo":[1966.000,1700.123]}`+"\n", text(s))
			jrt.Assert_assertEquals_Object_Object(text(s), text(copied))
		})
	})
}

// near enough to the stop but outside 30-75 in: it said "STOP the robot" to a robot that stood, for ever (Shot Cam practice, 2026-12-31)
func TestCameraBurstTest_outOfRangeSaysWhichWay(t *testing.T) {
	jrt.RunTest(t, "CameraBurstTest.outOfRangeSaysWhichWay", func(run *jrt.TestRun) {
		run.Test(func() {
			line := func(at, wish float64) string {
				r := newBurstRig()
				r.distance, r.dist = at, wish
				for range 100 {
					r.loop(0.028)
				}
				jrt.Assert_assertEquals_Object_Object("DRIVE", r.b.Step().Name())
				return r.b.Line()
			}
			jrt.Assert_assertEquals_Object_Object("DRIVE TO 72 in: now 75, 3 closer. LOAD 4", line(75.015, 72))
			jrt.Assert_assertEquals_Object_Object("DRIVE TO 33 in: now 30, 3 farther. LOAD 4", line(29.8, 33))
			r := newBurstRig()
			r.still = false
			for range 100 {
				r.loop(0.028)
			}
			jrt.Assert_assertEquals_Object_Object("STOP the robot", r.b.Line())
		})
	})
}

// no speed from the laptop = drive closer or farther. "speed 0 is outside 1200-2250" told nobody that (Shot Cam practice, 2026-12-31)
func TestCameraBurstTest_noSpeedMeansMove(t *testing.T) {
	jrt.RunTest(t, "CameraBurstTest.noSpeedMeansMove", func(run *jrt.TestRun) {
		run.Test(func() {
			r := newBurstRig()
			r.speed = 0
			for range 100 {
				r.loop(0.028)
			}
			jrt.Assert_assertEquals_Object_Object("AIM", r.b.Step().Name())
			jrt.Assert_assertEquals_Object_Object("REFUSED from here: MOVE as far as the laptop says", r.b.Line())
			r.speed = 1100
			for range 10 {
				r.loop(0.028)
			}
			jrt.Assert_assertEquals_Object_Object("REFUSED: speed 1100 is outside 1200-2250", r.b.Line())
		})
	})
}
