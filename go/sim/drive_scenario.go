package sim

import (
	"math"

	"biobuzz/jrt"
)

const DriveScenario_DT float64 = 0.001

var (
	DriveScenario_DISTANCES         = []float64{0.1, 0.2, 0.3, 0.45, 0.6, 0.8, 1.0, 1.25, 1.5, 2.0, 2.5, 3.0, 3.5}
	DriveScenario_ANGLES            = []float64{15, 30, 45, 60, 90, 120, 150, 180, 270, 360}
	DriveScenario_SURFACE_DISTANCES = []float64{0.3, 0.6, 1.0, 1.5, 2.0, 3.0}
)

type DriveScenario_Run struct {
	TopSpeed_      float64
	TimeTo95_      float64
	PeakAccel_     float64
	PeakCurrent_   float64
	CruiseCurrent_ float64
	Rec_           *Recorder
}

func NewDriveScenario_Run(topSpeed, timeTo95, peakAccel, peakCurrent, cruiseCurrent float64, rec *Recorder) *DriveScenario_Run {
	return &DriveScenario_Run{TopSpeed_: topSpeed, TimeTo95_: timeTo95, PeakAccel_: peakAccel, PeakCurrent_: peakCurrent, CruiseCurrent_: cruiseCurrent, Rec_: rec}
}

func (r *DriveScenario_Run) TopSpeed() float64 { return r.TopSpeed_ }

func (r *DriveScenario_Run) TimeTo95() float64 { return r.TimeTo95_ }

func (r *DriveScenario_Run) PeakAccel() float64 { return r.PeakAccel_ }

func (r *DriveScenario_Run) PeakCurrent() float64 { return r.PeakCurrent_ }

func (r *DriveScenario_Run) CruiseCurrent() float64 { return r.CruiseCurrent_ }

func (r *DriveScenario_Run) Rec() *Recorder { return r.Rec_ }

func (r *DriveScenario_Run) Equals(other any) bool {
	if r == other {
		return true
	}
	o, ok := other.(*DriveScenario_Run)
	if !ok {
		return false
	}
	return jrt.Double_compare(r.TopSpeed_, o.TopSpeed_) == 0 && jrt.Double_compare(r.TimeTo95_, o.TimeTo95_) == 0 && jrt.Double_compare(r.PeakAccel_, o.PeakAccel_) == 0 && jrt.Double_compare(r.PeakCurrent_, o.PeakCurrent_) == 0 && jrt.Double_compare(r.CruiseCurrent_, o.CruiseCurrent_) == 0 && jrt.Objects_equals(r.Rec_, o.Rec_)
}

func (r *DriveScenario_Run) HashCode() int32 {
	return jrt.Objects_hash(r.TopSpeed_, r.TimeTo95_, r.PeakAccel_, r.PeakCurrent_, r.CruiseCurrent_, r.Rec_)
}

func (r *DriveScenario_Run) ToString() string {
	return "Run[topSpeed=" + jrt.Str_double(r.TopSpeed_) + ", timeTo95=" + jrt.Str_double(r.TimeTo95_) + ", peakAccel=" + jrt.Str_double(r.PeakAccel_) + ", peakCurrent=" + jrt.Str_double(r.PeakCurrent_) + ", cruiseCurrent=" + jrt.Str_double(r.CruiseCurrent_) + ", rec=" + jrt.Str_Object(r.Rec_) + "]"
}

func DriveScenario_fullPower(p *MecanumDrive_Params, battery *Battery, otherA float64, axis *DriveTimePredictor_Axis, seconds float64) *DriveScenario_Run {
	d := NewMecanumDrive(p)
	d.Reset(0, 0, 0)
	rec := NewRecorder(0.01, "t_s", "speed", "motor_current_a", "battery_current_a", "bus_v")
	t, prev, peakA, peakI := 0.0, 0.0, 0.0, 0.0
	for t < seconds-1e-9 {
		switch axis {
		case DriveTimePredictor_Axis_FORWARD:
			d.Drive(1, 0, 0)
		case DriveTimePredictor_Axis_STRAFE:
			d.Drive(0, 1, 0)
		case DriveTimePredictor_Axis_TURN:
			d.Drive(0, 0, 1)
		}
		d.Step(DriveScenario_DT, battery, otherA)
		t += DriveScenario_DT
		v := math.Abs(DriveTimePredictor_velocityOf(d, axis))
		peakA = fmax(peakA, (v-prev)/DriveScenario_DT)
		prev = v
		peakI = fmax(peakI, d.MotorCurrentTotal())
		rec.Sample(t, v, d.MotorCurrentTotal(), d.BatteryCurrent(), d.BusVolts())
	}
	sp := rec.Column("speed")
	top := sp[len(sp)-1]
	t95 := jrt.Double_NaN
	ts := rec.Column("t_s")
	for i := range sp {
		if sp[i] >= 0.95*top {
			t95 = ts[i]
			break
		}
	}
	return NewDriveScenario_Run(top, t95, peakA, peakI, d.MotorCurrentTotal(), rec)
}

func DriveScenario_peakDecel(p *MecanumDrive_Params, battery *Battery, otherA float64) float64 {
	d := NewMecanumDrive(p)
	d.Reset(0, 0, 0)
	for t := 0.0; t < 3; t += DriveScenario_DT {
		d.Drive(1, 0, 0)
		d.Step(DriveScenario_DT, battery, otherA)
	}
	prev, peak := d.ForwardSpeed(), 0.0
	for t := 0.0; t < 0.5 && d.ForwardSpeed() > 0; t += DriveScenario_DT {
		d.Drive(-1, 0, 0)
		d.Step(DriveScenario_DT, battery, otherA)
		peak = fmax(peak, (prev-d.ForwardSpeed())/DriveScenario_DT)
		prev = d.ForwardSpeed()
	}
	return peak
}

func DriveScenario_run(ctx *SimContext) {
	rp := NewRobotParams(ctx.Db)
	p := rp.Drive()
	rp.Battery(jrt.Double_NaN)
	other := rp.ElectronicsCurrent()
	rp.RequireAll()
	voc := ctx.Db.Value("battery.open_circuit_v").Unbox()
	fresh := func() *Battery { return rp.Battery(voc) }
	save := ctx.Saver(rp, "sim drive")
	ctx.Log.Println_String("Drive sim  (mass " + jrt.Str_double(p.MassKg()) + " kg, theoretical free speed " + jrt.Str_double(Reports_round(p.TheoreticalTopSpeed())) + " m/s, battery " + jrt.Str_double(voc) + " V)")

	fwd := DriveScenario_fullPower(p, fresh(), other, DriveTimePredictor_Axis_FORWARD, 3)
	strafe := DriveScenario_fullPower(p, fresh(), other, DriveTimePredictor_Axis_STRAFE, 3)
	turn := DriveScenario_fullPower(p, fresh(), other, DriveTimePredictor_Axis_TURN, 3)
	decel := DriveScenario_peakDecel(p, fresh(), other)
	turnDps := jrt.Math_toDegrees(turn.TopSpeed())
	ctx.Log.Printf_String_Array("  top speed %.2f m/s forward, %.2f m/s strafe, %.0f deg/s turning%n", fwd.TopSpeed(), strafe.TopSpeed(), turnDps)
	ctx.Log.Printf_String_Array("  peak accel %.2f m/s^2, peak decel %.2f m/s^2, 95%% speed after %.2f s, peak current %.1f A%n", fwd.PeakAccel(), decel, fwd.TimeTo95(), fwd.PeakCurrent())

	speedVsTime, currentVsTime, currentVsSpeed, busVsTime := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	ts := fwd.Rec().Column("t_s")
	sp := fwd.Rec().Column("speed")
	cur := fwd.Rec().Column("motor_current_a")
	bus := fwd.Rec().Column("bus_v")
	for i := 0; i < len(ts); i += 5 {
		speedVsTime.Add([]float64{ts[i], sp[i]})
		currentVsTime.Add([]float64{ts[i], cur[i]})
		busVsTime.Add([]float64{ts[i], bus[i]})
	}
	lastBin := -1.0
	for i := range sp {
		bin := math.Floor(sp[i] / (fwd.TopSpeed() / 20))
		if bin > lastBin {
			currentVsSpeed.Add([]float64{sp[i], cur[i]})
			lastBin = bin
		}
	}

	tFwd, tStrafe, tTurn := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	for _, dist := range DriveScenario_DISTANCES {
		tFwd.Add([]float64{dist, DriveTimePredictor_timeTo(p, fresh, other, DriveTimePredictor_Axis_FORWARD, dist).TimeS()})
		tStrafe.Add([]float64{dist, DriveTimePredictor_timeTo(p, fresh, other, DriveTimePredictor_Axis_STRAFE, dist).TimeS()})
	}
	for _, a := range DriveScenario_ANGLES {
		tTurn.Add([]float64{a, DriveTimePredictor_timeTo(p, fresh, other, DriveTimePredictor_Axis_TURN, jrt.Math_toRadians(a)).TimeS()})
	}
	ctx.Log.Printf_String_Array("  stop-to-stop: 1 m in %.2f s, 2 m in %.2f s, 90 deg turn in %.2f s%n", DriveScenario_interp(tFwd, 1), DriveScenario_interp(tFwd, 2), DriveScenario_interp(tTurn, 90))

	topVsV, accelVsV, surface := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	for v := 11.5; v <= 13.75; v += 0.25 {
		vv := v
		r := DriveScenario_fullPower(p, rp.Battery(v), other, DriveTimePredictor_Axis_FORWARD, 2.5)
		topVsV.Add([]float64{v, r.TopSpeed()})
		accelVsV.Add([]float64{v, r.PeakAccel()})
		if math.Abs(v*2-float64(jrt.Math_round(v*2))) < 1e-9 {
			for _, dist := range DriveScenario_SURFACE_DISTANCES {
				surface.Add([]float64{dist, v, DriveTimePredictor_timeTo(p, func() *Battery { return rp.Battery(vv) }, other, DriveTimePredictor_Axis_FORWARD, dist).TimeS()})
			}
		}
	}
	ctx.Log.Printf_String_Array("  top speed %.2f m/s at 12.0 V vs %.2f m/s at 13.5 V%n", DriveScenario_interp(topVsV, 12.0), DriveScenario_interp(topVsV, 13.5))

	save.Param("drive.max_speed_mps", fwd.TopSpeed())
	save.Param("drive.max_strafe_speed_mps", strafe.TopSpeed())
	save.Param("drive.max_turn_rate_dps", turnDps)
	save.Param("drive.max_accel_mps2", fwd.PeakAccel())
	save.Param("drive.max_decel_mps2", decel)
	save.Param("drive.time_to_max_speed_s", fwd.TimeTo95())
	save.Param("drive.peak_current_a", fwd.PeakCurrent())
	save.Param("drive.cruise_current_a", fwd.CruiseCurrent())
	save.Curve("drive.speed_vs_time", speedVsTime)
	save.Curve("drive.current_vs_time", currentVsTime)
	save.Curve("drive.current_vs_speed", currentVsSpeed)
	save.Curve("drive.time_to_distance", tFwd)
	save.Curve("drive.strafe_time_to_distance", tStrafe)
	save.Curve("drive.time_to_turn", tTurn)
	save.Curve("drive.top_speed_vs_battery_v", topVsV)
	save.Curve("drive.max_accel_vs_battery_v", accelVsV)
	save.Surface("drive.time_to_distance_vs_battery", surface)

	r := NewHtmlReport("Drive sim")
	Reports_provenance(r, rp, ctx)
	r.Heading("Summary")
	r.Table(jrt.Arrays_asList("quantity", "value", "unit"), jrt.Arrays_asList(Reports_row("top speed forward", fwd.TopSpeed(), "m/s"), Reports_row("top speed strafing", strafe.TopSpeed(), "m/s"), Reports_row("top turn rate", turnDps, "deg/s"), Reports_row("peak acceleration", fwd.PeakAccel(), "m/s^2"), Reports_row("peak deceleration", decel, "m/s^2"), Reports_row("time to 95% speed", fwd.TimeTo95(), "s"), Reports_row("peak drive current (4 motors)", fwd.PeakCurrent(), "A"), Reports_row("drive current at top speed", fwd.CruiseCurrent(), "A"), Reports_row("theoretical free speed (no losses)", p.TheoreticalTopSpeed(), "m/s")))
	r.Heading("Full power from rest")
	r.Chart(NewSvgChart("Speed", "time (s)", "m/s").ZeroBased().Add(Reports_series_String_List("forward", speedVsTime)))
	r.Chart(NewSvgChart("Drive current", "time (s)", "A").ZeroBased().Add(Reports_series_String_List("4 motors", currentVsTime)))
	r.Chart(NewSvgChart("Battery voltage", "time (s)", "V").Add(Reports_series_String_List("bus", busVsTime)))
	r.Chart(NewSvgChart("Current vs speed", "speed (m/s)", "A").ZeroBased().Add(Reports_series_String_List("full power", currentVsSpeed)))
	r.Heading("Stop-to-stop move times (physics limit)")
	r.Chart(NewSvgChart("Time to drive a distance", "distance (m)", "s").ZeroBased().Add(Reports_series_String_List("forward", tFwd)).Add(Reports_series_String_List("strafe", tStrafe)))
	r.Chart(NewSvgChart("Time to turn in place", "angle (deg)", "s").ZeroBased().Add(Reports_series_String_List("turn", tTurn)))
	r.Heading("Battery effect")
	r.Chart(NewSvgChart("Top speed vs battery", "resting voltage (V)", "m/s").Add(Reports_series_String_List("top speed", topVsV)))
	r.Chart(NewSvgChart("Peak acceleration vs battery", "resting voltage (V)", "m/s^2").Add(Reports_series_String_List("peak accel", accelVsV)))
	sc := NewSvgChart("Move time by distance and battery", "resting voltage (V)", "s").ZeroBased()
	for _, dist := range DriveScenario_SURFACE_DISTANCES {
		line := jrt.NewArrayList[[]float64]()
		for q := range surface.All() {
			if q[0] == dist {
				line.Add([]float64{q[1], q[2]})
			}
		}
		sc.Add(Reports_series_String_List(jrt.Str_double(dist)+" m", line))
	}
	r.Chart(sc)
	r.Write(ctx.OutDir.Resolve_String("drive/report.html"))
	fwd.Rec().Write(ctx.OutDir.Resolve_String("drive/full_power_forward.csv"))
	ctx.Log.Println_String("  report: " + jrt.Str_Object(ctx.OutDir.Resolve_String("drive/report.html")))
	save.Report()
}

func DriveScenario_interp(pts *jrt.List[[]float64], x float64) float64 {
	for i := int32(1); i < pts.Size(); i++ {
		a, b := pts.Get(i-1), pts.Get(i)
		if x >= a[0] && x <= b[0] {
			return a[1] + (x-a[0])/(b[0]-a[0])*(b[1]-a[1])
		}
	}
	return jrt.Double_NaN
}
