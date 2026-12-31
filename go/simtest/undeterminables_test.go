package simtest

import (
	"math"
	"testing"

	"biobuzz/jrt"
	"biobuzz/sim"
)

type UndeterminablesTest struct{}

func NewUndeterminablesTest() *UndeterminablesTest { return &UndeterminablesTest{} }

func UndeterminablesTest_parts(jitterStd, spikeProb float64) *sim.LoopTimingModel_Params {
	return sim.NewLoopTimingModel_Params(3, 0.6, 4, 1.2, 4, 1.0, 2, 2.5, 1, 0.5, 1, 0.3, sim.Distribution_normal("jitter", 0, jitterStd, "ms"), spikeProb, sim.Distribution_normal("spike", 20, 5, "ms"))
}

func (u *UndeterminablesTest) LoopTimeIsTheSumOfItsParts() {
	p := UndeterminablesTest_parts(0.5, 0)
	jrt.Assert_assertEquals_double_double_double(3+0.6*4+1.2*4+1.0*2+2.5+0.5, p.MeanMs(), 1e-9)
	m := sim.LoopTimingModel_of(p)
	rng := sim.NewRng(3)
	sum := 0.0
	n := int32(20000)
	for range n {
		l := m.Next(rng)
		jrt.Assert_assertTrue_String_boolean("sense before act before end", l.SenseMs <= l.ActMs && l.ActMs <= l.PeriodMs)
		sum += l.PeriodMs
	}
	jrt.Assert_assertEquals_double_double_double(p.MeanMs(), sum/float64(n), 0.02*p.MeanMs())
	jrt.Assert_assertEquals_double_double_double(p.MeanMs()+2.5, p.WithSensorReads(2).MeanMs(), 1e-9)
	jrt.Assert_assertEquals_double_double_double(p.MeanMs()+0.01*20, UndeterminablesTest_parts(0.5, 0.01).MeanMs(), 1e-9)
}

func (u *UndeterminablesTest) SlowLoopsTurnWorse() {
	dp := PhysicsTest_drive(0.9, 0.04, 0.8)
	bat := func() *sim.Battery {
		return sim.NewBattery(sim.MeasuredPlant_get("db.battery.open_circuit_v"), sim.MeasuredPlant_get("db.battery.internal_resistance_ohm"), 0)
	}
	tol := jrt.Math_toRadians(1)
	g := sim.LoopControlSim_tune(dp, bat, 0.8, true, jrt.Math_PI/2, tol, 200, sim.NewRng(1))
	fast := sim.LoopControlSim_step(dp, bat, 0.8, sim.LoopTimingModel_synthetic(3, 0.5, 0.3, 0.3), g.Kp, g.Kd, 200, true, jrt.Math_PI/2, tol, 2.5, sim.NewRng(1))
	slow := sim.LoopControlSim_step(dp, bat, 0.8, sim.LoopTimingModel_synthetic(45, 8, 0.3, 0.3), g.Kp, g.Kd, 200, true, jrt.Math_PI/2, tol, 2.5, sim.NewRng(1))
	jrt.Assert_assertTrue_String_boolean("fast loop settles", jrt.Double_isFinite(fast.SettleS))
	jrt.Assert_assertTrue_String_boolean("slow loop overshoots more: "+jrt.Str_double(fast.Overshoot)+" vs "+jrt.Str_double(slow.Overshoot), slow.Overshoot > fast.Overshoot)
	slowSettle := 2.5
	if jrt.Double_isFinite(slow.SettleS) {
		slowSettle = slow.SettleS
	}
	jrt.Assert_assertTrue_String_boolean("slow loop settles later: "+jrt.Str_double(fast.SettleS)+" vs "+jrt.Str_double(slowSettle), slowSettle > fast.SettleS)
}

func (u *UndeterminablesTest) ArcIntegrationBeatsStraightSteps() {
	m := sim.LoopTimingModel_synthetic(30, 5, 0.3, 0.3)
	straight := sim.LoopControlSim_odometryErrorPerM(m, false, 8, sim.NewRng(2))
	arc := sim.LoopControlSim_odometryErrorPerM(m, true, 8, sim.NewRng(2))
	jrt.Assert_assertTrue_String_boolean("arc "+jrt.Str_double(arc)+" < straight "+jrt.Str_double(straight), arc < straight)
	fine := sim.LoopControlSim_odometryErrorPerM(sim.LoopTimingModel_synthetic(2, 0, 0.3, 0.3), false, 8, sim.NewRng(2))
	jrt.Assert_assertTrue_String_boolean("short loops integrate better: "+jrt.Str_double(fine)+" vs "+jrt.Str_double(straight), fine < straight)
}

func (u *UndeterminablesTest) InternalArcReleasesTheCapacitorEnergy() {
	cf, ce, cfe := 60e-12, 30e-12, 300e-12
	r := sim.NewRobotCharge(cf, ce, cfe)
	r.AddFrame(500e-9)
	dv := r.VElec(0) - r.VFrame(0)
	ceq := cfe + cf*ce/(cf+ce)
	e := r.EqualizeInternal(0)
	jrt.Assert_assertEquals_double_double_double(0.5*ceq*dv*dv, e, 1e-12*math.Abs(e)+1e-15)
	jrt.Assert_assertEquals_double_double_double(0, r.VElec(0)-r.VFrame(0), 1e-6)
	jrt.Assert_assertEquals_double_double_double(500e-9, r.QFrame()+r.QElec(), 1e-18)
	jrt.Assert_assertEquals_double_double_double(3.333333333333333e-13*100*100, sim.Electrostatics_contactEnergy(1e-12, 2e-12, 100), 1e-20)
}

func (u *UndeterminablesTest) StrapBleedsTheElectronicsToFrameDifference() {
	strap := sim.NewRobotCharge(60e-12, 30e-12, 300e-12)
	none := sim.NewRobotCharge(60e-12, 30e-12, 300e-12)
	strap.AddFrame(500e-9)
	none.AddFrame(500e-9)
	for range 10 {
		strap.Step(0.001, 0, 0, 1.0/470)
		none.Step(0.001, 0, 0, 1e-12)
	}
	jrt.Assert_assertTrue_boolean(math.Abs(strap.VElec(0)-strap.VFrame(0)) < 1)
	jrt.Assert_assertTrue_boolean(math.Abs(none.VElec(0)-none.VFrame(0)) > 100)
	leak := sim.NewRobotCharge(100e-12, 30e-12, 300e-12)
	leak.AddFrame(1e-6)
	v0 := leak.VFrame(0)
	g := 1e-10
	cTotal := 1 / leak.FrameElastance()
	tau := cTotal / g
	steps := int32(1000)
	for range steps {
		leak.Step(tau/float64(steps), 0, g, 1e-12)
	}
	jrt.Assert_assertEquals_double_double_double(jrt.Math_exp(-1), leak.VFrame(0)/v0, 0.01)
}

func (u *UndeterminablesTest) FrameCapacitanceIsPlausible() {
	c := sim.Electrostatics_robotCapacitance(0.43, 0.43, 0.03, 0.5, 0.016, 1.4) * 1e12
	jrt.Assert_assertTrue_String_boolean("pF "+jrt.Str_double(c), c > 20 && c < 200)
	f := sim.Electrostatics_inducedFraction(0.03, 0.016, 1.4)
	jrt.Assert_assertTrue_boolean(f > 0 && f < 1)
	jrt.Assert_assertTrue_boolean(sim.Electrostatics_resistanceFactor(20, 1) > sim.Electrostatics_resistanceFactor(50, 1))
	jrt.Assert_assertTrue_boolean(sim.Electrostatics_generationFactor(20, 15) > sim.Electrostatics_generationFactor(50, 15))
}

func (u *UndeterminablesTest) HumidityDrainsTheCharge() {
	dp := PhysicsTest_drive(0.9, 0.04, 0.8)
	b := sim.NewMatchDriver_Behaviour()
	b.AutoS = 10
	b.TransitionS = 2
	b.TeleopS = 30
	tr := sim.MatchDriver_simulate(dp, sim.NewBattery(sim.MeasuredPlant_get("db.battery.open_circuit_v"), sim.MeasuredPlant_get("db.battery.internal_resistance_ohm"), 0.6), 0.8, nil, b, sim.NewRng(4))
	jrt.Assert_assertTrue_String_boolean("drove somewhere: "+jrt.Str_double(tr.DistanceM), tr.DistanceM > 5)
	p := sim.NewChargeSim_Params()
	p.AutoS = b.AutoS
	p.TransitionS = b.TransitionS
	p.TeleopS = b.TeleopS
	v := p.WithRh(15)
	v2 := sim.NewChargeSim_Field(p.FieldSize)
	dry := sim.ChargeSim_runMatch(v, tr, v2, sim.NewRng(5), false).MaxAbsKv
	v3 := p.WithRh(60)
	v4 := sim.NewChargeSim_Field(p.FieldSize)
	humid := sim.ChargeSim_runMatch(v3, tr, v4, sim.NewRng(5), false).MaxAbsKv
	jrt.Assert_assertTrue_String_boolean("dry "+jrt.Str_double(dry)+" kV > humid "+jrt.Str_double(humid)+" kV", dry > 3*humid)
	jrt.Assert_assertTrue_String_boolean("corona caps it: "+jrt.Str_double(dry), dry < p.CoronaV/1000*1.3)
}

func (u *UndeterminablesTest) BrownoutsAndFragility() {
	v := make([]float32, 100)
	jrt.Arrays_fill_floatArray_float(v, float32(12.0))
	for i := int32(10); i < 13; i++ {
		v[i] = float32(6.5)
	}
	v[50] = float32(6.5)
	b := sim.Disconnects_brownouts(v, 0.001, 7, 0.002)
	jrt.Assert_assertEquals_long_long(1, int64(b.Size()))
	jrt.Assert_assertEquals_double_double_double(0.011, b.Get(0).Unbox(), 1e-9)
	jrt.Assert_assertEquals_double_double_double(0.5, sim.Disconnects_fragility(10, 10, 0.6), 1e-6)
	jrt.Assert_assertTrue_boolean(sim.Disconnects_fragility(20, 10, 0.6) > sim.Disconnects_fragility(15, 10, 0.6))
	jrt.Assert_assertEquals_double_double_double(0, sim.Disconnects_fragility(5, jrt.Double_NaN, 0.6), 0)

	hub := sim.NewDisconnects_Mode("control_hub_reboot", true, jrt.Double_NaN, 7, jrt.Double_NaN, jrt.Double_NaN, jrt.Double_NaN, 0, 0, sim.Distribution_normal("out", 20, 0, "s"))
	cur := make([]float32, 100)
	s := sim.NewDisconnects_Stress(0.1, 0.1, jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64](), v, cur, 0.001, 0.002, 0.004)
	r := sim.Disconnects_evaluate(jrt.Collections_singletonList[*sim.Disconnects_Mode](hub), s, 0.6, sim.NewRng(1))
	jrt.Assert_assertEquals_double_double_double(1, r.AtLeastOne[0], 0)
	jrt.Arrays_fill_floatArray_float(v, float32(12.0))
	r = sim.Disconnects_evaluate(jrt.Collections_singletonList[*sim.Disconnects_Mode](hub), s, 0.6, sim.NewRng(1))
	jrt.Assert_assertEquals_double_double_double(0, r.AtLeastOne[0], 0)
	jrt.Assert_assertEquals_double_double_double(0, r.DowntimeS, 0)
}

func (u *UndeterminablesTest) SlippingWheelsSpinUpUntilTractionHoldsAndDrawLessCurrent() {
	mu := 0.5
	d := sim.NewMecanumDrive(PhysicsTest_drive(mu, 0, 0.8))
	d.Reset(0, 0, 0)
	d.Drive(1, 0, 0)
	d.Step(0.001, sim.NewBattery(12, 0, 0), 0)
	jrt.Assert_assertTrue_boolean(d.AnySlipping())
	cap_, radius := mu*13*9.80665/4/jrt.Math_sqrt(2), 0.052
	omega := d.WheelSlip(sim.MecanumDrive_FL) / radius
	m := sim.NewDcMotor(PhysicsTest_YJ312)
	m.SetDuty(1)
	jrt.Assert_assertEquals_double_double_double(cap_*radius, m.Torque(m.Current(12, omega), omega), 1e-6)
	jrt.Assert_assertEquals_double_double_double(4*m.Current(12, omega), d.MotorCurrentTotal(), 1e-6)
	jrt.Assert_assertTrue_boolean(d.MotorCurrentTotal() < 0.9*4*PhysicsTest_YJ312.StallCurrentA())
	g := sim.NewMecanumDrive(PhysicsTest_drive(5, 0, 0.8))
	g.Reset(0, 0, 0)
	g.Drive(1, 0, 0)
	g.Step(0.001, sim.NewBattery(12, 0, 0), 0)
	jrt.Assert_assertTrue_boolean(!g.AnySlipping())
	jrt.Assert_assertEquals_double_double_double(0, g.SlipSpeedMean(), 0)
}

func (u *UndeterminablesTest) EveryCoulombIsAccountedFor() {
	dp := PhysicsTest_drive(0.9, 0.04, 0.8)
	b := sim.NewMatchDriver_Behaviour()
	b.AutoS = 10
	b.TransitionS = 2
	b.TeleopS = 40
	b.WallHitsPerMatch = 8
	b.RobotContactsPerMatch = 6
	b.MetalContactsPerMatch = 4
	tr := sim.MatchDriver_simulate(dp, sim.NewBattery(sim.MeasuredPlant_get("db.battery.open_circuit_v"), sim.MeasuredPlant_get("db.battery.internal_resistance_ohm"), 0.6), 0.8, nil, b, sim.NewRng(9))
	jrt.Assert_assertTrue_String_boolean("pushing walls makes the wheels slip: "+jrt.Str_double(tr.SlipM)+" m", tr.SlipM > 0)
	p := sim.NewChargeSim_Params()
	p.AutoS = b.AutoS
	p.TransitionS = b.TransitionS
	p.TeleopS = b.TeleopS
	p.CMetal = 100e-12
	p.TileRhoS40 = 1e12
	p.WallHitsPerMatch = b.WallHitsPerMatch
	p.RobotContactsPerMatch = b.RobotContactsPerMatch
	p.MetalContactsPerMatch = b.MetalContactsPerMatch
	for _, rh := range []float64{15, 45} {
		field := sim.NewChargeSim_Field(p.FieldSize)
		r := sim.ChargeSim_runMatch(p.WithRh(rh), tr, field, sim.NewRng(10), false)
		jrt.Assert_assertTrue_boolean(r.GlobalTurnoverC > 0)
		jrt.Assert_assertEquals_String_double_double_double("robot ledger at "+jrt.Str_double(rh)+"%", 0, r.Ledger.Residual(), 1e-9*r.GlobalTurnoverC)
		jrt.Assert_assertEquals_String_double_double_double("whole field at "+jrt.Str_double(rh)+"%", 0, r.GlobalResidualC, 1e-9*r.GlobalTurnoverC)
		jrt.Assert_assertTrue_String_boolean("slip charged the robot", r.Ledger.C[sim.ChargeSim_Ledger_SLIP] > 0)
		jrt.Assert_assertTrue_String_boolean("the floor drained some", r.Ledger.C[sim.ChargeSim_Ledger_FLOOR] < 0)
	}
}

func (u *UndeterminablesTest) TileChargeCreepsSidewaysWithoutBeingLost() {
	g := sim.NewTileChargeGrid(3.6576, 24)
	g.Deposit(0.1, 0.1, 1e-6)
	g.Deposit(5, 5, -2e-7)
	jrt.Assert_assertEquals_double_double_double(8e-7, g.Total(), 1e-18)
	g.Diffuse(1e-3, 60, 100000)
	jrt.Assert_assertEquals_double_double_double(8e-7, g.Total(), 1e-18)
	jrt.Assert_assertTrue_String_boolean("spread out", g.MaxAbsCell() < 0.5e-6)
	g.Diffuse(10, 1e4, 100)
	jrt.Assert_assertEquals_double_double_double(1.3888888888888888e-9, g.MaxAbsCell(), 1e-15)
}

func (u *UndeterminablesTest) ShortPulsesSlipBetweenReads() {
	steady := make([]float64, 1000)
	jrt.Arrays_fill_doubleArray_double(steady, 10)
	jrt.Assert_assertEquals_double_double_double(0.6, sim.LoopTimingScenario_missedEventProb(steady, 4), 1e-12)
	jrt.Assert_assertEquals_double_double_double(0, sim.LoopTimingScenario_missedEventProb(steady, 10), 1e-12)
	jrt.Assert_assertEquals_double_double_double(5, sim.LoopTimingScenario_timerOvershootMs(steady), 1e-12)
	m := sim.LoopTimingModel_synthetic(12, 6, 0.3, 0.3)
	rng := sim.NewRng(4)
	periods := m.SamplePeriods(rng, 200000)
	w := 5.0
	reads := make([]float64, len(periods)+1)
	for i := range periods {
		reads[i+1] = reads[i] + periods[i]
	}
	missed, n := int32(0), int32(200000)
	r2 := sim.NewRng(5)
	for range n {
		s := r2.Uniform_double_double(0, reads[len(reads)-1]-100)
		i := jrt.Arrays_binarySearch(reads, s)
		next := either(i >= 0, i, -i-1)
		if reads[next] > s+w {
			missed++
		}
	}
	jrt.Assert_assertEquals_double_double_double(sim.LoopTimingScenario_missedEventProb(periods, w), float64(missed)/float64(n), 0.006)
	jrt.Assert_assertTrue_boolean(sim.LoopTimingScenario_timerOvershootMs(periods) > 6)
	pulse := sim.LoopTimingScenario_minReliablePulseMs(periods, 0.01)
	jrt.Assert_assertEquals_double_double_double(0.01, sim.LoopTimingScenario_missedEventProb(periods, pulse), 1e-4)
}

func runUndeterminablesTest(t *testing.T, name string, test func(*UndeterminablesTest)) {
	t.Helper()
	jrt.RunTest(t, "UndeterminablesTest."+name, func(r *jrt.TestRun) {
		c := NewUndeterminablesTest()
		r.Test(func() { test(c) })
	})
}

func TestUndeterminablesTest_strapBleedsTheElectronicsToFrameDifference(t *testing.T) {
	runUndeterminablesTest(t, "strapBleedsTheElectronicsToFrameDifference", (*UndeterminablesTest).StrapBleedsTheElectronicsToFrameDifference)
}

func TestUndeterminablesTest_everyCoulombIsAccountedFor(t *testing.T) {
	runUndeterminablesTest(t, "everyCoulombIsAccountedFor", (*UndeterminablesTest).EveryCoulombIsAccountedFor)
}

func TestUndeterminablesTest_internalArcReleasesTheCapacitorEnergy(t *testing.T) {
	runUndeterminablesTest(t, "internalArcReleasesTheCapacitorEnergy", (*UndeterminablesTest).InternalArcReleasesTheCapacitorEnergy)
}

func TestUndeterminablesTest_loopTimeIsTheSumOfItsParts(t *testing.T) {
	runUndeterminablesTest(t, "loopTimeIsTheSumOfItsParts", (*UndeterminablesTest).LoopTimeIsTheSumOfItsParts)
}

func TestUndeterminablesTest_humidityDrainsTheCharge(t *testing.T) {
	runUndeterminablesTest(t, "humidityDrainsTheCharge", (*UndeterminablesTest).HumidityDrainsTheCharge)
}

func TestUndeterminablesTest_slowLoopsTurnWorse(t *testing.T) {
	runUndeterminablesTest(t, "slowLoopsTurnWorse", (*UndeterminablesTest).SlowLoopsTurnWorse)
}

func TestUndeterminablesTest_arcIntegrationBeatsStraightSteps(t *testing.T) {
	runUndeterminablesTest(t, "arcIntegrationBeatsStraightSteps", (*UndeterminablesTest).ArcIntegrationBeatsStraightSteps)
}

func TestUndeterminablesTest_shortPulsesSlipBetweenReads(t *testing.T) {
	runUndeterminablesTest(t, "shortPulsesSlipBetweenReads", (*UndeterminablesTest).ShortPulsesSlipBetweenReads)
}

func TestUndeterminablesTest_slippingWheelsSpinUpUntilTractionHoldsAndDrawLessCurrent(t *testing.T) {
	runUndeterminablesTest(t, "slippingWheelsSpinUpUntilTractionHoldsAndDrawLessCurrent", (*UndeterminablesTest).SlippingWheelsSpinUpUntilTractionHoldsAndDrawLessCurrent)
}

func TestUndeterminablesTest_brownoutsAndFragility(t *testing.T) {
	runUndeterminablesTest(t, "brownoutsAndFragility", (*UndeterminablesTest).BrownoutsAndFragility)
}

func TestUndeterminablesTest_frameCapacitanceIsPlausible(t *testing.T) {
	runUndeterminablesTest(t, "frameCapacitanceIsPlausible", (*UndeterminablesTest).FrameCapacitanceIsPlausible)
}

func TestUndeterminablesTest_tileChargeCreepsSidewaysWithoutBeingLost(t *testing.T) {
	runUndeterminablesTest(t, "tileChargeCreepsSidewaysWithoutBeingLost", (*UndeterminablesTest).TileChargeCreepsSidewaysWithoutBeingLost)
}
