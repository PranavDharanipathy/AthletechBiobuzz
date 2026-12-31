package simtest

import (
	"testing"

	"biobuzz/jrt"
	"biobuzz/sim"
)

type LauncherCapabilityTest struct {
	Temporary *jrt.TemporaryFolder
}

func NewLauncherCapabilityTest() *LauncherCapabilityTest {
	return &LauncherCapabilityTest{Temporary: jrt.NewTemporaryFolder()}
}

func (l *LauncherCapabilityTest) PollenOnlyScenarioClearsStaleNectarSimulationButKeepsMeasurements() {
	root := l.Temporary.GetRoot().ToPath()
	db := sim.ProfileDb_open(root.Resolve_String("profile.db"))
	defer db.Close()
	sim.MeasuredPlant_writeTo(db, false)
	db.FillExamples()
	example := db.AddSource(sim.SourceKind_PLACEHOLDER, "old example sim", jrt.NullString)
	manual := db.AddSource(sim.SourceKind_MANUAL, "documented pollen-only shooter", jrt.NullString)
	measured := db.AddSource(sim.SourceKind_MEASURED, "historical nectar observations", jrt.NullString)
	db.SetParam("launcher.nectar.enabled", jrt.Double_valueOf(0.0), jrt.NullString, jrt.Double{}, manual, false)
	db.Clear("ball.nectar.mass_kg")
	db.Clear("launcher.nectar.exit_speed_ratio")
	db.Clear("robot.max_nectar_held")
	db.SetParam("launcher.nectar.max_range_m", jrt.Double_valueOf(4.0), jrt.NullString, jrt.Double{}, example, false)
	db.SetCurve("launcher.nectar.make_prob_vs_distance", jrt.Collections_singletonList[[]float64]([]float64{2, 0.9}), example, false)
	db.SetCurve("launcher.nectar.measured_make_prob_vs_distance", jrt.Collections_singletonList[[]float64]([]float64{2, 0.8}), measured, false)
	bytes := jrt.NewByteArrayOutputStream()
	ctx := sim.NewSimContext(db, root.Resolve_String("out"), true, false, 1, 1, jrt.NewPrintStream_OutputStream(bytes), "pollen-only regression with example physics")
	sim.LauncherScenario_run(ctx)
	jrt.Assert_assertTrue_boolean(db.Curve("launcher.pollen.make_prob_vs_distance").HasData())
	jrt.Assert_assertNull_Object(db.Param("launcher.nectar.max_range_m").Value())
	jrt.Assert_assertFalse_boolean(db.Curve("launcher.nectar.make_prob_vs_distance").HasData())
	jrt.Assert_assertEquals_double_double_double(0.8, db.Curve("launcher.nectar.measured_make_prob_vs_distance").Points().Get(0)[1], 0)
	jrt.Assert_assertTrue_boolean(jrt.Files_isRegularFile(root.Resolve_String("out/launcher/report.html")))
	jrt.Assert_assertFalse_boolean(jrt.String_contains(bytes.ToString("UTF-8"), "NECTAR:"))
}

func runLauncherCapabilityTest(t *testing.T, name string, test func(*LauncherCapabilityTest)) {
	t.Helper()
	jrt.RunTest(t, "LauncherCapabilityTest."+name, func(r *jrt.TestRun) {
		c := NewLauncherCapabilityTest()
		r.Rule(c.Temporary)
		r.Test(func() { test(c) })
	})
}

func TestLauncherCapabilityTest_pollenOnlyScenarioClearsStaleNectarSimulationButKeepsMeasurements(t *testing.T) {
	runLauncherCapabilityTest(t, "pollenOnlyScenarioClearsStaleNectarSimulationButKeepsMeasurements", (*LauncherCapabilityTest).PollenOnlyScenarioClearsStaleNectarSimulationButKeepsMeasurements)
}
