package simcode

import (
	"biobuzz/jrt"
	"biobuzz/sim"
)

func AutotuneImport_run(db *sim.ProfileDb, path *jrt.Path, out *jrt.PrintStream, force bool) int32 {
	f := path.ToFile()
	var result *jrt.File
	if f.IsFile() {
		result = f
	} else if jrt.NewFile_File_String(f, "result.csv").IsFile() {
		result = jrt.NewFile_File_String(f, "result.csv")
	} else {
		latest := TuningAnalyzer_latestAutotune_File(f)
		if latest == nil {
			out.Println_String("No finished Turret Autotuner run in " + jrt.Str(f.GetAbsolutePath()) + " (adb pull /sdcard/FIRST/data/TurretAutotune, or build with the robot on adb)")
			return 1
		}
		result = jrt.NewFile_File_String(latest, "result.csv")
	}
	r := TuningAnalyzer_readKeyValues(result)
	if !("done" == r.Get("status")) {
		out.Println_String(jrt.Str_Object(result) + " didn't finish (status " + jrt.Str(r.Get("status")) + "), nothing imported")
		return 1
	}
	tpd := AutotuneImport_num(r, "ticks_per_degree")
	if !(tpd > 0) {
		out.Println_String(jrt.Str_Object(result) + " has no ticks_per_degree")
		return 1
	}
	src := db.AddSource(sim.SourceKind_MEASURED, "Turret Autotuner "+jrt.Str(result.GetParentFile().GetName()), result.GetAbsolutePath())
	map_ := [][]string{
		{"turret.servo_time_constant_s", "time_constant"},
		{"turret.servo_dead_time_s", "dead_time"},
		{"turret.kinetic_friction_v", "kinetic_friction"},
		{"turret.breakaway_friction_v", "breakaway_friction"},
		{"turret.velocity_noise_dps", "rest_velocity_noise_deg_s"},
	}
	var written int32
	written += AutotuneImport_write(db, out, "turret.ticks_per_degree", tpd, src, force)
	written += AutotuneImport_write(db, out, "turret.servo_speed_dps_per_v", AutotuneImport_num(r, "gain")/tpd, src, force)
	for _, m := range map_ {
		written += AutotuneImport_write(db, out, m[0], AutotuneImport_num(r, m[1]), src, force)
	}
	if AutotuneImport_num(r, "max_speed") > 0 {
		written += AutotuneImport_write(db, out, "turret.max_speed_dps", AutotuneImport_num(r, "max_speed")/tpd, src, force)
	}
	if AutotuneImport_num(r, "max_deceleration") > 0 {
		written += AutotuneImport_write(db, out, "turret.coast_decel_dps2", AutotuneImport_num(r, "max_deceleration")/tpd, src, force)
	}
	if AutotuneImport_num(r, "start_delay") > 0 {
		written += AutotuneImport_write(db, out, "turret.servo_start_delay_s", AutotuneImport_num(r, "start_delay"), src, force)
	}
	if AutotuneImport_num(r, "max_acceleration") > 0 {
		written += AutotuneImport_write(db, out, "turret.max_accel_dps2", AutotuneImport_num(r, "max_acceleration")/tpd, src, force)
	}
	out.Printf_Locale_String_Array(jrt.Locale_ROOT, "Imported %d turret values from %s (%s mode) as measured.%n", written, result.GetParentFile().GetName(), r.Get("mode"))
	return 0
}

func AutotuneImport_write(db *sim.ProfileDb, out *jrt.PrintStream, key string, value float64, src int64, force bool) int32 {
	if !jrt.Double_isFinite(value) {
		return 0
	}
	w := db.SetParam(key, jrt.Double_valueOf(value), jrt.NullString, jrt.Double{}, src, force)
	out.Println_String("  " + jrt.Str(key) + " = " + jrt.Str(sim.Csv_fmt(value)) + either(w == sim.ProfileDb_Write_WRITTEN, "", "  (kept existing higher-priority value)"))
	return either[int32](w == sim.ProfileDb_Write_WRITTEN, 1, 0)
}

func AutotuneImport_num(r *jrt.Map[string, string], key string) float64 {
	var result float64
	if e := jrt.Try(func() { result = jrt.Double_parseDouble(r.Get(key)) }); e != nil {
		if !e.Is(jrt.RuntimeException_class) {
			panic(e)
		}
		return jrt.Double_NaN
	}
	return result
}
