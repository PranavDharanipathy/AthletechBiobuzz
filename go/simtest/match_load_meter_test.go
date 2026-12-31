package simtest

import (
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

type MatchLoadMeterTest struct{}

func NewMatchLoadMeterTest() *MatchLoadMeterTest { return &MatchLoadMeterTest{} }

const MatchLoadMeterTest_LOOP float64 = 0.025

func MatchLoadMeterTest_num(r *jrt.Map[string, string], key string) float64 {
	return jrt.Double_parseDouble(r.Get(key))
}

func MatchLoadMeterTest_meter() *robot.MatchLoadMeter {
	return robot.NewMatchLoadMeter(20000, 50, 1, 0.026, 0.04)
}

func (mlmt *MatchLoadMeterTest) IntakeDutyAndCycleComeOutOfThePlay() {
	m := MatchLoadMeterTest_meter()
	for t := 0.0; t < 130; t += MatchLoadMeterTest_LOOP {
		m.T = t
		m.IntakeOn = jrt.Mod_double(t, 6.5) < 4.75
		m.BlockerOpen = jrt.Mod_double(t, 8) > 7
		m.Add()
	}
	r := m.Finish()
	jrt.Assert_assertEquals_double_double_double(4.75/6.5, MatchLoadMeterTest_num(r, "duty.INTAKE_DUTY"), 0.01)
	jrt.Assert_assertEquals_double_double_double(6.5, MatchLoadMeterTest_num(r, "duty.INTAKE_CYCLE_SECONDS"), 0.1)
	jrt.Assert_assertEquals_double_double_double(1/8.0, MatchLoadMeterTest_num(r, "duty.blocker_open_share"), 0.01)
	jrt.Assert_assertEquals_double_double_double(60/8.0, MatchLoadMeterTest_num(r, "duty.blocker_opens_per_min"), 0.5)
	jrt.Assert_assertTrue_boolean(jrt.Boolean_parseBoolean(r.Get("valid")))
}

func (mlmt *MatchLoadMeterTest) FlywheelHoldLeavesOutBallsAndSpinUp() {
	m := MatchLoadMeterTest_meter()
	for t := 0.0; t < 90; t += MatchLoadMeterTest_LOOP {
		m.T = t
		m.FlywheelTarget = 1500
		feeding := jrt.Mod_double(t, 10) >= 5 && jrt.Mod_double(t, 10) < 5.5
		dip := jrt.Mod_double(t, 10) >= 5 && jrt.Mod_double(t, 10) < 5.9
		m.BlockerOpen = feeding
		if t < 2 {
			m.FlywheelVelocity = 1500*t/2 - 400
		} else {
			m.FlywheelVelocity = float64(either[int32](dip, 1350, 1515))
		}
		m.Add()
	}
	r := m.Finish()
	jrt.Assert_assertEquals_double_double_double(15, MatchLoadMeterTest_num(r, "flywheel.mean_error"), 0.5)
	jrt.Assert_assertEquals_double_double_double(15, MatchLoadMeterTest_num(r, "flywheel.rms_error"), 0.5)
	jrt.Assert_assertEquals_double_double_double(0, MatchLoadMeterTest_num(r, "flywheel.fast_pct"), 0)
	jrt.Assert_assertTrue_boolean(MatchLoadMeterTest_num(r, "flywheel.worst_slow") > -20)
	jrt.Assert_assertEquals_double_double_double(1500, MatchLoadMeterTest_num(r, "duty.FLYWHEEL_VELOCITY"), 1)
}

func (mlmt *MatchLoadMeterTest) TurretHoldingAndTrackingAreScoredApart() {
	m := MatchLoadMeterTest_meter()
	for t := 0.0; t < 100; t += MatchLoadMeterTest_LOOP {
		moving := jrt.Mod_double(t, 4) < 2
		aim := 120.0
		if moving {
			aim = 60 * jrt.Mod_double(t, 4)
		}
		m.T = t
		m.TurretTarget = aim
		m.TurretPosition = aim - either(moving, 3, 0.5)
		if moving {
			m.TurretVolts = 2
		} else {
			m.TurretVolts = either(jrt.D2I(t/MatchLoadMeterTest_LOOP)%2 == 0, 0.3, -0.3)
		}
		m.Add()
	}
	r := m.Finish()
	jrt.Assert_assertEquals_double_double_double(0.5, MatchLoadMeterTest_num(r, "turret.hold_rms_deg"), 0.05)
	jrt.Assert_assertEquals_double_double_double(0, MatchLoadMeterTest_num(r, "turret.hold_off_pct"), 0)
	// the 0.1 s rate window keeps calling the aim moving for 0.1 s after it stops (error 0.5 there)
	jrt.Assert_assertEquals_double_double_double(jrt.Math_sqrt(8.583333333333332), MatchLoadMeterTest_num(r, "turret.track_rms_deg"), 0.02)
	jrt.Assert_assertEquals_double_double_double(100*2/2.1, MatchLoadMeterTest_num(r, "turret.track_off_pct"), 0.5)
	jrt.Assert_assertEquals_double_double_double(60, MatchLoadMeterTest_num(r, "duty.turret_rate_median"), 3)
	jrt.Assert_assertTrue_boolean(MatchLoadMeterTest_num(r, "turret.hold_flips_per_s") > 30)
}

func (mlmt *MatchLoadMeterTest) ATurretThatIsOffOrDeadIsNotScored() {
	m := MatchLoadMeterTest_meter()
	for t := 0.0; t < 70; t += MatchLoadMeterTest_LOOP {
		m.T = t
		m.TurretActive = false
		m.TurretTarget = 50 * t
		m.TurretPosition = 0
		m.Add()
	}
	r := m.Finish()
	jrt.Assert_assertEquals_double_double_double(0, MatchLoadMeterTest_num(r, "turret.track_seconds"), 0)
	jrt.Assert_assertEquals_double_double_double(0, MatchLoadMeterTest_num(r, "turret.hold_seconds"), 0)
}

func (mlmt *MatchLoadMeterTest) VoltageFilterIsFittedFromTheHubReadings() {
	m := MatchLoadMeterTest_meter()
	noise := jrt.NewRandom(3)
	for t := 0.0; t < 80; t += MatchLoadMeterTest_LOOP {
		m.T = t
		m.HubVolts = 12.5 - 1.5*(0.5+0.5*jrt.Math_sin(t*0.7)) + 0.05*noise.NextGaussian()
		m.HubReadSeconds = 0.0015
		m.Add()
	}
	r := m.Finish()
	jrt.Assert_assertTrue_boolean(MatchLoadMeterTest_num(r, "fit.samples") > 3000)
	jrt.Assert_assertEquals_double_double_double(1.5, MatchLoadMeterTest_num(r, "fit.read_ms"), 0.01)
	jrt.Assert_assertTrue_boolean(MatchLoadMeterTest_num(r, "fit.sag_v") > 1)
	jrt.Assert_assertTrue_boolean(MatchLoadMeterTest_num(r, "fit.FLYWHEEL_VOLTAGE_SAMPLE_PERIOD") > 0)
	jrt.Assert_assertTrue_boolean(MatchLoadMeterTest_num(r, "fit.FLYWHEEL_VOLTAGE_FILTER_TAU") >= 0)
}

func (mlmt *MatchLoadMeterTest) AShortRunIsNotUsedForDuty() {
	m := MatchLoadMeterTest_meter()
	for t := 0.0; t < 30; t += MatchLoadMeterTest_LOOP {
		m.T = t
		m.IntakeOn = true
		m.Add()
	}
	r := m.Finish()
	jrt.Assert_assertFalse_boolean(jrt.Boolean_parseBoolean(r.Get("valid")))
	jrt.Assert_assertEquals_Object_Object("NaN", r.Get("fit.FLYWHEEL_VOLTAGE_FILTER_TAU"))
	jrt.Assert_assertFalse_boolean(jrt.Boolean_parseBoolean(r.Get("fit.trusted")))
}

func (mlmt *MatchLoadMeterTest) LoopStatsAndPausesDoNotCountAsPlay() {
	m := MatchLoadMeterTest_meter()
	t := 0.0
	for k := range int32(2000) {
		t += MatchLoadMeterTest_LOOP
		if k == 1000 {
			t += 30
		}
		m.T = t
		m.LoopMs = float64(either[int32](k%20 == 0, 80, 25))
		m.BatteryVolts = 12.6 - float64(k)*0.0005
		m.Add()
	}
	r := m.Finish()
	jrt.Assert_assertEquals_double_double_double(1999*MatchLoadMeterTest_LOOP, MatchLoadMeterTest_num(r, "seconds"), 0.1)
	jrt.Assert_assertEquals_double_double_double(80, MatchLoadMeterTest_num(r, "loop.worst_ms"), 0)
	jrt.Assert_assertEquals_double_double_double(26, MatchLoadMeterTest_num(r, "loop.p95_ms"), 0)
	jrt.Assert_assertEquals_double_double_double(1.0, MatchLoadMeterTest_num(r, "battery.sag_v"), 0.01)
}

var MatchLoadMeterTest_MATCHES = []string{"20280514-234043-RedTeleOp", "20280515-000918-RedTeleOp", "20280515-001755-RedTeleOp", "20280515-005013-BlueTeleOp", "20280515-095912-BlueTeleOp", "20280515-105714-RedTeleOp", "20280515-115950-RedTeleOp", "20280515-130635-BlueTeleOp", "20280515-134314-RedTeleOp"}

func MatchLoadMeterTest_feedAll(m *robot.MatchLoadMeter) {
	for _, l := range atOnce(len(MatchLoadMeterTest_MATCHES), func(i int32) [][]float64 { return MatchLoadMeterTest_read(MatchLoadMeterTest_MATCHES[i]) }) {
		MatchLoadMeterTest_feed(m, l)
	}
}

// the channels feed wants, one slice each
func MatchLoadMeterTest_read(run string) [][]float64 {
	dir := jrt.NewFile_String("../logs/RobotLog/" + jrt.Str(run))
	names := jrt.NewArrayList[string]()
	for line := range jrt.Files_readAllLines(jrt.NewFile_File_String(dir, "channels.tsv").ToPath(), jrt.StandardCharsets_UTF_8).All() {
		p := jrt.String_split_String(line, "\t")
		if !jrt.String_equals_String(p[0], "index") {
			names.Add(jrt.Str(p[1]) + "." + jrt.Str(p[2]))
		}
	}
	n := names.Size()
	want := []string{"time.t", "intake.state", "blocker.clear", "fiarm.deployed", "flywheel.target", "flywheel.velocity", "turret.target", "turret.position", "turret.velocity", "turret.volts"}
	c := make([]int32, len(want))
	for k := range want {
		c[k] = jrt.List_indexOf(names, want[k])
	}
	return replayColumns(dir, n, c...)
}

func MatchLoadMeterTest_feed(m *robot.MatchLoadMeter, l [][]float64) {
	for r := range l[0] {
		m.T = l[0][r]
		m.IntakeOn = l[1][r] == 1
		m.BlockerOpen = l[2][r] > 0.5
		m.FiArmDown = l[3][r] > 0.5
		m.FlywheelTarget = l[4][r]
		m.FlywheelVelocity = l[5][r]
		m.TurretTarget = l[6][r]
		m.TurretPosition = l[7][r]
		m.TurretVelocity = l[8][r]
		m.TurretVolts = l[9][r]
		m.Add()
	}
}

// independent source: tools/robot_log.py read of the same 9 runs (2317 s) in Python: intake on 0.729, blocker open 0.105,
// aim moving 0.59 at a median 56 deg/s, flywheel target median 1468. MatchLoadConstants' duty comes from these numbers
func (mlmt *MatchLoadMeterTest) RealMatchesGiveTheDutyMatchLoadUses() {
	m := robot.NewMatchLoadMeter(10, 50, 1, 0.026, 0.04)
	MatchLoadMeterTest_feedAll(m)
	r := m.Finish()
	jrt.System_out.Println_String("real match duty: " + jrt.Str_Object(r))
	jrt.Assert_assertEquals_double_double_double(2317, MatchLoadMeterTest_num(r, "seconds"), 30)
	jrt.Assert_assertEquals_double_double_double(0.729, MatchLoadMeterTest_num(r, "duty.INTAKE_DUTY"), 0.02)
	jrt.Assert_assertEquals_double_double_double(0.105, MatchLoadMeterTest_num(r, "duty.blocker_open_share"), 0.01)
	jrt.Assert_assertEquals_double_double_double(0.59, MatchLoadMeterTest_num(r, "duty.turret_moving_share"), 0.03)
	jrt.Assert_assertEquals_double_double_double(56, MatchLoadMeterTest_num(r, "duty.turret_rate_median"), 8)
	jrt.Assert_assertEquals_double_double_double(1468, MatchLoadMeterTest_num(r, "duty.FLYWHEEL_VELOCITY"), 25)
}

func runMatchLoadMeterTest(t *testing.T, name string, test func(*MatchLoadMeterTest)) {
	t.Helper()
	jrt.RunTest(t, "MatchLoadMeterTest."+name, func(r *jrt.TestRun) {
		c := NewMatchLoadMeterTest()
		r.Test(func() { test(c) })
	})
}

func TestMatchLoadMeterTest_realMatchesGiveTheDutyMatchLoadUses(t *testing.T) {
	runMatchLoadMeterTest(t, "realMatchesGiveTheDutyMatchLoadUses", (*MatchLoadMeterTest).RealMatchesGiveTheDutyMatchLoadUses)
}

func TestMatchLoadMeterTest_loopStatsAndPausesDoNotCountAsPlay(t *testing.T) {
	runMatchLoadMeterTest(t, "loopStatsAndPausesDoNotCountAsPlay", (*MatchLoadMeterTest).LoopStatsAndPausesDoNotCountAsPlay)
}

func TestMatchLoadMeterTest_voltageFilterIsFittedFromTheHubReadings(t *testing.T) {
	runMatchLoadMeterTest(t, "voltageFilterIsFittedFromTheHubReadings", (*MatchLoadMeterTest).VoltageFilterIsFittedFromTheHubReadings)
}

func TestMatchLoadMeterTest_intakeDutyAndCycleComeOutOfThePlay(t *testing.T) {
	runMatchLoadMeterTest(t, "intakeDutyAndCycleComeOutOfThePlay", (*MatchLoadMeterTest).IntakeDutyAndCycleComeOutOfThePlay)
}

func TestMatchLoadMeterTest_flywheelHoldLeavesOutBallsAndSpinUp(t *testing.T) {
	runMatchLoadMeterTest(t, "flywheelHoldLeavesOutBallsAndSpinUp", (*MatchLoadMeterTest).FlywheelHoldLeavesOutBallsAndSpinUp)
}

func TestMatchLoadMeterTest_aShortRunIsNotUsedForDuty(t *testing.T) {
	runMatchLoadMeterTest(t, "aShortRunIsNotUsedForDuty", (*MatchLoadMeterTest).AShortRunIsNotUsedForDuty)
}

func TestMatchLoadMeterTest_turretHoldingAndTrackingAreScoredApart(t *testing.T) {
	runMatchLoadMeterTest(t, "turretHoldingAndTrackingAreScoredApart", (*MatchLoadMeterTest).TurretHoldingAndTrackingAreScoredApart)
}

func TestMatchLoadMeterTest_aTurretThatIsOffOrDeadIsNotScored(t *testing.T) {
	runMatchLoadMeterTest(t, "aTurretThatIsOffOrDeadIsNotScored", (*MatchLoadMeterTest).ATurretThatIsOffOrDeadIsNotScored)
}
