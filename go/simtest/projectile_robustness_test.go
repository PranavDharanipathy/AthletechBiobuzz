package simtest

import (
	"testing"

	"biobuzz/jrt"
	"biobuzz/sim"
)

type ProjectileRobustnessTest struct {
	Ball               *sim.Projectile_Ball
	Target             *sim.Aperture
	Position, Velocity *sim.Vec3
}

func NewProjectileRobustnessTest() *ProjectileRobustnessTest {
	return &ProjectileRobustnessTest{
		Ball:     sim.NewProjectile_Ball("pollen", 0.02, 0.071, 0.5, 0.1),
		Target:   sim.Aperture_circleFacingUp("cell", sim.NewVec3(0, 0, 1), 0.5),
		Position: sim.NewVec3(0, 0, 2),
		Velocity: sim.NewVec3(0.1, 0, 0),
	}
}

func (p *ProjectileRobustnessTest) InvalidTimestepsAndBallPropertiesAreRejected() {
	ProjectileRobustnessTest_invalid(func() { p.Fly(jrt.Double_NaN) })
	ProjectileRobustnessTest_invalid(func() { p.Fly(-0.001) })
	ProjectileRobustnessTest_invalid(func() { p.Fly(0) })
	ProjectileRobustnessTest_invalid(func() { sim.NewProjectile_Ball("bad", 0, 0.071, 0.5, 0) })
	ProjectileRobustnessTest_invalid(func() { sim.NewProjectile_Ball("bad", 0.02, jrt.Double_POSITIVE_INFINITY, 0.5, 0) })
	ProjectileRobustnessTest_invalid(func() { sim.NewProjectile_Ball("bad", 0.02, 0.071, -1, 0) })
}

func (p *ProjectileRobustnessTest) TimeoutDoesNotIntegratePastTheRequestedHorizon() {
	far := sim.Aperture_circleFacingUp("far", sim.NewVec3(100, 0, -100), 0.1)
	result := sim.Projectile_fly_Ball_Vec3_Vec3_Aperture_double_double_double(p.Ball, p.Position, p.Velocity, far, 1.2, 0.01, 0.025)
	jrt.Assert_assertEquals_Object_Object(sim.Projectile_Outcome_TIMEOUT, result.Outcome())
	jrt.Assert_assertEquals_double_double_double(0.025, result.TimeS(), 1e-15)
}

func (p *ProjectileRobustnessTest) FlightAllocationDoesNotGrowWithIntegrationSteps() {
	raw := jrt.ManagementFactory_getThreadMXBean()
	jrt.Assume_assumeTrue_boolean(raw != nil)
	bean := raw
	jrt.Assume_assumeTrue_boolean(bean.IsThreadAllocatedMemorySupported())
	bean.SetThreadAllocatedMemoryEnabled(true)
	for range 100 {
		p.Fly(0.01)
		p.Fly(0.001)
	}
	coarse := p.Allocated(bean, 0.01)
	fine := p.Allocated(bean, 0.001)
	jrt.System_out.Println_String("Projectile bytes/flight: dt=0.01 " + jrt.Str_long(coarse) + ", dt=0.001 " + jrt.Str_long(fine))
	jrt.Assert_assertTrue_String_boolean("per-flight allocations should be bounded, coarse="+jrt.Str_long(coarse)+", fine="+jrt.Str_long(fine), float64(fine) <= float64(coarse)*1.5+2048)
}

func (p *ProjectileRobustnessTest) RequestingATraceDoesNotChangeTheFlightSolution() {
	trace := jrt.NewArrayList[*sim.Vec3]()
	plain := p.Fly(0.002)
	traced := sim.Projectile_fly_Ball_Vec3_Vec3_Aperture_double_double_double_List(p.Ball, p.Position, p.Velocity, p.Target, 1.2, 0.002, 4, trace)
	jrt.Assert_assertEquals_Object_Object(plain.Outcome(), traced.Outcome())
	jrt.Assert_assertEquals_double_double_double(plain.TimeS(), traced.TimeS(), 0)
	jrt.Assert_assertEquals_Object_Object(plain.EndPoint(), traced.EndPoint())
	jrt.Assert_assertTrue_boolean(trace.Size() > 100)
	jrt.Assert_assertEquals_Object_Object(p.Position, trace.Get(0))
}

func (p *ProjectileRobustnessTest) Allocated(bean *jrt.ThreadMXBean, dt float64) int64 {
	id := jrt.Thread_currentThread().GetId()
	start := bean.GetThreadAllocatedBytes(id)
	for range 20 {
		jrt.Assert_assertTrue_boolean(p.Fly(dt).Made())
	}
	return (bean.GetThreadAllocatedBytes(id) - start) / 20
}

func (p *ProjectileRobustnessTest) Fly(dt float64) *sim.Projectile_Result {
	return sim.Projectile_fly_Ball_Vec3_Vec3_Aperture_double_double_double(p.Ball, p.Position, p.Velocity, p.Target, 1.2, dt, 4)
}

func ProjectileRobustnessTest_invalid(operation func()) {
	if expected := jrt.Try(func() { operation() }); expected != nil {
		if !expected.Is(jrt.IllegalArgumentException_class) {
			panic(expected)
		}
		return
	}
	jrt.Assert_fail_String("invalid flight input accepted")
}

func runProjectileRobustnessTest(t *testing.T, name string, test func(*ProjectileRobustnessTest)) {
	t.Helper()
	jrt.RunTest(t, "ProjectileRobustnessTest."+name, func(r *jrt.TestRun) {
		c := NewProjectileRobustnessTest()
		r.Test(func() { test(c) })
	})
}

func TestProjectileRobustnessTest_flightAllocationDoesNotGrowWithIntegrationSteps(t *testing.T) {
	runProjectileRobustnessTest(t, "flightAllocationDoesNotGrowWithIntegrationSteps", (*ProjectileRobustnessTest).FlightAllocationDoesNotGrowWithIntegrationSteps)
}

func TestProjectileRobustnessTest_requestingATraceDoesNotChangeTheFlightSolution(t *testing.T) {
	runProjectileRobustnessTest(t, "requestingATraceDoesNotChangeTheFlightSolution", (*ProjectileRobustnessTest).RequestingATraceDoesNotChangeTheFlightSolution)
}

func TestProjectileRobustnessTest_timeoutDoesNotIntegratePastTheRequestedHorizon(t *testing.T) {
	runProjectileRobustnessTest(t, "timeoutDoesNotIntegratePastTheRequestedHorizon", (*ProjectileRobustnessTest).TimeoutDoesNotIntegratePastTheRequestedHorizon)
}

func TestProjectileRobustnessTest_invalidTimestepsAndBallPropertiesAreRejected(t *testing.T) {
	runProjectileRobustnessTest(t, "invalidTimestepsAndBallPropertiesAreRejected", (*ProjectileRobustnessTest).InvalidTimestepsAndBallPropertiesAreRejected)
}
