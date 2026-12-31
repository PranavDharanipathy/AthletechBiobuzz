package sim

import (
	"math"

	"biobuzz/jrt"
)

const LauncherScenario_DT float64 = 0.001

var LauncherScenario_VOLTS = []float64{11.5, 12.0, 12.5, 13.0, 13.5}

func LauncherScenario_spinUp(lp *Launcher_Params, b *Battery, other, startRpm, target float64, rec *Recorder) float64 {
	f := NewFlywheel(lp.Flywheel())
	f.SetRpm(startRpm)
	f.SetTargetRpm(target)
	t, inSince := 0.0, jrt.Double_NaN
	for t < 8 {
		f.Step(LauncherScenario_DT, b, other)
		t += LauncherScenario_DT
		if rec != nil {
			rec.Sample(t, f.Rpm(), f.MotorCurrent(), f.BatteryCurrent(), f.BusVolts())
		}
		in := math.Abs(f.Rpm()-target) <= lp.ReadyToleranceRpm()
		if in && inSince != inSince {
			inSince = t
		}
		if !in {
			inSince = jrt.Double_NaN
		}
		if !(inSince != inSince) && t-inSince >= 0.1 && rec == nil {
			return inSince
		}
	}
	return either(inSince != inSince, jrt.Double_NaN, inSince)
}

func LauncherScenario_shotAndRecover(lp *Launcher_Params, b *Battery, other float64, ball string, rpm float64) []float64 {
	f := NewFlywheel(lp.Flywheel())
	f.SetTargetRpm(rpm)
	f.SetRpm(rpm)
	for range 500 {
		f.Step(LauncherScenario_DT, b, other)
	}
	before := f.Rpm()
	fit := lp.Ball(ball)
	f.Fire(fit.Ball().MassKg(), fit.ExitSpeedRatio(), fit.EnergyLossFactor())
	drop := before - f.Rpm()
	t, done := 0.0, fmax(1, 0.1*drop)
	for t < 8 && before-f.Rpm() > done {
		f.Step(LauncherScenario_DT, b, other)
		t += LauncherScenario_DT
	}
	return []float64{drop, t}
}

func LauncherScenario_burst(lp *Launcher_Params, b *Battery, other float64, ball string, target float64, count int32) []float64 {
	f := NewFlywheel(lp.Flywheel())
	f.SetTargetRpm(target)
	f.SetRpm(target)
	for range 300 {
		f.Step(LauncherScenario_DT, b, other)
	}
	fit := lp.Ball(ball)
	out := make([]float64, count+1)
	t, lastShot := 0.0, jrt.Double_NEGATIVE_INFINITY
	var fired int32
	for fired < count {
		intervalOk := t-lastShot >= lp.FeedIntervalS()
		ready := !lp.WaitForReady() || math.Abs(f.Rpm()-target) <= lp.ReadyToleranceRpm() || t-fmax(lastShot, 0) > 10
		if intervalOk && ready {
			out[fired] = f.Rpm()
			f.Fire(fit.Ball().MassKg(), fit.ExitSpeedRatio(), fit.EnergyLossFactor())
			if fired == 0 {
				out[count] = -t
			}
			lastShot = t
			fired++
			continue
		}
		f.Step(LauncherScenario_DT, b, other)
		t += LauncherScenario_DT
	}
	out[count] = lastShot + out[count]
	return out
}

func LauncherScenario_run(ctx *SimContext) {
	rp := NewRobotParams(ctx.Db)
	lp := rp.Launcher()
	cell := rp.Cell()
	rested := rp.Battery(jrt.Double_NaN)
	bat := func(v float64) *Battery { return rested.Fresh(v) }
	other := rp.ElectronicsCurrent()
	ballTypes := rp.LauncherBallTypes()
	held := make([]int32, ballTypes.Size())
	for i := range held {
		held[i] = int32(jrt.Math_round(rp.Req("robot.max_" + jrt.Str(ballTypes.Get(int32(i))) + "_held")))
	}
	errors := LauncherScenario_errors(rp)
	turret := rp.Turret()
	dists := LauncherScenario_distances(jrt.Math_sqrt(2) * rp.Opt("field.size_m", 3.6575))
	rp.RequireAll()
	voc := ctx.Db.Value("battery.open_circuit_v").Unbox()
	L := NewLauncher(lp)
	save := ctx.Saver(rp, "sim launcher")
	LauncherScenario_clearDisabledResults(save, ballTypes)
	r := NewHtmlReport("Launcher sim")
	Reports_provenance(r, rp, ctx)
	ctx.Log.Println_String("Launcher sim  (flywheel free speed " + jrt.Str_long(jrt.Math_round(lp.Flywheel().FreeSpeedRpm())) + " rpm, max " + jrt.Str_double(lp.MaxRpm()) + " rpm, battery " + jrt.Str_double(voc) + " V)")

	spin := NewRecorder(0.01, "t_s", "rpm", "motor_current_a", "battery_current_a", "bus_v")
	LauncherScenario_spinUp(lp, bat(voc), other, 0, lp.MaxRpm(), spin)
	spinT := LauncherScenario_spinUp(lp, bat(voc), other, 0, lp.MaxRpm(), nil)
	ctx.Log.Printf_String_Array("  spin-up to %.0f rpm: %.2f s%n", lp.MaxRpm(), spinT)
	spinCurve, spinCur := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	st := spin.Column("t_s")
	srpm := spin.Column("rpm")
	scur := spin.Column("motor_current_a")
	for i := int32(0); i < int32(len(st)) && st[i] <= fmax(1, either(spinT != spinT, 4, spinT)*1.5); i += 2 {
		spinCurve.Add([]float64{st[i], srpm[i]})
		spinCur.Add([]float64{st[i], scur[i]})
	}
	spinVsV := jrt.NewArrayList[[]float64]()
	for _, v := range LauncherScenario_VOLTS {
		spinVsV.Add([]float64{v, LauncherScenario_spinUp(lp, bat(v), other, 0, lp.MaxRpm(), nil)})
	}
	battI := spin.Column("battery_current_a")
	hold := battI[len(battI)-1]
	save.Param("launcher.spinup_time_s", spinT)
	save.Param("launcher.hold_current_a", hold)
	save.Curve("launcher.rpm_vs_time", spinCurve)
	save.Curve("launcher.spinup_time_vs_battery_v", spinVsV)
	save.Action("launcher.spinup_from_idle", spinT, 0, 1)
	r.Heading("Flywheel")
	r.Chart(NewSvgChart("Spin-up to "+jrt.Str_long(jrt.Math_round(lp.MaxRpm()))+" rpm", "time (s)", "rpm").ZeroBased().Add(Reports_series_String_List("flywheel", spinCurve)))
	r.Chart(NewSvgChart("Launcher motor current during spin-up", "time (s)", "A").ZeroBased().Add(Reports_series_String_List("all launcher motors", spinCur)))
	r.Chart(NewSvgChart("Spin-up time vs battery", "resting voltage (V)", "s").ZeroBased().Add(Reports_series_String_List("spin-up", spinVsV)))

	summary := jrt.NewArrayList[*jrt.List[string]]()
	summary.Add(Reports_row("spin-up time to max_rpm", spinT, "s"))
	summary.Add(Reports_row("battery current holding max_rpm", hold, "A"))
	recoveryChart := NewSvgChart("Recovery after one shot vs battery", "resting voltage (V)", "s").ZeroBased()
	burstTimeChart := NewSvgChart("Time to fire a full load vs battery", "resting voltage (V)", "s").ZeroBased()
	exitChart := NewSvgChart("Exit speed vs flywheel speed", "flywheel (rpm)", "m/s").ZeroBased()
	rpmLut := NewSvgChart("Shooting table: flywheel speed", "distance to CELL (m)", "rpm")
	hoodLut := NewSvgChart("Shooting table: hood angle", "distance to CELL (m)", "deg")
	makeChart := NewSvgChart("Make probability", "distance to CELL (m)", "probability").YRange(0, 1)

	for bi := int32(0); bi < ballTypes.Size(); bi++ {
		ball := ballTypes.Get(bi)
		B := jrt.String_toUpperCase(ball)
		count := max(1, held[bi])

		sr := LauncherScenario_shotAndRecover(lp, bat(voc), other, ball, lp.MaxRpm())
		recVsV, burstVsV := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
		for _, v := range LauncherScenario_VOLTS {
			recVsV.Add([]float64{v, LauncherScenario_shotAndRecover(lp, bat(v), other, ball, lp.MaxRpm())[1]})
			bt := LauncherScenario_burst(lp, bat(v), other, ball, lp.MaxRpm(), count)
			burstVsV.Add([]float64{v, bt[count]})
		}
		save.Param("launcher."+jrt.Str(ball)+".rpm_drop_per_shot_rpm", sr[0])
		save.Param("launcher."+jrt.Str(ball)+".recovery_time_s", sr[1])
		save.Curve("launcher."+jrt.Str(ball)+".recovery_time_vs_battery_v", recVsV)
		save.Curve("launcher."+jrt.Str(ball)+".burst_time_vs_battery_v", burstVsV)
		recoveryChart.Add(Reports_series_String_List(B, recVsV))
		burstTimeChart.Add(Reports_series_String_List(B+" x"+jrt.Str_int(count), burstVsV))
		summary.Add(Reports_row(B+": rpm lost per shot at max_rpm", sr[0], "rpm"))
		summary.Add(Reports_row(B+": recovery time", sr[1], "s"))

		exit := jrt.NewArrayList[[]float64]()
		for k := int32(0); k <= 20; k++ {
			rpm := lp.MaxRpm() * float64(k) / 20
			exit.Add([]float64{rpm, L.ExitSpeed(ball, rpm)})
		}
		save.Curve("launcher."+jrt.Str(ball)+".exit_speed_vs_rpm", exit)
		exitChart.Add(Reports_series_String_List(B, exit))

		speedSigma := errors.SpeedSigma(L, ball)
		table := AimSolver_solveTable(L, ball, cell, dists, 0, speedSigma, errors.AngleSigmaDeg())
		sol := table.Solutions()
		rpmPts, hoodPts := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
		for s := range table.Lookup().All() {
			rpmPts.Add([]float64{s.DistanceM(), s.Rpm()})
			hoodPts.Add([]float64{s.DistanceM(), s.HoodDeg()})
		}
		maxRange := LauncherScenario_maxRange(L, ball, cell, dists, sol, speedSigma, errors.AngleSigmaDeg())
		var reachable int32
		for _, s := range sol {
			if s.Reachable() {
				reachable++
			}
		}
		save.Curve("launcher."+jrt.Str(ball)+".target_rpm_vs_distance", rpmPts)
		save.Curve("launcher."+jrt.Str(ball)+".hood_vs_distance", hoodPts)
		save.Param("launcher."+jrt.Str(ball)+".max_range_m", maxRange)
		rpmLut.Add(Reports_series_String_List(B, rpmPts))
		hoodLut.Add(Reports_series_String_List(B, hoodPts))
		var v2 any
		if table.SwitchPoints().IsEmpty() {
			v2 = ""
		} else {
			v2 = ", " + jrt.Str_int(table.SwitchPoints().Size()/2) + " arc switch(es)"
		}
		ctx.Log.Printf_String_Array("  %s: %d of %d distances reachable (max range %.2f m%s); 1 shot drops %.0f rpm, recovers in %.2f s%n", B, reachable, int32(len(dists)), maxRange, v2, sr[0], sr[1])

		bIdx := bi
		single := make([][]float64, len(dists))
		burstP := make([][]float64, len(dists))
		jrt.IntStream_range(0, int32(len(dists))).Parallel().ForEach(func(i int32) {
			rng := NewRng(ctx.Seed*1000003 + int64(bIdx)*7919 + int64(i))
			p := ShotPredictor_predict(L, ball, cell, sol[i], 0, jrt.Double_NaN, errors, ctx.Trials, rng)
			single[i] = []float64{dists[i], p.Probability(), p.StdErr(), float64(p.Trials())}
			burstP[i] = LauncherScenario_burstMake(L, lp, bat, voc, other, ball, cell, sol[i], errors, count, ctx.Trials, rng, dists[i])
		})
		singleList, burstList := jrt.Arrays_asList(single...), jrt.Arrays_asList(burstP...)
		save.Curve("launcher."+jrt.Str(ball)+".make_prob_vs_distance", singleList)
		save.Curve("launcher."+jrt.Str(ball)+".burst_make_prob_vs_distance", burstList)
		makeChart.Add(Reports_series_String_List_boolean(B+" single shot", singleList, true))
		makeChart.Add(Reports_series_String_List_boolean(B+" burst of "+jrt.Str_int(count), burstList, true))

		surf := jrt.NewArrayList[[]float64]()
		sTrials := max(100, ctx.Trials/3)
		for _, v := range LauncherScenario_VOLTS {
			row := make([][]float64, len(dists))
			jrt.IntStream_range(0, int32(len(dists))).Parallel().ForEach(func(i int32) {
				rng := NewRng(ctx.Seed*31 + jrt.Math_round(v*100)*131 + int64(bIdx)*17 + int64(i))
				row[i] = LauncherScenario_burstMake(L, lp, bat, v, other, ball, cell, sol[i], errors, count, sTrials, rng, dists[i])
			})
			for i := range dists {
				surf.Add([]float64{dists[i], v, row[i][1], row[i][2], row[i][3]})
			}
		}
		save.Surface("launcher."+jrt.Str(ball)+".burst_make_prob_vs_distance_battery", surf)

		r.Heading(B)
		lut := jrt.NewArrayList[*jrt.List[string]]()
		for i := range dists {
			s := sol[i]
			var v3 *jrt.List[string]
			if s.Reachable() {
				v3 = Reports_row(dists[i], s.Rpm(), s.HoodDeg(), s.ExitSpeed(), 100*s.Tolerance(), single[i][1], burstP[i][1])
			} else {
				v3 = Reports_row(dists[i], "out of reach", "", "", "", "", "")
			}
			lut.Add(v3)
		}
		r.Table(jrt.Arrays_asList("distance m", "flywheel rpm", "hood deg", "exit speed m/s", "speed tolerance %", "P(make) single", "P(make) burst"), lut)
		for k := int32(0); k+1 < table.SwitchPoints().Size(); k += 2 {
			a, b := table.SwitchPoints().Get(k), table.SwitchPoints().Get(k+1)
			r.Note("info", "Arc switch at "+jrt.Str_double(Reports_round(0.5*(a.DistanceM()+b.DistanceM())))+" m: hood "+jrt.Str_double(Reports_round(a.HoodDeg()))+" -> "+jrt.Str_double(Reports_round(b.HoodDeg()))+" deg. The table has two points 1 mm apart there, so interpolating never mixes the two arcs.")
		}
		sc := NewSvgChart(B+": burst make probability by battery", "distance to CELL (m)", "probability").YRange(0, 1)
		for _, v := range LauncherScenario_VOLTS {
			line := jrt.NewArrayList[[]float64]()
			for q := range surf.All() {
				if q[1] == v {
					line.Add([]float64{q[0], q[2]})
				}
			}
			sc.Add(Reports_series_String_List(jrt.Str_double(v)+" V", line))
		}
		r.Chart(sc)
		r.Chart(LauncherScenario_trajectoryChart(L, ball, cell, sol))
	}
	r.Heading("Shooting table and accuracy")
	r.Chart(rpmLut)
	r.Chart(hoodLut)
	r.Chart(makeChart)
	r.Chart(exitChart)
	r.Chart(recoveryChart)
	r.Chart(burstTimeChart)

	if turret != nil {
		tt := jrt.NewArrayList[[]float64]()
		for a := int32(0); a <= 180; a += 15 {
			tt.Add([]float64{float64(a), turret.TimeToTurn(float64(a))})
		}
		save.Curve("turret.time_to_turn", tt)
		r.Chart(NewSvgChart("Turret move time", "angle (deg)", "s").ZeroBased().Add(Reports_series_String_List("turret", tt)))
	} else {
		r.Note("warn", "turret.max_speed_dps / turret.max_accel_dps2 not set: turret timing skipped.")
	}
	r.Heading("Summary")
	r.Table(jrt.Arrays_asList("quantity", "value", "unit"), summary)
	r.Heading("Error model used for the Monte Carlo")
	r.Bullets(jrt.Arrays_asList("flywheel speed error: "+errors.Rpm().Describe(), "hood error: "+errors.HoodDeg().Describe(), "exit speed variation: "+errors.ExitSpeedFrac().Describe(), "exit angle variation: "+errors.ExitAngleDeg().Describe(), "turret aim error: "+errors.AimDeg().Describe(), "robot position error (per axis): "+errors.PoseAxisM().Describe(), "robot heading error: "+errors.HeadingDeg().Describe(), "flywheel speed error from loop timing: "+func() string {
		if errors.LoopRpm().IsKnown() {
			return errors.LoopRpm().Describe()
		}
		return "not added (run sim loop first, or launcher.rpm_error is measured and already includes it)"
	}()))
	r.Write(ctx.OutDir.Resolve_String("launcher/report.html"))
	spin.Write(ctx.OutDir.Resolve_String("launcher/spinup.csv"))
	ctx.Log.Println_String("  report: " + jrt.Str_Object(ctx.OutDir.Resolve_String("launcher/report.html")))
	save.Report()
}

func LauncherScenario_clearDisabledResults(save *SimContext_Saver, enabled *jrt.List[string]) {
	for ball := range Catalog_BALLS.All() {
		if jrt.List_contains(enabled, ball) {
			continue
		}
		prefix := "launcher." + jrt.Str(ball) + "."
		for p := range Catalog_PARAMS.All() {
			if p.Role() == Catalog_Role_DERIVED && jrt.String_startsWith_String(p.Key(), prefix) {
				save.Param(p.Key(), jrt.Double_NaN)
			}
		}
		for c := range Catalog_CURVES.All() {
			if c.Role() == Catalog_Role_DERIVED && jrt.String_startsWith_String(c.Name(), prefix) {
				save.Curve(c.Name(), jrt.Collections_emptyList[[]float64]())
			}
		}
		for s := range Catalog_SURFACES.All() {
			if s.Role() == Catalog_Role_DERIVED && jrt.String_startsWith_String(s.Name(), prefix) {
				save.Surface(s.Name(), jrt.Collections_emptyList[[]float64]())
			}
		}
	}
}

func LauncherScenario_errors(rp *RobotParams) *ShotPredictor_Errors {
	measured := rp.Db().Dist("launcher.rpm_error")
	rpmMeasured := measured != nil && measured.HasData() && measured.SourceKind() == SourceKind_MEASURED
	loop := rp.Db().Dist("control.flywheel_rpm_error_from_loop")
	var loopRpm *Distribution
	if !rpmMeasured && loop != nil && loop.HasData() {
		loopRpm = rp.Dist("control.flywheel_rpm_error_from_loop")
	} else {
		loopRpm = Distribution_none("loop rpm", "rpm")
	}
	return NewShotPredictor_Errors_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution(rp.Dist("launcher.rpm_error"), rp.Dist("launcher.hood_error_deg"), rp.Dist("launcher.exit_speed_variation"), rp.Dist("launcher.exit_angle_variation_deg"), rp.Dist("turret.aim_error_deg"), rp.Dist("localization.pose_error_m"), rp.Dist("localization.heading_error_deg"), loopRpm)
}

func LauncherScenario_distances(maxM float64) []float64 {
	d := jrt.NewArrayList[jrt.Double]()
	for i := int32(0); 0.5+0.2*float64(i) <= maxM+0.1; i++ {
		d.Add(jrt.Double_valueOf(float64(jrt.Math_round((0.5+0.2*float64(i))*100)) / 100.0))
	}
	return jrt.Stream_mapToDouble(jrt.List_stream(d), func(x jrt.Double) float64 { return x.Unbox() }).ToArray()
}

func LauncherScenario_maxRange(L *Launcher, ball string, cell *Aperture, dists []float64, sol []*AimSolver_Solution, speedSigma func(float64) float64, angleSigma float64) float64 {
	last := int32(-1)
	for i := range sol {
		if sol[i].Reachable() {
			last = int32(i)
		}
	}
	if last < 0 {
		return jrt.Double_NaN
	}
	if last == int32(len(sol)-1) {
		return dists[last]
	}
	lo, hi := dists[last], dists[last+1]
	for range 6 {
		m := 0.5 * (lo + hi)
		if AimSolver_solve_Launcher_String_Aperture_double_double_DoubleUnaryOperator_double(L, ball, cell, m, 0, speedSigma, angleSigma).Reachable() {
			lo = m
		} else {
			hi = m
		}
	}
	return lo
}

func LauncherScenario_burstMake(L *Launcher, lp *Launcher_Params, bat func(float64) *Battery, voc, other float64, ball string, cell *Aperture, s *AimSolver_Solution, errors *ShotPredictor_Errors, count, trials int32, rng *Rng, dist float64) []float64 {
	if !s.Reachable() {
		return []float64{dist, 0, 0, 0}
	}
	before := LauncherScenario_burst(lp, bat(voc), other, ball, s.Rpm(), count)
	made, n := int64(0), int64(0)
	for k := range count {
		p := ShotPredictor_predict(L, ball, cell, s, 0, before[k], errors, max(1, trials/count), rng)
		made += jrt.Math_round(p.Probability() * float64(p.Trials()))
		n += int64(p.Trials())
	}
	return []float64{dist, float64(made) / float64(n), Stats_proportionStd(made, n), float64(n)}
}

func LauncherScenario_trajectoryChart(L *Launcher, ball string, cell *Aperture, sol []*AimSolver_Solution) *SvgChart {
	c := NewSvgChart(jrt.String_toUpperCase(ball)+": nominal trajectories (side view)", "distance from CELL center (m)", "height (m)").ZeroBased()
	lp := L.Params()
	b := lp.Ball(ball).Ball()
	for i := 0; i < len(sol); i += 4 {
		s := sol[i]
		if !s.Reachable() {
			continue
		}
		spot := AimSolver_spot(lp, cell, s.DistanceM(), 0)
		trace := jrt.NewArrayList[*Vec3]()
		Projectile_fly_Ball_Vec3_Vec3_Aperture_double_double_double_List(b, spot.LaunchPoint(), Launcher_launchVelocity(spot.YawToTarget(), jrt.Math_toRadians(s.HoodDeg()), s.ExitSpeed(), Vec2_ZERO), cell, Physics_AIR_DENSITY, 0.002, 4, trace)
		pts := jrt.NewArrayList[[]float64]()
		for k := int32(0); k < trace.Size(); k += 5 {
			pts.Add([]float64{trace.Get(k).X() - cell.Center().X(), trace.Get(k).Z()})
		}
		last := trace.Get(trace.Size() - 1)
		pts.Add([]float64{last.X() - cell.Center().X(), last.Z()})
		c.Add(Reports_series_String_List(jrt.Str_double(s.DistanceM())+" m", pts))
	}
	a := cell.Center().Plus(cell.HeightAxis().Times(cell.Height() / 2))
	z := cell.Center().Minus(cell.HeightAxis().Times(cell.Height() / 2))
	c.Add(NewSvgChart_Series_String_doubleArray_doubleArray("CELL opening", []float64{a.X() - cell.Center().X(), z.X() - cell.Center().X()}, []float64{a.Z(), z.Z()}))
	return c
}
