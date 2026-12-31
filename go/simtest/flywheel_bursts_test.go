package simtest

import (
	"math"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
	"biobuzz/sim/simcode"
)

// a match's worth of bursts against the real Flywheel (and FeedGate). The wheel is written here from the physics, not taken from
// FlywheelModel: two motors on the battery through the PWM (no current backward while pushing, full braking on negative power, open at
// 0), belt friction, a sagging battery, a 50 ms count on each encoder read a bit late, the command landing mid-loop, jittery loops

const (
	FlywheelBursts_H      float64 = 0.001
	FlywheelBursts_WINDOW float64 = 0.05
)

type FlywheelBursts_Config struct {
	Observer, Gate              bool
	Seed                        int64
	Seconds, BurstsEvery, Balls float64
	// sudoxE as measured (Sim/data/sudoxe_plant.properties), which the code's model may not match
	Accel, Kv, Ks, Coast, ReadAgeMax, RInternal, RMotor                 float64
	StartVolts, EndVolts, StartLoad, EndLoad, DriveAmps, DrivePerSecond float64
	BallDrop, BallDropSpread, BallSeconds                               float64
	F0, F1, F2, Fade, ReadNoise                                         float64
	DoubleShare, DoubleGap, MinDrop, MinInterval                        float64
	// s sd: how wrong the time the code has for a count is (~0.8-1 in the 2028-06-29 Autotuner log)
	CountJitter float64
	// a belt that catches: how often a second, most volts of drag for 0.04-0.12 s
	Catches, CatchVolts float64
	// false: the second motor's encoder is unplugged
	SecondEncoder bool
	// the old robot: one motor 1:1 that only coasts when the power drops, on accel/kv/ks/coast
	OneMotor bool
	// encoder counts per wheel tick: the motors turn half as fast as the wheel
	CountsPerWheelTick                                           float64
	ContactSeconds                                               float64
	FirstContact, Interval, IntervalSpread, Commit, CommitSpread float64
	// a ball held by a shut blocker, from it opening again; how much an opening's first ball varies
	FirstContactSpread, ReopenContact, ReopenSpread float64
	LoopMedian, LoopSpread                          float64
	// the CELL's room under / over the aim-point speed at exit gain 0.6 (docs/FIELD.md: 0.3-1 all fit the 2028-05-15 video)
	Below, Above, WindowSpread float64
	// the table's speed - the speed that hits the aim point; each ball's own exit difference, as wheel speed
	TableError, BallSpread float64
	// how long before the trigger the robot got to its spot (the target jumps then)
	Settle float64
	// how long the trigger is held, unless the balls run out first
	Press float64
	// an auto's shot also ends after this long with the blocker open (AthletechRobot.shoot)
	OpenSeconds float64
	Trace       bool
}

func NewFlywheelBursts_Config() *FlywheelBursts_Config {
	return &FlywheelBursts_Config{
		Observer:           true,
		Seed:               1,
		Seconds:            300,
		BurstsEvery:        6,
		Balls:              3,
		Accel:              sim.MeasuredPlant_get("fly.accel"),
		Kv:                 sim.MeasuredPlant_get("fly.kv"),
		Ks:                 sim.MeasuredPlant_get("fly.ks"),
		ReadAgeMax:         sim.MeasuredPlant_get("fly.readAgeMax"),
		RInternal:          sim.MeasuredPlant_get("fly.rInternal"),
		RMotor:             sim.MeasuredPlant_get("fly.rMotor"),
		StartVolts:         sim.MeasuredPlant_get("fly.startVolts"),
		EndVolts:           sim.MeasuredPlant_get("fly.endVolts"),
		StartLoad:          sim.MeasuredPlant_get("fly.startLoad"),
		EndLoad:            sim.MeasuredPlant_get("fly.endLoad"),
		DriveAmps:          sim.MeasuredPlant_get("fly.driveAmps"),
		DrivePerSecond:     0.5,
		BallDrop:           sim.MeasuredPlant_get("fly.ballDrop"),
		BallDropSpread:     sim.MeasuredPlant_get("fly.ballDropSpread"),
		BallSeconds:        0.025,
		F0:                 sim.MeasuredPlant_get("fly.f0"),
		F1:                 sim.MeasuredPlant_get("fly.f1"),
		F2:                 sim.MeasuredPlant_get("fly.f2"),
		Fade:               sim.MeasuredPlant_get("fly.fade"),
		ReadNoise:          sim.MeasuredPlant_get("fly.readNoise"),
		DoubleShare:        sim.MeasuredPlant_get("fly.doubleShare"),
		DoubleGap:          sim.MeasuredPlant_get("fly.doubleGap"),
		MinDrop:            10,
		MinInterval:        0.03,
		SecondEncoder:      true,
		CountsPerWheelTick: robot.FlywheelConstants_FLYWHEEL_MOTOR_TO_WHEEL,
		ContactSeconds:     robot.FlywheelConstants_FLYWHEEL_CONTACT_SECONDS,
		FirstContact:       sim.MeasuredPlant_get("fly.firstContact"),
		Interval:           sim.MeasuredPlant_get("fly.interval"),
		IntervalSpread:     sim.MeasuredPlant_get("fly.intervalSpread"),
		Commit:             sim.MeasuredPlant_get("fly.commit"),
		CommitSpread:       sim.MeasuredPlant_get("fly.commitSpread"),
		FirstContactSpread: sim.MeasuredPlant_get("fly.firstContactSpread"),
		ReopenContact:      sim.MeasuredPlant_get("fly.reopenContact"),
		ReopenSpread:       sim.MeasuredPlant_get("fly.reopenSpread"),
		LoopMedian:         sim.MeasuredPlant_get("loop.median"),
		LoopSpread:         sim.MeasuredPlant_get("loop.spread"),
		Below:              39,
		Above:              28,
		WindowSpread:       0.15,
		Settle:             1.5,
		Press:              3,
		OpenSeconds:        jrt.Double_POSITIVE_INFINITY,
	}
}

// the OLD robot (geeg, 2028-05): only for the replays of its own video
func FlywheelBursts_Config_geeg() *FlywheelBursts_Config {
	c := NewFlywheelBursts_Config()
	c.OldRobot()
	c.Accel = 165
	c.Kv = 0.00475
	c.Ks = 0.42
	c.Coast = 0.7
	c.ReadAgeMax = 0.012
	c.RInternal = 0.035
	c.RMotor = 0.3
	c.StartVolts = 13.3
	c.EndVolts = 11.0
	c.StartLoad = -0.2
	c.EndLoad = -0.7
	c.DriveAmps = 25
	c.BallDrop = 95
	c.BallDropSpread = 15
	c.FirstContact = 0.24
	c.FirstContactSpread = 0.015
	c.ReopenContact = 0.24
	c.ReopenSpread = 0.015
	c.Commit = 0.10
	c.CommitSpread = 0
	c.Interval = 0.30
	c.IntervalSpread = 0.03
	c.LoopMedian = 0.034
	c.LoopSpread = 0.35
	return c
}

func (config *FlywheelBursts_Config) OldRobot() {
	config.OneMotor = true
	config.SecondEncoder = false
	config.CountsPerWheelTick = 1
	config.ReadNoise = 0
	config.DoubleShare = 0
	config.MinDrop = 40
	config.MinInterval = 0.08
}

// the one-motor wheel of 2028-06-12 with the balls and battery as measured since (study 2026-12-29)
func FlywheelBursts_Config_june12() *FlywheelBursts_Config {
	c := NewFlywheelBursts_Config()
	c.OneMotor = true
	c.SecondEncoder = false
	c.CountsPerWheelTick = 1
	c.Accel = sim.MeasuredPlant_get("old.accel")
	c.Kv = sim.MeasuredPlant_get("old.kv")
	c.Ks = sim.MeasuredPlant_get("old.ks")
	c.Coast = sim.MeasuredPlant_get("old.coast")
	return c
}

// friction (or the old wheel's coasting) off by this factor
func (config *FlywheelBursts_Config) Friction(factor float64) {
	config.Coast *= factor
	config.F0 *= factor
	config.F2 *= factor
}

// geeg with the balls, battery and loops its logs show (bb flywheel-fit)
func FlywheelBursts_Config_fitted() *FlywheelBursts_Config {
	c := FlywheelBursts_Config_geeg()
	file := jrt.NewFile_String("../tuning-data/flywheel-fit/plant.properties")
	if !file.IsFile() {
		file = jrt.NewFile_String("tuning-data/flywheel-fit/plant.properties")
	}
	if !file.IsFile() {
		return c
	}
	p := jrt.NewProperties()
	if e := jrt.Try(func() {
		in := jrt.NewFileInputStream(file)
		defer in.Close()
		p.Load_InputStream(in)
	}); e != nil {
		if !e.Is(jrt.IOException_class) {
			panic(e)
		}
		return c
	}
	wheel := "1" == jrt.String_trim(p.GetProperty_String_String("wheelFit", "0"))
	for key := range p.StringPropertyNames().All() {
		if jrt.String_equals_String(key, "wheelFit") {
			continue
		}
		if !wheel && (jrt.String_equals_String(key, "accel") || jrt.String_equals_String(key, "coast") || jrt.String_equals_String(key, "kv") || jrt.String_equals_String(key, "ks") || jrt.String_equals_String(key, "readAgeMax")) {
			continue
		}
		if e := jrt.Try(func() {
			FlywheelBursts_Config_javaClass.GetDeclaredField(key).SetDouble(c, jrt.Double_parseDouble(jrt.String_trim(p.GetProperty_String(key))))
		}); e != nil {
			if !(e.Is(jrt.ReflectiveOperationException_class) || e.Is(jrt.NumberFormatException_class)) {
				panic(e)
			}
			panic(jrt.NewIllegalStateException_String_Throwable("plant.properties: "+jrt.Str(key), e))
		}
	}
	return c
}

func (config *FlywheelBursts_Config) Copy() *FlywheelBursts_Config {
	c := NewFlywheelBursts_Config()
	c.Observer = config.Observer
	c.Gate = config.Gate
	c.Seed = config.Seed
	c.Seconds = config.Seconds
	c.BurstsEvery = config.BurstsEvery
	c.Balls = config.Balls
	c.F0 = config.F0
	c.F1 = config.F1
	c.F2 = config.F2
	c.Fade = config.Fade
	c.ReadNoise = config.ReadNoise
	c.DoubleShare = config.DoubleShare
	c.DoubleGap = config.DoubleGap
	c.MinDrop = config.MinDrop
	c.MinInterval = config.MinInterval
	c.SecondEncoder = config.SecondEncoder
	c.CountJitter = config.CountJitter
	c.Catches = config.Catches
	c.CatchVolts = config.CatchVolts
	c.OneMotor = config.OneMotor
	c.CountsPerWheelTick = config.CountsPerWheelTick
	c.Accel = config.Accel
	c.Kv = config.Kv
	c.Ks = config.Ks
	c.Coast = config.Coast
	c.ReadAgeMax = config.ReadAgeMax
	c.RInternal = config.RInternal
	c.RMotor = config.RMotor
	c.StartVolts = config.StartVolts
	c.EndVolts = config.EndVolts
	c.StartLoad = config.StartLoad
	c.EndLoad = config.EndLoad
	c.DriveAmps = config.DriveAmps
	c.DrivePerSecond = config.DrivePerSecond
	c.BallDrop = config.BallDrop
	c.BallDropSpread = config.BallDropSpread
	c.BallSeconds = config.BallSeconds
	c.ContactSeconds = config.ContactSeconds
	c.FirstContact = config.FirstContact
	c.Interval = config.Interval
	c.IntervalSpread = config.IntervalSpread
	c.Commit = config.Commit
	c.CommitSpread = config.CommitSpread
	c.FirstContactSpread = config.FirstContactSpread
	c.ReopenContact = config.ReopenContact
	c.ReopenSpread = config.ReopenSpread
	c.LoopMedian = config.LoopMedian
	c.LoopSpread = config.LoopSpread
	c.Below = config.Below
	c.Above = config.Above
	c.WindowSpread = config.WindowSpread
	c.TableError = config.TableError
	c.BallSpread = config.BallSpread
	c.Settle = config.Settle
	c.Press = config.Press
	c.OpenSeconds = config.OpenSeconds
	c.Trace = config.Trace
	return c
}

type FlywheelBursts_Ball struct {
	Burst, Index                            int32
	Time, Error, Below, Above, Volts, Shift float64
	Drop, FeltSum                           float64
	FeltCount                               int32
	OnWheel                                 bool
}

func NewFlywheelBursts_Ball() *FlywheelBursts_Ball { return &FlywheelBursts_Ball{} }

func (b *FlywheelBursts_Ball) Miss() bool {
	return b.Error+b.Shift < -b.Below || b.Error+b.Shift > b.Above
}

type FlywheelBursts_Result struct {
	Balls *jrt.List[*FlywheelBursts_Ball]
	// t, true error, estimate error, open, predicted error, judged in, committed, expected contact - t, ball drop, volts
	Trace                       *jrt.List[[]float64]
	Holds, ContactsSeen, Bursts int32
	// an auto's shots, start to end: it doesn't know when the balls ran out
	ShotSeconds                                                              float64
	TriggerSeconds, SteadySquares, SteadyCount, OvershootSum, OvershootCount float64
}

func NewFlywheelBursts_Result() *FlywheelBursts_Result {
	return &FlywheelBursts_Result{Balls: jrt.NewArrayList[*FlywheelBursts_Ball](), Trace: jrt.NewArrayList[[]float64]()}
}

func (r *FlywheelBursts_Result) Misses() int32 {
	var n int32
	for i := range r.Balls.Size() {
		b := r.Balls.Get(i)
		if b.Miss() {
			n++
		}
	}
	return n
}

// share of the index-th balls of their bursts that missed (0: every one past the first)
func (r *FlywheelBursts_Result) MissRate(index int32) float64 {
	n, m := int32(0), int32(0)
	for i := range r.Balls.Size() {
		b := r.Balls.Get(i)
		var v bool
		if index == 0 {
			v = b.Index < 2
		} else {
			v = b.Index != index
		}
		if v {
			continue
		}
		n++
		if b.Miss() {
			m++
		}
	}
	if n > 0 {
		return float64(m) / float64(n)
	}
	return jrt.Double_NaN
}

func (r *FlywheelBursts_Result) Percentile(index int32, p float64) float64 {
	e := jrt.NewArrayList[jrt.Double]()
	for b := range r.Balls.All() {
		if index < 0 || b.Index == index {
			e.Add(jrt.Double_valueOf(math.Abs(b.Error)))
		}
	}
	if e.IsEmpty() {
		return jrt.Double_NaN
	}
	a := jrt.List_toArray(e, make([]jrt.Double, 0))
	jrt.Arrays_sort_ObjectArray(a)
	return a[min(int32(len(a)-1), jrt.D2I(math.Floor(p*float64(len(a)))))].Unbox()
}

func (r *FlywheelBursts_Result) Median(index int32) float64 {
	e := jrt.NewArrayList[jrt.Double]()
	for b := range r.Balls.All() {
		if b.Index == index {
			e.Add(jrt.Double_valueOf(b.Error))
		}
	}
	if e.IsEmpty() {
		return jrt.Double_NaN
	}
	a := jrt.List_toArray(e, make([]jrt.Double, 0))
	jrt.Arrays_sort_ObjectArray(a)
	return a[len(a)/2].Unbox()
}

func (r *FlywheelBursts_Result) SecondsPerBall() float64 {
	if r.Balls.IsEmpty() {
		return jrt.Double_NaN
	}
	return r.TriggerSeconds / float64(r.Balls.Size())
}

func (r *FlywheelBursts_Result) SteadyRms() float64 {
	if r.SteadyCount > 0 {
		return math.Sqrt(r.SteadySquares / r.SteadyCount)
	}
	return jrt.Double_NaN
}

func (r *FlywheelBursts_Result) Summary() string {
	return jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "%3d balls, %2d miss, |err| p50 %4.1f p95 %4.1f max %5.1f, ball1 %+5.1f ball2 %+5.1f ball3 %+5.1f, %.2f s/ball, %d holds, steady rms %.1f", r.Balls.Size(), r.Misses(), r.Percentile(-1, 0.5), r.Percentile(-1, 0.95), r.Percentile(-1, 1.0), r.Median(1), r.Median(2), r.Median(3), r.SecondsPerBall(), r.Holds, r.SteadyRms())
}

// the hub, motors and wheel. This is motor 1; hand the code `second` as motor 2
type FlywheelBursts_Plant struct {
	C                                                    *FlywheelBursts_Config
	W, Pos, Duty, Duty2, Bus, Load, OpenVolts, OtherAmps float64
	Pending, Pending2, PendingAt, ReadTime               float64
	BallLeft, BallRate                                   float64
	Ring                                                 int32
	Times, Positions                                     []float64
	Newest, Count                                        int32
	Age, AgeFor                                          float64
	Caught_, CaughtUntil                                 float64
	Belt                                                 *jrt.Random

	Late, LateFor float64
	Lates         *jrt.Random
	Phase, Phase2 float64
	Direction     *robot.DcMotorSimple_Direction
	Mode          *robot.DcMotor_RunMode
	Rnd           *jrt.Random

	Second robot.DcMotorEx
}

func NewFlywheelBursts_Plant(c *FlywheelBursts_Config, rnd *jrt.Random) *FlywheelBursts_Plant {
	plant := &FlywheelBursts_Plant{
		Pending:   jrt.Double_NaN,
		Pending2:  jrt.Double_NaN,
		Ring:      400,
		Newest:    -1,
		AgeFor:    jrt.Double_NaN,
		Belt:      jrt.NewRandom(11),
		LateFor:   jrt.Double_NaN,
		Lates:     jrt.NewRandom(7),
		Direction: robot.DcMotorSimple_Direction_FORWARD,
		Mode:      robot.DcMotor_RunMode_RUN_WITHOUT_ENCODER,
	}
	plant.Times = make([]float64, plant.Ring)
	plant.Positions = make([]float64, plant.Ring)
	plant.Second = &FlywheelBursts_Plant_1{Outer: plant, Direction2: robot.DcMotorSimple_Direction_FORWARD, Mode2: robot.DcMotor_RunMode_RUN_WITHOUT_ENCODER}
	plant.C = c
	plant.Rnd = rnd
	plant.OpenVolts = c.StartVolts
	plant.Bus = plant.OpenVolts
	// where in a count each encoder starts, on its own generator so the match's dice don't move
	phases := jrt.NewRandom(c.Seed ^ 0x5eed)
	plant.Phase = phases.NextDouble()
	plant.Phase2 = phases.NextDouble()
	return plant
}

func (plant *FlywheelBursts_Plant) Caught(t float64) float64 {
	if !(plant.C.Catches > 0) {
		return 0
	}
	if t > plant.CaughtUntil && plant.Belt.NextDouble() < plant.C.Catches*FlywheelBursts_H {
		plant.Caught_ = plant.C.CatchVolts * (0.4 + 0.6*plant.Belt.NextDouble())
		plant.CaughtUntil = t + 0.04 + 0.08*plant.Belt.NextDouble()
	}
	return either(t < plant.CaughtUntil, plant.Caught_, 0)
}

func (plant *FlywheelBursts_Plant) Step(t float64) {
	if t >= plant.PendingAt {
		if plant.Pending == plant.Pending {
			plant.Duty = plant.Pending
			plant.Pending = jrt.Double_NaN
		}
		if plant.Pending2 == plant.Pending2 {
			plant.Duty2 = plant.Pending2
			plant.Pending2 = jrt.Double_NaN
		}
	}
	var amps float64
	if plant.C.OneMotor {
		u := plant.Duty * plant.Bus
		net := u - plant.C.Kv*plant.W - plant.C.Ks*jrt.Math_signum(plant.W) - plant.Load
		plant.W += plant.C.Accel * fmax(net, -plant.C.Coast) * FlywheelBursts_H
		amps = fmax(0, (u-plant.C.Kv*plant.W)/plant.C.RMotor)
	} else {
		// each motor's current x its resistance, the volts that make torque
		one, two := plant.TorqueVolts(plant.Duty), plant.TorqueVolts(plant.Duty2)
		r := plant.W / 1500
		friction := (plant.C.F0 + plant.C.F1*r + plant.C.F2*r*r + plant.Load + plant.Caught(t)) * fmin(1, plant.W/20)
		plant.W = fmax(0, plant.W+plant.C.Accel*(0.5*(one+two)-friction)*FlywheelBursts_H)
		// the battery only feeds a motor for the share of the time the PWM connects it
		amps = (plant.Duty*one + plant.Duty2*two) / plant.C.RMotor
	}
	if plant.BallLeft > 0 {
		take := fmin(plant.BallLeft, plant.BallRate*FlywheelBursts_H)
		plant.W -= take
		plant.BallLeft -= take
	}
	plant.Pos += plant.W * FlywheelBursts_H
	plant.Bus = plant.OpenVolts - plant.C.RInternal*(amps+plant.OtherAmps)
	if plant.Newest++; plant.Newest == plant.Ring {
		plant.Newest = 0
	}
	plant.Times[plant.Newest] = t
	plant.Positions[plant.Newest] = plant.Pos
	plant.Count = min(plant.Count+1, plant.Ring)
}

// pushing, the motor can't send current back: it fades out over about `fade` volts. Negative power brakes on all of the back-EMF
func (plant *FlywheelBursts_Plant) TorqueVolts(p float64) float64 {
	if p == 0 {
		return 0 // exact ok: a command compared to 0
	}
	if p < 0 {
		return p*plant.Bus - plant.C.Kv*plant.W
	}
	x := p*plant.Bus - plant.C.Ks - plant.C.Kv*plant.W
	return 0.5 * (x + math.Sqrt(x*x+plant.C.Fade*plant.C.Fade))
}

func (plant *FlywheelBursts_Plant) Ball(drop float64) {
	plant.BallLeft += drop
	plant.BallRate = drop / plant.C.BallSeconds
}

func (plant *FlywheelBursts_Plant) PositionAt(t float64) float64 {
	//newest back to 0, then the part of the ring behind it
	times := plant.Times
	for k := plant.Newest; k >= 0 && k > plant.Newest-plant.Count; k-- {
		if times[k] <= t {
			return plant.Positions[k]
		}
	}
	for k := plant.Ring - 1; k > plant.Newest+plant.Ring-plant.Count; k-- {
		if times[k] <= t {
			return plant.Positions[k]
		}
	}
	return plant.Positions[(plant.Newest-plant.Count+1+plant.Ring)%plant.Ring]
}

// the hub's speed: whole motor counts over 50 ms, both encoders as old as the same bulk read
func (plant *FlywheelBursts_Plant) Reading(startPhase float64) float64 {
	if !(plant.ReadTime == plant.AgeFor) {
		// exact ok: the same loop
		plant.AgeFor = plant.ReadTime
		plant.Age = plant.Rnd.NextDouble() * plant.C.ReadAgeMax
	}
	at := plant.ReadTime - plant.Age
	k := plant.C.CountsPerWheelTick
	// vibration moves the edges: readNoise ticks/s of the wheel on top of the whole counts
	jitter := plant.C.ReadNoise * k * FlywheelBursts_WINDOW / jrt.Math_sqrt(2)
	var v float64
	if jitter > 0 {
		v = jitter * plant.Rnd.NextGaussian()
	}
	newer := math.Floor(plant.PositionAt(at)*k + startPhase + v)
	var v2 float64
	if jitter > 0 {
		v2 = jitter * plant.Rnd.NextGaussian()
	}
	older := math.Floor(plant.PositionAt(at-FlywheelBursts_WINDOW)*k + startPhase + v2)
	return (newer - older) / FlywheelBursts_WINDOW * robot.FlywheelConstants_FLYWHEEL_MOTOR_TO_WHEEL / k
}

func (plant *FlywheelBursts_Plant) Position(startPhase float64) int32 {
	k := plant.C.CountsPerWheelTick
	if plant.C.CountJitter > 0 && !(plant.ReadTime == plant.LateFor) {
		// exact ok: the same loop
		plant.LateFor = plant.ReadTime
		plant.Late = plant.C.CountJitter * plant.Lates.NextGaussian()
	}
	return jrt.D2I(math.Floor(math.Floor((plant.PositionAt(plant.ReadTime)-plant.W*plant.Late)*k+startPhase) * robot.FlywheelConstants_FLYWHEEL_MOTOR_TO_WHEEL / k))
}

func (plant *FlywheelBursts_Plant) GetVelocity() float64 {
	return plant.Reading(plant.Phase)
}

func (plant *FlywheelBursts_Plant) GetCurrentPosition() int32 {
	return plant.Position(plant.Phase)
}

func (plant *FlywheelBursts_Plant) SetPower(power float64) {
	plant.Pending = fmax(-1, fmin(1, power))
}

func (plant *FlywheelBursts_Plant) GetPower() float64 {
	return plant.Duty
}

func (plant *FlywheelBursts_Plant) SetDirection(direction *robot.DcMotorSimple_Direction) {
	plant.Direction = direction
}

func (plant *FlywheelBursts_Plant) GetDirection() *robot.DcMotorSimple_Direction {
	return plant.Direction
}

func (plant *FlywheelBursts_Plant) SetMode(mode *robot.DcMotor_RunMode) {
	plant.Mode = mode
}

func (plant *FlywheelBursts_Plant) GetMode() *robot.DcMotor_RunMode {
	return plant.Mode
}

func (plant *FlywheelBursts_Plant) SetZeroPowerBehavior(zeroPowerBehavior *robot.DcMotor_ZeroPowerBehavior) {
}

func FlywheelBursts_copyCoefficients() *robot.FlywheelPIDVSCoefficients {
	k := robot.FlywheelConstants_FLYWHEEL_PIDVS_COEFFICIENTS
	return robot.NewFlywheelPIDVSCoefficients(k.KpFar, k.KpClose, k.KiFar, k.KiClose, k.Kd, k.Kv, k.Ks, k.KsSignWidth, k.ISwitch, k.PSwitch, k.KISmash, k.MinP, k.MaxP, k.MinI, k.MaxI, k.MinD, k.MaxD)
}

// geeg(), fitted() and june12() are the one-motor robot: the code gets the model and gains of that wheel, as the constants were then
func FlywheelBursts_oldWheelCode(f *robot.Flywheel, c *FlywheelBursts_Config) {
	f.SetVelocityPIDVSCoefficients(robot.NewFlywheelPIDVSCoefficients(0.151057, 0.100795, 0, 0.002, 0.00039, 0.00449623, 0.00154157, 35, 110, 110, 0.05, -2, 8, -0.3, 0.3, -0.4, 0.4))
	FlywheelBursts_oldModel(f, c.Accel, c.Kv, c.Ks, c.Coast)
}

// accel x max(volts - kv w - ks - load, -coast), written as a FlywheelModel
func FlywheelBursts_oldModel(f *robot.Flywheel, accel, kv, ks, coast float64) {
	m := robot.NewFlywheelModel()
	m.AccelPerVolt = accel
	m.Kv = kv
	m.Ks = ks - coast
	m.F0 = coast
	m.F1 = 0
	m.F2 = 0
	m.Softness = 0.001
	f.SetModel(m)
}

type FlywheelBursts_Tweak = func(f *robot.Flywheel, g *robot.FeedGate)

// every loop, after the flywheel's update (where the SHT tuner sits)
type FlywheelBursts_Hook = func(t float64, f *robot.Flywheel, g *robot.FeedGate, open bool)

func FlywheelBursts_run_Config(c *FlywheelBursts_Config) *FlywheelBursts_Result {
	return FlywheelBursts_run_Config_Tweak_Hook(c, nil, nil)
}

func FlywheelBursts_run_Config_Tweak_Hook(c *FlywheelBursts_Config, tweak FlywheelBursts_Tweak, hook FlywheelBursts_Hook) *FlywheelBursts_Result {
	rnd := jrt.NewRandom(c.Seed)
	r := NewFlywheelBursts_Result()
	plant := NewFlywheelBursts_Plant(c, rnd)
	gate := robot.NewFeedGate()
	func() {
		clock := simcode.NewSimClock()
		defer clock.Close()
		map_ := robot.NewHardwareMap()
		map_.SimVoltageSensor = func() float64 { return plant.Bus + 0.02*rnd.NextGaussian() }
		code := robot.NewFlywheel(plant, plant.Second)
		code.SetVelocityPIDVSCoefficients(FlywheelBursts_copyCoefficients())
		if c.OneMotor {
			FlywheelBursts_oldWheelCode(code, c)
		}
		code.InitVoltageSensor(map_)
		code.UseObserver = c.Observer
		if tweak != nil {
			tweak(code, gate)
		}

		target, nextLoop, nextBurst, triggerUntil, burstEnd := 1460.0, 0.0, 3.0, -1.0, -1.0
		driveUntil, nextContact := -1.0, jrt.Double_NaN
		burst, ballsLeft, index := int32(0), int32(0), int32(0)
		open, wasOpen, shot := false, false, false
		shotStart, openTime := 0.0, 0.0
		heldUntil, passUntil := jrt.Double_NEGATIVE_INFINITY, jrt.Double_NEGATIVE_INFINITY
		below := c.Below
		above := c.Above
		trueBelow, trueAbove := below, above
		onWheel := 0
		for t := 0.0; t < c.Seconds; t += FlywheelBursts_H {
			f := t / c.Seconds
			plant.OpenVolts = c.StartVolts + (c.EndVolts-c.StartVolts)*f
			plant.Load = c.StartLoad + (c.EndLoad-c.StartLoad)*f
			if t >= driveUntil && rnd.NextDouble() < c.DrivePerSecond*FlywheelBursts_H {
				driveUntil = t + 0.2 + 0.4*rnd.NextDouble()
			}
			var v float64
			if t < driveUntil {
				v = c.DriveAmps * (0.4 + 0.6*rnd.NextDouble())
			}
			plant.OtherAmps = 2 + v

			if t >= nextBurst-c.Settle && t < nextBurst-c.Settle+FlywheelBursts_H {
				target = 1425 + 85*rnd.NextDouble()
			}
			if t >= nextBurst {
				burst++
				ballsLeft = jrt.D2I(c.Balls)
				index = 0
				triggerUntil = t + c.Press
				shot = true
				shotStart = t
				openTime = 0
				burstEnd = jrt.Double_NaN
				below = c.Below * (0.85 + 0.3*rnd.NextDouble())
				above = c.Above * (0.85 + 0.3*rnd.NextDouble())
				trueBelow = below * (1 + c.WindowSpread*(2*rnd.NextDouble()-1))
				trueAbove = above * (1 + c.WindowSpread*(2*rnd.NextDouble()-1))
				nextBurst = t + c.BurstsEvery*(0.7+0.6*rnd.NextDouble())
			}
			trigger := t < triggerUntil && ballsLeft > 0 && openTime < c.OpenSeconds
			if trigger && open {
				openTime += FlywheelBursts_H
			}
			if shot && !trigger {
				shot = false
				var v2 float64
				if !(ballsLeft > 0) {
					v2 = c.OpenSeconds - openTime
				}
				r.ShotSeconds += fmin(c.Press, t-shotStart+v2)
			}
			if trigger {
				r.TriggerSeconds += FlywheelBursts_H
			}

			if t >= nextLoop {
				dt := fmax(0.015, fmin(0.15, c.LoopMedian*jrt.Math_exp(c.LoopSpread*rnd.NextGaussian())))
				nextLoop = t + dt
				clock.Set(t)
				plant.ReadTime = t
				if c.Gate {
					fw := code
					gate.Configure(code.GetContacts())
					open = gate.Update(t, trigger, target, fw.PredictVelocity, code.ExpectedContact, code.FirstContactSeconds, code.BallIntervalSeconds, below, above)
				} else {
					open = trigger
				}
				code.SetFeeding(open)
				// as the Shooter sets them from CellGeometry
				code.WindowBelow = below
				code.WindowAbove = above
				code.SetVelocity(target, false)
				code.Update()
				if hook != nil {
					hook(t, code, gate, open)
				}
				plant.PendingAt = t + 0.3*dt
				if c.Trace {
					r.Trace.Add([]float64{t, plant.W - target, code.GetObserverVelocity() - target, float64(either[int32](open, 1, 0)), gate.PredictedError, gate.JudgedIn, float64(gate.Committed), code.ExpectedContact - t, code.Observer.BallDrop, plant.Bus})
				}
				e := plant.W - target
				if !open && ballsLeft == 0 && t-burstEnd > 1 && math.Abs(e) < 60 {
					r.SteadySquares += e * e
					r.SteadyCount++
				}
			}
			plant.Step(t)

			for k := r.Balls.Size() - 1; onWheel > 0 && k >= 0 && k >= r.Balls.Size()-4; k-- {
				on := r.Balls.Get(k)
				if !on.OnWheel {
					continue
				}
				var own float64
				if c.BallSeconds > 0 {
					own = on.Drop * fmin(1, (t-on.Time)/c.BallSeconds)
				} else {
					own = on.Drop
				}
				on.FeltSum += plant.W - target + own
				on.FeltCount++
				if t-on.Time >= c.ContactSeconds {
					on.OnWheel = false
					onWheel--
					on.Error = on.FeltSum / float64(on.FeltCount)
				}
			}

			// the blocker: a ball reaches the wheel firstContact after it opens, then every interval; shut, the next one waits
			// unless it's already within commit of the wheel
			if open && !wasOpen {
				if index == 0 {
					heldUntil = t + fmax(0.15, c.FirstContact+c.FirstContactSpread*rnd.NextGaussian())
				} else {
					heldUntil = t + fmax(0.11, c.ReopenContact+c.ReopenSpread*rnd.NextGaussian())
				}
				if ballsLeft > 0 && !(nextContact == nextContact) {
					nextContact = heldUntil
				}
			}
			if !open && wasOpen {
				passUntil = t + fmax(0.03, c.Commit+c.CommitSpread*rnd.NextGaussian())
				if nextContact == nextContact && nextContact > passUntil {
					nextContact = jrt.Double_NaN
				}
			}
			wasOpen = open
			if nextContact == nextContact && t >= nextContact && ballsLeft > 0 {
				b := NewFlywheelBursts_Ball()
				b.Burst = burst
				index++
				b.Index = index
				b.Time = t
				b.Error = plant.W - target
				b.Below = trueBelow
				b.Above = trueAbove
				b.Volts = plant.Bus
				var v2 float64
				if c.BallSpread > 0 {
					v2 = c.BallSpread * rnd.NextGaussian()
				}
				b.Shift = c.TableError + v2
				if c.Trace {
					r.Trace.Add([]float64{t, b.Error, jrt.Double_NaN, -1, b.Below, b.Above, float64(b.Index), 0, 0, 0})
				}
				r.Balls.Add(b)
				b.Drop = fmax(c.MinDrop, c.BallDrop+c.BallDropSpread*rnd.NextGaussian())
				b.OnWheel = c.ContactSeconds > 0
				if b.OnWheel {
					onWheel++
				}
				plant.Ball(b.Drop)
				ballsLeft--
				// shut, one right behind it can be past the blocker too; one that wasn't left when it opened again
				nextContact = t + fmax(c.MinInterval, c.Interval+c.IntervalSpread*rnd.NextGaussian())
				// two nearly together
				if c.DoubleShare > 0 && rnd.NextDouble() < c.DoubleShare {
					nextContact = t + c.DoubleGap
				}
				if open && nextContact > passUntil {
					nextContact = fmax(nextContact, heldUntil)
				}
				if ballsLeft == 0 || !open && nextContact > passUntil {
					nextContact = jrt.Double_NaN
				}
				if ballsLeft == 0 {
					burstEnd = t
				}
			}
			if ballsLeft == 0 && burstEnd == burstEnd && t-burstEnd > 0.05 && t-burstEnd < 1.0 {
				over := plant.W - target
				if over > 0 {
					r.OvershootSum += over * FlywheelBursts_H
					r.OvershootCount += FlywheelBursts_H
				}
			}
		}
		r.Holds = gate.Holds
		r.Bursts = burst
		r.ContactsSeen = code.GetContacts()
	}()
	return r
}

type FlywheelBursts_Plant_1 struct {
	Outer      *FlywheelBursts_Plant
	Direction2 *robot.DcMotorSimple_Direction
	Mode2      *robot.DcMotor_RunMode
}

func (i *FlywheelBursts_Plant_1) GetVelocity() float64 {
	if i.Outer.C.SecondEncoder {
		return float64(robot.FlywheelActuator_secondEncoderSign()) * i.Outer.Reading(i.Outer.Phase2)
	}
	return 0
}

func (i *FlywheelBursts_Plant_1) GetCurrentPosition() int32 {
	if i.Outer.C.SecondEncoder {
		return robot.FlywheelActuator_secondEncoderSign() * i.Outer.Position(i.Outer.Phase2)
	}
	return 0
}

func (i *FlywheelBursts_Plant_1) SetPower(power float64) {
	i.Outer.Pending2 = fmax(-1, fmin(1, power))
}

func (i *FlywheelBursts_Plant_1) GetPower() float64 {
	return i.Outer.Duty2
}

func (i *FlywheelBursts_Plant_1) SetDirection(d *robot.DcMotorSimple_Direction) {
	i.Direction2 = d
}

func (i *FlywheelBursts_Plant_1) GetDirection() *robot.DcMotorSimple_Direction {
	return i.Direction2
}

func (i *FlywheelBursts_Plant_1) SetMode(m *robot.DcMotor_RunMode) {
	i.Mode2 = m
}

func (i *FlywheelBursts_Plant_1) GetMode() *robot.DcMotor_RunMode {
	return i.Mode2
}

func (i *FlywheelBursts_Plant_1) SetZeroPowerBehavior(zeroPowerBehavior *robot.DcMotor_ZeroPowerBehavior) {
}

var FlywheelBursts_Config_javaClass = jrt.NewClass("org.athletech.sim.scenarios.FlywheelBursts$Config", func() []*jrt.Field {
	return []*jrt.Field{
		jrt.NewPrivateField("observer", "boolean", func(o any) any { return o.(*FlywheelBursts_Config).Observer }, func(o, v any) { o.(*FlywheelBursts_Config).Observer = v.(bool) }),
		jrt.NewPrivateField("gate", "boolean", func(o any) any { return o.(*FlywheelBursts_Config).Gate }, func(o, v any) { o.(*FlywheelBursts_Config).Gate = v.(bool) }),
		jrt.NewPrivateField("seed", "long", func(o any) any { return o.(*FlywheelBursts_Config).Seed }, func(o, v any) { o.(*FlywheelBursts_Config).Seed = v.(int64) }),
		jrt.NewPrivateField("seconds", "double", func(o any) any { return o.(*FlywheelBursts_Config).Seconds }, func(o, v any) { o.(*FlywheelBursts_Config).Seconds = v.(float64) }),
		jrt.NewPrivateField("burstsEvery", "double", func(o any) any { return o.(*FlywheelBursts_Config).BurstsEvery }, func(o, v any) { o.(*FlywheelBursts_Config).BurstsEvery = v.(float64) }),
		jrt.NewPrivateField("balls", "double", func(o any) any { return o.(*FlywheelBursts_Config).Balls }, func(o, v any) { o.(*FlywheelBursts_Config).Balls = v.(float64) }),
		jrt.NewPrivateField("accel", "double", func(o any) any { return o.(*FlywheelBursts_Config).Accel }, func(o, v any) { o.(*FlywheelBursts_Config).Accel = v.(float64) }),
		jrt.NewPrivateField("kv", "double", func(o any) any { return o.(*FlywheelBursts_Config).Kv }, func(o, v any) { o.(*FlywheelBursts_Config).Kv = v.(float64) }),
		jrt.NewPrivateField("ks", "double", func(o any) any { return o.(*FlywheelBursts_Config).Ks }, func(o, v any) { o.(*FlywheelBursts_Config).Ks = v.(float64) }),
		jrt.NewPrivateField("coast", "double", func(o any) any { return o.(*FlywheelBursts_Config).Coast }, func(o, v any) { o.(*FlywheelBursts_Config).Coast = v.(float64) }),
		jrt.NewPrivateField("readAgeMax", "double", func(o any) any { return o.(*FlywheelBursts_Config).ReadAgeMax }, func(o, v any) { o.(*FlywheelBursts_Config).ReadAgeMax = v.(float64) }),
		jrt.NewPrivateField("rInternal", "double", func(o any) any { return o.(*FlywheelBursts_Config).RInternal }, func(o, v any) { o.(*FlywheelBursts_Config).RInternal = v.(float64) }),
		jrt.NewPrivateField("rMotor", "double", func(o any) any { return o.(*FlywheelBursts_Config).RMotor }, func(o, v any) { o.(*FlywheelBursts_Config).RMotor = v.(float64) }),
		jrt.NewPrivateField("startVolts", "double", func(o any) any { return o.(*FlywheelBursts_Config).StartVolts }, func(o, v any) { o.(*FlywheelBursts_Config).StartVolts = v.(float64) }),
		jrt.NewPrivateField("endVolts", "double", func(o any) any { return o.(*FlywheelBursts_Config).EndVolts }, func(o, v any) { o.(*FlywheelBursts_Config).EndVolts = v.(float64) }),
		jrt.NewPrivateField("startLoad", "double", func(o any) any { return o.(*FlywheelBursts_Config).StartLoad }, func(o, v any) { o.(*FlywheelBursts_Config).StartLoad = v.(float64) }),
		jrt.NewPrivateField("endLoad", "double", func(o any) any { return o.(*FlywheelBursts_Config).EndLoad }, func(o, v any) { o.(*FlywheelBursts_Config).EndLoad = v.(float64) }),
		jrt.NewPrivateField("driveAmps", "double", func(o any) any { return o.(*FlywheelBursts_Config).DriveAmps }, func(o, v any) { o.(*FlywheelBursts_Config).DriveAmps = v.(float64) }),
		jrt.NewPrivateField("drivePerSecond", "double", func(o any) any { return o.(*FlywheelBursts_Config).DrivePerSecond }, func(o, v any) { o.(*FlywheelBursts_Config).DrivePerSecond = v.(float64) }),
		jrt.NewPrivateField("ballDrop", "double", func(o any) any { return o.(*FlywheelBursts_Config).BallDrop }, func(o, v any) { o.(*FlywheelBursts_Config).BallDrop = v.(float64) }),
		jrt.NewPrivateField("ballDropSpread", "double", func(o any) any { return o.(*FlywheelBursts_Config).BallDropSpread }, func(o, v any) { o.(*FlywheelBursts_Config).BallDropSpread = v.(float64) }),
		jrt.NewPrivateField("ballSeconds", "double", func(o any) any { return o.(*FlywheelBursts_Config).BallSeconds }, func(o, v any) { o.(*FlywheelBursts_Config).BallSeconds = v.(float64) }),
		jrt.NewPrivateField("f0", "double", func(o any) any { return o.(*FlywheelBursts_Config).F0 }, func(o, v any) { o.(*FlywheelBursts_Config).F0 = v.(float64) }),
		jrt.NewPrivateField("f1", "double", func(o any) any { return o.(*FlywheelBursts_Config).F1 }, func(o, v any) { o.(*FlywheelBursts_Config).F1 = v.(float64) }),
		jrt.NewPrivateField("f2", "double", func(o any) any { return o.(*FlywheelBursts_Config).F2 }, func(o, v any) { o.(*FlywheelBursts_Config).F2 = v.(float64) }),
		jrt.NewPrivateField("fade", "double", func(o any) any { return o.(*FlywheelBursts_Config).Fade }, func(o, v any) { o.(*FlywheelBursts_Config).Fade = v.(float64) }),
		jrt.NewPrivateField("readNoise", "double", func(o any) any { return o.(*FlywheelBursts_Config).ReadNoise }, func(o, v any) { o.(*FlywheelBursts_Config).ReadNoise = v.(float64) }),
		jrt.NewPrivateField("doubleShare", "double", func(o any) any { return o.(*FlywheelBursts_Config).DoubleShare }, func(o, v any) { o.(*FlywheelBursts_Config).DoubleShare = v.(float64) }),
		jrt.NewPrivateField("doubleGap", "double", func(o any) any { return o.(*FlywheelBursts_Config).DoubleGap }, func(o, v any) { o.(*FlywheelBursts_Config).DoubleGap = v.(float64) }),
		jrt.NewPrivateField("minDrop", "double", func(o any) any { return o.(*FlywheelBursts_Config).MinDrop }, func(o, v any) { o.(*FlywheelBursts_Config).MinDrop = v.(float64) }),
		jrt.NewPrivateField("minInterval", "double", func(o any) any { return o.(*FlywheelBursts_Config).MinInterval }, func(o, v any) { o.(*FlywheelBursts_Config).MinInterval = v.(float64) }),
		jrt.NewPrivateField("countJitter", "double", func(o any) any { return o.(*FlywheelBursts_Config).CountJitter }, func(o, v any) { o.(*FlywheelBursts_Config).CountJitter = v.(float64) }),
		jrt.NewPrivateField("catches", "double", func(o any) any { return o.(*FlywheelBursts_Config).Catches }, func(o, v any) { o.(*FlywheelBursts_Config).Catches = v.(float64) }),
		jrt.NewPrivateField("catchVolts", "double", func(o any) any { return o.(*FlywheelBursts_Config).CatchVolts }, func(o, v any) { o.(*FlywheelBursts_Config).CatchVolts = v.(float64) }),
		jrt.NewPrivateField("secondEncoder", "boolean", func(o any) any { return o.(*FlywheelBursts_Config).SecondEncoder }, func(o, v any) { o.(*FlywheelBursts_Config).SecondEncoder = v.(bool) }),
		jrt.NewPrivateField("oneMotor", "boolean", func(o any) any { return o.(*FlywheelBursts_Config).OneMotor }, func(o, v any) { o.(*FlywheelBursts_Config).OneMotor = v.(bool) }),
		jrt.NewPrivateField("countsPerWheelTick", "double", func(o any) any { return o.(*FlywheelBursts_Config).CountsPerWheelTick }, func(o, v any) { o.(*FlywheelBursts_Config).CountsPerWheelTick = v.(float64) }),
		jrt.NewPrivateField("contactSeconds", "double", func(o any) any { return o.(*FlywheelBursts_Config).ContactSeconds }, func(o, v any) { o.(*FlywheelBursts_Config).ContactSeconds = v.(float64) }),
		jrt.NewPrivateField("firstContact", "double", func(o any) any { return o.(*FlywheelBursts_Config).FirstContact }, func(o, v any) { o.(*FlywheelBursts_Config).FirstContact = v.(float64) }),
		jrt.NewPrivateField("interval", "double", func(o any) any { return o.(*FlywheelBursts_Config).Interval }, func(o, v any) { o.(*FlywheelBursts_Config).Interval = v.(float64) }),
		jrt.NewPrivateField("intervalSpread", "double", func(o any) any { return o.(*FlywheelBursts_Config).IntervalSpread }, func(o, v any) { o.(*FlywheelBursts_Config).IntervalSpread = v.(float64) }),
		jrt.NewPrivateField("commit", "double", func(o any) any { return o.(*FlywheelBursts_Config).Commit }, func(o, v any) { o.(*FlywheelBursts_Config).Commit = v.(float64) }),
		jrt.NewPrivateField("commitSpread", "double", func(o any) any { return o.(*FlywheelBursts_Config).CommitSpread }, func(o, v any) { o.(*FlywheelBursts_Config).CommitSpread = v.(float64) }),
		jrt.NewPrivateField("firstContactSpread", "double", func(o any) any { return o.(*FlywheelBursts_Config).FirstContactSpread }, func(o, v any) { o.(*FlywheelBursts_Config).FirstContactSpread = v.(float64) }),
		jrt.NewPrivateField("reopenContact", "double", func(o any) any { return o.(*FlywheelBursts_Config).ReopenContact }, func(o, v any) { o.(*FlywheelBursts_Config).ReopenContact = v.(float64) }),
		jrt.NewPrivateField("reopenSpread", "double", func(o any) any { return o.(*FlywheelBursts_Config).ReopenSpread }, func(o, v any) { o.(*FlywheelBursts_Config).ReopenSpread = v.(float64) }),
		jrt.NewPrivateField("loopMedian", "double", func(o any) any { return o.(*FlywheelBursts_Config).LoopMedian }, func(o, v any) { o.(*FlywheelBursts_Config).LoopMedian = v.(float64) }),
		jrt.NewPrivateField("loopSpread", "double", func(o any) any { return o.(*FlywheelBursts_Config).LoopSpread }, func(o, v any) { o.(*FlywheelBursts_Config).LoopSpread = v.(float64) }),
		jrt.NewPrivateField("below", "double", func(o any) any { return o.(*FlywheelBursts_Config).Below }, func(o, v any) { o.(*FlywheelBursts_Config).Below = v.(float64) }),
		jrt.NewPrivateField("above", "double", func(o any) any { return o.(*FlywheelBursts_Config).Above }, func(o, v any) { o.(*FlywheelBursts_Config).Above = v.(float64) }),
		jrt.NewPrivateField("windowSpread", "double", func(o any) any { return o.(*FlywheelBursts_Config).WindowSpread }, func(o, v any) { o.(*FlywheelBursts_Config).WindowSpread = v.(float64) }),
		jrt.NewPrivateField("tableError", "double", func(o any) any { return o.(*FlywheelBursts_Config).TableError }, func(o, v any) { o.(*FlywheelBursts_Config).TableError = v.(float64) }),
		jrt.NewPrivateField("ballSpread", "double", func(o any) any { return o.(*FlywheelBursts_Config).BallSpread }, func(o, v any) { o.(*FlywheelBursts_Config).BallSpread = v.(float64) }),
		jrt.NewPrivateField("settle", "double", func(o any) any { return o.(*FlywheelBursts_Config).Settle }, func(o, v any) { o.(*FlywheelBursts_Config).Settle = v.(float64) }),
		jrt.NewPrivateField("press", "double", func(o any) any { return o.(*FlywheelBursts_Config).Press }, func(o, v any) { o.(*FlywheelBursts_Config).Press = v.(float64) }),
		jrt.NewPrivateField("openSeconds", "double", func(o any) any { return o.(*FlywheelBursts_Config).OpenSeconds }, func(o, v any) { o.(*FlywheelBursts_Config).OpenSeconds = v.(float64) }),
		jrt.NewPrivateField("trace", "boolean", func(o any) any { return o.(*FlywheelBursts_Config).Trace }, func(o, v any) { o.(*FlywheelBursts_Config).Trace = v.(bool) }),
	}
})
