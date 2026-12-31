package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim/simcode"
)

// the real WheelTuneEngine on the real Flywheel, on a stand-in robot with its own physics (two motors, soft-knee drive, coulomb +
// linear + windage friction, battery resistance). Nothing here uses FlywheelModel to make the truth
type WheelTuneEngineTest struct{}

func NewWheelTuneEngineTest() *WheelTuneEngineTest { return &WheelTuneEngineTest{} }

const (
	WheelTuneEngineTest_H             float64 = 0.001
	WheelTuneEngineTest_TOP_SPEED     float64 = 2100
	WheelTuneEngineTest_LIMIT_SECONDS float64 = 180
)

var WheelTuneEngineTest_TABLE = []float64{1440, 1500, 1580, 1660, 1720}

const (
	// the engine's CHECK limits
	WheelTuneEngineTest_OVERSHOOT      float64 = 40
	WheelTuneEngineTest_SETTLE_BAND    float64 = 20
	WheelTuneEngineTest_SETTLE_STAY    float64 = 0.4
	WheelTuneEngineTest_SETTLE_SECONDS float64 = 1.0
	WheelTuneEngineTest_HOLD_SECONDS   float64 = 1
	WheelTuneEngineTest_HOLD_RMS       float64 = 15
	WheelTuneEngineTest_SHAKE          float64 = 0.9
	WheelTuneEngineTest_CHECK_SECONDS  float64 = 8
)

type WheelTuneEngineTest_Fault struct {
	jrt.Enum
}

var (
	WheelTuneEngineTest_Fault_NONE                = &WheelTuneEngineTest_Fault{jrt.NewEnum("NONE", 0)}
	WheelTuneEngineTest_Fault_REVERSED_2          = &WheelTuneEngineTest_Fault{jrt.NewEnum("REVERSED_2", 1)}
	WheelTuneEngineTest_Fault_REVERSED_2_POWER    = &WheelTuneEngineTest_Fault{jrt.NewEnum("REVERSED_2_POWER", 2)}
	WheelTuneEngineTest_Fault_DEAD_2              = &WheelTuneEngineTest_Fault{jrt.NewEnum("DEAD_2", 3)}
	WheelTuneEngineTest_Fault_UNPLUGGED_ENCODER_2 = &WheelTuneEngineTest_Fault{jrt.NewEnum("UNPLUGGED_ENCODER_2", 4)}
	WheelTuneEngineTest_Fault_UNPLUGGED_ENCODER_1 = &WheelTuneEngineTest_Fault{jrt.NewEnum("UNPLUGGED_ENCODER_1", 5)}
	WheelTuneEngineTest_Fault_BACKWARD_ENCODER_1  = &WheelTuneEngineTest_Fault{jrt.NewEnum("BACKWARD_ENCODER_1", 6)}
	WheelTuneEngineTest_Fault_ENCODER_1_DIES      = &WheelTuneEngineTest_Fault{jrt.NewEnum("ENCODER_1_DIES", 7)}
	WheelTuneEngineTest_Fault_ENCODER_2_DIES      = &WheelTuneEngineTest_Fault{jrt.NewEnum("ENCODER_2_DIES", 8)}
	WheelTuneEngineTest_Fault_JAMMED              = &WheelTuneEngineTest_Fault{jrt.NewEnum("JAMMED", 9)}
	WheelTuneEngineTest_Fault_BATTERY_DYING       = &WheelTuneEngineTest_Fault{jrt.NewEnum("BATTERY_DYING", 10)}
)

func WheelTuneEngineTest_Fault_values() []*WheelTuneEngineTest_Fault {
	return []*WheelTuneEngineTest_Fault{WheelTuneEngineTest_Fault_NONE, WheelTuneEngineTest_Fault_REVERSED_2, WheelTuneEngineTest_Fault_REVERSED_2_POWER, WheelTuneEngineTest_Fault_DEAD_2, WheelTuneEngineTest_Fault_UNPLUGGED_ENCODER_2, WheelTuneEngineTest_Fault_UNPLUGGED_ENCODER_1, WheelTuneEngineTest_Fault_BACKWARD_ENCODER_1, WheelTuneEngineTest_Fault_ENCODER_1_DIES, WheelTuneEngineTest_Fault_ENCODER_2_DIES, WheelTuneEngineTest_Fault_JAMMED, WheelTuneEngineTest_Fault_BATTERY_DYING}
}

func WheelTuneEngineTest_Fault_valueOf(name string) *WheelTuneEngineTest_Fault {
	for _, e := range WheelTuneEngineTest_Fault_values() {
		if e.Name() == name {
			return e
		}
	}
	panic(jrt.NewIllegalArgumentException("No enum constant org.athletech.sim.scenarios.WheelTuneEngineTest.Fault." + name))
}

type WheelTuneEngineTest_Config struct {
	Seed                                              int64
	Accel, Kv, Ks, F0, F1, F2, Knee                   float64
	OpenVolts, Resistance, VoltsPerSecond, LeastVolts float64
	Warm, WarmSeconds                                 float64
	// drag that comes and goes, volts sd and seconds (the real wheel: ~0.25 V, 1-2 s)
	Wander, WanderSeconds float64
	// a belt that catches: how often a second, and the most volts of drag one adds for 0.04-0.12 s
	Catches, CatchVolts float64
	// encoder 2 unplugged, and the dashboard's ALLOW_ONE_ENCODER on
	OneEncoder      bool
	AllowOneEncoder bool
	// when an encoder dies
	DiesAt float64
	Fault  *WheelTuneEngineTest_Fault
	// volts more it takes to start the wheel from standing still
	Stuck float64
}

func NewWheelTuneEngineTest_Config() *WheelTuneEngineTest_Config {
	return &WheelTuneEngineTest_Config{
		Seed:           1,
		Accel:          105,
		Kv:             0.0019,
		Ks:             0.6,
		F0:             0.4,
		F1:             0.15,
		F2:             0.45,
		Knee:           2,
		OpenVolts:      12.8,
		Resistance:     0.04,
		VoltsPerSecond: 0.002,
		LeastVolts:     5,
		Warm:           0.1,
		WarmSeconds:    40,
		WanderSeconds:  1.5,
		DiesAt:         14,
		Fault:          WheelTuneEngineTest_Fault_NONE,
	}
}

func WheelTuneEngineTest_Config_random(seed int64) *WheelTuneEngineTest_Config {
	// neighbouring seeds draw nearly the same first number
	r := jrt.NewRandom(seed * (-7046029254386353131))
	c := NewWheelTuneEngineTest_Config()
	c.Seed = seed
	c.Accel = 60 + 190*r.NextDouble()
	var friction float64
	var hold float64
	for again := true; again; again = friction < 0.4 || friction > 2.2 {
		hold = 2.5 + 4.5*r.NextDouble()
		c.Kv = 0.0012 + 0.0028*r.NextDouble()
		c.Ks = 0.3 + 0.6*r.NextDouble()
		friction = hold - c.Ks - c.Kv*1500
	}
	standing := 0.3 + 0.3*r.NextDouble()
	linear := 0.3 * r.NextDouble()
	c.F0 = friction * standing
	c.F1 = friction * linear
	c.F2 = friction * (1 - standing - linear)
	// the runs on the real wheel show a toe this wide (~0.4-0.8 V of drive left where a hard one has none)
	c.Knee = 1.5 + 1.3*r.NextDouble()
	c.OpenVolts = 12 + 1.4*r.NextDouble()
	c.Resistance = 0.02 + 0.06*r.NextDouble()
	c.VoltsPerSecond = 0.001 + 0.004*r.NextDouble()
	c.Warm = 0.25 * r.NextDouble()
	return c
}

func (config *WheelTuneEngineTest_Config) ToString() string {
	return jrt.String_format_Locale_String_Array(jrt.Locale_US, "seed %d: accel %.0f, kv %.5f, ks %.2f, friction %.2f+%.2f+%.2f, open %.1f V, r %.3f, warm %.2f%s", config.Seed, config.Accel, config.Kv, config.Ks, config.F0, config.F1, config.F2, config.OpenVolts, config.Resistance, config.Warm, either[any](config.OneEncoder, ", one encoder", ""))
}

type WheelTuneEngineTest_Rig struct {
	C                                                               *WheelTuneEngineTest_Config
	Noise                                                           *jrt.Random
	First, Second                                                   *WheelTuneEngineTest_Motor
	Time, W, Position, Bus, Top, Extra, Lowest, Caught, CaughtUntil float64
	Past                                                            []float64
	Newest                                                          int32
}

func NewWheelTuneEngineTest_Rig(c *WheelTuneEngineTest_Config) *WheelTuneEngineTest_Rig {
	rig := &WheelTuneEngineTest_Rig{Lowest: 99, Past: make([]float64, WheelTuneEngineTest_Rig_RING), C: c, Noise: jrt.NewRandom(c.Seed*31 + 5)}
	// both directions in the constants are right for this robot, unless motor 2 is the one mounted wrong
	rig.First = NewWheelTuneEngineTest_Motor(rig, WheelTuneEngineTest_Rig_rightWay(robot.FlywheelConstants_FLYWHEEL_MOTOR_DIRECTION))
	rig.Second = NewWheelTuneEngineTest_Motor(rig, either[int32](c.Fault == WheelTuneEngineTest_Fault_REVERSED_2 || c.Fault == WheelTuneEngineTest_Fault_REVERSED_2_POWER, -1, 1)*WheelTuneEngineTest_Rig_rightWay(robot.FlywheelConstants_FLYWHEEL_MOTOR_2_DIRECTION))
	rig.Second.PowerCut = c.Fault == WheelTuneEngineTest_Fault_DEAD_2
	rig.Second.EncoderOff = c.OneEncoder || c.Fault == WheelTuneEngineTest_Fault_UNPLUGGED_ENCODER_2
	rig.First.EncoderOff = c.Fault == WheelTuneEngineTest_Fault_UNPLUGGED_ENCODER_1
	// mirrored as on the robot. REVERSED_2_POWER: only the push is backward, the encoder still follows the wheel
	rig.Second.EncoderSign = robot.FlywheelActuator_secondEncoderSign() * either[int32](c.Fault == WheelTuneEngineTest_Fault_REVERSED_2_POWER, -1, 1)
	rig.First.EncoderSign = either[int32](c.Fault == WheelTuneEngineTest_Fault_BACKWARD_ENCODER_1, -1, 1)
	rig.Bus = rig.Open()
	return rig
}

const WheelTuneEngineTest_Rig_RING int32 = 256

func WheelTuneEngineTest_Rig_rightWay(direction *robot.DcMotorSimple_Direction) int32 {
	return either[int32](direction == robot.DcMotorSimple_Direction_FORWARD, 1, -1)
}

func (rig *WheelTuneEngineTest_Rig) Open() float64 {
	var start float64
	if rig.C.Fault == WheelTuneEngineTest_Fault_BATTERY_DYING {
		start = 9.6
	} else {
		start = rig.C.OpenVolts
	}
	var fall float64
	if rig.C.Fault == WheelTuneEngineTest_Fault_BATTERY_DYING {
		fall = 0.12
	} else {
		fall = rig.C.VoltsPerSecond
	}
	var v float64
	if rig.C.Fault == WheelTuneEngineTest_Fault_BATTERY_DYING {
		v = rig.C.LeastVolts
	} else {
		v = 11.5
	}
	return fmax(v, start-fall*rig.Time)
}

func (rig *WheelTuneEngineTest_Rig) Resistance() float64 {
	if rig.C.Fault == WheelTuneEngineTest_Fault_BATTERY_DYING {
		return 0.35
	}
	return rig.C.Resistance
}

func (rig *WheelTuneEngineTest_Rig) Friction(speed, at float64) float64 {
	r := math.Abs(speed) / 1500
	return (rig.C.F0 + rig.C.F1*r + rig.C.F2*r*r) * (1 + rig.C.Warm*jrt.Math_exp(-at/rig.C.WarmSeconds))
}

// quadratic toe instead of a hard zero: a PWM'd motor can't push current backward
func (rig *WheelTuneEngineTest_Rig) Toe(x float64) float64 {
	if x >= rig.C.Knee {
		return x
	}
	if x <= -rig.C.Knee {
		return 0
	}
	return (x + rig.C.Knee) * (x + rig.C.Knee) / (4 * rig.C.Knee)
}

// volts of torque from one motor: applied is power x bus in the wheel's direction
func (rig *WheelTuneEngineTest_Rig) Drive(applied, speed float64) float64 {
	if applied == 0 {
		return 0 // exact ok: a command compared to 0
	}
	if applied*speed < 0 {
		return applied - rig.C.Kv*speed
	}
	sign := jrt.Math_signum(applied)
	return sign * rig.Toe(math.Abs(applied)-rig.C.Kv*math.Abs(speed)-rig.C.Ks)
}

func (rig *WheelTuneEngineTest_Rig) Step() {
	a1, a2 := rig.First.Applied(rig.Bus), rig.Second.Applied(rig.Bus)
	var u1 float64
	if !rig.First.PowerCut {
		u1 = rig.Drive(a1, rig.W)
	}
	var u2 float64
	if !rig.Second.PowerCut {
		u2 = rig.Drive(a2, rig.W)
	}
	drive := (u1 + u2) / 2
	rig.Extra += -rig.Extra*WheelTuneEngineTest_H/rig.C.WanderSeconds + rig.C.Wander*math.Sqrt(2*WheelTuneEngineTest_H/rig.C.WanderSeconds)*rig.Noise.NextGaussian()
	if rig.C.Catches > 0 && rig.W > 0 && rig.Time > rig.CaughtUntil && rig.Noise.NextDouble() < rig.C.Catches*WheelTuneEngineTest_H {
		rig.Caught = rig.C.CatchVolts * (0.4 + 0.6*rig.Noise.NextDouble())
		rig.CaughtUntil = rig.Time + 0.04 + 0.08*rig.Noise.NextDouble()
	}
	drag := fmax(0.1, rig.Friction(rig.W, rig.Time)+rig.Extra+either(rig.Time < rig.CaughtUntil, rig.Caught, 0))
	if rig.C.Fault == WheelTuneEngineTest_Fault_JAMMED {
		rig.W = 0
	} else if rig.W == 0 {
		if math.Abs(drive) > drag+rig.C.Stuck {
			rig.W += rig.C.Accel * (drive - jrt.Math_signum(drive)*drag) * WheelTuneEngineTest_H
		}
	} else {
		next := rig.W + rig.C.Accel*(drive-jrt.Math_signum(rig.W)*drag)*WheelTuneEngineTest_H
		rig.W = either(next*rig.W < 0, 0, next)
	}
	rig.Position += rig.W * WheelTuneEngineTest_H
	rig.Top = fmax(rig.Top, math.Abs(rig.W))
	amps := (math.Abs(rig.First.Power*u1) + math.Abs(rig.Second.Power*u2)) / 1.4
	if rig.C.Fault == WheelTuneEngineTest_Fault_JAMMED {
		amps = (math.Abs(rig.First.Power*a1) + math.Abs(rig.Second.Power*a2)) / 1.4
	}
	rig.Bus = fmax(rig.C.LeastVolts, rig.Open()-rig.Resistance()*amps)
	rig.Lowest = fmin(rig.Lowest, rig.Bus)
	rig.Time += WheelTuneEngineTest_H
	rig.Newest = (rig.Newest + 1) % WheelTuneEngineTest_Rig_RING
	rig.Past[rig.Newest] = rig.Position
	rig.First.Settle()
	rig.Second.Settle()
	if rig.Time >= rig.C.DiesAt && rig.C.Fault == WheelTuneEngineTest_Fault_ENCODER_1_DIES {
		rig.First.Die()
	}
	if rig.Time >= rig.C.DiesAt && rig.C.Fault == WheelTuneEngineTest_Fault_ENCODER_2_DIES {
		rig.Second.Die()
	}
}

func (rig *WheelTuneEngineTest_Rig) Amps(m *WheelTuneEngineTest_Motor) float64 {
	if m.PowerCut {
		return 0
	}
	return fmax(0, math.Abs(m.Applied(rig.Bus))-rig.C.Kv*math.Abs(rig.W)) / 1.4
}

func (rig *WheelTuneEngineTest_Rig) PositionAgo(millis int32) float64 {
	return rig.Past[(rig.Newest-millis+WheelTuneEngineTest_Rig_RING)%WheelTuneEngineTest_Rig_RING]
}

// power x volts that holds this speed now, both motors alike
func (rig *WheelTuneEngineTest_Rig) TrueHoldVolts(speed float64) float64 {
	low, high := 0.0, 20.0
	for range 60 {
		mid := (low + high) / 2
		if rig.Drive(mid, speed) < rig.Friction(speed, rig.Time) {
			low = mid
		} else {
			high = mid
		}
	}
	return (low + high) / 2
}

func (rig *WheelTuneEngineTest_Rig) TrueAccel(speed, volts float64) float64 {
	return rig.C.Accel * (rig.Drive(volts, speed) - rig.Friction(speed, rig.Time))
}

type WheelTuneEngineTest_Motor struct {
	Rig *WheelTuneEngineTest_Rig
	// +1 when a FORWARD motor turns the wheel forward
	Mount                             int32
	PowerCut, EncoderOff, EncoderDead bool
	StuckAt                           int32
	EncoderSign                       int32
	Power                             float64
	Pending                           float64
	Delay                             int32
	Direction                         *robot.DcMotorSimple_Direction
	Mode                              *robot.DcMotor_RunMode
	// share of the turns since then it counts too many (a belt slips) or too few (it loses counts)
	Slip, SlipFrom float64
}

func NewWheelTuneEngineTest_Motor(rig *WheelTuneEngineTest_Rig, mount int32) *WheelTuneEngineTest_Motor {
	return &WheelTuneEngineTest_Motor{EncoderSign: 1, Direction: robot.DcMotorSimple_Direction_FORWARD, Mode: robot.DcMotor_RunMode_RUN_WITHOUT_ENCODER, Rig: rig, Mount: mount}
}

func (m *WheelTuneEngineTest_Motor) Sign() int32 {
	return either[int32](m.Direction == robot.DcMotorSimple_Direction_FORWARD, 1, -1) * m.Mount
}

func (m *WheelTuneEngineTest_Motor) Applied(volts float64) float64 {
	return float64(m.Sign()) * m.Power * volts
}

// a command lands a few ms after it's sent
func (m *WheelTuneEngineTest_Motor) Settle() {
	ok := m.Delay > 0
	if ok {
		m.Delay--
		ok = m.Delay == 0
	}
	if ok {
		m.Power = m.Pending
	}
}

// the count stays where it was
func (m *WheelTuneEngineTest_Motor) Die() {
	if !m.EncoderDead {
		m.StuckAt = m.GetCurrentPosition()
	}
	m.EncoderDead = true
}

func (m *WheelTuneEngineTest_Motor) Counts(ago int32) float64 {
	position := m.Rig.PositionAgo(ago)
	if m.Slip != 0 {
		position += m.Slip * fmax(0, position-m.SlipFrom)
	}
	return math.Floor(position * 0.5)
}

func (m *WheelTuneEngineTest_Motor) GetCurrentPosition() int32 {
	if m.EncoderDead {
		return m.StuckAt
	}
	if m.EncoderOff {
		return 0
	}
	return jrt.D2I(float64(m.Sign()*m.EncoderSign) * m.Counts(0))
}

// the hub's: whole motor counts over 50 ms, read a bit late
func (m *WheelTuneEngineTest_Motor) GetVelocity() float64 {
	if m.EncoderOff || m.EncoderDead {
		return 0
	}
	return float64(m.Sign()*m.EncoderSign) * (m.Counts(12) - m.Counts(62)) / 0.05
}

func (m *WheelTuneEngineTest_Motor) SetPower(power float64) {
	m.Pending = fmax(-1, fmin(1, power))
	m.Delay = 5
}

func (m *WheelTuneEngineTest_Motor) GetPower() float64 {
	return m.Pending
}

func (m *WheelTuneEngineTest_Motor) SetDirection(direction *robot.DcMotorSimple_Direction) {
	m.Direction = direction
}

func (m *WheelTuneEngineTest_Motor) GetDirection() *robot.DcMotorSimple_Direction {
	return m.Direction
}

func (m *WheelTuneEngineTest_Motor) SetMode(mode *robot.DcMotor_RunMode) {
	m.Mode = mode
}

func (m *WheelTuneEngineTest_Motor) GetMode() *robot.DcMotor_RunMode {
	return m.Mode
}

func (m *WheelTuneEngineTest_Motor) SetZeroPowerBehavior(zeroPowerBehavior *robot.DcMotor_ZeroPowerBehavior) {
}

type WheelTuneEngineTest_Run struct {
	Rig      *WheelTuneEngineTest_Rig
	Clock    *simcode.SimClock
	Flywheel *robot.Flywheel
	Loops    *jrt.Random
	NextLoop float64
	Engine   *robot.WheelTuneEngine
}

func NewWheelTuneEngineTest_Run(config *WheelTuneEngineTest_Config) *WheelTuneEngineTest_Run {
	r := &WheelTuneEngineTest_Run{Clock: simcode.NewSimClock()}
	r.Rig = NewWheelTuneEngineTest_Rig(config)
	r.Loops = jrt.NewRandom(config.Seed*17 + 3)
	map_ := robot.NewHardwareMap()
	map_.SimVoltageSensor = func() float64 { return r.Rig.Bus + 0.02*r.Rig.Noise.NextGaussian() }
	r.Flywheel = robot.NewFlywheel(r.Rig.First, r.Rig.Second)
	r.Flywheel.InitVoltageSensor(map_)
	// as every OpMode does right after making it, but its own copy: Ki() remembers its target in there, and wheels run at once
	r.Flywheel.SetVelocityPIDVSCoefficients(FlywheelBursts_copyCoefficients())
	return r
}

// true at the start of a robot loop, with the clock set to it
func (r *WheelTuneEngineTest_Run) Tick() bool {
	r.Rig.Step()
	if r.Rig.Time < r.NextLoop {
		return false
	}
	r.NextLoop = r.Rig.Time + 0.025 + 0.02*r.Loops.NextDouble()
	r.Clock.Set(r.Rig.Time)
	return true
}

func (r *WheelTuneEngineTest_Run) Tune() *robot.WheelTuneEngine {
	r.Engine = robot.NewWheelTuneEngine(r.Flywheel, robot.FlywheelModel_fromConstants(), WheelTuneEngineTest_TABLE)
	r.Engine.AllowOneEncoder = r.Rig.C.OneEncoder || r.Rig.C.AllowOneEncoder
	r.Engine.Amps1 = func() float64 { return r.Rig.Amps(r.Rig.First) }
	r.Engine.Amps2 = func() float64 { return r.Rig.Amps(r.Rig.Second) }
	for r.Rig.Time < WheelTuneEngineTest_LIMIT_SECONDS && !r.Ended() {
		if r.Tick() {
			r.Engine.Update(r.Rig.Time)
		}
	}
	return r.Engine
}

func (r *WheelTuneEngineTest_Run) Ended() bool {
	return r.Engine.Stage == robot.WheelTuneEngine_Stage_DONE || r.Engine.Stage == robot.WheelTuneEngine_Stage_FAILED
}

func (r *WheelTuneEngineTest_Run) Close() {
	r.Clock.Close()
}

func WheelTuneEngineTest_report(run *WheelTuneEngineTest_Run) string {
	e := run.Engine
	return jrt.Str_Object(e.Stage) + " after " + jrt.Str_long(jrt.Math_round(run.Rig.Time)) + " s, status '" + jrt.Str(e.Status) + "', failure '" + jrt.Str(e.Failure) + "', history " + jrt.Str_Object(e.History)
}

// what's wrong with this wheel's tune, "" if nothing
func WheelTuneEngineTest_check(config *WheelTuneEngineTest_Config) string {
	wrong := jrt.NewStringBuilder()
	var result2 string
	exit := 0
	func() {
		run := NewWheelTuneEngineTest_Run(config)
		defer run.Close()
		e := run.Tune()
		if e.Stage != robot.WheelTuneEngine_Stage_DONE || !e.Valid {
			result2 = WheelTuneEngineTest_report(run)
			exit = 1
			return
		}
		if run.Rig.Top > WheelTuneEngineTest_TOP_SPEED {
			wrong.Append_String(" top speed ").Append_long(jrt.Math_round(run.Rig.Top))
		}
		holdError := e.Model.HoldVolts(1450, 0) - run.Rig.TrueHoldVolts(1450)
		if !(math.Abs(holdError) <= 0.4) {
			wrong.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_US, " hold volts at 1450 off %.2f", holdError))
		}
		truth := run.Rig.TrueAccel(1000, 11.5)
		kept := e.Model.Acceleration(1000, 1, 11.5, 0)
		if !(math.Abs(kept/truth-1) <= 0.12) {
			wrong.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_US, " full-power accel %.0f, truth %.0f", kept, truth))
		}
		result := e.Result()
		if !("true" == result.Get("valid")) {
			wrong.Append_String(" result valid=").Append_String(result.Get("valid"))
		}
		if !(jrt.String_valueOf_boolean(!config.OneEncoder) == result.Get("second_encoder")) {
			wrong.Append_String(" second_encoder=").Append_String(result.Get("second_encoder"))
		}
		wrong.Append_String(WheelTuneEngineTest_closedLoop(run))
	}()
	if exit == 1 {
		return result2
	}
	return wrong.ToString()
}

// the kept gains on the true wheel, judged like the engine's CHECK: hold the low speed, step up, step down
func WheelTuneEngineTest_closedLoop(run *WheelTuneEngineTest_Run) string {
	f := run.Flywheel
	e := run.Engine
	f.SetModel(e.Model)
	f.SetVelocityPIDVSCoefficients(e.Gains)
	f.RunMotor(robot.Flywheel_RunningMotor_ENABLE)
	f.Reset()
	f.SetVelocity(WheelTuneEngineTest_TABLE[0], true)
	start := run.Rig.Time
	for run.Rig.Time < start+8 {
		if run.Tick() {
			f.Update()
		}
	}
	v := WheelTuneEngineTest_step(run, WheelTuneEngineTest_TABLE[len(WheelTuneEngineTest_TABLE)-1], "up")
	return v + WheelTuneEngineTest_step(run, WheelTuneEngineTest_TABLE[0], "down")
}

func WheelTuneEngineTest_step(run *WheelTuneEngineTest_Run, target float64, name string) string {
	f := run.Flywheel
	f.SetVelocity(target, true)
	start, inBand, settled := run.Rig.Time, jrt.Double_NaN, jrt.Double_NaN
	overshoot, squares, volts, voltsSquared := 0.0, 0.0, 0.0, 0.0
	var held int32
	for run.Rig.Time < start+WheelTuneEngineTest_CHECK_SECONDS {
		if !run.Tick() {
			continue
		}
		f.Update()
		t, error_ := run.Rig.Time, run.Rig.W-target
		if jrt.String_equals_String(name, "up") {
			overshoot = fmax(overshoot, error_)
		}
		if settled != settled {
			if math.Abs(error_) > WheelTuneEngineTest_SETTLE_BAND {
				inBand = jrt.Double_NaN
			} else if inBand != inBand {
				inBand = t
			} else if t-inBand >= WheelTuneEngineTest_SETTLE_STAY {
				settled = inBand
			}
			continue
		}
		sent := f.GetMotorPower() * f.GetFilteredVolts()
		squares += error_ * error_
		volts += sent
		voltsSquared += sent * sent
		held++
		if t-settled-WheelTuneEngineTest_SETTLE_STAY >= WheelTuneEngineTest_HOLD_SECONDS {
			break
		}
	}
	if held == 0 {
		return jrt.String_format_Locale_String_Array(jrt.Locale_US, " step %s: never settled at %.0f (at %.0f)", name, target, run.Rig.W)
	}
	settle, rms := settled-start, math.Sqrt(squares/float64(held))
	shake := math.Sqrt(fmax(0, voltsSquared/float64(held)-volts/float64(held)*(volts/float64(held))))
	// like the engine, the settle time counts going up only: down it just coasts
	if overshoot <= WheelTuneEngineTest_OVERSHOOT && (!jrt.String_equals_String(name, "up") || settle <= WheelTuneEngineTest_SETTLE_SECONDS) && rms <= WheelTuneEngineTest_HOLD_RMS && shake <= WheelTuneEngineTest_SHAKE {
		return ""
	}
	return jrt.String_format_Locale_String_Array(jrt.Locale_US, " step %s: overshoot %.0f, settle %.2f s, hold rms %.1f, shake %.2f V", name, overshoot, settle, rms, shake)
}

func (wtet *WheelTuneEngineTest) TwentyFourWheelsEndTunedAndRight() {
	wrong := jrt.NewArrayList[string]()
	for _, problem := range atOnce(24, func(i int32) string {
		c := WheelTuneEngineTest_Config_random(int64(100 + i))
		problem := WheelTuneEngineTest_check(c)
		if jrt.String_isEmpty(problem) {
			return ""
		}
		return jrt.Str_Object(c) + " ->" + problem
	}) {
		if problem != "" {
			wrong.Add(problem)
		}
	}
	if !wrong.IsEmpty() {
		jrt.Assert_fail_String(jrt.Str_int(wrong.Size()) + " of 24 wheels:\n" + jrt.String_join_CharSequence_Iterable("\n", wrong))
	}
}

// only with the dashboard flag: both encoders are the normal case
func (wtet *WheelTuneEngineTest) OneEncoderStillTunesWhenAllowed() {
	wrong := jrt.NewArrayList[string]()
	for _, problem := range atOnce(8, func(i int32) string {
		c := WheelTuneEngineTest_Config_random(int64(300 + i))
		c.OneEncoder = true
		problem := WheelTuneEngineTest_check(c)
		if jrt.String_isEmpty(problem) {
			return ""
		}
		return jrt.Str_Object(c) + " ->" + problem
	}) {
		if problem != "" {
			wrong.Add(problem)
		}
	}
	if !wrong.IsEmpty() {
		jrt.Assert_fail_String(jrt.Str_int(wrong.Size()) + " of 8 wheels:\n" + jrt.String_join_CharSequence_Iterable("\n", wrong))
	}
}

func WheelTuneEngineTest_broken(fault *WheelTuneEngineTest_Fault) *WheelTuneEngineTest_Config {
	c := NewWheelTuneEngineTest_Config()
	c.Fault = fault
	c.Seed = int64(40 + fault.Ordinal())
	return c
}

// fails, never DONE, motors off, and the message holds every one of these (regex, lower case)
func WheelTuneEngineTest_failsNaming_Fault_StringArray(fault *WheelTuneEngineTest_Fault, causes ...string) {
	WheelTuneEngineTest_failsNaming_Config_StringArray(WheelTuneEngineTest_broken(fault), causes...)
}

func WheelTuneEngineTest_failsNaming_Config_StringArray(config *WheelTuneEngineTest_Config, causes ...string) {
	fault := config.Fault
	run := NewWheelTuneEngineTest_Run(config)
	defer run.Close()
	e := run.Tune()
	jrt.Assert_assertEquals_String_Object_Object(jrt.Str_Object(fault)+": "+WheelTuneEngineTest_report(run), robot.WheelTuneEngine_Stage_FAILED, e.Stage)
	jrt.Assert_assertTrue_String_boolean(jrt.Str_Object(fault)+" must not be valid", !e.Valid)
	jrt.Assert_assertTrue_String_boolean(jrt.Str_Object(fault)+" must not write valid=true", !("true" == e.Result().Get("valid")))
	said := jrt.String_toLowerCase(e.Failure, jrt.Locale_US)
	for _, cause := range causes {
		jrt.Assert_assertTrue_String_boolean(jrt.Str_Object(fault)+" should say /"+jrt.Str(cause)+"/, said: "+jrt.Str(e.Failure), jrt.String_matches(said, "(?s).*("+jrt.Str(cause)+").*"))
	}
	for range 2000 {
		if run.Tick() {
			e.Update(run.Rig.Time)
		}
	}
	jrt.Assert_assertEquals_String_Object_Object(jrt.Str_Object(fault)+": it came back from FAILED", robot.WheelTuneEngine_Stage_FAILED, e.Stage)
	jrt.Assert_assertEquals_String_double_double_double(jrt.Str_Object(fault)+": shooter power", 0, run.Rig.First.GetPower(), 0)
	jrt.Assert_assertEquals_String_double_double_double(jrt.Str_Object(fault)+": shooter2 power", 0, run.Rig.Second.GetPower(), 0)
	jrt.Assert_assertTrue_String_boolean(jrt.Str_Object(fault)+": top speed "+jrt.Str_double(run.Rig.Top), run.Rig.Top <= WheelTuneEngineTest_TOP_SPEED)
}

func (wtet *WheelTuneEngineTest) ReversedSecondMotorIsNamed() {
	WheelTuneEngineTest_failsNaming_Fault_StringArray(WheelTuneEngineTest_Fault_REVERSED_2, "shooter2|motor.2", "revers|backward|direction|wrong way")
}

func (wtet *WheelTuneEngineTest) SecondMotorPushingBackwardIsNamed() {
	WheelTuneEngineTest_failsNaming_Fault_StringArray(WheelTuneEngineTest_Fault_REVERSED_2_POWER, "motor.2", "backward|direction")
}

// 2028-06-29 17:29: each motor alone stalled at 6-9 A and it blamed the cables
func (wtet *WheelTuneEngineTest) AWheelOneMotorCantStartStillTunes() {
	c := NewWheelTuneEngineTest_Config()
	c.Stuck = 6.5
	run := NewWheelTuneEngineTest_Run(c)
	defer run.Close()
	e := run.Tune()
	jrt.Assert_assertEquals_String_Object_Object(WheelTuneEngineTest_report(run), robot.WheelTuneEngine_Stage_DONE, e.Stage)
	jrt.Assert_assertTrue_boolean(e.Valid)
}

// Pranav 12-29: "the flywheel does have a good amount of friction"
func (wtet *WheelTuneEngineTest) AWheelWithALotOfFrictionTunes() {
	for _, friction := range []float64{2.5, 3.5, 4.5} {
		for _, accel := range []float64{80, 105, 150} {
			c := NewWheelTuneEngineTest_Config()
			c.Seed = jrt.D2L(100*friction + accel)
			c.Accel = accel
			c.F0 = 0.6 * friction
			c.F1 = 0.1 * friction
			c.F2 = 0.3 * friction
			c.Stuck = 4
			func() {
				run := NewWheelTuneEngineTest_Run(c)
				defer run.Close()
				e := run.Tune()
				jrt.Assert_assertEquals_String_Object_Object(WheelTuneEngineTest_report(run), robot.WheelTuneEngine_Stage_DONE, e.Stage)
				jrt.Assert_assertEquals_String_double_double_double(WheelTuneEngineTest_report(run), run.Rig.TrueHoldVolts(1450), e.Model.HoldVolts(1450, 0), 0.4)
			}()
		}
	}
}

// as fitted on the 2028-06-29 17:53 run, with its wander
func (wtet *WheelTuneEngineTest) TheRealDraggingWheelTunes() {
	for range atOnce(40, func(i int32) bool {
		seed := i + 1
		c := NewWheelTuneEngineTest_Config()
		c.Seed = int64(seed)
		c.Accel = 125
		c.Kv = 0.0022
		c.Ks = 0.3
		c.F0 = 1.6
		c.F1 = 3.2
		c.F2 = 0.5
		c.Stuck = 4
		c.Wander = 0.25
		// the log: 13.2 V resting, 11.3-11.6 V at 0.9 power
		c.Resistance = 0.2
		c.OpenVolts = either(seed%2 == 0, 13.2, 12.5)
		run := NewWheelTuneEngineTest_Run(c)
		defer run.Close()
		e := run.Tune()
		jrt.System_out.Println_String("DRAGGING seed " + jrt.Str_int(seed) + " lowest bus " + jrt.Str_double(run.Rig.Lowest) + ": " + jrt.Str(e.Status) + " " + jrt.Str_Object(e.History))
		jrt.Assert_assertEquals_String_Object_Object("seed "+jrt.Str_int(seed)+": "+WheelTuneEngineTest_report(run), robot.WheelTuneEngine_Stage_DONE, e.Stage)
		jrt.Assert_assertEquals_String_double_double_double(WheelTuneEngineTest_report(run), run.Rig.TrueHoldVolts(1450), e.Model.HoldVolts(1450, 0), 0.6)
		jrt.Assert_assertEquals_String_double_double_double(WheelTuneEngineTest_report(run), 1, e.Model.AccelPerVolt/c.Accel, 0.12)
		return true
	}) {
	}
}

// Pranav 12-29: "the belts are fried and drag and catch, i still want it all to work"
func (wtet *WheelTuneEngineTest) AWheelWhoseBeltsCatchTunes() {
	failed := jrt.NewStringBuilder()
	for _, failure := range atOnce(40, func(i int32) string {
		seed := i + 1
		c := NewWheelTuneEngineTest_Config()
		c.Seed = int64(seed)
		c.Accel = 125
		c.Kv = 0.0022
		c.Ks = 0.3
		c.F0 = 1.6
		c.F1 = 3.2
		c.F2 = 0.5
		c.Stuck = either(seed%3 == 0, 6.5, 4)
		c.Wander = 0.3
		c.Resistance = 0.2
		c.OpenVolts = either(seed%2 == 0, 13.2, 12.5)
		c.Catches = either(seed%4 < 2, 1, 2.5)
		c.CatchVolts = float64(either[int32](seed%4%2 == 0, 4, 8))
		run := NewWheelTuneEngineTest_Run(c)
		defer run.Close()
		e := run.Tune()
		jrt.System_out.Println_String("CATCHING seed " + jrt.Str_int(seed) + " " + jrt.Str_double(c.Catches) + "/s of " + jrt.Str_double(c.CatchVolts) + " V, " + jrt.Str_long(jrt.Math_round(run.Rig.Time)) + " s: " + jrt.Str(e.Status) + " " + jrt.Str_Object(e.History))
		if e.Stage != robot.WheelTuneEngine_Stage_DONE {
			return jrt.Str_int(seed) + ": " + jrt.Str(e.Failure) + "\n"
		}
		return ""
	}) {
		failed.Append_String(failure)
	}
	jrt.Assert_assertEquals_String_long_long(failed.ToString(), 0, int64(failed.Length()))
}

func (wtet *WheelTuneEngineTest) PoweredMotorsOnAHeldWheelDontBlameTheCables() {
	c := NewWheelTuneEngineTest_Config()
	c.Stuck = 30
	run := NewWheelTuneEngineTest_Run(c)
	defer run.Close()
	e := run.Tune()
	jrt.Assert_assertEquals_Object_Object(robot.WheelTuneEngine_Stage_FAILED, e.Stage)
	jrt.Assert_assertTrue_String_boolean(e.Failure, jrt.String_contains(e.Failure, "get power") && jrt.String_contains(e.Failure, "holds it") && !jrt.String_contains(e.Failure, "cable"))
}

func (wtet *WheelTuneEngineTest) DeadSecondMotorIsNamed() {
	WheelTuneEngineTest_failsNaming_Fault_StringArray(WheelTuneEngineTest_Fault_DEAD_2, "shooter2|motor 2", "dead|power|cable|did ?n.t turn|not turn|drives nothing")
}

func (wtet *WheelTuneEngineTest) UnpluggedSecondEncoderIsNamed() {
	WheelTuneEngineTest_failsNaming_Fault_StringArray(WheelTuneEngineTest_Fault_UNPLUGGED_ENCODER_2, "shooter2", "encoder", "cable")
}

func (wtet *WheelTuneEngineTest) UnpluggedFirstEncoderIsNamed() {
	WheelTuneEngineTest_failsNaming_Fault_StringArray(WheelTuneEngineTest_Fault_UNPLUGGED_ENCODER_1, "shooter(?!2)", "encoder", "cable")
}

// it may finish the run on the good one, but never keeps the result
func (wtet *WheelTuneEngineTest) EncoderDyingMidRunIsNamed() {
	for _, at := range []float64{9, 14, 22, 30} {
		for _, f := range []*WheelTuneEngineTest_Fault{WheelTuneEngineTest_Fault_ENCODER_1_DIES, WheelTuneEngineTest_Fault_ENCODER_2_DIES} {
			c := WheelTuneEngineTest_broken(f)
			c.DiesAt = at
			WheelTuneEngineTest_failsNaming_Config_StringArray(c, either(f == WheelTuneEngineTest_Fault_ENCODER_1_DIES, "shooter(?!2)", "shooter2"), "encoder", "cable")
		}
	}
}

func (wtet *WheelTuneEngineTest) UnpluggedEncoderIsAllowedWithTheFlag() {
	for _, f := range []*WheelTuneEngineTest_Fault{WheelTuneEngineTest_Fault_UNPLUGGED_ENCODER_1, WheelTuneEngineTest_Fault_UNPLUGGED_ENCODER_2} {
		c := WheelTuneEngineTest_broken(f)
		c.AllowOneEncoder = true
		func() {
			run := NewWheelTuneEngineTest_Run(c)
			defer run.Close()
			e := run.Tune()
			jrt.Assert_assertEquals_String_Object_Object(jrt.Str_Object(f)+": "+WheelTuneEngineTest_report(run), robot.WheelTuneEngine_Stage_DONE, e.Stage)
			jrt.Assert_assertTrue_boolean(e.Valid)
			jrt.Assert_assertEquals_Object_Object("false", e.Result().Get("second_encoder"))
			jrt.Assert_assertTrue_String_boolean("top speed "+jrt.Str_double(run.Rig.Top), run.Rig.Top <= WheelTuneEngineTest_TOP_SPEED)
		}()
	}
}

func (wtet *WheelTuneEngineTest) BackwardFirstEncoderIsNamed() {
	WheelTuneEngineTest_failsNaming_Fault_StringArray(WheelTuneEngineTest_Fault_BACKWARD_ENCODER_1, "shooter(?!2)|motor 1|encoder 1", "encoder|direction|backward|revers")
}

func (wtet *WheelTuneEngineTest) JammedWheelIsNamed() {
	WheelTuneEngineTest_failsNaming_Fault_StringArray(WheelTuneEngineTest_Fault_JAMMED, "jam|stuck|did ?n.t (turn|move)|not (turn|mov)|never (turn|mov)")
}

func (wtet *WheelTuneEngineTest) DyingBatteryIsNamed() {
	WheelTuneEngineTest_failsNaming_Fault_StringArray(WheelTuneEngineTest_Fault_BATTERY_DYING, "battery")
}

func runWheelTuneEngineTest(t *testing.T, name string, test func(*WheelTuneEngineTest)) {
	t.Helper()
	jrt.RunTest(t, "WheelTuneEngineTest."+name, func(r *jrt.TestRun) {
		c := NewWheelTuneEngineTest()
		r.Test(func() { test(c) })
	})
}

func TestWheelTuneEngineTest_deadSecondMotorIsNamed(t *testing.T) {
	runWheelTuneEngineTest(t, "deadSecondMotorIsNamed", (*WheelTuneEngineTest).DeadSecondMotorIsNamed)
}

func TestWheelTuneEngineTest_secondMotorPushingBackwardIsNamed(t *testing.T) {
	runWheelTuneEngineTest(t, "secondMotorPushingBackwardIsNamed", (*WheelTuneEngineTest).SecondMotorPushingBackwardIsNamed)
}

func TestWheelTuneEngineTest_unpluggedEncoderIsAllowedWithTheFlag(t *testing.T) {
	runWheelTuneEngineTest(t, "unpluggedEncoderIsAllowedWithTheFlag", (*WheelTuneEngineTest).UnpluggedEncoderIsAllowedWithTheFlag)
}

func TestWheelTuneEngineTest_unpluggedFirstEncoderIsNamed(t *testing.T) {
	runWheelTuneEngineTest(t, "unpluggedFirstEncoderIsNamed", (*WheelTuneEngineTest).UnpluggedFirstEncoderIsNamed)
}

func TestWheelTuneEngineTest_reversedSecondMotorIsNamed(t *testing.T) {
	runWheelTuneEngineTest(t, "reversedSecondMotorIsNamed", (*WheelTuneEngineTest).ReversedSecondMotorIsNamed)
}

func TestWheelTuneEngineTest_theRealDraggingWheelTunes(t *testing.T) {
	runWheelTuneEngineTest(t, "theRealDraggingWheelTunes", (*WheelTuneEngineTest).TheRealDraggingWheelTunes)
}

func TestWheelTuneEngineTest_twentyFourWheelsEndTunedAndRight(t *testing.T) {
	runWheelTuneEngineTest(t, "twentyFourWheelsEndTunedAndRight", (*WheelTuneEngineTest).TwentyFourWheelsEndTunedAndRight)
}

func TestWheelTuneEngineTest_aWheelOneMotorCantStartStillTunes(t *testing.T) {
	runWheelTuneEngineTest(t, "aWheelOneMotorCantStartStillTunes", (*WheelTuneEngineTest).AWheelOneMotorCantStartStillTunes)
}

func TestWheelTuneEngineTest_aWheelWhoseBeltsCatchTunes(t *testing.T) {
	runWheelTuneEngineTest(t, "aWheelWhoseBeltsCatchTunes", (*WheelTuneEngineTest).AWheelWhoseBeltsCatchTunes)
}

func TestWheelTuneEngineTest_oneEncoderStillTunesWhenAllowed(t *testing.T) {
	runWheelTuneEngineTest(t, "oneEncoderStillTunesWhenAllowed", (*WheelTuneEngineTest).OneEncoderStillTunesWhenAllowed)
}

func TestWheelTuneEngineTest_unpluggedSecondEncoderIsNamed(t *testing.T) {
	runWheelTuneEngineTest(t, "unpluggedSecondEncoderIsNamed", (*WheelTuneEngineTest).UnpluggedSecondEncoderIsNamed)
}

func TestWheelTuneEngineTest_jammedWheelIsNamed(t *testing.T) {
	runWheelTuneEngineTest(t, "jammedWheelIsNamed", (*WheelTuneEngineTest).JammedWheelIsNamed)
}

func TestWheelTuneEngineTest_encoderDyingMidRunIsNamed(t *testing.T) {
	runWheelTuneEngineTest(t, "encoderDyingMidRunIsNamed", (*WheelTuneEngineTest).EncoderDyingMidRunIsNamed)
}

func TestWheelTuneEngineTest_aWheelWithALotOfFrictionTunes(t *testing.T) {
	runWheelTuneEngineTest(t, "aWheelWithALotOfFrictionTunes", (*WheelTuneEngineTest).AWheelWithALotOfFrictionTunes)
}

func TestWheelTuneEngineTest_dyingBatteryIsNamed(t *testing.T) {
	runWheelTuneEngineTest(t, "dyingBatteryIsNamed", (*WheelTuneEngineTest).DyingBatteryIsNamed)
}

func TestWheelTuneEngineTest_poweredMotorsOnAHeldWheelDontBlameTheCables(t *testing.T) {
	runWheelTuneEngineTest(t, "poweredMotorsOnAHeldWheelDontBlameTheCables", (*WheelTuneEngineTest).PoweredMotorsOnAHeldWheelDontBlameTheCables)
}

func TestWheelTuneEngineTest_backwardFirstEncoderIsNamed(t *testing.T) {
	runWheelTuneEngineTest(t, "backwardFirstEncoderIsNamed", (*WheelTuneEngineTest).BackwardFirstEncoderIsNamed)
}
