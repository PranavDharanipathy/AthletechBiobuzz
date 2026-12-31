package safetylint

import (
	"slices"
	"testing"
)

func TestFindings(t *testing.T) {
	const m1 = ": use a tolerance, or mark `//exact ok: why` (MISTAKES.md M1)"
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"M1", "a\nif (position == lastPosition) {", []string{"A.java:2: exact == on a sensor value (position == lastPosition)" + m1}},
		{"M1 call", "if (motorSpeed != wheel.speed()) x = rawTicks == old;", []string{"A.java:1: exact != on a sensor value (motorSpeed != wheel.speed())" + m1, "A.java:1: exact == on a sensor value (rawTicks == old)" + m1}},
		{"said why", "if (position == lastPosition) { //exact ok: counts", nil},
		{"NaN", "if (volts != volts) {", nil},
		{"null", "if (encoder == null) {", nil},
		{"a constant", "if (speed == MAX_SPEED) {", nil},
		{"a number", "if (speed == 0) {", nil},
		{"commented", "//if (speed == old) {", nil},
		{"in a string", `log("speed == old");`, nil},
		{"M10", "x\ny\nRobotRecording.intakeMotor(recorder,\n   intake);", []string{"A.java:3: records IntakeMotor intake but never calls intake.update(), its only encoder read: it logs 0 (MISTAKES.md M10)"}},
		{"M10 read", "RobotRecording.intakeMotor(r, intake); intake.update();", nil},
		{"M10 handed over", "x = new Intake(motor, y); RobotRecording.intakeMotor(r, motor);", nil},
		{"M10 the subsystem's", "RobotRecording.intakeMotor(r, intake.motor);", nil},
		{"M10 said who", "RobotRecording.intakeMotor(r, m); //read by: Load", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Findings([]Source{{"A.java", c.src}}); !slices.Equal(got, c.want) {
				t.Errorf("got %q\nwant %q", got, c.want)
			}
		})
	}
	both := Findings([]Source{{"A.java", "RobotRecording.intakeMotor(r, m);"}, {"B.java", "speed == old"}})
	if len(both) != 2 || both[0][:6] != "B.java" {
		t.Errorf("M1 comes before M10: %q", both)
	}
}
