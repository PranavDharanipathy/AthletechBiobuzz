package simtest

import (
	"math"
	"testing"

	"biobuzz/jrt"
	"biobuzz/sim"
)

type ProfileDbTest struct {
	Dir   *jrt.Path
	Db    *sim.ProfileDb
	Quiet *jrt.PrintStream
}

func NewProfileDbTest() *ProfileDbTest {
	return &ProfileDbTest{Quiet: jrt.NewPrintStream_OutputStream(jrt.NewByteArrayOutputStream())}
}

func (pdt *ProfileDbTest) Open() {
	pdt.Dir = jrt.Files_createTempDirectory("profile-test")
	pdt.Db = sim.ProfileDb_open(pdt.Dir.Resolve_String("p.db"))
}

func (pdt *ProfileDbTest) Close() {
	pdt.Db.Close()
	s := jrt.Files_walk(pdt.Dir)
	defer jrt.Stream_close(s)
	jrt.Stream_forEach(jrt.Stream_sorted_Comparator(s, jrt.Comparator_reverseOrder[*jrt.Path]()), func(p *jrt.Path) { p.ToFile().Delete() })
}

func (pdt *ProfileDbTest) NewProfileHasEveryCatalogEntryEmptyExceptGameManual() {
	jrt.Assert_assertEquals_long_long(int64(sim.Catalog_PARAMS.Size()), int64(pdt.Db.Params("").Size()))
	jrt.Assert_assertEquals_long_long(int64(sim.Catalog_CURVES.Size()), int64(pdt.Db.Curves_String("").Size()))
	jrt.Assert_assertNull_Object(pdt.Db.Value("robot.mass_kg"))
	jrt.Assert_assertEquals_double_double_double(0.071, pdt.Db.Value("ball.pollen.diameter_m").Unbox(), 1e-12)
	jrt.Assert_assertEquals_Object_Object(sim.SourceKind_GAME_MANUAL, pdt.Db.Param("field.size_m").SourceKind())
	jrt.Assert_assertTrue_boolean(jrt.Stream_anyMatch(jrt.List_stream(pdt.Db.Everything()), func(s *sim.ProfileDb_Status) bool {
		return jrt.String_equals_String(s.Name(), "drive.time_to_distance") && !s.HasData()
	}))
}

func (pdt *ProfileDbTest) ReopeningKeepsValuesAndDoesNotDuplicate() {
	src := pdt.Db.AddSource(sim.SourceKind_MANUAL, "test", jrt.NullString)
	pdt.Db.SetParam("robot.mass_kg", jrt.Double_valueOf(12.5), jrt.NullString, jrt.Double_valueOf(0.1), src, false)
	pdt.Db.Close()
	pdt.Db = sim.ProfileDb_open(pdt.Dir.Resolve_String("p.db"))
	jrt.Assert_assertEquals_double_double_double(12.5, pdt.Db.Value("robot.mass_kg").Unbox(), 0)
	jrt.Assert_assertEquals_double_double_double(0.1, pdt.Db.Param("robot.mass_kg").Std().Unbox(), 0)
	jrt.Assert_assertEquals_long_long(int64(sim.Catalog_PARAMS.Size()), int64(pdt.Db.Params("").Size()))
}

func (pdt *ProfileDbTest) LowerPriorityNeverOverwritesHigher() {
	measured := pdt.Db.AddSource(sim.SourceKind_MEASURED, "scale", jrt.NullString)
	sim_ := pdt.Db.AddSource(sim.SourceKind_SIM, "sim", jrt.NullString)
	ph := pdt.Db.AddSource(sim.SourceKind_PLACEHOLDER, "example", jrt.NullString)
	jrt.Assert_assertEquals_Object_Object(sim.ProfileDb_Write_WRITTEN, pdt.Db.SetParam("drive.max_speed_mps", jrt.Double_valueOf(1.5), jrt.NullString, jrt.Double{}, ph, false))
	jrt.Assert_assertEquals_Object_Object(sim.ProfileDb_Write_WRITTEN, pdt.Db.SetParam("drive.max_speed_mps", jrt.Double_valueOf(1.7), jrt.NullString, jrt.Double{}, sim_, false))
	jrt.Assert_assertEquals_Object_Object(sim.ProfileDb_Write_WRITTEN, pdt.Db.SetParam("drive.max_speed_mps", jrt.Double_valueOf(1.65), jrt.NullString, jrt.Double{}, measured, false))
	jrt.Assert_assertEquals_Object_Object(sim.ProfileDb_Write_KEPT_HIGHER_PRIORITY, pdt.Db.SetParam("drive.max_speed_mps", jrt.Double_valueOf(1.9), jrt.NullString, jrt.Double{}, sim_, false))
	jrt.Assert_assertEquals_double_double_double(1.65, pdt.Db.Value("drive.max_speed_mps").Unbox(), 0)
	jrt.Assert_assertEquals_Object_Object(sim.ProfileDb_Write_WRITTEN, pdt.Db.SetParam("drive.max_speed_mps", jrt.Double_valueOf(1.9), jrt.NullString, jrt.Double{}, sim_, true))
	jrt.Assert_assertEquals_Object_Object(sim.ProfileDb_Write_UNKNOWN, pdt.Db.SetParam("no.such_key", jrt.Double_valueOf(1.0), jrt.NullString, jrt.Double{}, sim_, false))
}

func (pdt *ProfileDbTest) CurvesSurfacesDistributionsActionsRoundTrip() {
	src := pdt.Db.AddSource(sim.SourceKind_SIM, "t", jrt.NullString)
	pdt.Db.SetCurve("drive.time_to_distance", jrt.Arrays_asList([]float64{1, 0.9}, []float64{0.5, 0.6, 0.01, 10}), src, false)
	c := pdt.Db.Curve("drive.time_to_distance")
	jrt.Assert_assertEquals_long_long(2, int64(c.Points().Size()))
	jrt.Assert_assertEquals_double_double_double(0.5, c.Points().Get(0)[0], 0)
	jrt.Assert_assertEquals_double_double_double(10, c.Points().Get(0)[3], 0)
	pdt.Db.SetSurface("drive.time_to_distance_vs_battery", jrt.Arrays_asList([]float64{1, 12, 0.95}, []float64{1, 13, 0.9}), src, false)
	jrt.Assert_assertEquals_long_long(2, int64(pdt.Db.Surface("drive.time_to_distance_vs_battery").Points().Size()))
	pdt.Db.SetDist("control.loop_time_ms", "empirical", jrt.Double_valueOf(10.0), jrt.Double_valueOf(2.0), jrt.Double{}, jrt.Double{}, jrt.Double{}, []float64{9, 10, 11}, src, false)
	jrt.Assert_assertEquals_long_long(3, int64(len(pdt.Db.Dist("control.loop_time_ms").Samples())))
	s := pdt.Db.Distribution("control.loop_time_ms").Sample(sim.NewRng(1))
	jrt.Assert_assertTrue_boolean(s == 9 || s == 10 || s == 11)
	pdt.Db.SetAction("intake.nectar", jrt.Double_valueOf(0.8), jrt.Double_valueOf(0.2), jrt.Double{}, jrt.Double_valueOf(0.9), src, false)
	jrt.Assert_assertEquals_double_double_double(0.9, pdt.Db.Action("intake.nectar").SuccessProb().Unbox(), 0)
}

func (pdt *ProfileDbTest) ExamplesMakeEveryRequiredInputAvailableToTheSims() {
	pdt.Db.FillExamples()
	rp := sim.NewRobotParams(pdt.Db)
	jrt.Assert_assertNotNull(rp.Drive())
	jrt.Assert_assertNotNull(rp.Launcher())
	jrt.Assert_assertNotNull(rp.Cell())
	jrt.Assert_assertNotNull(rp.Odometry())
	rp.RequireAll()
	jrt.Assert_assertEquals_Object_Object(sim.SourceKind_PLACEHOLDER, rp.OutputKind())
}

func (pdt *ProfileDbTest) PollenOnlyLauncherDoesNotRequireNectarShotInputs() {
	pdt.Db.FillExamples()
	source := pdt.Db.AddSource(sim.SourceKind_MANUAL, "current pollen-only hardware", jrt.NullString)
	pdt.Db.SetParam("launcher.nectar.enabled", jrt.Double_valueOf(0.0), jrt.NullString, jrt.Double{}, source, false)
	pdt.Db.Clear("ball.nectar.mass_kg")
	pdt.Db.Clear("launcher.nectar.exit_speed_ratio")
	rp := sim.NewRobotParams(pdt.Db)
	launcher := rp.Launcher()
	rp.RequireAll()
	jrt.Assert_assertNotNull(launcher)
	jrt.Assert_assertEquals_Object_Object(jrt.Collections_singletonList[string]("pollen"), rp.LauncherBallTypes())
	jrt.Assert_assertEquals_Object_Object(jrt.Collections_singleton[string]("pollen"), jrt.Map_keySet(launcher.Balls()))
	if expected := jrt.Try(func() {
		sim.NewLauncher(launcher).MaxExitSpeed("nectar")
		jrt.Assert_fail_String("unsupported ball cannot produce a shot prediction")
	}); expected != nil {
		if !expected.Is(jrt.IllegalArgumentException_class) {
			panic(expected)
		}
		jrt.Assert_assertTrue_boolean(jrt.String_contains(expected.GetMessage(), "nectar"))
	}
	report := jrt.NewByteArrayOutputStream()
	sim.ProfileReport_text(pdt.Db, jrt.NewPrintStream_OutputStream(report))
	text := report.ToString("UTF-8")
	jrt.Assert_assertTrue_boolean(jrt.String_contains(text, "Unsupported launcher ball types: nectar"))
	jrt.Assert_assertTrue_boolean(!jrt.String_contains(text, "parameter  launcher.nectar.exit_speed_ratio"))
}

func (pdt *ProfileDbTest) LauncherCapabilitiesMustBeExplicitAndBinary() {
	pdt.Db.FillExamples()
	pdt.Db.Clear("launcher.nectar.enabled")
	rp := sim.NewRobotParams(pdt.Db)
	rp.Launcher()
	if thrown := jrt.Try(func() {
		rp.RequireAll()
		jrt.Assert_fail_String("missing capability must not silently enable nectar")
	}); thrown != nil {
		if !thrown.Is(sim.RobotParams_MissingInputsException_class) {
			panic(thrown)
		}
		expected := thrown.Self.(*sim.RobotParams_MissingInputsException)
		jrt.Assert_assertTrue_boolean(jrt.List_contains(expected.Keys, "launcher.nectar.enabled"))
	}
	source := pdt.Db.AddSource(sim.SourceKind_MANUAL, "invalid flag", jrt.NullString)
	pdt.Db.SetParam("launcher.nectar.enabled", jrt.Double_valueOf(0.2), jrt.NullString, jrt.Double{}, source, false)
	if expected := jrt.Try(func() {
		sim.NewRobotParams(pdt.Db).LauncherBallTypes()
		jrt.Assert_fail_String("fractional capability accepted")
	}); expected != nil {
		if !expected.Is(jrt.IllegalArgumentException_class) {
			panic(expected)
		}
		jrt.Assert_assertTrue_boolean(jrt.String_contains(expected.GetMessage(), "must be 0 or 1"))
	}
}

func (pdt *ProfileDbTest) MissingInputsAreListed() {
	rp := sim.NewRobotParams(pdt.Db)
	rp.Drive()
	if thrown := jrt.Try(func() {
		rp.RequireAll()
		jrt.Assert_fail_String("expected missing inputs")
	}); thrown != nil {
		if !thrown.Is(sim.RobotParams_MissingInputsException_class) {
			panic(thrown)
		}
		e := thrown.Self.(*sim.RobotParams_MissingInputsException)
		jrt.Assert_assertTrue_boolean(jrt.List_contains(e.Keys, "robot.mass_kg"))
		jrt.Assert_assertTrue_boolean(jrt.String_contains(e.GetMessage(), "profile set"))
	}
}

func (pdt *ProfileDbTest) JsonExportParsesBack() {
	f := pdt.Dir.Resolve_String("p.json")
	sim.ProfileExport_json(pdt.Db, f)
	j := sim.Json_parse(jrt.NewString(jrt.Files_readAllBytes(f), jrt.StandardCharsets_UTF_8))
	p := sim.Json_obj(j, "parameters")
	jrt.Assert_assertEquals_long_long(int64(sim.Catalog_PARAMS.Size()), int64(p.Size()))
	jrt.Assert_assertEquals_double_double_double(0.071, sim.Json_num(jrt.Obj(sim.Json_obj(jrt.Obj(p), "ball.pollen.diameter_m")), "value"), 0)
	sim.ProfileExport_csv(pdt.Db, pdt.Dir.Resolve_String("csv"))
	jrt.Assert_assertTrue_boolean(jrt.Files_size(pdt.Dir.Resolve_String("csv/parameters.csv")) > 1000)
	jrt.Assert_assertTrue_boolean(jrt.String_contains(sim.ProfileExport_docs(), "`drive.time_to_distance`"))
}

func (pdt *ProfileDbTest) MonitorImportFitsBatteryResistance() {
	s := pdt.Dir.Resolve_String("HardwareMonitor/sessions/20261023-010000_Test")
	jrt.Files_createDirectories(s)
	csv := jrt.NewStringBuilder_String("t_s,loop_ms,battery_v,total_current_a\n")
	r := sim.NewRng(5)
	for i := range int32(2000) {
		amps := 2 + 18*math.Abs(jrt.Math_sin(float64(i)/50.0))
		csv.Append_double(float64(i) * 0.05).Append_char(',').Append_double(9 + r.Gaussian()).Append_char(',').Append_double(13.0 - 0.08*amps + 0.01*r.Gaussian()).Append_char(',').Append_double(amps).Append_char('\n')
	}
	jrt.Files_write(s.Resolve_String("system.csv"), jrt.String_getBytes(csv.ToString(), jrt.StandardCharsets_UTF_8))
	sim.MonitorImport_run(pdt.Db, pdt.Dir.Resolve_String("HardwareMonitor"), pdt.Quiet, false, pdt.Dir.Resolve_String("out"))
	jrt.Assert_assertEquals_double_double_double(0.08, pdt.Db.Value("battery.internal_resistance_ohm").Unbox(), 0.002)
	jrt.Assert_assertEquals_Object_Object(sim.SourceKind_MEASURED, pdt.Db.Param("battery.internal_resistance_ohm").SourceKind())
	jrt.Assert_assertEquals_double_double_double(9, pdt.Db.Value("control.loop_time_ms").Unbox(), 0.1)
	jrt.Assert_assertTrue_boolean(pdt.Db.Curve("battery.voltage_vs_current").HasData())
	jrt.Assert_assertTrue_boolean(len(pdt.Db.Dist("control.loop_time_ms").Samples()) > 100)
}

func (pdt *ProfileDbTest) MonitorImportMeasuresLoopParts() {
	s := pdt.Dir.Resolve_String("HardwareMonitor/sessions/20261023-020000_Loop")
	jrt.Files_createDirectories(s)
	sys := jrt.NewStringBuilder_String("t_s,loop_ms,loop_avg_ms,hw_ms_per_loop,battery_v,total_current_a\n")
	for i := range int32(400) {
		loop := float64(either[int32](i%100 == 50, 40, 10))
		sys.Append_double(float64(i) * 0.1).Append_char(',').Append_double(loop).Append_String(",10,6,12.5,5\n")
	}
	jrt.Files_write(s.Resolve_String("system.csv"), jrt.String_getBytes(sys.ToString(), jrt.StandardCharsets_UTF_8))
	jrt.Files_write(s.Resolve_String("devices.csv"), jrt.String_getBytes("id,name,type,device_class,cache_reads,connection\n0,lf,DcMotorEx,X,1,hub\n1,imu,IMU,X,0,i2c\n2,claw,Servo,X,0,hub\n", jrt.StandardCharsets_UTF_8))
	ev := jrt.NewStringBuilder_String("t_s,device_id,device,op,kind,flag,latency_us\n")
	for i := range int32(400) {
		t := float64(i) * 0.01
		ev.Append_double(t).Append_String(",0,lf,setPower,W,0,1500\n")
		ev.Append_double(t).Append_String(",0,lf,setPower,W,1,2\n")
		ev.Append_double(t).Append_String(",1,imu,getRobotYawPitchRollAngles,R,0,2500\n")
		ev.Append_double(t).Append_String(",0,lf,getCurrentPosition,R,0,800\n")
		ev.Append_double(t).Append_String(",0,lf,getVelocity,R,1,1\n")
	}
	jrt.Files_write(s.Resolve_String("events.csv"), jrt.String_getBytes(ev.ToString(), jrt.StandardCharsets_UTF_8))
	sim.MonitorImport_run(pdt.Db, pdt.Dir.Resolve_String("HardwareMonitor"), pdt.Quiet, false, pdt.Dir.Resolve_String("out"))
	jrt.Assert_assertEquals_double_double_double(4, pdt.Db.Value("control.logic_time_ms").Unbox(), 1e-9)
	jrt.Assert_assertEquals_double_double_double(1.5, pdt.Db.Value("control.motor_write_ms").Unbox(), 1e-9)
	jrt.Assert_assertEquals_double_double_double(2.5, pdt.Db.Value("control.sensor_read_ms").Unbox(), 1e-9)
	jrt.Assert_assertEquals_double_double_double(0.8, pdt.Db.Value("control.motor_read_ms").Unbox(), 1e-9)
	jrt.Assert_assertEquals_double_double_double(1.0, pdt.Db.Value("control.motor_writes_per_loop").Unbox(), 0.03)
	jrt.Assert_assertEquals_double_double_double(1.0, pdt.Db.Value("control.sensor_reads_per_loop").Unbox(), 0.03)
	jrt.Assert_assertEquals_double_double_double(0.01, pdt.Db.Value("control.loop_spike_prob").Unbox(), 0.005)
	jrt.Assert_assertEquals_Object_Object(sim.SourceKind_MEASURED, pdt.Db.Param("control.motor_write_ms").SourceKind())
}

func (pdt *ProfileDbTest) DisconnectLogBecomesMeasuredRates() {
	f := pdt.Dir.Resolve_String("disconnects.csv")
	jrt.Files_write(f, jrt.String_getBytes("match,type,outage_s,humidity_pct\nQ1,none,,25\nQ2,i2c_lockup,4,25\nQ2,usb_camera_drop,3,25\nQ3,none,,55\nQ4,none,,55\n", jrt.StandardCharsets_UTF_8))
	sim.ObservationImport_importDisconnects(pdt.Db, f, pdt.Quiet, false)
	jrt.Assert_assertEquals_double_double_double(0.5, pdt.Db.Value("disconnect.measured_per_match").Unbox(), 1e-12)
	jrt.Assert_assertEquals_double_double_double(0.25, pdt.Db.Value("disconnect.measured_prob_per_match").Unbox(), 1e-12)
	c := pdt.Db.Curve("disconnect.measured_prob_vs_humidity")
	jrt.Assert_assertEquals_long_long(2, int64(c.Points().Size()))
	jrt.Assert_assertEquals_double_double_double(0.5, c.Points().Get(0)[1], 1e-12)
	jrt.Assert_assertEquals_double_double_double(0, c.Points().Get(1)[1], 1e-12)
	jrt.Assert_assertEquals_long_long(5, int64(pdt.Db.Count("disconnect_observations")))
	jrt.Files_write(f, jrt.String_getBytes("match,type\nQ9,coffee_spill\n", jrt.StandardCharsets_UTF_8))
	if e := jrt.Try(func() {
		sim.ObservationImport_importDisconnects(pdt.Db, f, pdt.Quiet, false)
		jrt.Assert_fail_String("unknown disconnect type must be rejected")
	}); e != nil {
		if !e.Is(jrt.IOException_class) {
			panic(e)
		}
		jrt.Assert_assertTrue_boolean(jrt.String_contains(e.GetMessage(), "row 2"))
	}
}

func (pdt *ProfileDbTest) SchemaOneUpgradesToTwo() {
	p := pdt.Dir.Resolve_String("old.db")
	sim.ProfileDb_open(p).Close()
	func() {
		c := jrt.DriverManager_getConnection("jdbc:sqlite:" + jrt.Str_Object(p.ToAbsolutePath()))
		defer c.Close()
		st := c.CreateStatement()
		defer st.Close()
		st.Execute("DROP TABLE disconnect_observations")
		st.Execute("PRAGMA user_version = 1")
	}()
	old := sim.ProfileDb_open(p)
	defer old.Close()
	jrt.Assert_assertEquals_long_long(0, int64(old.Count("disconnect_observations")))
	jrt.Assert_assertEquals_Object_Object("2", old.Meta("schema_version"))
}

func (pdt *ProfileDbTest) ShotLogBecomesMeasuredMakeProbability() {
	csv := jrt.NewStringBuilder_String("ball,distance_m,result,target_rpm,actual_rpm\n")
	for i := range int32(20) {
		csv.Append_String("pollen,2.0,").Append_String(either(i < 15, "make", "miss_short")).Append_String(",3000,").Append_int(2990 + i).Append_char('\n')
	}
	f := pdt.Dir.Resolve_String("shots.csv")
	jrt.Files_write(f, jrt.String_getBytes(csv.ToString(), jrt.StandardCharsets_UTF_8))
	sim.ObservationImport_importShots(pdt.Db, f, pdt.Quiet, false)
	c := pdt.Db.Curve("launcher.pollen.measured_make_prob_vs_distance")
	jrt.Assert_assertTrue_boolean(pdt.Db.Curve("launcher.pollen.make_prob_vs_distance").Points().IsEmpty())
	jrt.Assert_assertEquals_long_long(1, int64(c.Points().Size()))
	jrt.Assert_assertEquals_double_double_double(0.75, c.Points().Get(0)[1], 1e-12)
	jrt.Assert_assertEquals_Object_Object(sim.SourceKind_MEASURED, c.SourceKind())
	jrt.Assert_assertEquals_Object_Object("normal", pdt.Db.Dist("launcher.rpm_error").Kind())
	jrt.Assert_assertEquals_long_long(20, int64(pdt.Db.Shots("pollen", "cell").Size()))
}

func (pdt *ProfileDbTest) PoseRowWithoutPositionsIsRejected() {
	f := pdt.Dir.Resolve_String("poses.csv")
	jrt.Files_write(f, jrt.String_getBytes("elapsed_s,true_x_m,true_y_m,est_x_m,est_y_m\n10,0.5,0.5,0.52,0.49\n20,0.5,,0.5,0.5\n", jrt.StandardCharsets_UTF_8))
	if e := jrt.Try(func() {
		sim.ObservationImport_importPoses(pdt.Db, f, pdt.Quiet, false)
		jrt.Assert_fail_String("a pose row with an empty position must be rejected")
	}); e != nil {
		if !e.Is(jrt.IOException_class) {
			panic(e)
		}
		jrt.Assert_assertTrue_String_boolean(e.GetMessage(), jrt.String_contains(e.GetMessage(), "row 3"))
	}
}

func (pdt *ProfileDbTest) SimSaverClearsResultsItCouldNotProduce() {
	ctx := sim.NewSimContext(pdt.Db, pdt.Dir, true, false, 1, 10, pdt.Quiet, "test")
	rp := sim.NewRobotParams(pdt.Db)
	first := ctx.Saver(rp, "first run")
	first.Param("launcher.pollen.max_range_m", 3.1)
	first.Curve("launcher.pollen.make_prob_vs_distance", jrt.Arrays_asList([]float64{1, 0.9}, []float64{2, 0.7}))
	jrt.Assert_assertEquals_double_double_double(3.1, pdt.Db.Param("launcher.pollen.max_range_m").Value().Unbox(), 1e-12)
	second := ctx.Saver(rp, "second run")
	second.Param("launcher.pollen.max_range_m", jrt.Double_NaN)
	second.Curve("launcher.pollen.make_prob_vs_distance", jrt.Collections_emptyList[[]float64]())
	jrt.Assert_assertNull_String_Object("stale max range must not survive", pdt.Db.Param("launcher.pollen.max_range_m").Value())
	jrt.Assert_assertTrue_boolean(pdt.Db.Curve("launcher.pollen.make_prob_vs_distance").Points().IsEmpty())
}

func (pdt *ProfileDbTest) ClearWorksForEveryKind() {
	pdt.Db.SetCurve("launcher.pollen.make_prob_vs_distance", jrt.Arrays_asList([]float64{1, 0.5}), pdt.Db.AddSource(sim.SourceKind_MANUAL, "t", ""), false)
	jrt.Assert_assertEquals_Object_Object("curve", pdt.Db.Clear("launcher.pollen.make_prob_vs_distance"))
	jrt.Assert_assertTrue_boolean(pdt.Db.Curve("launcher.pollen.make_prob_vs_distance").Points().IsEmpty())
	jrt.Assert_assertEquals_Object_Object("parameter", pdt.Db.Clear("robot.mass_kg"))
	jrt.Assert_assertNull_Object(pdt.Db.Clear("no.such_thing"))
}

func runProfileDbTest(t *testing.T, name string, test func(*ProfileDbTest)) {
	t.Helper()
	jrt.RunTest(t, "ProfileDbTest."+name, func(r *jrt.TestRun) {
		c := NewProfileDbTest()
		r.Before(c.Open)
		r.After(c.Close)
		r.Test(func() { test(c) })
	})
}

func TestProfileDbTest_poseRowWithoutPositionsIsRejected(t *testing.T) {
	runProfileDbTest(t, "poseRowWithoutPositionsIsRejected", (*ProfileDbTest).PoseRowWithoutPositionsIsRejected)
}

func TestProfileDbTest_pollenOnlyLauncherDoesNotRequireNectarShotInputs(t *testing.T) {
	runProfileDbTest(t, "pollenOnlyLauncherDoesNotRequireNectarShotInputs", (*ProfileDbTest).PollenOnlyLauncherDoesNotRequireNectarShotInputs)
}

func TestProfileDbTest_schemaOneUpgradesToTwo(t *testing.T) {
	runProfileDbTest(t, "schemaOneUpgradesToTwo", (*ProfileDbTest).SchemaOneUpgradesToTwo)
}

func TestProfileDbTest_examplesMakeEveryRequiredInputAvailableToTheSims(t *testing.T) {
	runProfileDbTest(t, "examplesMakeEveryRequiredInputAvailableToTheSims", (*ProfileDbTest).ExamplesMakeEveryRequiredInputAvailableToTheSims)
}

func TestProfileDbTest_shotLogBecomesMeasuredMakeProbability(t *testing.T) {
	runProfileDbTest(t, "shotLogBecomesMeasuredMakeProbability", (*ProfileDbTest).ShotLogBecomesMeasuredMakeProbability)
}

func TestProfileDbTest_clearWorksForEveryKind(t *testing.T) {
	runProfileDbTest(t, "clearWorksForEveryKind", (*ProfileDbTest).ClearWorksForEveryKind)
}

func TestProfileDbTest_simSaverClearsResultsItCouldNotProduce(t *testing.T) {
	runProfileDbTest(t, "simSaverClearsResultsItCouldNotProduce", (*ProfileDbTest).SimSaverClearsResultsItCouldNotProduce)
}

func TestProfileDbTest_missingInputsAreListed(t *testing.T) {
	runProfileDbTest(t, "missingInputsAreListed", (*ProfileDbTest).MissingInputsAreListed)
}

func TestProfileDbTest_monitorImportMeasuresLoopParts(t *testing.T) {
	runProfileDbTest(t, "monitorImportMeasuresLoopParts", (*ProfileDbTest).MonitorImportMeasuresLoopParts)
}

func TestProfileDbTest_newProfileHasEveryCatalogEntryEmptyExceptGameManual(t *testing.T) {
	runProfileDbTest(t, "newProfileHasEveryCatalogEntryEmptyExceptGameManual", (*ProfileDbTest).NewProfileHasEveryCatalogEntryEmptyExceptGameManual)
}

func TestProfileDbTest_curvesSurfacesDistributionsActionsRoundTrip(t *testing.T) {
	runProfileDbTest(t, "curvesSurfacesDistributionsActionsRoundTrip", (*ProfileDbTest).CurvesSurfacesDistributionsActionsRoundTrip)
}

func TestProfileDbTest_launcherCapabilitiesMustBeExplicitAndBinary(t *testing.T) {
	runProfileDbTest(t, "launcherCapabilitiesMustBeExplicitAndBinary", (*ProfileDbTest).LauncherCapabilitiesMustBeExplicitAndBinary)
}

func TestProfileDbTest_monitorImportFitsBatteryResistance(t *testing.T) {
	runProfileDbTest(t, "monitorImportFitsBatteryResistance", (*ProfileDbTest).MonitorImportFitsBatteryResistance)
}

func TestProfileDbTest_reopeningKeepsValuesAndDoesNotDuplicate(t *testing.T) {
	runProfileDbTest(t, "reopeningKeepsValuesAndDoesNotDuplicate", (*ProfileDbTest).ReopeningKeepsValuesAndDoesNotDuplicate)
}

func TestProfileDbTest_lowerPriorityNeverOverwritesHigher(t *testing.T) {
	runProfileDbTest(t, "lowerPriorityNeverOverwritesHigher", (*ProfileDbTest).LowerPriorityNeverOverwritesHigher)
}

func TestProfileDbTest_disconnectLogBecomesMeasuredRates(t *testing.T) {
	runProfileDbTest(t, "disconnectLogBecomesMeasuredRates", (*ProfileDbTest).DisconnectLogBecomesMeasuredRates)
}

func TestProfileDbTest_jsonExportParsesBack(t *testing.T) {
	runProfileDbTest(t, "jsonExportParsesBack", (*ProfileDbTest).JsonExportParsesBack)
}
