package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

type IntakeEncoderCheckTest struct{}

func NewIntakeEncoderCheckTest() *IntakeEncoderCheckTest { return &IntakeEncoderCheckTest{} }

func (i *IntakeEncoderCheckTest) ReadsZeroWhilePushedFullIsDead() {
	c := robot.NewIntakeEncoderCheck(0.4, 0.5)
	dead := false
	for t := 0.0; t < 0.45; t += 0.04 {
		dead = c.Update(t, 1.0, 0)
	}
	jrt.Assert_assertFalse_String_boolean("dead before 0.5 s", dead)
	for t := 0.45; t < 0.6; t += 0.04 {
		dead = c.Update(t, 1.0, 0)
	}
	jrt.Assert_assertTrue_String_boolean("2028-06-10: leftintake read 0 at power 1", dead)
	jrt.Assert_assertTrue_String_boolean("latches", c.Update(1.0, 1.0, 2300))
}

func (i *IntakeEncoderCheckTest) CountingOrIdleIsNotDead() {
	c := robot.NewIntakeEncoderCheck(0.4, 0.5)
	for t := 0.0; t < 5; t += 0.04 {
		jrt.Assert_assertFalse_boolean(c.Update(t, 1.0, 2100+50*jrt.Math_sin(t)))
	}
	for t := 5.0; t < 10; t += 0.04 {
		jrt.Assert_assertFalse_String_boolean("stopped, not pushed", c.Update(t, 0.1, 0))
	}
	for t := 10.0; t < 15; t += 0.04 {
		jrt.Assert_assertFalse_String_boolean("short stalls reset", c.Update(t, 1.0, float64(either[int32](jrt.D2I(t/0.04)%10 == 0, 300, 0))))
	}
}

func runIntakeEncoderCheckTest(t *testing.T, name string, test func(*IntakeEncoderCheckTest)) {
	t.Helper()
	jrt.RunTest(t, "IntakeEncoderCheckTest."+name, func(r *jrt.TestRun) {
		c := NewIntakeEncoderCheckTest()
		r.Test(func() { test(c) })
	})
}

func TestIntakeEncoderCheckTest_countingOrIdleIsNotDead(t *testing.T) {
	runIntakeEncoderCheckTest(t, "countingOrIdleIsNotDead", (*IntakeEncoderCheckTest).CountingOrIdleIsNotDead)
}

func TestIntakeEncoderCheckTest_readsZeroWhilePushedFullIsDead(t *testing.T) {
	runIntakeEncoderCheckTest(t, "readsZeroWhilePushedFullIsDead", (*IntakeEncoderCheckTest).ReadsZeroWhilePushedFullIsDead)
}
