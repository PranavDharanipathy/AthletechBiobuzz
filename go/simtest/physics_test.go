package simtest

import (
	"testing"

	"biobuzz/jrt"
	"biobuzz/sim"
)

type PhysicsTest struct{}

func NewPhysicsTest() *PhysicsTest { return &PhysicsTest{} }

var PhysicsTest_YJ312 = sim.MotorSpec_fromRpm(24.3*sim.Physics_KG_CM_TO_NM, 9.2, 312, 0.25, 12)

func (pt *PhysicsTest) MotorReproducesItsDatasheet() {
	m := sim.NewDcMotor(PhysicsTest_YJ312)
	m.SetDuty(1)
	stallI := m.Current(12, 0)
	jrt.Assert_assertEquals_double_double_double(9.2, stallI, 1e-9)
	jrt.Assert_assertEquals_double_double_double(PhysicsTest_YJ312.StallTorqueNm(), m.Torque(stallI, 0), 1e-9)
	free := PhysicsTest_YJ312.FreeSpeedRadPerSec()
	freeI := m.Current(12, free)
	jrt.Assert_assertEquals_double_double_double(0.25, freeI, 1e-9)
	jrt.Assert_assertEquals_double_double_double(0, m.Torque(freeI, free), 1e-9)
}

func (pt *PhysicsTest) MotorBrakeFloatAndCurrentLimit() {
	m := sim.NewDcMotor(PhysicsTest_YJ312)
	m.SetDuty(0)
	m.SetBrake(true)
	jrt.Assert_assertTrue_String_boolean("brake opposes motion", m.Current(12, 10) < 0)
	m.SetBrake(false)
	jrt.Assert_assertEquals_double_double_double(0, m.Current(12, 10), 0)
	m.SetDuty(1)
	m.SetCurrentLimit(4)
	jrt.Assert_assertEquals_double_double_double(4, m.Current(12, 0), 1e-12)
	jrt.Assert_assertEquals_double_double_double(4, m.BatteryCurrent(4), 1e-12)
}

func (pt *PhysicsTest) BatterySagsByIR() {
	b := sim.NewBattery(13, 0.1, 0)
	jrt.Assert_assertEquals_double_double_double(12, b.Solve(func(v float64) float64 { return 10 }), 1e-6)
	jrt.Assert_assertEquals_double_double_double(12.38095238095238, b.Solve(func(v float64) float64 { return v / 2 }), 1e-6)
}

func (pt *PhysicsTest) VacuumRangeMatchesFormula() {
	tiny := sim.NewProjectile_Ball("dot", 0.05, 0.0002, 0, 0)
	far := sim.Aperture_circleFacingUp("far", sim.NewVec3(1000, 0, -5), 0.1)
	v, a := 6.0, jrt.Math_toRadians(45)
	r := sim.Projectile_fly_Ball_Vec3_Vec3_Aperture_double_double_double(tiny, sim.NewVec3(0, 0, 0.0002), sim.NewVec3(v*jrt.Math_cos(a), 0, v*jrt.Math_sin(a)), far, sim.Physics_AIR_DENSITY, 0.0005, 5)
	jrt.Assert_assertEquals_double_double_double(v*v/sim.Physics_G, r.EndPoint().X(), 0.01)
}

func (pt *PhysicsTest) DragShortensTheShot() {
	far := sim.Aperture_circleFacingUp("far", sim.NewVec3(1000, 0, 0.5), 0.1)
	v0 := sim.NewVec3(5, 0, 5)
	vac := sim.Projectile_fly_Ball_Vec3_Vec3_Aperture(sim.NewProjectile_Ball("b", 0.02, 0.07, 0, 0), sim.NewVec3(0, 0, 0.3), v0, far).EndPoint().X()
	air := sim.Projectile_fly_Ball_Vec3_Vec3_Aperture(sim.NewProjectile_Ball("b", 0.02, 0.07, 0.5, 0), sim.NewVec3(0, 0, 0.3), v0, far).EndPoint().X()
	jrt.Assert_assertTrue_String_boolean("drag should shorten "+jrt.Str_double(vac)+" -> "+jrt.Str_double(air), air < vac*0.97)
}

func (pt *PhysicsTest) BallDroppedIntoAnOpeningScoresAndOneBesideItMisses() {
	b := sim.NewProjectile_Ball("b", 0.02, 0.07, 0.5, 0)
	up := sim.Aperture_oriented("cell", sim.NewVec3(0, 0, 1), 0, 0, 0.5, 0.35, false)
	jrt.Assert_assertTrue_boolean(sim.Projectile_fly_Ball_Vec3_Vec3_Aperture(b, sim.NewVec3(0, 0, 2), sim.NewVec3(0.01, 0, 0), up).Made())
	jrt.Assert_assertTrue_boolean(!sim.Projectile_fly_Ball_Vec3_Vec3_Aperture(b, sim.NewVec3(0.4, 0, 2), sim.NewVec3(0.01, 0, 0), up).Made())
	wall := sim.Aperture_oriented("wall", sim.NewVec3(0, 0, 1), 0, jrt.Math_PI/2, 0.5, 0.35, false)
	r := sim.Projectile_fly_Ball_Vec3_Vec3_Aperture(b, sim.NewVec3(2, 0, 1), sim.NewVec3(-12, 0, 0.5), wall)
	jrt.Assert_assertTrue_String_boolean("outcome "+jrt.Str_Object(r.Outcome()), r.Made())
}

func (pt *PhysicsTest) BallComingUpThroughAnOpeningDoesNotScore() {
	b := sim.NewProjectile_Ball("b", 0.02, 0.07, 0.5, 0)
	up := sim.Aperture_oriented("cell", sim.NewVec3(0, 0, 1), 0, 0, 0.5, 0.35, false)
	r := sim.Projectile_fly_Ball_Vec3_Vec3_Aperture(b, sim.NewVec3(0, 0, 0.5), sim.NewVec3(0.01, 0, 5), up)
	jrt.Assert_assertTrue_String_boolean("hits the underside: "+jrt.Str_Object(r.Outcome()), !r.Made() && r.Outcome() == sim.Projectile_Outcome_SHORT)
}

func PhysicsTest_drive(mu, crr, eta float64) *sim.MecanumDrive_Params {
	return sim.NewMecanumDrive_Params(13, 0.4, 0.052, 0.36, 0.30, 1, PhysicsTest_YJ312, mu, eta, crr, 0, 1, true)
}

func PhysicsTest_run(d *sim.MecanumDrive, b *sim.Battery, seconds, f, s, t float64) float64 {
	for time := 0.0; time < seconds; time += 0.001 {
		d.Drive(f, s, t)
		d.Step(0.001, b, 0)
	}
	return d.Speed()
}

func (pt *PhysicsTest) MecanumTopSpeedsAndTractionLimit() {
	d := sim.NewMecanumDrive(PhysicsTest_drive(5, 0, 0.8))
	d.Reset(0, 0, 0)
	top := PhysicsTest_run(d, sim.NewBattery(12, 0, 0), 3, 1, 0, 0)
	jrt.Assert_assertEquals_double_double_double(PhysicsTest_drive(5, 0, 0.8).TheoreticalTopSpeed(), top, 0.005*top)
	s := sim.NewMecanumDrive(PhysicsTest_drive(5, 0, 0.8))
	s.Reset(0, 0, 0)
	PhysicsTest_run(s, sim.NewBattery(12, 0, 0), 3, 0, 1, 0)
	jrt.Assert_assertEquals_double_double_double(0.8*top, s.LeftSpeed(), 0.01*top)
	jrt.Assert_assertEquals_double_double_double(0, s.ForwardSpeed(), 1e-6)
	t := sim.NewMecanumDrive(PhysicsTest_drive(0.5, 0, 0.8))
	t.Reset(0, 0, 0)
	t.Drive(1, 0, 0)
	t.Step(0.001, sim.NewBattery(12, 0, 0), 0)
	jrt.Assert_assertEquals_double_double_double(0.5*sim.Physics_G/jrt.Math_sqrt(2), t.ForwardSpeed()/0.001, 0.01)
	r := sim.NewMecanumDrive(PhysicsTest_drive(5, 0.04, 0.8))
	r.Reset(0, 0, 0)
	PhysicsTest_run(r, sim.NewBattery(12, 0, 0), 1, 0, 0, 1)
	jrt.Assert_assertEquals_double_double_double(0, jrt.Math_hypot(r.X(), r.Y()), 1e-9)
	jrt.Assert_assertTrue_boolean(r.Omega() > 1)
}

func (pt *PhysicsTest) LowerBatteryMeansSlowerRobot() {
	a := sim.NewMecanumDrive(PhysicsTest_drive(0.9, 0.04, 0.8))
	b := sim.NewMecanumDrive(PhysicsTest_drive(0.9, 0.04, 0.8))
	a.Reset(0, 0, 0)
	b.Reset(0, 0, 0)
	jrt.Assert_assertTrue_boolean(PhysicsTest_run(a, sim.NewBattery(13.5, 0.08, 0), 3, 1, 0, 0) > PhysicsTest_run(b, sim.NewBattery(11.8, 0.08, 0), 3, 1, 0, 0)*1.1)
}

func (pt *PhysicsTest) FlywheelSpinsUpAndShotEnergyBalances() {
	bare := sim.MotorSpec_fromRpm(0.144, 9.2, 6000, 0.25, 12)
	p := sim.NewFlywheel_Params(0.0012, 0.048, 1, 2, bare, 0.005, 0.002, false)
	f := sim.NewFlywheel(p)
	f.SetTargetRpm(4000)
	b := sim.NewBattery(13, 0.05, 0)
	for range 6000 {
		f.Step(0.001, b, 0)
	}
	jrt.Assert_assertEquals_double_double_double(4000, f.Rpm(), 60)
	w0 := sim.Physics_rpmToRadPerSec(f.Rpm())
	v := f.Fire(0.02, 0.5, 1.6)
	w1 := sim.Physics_rpmToRadPerSec(f.Rpm())
	lostKe := 0.5 * 0.0012 * (w0*w0 - w1*w1)
	jrt.Assert_assertEquals_double_double_double(1.6*0.5*0.02*v*v, lostKe, 1e-9)
	jrt.Assert_assertTrue_boolean(v > 0.45*w1*0.048 && v < 0.5*w0*0.048+1e-9)
}

func (pt *PhysicsTest) TurretTrapezoid() {
	t := sim.NewTurret(360, 1800, 0.1, 270)
	jrt.Assert_assertEquals_double_double_double(0.7999999999999999, t.TimeToTurn(180), 1e-9)
	jrt.Assert_assertEquals_double_double_double(2*jrt.Math_sqrt(10.0/1800)+0.1, t.TimeToTurn(10), 1e-9)
}

func runPhysicsTest(t *testing.T, name string, test func(*PhysicsTest)) {
	t.Helper()
	jrt.RunTest(t, "PhysicsTest."+name, func(r *jrt.TestRun) {
		c := NewPhysicsTest()
		r.Test(func() { test(c) })
	})
}

func TestPhysicsTest_mecanumTopSpeedsAndTractionLimit(t *testing.T) {
	runPhysicsTest(t, "mecanumTopSpeedsAndTractionLimit", (*PhysicsTest).MecanumTopSpeedsAndTractionLimit)
}

func TestPhysicsTest_batterySagsByIR(t *testing.T) {
	runPhysicsTest(t, "batterySagsByIR", (*PhysicsTest).BatterySagsByIR)
}

func TestPhysicsTest_lowerBatteryMeansSlowerRobot(t *testing.T) {
	runPhysicsTest(t, "lowerBatteryMeansSlowerRobot", (*PhysicsTest).LowerBatteryMeansSlowerRobot)
}

func TestPhysicsTest_ballComingUpThroughAnOpeningDoesNotScore(t *testing.T) {
	runPhysicsTest(t, "ballComingUpThroughAnOpeningDoesNotScore", (*PhysicsTest).BallComingUpThroughAnOpeningDoesNotScore)
}

func TestPhysicsTest_turretTrapezoid(t *testing.T) {
	runPhysicsTest(t, "turretTrapezoid", (*PhysicsTest).TurretTrapezoid)
}

func TestPhysicsTest_motorReproducesItsDatasheet(t *testing.T) {
	runPhysicsTest(t, "motorReproducesItsDatasheet", (*PhysicsTest).MotorReproducesItsDatasheet)
}

func TestPhysicsTest_motorBrakeFloatAndCurrentLimit(t *testing.T) {
	runPhysicsTest(t, "motorBrakeFloatAndCurrentLimit", (*PhysicsTest).MotorBrakeFloatAndCurrentLimit)
}

func TestPhysicsTest_ballDroppedIntoAnOpeningScoresAndOneBesideItMisses(t *testing.T) {
	runPhysicsTest(t, "ballDroppedIntoAnOpeningScoresAndOneBesideItMisses", (*PhysicsTest).BallDroppedIntoAnOpeningScoresAndOneBesideItMisses)
}

func TestPhysicsTest_vacuumRangeMatchesFormula(t *testing.T) {
	runPhysicsTest(t, "vacuumRangeMatchesFormula", (*PhysicsTest).VacuumRangeMatchesFormula)
}

func TestPhysicsTest_dragShortensTheShot(t *testing.T) {
	runPhysicsTest(t, "dragShortensTheShot", (*PhysicsTest).DragShortensTheShot)
}

func TestPhysicsTest_flywheelSpinsUpAndShotEnergyBalances(t *testing.T) {
	runPhysicsTest(t, "flywheelSpinsUpAndShotEnergyBalances", (*PhysicsTest).FlywheelSpinsUpAndShotEnergyBalances)
}
