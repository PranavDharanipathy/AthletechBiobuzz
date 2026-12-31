package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/sim/simcode"
)

// the real Flywheel on two motors whose speed the test sets: what it sends to them
type sentFlywheel struct {
	*robot.Flywheel
	clock         *simcode.SimClock
	first, second *sentMotor
	now           float64
}

type sentMotor struct {
	sign, speed, position, power, least, most float64
	// the encoder's cable is off: the count stays, the speed reads 0
	silent    bool
	direction *robot.DcMotorSimple_Direction
	mode      *robot.DcMotor_RunMode
}

func (m *sentMotor) GetCurrentPosition() int32 { return int32(math.Floor(m.sign * m.position)) }

func (m *sentMotor) GetVelocity() float64 { return either(m.silent, 0, m.sign*m.speed) }

func (m *sentMotor) SetPower(power float64) {
	m.power = power
	//NaN has to show
	if !(power >= m.least) {
		m.least = power
	}
	if !(power <= m.most) {
		m.most = power
	}
}

func (m *sentMotor) GetPower() float64 { return m.power }

func (m *sentMotor) SetDirection(d *robot.DcMotorSimple_Direction) { m.direction = d }

func (m *sentMotor) GetDirection() *robot.DcMotorSimple_Direction { return m.direction }

func (m *sentMotor) SetMode(mode *robot.DcMotor_RunMode) { m.mode = mode }

func (m *sentMotor) GetMode() *robot.DcMotor_RunMode { return m.mode }

func (m *sentMotor) SetZeroPowerBehavior(*robot.DcMotor_ZeroPowerBehavior) {}

func withFlywheel(test func(f *sentFlywheel)) {
	f := &sentFlywheel{clock: simcode.NewSimClock(), first: &sentMotor{sign: 1}, second: &sentMotor{sign: float64(robot.FlywheelActuator_secondEncoderSign())}}
	defer f.clock.Close()
	f.clock.Set(0)
	f.Flywheel = robot.NewFlywheel(f.first, f.second)
	hub := robot.NewHardwareMap()
	hub.SimVoltageSensor = func() float64 { return 12.5 }
	f.InitVoltageSensor(hub)
	f.SetVelocityPIDVSCoefficients(FlywheelBursts_copyCoefficients())
	test(f)
}

// one loop with the wheel at this speed, wheel ticks/s
func (f *sentFlywheel) loop(speed float64) {
	f.now += 0.03
	for _, m := range []*sentMotor{f.first, f.second} {
		m.speed = speed * robot.FlywheelConstants_FLYWHEEL_MOTOR_TO_WHEEL
		if !m.silent {
			m.position += m.speed * 0.03
		}
	}
	f.clock.Set(f.now)
	f.Update()
}

func (f *sentFlywheel) loops(n int, speed func(k int) float64) {
	for k := range n {
		f.loop(speed(k))
	}
}

// spun up and holding
func (f *sentFlywheel) spin(target float64) {
	f.SetVelocity(target, true)
	f.loops(40, func(k int) float64 { return target * float64(k) / 40 })
	f.loops(40, func(int) float64 { return target })
}

// any negative power makes the hub brake with the whole back-EMF, so without FLYWHEEL_BRAKE it never sends one
func TestFlywheelPromiseTest_neverANegativePower(t *testing.T) {
	brake := robot.FlywheelConstants_FLYWHEEL_BRAKE
	promiseThen(t, "FlywheelPromiseTest.neverANegativePower", func() {
		robot.FlywheelConstants_FLYWHEEL_BRAKE = false
		withFlywheel(func(f *sentFlywheel) {
			f.spin(1450)
			must(f.first.power > 0.1, "holding 1450 it sends %.2f", f.first.power)
			check := func(when string) {
				least := math.Min(f.first.least, f.second.least)
				must(least >= 0, "%s: it sent %.3f", when, least)
			}
			f.loops(60, func(int) float64 { return 1750 })
			check("the wheel stays 300 too fast")
			f.loops(60, func(k int) float64 { return 1450 + 60*float64(1-2*(k%2)) })
			check("a speed that jumps 120 every loop")
			f.SetVelocity(900, true)
			f.loops(60, func(k int) float64 { return 1450 - 5*float64(k) })
			check("the target drops to 900")
			f.loops(20, func(int) float64 { return 1150 })
			f.loops(40, func(k int) float64 { return 1150 + 20*float64(k) })
			check("something drives the wheel faster")
			f.SetVelocity(0, true)
			f.loops(40, func(int) float64 { return 1000 })
			check("stopped")
		})
	}, func() { robot.FlywheelConstants_FLYWHEEL_BRAKE = brake })
}

// both readings gone mid run: the volts that hold the target, never the full push a stopped wheel gets
func TestFlywheelPromiseTest_blindItOnlyHolds(t *testing.T) {
	promise(t, "FlywheelPromiseTest.blindItOnlyHolds", func() {
		for _, target := range []float64{1200, 1450, 1700} {
			withFlywheel(func(f *sentFlywheel) {
				f.spin(target)
				hold := f.GetModel().HoldVolts(target, 0) / f.GetFilteredVolts()
				must(hold > 0.1 && hold < 0.95, "holding %.0f takes %.2f: this shows nothing", target, hold)
				f.first.silent, f.second.silent = true, true
				for k := range 100 {
					f.loop(target)
					must(math.Abs(f.first.power-hold) < 0.05 && f.second.power == f.first.power, "%.2f s after both encoders went silent at %.0f it sends %.2f and %.2f, holding takes %.2f", 0.03*float64(k+1), target, f.first.power, f.second.power, hold)
				}
				must(f.IsEncoderDead(), "it doesn't say that its encoder is dead")
			})
		}
	})
}

// pushed forward and turning backward: something is wired wrong. Off within half a second, and it says why
func TestFlywheelPromiseTest_aBackwardWheelIsCut(t *testing.T) {
	promise(t, "FlywheelPromiseTest.aBackwardWheelIsCut", func() {
		withFlywheel(func(f *sentFlywheel) {
			f.SetVelocity(1450, true)
			f.loops(16, func(k int) float64 { return -math.Min(900, 300*float64(k)) })
			for range 60 {
				f.loop(-900)
				must(f.first.power == 0 && f.second.power == 0, "after %.2f s of turning backward it still sends %.2f", f.now, f.first.power)
			}
			must(f.GetWheelFault() != "", "cut without a word to the driver")
		})
	})
}

// off above FLYWHEEL_MAX_SPEED until it's clearly under it, on below it. One encoder is enough to say so
func TestFlywheelPromiseTest_offAboveTheTopSpeed(t *testing.T) {
	promise(t, "FlywheelPromiseTest.offAboveTheTopSpeed", func() {
		top := robot.FlywheelConstants_FLYWHEEL_MAX_SPEED
		withFlywheel(func(f *sentFlywheel) {
			f.spin(top)
			f.loops(20, func(int) float64 { return 0.985 * top })
			must(!f.IsOverspeed() && f.first.power > 0, "%.0f isn't over the top speed", 0.985*top)
			f.loop(1.02 * top)
			must(f.IsOverspeed() && f.first.power == 0 && f.second.power == 0, "at %.0f it sends %.2f", 1.02*top, f.first.power)
			f.loop(0.97 * top)
			must(f.IsOverspeed() && f.first.power == 0, "back on at once: it would go on and off at the top speed")
			f.loops(3, func(int) float64 { return 0.9 * top })
			must(!f.IsOverspeed() && f.first.power > 0, "well under the top speed it must run again")
			f.second.silent = true
			f.loops(2, func(int) float64 { return 1.02 * top })
			must(f.IsOverspeed() && f.first.power == 0, "with one encoder silent it must still be cut")
		})
	})
}

// open loop (tuners): nonsense never reaches a motor
func TestFlywheelPromiseTest_openLoopSendsOnlyRealPowers(t *testing.T) {
	promise(t, "FlywheelPromiseTest.openLoopSendsOnlyRealPowers", func() {
		withFlywheel(func(f *sentFlywheel) {
			f.RunMotor(robot.Flywheel_RunningMotor_DISABLE)
			f.loop(500)
			f.SetPowers(math.NaN(), 0.4)
			must(f.first.power == 0 && f.second.power == 0.4, "NaN and 0.4 became %v and %v", f.first.power, f.second.power)
			f.SetPowers(3, math.Inf(-1))
			must(f.first.power == 1 && f.second.power == 0, "3 and -infinity became %v and %v", f.first.power, f.second.power)
			f.loop(1.02 * robot.FlywheelConstants_FLYWHEEL_MAX_SPEED)
			f.SetPowers(1, 1)
			must(f.first.power == 0 && f.second.power == 0, "above the top speed it sent %v and %v", f.first.power, f.second.power)
		})
	})
}

// ready to shoot = at the speed and staying there, not on the way through it
func TestFlywheelPromiseTest_passingTheTargetIsNotReady(t *testing.T) {
	promise(t, "FlywheelPromiseTest.passingTheTargetIsNotReady", func() {
		band, calm := robot.FlywheelConstants_FLYWHEEL_VELOCITY_MARGIN_OF_ERROR, robot.FlywheelConstants_FLYWHEEL_STABILITY_MARGIN_OF_ERROR
		withFlywheel(func(f *sentFlywheel) {
			f.SetVelocity(1450, true)
			passed := false
			for speed := 0.0; speed < 1900; speed += 3 * calm {
				f.loop(speed)
				passed = passed || math.Abs(f.GetCurrentVelocity()-1450) < band
				must(!f.IsAtVelocityAndStable(band, calm), "ready at %.0f, still speeding up %.0f a loop", f.GetCurrentVelocity(), 3*calm)
			}
			must(passed, "it never read a speed near the target: this shows nothing")
			f.loops(60, func(int) float64 { return 1450 })
			must(f.IsAtVelocityAndStable(band, calm), "holding %.0f (reads %.0f) it isn't ready", 1450.0, f.GetCurrentVelocity())
		})
	})
}

// maxP is the most the speed error alone may push (the SHT turns it)
func TestFlywheelPromiseTest_thePushStaysUnderMaxP(t *testing.T) {
	promise(t, "FlywheelPromiseTest.thePushStaysUnderMaxP", func() {
		withFlywheel(func(f *sentFlywheel) {
			f.MaxP = 2
			f.SetVelocity(1450, true)
			most := 0.0
			for k := range 40 {
				f.loop(20 * float64(k))
				most = fmax(most, f.P)
			}
			must(most == 2, "the speed error pushed %.1f V, maxP is 2", most)
		})
	})
}

// the hub's own time of the read is used when there is a fresh one
func TestFlywheelPromiseTest_countsAreDatedByTheHub(t *testing.T) {
	promiseThen(t, "FlywheelPromiseTest.countsAreDatedByTheHub", func() {
		withFlywheel(func(f *sentFlywheel) {
			f.Hub = "hub"
			f.loop(500)
			must(f.GetCountTime() == f.now, "nobody dated the counts: they're from now")
			robot.CountStamps_put("hub", f.now+0.03-0.008)
			f.loop(500)
			must(math.Abs(f.now-f.GetCountTime()-0.008) < 1e-9, "read %.4f s ago, dated 0.008 s ago by the hub", f.now-f.GetCountTime())
			f.loops(5, func(int) float64 { return 500 })
			must(f.GetCountTime() == f.now, "a stamp from %.2f s ago isn't this read's", 5*0.03)
		})
	}, robot.CountStamps_clear)
}

// after reset it is a new run: target 0, nothing sent, nothing remembered
func TestFlywheelPromiseTest_resetForgetsTheRun(t *testing.T) {
	promise(t, "FlywheelPromiseTest.resetForgetsTheRun", func() {
		withFlywheel(func(f *sentFlywheel) {
			f.spin(1450)
			f.loops(5, func(int) float64 { return 1300 })
			f.Reset()
			must(f.first.power == 0 && f.second.power == 0, "reset leaves the motors on")
			must(f.GetTargetVelocity() == 0 && f.GetError() == 0 && f.GetCurrentVelocity() == 0 && f.GetPower() == 0, "left over: target %.0f, error %.0f, speed %.0f, power %.2f", f.GetTargetVelocity(), f.GetError(), f.GetCurrentVelocity(), f.GetPower())
			f.loop(1300)
			must(f.first.power == 0, "no target yet, but it sends %.2f", f.first.power)
		})
	})
}
