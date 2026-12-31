package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

type LoadScheduleTest struct{}

func NewLoadScheduleTest() *LoadScheduleTest { return &LoadScheduleTest{} }

func (l *LoadScheduleTest) StartsAtStartAndStopsOnce() {
	s := robot.NewLoadSchedule()
	jrt.Assert_assertEquals_Object_Object(robot.LoadSchedule_Action_NONE, s.Update(true, 0))
	jrt.Assert_assertFalse_boolean(s.IsRunning())
	jrt.Assert_assertEquals_Object_Object(robot.LoadSchedule_Action_BEGIN, s.Start(true, 1))
	jrt.Assert_assertEquals_Object_Object(robot.LoadSchedule_Action_NONE, s.Update(true, 2))
	jrt.Assert_assertTrue_boolean(s.IsRunning())
	jrt.Assert_assertEquals_Object_Object(robot.LoadSchedule_Action_END, s.Stop())
	jrt.Assert_assertEquals_Object_Object(robot.LoadSchedule_Action_NONE, s.Stop())
	jrt.Assert_assertEquals_Object_Object(robot.LoadSchedule_Action_NONE, s.Update(true, 3))
	jrt.Assert_assertFalse_boolean(s.IsRunning())
}

func (l *LoadScheduleTest) DashboardOffPausesAndOnResumes() {
	s := robot.NewLoadSchedule()
	s.Start(true, 0)
	jrt.Assert_assertEquals_Object_Object(robot.LoadSchedule_Action_END, s.Update(false, 1))
	jrt.Assert_assertEquals_Object_Object(robot.LoadSchedule_Action_NONE, s.Update(false, 2))
	jrt.Assert_assertEquals_Object_Object(robot.LoadSchedule_Action_BEGIN, s.Update(true, 3))
	jrt.Assert_assertTrue_boolean(s.IsRunning())
}

func (l *LoadScheduleTest) DisabledAtStartBeginsWhenEnabled() {
	s := robot.NewLoadSchedule()
	jrt.Assert_assertEquals_Object_Object(robot.LoadSchedule_Action_NONE, s.Start(false, 0))
	jrt.Assert_assertFalse_boolean(s.IsRunning())
	jrt.Assert_assertEquals_Object_Object(robot.LoadSchedule_Action_BEGIN, s.Update(true, 1))
}

func (l *LoadScheduleTest) ToggleStopsAndStarts() {
	s := robot.NewLoadSchedule()
	s.Start(true, 0)
	jrt.Assert_assertEquals_Object_Object(robot.LoadSchedule_Action_END, s.Toggle(true, 1))
	jrt.Assert_assertEquals_Object_Object(robot.LoadSchedule_Action_NONE, s.Update(true, 2))
	jrt.Assert_assertEquals_Object_Object(robot.LoadSchedule_Action_BEGIN, s.Toggle(true, 3))
}

func (l *LoadScheduleTest) IntakeRunsItsShareOfEachCycle() {
	s := robot.NewLoadSchedule()
	jrt.Assert_assertFalse_String_boolean("not running: intake off", s.IntakeOn(0, 0.5, 4))
	s.Start(true, 10)
	var on int32
	for k := range int32(400) {
		if s.IntakeOn(10+float64(k)*0.02, 0.5, 4) {
			on++
		}
	}
	jrt.Assert_assertEquals_float_float_float(200, float32(on), 2)
	jrt.Assert_assertTrue_boolean(s.IntakeOn(10.1, 0.5, 4))
	jrt.Assert_assertFalse_boolean(s.IntakeOn(12.5, 0.5, 4))
	jrt.Assert_assertTrue_boolean(s.IntakeOn(99, 1, 4))
	jrt.Assert_assertFalse_boolean(s.IntakeOn(99, 0, 4))
}

func runLoadScheduleTest(t *testing.T, name string, test func(*LoadScheduleTest)) {
	t.Helper()
	jrt.RunTest(t, "LoadScheduleTest."+name, func(r *jrt.TestRun) {
		c := NewLoadScheduleTest()
		r.Test(func() { test(c) })
	})
}

func TestLoadScheduleTest_intakeRunsItsShareOfEachCycle(t *testing.T) {
	runLoadScheduleTest(t, "intakeRunsItsShareOfEachCycle", (*LoadScheduleTest).IntakeRunsItsShareOfEachCycle)
}

func TestLoadScheduleTest_dashboardOffPausesAndOnResumes(t *testing.T) {
	runLoadScheduleTest(t, "dashboardOffPausesAndOnResumes", (*LoadScheduleTest).DashboardOffPausesAndOnResumes)
}

func TestLoadScheduleTest_startsAtStartAndStopsOnce(t *testing.T) {
	runLoadScheduleTest(t, "startsAtStartAndStopsOnce", (*LoadScheduleTest).StartsAtStartAndStopsOnce)
}

func TestLoadScheduleTest_disabledAtStartBeginsWhenEnabled(t *testing.T) {
	runLoadScheduleTest(t, "disabledAtStartBeginsWhenEnabled", (*LoadScheduleTest).DisabledAtStartBeginsWhenEnabled)
}

func TestLoadScheduleTest_toggleStopsAndStarts(t *testing.T) {
	runLoadScheduleTest(t, "toggleStopsAndStarts", (*LoadScheduleTest).ToggleStopsAndStarts)
}
