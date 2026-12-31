package sim

import (
	"math"

	"biobuzz/jrt"
)

var EsdScenario_RH = []float64{10, 20, 30, 40, 50, 60, 70}

const EsdScenario_REPS int32 = 2

type EsdScenario_Setup struct {
	Drive                            *MecanumDrive_Params
	Launcher                         *Launcher_Params
	Voc, Other, Spread, HoldS, DidtS float64
	Battery                          *Battery
	Charge                           *ChargeSim_Params
	Behaviour                        *MatchDriver_Behaviour
	Modes                            *jrt.List[*Disconnects_Mode]
	MatchesPerField                  int32
	CycleMin                         float64
	CapEstimatePf                    float64
	CapEstimated                     bool
}

func NewEsdScenario_Setup() *EsdScenario_Setup { return &EsdScenario_Setup{} }

func EsdScenario_read(rp *RobotParams) *EsdScenario_Setup {
	s := NewEsdScenario_Setup()
	s.Drive = rp.Drive()
	s.Battery = rp.Battery(jrt.Double_NaN)
	s.Other = rp.ElectronicsCurrent()
	lprobe := NewRobotParams(rp.Db())
	lpp := lprobe.Launcher()
	if lprobe.Missing().IsEmpty() && lpp != nil {
		s.Launcher = rp.Launcher()
	} else {
		s.Launcher = nil
	}

	c := NewChargeSim_Params()
	c.Rh = rp.Req("env.relative_humidity_pct")
	len_ := rp.Req("robot.length_m")
	wid := rp.Req("robot.width_m")
	clear_ := rp.Req("esd.chassis_height_m")
	area := rp.Opt("esd.frame_area_fraction", 0.5)
	tileT := rp.Opt("field.tile_thickness_m", 0.016)
	eps := rp.Opt("field.tile_permittivity", 1.4)
	s.CapEstimatePf = Electrostatics_robotCapacitance(len_, wid, clear_, area, tileT, eps) * 1e12
	capPf := rp.Opt("esd.robot_capacitance_pf", jrt.Double_NaN)
	s.CapEstimated = capPf != capPf
	c.CFrame = either(s.CapEstimated, s.CapEstimatePf, capPf) * 1e-12
	c.CCouple = rp.Req("esd.electronics_coupling_pf") * 1e-12
	c.CElec = rp.Opt("esd.electronics_capacitance_pf", 30) * 1e-12
	c.Strap = rp.Req("esd.grounding_strap") >= 0.5
	c.StrapOhm = rp.Opt("esd.grounding_strap_ohm", 470)
	c.IsoOhm40 = rp.Opt("esd.isolation_ohm_at_40rh", 1e12)
	c.WheelOhm40 = rp.Req("esd.wheel_leak_ohm_at_40rh")
	c.LeakDecades = rp.Opt("esd.leak_decades_per_10rh", 1)
	c.GenCPerM40 = rp.Req("esd.drive_charge_nc_per_m_at_40rh") * 1e-9
	c.SlideFactor = rp.Opt("esd.slide_charge_factor", 2)
	c.SlipFactor = rp.Opt("esd.slip_charge_factor", 3)
	c.TileRhoS40 = rp.Opt("field.tile_surface_resistivity_ohm_at_40rh", jrt.Double_NaN)
	c.TileCArea = Physics_EPSILON_0 * eps / tileT
	c.GenScalePct = rp.Opt("esd.charge_humidity_scale_pct", 15)
	c.Antistatic = rp.Opt("esd.antistatic_factor", 1)
	c.IntakeC = rp.Opt("esd.intake_charge_nc_per_ball", 0) * 1e-9
	c.WallHitC = rp.Opt("esd.wall_hit_charge_nc", 0) * 1e-9
	c.CoronaV = rp.Opt("esd.corona_onset_kv", 15) * 1e3
	c.CoronaBleedS = rp.Opt("esd.corona_bleed_s", 0.1)
	c.CPerim = rp.Req("esd.perimeter_capacitance_pf") * 1e-12
	c.PerimOhm40 = rp.Req("esd.perimeter_leak_ohm_at_40rh")
	c.TileDecay40 = rp.Req("esd.tile_decay_s_at_40rh")
	c.MetalFraction = rp.Req("esd.metal_contact_fraction")
	cm := rp.Opt("esd.metal_element_capacitance_pf", jrt.Double_NaN)
	c.CMetal = either(cm != cm, jrt.Double_NaN, cm*1e-12)
	c.MetalOhm40 = rp.Opt("esd.metal_element_leak_ohm_at_40rh", 1e11)
	c.InternalBreakdownV = rp.Req("esd.internal_breakdown_v")
	c.Coupling = rp.Req("esd.coupling_fraction")
	c.SparkOhm = rp.Opt("esd.spark_impedance_ohm", 100)
	c.OtherSpread = rp.Opt("esd.other_robot_spread", 0.5)
	c.OtherStrapFrac = rp.Opt("esd.other_robot_strap_fraction", 0.5)
	c.FieldSize = rp.Opt("field.size_m", 3.6576)
	c.Length = len_
	c.Width = wid
	c.Track = rp.Req("drive.track_width_m")
	c.Base = rp.Req("drive.wheelbase_m")
	c.InducedFrac = Electrostatics_inducedFraction(clear_, tileT, eps) * area
	c.FieldGrounded = rp.Flag("event.field_grounded", false)
	c.AutoS = rp.Opt("match.auto_s", 30)
	c.TransitionS = rp.Opt("match.transition_s", 8)
	c.TeleopS = rp.Opt("match.teleop_s", 120)

	b := NewMatchDriver_Behaviour()
	b.AutoS = c.AutoS
	b.TransitionS = c.TransitionS
	b.TeleopS = c.TeleopS
	b.FieldSizeM = c.FieldSize
	b.LengthM = len_
	b.WidthM = wid
	b.WallHitsPerMatch = rp.Req("driver.wall_hits_per_match")
	b.WallPushS = rp.Opt("driver.wall_push_s", 0.6)
	b.RobotContactsPerMatch = rp.Req("driver.robot_contacts_per_match")
	b.IntakesPerMatch = rp.Opt("driver.intakes_per_match", 0)
	b.MetalContactsPerMatch = rp.Opt("driver.metal_element_contacts_per_match", 0)
	b.WallHitSpeed = EsdScenario_known(rp.Dist("driver.wall_hit_speed_mps"), Distribution_normal("wall", 0.8, 0.3, "m/s"), rp, "driver.wall_hit_speed_mps", "0.8 +/- 0.3 m/s")
	b.RobotContactSpeed = EsdScenario_known(rp.Dist("driver.robot_contact_speed_mps"), Distribution_normal("robot", 0.7, 0.3, "m/s"), rp, "driver.robot_contact_speed_mps", "0.7 +/- 0.3 m/s")
	b.ContactTimeMs = rp.Opt("robot.contact_time_ms", 12)
	b.Restitution = rp.Opt("robot.wall_restitution", 0.2)
	b.ShotRpm = MeasuredPlant_get("fly.shotSpeed") * 60 / 28
	b.BallsPerBurst = max(1, int32(jrt.Math_round(rp.Opt("robot.max_pollen_held", 3))))
	c.WallHitsPerMatch = b.WallHitsPerMatch
	c.RobotContactsPerMatch = b.RobotContactsPerMatch
	c.IntakesPerMatch = b.IntakesPerMatch
	c.MetalContactsPerMatch = b.MetalContactsPerMatch
	c.WallHitSpeed = b.WallHitSpeed
	if s.Drive == nil {
		c.OtherMaxSpeed = 1.5
	} else {
		c.OtherMaxSpeed = 0.9 * s.Drive.TheoreticalTopSpeed()
	}
	s.Charge = c
	s.Behaviour = b

	s.Spread = rp.Opt("disconnect.fragility_spread", 0.6)
	s.HoldS = rp.Opt("electrical.brownout_hold_ms", 2) / 1000
	s.DidtS = rp.Opt("electrical.didt_window_ms", 4) / 1000
	s.Modes = jrt.NewArrayList[*Disconnects_Mode]()
	for m := range Catalog_DISCONNECT_MODES.All() {
		pre := "disconnect." + jrt.Str(m[0]) + "."
		stops := jrt.String_equals_String(m[0], "control_hub_reboot") || jrt.String_equals_String(m[0], "wifi_drop")
		esd := rp.Opt(pre+"esd_energy_50_mj", jrt.Double_NaN)
		emi := rp.Opt(pre+"emi_rate_per_min_at_40a", jrt.Double_NaN)
		rnd := rp.Opt(pre+"random_rate_per_min", jrt.Double_NaN)
		outage := rp.Dist(pre + "outage_s")
		s.Modes.Add(NewDisconnects_Mode(m[0], stops, esd/1000, rp.Opt(pre+"brownout_v", jrt.Double_NaN), rp.Opt(pre+"impact_g_50", jrt.Double_NaN), rp.Opt(pre+"surge_50_a_per_ms", jrt.Double_NaN), rp.Opt(pre+"drop_50_a_per_ms", jrt.Double_NaN), either(emi != emi, 0, emi/60), either(rnd != rnd, 0, rnd/60), outage))
	}
	s.MatchesPerField = int32(jrt.Math_round(rp.Opt("event.matches_per_field", 40)))
	s.CycleMin = rp.Opt("event.match_cycle_min", 7)
	return s
}

func EsdScenario_known(d, fallback *Distribution, rp *RobotParams, key, text string) *Distribution {
	if d.IsKnown() {
		return d
	}
	rp.Assumptions().Add(jrt.Str(key) + " not set: using " + jrt.Str(text))
	return fallback
}

func EsdScenario_traces(s *EsdScenario_Setup, n int32, seed int64) []*MatchDriver_Trace {
	out := make([]*MatchDriver_Trace, n)
	jrt.IntStream_range(0, n).Parallel().ForEach(func(i int32) {
		rng := NewRng(seed*7919 + int64(i))
		voc := s.Voc - 0.8*rng.Uniform()
		out[i] = MatchDriver_simulate(s.Drive, s.Battery.Fresh(voc), s.Other, s.Launcher, s.Behaviour, rng)
	})
	return out
}

type EsdScenario_Outcome struct {
	Charge *ChargeSim_MatchResult
	Disc   *Disconnects_Result
}

func NewEsdScenario_Outcome() *EsdScenario_Outcome { return &EsdScenario_Outcome{} }

func EsdScenario_play(s *EsdScenario_Setup, cp *ChargeSim_Params, tr *MatchDriver_Trace, rng *Rng, series bool, warmMatches int32) *EsdScenario_Outcome {
	field := NewChargeSim_Field(cp.FieldSize)
	gap := fmax(0, s.CycleMin*60-cp.MatchS())
	for range warmMatches {
		ChargeSim_runMatch(cp, nil, field, rng, false)
		field.Idle(gap, cp)
	}
	return EsdScenario_evaluate(s, cp, tr, field, rng, series)
}

func EsdScenario_evaluate(s *EsdScenario_Setup, cp *ChargeSim_Params, tr *MatchDriver_Trace, field *ChargeSim_Field, rng *Rng, series bool) *EsdScenario_Outcome {
	o := NewEsdScenario_Outcome()
	o.Charge = ChargeSim_runMatch(cp, tr, field, rng, series)
	esd, impacts := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	for e := range o.Charge.Events.All() {
		esd.Add([]float64{e.T, e.CoupledJ})
	}
	for h := range tr.WallHits.All() {
		impacts.Add([]float64{h[0], h[2]})
	}
	for h := range tr.RobotContacts.All() {
		impacts.Add([]float64{h[0], h[2]})
	}
	st := NewDisconnects_Stress(cp.MatchS(), cp.AutoS+cp.TeleopS, esd, impacts, tr.BusV, tr.Current, MatchDriver_PHYSICS_DT, s.HoldS, s.DidtS)
	o.Disc = Disconnects_evaluate(s.Modes, st, s.Spread, rng)
	return o
}

func EsdScenario_run(ctx *SimContext) {
	rp := NewRobotParams(ctx.Db)
	s := EsdScenario_read(rp)
	rp.RequireAll()
	s.Voc = ctx.Db.Value("battery.open_circuit_v").Unbox()
	if s.CapEstimated {
		rp.Assumptions().Add("esd.robot_capacitance_pf not set: estimated " + jrt.Str_double(Reports_round(s.CapEstimatePf)) + " pF from the robot's size and ground clearance")
	}
	if s.Launcher == nil {
		rp.Assumptions().Add("Launcher inputs incomplete: the flywheel's current is left out of the electrical stress")
	}
	rp.Assumptions().Add("Every robot starts a match at 0 V (people handle robots between matches); the other three robots charge like this one, varied by esd.other_robot_spread")
	save := ctx.Saver(rp, "sim esd")
	cp := s.Charge
	n := max(6, min(48, ctx.Trials/60))
	ctx.Log.Printf_String_Array("ESD + disconnect sim  (%.0f%% RH, frame %.0f pF, grounding strap %s, %d simulated matches)%n", cp.Rh, cp.CFrame*1e12, either[any](cp.Strap, "yes", "no"), n)

	tr := EsdScenario_traces(s, n, ctx.Seed)
	cp.OtherSlipMps = EsdScenario_otherSlip(tr, cp)
	minV := make([]float64, n)
	peakI := make([]float64, n)
	peakG := make([]float64, n)
	surge := make([]float64, n)
	dropR := make([]float64, n)
	voc := make([]float64, n)
	maxBrown := jrt.Double_NaN
	v2 := s.Modes
	for i2 := range v2.Size() {
		m := v2.Get(i2)
		if m.BrownoutV > 0 {
			if maxBrown != maxBrown {
				maxBrown = m.BrownoutV
			} else {
				maxBrown = fmax(maxBrown, m.BrownoutV)
			}
		}
	}
	brownouts := 0.0
	for i := range n {
		minV[i] = tr[i].MinBusV()
		peakI[i] = tr[i].PeakCurrent()
		peakG[i] = tr[i].PeakImpactG()
		voc[i] = tr[i].Voc
		surge[i] = EsdScenario_maxOf(Disconnects_slopePeaks(tr[i].Current, MatchDriver_PHYSICS_DT, s.DidtS, 0.5, true))
		dropR[i] = EsdScenario_maxOf(Disconnects_slopePeaks(tr[i].Current, MatchDriver_PHYSICS_DT, s.DidtS, 0.5, false))
		if maxBrown > 0 {
			brownouts += float64(Disconnects_brownouts(tr[i].BusV, MatchDriver_PHYSICS_DT, maxBrown, s.HoldS).Size())
		}
	}
	brownouts /= float64(n)
	ctx.Log.Printf_String_Array("  electrical: battery dips to %.2f V (5th pct), peak %.0f A, surge %.1f A/ms, drop %.1f A/ms, hits up to %.0f g%n", Stats_percentile(minV, 5), Stats_percentile(peakI, 50), Stats_percentile(surge, 50), Stats_percentile(dropR, 50), Stats_percentile(peakG, 50))

	base := make([]*EsdScenario_Outcome, n)
	jrt.IntStream_range(0, n).Parallel().ForEach(func(i int32) { base[i] = EsdScenario_play(s, cp, tr[i], NewRng(ctx.Seed*131+int64(i)), true, 2) })
	nm := s.Modes.Size()
	perMode := make([]float64, nm)
	atLeast := make([]float64, nm)
	byCause := array2[float64](nm, int32(len(Disconnects_CAUSES)))
	anyProb, down, partial, arcs := 0.0, 0.0, 0.0, 0.0
	peakKv := make([]float64, n)
	discharges := make([]float64, n)
	energies := jrt.NewArrayList[jrt.Double]()
	hazard := make([]float64, jrt.D2I(math.Ceil(cp.MatchS()/Disconnects_BIN_S)))
	for i := range n {
		o := base[i]
		for m := range nm {
			perMode[m] += o.Disc.Expected[m] / float64(n)
			atLeast[m] += o.Disc.AtLeastOne[m] / float64(n)
			for c := range Disconnects_CAUSES {
				byCause[m][c] += o.Disc.ByCause[m][c] / float64(n)
			}
		}
		for b := int32(0); b < int32(len(hazard)) && b < int32(len(o.Disc.HazardPerBin)); b++ {
			hazard[b] += o.Disc.HazardPerBin[b] / float64(n)
		}
		anyProb += o.Disc.AnyProb / float64(n)
		down += o.Disc.DowntimeS / float64(n)
		partial += o.Disc.PartialDowntimeS / float64(n)
		arcs += float64(o.Charge.InternalArcs) / float64(n)
		peakKv[i] = o.Charge.MaxAbsKv
		for e := range o.Charge.Events.All() {
			if e.Kind != ChargeSim_K_INTERNAL && e.EnergyJ > 1e-6 {
				discharges[i]++
				energies.Add(jrt.Double_valueOf(e.EnergyJ * 1000))
			}
		}
	}
	en := jrt.Stream_mapToDouble(jrt.List_stream(energies), func(x jrt.Double) float64 { return x.Unbox() }).ToArray()
	ledger := make([]float64, len(ChargeSim_Ledger_NAMES))
	generated, slipShare, worstResidual := 0.0, 0.0, 0.0
	for i := range n {
		cr := base[i].Charge
		for j := range ledger {
			ledger[j] += cr.Ledger.C[j] / float64(n)
		}
		generated += cr.Ledger.Generated() / float64(n)
		if cr.Ledger.Generated() > 0 {
			slipShare += cr.Ledger.C[ChargeSim_Ledger_SLIP] / cr.Ledger.Generated() / float64(n)
		}
		if cr.GlobalTurnoverC > 0 {
			worstResidual = fmax(worstResidual, math.Abs(cr.GlobalResidualC)/cr.GlobalTurnoverC)
		}
		worstResidual = fmax(worstResidual, math.Abs(cr.Ledger.Residual())/fmax(1e-30, cr.GlobalTurnoverC))
	}
	chargeVsI := EsdScenario_chargingVsCurrent(tr, cp)
	ctx.Log.Printf_String_Array("  charge: %.2f uC generated per match, %.0f%% of it from wheel slip; bookkeeping error %.1g of the charge moved%n", generated*1e6, 100*slipShare, worstResidual)
	ctx.Log.Printf_String_Array("  static: frame reaches %.1f kV (median peak), %.1f discharges per match, %.2f internal arcs per match%n", Stats_percentile(peakKv, 50), Stats_mean(discharges), arcs)
	ctx.Log.Printf_String_Array("  disconnects: %.1f%% chance per match, %.1f s fully stopped + %.1f s partly down per match on average%n", 100*anyProb, down, partial)

	kvVsT := jrt.NewArrayList[[]float64]()
	sPts := base[0].Charge.Series.Size()
	for j := int32(0); j < sPts; j += 2 {
		col := make([]float64, n)
		for i := range n {
			col[i] = math.Abs(base[i].Charge.Series.Get(min(j, base[i].Charge.Series.Size()-1))[1])
		}
		v3 := base[0].Charge.Series.Get(j)[0]
		kvVsT.Add([]float64{v3, Stats_percentile(col, 50), Stats_std(col), float64(n)})
	}
	rateVsT := jrt.NewArrayList[[]float64]()
	for b := range hazard {
		rateVsT.Add([]float64{(float64(b) + 0.5) * Disconnects_BIN_S, hazard[b] / Disconnects_BIN_S * 60})
	}

	sweepProb := array2[float64](3, int32(len(EsdScenario_RH)))
	sweepKv := array2[float64](3, int32(len(EsdScenario_RH)))
	sweepDis := array2[float64](3, int32(len(EsdScenario_RH)))
	straps := []bool{cp.Strap, true, false}
	jrt.IntStream_range(0, 3*int32(len(EsdScenario_RH))).Parallel().ForEach(func(k int32) {
		v, j := k/int32(len(EsdScenario_RH)), k%int32(len(EsdScenario_RH))
		if v > 0 && straps[v] == cp.Strap {
			return
		}
		q := cp.WithRh(EsdScenario_RH[j]).WithStrap(straps[v])
		prob, dis := 0.0, 0.0
		pk := make([]float64, n*EsdScenario_REPS)
		for i := int32(0); i < n*EsdScenario_REPS; i++ {
			o := EsdScenario_play(s, q, tr[i%n], NewRng(ctx.Seed*977+int64(k*1009)+int64(i)), false, 2)
			prob += o.Disc.AnyProb / float64(n*EsdScenario_REPS)
			pk[i] = o.Charge.MaxAbsKv
			v3 := o.Charge.Events
			for i2 := range v3.Size() {
				e := v3.Get(i2)
				if e.Kind != ChargeSim_K_INTERNAL && e.EnergyJ > 1e-6 {
					dis += 1.0 / float64(n*EsdScenario_REPS)
				}
			}
		}
		sweepProb[v][j] = prob
		sweepKv[v][j] = Stats_percentile(pk, 50)
		sweepDis[v][j] = dis
	})
	for v := int32(1); v < 3; v++ {
		if straps[v] == cp.Strap {
			sweepProb[v] = jrt.Array_clone(sweepProb[0])
			sweepKv[v] = jrt.Array_clone(sweepKv[0])
			sweepDis[v] = jrt.Array_clone(sweepDis[0])
		}
	}
	probVsRh, probStrap, probNoStrap, kvVsRh, disVsRh := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	for j := range EsdScenario_RH {
		probVsRh.Add([]float64{EsdScenario_RH[j], sweepProb[0][j]})
		probStrap.Add([]float64{EsdScenario_RH[j], sweepProb[1][j]})
		probNoStrap.Add([]float64{EsdScenario_RH[j], sweepProb[2][j]})
		kvVsRh.Add([]float64{EsdScenario_RH[j], sweepKv[0][j]})
		disVsRh.Add([]float64{EsdScenario_RH[j], sweepDis[0][j]})
	}

	days := max(2, ctx.Trials/250)
	mpf := max(6, s.MatchesPerField)
	gap := fmax(0, s.CycleMin*60-cp.MatchS())
	perimKv := make([]float64, mpf)
	tileUc := make([]float64, mpf)
	dayProb := jrt.NewArrayList[[]float64]()
	dayProbAcc := array2[float64](mpf, 2)
	endKv := make([]float64, days)
	for dIdx := range days {
		rng := NewRng(ctx.Seed*4241 + int64(dIdx))
		field := NewChargeSim_Field(cp.FieldSize)
		for m := range mpf {
			ourMatch := m%6 == 2
			if ourMatch {
				o := EsdScenario_evaluate(s, cp, tr[(dIdx*7+m)%n], field, rng, false)
				dayProbAcc[m][0] += o.Disc.AnyProb
				dayProbAcc[m][1]++
			} else {
				ChargeSim_runMatch(cp, nil, field, rng, false)
			}
			perimKv[m] += field.PerimeterV(cp) / 1000 / float64(days)
			tileUc[m] += field.Tiles.Total() * 1e6 / float64(days)
			if m == mpf-1 {
				endKv[dIdx] = field.PerimeterV(cp) / 1000
			}
			field.Idle(gap, cp)
		}
	}
	perimVsT, tileVsT := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	for m := range mpf {
		hours := (float64(m)*s.CycleMin*60 + cp.MatchS()) / 3600
		perimVsT.Add([]float64{hours, perimKv[m]})
		tileVsT.Add([]float64{hours, tileUc[m]})
		if dayProbAcc[m][1] > 0 {
			dayProb.Add([]float64{float64(m + 1), dayProbAcc[m][0] / dayProbAcc[m][1], jrt.Double_NaN, dayProbAcc[m][1]})
		}
	}

	minVsVoc := jrt.NewArrayList[[]float64]()
	order := make([]jrt.Integer, n)
	for i := range n {
		order[i] = jrt.Integer_valueOf(i)
	}
	jrt.Arrays_sort_TArray_Comparator(order, func(a, b jrt.Integer) int32 { return jrt.Double_compare(voc[a.Unbox()], voc[b.Unbox()]) })
	bins := max(2, min(5, n/3))
	for b := range bins {
		lo, hi := b*n/bins, (b+1)*n/bins
		sx, sy := 0.0, 0.0
		for i := lo; i < hi; i++ {
			sx += voc[order[i].Unbox()]
			sy += minV[order[i].Unbox()]
		}
		minVsVoc.Add([]float64{sx / float64(hi-lo), sy / float64(hi-lo), jrt.Double_NaN, float64(hi - lo)})
	}

	save.Param("esd.robot_capacitance_estimate_pf", s.CapEstimatePf)
	save.Param("esd.charge_generated_uc_per_match", generated*1e6)
	save.Param("esd.slip_charge_share", slipShare)
	save.Curve("esd.charging_rate_vs_battery_current", chargeVsI)
	save.Param("esd.peak_robot_kv", Stats_percentile(peakKv, 50))
	save.Param("esd.discharges_per_match", Stats_mean(discharges))
	var value float64
	if len(en) > 0 {
		value = Stats_percentile(en, 95)
	} else {
		value = jrt.Double_NaN
	}
	save.Param("esd.discharge_energy_p95_mj", value)
	save.Param("esd.internal_arcs_per_match", arcs)
	save.Param("esd.perimeter_kv_end_of_day", Stats_percentile(endKv, 50))
	save.Param("electrical.min_bus_v", Stats_percentile(minV, 5))
	save.Param("electrical.peak_current_a", Stats_percentile(peakI, 50))
	save.Param("electrical.peak_surge_a_per_ms", Stats_percentile(surge, 50))
	save.Param("electrical.peak_drop_a_per_ms", Stats_percentile(dropR, 50))
	save.Param("electrical.peak_impact_g", Stats_percentile(peakG, 50))
	save.Param("electrical.brownouts_per_match", either(maxBrown != maxBrown, jrt.Double_NaN, brownouts))
	for m := range nm {
		save.Param("disconnect."+jrt.Str(s.Modes.Get(m).Id)+".per_match", perMode[m])
	}
	save.Param("disconnect.prob_per_match", anyProb)
	save.Param("disconnect.downtime_s_per_match", down)
	save.Param("disconnect.partial_downtime_s_per_match", partial)
	if len(en) > 2 {
		save.Dist("esd.discharge_energy_mj", "lognormal", Stats_mean(en), Stats_std(en))
	} else {
		save.Dist("esd.discharge_energy_mj", "lognormal", jrt.Double_NaN, jrt.Double_NaN)
	}
	save.Curve("esd.robot_kv_vs_match_time", kvVsT)
	save.Curve("esd.peak_robot_kv_vs_humidity", kvVsRh)
	save.Curve("esd.discharges_per_match_vs_humidity", disVsRh)
	save.Curve("esd.perimeter_kv_vs_event_time", perimVsT)
	save.Curve("esd.tile_charge_uc_vs_event_time", tileVsT)
	save.Curve("electrical.min_bus_v_vs_battery_v", minVsVoc)
	save.Curve("disconnect.prob_per_match_vs_humidity", probVsRh)
	save.Curve("disconnect.prob_per_match_vs_humidity_with_strap", probStrap)
	save.Curve("disconnect.prob_per_match_vs_humidity_no_strap", probNoStrap)
	save.Curve("disconnect.rate_vs_match_time", rateVsT)
	save.Curve("disconnect.prob_vs_event_match", dayProb)

	r := NewHtmlReport("Static electricity and disconnects")
	Reports_provenance(r, rp, ctx)
	r.Paragraph("Each simulated match plays the drive (and flywheel) physics for the robot's motion, battery voltage, current and hits, then runs the static charge on the robot, three other robots, the field perimeter, metal structures and the tiles, and turns every discharge, brownout, current surge or drop, impact and stretch of motor noise into disconnect chances. " + jrt.Str_int(n) + " matches per setting.")
	r.Heading("Summary at " + jrt.Str_double(Reports_round(cp.Rh)) + "% humidity")
	r.Table(jrt.Arrays_asList("quantity", "value", "unit"), jrt.Arrays_asList(Reports_row("chance of at least one disconnect", 100*anyProb, "% per match"), Reports_row("robot fully stopped (Control Hub reboot, Wi-Fi)", down, "s per match"), Reports_row("part of the robot down (Expansion Hub, I2C, camera)", partial, "s per match"), Reports_row("frame capacitance"+either(s.CapEstimated, " (estimated)", ""), cp.CFrame*1e12, "pF"), Reports_row("highest frame voltage (median match)", Stats_percentile(peakKv, 50), "kV"), Reports_row("discharges per match (> 1 uJ)", Stats_mean(discharges), "count"), Reports_row("discharge energy, 95th percentile", func() float64 {
		if len(en) > 0 {
			return Stats_percentile(en, 95)
		}
		return jrt.Double_NaN
	}(), "mJ"), Reports_row("arcs inside the robot", arcs, "per match"), Reports_row("field perimeter after a full day (median)", Stats_percentile(endKv, 50), "kV"), Reports_row("lowest battery voltage (5th percentile match)", Stats_percentile(minV, 5), "V"), Reports_row("peak current (median match)", Stats_percentile(peakI, 50), "A"), Reports_row("fastest current rise / drop (median match)", jrt.Str_double(Reports_round(Stats_percentile(surge, 50)))+" / "+jrt.Str_double(Reports_round(Stats_percentile(dropR, 50))), "A/ms"), Reports_row("hardest hit (median match)", Stats_percentile(peakG, 50), "g"), Reports_row("brownouts below "+func() string {
		if maxBrown != maxBrown {
			return "-"
		}
		return jrt.Str_double(Reports_round(maxBrown)) + " V"
	}(), brownouts, "per match")))
	header := jrt.NewArrayList_Collection[string](jrt.Arrays_asList("disconnect", "per match", "chance per match %"))
	for _, c := range Disconnects_CAUSES {
		header.Add(c)
	}
	rows := jrt.NewArrayList[*jrt.List[string]]()
	for m := range nm {
		row := jrt.NewArrayList_Collection[string](jrt.Arrays_asList(jrt.String_replace_char_char(s.Modes.Get(m).Id, '_', ' '), EsdScenario_small(perMode[m]), EsdScenario_small(100*atLeast[m])))
		for c := range Disconnects_CAUSES {
			row.Add(EsdScenario_small(byCause[m][c]))
		}
		rows.Add(row)
	}
	r.Table(header, rows)
	r.Heading("Where this robot's charge comes from and goes")
	ledRows := jrt.NewArrayList[*jrt.List[string]]()
	for j := range ledger {
		var v5 float64
		if generated > 0 {
			v5 = 100 * ledger[j] / generated
		} else {
			v5 = jrt.Double_NaN
		}
		ledRows.Add(Reports_row(jrt.Obj(ChargeSim_Ledger_NAMES[j]), ledger[j]*1e9, v5))
	}
	r.Table(jrt.Arrays_asList("source (+) or sink (-)", "nC per match (average)", "% of the charge generated"), ledRows)
	r.Paragraph("Every coulomb is tracked: the robot's charge at the end of a match equals the sum of these rows, and the whole field (four robots, perimeter, metal structures, tiles) balances against contact charging in and leakage out. Largest bookkeeping error over these matches: " + jrt.Str_double(Reports_round(worstResidual)) + " of the charge moved (rounding).")
	r.Heading("Charge through a match")
	r.Chart(NewSvgChart("Frame voltage through a match (median of "+jrt.Str_int(n)+")", "match time (s)", "kV").ZeroBased().Add(Reports_series_String_List_boolean("|V| frame", kvVsT, true)))
	ex := base[0].Charge
	exF, exD := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	for q := range ex.Series.All() {
		exF.Add([]float64{q[0], q[1]})
		exD.Add([]float64{q[0], q[2]})
	}
	r.Chart(NewSvgChart("One match: frame and electronics", "match time (s)", "kV").Add(Reports_series_String_List("frame", exF)).Add(Reports_series_String_List("electronics minus frame", exD)))
	if !chargeVsI.IsEmpty() {
		r.Chart(NewSvgChart("Charging rate vs battery current", "total battery current (A)", "nC/s").ZeroBased().Add(Reports_series_String_List_boolean("charging", chargeVsI, true)))
	}
	r.Chart(NewSvgChart("Disconnects through a match", "match time (s)", "per minute").ZeroBased().Add(Reports_series_String_List("all kinds", rateVsT)))
	evRows := jrt.NewArrayList[*jrt.List[string]]()
	for e := range ex.Events.All() {
		if evRows.Size() >= 25 {
			break
		}
		if e.EnergyJ < 1e-7 {
			continue
		}
		evRows.Add(Reports_row(e.T, jrt.Obj(ChargeSim_KIND_NAMES[e.Kind]), e.Dv/1000, e.EnergyJ*1000, e.CoupledJ*1000, e.PeakA))
	}
	if !evRows.IsEmpty() {
		r.Paragraph("Discharges in that match (first 25 over 0.1 uJ):")
		r.Table(jrt.Arrays_asList("time s", "discharge", "dV kV", "energy mJ", "into electronics mJ", "peak A"), evRows)
	}
	r.Heading("Humidity and the grounding strap")
	r.Chart(NewSvgChart("Chance of a disconnect per match", "relative humidity (%)", "probability").YRange(0, 1).Add(Reports_series_String_List("as built", probVsRh)).Add(Reports_series_String_List("with strap", probStrap)).Add(Reports_series_String_List("no strap", probNoStrap)))
	r.Chart(NewSvgChart("Highest frame voltage per match", "relative humidity (%)", "kV").ZeroBased().Add(Reports_series_String_List("median", kvVsRh)))
	r.Chart(NewSvgChart("Discharges per match", "relative humidity (%)", "count").ZeroBased().Add(Reports_series_String_List("discharges", disVsRh)))
	r.Heading("A competition day on one field (" + jrt.Str_int(mpf) + " matches, every " + jrt.Str_double(Reports_round(s.CycleMin)) + " min)")
	r.Chart(NewSvgChart("Field perimeter voltage", "hours since the first match", "kV").Add(Reports_series_String_List("perimeter", perimVsT)))
	r.Chart(NewSvgChart("Net charge on the tiles", "hours since the first match", "uC").Add(Reports_series_String_List("tiles", tileVsT)))
	r.Chart(NewSvgChart("Chance of a disconnect in this robot's matches", "match number that day", "probability").YRange(0, 1).Add(Reports_series_String_List("this robot", dayProb)))
	r.Heading("Electrical stress")
	t0 := tr[0]
	vT, iT := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	for i := 0; i+100 <= len(t0.BusV); i += 100 {
		lo, hi := jrt.Double_POSITIVE_INFINITY, 0.0
		for j := int32(i); j < int32(i+100); j++ {
			lo = fmin(lo, float64(t0.BusV[j]))
			hi = fmax(hi, float64(t0.Current[j]))
		}
		vT.Add([]float64{float64(i) * MatchDriver_PHYSICS_DT, lo})
		iT.Add([]float64{float64(i) * MatchDriver_PHYSICS_DT, hi})
	}
	r.Chart(NewSvgChart("One match: battery voltage (lowest per 0.1 s)", "match time (s)", "V").Add(Reports_series_String_List("battery", vT)))
	r.Chart(NewSvgChart("One match: total current (highest per 0.1 s)", "match time (s)", "A").ZeroBased().Add(Reports_series_String_List("current", iT)))
	r.Chart(NewSvgChart("Lowest voltage in a match vs resting voltage", "resting voltage (V)", "V").Add(Reports_series_String_List("lowest", minVsVoc)))
	var v5 string
	if cp.TileDiffusion() > 0 {
		v5 = "; tile charge creeps sideways about " + jrt.Str_double(Reports_round(math.Sqrt(cp.TileDiffusion()*cp.TileTau()))) + " m in that time"
	}
	r.Bullets(jrt.Arrays_asList("Leakage scales 10x per "+jrt.Str_double(Reports_round(10/fmax(1e-6, cp.LeakDecades)))+"% humidity; charging falls by e per "+jrt.Str_double(Reports_round(cp.GenScalePct))+"% humidity (both relative to 40%).", "Charging at this humidity: "+jrt.Str_double(Reports_round(cp.GenPerM()*1e9))+" nC per meter rolled (x"+jrt.Str_double(Reports_round(cp.SlideFactor))+" when sliding, x"+jrt.Str_double(Reports_round(cp.SlipFactor))+" per meter of wheel slip); frame leak time constant "+jrt.Str_double(Reports_round(cp.CFrame/cp.GWheel()))+" s; tile charge lifetime "+jrt.Str_double(Reports_round(cp.TileTau()))+" s"+v5+".", "A discharge of energy E reaching the electronics fails a device with probability Phi(ln(E / E50) / "+jrt.Str_double(Reports_round(s.Spread))+"); a device under its reset voltage for "+jrt.Str_double(Reports_round(s.HoldS*1000))+" ms resets."))
	r.Write(ctx.OutDir.Resolve_String("esd/report.html"))
	ctx.Log.Println_String("  report: " + jrt.Str_Object(ctx.OutDir.Resolve_String("esd/report.html")))
	save.Report()
}

func EsdScenario_predict(db *ProfileDb, a *Args, out *jrt.PrintStream) int32 {
	rp := NewRobotParams(db)
	s := EsdScenario_read(rp)
	rp.RequireAll()
	s.Voc = db.Value("battery.open_circuit_v").Unbox()
	cp := s.Charge.WithRh(a.Num("humidity", s.Charge.Rh))
	if a.Has("strap") {
		cp = cp.WithStrap(a.Num("strap", 1) >= 0.5)
	}
	q := cp
	n := max(4, min(32, a.Integer("trials", 1000)/120))
	seed := jrt.D2L(a.Num("seed", 1))
	tr := EsdScenario_traces(s, n, seed)
	q.OtherSlipMps = EsdScenario_otherSlip(tr, q)
	o := make([]*EsdScenario_Outcome, n*EsdScenario_REPS)
	jrt.IntStream_range(0, n*EsdScenario_REPS).Parallel().ForEach(func(i int32) { o[i] = EsdScenario_play(s, q, tr[i%n], NewRng(seed*53+int64(i)), false, 2) })
	prob, down, partial, kv := 0.0, 0.0, 0.0, 0.0
	perMode := make([]float64, s.Modes.Size())
	for _, x := range o {
		prob += x.Disc.AnyProb / float64(len(o))
		down += x.Disc.DowntimeS / float64(len(o))
		partial += x.Disc.PartialDowntimeS / float64(len(o))
		kv += x.Charge.MaxAbsKv / float64(len(o))
		for m := range perMode {
			perMode[m] += x.Disc.Expected[m] / float64(len(o))
		}
	}
	out.Printf_Locale_String_Array(jrt.Locale_ROOT, "At %.0f%% humidity, %s grounding strap (%d simulated matches):%n", q.Rh, either[any](q.Strap, "with a", "without a"), int32(len(o)))
	out.Printf_Locale_String_Array(jrt.Locale_ROOT, "  %.1f%% chance of at least one disconnect per match; %.1f s fully stopped + %.1f s partly down on average%n", 100*prob, down, partial)
	out.Printf_Locale_String_Array(jrt.Locale_ROOT, "  frame reaches %.1f kV on average%n", kv)
	for m := range perMode {
		if perMode[m] > 1e-4 {
			out.Printf_Locale_String_Array(jrt.Locale_ROOT, "  %-20s %.4f per match%n", s.Modes.Get(int32(m)).Id, perMode[m])
		}
	}
	if !rp.PlaceholderInputs().IsEmpty() {
		out.Println_String("  uses PLACEHOLDER inputs (" + jrt.Str_int(rp.PlaceholderInputs().Size()) + " of them)")
	}
	return 0
}

func EsdScenario_otherSlip(tr []*MatchDriver_Trace, cp *ChargeSim_Params) float64 {
	m := 0.0
	for _, t := range tr {
		m += t.SlipM / float64(len(tr))
	}
	return m / fmax(1, cp.AutoS+cp.TeleopS)
}

func EsdScenario_chargingVsCurrent(tr []*MatchDriver_Trace, cp *ChargeSim_Params) *jrt.List[[]float64] {
	genPerM, k, bin := cp.GenPerM(), (cp.Track+cp.Base)/2, 2.0
	bins := jrt.NewTreeMap[jrt.Integer, []float64]()
	enabledEnd, teleStart := cp.AutoS, cp.AutoS+cp.TransitionS
	for _, t := range tr {
		for i := range t.X {
			time := float64(i) * MatchDriver_REC_DT
			if time >= enabledEnd && time < teleStart {
				continue
			}
			rate := genPerM * 1e9 * (math.Abs(t.Vf[i]) + cp.SlideFactor*(math.Abs(t.Vl[i])+math.Abs(t.W[i])*k) + cp.SlipFactor*t.Slip[i])
			b := jrt.Map_computeIfAbsent(bins, jrt.Integer_valueOf(jrt.D2I(math.Floor(t.CurrentAt(int32(i))/bin))), func(x jrt.Integer) []float64 { return make([]float64, 3) })
			b[0] += rate
			b[1] += rate * rate
			b[2]++
		}
	}
	out := jrt.NewArrayList[[]float64]()
	for e := range jrt.Map_entrySet(bins).All() {
		b := e.GetValue()
		if b[2] < 20 {
			continue
		}
		mean := b[0] / b[2]
		out.Add([]float64{(float64(e.GetKey().Unbox()) + 0.5) * bin, mean, math.Sqrt(fmax(0, b[1]/b[2]-mean*mean)), b[2]})
	}
	return out
}

func EsdScenario_small(v float64) string {
	if !(v > 0) {
		return ""
	}
	if v < 1e-4 {
		return "<0.0001"
	}
	return Csv_fmt(Reports_round(v))
}

func EsdScenario_maxOf(peaks *jrt.List[[]float64]) float64 {
	m := 0.0
	for i := range peaks.Size() {
		p := peaks.Get(i)
		m = fmax(m, p[1])
	}
	return m
}
