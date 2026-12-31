package simcode

import (
	"math"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

const FlywheelCodeScenario_H float64 = 0.0005

type FlywheelCodeScenario_Setup struct {
	Physics                                                                                                *sim.Flywheel_Params
	Battery                                                                                                *sim.Battery
	BatteryVolts, OtherCurrent, BallMass, ExitRatio, EnergyLoss, FeedInterval, VelocityWindow, TicksPerRev float64
	Balls                                                                                                  int32
	Loop                                                                                                   *sim.CodeLoop
}

func NewFlywheelCodeScenario_Setup() *FlywheelCodeScenario_Setup {
	return &FlywheelCodeScenario_Setup{}
}

func FlywheelCodeScenario_setup(rp *sim.RobotParams, ctx *sim.SimContext) *FlywheelCodeScenario_Setup {
	t := rp.Req("launcher.motor_stall_torque_nm")
	is := rp.Req("launcher.motor_stall_current_a")
	w := rp.Req("launcher.motor_free_speed_rpm")
	i0 := rp.Req("launcher.motor_free_current_a")
	v := rp.Opt("launcher.motor_nominal_v", 12)
	dia := rp.Req("launcher.flywheel_diameter_m")
	moi := rp.Req("launcher.flywheel_moi_kgm2")
	count := rp.Req("launcher.motor_count")
	gear := rp.Req("launcher.gear_ratio")
	friction := rp.Opt("launcher.friction_torque_nm", 0.0)
	s := NewFlywheelCodeScenario_Setup()
	s.BatteryVolts = rp.Req("battery.open_circuit_v")
	s.Battery = rp.Battery(jrt.Double_NaN)
	s.OtherCurrent = rp.ElectronicsCurrent()
	s.BallMass = rp.Req("ball.pollen.mass_kg")
	s.ExitRatio = rp.Req("launcher.pollen.exit_speed_ratio")
	s.EnergyLoss = rp.Opt("launcher.pollen.energy_loss_factor", 1.6)
	s.FeedInterval = rp.Req("launcher.feed_interval_s")
	s.Balls = int32(max(1, jrt.Math_round(rp.Opt("robot.max_pollen_held", 4))))
	s.VelocityWindow = 0.05 // the hub counts ticks over 50 ms
	s.TicksPerRev = robot.FlywheelConstants_FLYWHEEL_TICKS_PER_REV
	rp.RequireAll()
	s.Physics = sim.NewFlywheel_Params(moi, dia/2, gear, int32(jrt.Math_round(count)), sim.MotorSpec_fromRpm(t, is, w, i0, v), friction, 0, true)
	s.Loop = sim.CodeLoop_from(ctx.Args, rp, ctx.Seed)
	return s
}

type FlywheelCodeScenario_Rig struct {
	Clock   *SimClock
	Motor   *SimFlywheelMotor
	Battery *sim.Battery
	Code    *robot.Flywheel
	S       *FlywheelCodeScenario_Setup
	Loop    *sim.CodeLoop
	T, Next float64
}

func NewFlywheelCodeScenario_Rig(s *FlywheelCodeScenario_Setup, batteryVolts float64, seed int64) *FlywheelCodeScenario_Rig {
	r := &FlywheelCodeScenario_Rig{Clock: NewSimClock(), S: s}
	r.Battery = s.Battery.Fresh(batteryVolts)
	r.Motor = NewSimFlywheelMotor(sim.NewFlywheel(s.Physics), s.TicksPerRev, s.VelocityWindow)
	map_ := robot.NewHardwareMap()
	map_.SimVoltageSensor = func() float64 {
		if r.Battery.LastVolts() > 0 {
			return r.Battery.LastVolts()
		}
		return r.Battery.OpenCircuitVolts()
	}
	r.Code = robot.NewFlywheel(r.Motor, NewSimFollowerMotor(r.Motor))
	r.Code.SetVelocityPIDVSCoefficients(robot.FlywheelConstants_FLYWHEEL_PIDVS_COEFFICIENTS)
	r.Code.InitVoltageSensor(map_)
	r.Loop = sim.NewCodeLoop(s.Loop.MeanSeconds, s.Loop.Jitter, seed)
	r.Clock.Set(0)
	return r
}

func (r *FlywheelCodeScenario_Rig) Tick() bool {
	ran := false
	if r.T >= r.Next {
		r.Next += r.Loop.Next()
		r.Clock.Set(r.T)
		r.Code.Update()
		ran = true
	}
	r.Motor.Step(r.T, FlywheelCodeScenario_H, r.Battery, r.S.OtherCurrent)
	r.T += FlywheelCodeScenario_H
	return ran
}

// wheel ticks, what the code's speeds are in
func (r *FlywheelCodeScenario_Rig) TicksPerSecond() float64 {
	return r.Motor.Physics().Rpm() / 60 * r.S.TicksPerRev
}

func (r *FlywheelCodeScenario_Rig) Fire() float64 {
	return r.Motor.Physics().Fire(r.S.BallMass, r.S.ExitRatio, r.S.EnergyLoss)
}

func (r *FlywheelCodeScenario_Rig) Close() {
	r.Clock.Close()
}

type FlywheelCodeScenario_SpinUp struct {
	Target, SettleS, Overshoot, RippleRms, Saturated, HoldCurrent float64
}

func NewFlywheelCodeScenario_SpinUp() *FlywheelCodeScenario_SpinUp {
	return &FlywheelCodeScenario_SpinUp{SettleS: jrt.Double_NaN}
}

func FlywheelCodeScenario_spinUp(s *FlywheelCodeScenario_Setup, target, volts float64, trace *jrt.List[[]float64], seed int64) *FlywheelCodeScenario_SpinUp {
	r := NewFlywheelCodeScenario_SpinUp()
	r.Target = target
	band := robot.FlywheelConstants_FLYWHEEL_VELOCITY_MARGIN_OF_ERROR
	func() {
		rig := NewFlywheelCodeScenario_Rig(s, volts, seed)
		defer rig.Close()
		rig.Code.SetVelocity(target, true)
		lastOutside, rip, ripN, sat, loops, current, currentN := 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0
		for rig.T < 20 && !(rig.T > 1 && rig.T-lastOutside > 2) {
			loop := rig.Tick()
			vel := rig.TicksPerSecond()
			if math.Abs(vel-target) > band {
				lastOutside = rig.T
				rip, ripN, current, currentN = 0, 0, 0, 0
			}
			r.Overshoot = fmax(r.Overshoot, vel-target)
			if loop {
				loops++
				if math.Abs(rig.Code.GetPower()) >= 0.999 {
					sat++
				}
				if trace != nil {
					trace.Add([]float64{rig.T, target, vel, rig.Code.GetCurrentVelocity(), rig.Code.GetRawVelocity(), rig.Code.GetPower(), rig.Code.P, rig.Code.I, rig.Code.D, rig.Code.V, rig.Code.S, rig.Battery.LastVolts()})
				}
			}
			if rig.T-lastOutside > 0.5 {
				rip += (vel - target) * (vel - target)
				ripN++
				current += rig.Battery.LastCurrent()
				currentN++
			}
		}
		r.SettleS = either(rig.T-lastOutside > 2, lastOutside, jrt.Double_NaN)
		if ripN > 0 {
			r.RippleRms = math.Sqrt(rip / ripN)
		} else {
			r.RippleRms = 0
		}
		r.Saturated = either(loops > 0, sat/loops, 0)
		r.HoldCurrent = either(currentN > 0, current/currentN, 0)
	}()
	return r
}

type FlywheelCodeScenario_Burst struct {
	ExitSpeeds, FeedErrors            *jrt.List[jrt.Double]
	DurationS, DropPerShot, RecoveryS float64
}

func NewFlywheelCodeScenario_Burst() *FlywheelCodeScenario_Burst {
	return &FlywheelCodeScenario_Burst{ExitSpeeds: jrt.NewArrayList[jrt.Double](), FeedErrors: jrt.NewArrayList[jrt.Double](), RecoveryS: jrt.Double_NaN}
}

func FlywheelCodeScenario_burst(s *FlywheelCodeScenario_Setup, target, volts float64, gate bool, trace *jrt.List[[]float64], seed int64) *FlywheelCodeScenario_Burst {
	b := NewFlywheelCodeScenario_Burst()
	shotGate := robot.NewShotGate(robot.FlywheelConstants_SHOT_GATE_ENTER_BAND_BELOW, robot.FlywheelConstants_SHOT_GATE_ENTER_BAND_ABOVE, robot.FlywheelConstants_SHOT_GATE_HOLD_BAND_BELOW, robot.FlywheelConstants_SHOT_GATE_HOLD_BAND_ABOVE, robot.FlywheelConstants_SHOT_GATE_DWELL, robot.FlywheelConstants_SHOT_GATE_MIN_OPEN, robot.FlywheelConstants_SHOT_GATE_PULSE)
	travel := 0.08
	contacts := make([]float64, s.Balls)
	func() {
		rig := NewFlywheelCodeScenario_Rig(s, volts, seed)
		defer rig.Close()
		rig.Code.SetVelocity(target, true)
		band, inside := robot.FlywheelConstants_FLYWHEEL_VELOCITY_MARGIN_OF_ERROR, 0.0
		for rig.T < 20 && rig.T-inside < 1 {
			rig.Tick()
			if math.Abs(rig.TicksPerSecond()-target) > band {
				inside = rig.T
			}
		}
		start, lastEntry, firstDrop, lastShot := rig.T, -1e9, jrt.Double_NaN, jrt.Double_NaN
		entered, fired := int32(0), int32(0)
		open := false
		for rig.T < start+10 && fired < s.Balls {
			if rig.Tick() {
				ready := !gate || shotGate.Update(rig.T, target, rig.Code.GetCurrentVelocity(), open)
				open = ready
				rig.Code.SetFeeding(open)
				if open && entered < s.Balls && rig.T-lastEntry >= s.FeedInterval {
					contacts[entered] = rig.T + travel
					entered++
					lastEntry = rig.T
				}
				if trace != nil {
					trace.Add([]float64{rig.T - start, target, rig.TicksPerSecond(), rig.Code.GetCurrentVelocity(), rig.Code.GetPower(), float64(either[int32](open, 1, 0))})
				}
			}
			if fired < entered && rig.T >= contacts[fired] {
				before := rig.TicksPerSecond()
				b.FeedErrors.Add(jrt.Double_valueOf(before - target))
				b.ExitSpeeds.Add(jrt.Double_valueOf(rig.Fire()))
				if fired == 0 {
					firstDrop = before - rig.TicksPerSecond()
				}
				fired++
				lastShot = rig.T
			}
		}
		b.DurationS = rig.T - start
		b.DropPerShot = firstDrop
		for rig.T < lastShot+3 {
			rig.Tick()
			if b.RecoveryS != b.RecoveryS && math.Abs(rig.TicksPerSecond()-target) <= band {
				b.RecoveryS = rig.T - lastShot
			}
		}
	}()
	return b
}

func FlywheelCodeScenario_rpm(ticksPerSecond float64, s *FlywheelCodeScenario_Setup) float64 {
	return ticksPerSecond * 60 / s.TicksPerRev
}

func FlywheelCodeScenario_std(xs *jrt.List[jrt.Double]) float64 {
	m := 0.0
	for i := range xs.Size() {
		x := xs.Get(i).Unbox()
		m += x
	}
	m /= float64(max(1, xs.Size()))
	v := 0.0
	for i := range xs.Size() {
		x := xs.Get(i).Unbox()
		v += (x - m) * (x - m)
	}
	if xs.Size() > 1 {
		return math.Sqrt(v / float64(xs.Size()-1))
	}
	return 0
}

func FlywheelCodeScenario_run(ctx *sim.SimContext) {
	rp := sim.NewRobotParams(ctx.Db)
	s := FlywheelCodeScenario_setup(rp, ctx)
	table := robot.ShooterConstants_FLYWHEEL_VELOCITIES
	low, high, mid := table.Get(0).Unbox(), table.Get(table.Size()-1).Unbox(), robot.ShooterConstants_FLYWHEEL_DEFAULT_SHOOT_VELOCITY
	tired := fmin(s.BatteryVolts, 12.0)

	ctx.Log.Println_String("== Flywheel (robot's real Flywheel + ShotGate with TeamCode's FlywheelConstants, sim flywheel + battery) ==")
	ctx.Log.Printf_Locale_String_Array(jrt.Locale_ROOT, "  sim flywheel: MOI %s kg*m^2, %d motor(s), gear %s, battery %.2f V / %.3f ohm, hub velocity over %.0f ms; loop %s%n", sim.Csv_fmt(s.Physics.MoiKgm2()), s.Physics.MotorCount(), sim.Csv_fmt(s.Physics.GearRatio()), s.BatteryVolts, s.Battery.Resistance(), 1000*s.VelocityWindow, s.Loop.Describe())

	ctx.Log.Println_String("  spin-up from rest (settle = stays within +/-" + jrt.Str(sim.Csv_fmt(robot.FlywheelConstants_FLYWHEEL_VELOCITY_MARGIN_OF_ERROR)) + " ticks/s):")
	var hold *FlywheelCodeScenario_SpinUp
	for _, v := range []float64{s.BatteryVolts, tired} {
		for _, target := range []float64{low, mid, high} {
			r := FlywheelCodeScenario_spinUp(s, target, v, nil, ctx.Seed)
			if v == s.BatteryVolts && target == high {
				hold = r
			}
			ctx.Log.Printf_Locale_String_Array(jrt.Locale_ROOT, "    %.2f V, %4.0f ticks/s (%4.0f rpm): settle %.2f s, overshoot %.0f ticks/s, ripple %.1f ticks/s RMS, power maxed %.0f%% of loops%n", v, target, FlywheelCodeScenario_rpm(target, s), r.SettleS, r.Overshoot, r.RippleRms, 100*r.Saturated)
		}
	}

	ctx.Log.Println_String("  burst of " + jrt.Str_int(s.Balls) + " at " + jrt.Str(sim.Csv_fmt(high)) + " ticks/s (exit speed spread is what changes the shot):")
	var gateBurst *FlywheelCodeScenario_Burst
	var plainBurst *FlywheelCodeScenario_Burst
	for _, v := range []float64{s.BatteryVolts, tired} {
		for _, gate := range []bool{false, true} {
			b := FlywheelCodeScenario_burst(s, high, v, gate, nil, ctx.Seed)
			if v == s.BatteryVolts {
				if gate {
					gateBurst = b
				} else {
					plainBurst = b
				}
			}
			var v2 any
			if gate {
				v2 = "ShotGate (robot settings):"
			} else {
				v2 = "feed every " + jrt.Str(sim.Csv_fmt(s.FeedInterval)) + " s:"
			}
			ctx.Log.Printf_Locale_String_Array(jrt.Locale_ROOT, "    %.2f V, %-28s %.2f s, exit speed %.2f m/s +/- %.3f, speed at feed %+.0f +/- %.0f ticks/s, drop %.0f ticks/s per shot, recovered in %.2f s%n", v, v2, b.DurationS, FlywheelCodeScenario_mean(b.ExitSpeeds), FlywheelCodeScenario_std(b.ExitSpeeds), FlywheelCodeScenario_mean(b.FeedErrors), FlywheelCodeScenario_std(b.FeedErrors), b.DropPerShot, b.RecoveryS)
		}
	}

	dir := ctx.OutDir
	jrt.Files_createDirectories(dir)
	spinTrace, burstTrace := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	FlywheelCodeScenario_spinUp(s, high, s.BatteryVolts, spinTrace, ctx.Seed)
	FlywheelCodeScenario_burst(s, high, s.BatteryVolts, robot.FlywheelConstants_SHOT_GATE_ENABLED, burstTrace, ctx.Seed)
	FlywheelCodeScenario_write(dir.Resolve_String("flywheel_spinup_trace.csv"), "t_s,target,true_velocity,filtered_velocity,hub_velocity,power,p,i,d,v,s,bus_volts", spinTrace)
	FlywheelCodeScenario_write(dir.Resolve_String("flywheel_burst_trace.csv"), "t_s,target,true_velocity,filtered_velocity,power,feeding", burstTrace)
	ctx.Log.Println_String("  traces: " + jrt.Str_Object(dir.Resolve_String("flywheel_spinup_trace.csv").ToAbsolutePath()) + ", flywheel_burst_trace.csv")

	save := ctx.Saver(rp, "sim flywheel")
	used := either(robot.FlywheelConstants_SHOT_GATE_ENABLED, gateBurst, plainBurst)
	save.Param("launcher.spinup_time_s", hold.SettleS)
	save.Param("launcher.hold_current_a", hold.HoldCurrent)
	save.Param("launcher.pollen.rpm_drop_per_shot_rpm", FlywheelCodeScenario_rpm(used.DropPerShot, s))
	save.Param("launcher.pollen.recovery_time_s", used.RecoveryS)
	save.Report()
	if !rp.PlaceholderInputs().IsEmpty() {
		ctx.Log.Println_String("  uses PLACEHOLDER inputs: " + jrt.String_join_CharSequence_Iterable(", ", rp.PlaceholderInputs()))
	}
	if !rp.Assumptions().IsEmpty() {
		ctx.Log.Println_String("  assumptions: " + jrt.String_join_CharSequence_Iterable("; ", rp.Assumptions()))
	}
}

func FlywheelCodeScenario_mean(xs *jrt.List[jrt.Double]) float64 {
	m := 0.0
	for i := range xs.Size() {
		x := xs.Get(i).Unbox()
		m += x
	}
	if xs.IsEmpty() {
		return jrt.Double_NaN
	}
	return m / float64(xs.Size())
}

func FlywheelCodeScenario_write(file *jrt.Path, header string, rows *jrt.List[[]float64]) {
	b := jrt.NewStringBuilder_String(header).Append_char('\n')
	for r := range rows.All() {
		for k := range r {
			b.Append_String(either(k == 0, "", ",")).Append_String(sim.Csv_fmt(r[k]))
		}
		b.Append_char('\n')
	}
	jrt.Files_write(file, jrt.String_getBytes(b.ToString(), jrt.StandardCharsets_UTF_8))
}
