package simcode

import (
	"math"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// code in the loop: the robot's TurretAutotuneEngine + TurretController + TurretRoute on a sim CR-servo turret from the profile

const (
	TurretScenario_H float64 = 0.0005
	// the robot's servos ignore commands this long after START
	TurretScenario_SERVO_WAKE float64 = 1.1
)

var (
	TurretScenario_TURN_ANGLES = []float64{2, 5, 10, 20, 30, 45, 60, 90}
	TurretScenario_MATCH_SPINS = []float64{1.5, 3, 6}
	// from the loop reading the encoder to the servos getting the volts made from it
	TurretScenario_READ_TO_SEND = sim.MeasuredPlant_get("turret.readToSend")
)

type TurretScenario_Setup struct {
	Plant *sim.CrServoTurret_Params
	Tpd   float64
	Loop  *sim.CodeLoop
}

func NewTurretScenario_Setup() *TurretScenario_Setup { return &TurretScenario_Setup{} }

func TurretScenario_setup(rp *sim.RobotParams, ctx *sim.SimContext) *TurretScenario_Setup {
	tpd := rp.Req("turret.ticks_per_degree")
	gain := rp.Req("turret.servo_speed_dps_per_v")
	tau := rp.Req("turret.servo_time_constant_s")
	dead := rp.Req("turret.servo_dead_time_s")
	kinetic := rp.Req("turret.kinetic_friction_v")
	breakaway := rp.Req("turret.breakaway_friction_v")
	noise := rp.Opt("turret.velocity_noise_dps", 0.44)
	top := rp.Opt("turret.max_speed_dps", jrt.Double_POSITIVE_INFINITY)
	accel := rp.Opt("turret.max_accel_dps2", jrt.Double_POSITIVE_INFINITY)
	rp.RequireAll()
	if ctx.Args != nil && ctx.Args.Has("weak") {
		gain, top = sim.MeasuredPlant_get("turret.weakGain")/tpd, sim.MeasuredPlant_get("turret.weakMaxSpeed")
	}
	s := NewTurretScenario_Setup()
	s.Tpd = tpd
	s.Plant = sim.NewCrServoTurret_Params_double_double_double_double_double_double_double_double(gain*tpd, tau, dead, kinetic, breakaway, noise*tpd, top*tpd, accel*tpd)
	if ctx.Args == nil || !ctx.Args.Has("weak") {
		s.Plant.Bend, s.Plant.BendOver = rp.Opt("turret.servo_speed_bend", 0), rp.Opt("turret.servo_speed_bend_over", 1)
	}
	s.Plant.StartDelay = fmax(dead, rp.Opt("turret.servo_start_delay_s", dead))
	s.Plant.CoastDecel = rp.Opt("turret.coast_decel_dps2", jrt.Double_POSITIVE_INFINITY) * tpd
	s.Plant.NeutralDecel = rp.Opt("turret.neutral_decel_dps2", jrt.Double_POSITIVE_INFINITY) * tpd
	s.Loop = sim.CodeLoop_from(ctx.Args, rp, ctx.Seed)
	return s
}

func TurretScenario_currentKnobs() []float64 {
	return []float64{robot.TurretConstants_TURRET_KP_FAR, robot.TurretConstants_TURRET_KP_CLOSE, robot.TurretConstants_TURRET_KI_FAR, robot.TurretConstants_TURRET_KI_CLOSE, robot.TurretConstants_TURRET_KD_FAR, robot.TurretConstants_TURRET_KD_CLOSE, robot.TurretConstants_TURRET_K_HOLD_VOLTS, robot.TurretConstants_TURRET_FRICTION_DEADBAND_DEGREES, robot.TurretConstants_TURRET_MAX_I, robot.TurretConstants_TURRET_STRIBECK_DEGREES_PER_SECOND}
}

// the autotuner against the sim turret, from the robot's current values
func TurretScenario_autotune(s *TurretScenario_Setup, turret *sim.CrServoTurret, maxSeconds float64, seed int64) *robot.TurretAutotuneEngine {
	e := robot.NewTurretAutotuneEngine(s.Tpd, TurretScenario_currentKnobs(), robot.TurretConstants_TURRET_GAIN, robot.TurretConstants_TURRET_KINETIC_FRICTION, robot.TurretConstants_TURRET_BREAKAWAY_FRICTION)
	loop := sim.NewCodeLoop(s.Loop.MeanSeconds, s.Loop.Jitter, seed)
	t, next := 0.0, 0.0
	for t < maxSeconds && !e.IsDone() && !e.IsFaulted() {
		if t >= next {
			e.Update(t, turret.EncoderPosition())
			var v float64
			if !(t < TurretScenario_SERVO_WAKE) {
				v = e.GetVolts()
			}
			turret.Command(t+TurretScenario_READ_TO_SEND, v, v)
			next += loop.Next()
		}
		turret.Step(t, TurretScenario_H)
		t += TurretScenario_H
	}
	return e
}

// the robot's controller with TurretConstants, or with what an autotune found
func TurretScenario_controller(s *TurretScenario_Setup, tuned *jrt.Map[string, jrt.Double]) *robot.TurretController {
	c := robot.NewTurretController()
	c.ApplyConstants(s.Tpd)
	if tuned == nil || tuned.IsEmpty() {
		return c
	}
	c.Gain = tuned.Get("gain").Unbox()
	c.KCoulomb = tuned.Get("kinetic_friction").Unbox()
	c.KStatic = tuned.Get("breakaway_friction").Unbox()
	c.KpFar = tuned.Get("kp_far").Unbox()
	c.KpClose = tuned.Get("kp_close").Unbox()
	c.KiFar = tuned.Get("ki_far").Unbox()
	c.KiClose = tuned.Get("ki_close").Unbox()
	c.KdFar = tuned.Get("kd_far").Unbox()
	c.KdClose = tuned.Get("kd_close").Unbox()
	c.KHold = tuned.Get("k_hold_volts").Unbox()
	c.FrictionDeadband = tuned.Get("friction_deadband_degrees").Unbox() * s.Tpd
	c.MaxI = tuned.Get("max_i").Unbox()
	c.MinI = -c.MaxI
	c.StribeckVelocity = tuned.Get("stribeck_degrees_per_second").Unbox() * s.Tpd
	return c
}

// TurretBase's own TurretSafety (no copy), at this scenario's ticks/deg, then the servo range
type TurretScenario_Limits struct {
	Safety          *robot.TurretSafety
	Frozen, Counted bool
	Controller      *robot.TurretController
}

func NewTurretScenario_Limits(tpd float64) *TurretScenario_Limits {
	l := &TurretScenario_Limits{Safety: robot.NewTurretSafety()}
	l.Safety.Tpd = tpd
	return l
}

func (l *TurretScenario_Limits) Apply(now, volts, position float64) float64 {
	if l.Controller != nil {
		l.Safety.LearnedFriction = l.Controller.FrictionTrim
	} else {
		l.Safety.LearnedFriction = 0
	}
	var v int32
	if l.Controller != nil {
		v = l.Controller.PulsesWithoutCounts
	}
	volts = l.Safety.Apply(now, volts, position, v)
	l.Frozen = l.Safety.Frozen
	l.Counted = l.Safety.Counted
	return fmax(-robot.TurretConstants_TURRET_NOMINAL_VOLTS, fmin(robot.TurretConstants_TURRET_NOMINAL_VOLTS, volts))
}

type TurretScenario_Track struct {
	SettleS, OvershootDeg, FinalDeg, PeakSpeedDps float64
}

func NewTurretScenario_Track() *TurretScenario_Track { return &TurretScenario_Track{} }

// a step from rest: settle = stays within 1 deg
func TurretScenario_step(s *TurretScenario_Setup, c *robot.TurretController, degrees float64, seed int64) *TurretScenario_Track {
	turret := sim.NewCrServoTurret(s.Plant, seed)
	loop := sim.NewCodeLoop(s.Loop.MeanSeconds, s.Loop.Jitter, seed)
	limits := NewTurretScenario_Limits(s.Tpd)
	limits.Controller = c
	c.Reset()
	r := NewTurretScenario_Track()
	target, t, next, last, settled := degrees*s.Tpd, 0.0, 0.0, 0.0, jrt.Double_NaN
	for t < 3 {
		if t >= next {
			position := turret.EncoderPosition()
			v := limits.Apply(t, c.Update(t-last, target, 0, position), position)
			last = t
			next += loop.Next()
			turret.Command(t+TurretScenario_READ_TO_SEND, v, v)
		}
		turret.Step(t, TurretScenario_H)
		e := (target - turret.Position()) / s.Tpd
		r.OvershootDeg = fmax(r.OvershootDeg, -jrt.Math_signum(degrees)*e)
		r.PeakSpeedDps = fmax(r.PeakSpeedDps, math.Abs(turret.Velocity())/s.Tpd)
		if math.Abs(e) > 1 {
			settled = jrt.Double_NaN
		} else if settled != settled {
			settled = t
		}
		t += TurretScenario_H
	}
	r.SettleS = either(settled != settled, jrt.Double_POSITIVE_INFINITY, settled)
	r.FinalDeg = (target - turret.Position()) / s.Tpd
	return r
}

func TurretScenario_heading(t float64) float64 {
	return 0.6*jrt.Math_sin(2*jrt.Math_PI*0.25*t) + 0.3*jrt.Math_sin(2*jrt.Math_PI*0.7*t)
}

func TurretScenario_headingRate(t float64) float64 {
	return 0.6*2*jrt.Math_PI*0.25*jrt.Math_cos(2*jrt.Math_PI*0.25*t) + 0.3*2*jrt.Math_PI*0.7*jrt.Math_cos(2*jrt.Math_PI*0.7*t)
}

func TurretScenario_headingAccel(t float64) float64 {
	return -0.6*jrt.Math_pow(2*jrt.Math_PI*0.25, 2)*jrt.Math_sin(2*jrt.Math_PI*0.25*t) - 0.3*jrt.Math_pow(2*jrt.Math_PI*0.7, 2)*jrt.Math_sin(2*jrt.Math_PI*0.7*t)
}

// RMS aim error (deg) holding a field direction while the robot turns back and forth, aim rate fed forward like the Shooter does
func TurretScenario_spin(s *TurretScenario_Setup, c *robot.TurretController, seed int64) float64 {
	turret := sim.NewCrServoTurret(s.Plant, seed)
	loop := sim.NewCodeLoop(s.Loop.MeanSeconds, s.Loop.Jitter, seed)
	limits := NewTurretScenario_Limits(s.Tpd)
	limits.Controller = c
	c.Reset()
	toTicks := robot.ShooterConstants_TURRET_AIM_DIRECTION * (-180) / jrt.Math_PI * s.Tpd
	t, next, last, ee, n := 0.0, 0.0, 0.0, 0.0, 0.0
	for t < 20 {
		turret.SetRobotAcceleration(TurretScenario_headingAccel(t) * 180 / jrt.Math_PI * s.Tpd)
		if t >= next {
			position := turret.EncoderPosition()
			v := limits.Apply(t, c.Update(t-last, toTicks*TurretScenario_heading(t), robot.TurretConstants_TURRET_RATE_FEEDFORWARD_SCALE*toTicks*TurretScenario_headingRate(t), position), position)
			last = t
			next += loop.Next()
			turret.Command(t+TurretScenario_READ_TO_SEND, v, v)
			if t > 2 {
				e := (toTicks*TurretScenario_heading(t) - turret.Position()) / s.Tpd
				ee += e * e
				n++
			}
		}
		turret.Step(t, TurretScenario_H)
		t += TurretScenario_H
	}
	return math.Sqrt(ee / fmax(1, n))
}

type TurretScenario_MatchSpin struct {
	MaxTravelDeg, FirstSwingDeg, FirstSwingEndDeg, AimedFraction float64
	// how far past the nearer end of the travel it got, under 0 inside it
	PastEndDeg float64
	Swings     int32
}

func NewTurretScenario_MatchSpin() *TurretScenario_MatchSpin {
	return &TurretScenario_MatchSpin{FirstSwingDeg: jrt.Double_NaN, FirstSwingEndDeg: jrt.Double_NaN, PastEndDeg: jrt.Double_NEGATIVE_INFINITY}
}

// the match aim (TurretRoute) while the robot spins round one way then back
func TurretScenario_matchSpin(s *TurretScenario_Setup, c *robot.TurretController, spin, seconds float64, seed int64) *TurretScenario_MatchSpin {
	turret := sim.NewCrServoTurret(s.Plant, seed)
	loop := sim.NewCodeLoop(s.Loop.MeanSeconds, s.Loop.Jitter, seed+7)
	limits := NewTurretScenario_Limits(s.Tpd)
	limits.Controller = c
	route := robot.NewTurretRoute()
	c.Reset()
	min_ := robot.ShooterConstants_MIN_TURRET_POSITION_IN_DEGREES
	max_ := robot.ShooterConstants_MAX_TURRET_POSITION_IN_DEGREES
	//as in Shooter: the route is in aim degrees, like the limits, the turret and the controller in encoder ticks
	dir, toAim := robot.ShooterConstants_TURRET_AIM_DIRECTION, -180/jrt.Math_PI
	r := NewTurretScenario_MatchSpin()
	t, next, last, aimed, n, half := 0.0, 0.0, 0.0, 0.0, 0.0, seconds/2
	for t < seconds {
		if t >= next {
			dt := t - last
			last = t
			next += loop.Next()
			aim := toAim * (TurretScenario_heading(t) + spin*either(t < half, t, 2*half-t))
			aimRate := toAim * (TurretScenario_headingRate(t) + either(t < half, spin, -spin))
			position := turret.EncoderPosition()
			tt := route.Update(aim, aimRate, dir*position/s.Tpd, min_, max_, robot.ShooterConstants_TURRET_SWING_MARGIN_DEGREES, t)
			ok := route.HasSwung()
			if ok {
				v2 := r.Swings
				r.Swings++
				ok = v2 == 0
			}
			if ok {
				r.FirstSwingDeg = math.Abs(position / s.Tpd)
				r.FirstSwingEndDeg = either(dir*position > 0, robot.ShooterConstants_MAX_TURRET_POSITION_IN_DEGREES, -robot.ShooterConstants_MIN_TURRET_POSITION_IN_DEGREES)
			}
			var rate float64
			if !route.IsOutside(min_, max_) {
				rate = dir * robot.TurretConstants_TURRET_RATE_FEEDFORWARD_SCALE * aimRate * s.Tpd
			}
			v := limits.Apply(t, c.Update(dt, dir*tt*s.Tpd, rate, position), position)
			turret.Command(t+TurretScenario_READ_TO_SEND, v, v)
			if math.Abs(jrt.Math_IEEEremainder(dir*position/s.Tpd-aim, 360)) < 2 {
				aimed++
			}
			n++
		}
		turret.Step(t, TurretScenario_H)
		at := dir * turret.Position() / s.Tpd
		r.MaxTravelDeg = fmax(r.MaxTravelDeg, math.Abs(at))
		r.PastEndDeg = fmax(r.PastEndDeg, fmax(at-max_, min_-at))
		t += TurretScenario_H
	}
	r.AimedFraction = either(n > 0, aimed/n, 0)
	return r
}

func TurretScenario_run(ctx *sim.SimContext) {
	rp := sim.NewRobotParams(ctx.Db)
	s := TurretScenario_setup(rp, ctx)
	ctx.Log.Println_String("== Turret (robot's real TurretAutotuneEngine + TurretController, sim CR-servo turret) ==")
	ctx.Log.Printf_Locale_String_Array(jrt.Locale_ROOT, "  sim turret: %.1f deg/s per V, lag %.0f ms, dead time %.0f ms (%.0f ms from rest), friction %.2f / %.2f V, %.2f ticks/deg; loop %s%n", s.Plant.Gain/s.Tpd, 1000*s.Plant.TimeConstant, 1000*s.Plant.DeadTime, 1000*s.Plant.StartDelay, s.Plant.KineticFriction, s.Plant.BreakawayFriction, s.Tpd, s.Loop.Describe())

	e := TurretScenario_autotune(s, sim.NewCrServoTurret(s.Plant, ctx.Seed), 3000, ctx.Seed+1)
	var v string
	if e.IsDone() {
		v = e.GetStatus()
	} else if e.IsFaulted() {
		v = "FAULT - " + jrt.Str(e.GetStatus())
	} else {
		v = "didn't finish, stuck in " + jrt.Str(e.GetStage())
	}
	ctx.Log.Println_String("  Turret Autotuner: " + jrt.Str(v))
	h := e.GetHistory()
	for k := max(0, h.Size()-6); k < h.Size(); k++ {
		ctx.Log.Println_String("    " + jrt.Str(h.Get(k)))
	}

	now := TurretScenario_controller(s, nil)
	var tuned *robot.TurretController
	if e.IsDone() {
		tuned = TurretScenario_controller(s, e.GetResults())
	}
	best := either(tuned != nil, tuned, now)
	nowStep := TurretScenario_step(s, now, 30, ctx.Seed)
	bestStep := TurretScenario_step(s, best, 30, ctx.Seed)
	nowSpin := TurretScenario_spin(s, now, ctx.Seed)
	bestSpin := TurretScenario_spin(s, best, ctx.Seed)
	ctx.Log.Printf_Locale_String_Array(jrt.Locale_ROOT, "  30 deg step: TurretConstants overshoot %.2f deg, settle %.2f s; %s overshoot %.2f deg, settle %.2f s%n", nowStep.OvershootDeg, nowStep.SettleS, either[any](tuned != nil, "autotuned", "(same)"), bestStep.OvershootDeg, bestStep.SettleS)
	ctx.Log.Printf_Locale_String_Array(jrt.Locale_ROOT, "  robot turning back and forth: RMS aim error %.2f deg (TurretConstants), %.2f deg (best)%n", nowSpin, bestSpin)

	turn := jrt.NewArrayList[[]float64]()
	turnText := jrt.NewStringBuilder()
	for _, deg := range TurretScenario_TURN_ANGLES {
		tr := TurretScenario_step(s, best, deg, ctx.Seed+jrt.D2L(deg))
		turn.Add([]float64{deg, tr.SettleS})
		turnText.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, " %.0f deg %.2f s,", deg, tr.SettleS))
	}
	ctx.Log.Println_String("  time to turn and settle:" + jrt.Str(turnText.Substring(0, turnText.Length()-1)))

	spinText := jrt.NewStringBuilder()
	for _, rate := range TurretScenario_MATCH_SPINS {
		m := TurretScenario_matchSpin(s, best, rate, 30, ctx.Seed+11)
		spinText.Append_String(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, " %.1f rad/s: max travel %.0f deg, %d swings, aimed %.0f%%;", rate, m.MaxTravelDeg, m.Swings, 100*m.AimedFraction))
	}
	ctx.Log.Println_String("  match aim, robot spinning round one way then back (aimed = within 2 deg):" + jrt.Str(spinText.Substring(0, spinText.Length()-1)))

	save := ctx.Saver(rp, "sim turret")
	save.Param("turret.step_overshoot_deg", bestStep.OvershootDeg)
	save.Param("turret.spin_tracking_error_deg", bestSpin)
	save.Curve("turret.time_to_turn", turn)
	save.Report()
	if !rp.PlaceholderInputs().IsEmpty() {
		ctx.Log.Println_String("  uses PLACEHOLDER inputs: " + jrt.String_join_CharSequence_Iterable(", ", rp.PlaceholderInputs()))
	}
	if !rp.Assumptions().IsEmpty() {
		ctx.Log.Println_String("  assumptions: " + jrt.String_join_CharSequence_Iterable("; ", rp.Assumptions()))
	}
}
