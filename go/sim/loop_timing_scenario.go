package sim

import (
	"math"

	"biobuzz/jrt"
)

var (
	LoopTimingScenario_LOOP_MS     = []float64{2, 3, 5, 8, 12, 16, 20, 25, 30, 40, 50, 60}
	LoopTimingScenario_JITTER_FRAC = []float64{0, 0.25, 0.5}
)

const (
	LoopTimingScenario_TURN_RAD float64 = jrt.Math_PI / 2
	LoopTimingScenario_DRIVE_M  float64 = 1.0
	LoopTimingScenario_TURN_S   float64 = 2.5
	LoopTimingScenario_DRIVE_S  float64 = 3.0
)

type LoopTimingScenario_Point struct {
	TurnSettle, TurnSettleStd, TurnOver, DriveSettle, DriveSettleStd, DriveEnd, RpmStd, RpmMean, BurstS, OdoEuler, OdoExp, Lag, Unsettled float64
}

func NewLoopTimingScenario_Point() *LoopTimingScenario_Point {
	return &LoopTimingScenario_Point{RpmStd: jrt.Double_NaN, RpmMean: jrt.Double_NaN, BurstS: jrt.Double_NaN, OdoEuler: jrt.Double_NaN, OdoExp: jrt.Double_NaN}
}

func LoopTimingScenario_robotLoop(rp *RobotParams, notes *jrt.List[string]) *LoopTimingModel {
	probe := NewRobotParams(rp.Db())
	core := []string{"control.logic_time_ms", "control.motor_read_ms", "control.motor_reads_per_loop", "control.motor_write_ms",
		"control.motor_writes_per_loop", "control.sensor_read_ms", "control.sensor_reads_per_loop",
	}
	for _, k := range core {
		probe.Req(k)
	}
	if probe.Missing().IsEmpty() {
		p := NewLoopTimingModel_Params(rp.Req("control.logic_time_ms"), rp.Req("control.motor_read_ms"), rp.Req("control.motor_reads_per_loop"), rp.Req("control.motor_write_ms"), rp.Req("control.motor_writes_per_loop"), rp.Opt("control.servo_write_ms", 0), rp.Opt("control.servo_writes_per_loop", 0), rp.Req("control.sensor_read_ms"), rp.Req("control.sensor_reads_per_loop"), rp.Opt("control.other_read_ms", 0), rp.Opt("control.other_reads_per_loop", 0), rp.Opt("control.io_latency_cv", 0.3), rp.Dist("control.loop_jitter_ms"), rp.Opt("control.loop_spike_prob", 0), rp.Dist("control.loop_spike_ms"))
		return LoopTimingModel_of(p)
	}
	var result *LoopTimingModel
	exit := 0
	if e := jrt.Try(func() {
		measured := rp.Db().Dist("control.loop_time_ms")
		if measured != nil && measured.HasData() {
			notes.Add("The loop's parts (control.logic_time_ms, reads, writes) are not all set, so loop times come from the measured control.loop_time_ms distribution, with reads taking 30% and writes 30% of each loop (assumed). Run profile import-monitor on sessions with events.csv to fill the parts.")
			result = LoopTimingModel_fromDistribution(rp.Dist("control.loop_time_ms"), 0.3, 0.3)
			exit = 1
		}
	}); e != nil {
		if !e.Is(jrt.SQLException_class) {
			panic(e)
		}
		panic(jrt.NewIllegalStateException_Throwable(e))
	}
	if exit == 1 {
		return result
	}
	for _, k := range core {
		rp.Req(k)
	}
	return nil
}

func LoopTimingScenario_run(ctx *SimContext) {
	rp := NewRobotParams(ctx.Db)
	notes := jrt.NewArrayList[string]()
	loop := LoopTimingScenario_robotLoop(rp, notes)
	dp := rp.Drive()
	rp.Battery(jrt.Double_NaN)
	other := rp.ElectronicsCurrent()
	turnTol := jrt.Math_toRadians(rp.Opt("control.turn_tolerance_deg", 1.0))
	driveTol := rp.Opt("control.drive_tolerance_m", 0.02)
	imuHz := rp.Opt("control.imu_rate_hz", 100)
	onDevice := rp.Flag("localization.integrates_on_device", true)
	devHz := rp.Opt("localization.device_rate_hz", 1000)
	poseExp := rp.Flag("localization.pose_exponential", true)
	hkp := rp.Opt("control.heading_kp", jrt.Double_NaN)
	hkd := rp.Opt("control.heading_kd", jrt.Double_NaN)
	dkp := rp.Opt("control.drive_kp", jrt.Double_NaN)
	dkd := rp.Opt("control.drive_kd", jrt.Double_NaN)
	rp.RequireAll()
	rested := rp.Battery(jrt.Double_NaN)
	bat := func() *Battery { return rested.Fresh(rested.VocFull) }

	lprobe := NewRobotParams(ctx.Db)
	lprobeP := lprobe.Launcher()
	var lp *Launcher_Params
	if lprobe.Missing().IsEmpty() && lprobeP != nil {
		lp = rp.Launcher()
	}
	onHub := lp != nil && rp.Flag("launcher.velocity_on_hub", false)
	hubHz := rp.Opt("launcher.hub_velocity_hz", 50)
	var feedBall string
	if lp == nil {
		feedBall = "pollen"
	} else {
		feedBall = jrt.Set_iterator(jrt.Map_keySet(lp.Balls())).Next()
	}
	var balls int32
	if lp != nil {
		balls = max(1, int32(jrt.Math_round(rp.Opt("robot.max_"+jrt.Str(feedBall)+"_held", 3))))
	}
	if lp == nil {
		notes.Add("Launcher inputs are incomplete: the flywheel part is skipped.")
	}

	save := ctx.Saver(rp, "sim loop")
	rng := NewRng(ctx.Seed * 104729)
	runs := max(4, ctx.Trials/100)

	periods := loop.SamplePeriods(NewRng(ctx.Seed+11), 20000)
	meanMs := Stats_mean(periods)
	p95 := Stats_percentile(periods, 95)
	cv := Stats_std(periods) / meanMs
	timerLate := LoopTimingScenario_timerOvershootMs(periods)
	missVs := LoopTimingScenario_missedEventCurve(periods)
	minPulse := LoopTimingScenario_minReliablePulseMs(periods, 0.01)
	readFrac, writeFrac := loop.ReadFraction(), loop.WriteFraction()
	ctx.Log.Printf_String_Array("Loop timing sim  (loop %.2f ms average, %.2f ms p95, randomness %.0f%% of the average)%n", meanMs, p95, 100*cv)

	var hg *LoopControlSim_Gains
	if hkp != hkp {
		hg = LoopControlSim_tune(dp, bat, other, true, LoopTimingScenario_TURN_RAD, turnTol, imuHz, rng)
	} else {
		hg = NewLoopControlSim_Gains(hkp, either(hkd != hkd, 0, hkd), false)
	}
	var dg *LoopControlSim_Gains
	if dkp != dkp {
		dg = LoopControlSim_tune(dp, bat, other, false, LoopTimingScenario_DRIVE_M, driveTol, either(onDevice, devHz, jrt.Double_NaN), rng)
	} else {
		dg = NewLoopControlSim_Gains(dkp, either(dkd != dkd, 0, dkd), false)
	}
	if hg.Tuned {
		notes.Add("control.heading_kp/kd not set: using gains tuned by the sim on a 2 ms loop (kp " + jrt.Str_double(Reports_round(hg.Kp)) + ", kd " + jrt.Str_double(Reports_round(hg.Kd)) + "). Set your real gains to see your robot's numbers.")
	}
	if dg.Tuned {
		notes.Add("control.drive_kp/kd not set: using tuned gains (kp " + jrt.Str_double(Reports_round(dg.Kp)) + ", kd " + jrt.Str_double(Reports_round(dg.Kd)) + ").")
	}

	robot_ := LoopTimingScenario_point(loop, runs*2, dp, bat, other, hg, dg, imuHz, onDevice, devHz, turnTol, driveTol, lp, balls, onHub, hubHz, ctx.Seed*7+1)
	ideal := LoopTimingScenario_point(LoopTimingModel_synthetic(0.5, 0, readFrac, writeFrac), runs, dp, bat, other, hg, dg, imuHz, onDevice, devHz, turnTol, driveTol, lp, balls, onHub, hubHz, ctx.Seed*7+2)
	ctx.Log.Printf_String_Array("  90 deg turn settles in %.2f s (%.2f s on an ideal loop), 1 m move in %.2f s (%.2f s); pose is %.1f ms old when used%n", robot_.TurnSettle, ideal.TurnSettle, robot_.DriveSettle, ideal.DriveSettle, robot_.Lag)

	sweep := make([]*LoopTimingScenario_Point, len(LoopTimingScenario_LOOP_MS))
	cvUse := either(jrt.Double_isFinite(cv), cv, 0.2)
	jrt.IntStream_range(0, int32(len(LoopTimingScenario_LOOP_MS))).Parallel().ForEach(func(i int32) {
		sweep[i] = LoopTimingScenario_point(LoopTimingModel_synthetic(LoopTimingScenario_LOOP_MS[i], cvUse*LoopTimingScenario_LOOP_MS[i], readFrac, writeFrac), runs, dp, bat, other, hg, dg, imuHz, onDevice, devHz, turnTol, driveTol, lp, balls, onHub, hubHz, ctx.Seed*1000+int64(i))
	})
	surf := array2[float64](int32(len(LoopTimingScenario_JITTER_FRAC)), int32(len(LoopTimingScenario_LOOP_MS)))
	jrt.IntStream_range(0, int32(len(LoopTimingScenario_JITTER_FRAC))*int32(len(LoopTimingScenario_LOOP_MS))).Parallel().ForEach(func(k int32) {
		j, i := k/int32(len(LoopTimingScenario_LOOP_MS)), k%int32(len(LoopTimingScenario_LOOP_MS))
		m := LoopTimingModel_synthetic(LoopTimingScenario_LOOP_MS[i], LoopTimingScenario_JITTER_FRAC[j]*LoopTimingScenario_LOOP_MS[i], readFrac, writeFrac)
		r := NewRng(ctx.Seed*31 + int64(k))
		s := 0.0
		for range runs {
			res := LoopControlSim_step(dp, bat, other, m, hg.Kp, hg.Kd, imuHz, true, LoopTimingScenario_TURN_RAD, turnTol, LoopTimingScenario_TURN_S, r)
			s += either(jrt.Double_isFinite(res.SettleS), res.SettleS, LoopTimingScenario_TURN_S)
		}
		surf[j][i] = s / float64(runs)
	})

	turnVs := jrt.NewArrayList[[]float64]()
	overVs := jrt.NewArrayList[[]float64]()
	driveVs := jrt.NewArrayList[[]float64]()
	endVs := jrt.NewArrayList[[]float64]()
	rpmVs := jrt.NewArrayList[[]float64]()
	burstVs, odoVs, odoEuler, odoExp, lagVs := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	for i := range LoopTimingScenario_LOOP_MS {
		q := sweep[i]
		turnVs.Add([]float64{LoopTimingScenario_LOOP_MS[i], q.TurnSettle, q.TurnSettleStd, float64(runs)})
		overVs.Add([]float64{LoopTimingScenario_LOOP_MS[i], q.TurnOver})
		driveVs.Add([]float64{LoopTimingScenario_LOOP_MS[i], q.DriveSettle, q.DriveSettleStd, float64(runs)})
		endVs.Add([]float64{LoopTimingScenario_LOOP_MS[i], q.DriveEnd})
		if jrt.Double_isFinite(q.RpmStd) {
			rpmVs.Add([]float64{LoopTimingScenario_LOOP_MS[i], q.RpmStd})
		}
		if jrt.Double_isFinite(q.BurstS) {
			burstVs.Add([]float64{LoopTimingScenario_LOOP_MS[i], q.BurstS})
		}
		odoEuler.Add([]float64{LoopTimingScenario_LOOP_MS[i], q.OdoEuler})
		odoExp.Add([]float64{LoopTimingScenario_LOOP_MS[i], q.OdoExp})
		if !onDevice {
			var v float64
			if poseExp {
				v = q.OdoExp
			} else {
				v = q.OdoEuler
			}
			odoVs.Add([]float64{LoopTimingScenario_LOOP_MS[i], v})
		}
		lagVs.Add([]float64{LoopTimingScenario_LOOP_MS[i], q.Lag})
	}
	surface := jrt.NewArrayList[[]float64]()
	for j := range LoopTimingScenario_JITTER_FRAC {
		for i := range LoopTimingScenario_LOOP_MS {
			surface.Add([]float64{LoopTimingScenario_LOOP_MS[i], LoopTimingScenario_JITTER_FRAC[j] * LoopTimingScenario_LOOP_MS[i], surf[j][i]})
		}
	}

	vsSensors, vsWrites := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	parts := loop.Params()
	if parts != nil {
		for n := int32(0); n <= 6; n++ {
			vsSensors.Add([]float64{float64(n), parts.WithSensorReads(float64(n)).MeanMs()})
		}
		for n := int32(0); n <= 12; n++ {
			vsWrites.Add([]float64{float64(n), parts.WithMotorWrites(float64(n)).MeanMs()})
		}
	}

	loopRpmMean, loopRpmStd := jrt.Double_NaN, jrt.Double_NaN
	if jrt.Double_isFinite(robot_.RpmStd) && jrt.Double_isFinite(ideal.RpmStd) {
		loopRpmMean = robot_.RpmMean - ideal.RpmMean
		loopRpmStd = math.Sqrt(fmax(0, robot_.RpmStd*robot_.RpmStd-ideal.RpmStd*ideal.RpmStd))
		ctx.Log.Printf_String_Array("  flywheel at the feed: %.0f rpm std (%.0f rpm on an ideal loop) -> loop timing adds %.0f rpm std, %.0f rpm bias%n", robot_.RpmStd, ideal.RpmStd, loopRpmStd, loopRpmMean)
	}

	save.Param("control.loop_time_model_ms", meanMs)
	save.Param("control.loop_time_model_p95_ms", p95)
	save.Param("control.turn_settle_time_s", robot_.TurnSettle)
	save.Param("control.turn_overshoot_deg", robot_.TurnOver)
	save.Param("control.drive_settle_time_s", robot_.DriveSettle)
	save.Param("control.drive_end_error_m", robot_.DriveEnd)
	save.Param("control.pose_lag_ms", robot_.Lag)
	save.Param("control.timer_overshoot_ms", timerLate)
	save.Param("control.min_reliable_pulse_ms", minPulse)
	save.Curve("control.missed_event_prob_vs_pulse_ms", missVs)
	save.Param("control.flywheel_rpm_error_std_rpm", robot_.RpmStd)
	save.Dist("control.flywheel_rpm_error_from_loop", "normal", loopRpmMean, loopRpmStd)
	save.Curve("control.loop_time_vs_sensor_reads", vsSensors)
	save.Curve("control.loop_time_vs_motor_writes", vsWrites)
	save.Curve("control.turn_settle_time_vs_loop_ms", turnVs)
	save.Curve("control.turn_overshoot_vs_loop_ms", overVs)
	save.Curve("control.drive_settle_time_vs_loop_ms", driveVs)
	save.Curve("control.drive_end_error_vs_loop_ms", endVs)
	save.Curve("control.flywheel_rpm_error_vs_loop_ms", rpmVs)
	save.Curve("control.flywheel_burst_time_vs_loop_ms", burstVs)
	save.Curve("control.odometry_error_per_m_vs_loop_ms", odoVs)
	save.Curve("control.pose_lag_vs_loop_ms", lagVs)
	save.Surface("control.turn_settle_time_vs_loop_jitter", surface)

	r := NewHtmlReport("Loop timing sim")
	Reports_provenance(r, rp, ctx)
	for n := range notes.All() {
		r.Note("warn", n)
	}
	r.Paragraph("Every loop reads sensors, runs your code, then writes to the motors. The controllers below run once per loop with real read and write timing against the drive and flywheel physics, so slow or uneven loops show up as slower, less accurate moves. Each point averages " + jrt.Str_int(runs) + " runs.")
	r.Heading("This robot's loop")
	if parts != nil {
		rows := jrt.NewArrayList[*jrt.List[string]]()
		b := parts.Breakdown()
		for i := range b {
			var v any
			if jrt.Double_isNaN(b[i][0]) {
				v = ""
			} else {
				v = Reports_round(b[i][0])
			}
			rows.Add(Reports_row(jrt.Obj(LoopTimingModel_Params_BREAKDOWN_NAMES[i]), v, b[i][1], b[i][2], 100*b[i][2]/parts.MeanMs()))
		}
		rows.Add(Reports_row("random jitter + spikes", "", "", parts.MeanMs()-jrt.Stream_mapToDouble(jrt.Arrays_stream_TArray(b), func(x []float64) float64 { return x[2] }).Sum(), ""))
		r.Table(jrt.Arrays_asList("part", "per loop", "ms each", "ms per loop", "% of loop"), rows)
	}
	r.Table(jrt.Arrays_asList("quantity", "this robot", "ideal loop (0.5 ms)", "unit"), jrt.Arrays_asList(Reports_row("average loop time", meanMs, 0.5, "ms"), Reports_row("95th percentile loop time", p95, "", "ms"), Reports_row("90 deg turn settle time", robot_.TurnSettle, ideal.TurnSettle, "s"), Reports_row("90 deg turn overshoot", robot_.TurnOver, ideal.TurnOver, "deg"), Reports_row("1 m move settle time", robot_.DriveSettle, ideal.DriveSettle, "s"), Reports_row("1 m move error, last 0.5 s of 3 s (RMS)", robot_.DriveEnd, ideal.DriveEnd, "m"), Reports_row("time-based action ends late by (average)", timerLate, "", "ms"), Reports_row("shortest sensor pulse caught 99% of the time", minPulse, "", "ms"), Reports_row("pose age when used", robot_.Lag, ideal.Lag, "ms"), Reports_row("flywheel rpm std at the feed", robot_.RpmStd, ideal.RpmStd, "rpm"), Reports_row("time to fire "+jrt.Str_int(balls)+" balls", robot_.BurstS, ideal.BurstS, "s"), Reports_row("runs that never settled", 100*robot_.Unsettled, 100*ideal.Unsettled, "%")))
	hist := NewSvgChart("Loop time distribution (model)", "loop time (ms)", "share of loops").ZeroBased()
	hist.Add(Reports_series_String_List("loops", LoopTimingScenario_histogram(periods, 40)))
	r.Chart(hist)
	if !vsSensors.IsEmpty() {
		r.Chart(NewSvgChart("What-if: I2C sensor reads per loop", "reads per loop", "average loop (ms)").ZeroBased().Add(Reports_series_String_List("loop", vsSensors)))
		r.Chart(NewSvgChart("What-if: motor writes per loop", "writes per loop", "average loop (ms)").ZeroBased().Add(Reports_series_String_List("loop", vsWrites)))
	}
	r.Heading("Accuracy vs loop time")
	r.Chart(NewSvgChart("90 deg turn settle time", "average loop (ms)", "s").ZeroBased().Add(Reports_series_String_List_boolean("settle", turnVs, true)))
	r.Chart(NewSvgChart("90 deg turn overshoot", "average loop (ms)", "deg").ZeroBased().Add(Reports_series_String_List("overshoot", overVs)))
	r.Chart(NewSvgChart("1 m move settle time", "average loop (ms)", "s").ZeroBased().Add(Reports_series_String_List_boolean("settle", driveVs, true)))
	r.Chart(NewSvgChart("1 m move error, last 0.5 s of 3 s (RMS)", "average loop (ms)", "m").ZeroBased().Add(Reports_series_String_List("error", endVs)))
	if !rpmVs.IsEmpty() {
		r.Chart(NewSvgChart("Flywheel speed scatter at the feed", "average loop (ms)", "rpm (std)").ZeroBased().Add(Reports_series_String_List(either(onHub, "hub velocity loop", "loop velocity control"), rpmVs)))
	}
	if !burstVs.IsEmpty() {
		r.Chart(NewSvgChart("Time to fire "+jrt.Str_int(balls)+" balls (first to last)", "average loop (ms)", "s").ZeroBased().Add(Reports_series_String_List("burst", burstVs)))
	}
	r.Chart(NewSvgChart("Chance of missing a short sensor pulse (this robot's loop)", "pulse length (ms)", "probability").YRange(0, 1).Add(Reports_series_String_List("missed", missVs)))
	r.Chart(NewSvgChart("Pose age when the motors use it", "average loop (ms)", "ms").ZeroBased().Add(Reports_series_String_List("age", lagVs)))
	r.Chart(NewSvgChart("Odometry error if your loop integrates", "average loop (ms)", "m per m driven").ZeroBased().Add(Reports_series_String_List("straight steps", odoEuler)).Add(Reports_series_String_List("arc (pose exponential)", odoExp)))
	js := NewSvgChart("Turn settle time by loop randomness", "average loop (ms)", "s").ZeroBased()
	for j := range LoopTimingScenario_JITTER_FRAC {
		line := jrt.NewArrayList[[]float64]()
		for i := range LoopTimingScenario_LOOP_MS {
			line.Add([]float64{LoopTimingScenario_LOOP_MS[i], surf[j][i]})
		}
		js.Add(Reports_series_String_List("std = "+jrt.Str_long(jrt.Math_round(100*LoopTimingScenario_JITTER_FRAC[j]))+"% of the loop", line))
	}
	r.Chart(js)
	var v string
	if onDevice {
		v = "integrated on the device at " + jrt.Str_double(Reports_round(devHz)) + " Hz"
	} else {
		v = "integrated in your loop" + either(poseExp, " with arc steps", " with straight steps")
	}
	r.Bullets(jrt.Arrays_asList("Gains used: turn kp "+jrt.Str_double(Reports_round(hg.Kp))+" / kd "+jrt.Str_double(Reports_round(hg.Kd))+either(hg.Tuned, " (tuned by the sim)", "")+"; drive kp "+jrt.Str_double(Reports_round(dg.Kp))+" / kd "+jrt.Str_double(Reports_round(dg.Kd))+either(dg.Tuned, " (tuned by the sim)", ""), "IMU updates at "+jrt.Str_double(Reports_round(imuHz))+" Hz; odometry "+v, "Moving at 1.5 m/s, a "+jrt.Str_double(Reports_round(robot_.Lag))+" ms old pose puts the robot "+jrt.Str_double(Reports_round(1.5*robot_.Lag))+" mm further along than it thinks."))
	r.Write(ctx.OutDir.Resolve_String("loop/report.html"))
	ctx.Log.Println_String("  report: " + jrt.Str_Object(ctx.OutDir.Resolve_String("loop/report.html")))
	save.Report()
}

func LoopTimingScenario_predict(db *ProfileDb, a *Args, out *jrt.PrintStream) int32 {
	rp := NewRobotParams(db)
	notes := jrt.NewArrayList[string]()
	loop := LoopTimingScenario_robotLoop(rp, notes)
	dp := rp.Drive()
	rp.Battery(jrt.Double_NaN)
	other := rp.ElectronicsCurrent()
	turnTol := jrt.Math_toRadians(rp.Opt("control.turn_tolerance_deg", 1.0))
	driveTol := rp.Opt("control.drive_tolerance_m", 0.02)
	imuHz := rp.Opt("control.imu_rate_hz", 100)
	onDevice := rp.Flag("localization.integrates_on_device", true)
	devHz := rp.Opt("localization.device_rate_hz", 1000)
	hkp := rp.Opt("control.heading_kp", jrt.Double_NaN)
	hkd := rp.Opt("control.heading_kd", jrt.Double_NaN)
	dkp := rp.Opt("control.drive_kp", jrt.Double_NaN)
	dkd := rp.Opt("control.drive_kd", jrt.Double_NaN)
	rp.RequireAll()
	rested := rp.Battery(jrt.Double_NaN)
	bat := func() *Battery { return rested.Fresh(rested.VocFull) }
	rng := NewRng(jrt.D2L(a.Num("seed", 1)))
	var hg *LoopControlSim_Gains
	if hkp != hkp {
		hg = LoopControlSim_tune(dp, bat, other, true, LoopTimingScenario_TURN_RAD, turnTol, imuHz, rng)
	} else {
		hg = NewLoopControlSim_Gains(hkp, either(hkd != hkd, 0, hkd), false)
	}
	var dg *LoopControlSim_Gains
	if dkp != dkp {
		dg = LoopControlSim_tune(dp, bat, other, false, LoopTimingScenario_DRIVE_M, driveTol, either(onDevice, devHz, jrt.Double_NaN), rng)
	} else {
		dg = NewLoopControlSim_Gains(dkp, either(dkd != dkd, 0, dkd), false)
	}

	var what *LoopTimingModel
	p := loop.Params()
	keys := []string{"logic", "motor-reads", "motor-writes", "servo-writes", "sensor-reads", "other-reads"}
	changed := false
	for _, k := range keys {
		changed = a.Has(k) || changed
	}
	if a.Has("loop-ms") {
		ms := a.Num("loop-ms", 10)
		what = LoopTimingModel_synthetic(ms, a.Num("jitter-ms", 0.15*ms), loop.ReadFraction(), loop.WriteFraction())
	} else if changed && p != nil {
		what = LoopTimingModel_of(NewLoopTimingModel_Params(a.Num("logic", p.LogicMs), p.MotorReadMs, a.Num("motor-reads", p.MotorReads), p.MotorWriteMs, a.Num("motor-writes", p.MotorWrites), p.ServoWriteMs, a.Num("servo-writes", p.ServoWrites), p.SensorReadMs, a.Num("sensor-reads", p.SensorReads), p.OtherReadMs, a.Num("other-reads", p.OtherReads), p.IoCv, p.JitterMs, p.SpikeProb, p.SpikeMs))
	} else if changed {
		out.Println_String("The loop's parts are not in the profile, so --logic/--*-reads/--*-writes cannot be changed; use --loop-ms.")
	}
	runs := max(4, a.Integer("trials", 1000)/100)
	for n := range notes.All() {
		out.Println_String("Note: " + jrt.Str(n))
	}
	now := LoopTimingScenario_point(loop, runs, dp, bat, other, hg, dg, imuHz, onDevice, devHz, turnTol, driveTol, nil, 0, false, 0, 11)
	per := loop.SamplePeriods(NewRng(3), 10000)
	out.Printf_Locale_String_Array(jrt.Locale_ROOT, "This robot's loop: %.2f ms average, %.2f ms p95%n", Stats_mean(per), Stats_percentile(per, 95))
	out.Printf_Locale_String_Array(jrt.Locale_ROOT, "  90 deg turn settles in %.2f s (overshoot %.1f deg), 1 m move in %.2f s, pose %.1f ms old when used%n", now.TurnSettle, now.TurnOver, now.DriveSettle, now.Lag)
	if what != nil {
		w := LoopTimingScenario_point(what, runs, dp, bat, other, hg, dg, imuHz, onDevice, devHz, turnTol, driveTol, nil, 0, false, 0, 12)
		wp := what.SamplePeriods(NewRng(4), 10000)
		out.Printf_Locale_String_Array(jrt.Locale_ROOT, "What-if loop: %.2f ms average, %.2f ms p95%n", Stats_mean(wp), Stats_percentile(wp, 95))
		out.Printf_Locale_String_Array(jrt.Locale_ROOT, "  90 deg turn settles in %.2f s (overshoot %.1f deg), 1 m move in %.2f s, pose %.1f ms old when used%n", w.TurnSettle, w.TurnOver, w.DriveSettle, w.Lag)
	}
	if hg.Tuned || dg.Tuned {
		out.Println_String("  (gains tuned by the sim: set control.heading_kp/kd and control.drive_kp/kd for your robot's numbers)")
	}
	if !rp.PlaceholderInputs().IsEmpty() {
		out.Println_String("  uses PLACEHOLDER inputs: " + jrt.String_join_CharSequence_Iterable(", ", rp.PlaceholderInputs()))
	}
	return 0
}

func LoopTimingScenario_point(m *LoopTimingModel, runs int32, dp *MecanumDrive_Params, bat func() *Battery, other float64, hg, dg *LoopControlSim_Gains, imuHz float64, onDevice bool, devHz, turnTol, driveTol float64, lp *Launcher_Params, balls int32, onHub bool, hubHz float64, seed int64) *LoopTimingScenario_Point {
	rng := NewRng(seed)
	ts := make([]float64, runs)
	to := make([]float64, runs)
	ds := make([]float64, runs)
	de := make([]float64, runs)
	var unsettled int32
	rpm := jrt.NewArrayList[jrt.Double]()
	burst := 0.0
	var bursts int32
	odoE, odoX := 0.0, 0.0
	for n := range runs {
		t := LoopControlSim_step(dp, bat, other, m, hg.Kp, hg.Kd, imuHz, true, LoopTimingScenario_TURN_RAD, turnTol, LoopTimingScenario_TURN_S, rng)
		d := LoopControlSim_step(dp, bat, other, m, dg.Kp, dg.Kd, either(onDevice, devHz, jrt.Double_NaN), false, LoopTimingScenario_DRIVE_M, driveTol, LoopTimingScenario_DRIVE_S, rng)
		if !jrt.Double_isFinite(t.SettleS) {
			unsettled++
		}
		if !jrt.Double_isFinite(d.SettleS) {
			unsettled++
		}
		ts[n] = either(jrt.Double_isFinite(t.SettleS), t.SettleS, LoopTimingScenario_TURN_S)
		to[n] = jrt.Math_toDegrees(t.Overshoot)
		ds[n] = either(jrt.Double_isFinite(d.SettleS), d.SettleS, LoopTimingScenario_DRIVE_S)
		de[n] = d.EndError
		if lp != nil {
			fit := jrt.List_iterator(jrt.Map_values(lp.Balls())).Next()
			fr := LoopControlSim_flywheelFeedErrors(lp.Flywheel(), lp.MaxRpm(), lp.ReadyToleranceRpm(), lp.FeedIntervalS(), balls, fit.Ball().MassKg(), fit.ExitSpeedRatio(), fit.EnergyLossFactor(), bat, other, m, onHub, hubHz, rng)
			for _, e := range fr.Errors {
				rpm.Add(jrt.Double_valueOf(e))
			}
			if jrt.Double_isFinite(fr.BurstS) {
				burst += fr.BurstS
				bursts++
			}
		}
		odoE += LoopControlSim_odometryErrorPerM(m, false, 8, rng)
		odoX += LoopControlSim_odometryErrorPerM(m, true, 8, rng)
	}
	p := NewLoopTimingScenario_Point()
	p.TurnSettle = Stats_mean(ts)
	if runs > 1 {
		p.TurnSettleStd = Stats_std(ts)
	} else {
		p.TurnSettleStd = 0
	}
	p.TurnOver = Stats_mean(to)
	p.DriveSettle = Stats_mean(ds)
	if runs > 1 {
		p.DriveSettleStd = Stats_std(ds)
	} else {
		p.DriveSettleStd = 0
	}
	p.DriveEnd = Stats_rms(de)
	p.Unsettled = float64(unsettled) / (2.0 * float64(runs))
	if rpm.Size() > 1 {
		a := jrt.Stream_mapToDouble(jrt.List_stream(rpm), func(x jrt.Double) float64 { return x.Unbox() }).ToArray()
		p.RpmStd = Stats_std(a)
		p.RpmMean = Stats_mean(a)
	}
	if bursts > 0 {
		p.BurstS = burst / float64(bursts)
	}
	p.OdoEuler = odoE / float64(runs)
	p.OdoExp = odoX / float64(runs)
	p.Lag = LoopControlSim_poseLagMs(m, onDevice, devHz, rng, 4000)
	return p
}

func LoopTimingScenario_timerOvershootMs(periods []float64) float64 {
	s1, s2 := 0.0, 0.0
	for _, t := range periods {
		s1 += t
		s2 += t * t
	}
	return either(s1 > 0, s2/(2*s1), jrt.Double_NaN)
}

func LoopTimingScenario_missedEventProb(periods []float64, w float64) float64 {
	num, den := 0.0, 0.0
	for _, t := range periods {
		num += fmax(0, t-w)
		den += t
	}
	return either(den > 0, num/den, jrt.Double_NaN)
}

func LoopTimingScenario_missedEventCurve(periods []float64) *jrt.List[[]float64] {
	hi := Stats_percentile(periods, 100)
	out := jrt.NewArrayList[[]float64]()
	steps := int32(30)
	for i := int32(0); i <= steps; i++ {
		w := hi * float64(i) / float64(steps)
		out.Add([]float64{w, LoopTimingScenario_missedEventProb(periods, w)})
	}
	return out
}

func LoopTimingScenario_minReliablePulseMs(periods []float64, p float64) float64 {
	lo := 0.0
	hi := Stats_percentile(periods, 100)
	if LoopTimingScenario_missedEventProb(periods, lo) <= p {
		return 0
	}
	for range 50 {
		mid := 0.5 * (lo + hi)
		if LoopTimingScenario_missedEventProb(periods, mid) > p {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
}

func LoopTimingScenario_histogram(v []float64, bins int32) *jrt.List[[]float64] {
	lo := Stats_percentile(v, 0)
	hi := Stats_percentile(v, 99.5)
	if !(hi > lo) {
		hi = lo + 1
	}
	w := (hi - lo) / float64(bins)
	c := make([]float64, bins)
	for _, x := range v {
		i := jrt.D2I(math.Floor((x - lo) / w))
		if i >= 0 && i < bins {
			c[i]++
		}
	}
	out := jrt.NewArrayList[[]float64]()
	for i := range bins {
		out.Add([]float64{lo + (float64(i)+0.5)*w, c[i] / float64(len(v))})
	}
	return out
}
