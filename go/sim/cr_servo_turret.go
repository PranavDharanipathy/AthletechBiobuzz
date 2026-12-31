package sim

import (
	"math"

	"biobuzz/jrt"
)

type CrServoTurret struct {
	P *CrServoTurret_Params

	LeftSign, RightSign, LeftStrength, RightStrength, EncoderSign float64
	Jammed                                                        bool

	X, W, RobotAccel                float64
	LeftNow, RightNow, PushingSince float64
	PipeTime, PipeLeft, PipeRight   []float64
	PipeHead, PipeCount             int32

	Noise *jrt.Random

	SyncAmplitude, SyncHz, BandRms, Now float64
	BandHz, BandPhase                   []float64

	Lanyards *jrt.List[[]float64]
}

func NewCrServoTurret(p *CrServoTurret_Params, seed int64) *CrServoTurret {
	return &CrServoTurret{
		LeftSign:      1,
		RightSign:     1,
		LeftStrength:  1,
		RightStrength: 1,
		EncoderSign:   1,
		PushingSince:  jrt.Double_NaN,
		PipeTime:      make([]float64, CrServoTurret_PIPE),
		PipeLeft:      make([]float64, CrServoTurret_PIPE),
		PipeRight:     make([]float64, CrServoTurret_PIPE),
		BandHz:        []float64{8, 11, 14},
		BandPhase:     make([]float64, 3),
		Lanyards:      jrt.NewArrayList[[]float64](),
		P:             p,
		Noise:         jrt.NewRandom(seed),
	}
}

type CrServoTurret_Params struct {
	Gain, TimeConstant, DeadTime, KineticFriction, BreakawayFriction, VelocityNoise, MaxSpeed, MaxAcceleration float64
	StartDelay                                                                                                 float64
	// a servo slows down before its top speed instead of at it: gain at a few volts, bending toward BendOver x MaxSpeed. 0 = straight up to the top
	Bend, BendOver           float64
	CoastDecel, NeutralDecel float64
}

func NewCrServoTurret_Params_double_double_double_double_double_double(gain, timeConstant, deadTime, kineticFriction, breakawayFriction, velocityNoise float64) *CrServoTurret_Params {
	return NewCrServoTurret_Params_double_double_double_double_double_double_double_double(gain, timeConstant, deadTime, kineticFriction, breakawayFriction, velocityNoise, jrt.Double_POSITIVE_INFINITY, jrt.Double_POSITIVE_INFINITY)
}

func NewCrServoTurret_Params_double_double_double_double_double_double_double_double(gain, timeConstant, deadTime, kineticFriction, breakawayFriction, velocityNoise, maxSpeed, maxAcceleration float64) *CrServoTurret_Params {
	p := &CrServoTurret_Params{CoastDecel: jrt.Double_POSITIVE_INFINITY, NeutralDecel: jrt.Double_POSITIVE_INFINITY}
	if !(gain > 0) || !(timeConstant > 0) || deadTime < 0 || kineticFriction < 0 || breakawayFriction < 0 {
		panic(jrt.NewIllegalArgumentException("turret gain and lag must be positive, dead time and friction not negative"))
	}
	p.Gain = gain
	p.TimeConstant = timeConstant
	p.DeadTime = deadTime
	p.KineticFriction = kineticFriction
	p.BreakawayFriction = fmax(breakawayFriction, kineticFriction)
	p.VelocityNoise = velocityNoise
	p.MaxSpeed = either(maxSpeed > 0, maxSpeed, jrt.Double_POSITIVE_INFINITY)
	p.MaxAcceleration = either(maxAcceleration > 0, maxAcceleration, jrt.Double_POSITIVE_INFINITY)
	return p
}

const CrServoTurret_PIPE int32 = 512

func (c *CrServoTurret) AddLanyard(tautTicks, side, voltsPerTick, maxVolts, dragVolts float64) {
	c.Lanyards.Add([]float64{tautTicks, jrt.Math_signum(side), voltsPerTick, maxVolts, dragVolts})
}

func (c *CrServoTurret) LanyardVolts() float64 {
	var direction float64
	if math.Abs(c.W) >= 1 {
		direction = jrt.Math_signum(c.W)
	}
	return c.LanyardVolts_double_double(c.X, direction)
}

func (c *CrServoTurret) LanyardVolts_double_double(position, direction float64) float64 {
	total := 0.0
	for i := range c.Lanyards.Size() {
		l := c.Lanyards.Get(i)
		stretch := l[1] * (position - l[0])
		if stretch <= 0 {
			continue
		}
		total -= l[1] * fmin(l[3], l[2]*stretch)
		total -= l[4] * direction
	}
	return total
}

func (c *CrServoTurret) Place_double(ticks float64) {
	c.X = ticks
	c.W = 0
}

// a log replay starts it moving: position and speed (ticks, ticks/s), with these volts already reaching the servos
func (c *CrServoTurret) Place_double_double_double(ticks, ticksPerSecond, volts float64) {
	c.X = ticks
	c.W = ticksPerSecond
	c.RightNow = volts
	c.LeftNow = c.RightNow
	c.PipeHead, c.PipeCount = 0, 0
	c.PushingSince = jrt.Double_NaN
}

func (c *CrServoTurret) Command(now, leftVolts, rightVolts float64) {
	if c.PipeCount == CrServoTurret_PIPE {
		c.PipeHead = (c.PipeHead + 1) % CrServoTurret_PIPE
		c.PipeCount--
	}
	k := (c.PipeHead + c.PipeCount) % CrServoTurret_PIPE
	c.PipeTime[k] = now + c.P.DeadTime
	c.PipeLeft[k] = leftVolts
	c.PipeRight[k] = rightVolts
	c.PipeCount++
}

func (c *CrServoTurret) SetRobotAcceleration(ticksPerSecondSquared float64) {
	c.RobotAccel = ticksPerSecondSquared
}

func (c *CrServoTurret) SetVibration(syncRmsTicks, syncHz, bandRmsTicks float64) {
	c.SyncAmplitude = syncRmsTicks * jrt.Math_sqrt(2)
	c.SyncHz = syncHz
	c.BandRms = bandRmsTicks
}

func (c *CrServoTurret) Shake() float64 {
	band := 0.0
	for k := range 3 {
		band += jrt.Math_sin(2*jrt.Math_PI*c.BandHz[k]*c.Now + c.BandPhase[k])
	}
	return c.SyncAmplitude*jrt.Math_sin(2*jrt.Math_PI*c.SyncHz*c.Now) + c.BandRms*band/jrt.Math_sqrt(1.5)
}

func (c *CrServoTurret) ShakeRate() float64 {
	band := 0.0
	for k := range 3 {
		band += 2 * jrt.Math_PI * c.BandHz[k] * jrt.Math_cos(2*jrt.Math_PI*c.BandHz[k]*c.Now+c.BandPhase[k])
	}
	return c.SyncAmplitude*2*jrt.Math_PI*c.SyncHz*jrt.Math_cos(2*jrt.Math_PI*c.SyncHz*c.Now) + c.BandRms*band/jrt.Math_sqrt(1.5)
}

func (c *CrServoTurret) Step(now, h float64) {
	c.Now = now
	if c.BandRms > 0 {
		for k := range 3 {
			c.BandPhase[k] += 3 * math.Sqrt(h) * c.Noise.NextGaussian()
		}
	}

	for c.PipeCount > 0 && c.PipeTime[c.PipeHead] <= now {
		c.LeftNow = c.PipeLeft[c.PipeHead]
		c.RightNow = c.PipeRight[c.PipeHead]
		c.PipeHead = (c.PipeHead + 1) % CrServoTurret_PIPE
		c.PipeCount--
	}
	if c.Jammed {
		c.W = 0
		return
	}
	u := (c.LeftSign*c.LeftStrength*c.LeftNow+c.RightSign*c.RightStrength*c.RightNow)/2 + c.LanyardVolts()
	if math.Abs(c.W) < 1 {
		if math.Abs(u) <= c.P.BreakawayFriction {
			c.W = 0
			c.PushingSince = jrt.Double_NaN
			return
		}
		if c.PushingSince != c.PushingSince {
			c.PushingSince = now
		}
		if now-c.PushingSince < c.P.StartDelay-c.P.DeadTime {
			c.W = 0
			return
		}
		c.W = jrt.Math_signum(u) * 1.5
	}
	c.PushingSince = jrt.Double_NaN
	var next float64
	if jrt.Double_isInfinite(c.P.CoastDecel) {
		wanted := c.P.SteadySpeed(u - c.P.KineticFriction*jrt.Math_signum(c.W))
		rate := (wanted-c.W)/c.P.TimeConstant - c.RobotAccel
		var cap_ float64
		if rate*c.W >= 0 {
			cap_ = c.P.MaxAcceleration
		} else {
			cap_ = 3 * c.P.MaxAcceleration
		}
		next = c.W + h*fmax(-cap_, fmin(cap_, rate))
	} else {
		wanted := 0.0
		if math.Abs(u) > c.P.KineticFriction {
			wanted = jrt.Math_signum(u) * c.P.SteadySpeed(math.Abs(u)-c.P.KineticFriction)
		}
		var rate float64
		if math.Abs(u) <= 0.1 {
			rate = -jrt.Math_signum(c.W) * fmin(c.P.NeutralDecel, math.Abs(c.W)/h)
		} else if jrt.Math_signum(u) != jrt.Math_signum(c.W) {
			rate = fmax(-3*c.P.MaxAcceleration, fmin(3*c.P.MaxAcceleration, (wanted-c.W)/c.P.TimeConstant))
		} else if math.Abs(wanted) >= math.Abs(c.W) {
			rate = fmax(-c.P.MaxAcceleration, fmin(c.P.MaxAcceleration, (wanted-c.W)/c.P.TimeConstant))
		} else {
			rate = -jrt.Math_signum(c.W) * fmin(c.P.CoastDecel, math.Abs(c.W-wanted)/h)
		}
		next = c.W + h*(rate-c.RobotAccel)
	}
	if jrt.Math_signum(next) != jrt.Math_signum(c.W) && (math.Abs(u) <= c.P.BreakawayFriction || jrt.Math_signum(u) == jrt.Math_signum(c.W)) {
		next = 0
	}
	c.W = next
	c.X += c.W * h
}

func (c *CrServoTurret) EncoderPosition() float64 {
	return c.EncoderSign * float64(jrt.Math_round(c.X+c.Shake()))
}

func (c *CrServoTurret) EncoderVelocity() float64 {
	return c.EncoderSign * float64(jrt.Math_round(c.W+c.ShakeRate()+c.P.VelocityNoise*c.Noise.NextGaussian()))
}

func (c *CrServoTurret) Aim() float64 {
	return c.X + c.Shake()
}

func (c *CrServoTurret) Position() float64 {
	return c.X
}

func (c *CrServoTurret) Velocity() float64 {
	return c.W
}

func (c *CrServoTurret) Reset() {
	c.X, c.W, c.RobotAccel, c.LeftNow, c.RightNow = 0, 0, 0, 0, 0
	c.PushingSince = jrt.Double_NaN
	c.PipeHead, c.PipeCount = 0, 0
}

// ticks/s it settles at with these volts past the friction
func (p *CrServoTurret_Params) SteadySpeed(volts float64) float64 {
	s := p.Gain * math.Abs(volts)
	if p.Bend > 0 {
		s /= math.Pow(1+math.Pow(s/(p.BendOver*p.MaxSpeed), p.Bend), 1/p.Bend)
	}
	return math.Copysign(fmin(p.MaxSpeed, s), volts)
}

// sudoxE's own bend, from the plant file
func (p *CrServoTurret_Params) Bends() {
	p.Bend, p.BendOver = MeasuredPlant_get("turret.bend"), MeasuredPlant_get("turret.bendOver")
}
