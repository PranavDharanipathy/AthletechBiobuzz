package matchload

import (
	"reflect"
	"testing"
)

func made(name, seconds string, kv ...string) session {
	s := session{name, map[string]string{"valid": "true", "seconds": seconds}}
	for i := 0; i < len(kv); i += 2 {
		s.r[kv[i]] = kv[i+1]
	}
	return s
}

func TestPooled(t *testing.T) {
	got := pooled([]session{
		made("a", "100", "duty.INTAKE_DUTY", "0.5", "duty.FLYWHEEL_VELOCITY", "-3", "duty.turret_move_seconds", "0.531", "duty.turret_rate_median", "NaN"),
		made("b", "300", "duty.INTAKE_DUTY", "0.7", "duty.INTAKE_CYCLE_SECONDS", "0", "duty.turret_rate_median", "56.9"),
	})
	want := []change{{"INTAKE_DUTY", 0.65}, {"TURRET_MOVE_SECONDS", 0.32}, {"TURRET_RATE_MEDIAN", 72}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v, not %v", got, want)
	}
}

func TestValid(t *testing.T) {
	short := made("a", "59.9")
	bad := made("a", "NaN")
	invalid := made("a", "90")
	invalid.r["valid"] = "false"
	good := made("a", "60")
	if short.valid() || bad.valid() || invalid.valid() || !good.valid() {
		t.Error("60 s of play and valid=true make a session count, nothing else")
	}
}
