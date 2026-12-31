package sim

import (
	"math"

	"biobuzz/jrt"
)

const (
	LocalizationScenario_DT       float64 = 0.01
	LocalizationScenario_TIME_BIN float64 = 1.0
	LocalizationScenario_DIST_BIN float64 = 1.0
)

type LocalizationScenario_Acc struct {
	PosT, HeadT, PosD []float64
	NT, ND            []int64
}

func NewLocalizationScenario_Acc(timeBins, distBins int32) *LocalizationScenario_Acc {
	return &LocalizationScenario_Acc{
		PosT:  make([]float64, timeBins),
		HeadT: make([]float64, timeBins),
		NT:    make([]int64, timeBins),
		PosD:  make([]float64, distBins),
		ND:    make([]int64, distBins),
	}
}

func (a *LocalizationScenario_Acc) Merge(o *LocalizationScenario_Acc) {
	for i := range a.PosT {
		a.PosT[i] += o.PosT[i]
		a.HeadT[i] += o.HeadT[i]
		a.NT[i] += o.NT[i]
	}
	for i := range a.PosD {
		a.PosD[i] += o.PosD[i]
		a.ND[i] += o.ND[i]
	}
}

func LocalizationScenario_simulateMatch(op *OdometryErrorModel_Params, speed, turnRateRad, half, matchS float64, rng *Rng, distBins int32) *LocalizationScenario_Acc {
	acc := NewLocalizationScenario_Acc(jrt.D2I(math.Ceil(matchS/LocalizationScenario_TIME_BIN))+1, distBins)
	x := rng.Uniform_double_double(-half, half)
	y := rng.Uniform_double_double(-half, half)
	h := rng.Uniform_double_double(-jrt.Math_PI, jrt.Math_PI)
	odo := NewOdometryErrorModel(op, rng, x, y, h)
	t, driven, pause := 0.0, 0.0, 0.0
	wx := rng.Uniform_double_double(-half, half)
	wy := rng.Uniform_double_double(-half, half)
	wh := rng.Uniform_double_double(-jrt.Math_PI, jrt.Math_PI)
	nextSample := 0.0
	var nextDistBin int32
	for t < matchS {
		dx, dy, dh := 0.0, 0.0, 0.0
		if pause > 0 {
			pause -= LocalizationScenario_DT
		} else {
			ex := wx - x
			ey := wy - y
			dist := jrt.Math_hypot(ex, ey)
			step := fmin(dist, speed*LocalizationScenario_DT)
			if dist > 1e-9 {
				dx = ex / dist * step
				dy = ey / dist * step
			}
			herr := jrt.Math_IEEEremainder(wh-h, 2*jrt.Math_PI)
			dh = fmax(-turnRateRad*LocalizationScenario_DT, fmin(turnRateRad*LocalizationScenario_DT, herr))
			if dist < 0.01 && math.Abs(herr) < 0.01 {
				pause = rng.Uniform_double_double(0, 2.5)
				wx = rng.Uniform_double_double(-half, half)
				wy = rng.Uniform_double_double(-half, half)
				wh = rng.Uniform_double_double(-jrt.Math_PI, jrt.Math_PI)
			}
		}
		mid := h + dh/2
		fwd, left := jrt.Math_cos(mid)*dx+jrt.Math_sin(mid)*dy, -jrt.Math_sin(mid)*dx+jrt.Math_cos(mid)*dy
		x += dx
		y += dy
		h += dh
		driven += jrt.Math_hypot(dx, dy)
		odo.Step(fwd, left, dh, LocalizationScenario_DT, x, y, h)
		t += LocalizationScenario_DT
		if t >= nextSample {
			pe2 := jrt.Math_pow(odo.EstX()-x, 2) + jrt.Math_pow(odo.EstY()-y, 2)
			he := jrt.Math_toDegrees(jrt.Math_IEEEremainder(odo.EstHeading()-h, 2*jrt.Math_PI))
			ti := int32(jrt.Math_round(t / LocalizationScenario_TIME_BIN))
			if ti < int32(len(acc.PosT)) {
				acc.PosT[ti] += pe2
				acc.HeadT[ti] += he * he
				acc.NT[ti]++
			}
			nextSample += LocalizationScenario_TIME_BIN
		}
		for nextDistBin < int32(len(acc.PosD)) && driven >= (float64(nextDistBin)+0.5)*LocalizationScenario_DIST_BIN {
			acc.PosD[nextDistBin] += jrt.Math_pow(odo.EstX()-x, 2) + jrt.Math_pow(odo.EstY()-y, 2)
			acc.ND[nextDistBin]++
			nextDistBin++
		}
	}
	return acc
}

func LocalizationScenario_run(ctx *SimContext) {
	rp := NewRobotParams(ctx.Db)
	op := rp.Odometry()
	match := rp.Opt("match.auto_s", 30) + rp.Opt("match.teleop_s", 120)
	field := rp.Opt("field.size_m", 3.6575)
	vmax := rp.Opt("drive.max_speed_mps", jrt.Double_NaN)
	turnMax := rp.Opt("drive.max_turn_rate_dps", jrt.Double_NaN)
	speed := either(vmax != vmax, 1.0, 0.6*vmax)
	turn := jrt.Math_toRadians(either(turnMax != turnMax, 180, 0.5*turnMax))
	if vmax != vmax {
		rp.Assumptions().Add("drive.max_speed_mps not set (run 'sim drive --save' first): cruising at 1.0 m/s")
	}
	rp.RequireAll()
	save := ctx.Saver(rp, "sim localization")
	runs := max(20, ctx.Trials/4)
	half := field/2 - 0.3
	distBins := jrt.D2I(math.Ceil(speed*match/LocalizationScenario_DIST_BIN)) + 1
	ctx.Log.Printf_String_Array("Localization sim  (%d simulated matches of %.0f s, cruising %.2f m/s)%n", runs, match, speed)

	total := jrt.Stream_reduce(jrt.IntStream_mapToObj(jrt.IntStream_range(0, runs).Parallel(), func(i int32) *LocalizationScenario_Acc {
		return LocalizationScenario_simulateMatch(op, speed, turn, half, match, NewRng(ctx.Seed*7919+int64(i)), distBins)
	}), NewLocalizationScenario_Acc(jrt.D2I(math.Ceil(match/LocalizationScenario_TIME_BIN))+1, distBins), func(a, b *LocalizationScenario_Acc) *LocalizationScenario_Acc {
		m := NewLocalizationScenario_Acc(int32(len(a.PosT)), int32(len(a.PosD)))
		m.Merge(a)
		m.Merge(b)
		return m
	})
	posVsT, headVsT, posVsD := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	meanSq, headSq := 0.0, 0.0
	var meanN int64
	for i := 1; i < len(total.PosT); i++ {
		if total.NT[i] == 0 {
			continue
		}
		rms := math.Sqrt(total.PosT[i] / float64(total.NT[i]))
		posVsT.Add([]float64{float64(i) * LocalizationScenario_TIME_BIN, rms, jrt.Double_NaN, float64(total.NT[i])})
		headVsT.Add([]float64{float64(i) * LocalizationScenario_TIME_BIN, math.Sqrt(total.HeadT[i] / float64(total.NT[i])), jrt.Double_NaN, float64(total.NT[i])})
		meanSq += total.PosT[i]
		headSq += total.HeadT[i]
		meanN += total.NT[i]
	}
	for i := range total.PosD {
		if total.ND[i] < int64(max(5, runs/5)) {
			continue
		}
		posVsD.Add([]float64{(float64(i) + 0.5) * LocalizationScenario_DIST_BIN, math.Sqrt(total.PosD[i] / float64(total.ND[i])), jrt.Double_NaN, float64(total.ND[i])})
	}
	var endPos float64
	if posVsT.IsEmpty() {
		endPos = jrt.Double_NaN
	} else {
		endPos = posVsT.Get(posVsT.Size() - 1)[1]
	}
	var endHead float64
	if headVsT.IsEmpty() {
		endHead = jrt.Double_NaN
	} else {
		endHead = headVsT.Get(headVsT.Size() - 1)[1]
	}
	var axisSigma float64
	if meanN == 0 {
		axisSigma = jrt.Double_NaN
	} else {
		axisSigma = math.Sqrt(meanSq / float64(meanN) / 2)
	}
	var headSigma float64
	if meanN == 0 {
		headSigma = jrt.Double_NaN
	} else {
		headSigma = math.Sqrt(headSq / float64(meanN))
	}
	ctx.Log.Printf_String_Array("  after a full match: %.3f m position error, %.2f deg heading error (RMS); typical %.3f m per axis%n", endPos, endHead, axisSigma)

	save.Curve("localization.position_error_vs_time", posVsT)
	save.Curve("localization.heading_error_vs_time", headVsT)
	save.Curve("localization.position_error_vs_distance", posVsD)
	save.Param("localization.position_error_after_match_m", endPos)
	save.Param("localization.heading_error_after_match_deg", endHead)
	save.Dist("localization.pose_error_m", "normal", 0, axisSigma)
	save.Dist("localization.heading_error_deg", "normal", 0, headSigma)

	r := NewHtmlReport("Localization drift sim")
	Reports_provenance(r, rp, ctx)
	var v string
	if op.VisionIntervalS() > 0 {
		v = "every " + jrt.Str_double(op.VisionIntervalS()) + " s"
	} else {
		v = "none"
	}
	r.Paragraph(jrt.Str_int(runs) + " simulated matches of random driving between waypoints at " + jrt.Str_double(Reports_round(speed)) + " m/s with pauses. Errors are RMS over all matches. Vision fixes: " + v + ".")
	r.Table(jrt.Arrays_asList("quantity", "value", "unit"), jrt.Arrays_asList(Reports_row("position error after a full match", endPos, "m"), Reports_row("heading error after a full match", endHead, "deg"), Reports_row("typical error per axis at a random moment", axisSigma, "m"), Reports_row("typical heading error at a random moment", headSigma, "deg")))
	r.Chart(NewSvgChart("Position error through a match", "time (s)", "m").ZeroBased().Add(Reports_series_String_List("RMS", posVsT)))
	r.Chart(NewSvgChart("Heading error through a match", "time (s)", "deg").ZeroBased().Add(Reports_series_String_List("RMS", headVsT)))
	r.Chart(NewSvgChart("Position error vs distance driven", "distance driven (m)", "m").ZeroBased().Add(Reports_series_String_List("RMS", posVsD)))
	r.Write(ctx.OutDir.Resolve_String("localization/report.html"))
	ctx.Log.Println_String("  report: " + jrt.Str_Object(ctx.OutDir.Resolve_String("localization/report.html")))
	save.Report()
}
