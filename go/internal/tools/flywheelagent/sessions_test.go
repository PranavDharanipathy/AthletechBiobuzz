package flywheelagent

import (
	"maps"
	"strings"
	"testing"
)

var (
	wheel = map[string]string{"shooter": "two_motor_1_2", "kind": "wheel", "valid": "true", "accel_per_volt": "112.5", "kv": "0.0021", "ks": "0.55", "friction_f0": "0", "friction_f1": "1.25",
		"friction_f2": "0.6", "softness": "1.2", "kp_far": "0.14", "kp_close": "0.093", "kd": "0.00036"}
	shots = map[string]string{"shooter": "two_motor_1_2", "kind": "shots", "valid": "true", "distances": "33, 45,66.5", "velocities": "1400.4,1500,2300"}
)

func TestProblem(t *testing.T) {
	const gone = "(gone)"
	for _, c := range []struct {
		from           map[string]string
		key, val, want string
	}{
		{wheel, "x", "", ""},
		{shots, "x", "", ""},
		{wheel, "ignored", "true", "an IGNORED file is in its folder"},
		{wheel, "ignored", "", "an IGNORED file is in its folder"},
		{wheel, "shooter", gone, "old shooter (shooter=not written, this robot is two_motor_1_2)"},
		{wheel, "valid", "false", "valid=false: no reason written"},
		{wheel, "valid", gone, "valid=None: no reason written"},
		{wheel, "kind", "other", "unknown kind=other"},
		{wheel, "kd", gone, "missing or unreadable key 'kd'"},
		{wheel, "kv", "fast", "missing or unreadable key could not convert string to float: 'fast'"},
		{wheel, "kv", "nan", "impossible numbers: kv=nan"},
		{wheel, "kp_far", "0", "impossible numbers: kp_far=0"},
		{wheel, "accel_per_volt", "900", "impossible numbers: accel_per_volt=900"},
		{shots, "velocities", gone, "missing or unreadable key 'velocities'"},
		{shots, "distances", "33,45", "the table is broken: 2 distances, 3 speeds, distances must rise"},
		{shots, "distances", "33,66,45", "the table is broken: 3 distances, 3 speeds, distances must rise"},
		{shots, "velocities", "1400,1500,2301", "the table has speeds outside 800..2300 ticks/s"},
		{shots, "velocities", "1400,nan,1500", "the table has speeds outside 800..2300 ticks/s"},
	} {
		r := maps.Clone(c.from)
		r[c.key] = c.val
		if c.val == gone {
			delete(r, c.key)
		}
		if got := (&session{r: r}).problem(); got != c.want {
			t.Errorf("%s=%s: %q, not %q", c.key, c.val, got, c.want)
		}
	}
	if got := (&session{}).problem(); !strings.HasPrefix(got, "no result.properties") {
		t.Error(got)
	}
}
