package simcode

import (
	"biobuzz/jrt"
	"biobuzz/sim"
)

const Main_HELP = "Robot sims + robot profile database.   bb sim <command> [options]\n\nPROFILE (the database a game simulator reads: data/robot_profile.db)\n  profile init [--example]          create/update the database (--example: fill empty inputs with\n                                    placeholder numbers so the sims can run; use a scratch --db)\n  profile report [--html]           what is filled, what is missing (--html: out/profile_report.html)\n  profile list [prefix]             every parameter with value, unit and source\n  profile get <name>                one entry (parameter, curve, surface, distribution or action)\n  profile set <key> <value>         set a parameter   [--std S] [--source measured|manual|game_manual]\n                                    [--note \"where it came from\"] stored with the value\n                                    [--unit U --description D] adds a parameter not in the catalog\n  profile set-dist <name> <kind> <mean> <std>     set an error distribution (normal, uniform, ...)\n  profile set-action <name> <mean_s> <std_s> <success 0-1>\n  profile clear <name>              empty a parameter, curve, surface, distribution or action again\n  profile set-meta <key> <value>    e.g. robot_name, team_number\n  profile import-monitor <folder>   HardwareMonitor sessions (adb pull /sdcard/FIRST/data/HardwareMonitor)\n  profile import-shots <file.csv>   real shot results  (template: data/templates/shots_template.csv)\n  profile import-poses <file.csv>   real localization checks (template: data/templates/poses_template.csv)\n  profile import-disconnects <file.csv>   disconnect log, one row per match or disconnect\n                                    (template: data/templates/disconnects_template.csv)\n  profile import-plant              the measured robot (data/sudoxe_plant.properties) into the profile\n  profile import-autotune [folder]  Turret Autotuner result (default: newest in ../tuning-data/turret-autotune)\n  profile export [--format json|csv] [--file path]   for programs that do not read SQLite\n  profile docs                      regenerate PROFILE.md (the data dictionary)\n\nSIMS (read the profile; --save writes results back into it)\n  sim drive          drivetrain: top speed, acceleration, current, move times, battery effect\n  sim launcher       flywheel spin-up/recovery, shooting table, Monte Carlo make probability\n  sim localization   odometry drift over a match\n  sim loop           loop timing: what reads/writes/your code cost per loop, and what slow or uneven\n                     loops cost in turn/move settle time, flywheel speed error and pose lag\n  sim esd            static charge on robot, field and tiles; discharges; brownouts, current surges/drops,\n                     impacts; disconnect chance per match vs humidity; a competition day on one field\n  sim turret         CODE IN THE LOOP: the robot's real TurretAutotuneEngine + TurretController on a sim\n                     CR-servo turret: autotune, steps, robot spinning, match aim, time to turn\n  sim flywheel       CODE IN THE LOOP: the robot's real Flywheel + ShotGate with TeamCode's FlywheelConstants:\n                     spin-up to the FLYWHEEL_VELOCITIES targets, 4-ball bursts with and without the gate\n  sim all            all of the above, in order\n\nPREDICTIONS (quick answers from the current profile)\n  predict shot --distance D [--ball pollen|nectar] [--battery V] [--bearing DEG]\n  predict drive --distance D [--strafe] [--battery V]\n  predict turn --angle DEG [--battery V]\n  predict loop [--sensor-reads N --motor-writes N --motor-reads N --servo-writes N --logic MS | --loop-ms MS]\n                                    loop time and turn/move accuracy now and with those changes\n  predict disconnect [--humidity RH] [--strap 0|1]   chance of a disconnect per match\n\nOPTIONS\n  --db PATH       profile database (default data/robot_profile.db)\n  --out DIR       reports and CSV output (default out)\n  --save          store sim results in the profile\n  --force         let a write replace a higher-priority value (e.g. overwrite a measurement)\n  --trials N      Monte Carlo trials per point (default 1000)\n  --seed N        random seed (default 1)\n  --assume        run on a copy (out/assumed_profile.db) with every missing input filled by a PLACEHOLDER\n                  example; real values are kept, results are marked placeholder, the shared profile is untouched\n  --loop-ms MS --loop-jitter F   robot loop time for the code-in-the-loop sims (default: control.loop_time_ms, else 20)\n"

func Main_main(argv []string) {
	var out *jrt.PrintStream
	if e := jrt.Try(func() { out = jrt.NewPrintStream_OutputStream_boolean_String(jrt.System_out, true, "UTF-8") }); e != nil {
		if !e.Is(jrt.UnsupportedEncodingException_class) {
			panic(e)
		}
		out = jrt.System_out
	}
	if thrown := jrt.Try(func() {
		code := Main_run(argv, out)
		jrt.System_exit(code)
	}); thrown != nil {
		if thrown.Is(sim.RobotParams_MissingInputsException_class) {
			e := thrown.Self.(*sim.RobotParams_MissingInputsException)
			out.Println_String(e.GetMessage())
			jrt.System_exit(2)
		} else if thrown.Is(jrt.Exception_class) {
			e := thrown
			out.Println_String("Error: " + jrt.Str(e.GetMessage()))
			if jrt.System_getenv_String("SIM_DEBUG") != jrt.NullString {
				e.PrintStackTrace(out)
			}
			jrt.System_exit(1)
		} else {
			panic(thrown)
		}
	}
}

func Main_run(argv []string, out *jrt.PrintStream) int32 {
	a := sim.NewArgs(argv)
	cmd := a.Pos(0)
	if cmd == jrt.NullString || jrt.String_equals_String(cmd, "help") || a.Flag("help") {
		out.Print_String(Main_HELP)
		return 0
	}
	dbPath := jrt.Paths_get(a.Str("db", "data/robot_profile.db"))
	outDir := jrt.Paths_get(a.Str("out", "out"))
	if a.Flag("assume") && (jrt.String_equals_String(cmd, "sim") || jrt.String_equals_String(cmd, "predict")) {
		dbPath = Main_assumed(dbPath, outDir, out)
	}
	sub := a.Pos(1)
	force := a.Flag("force")
	var code int32
	switch cmd {
	case "profile":
		code = Main_profile(a, sub, dbPath, outDir, force, out)
	case "sim":
		code = Main_sim(a, sub, dbPath, outDir, force, out, jrt.String_join_CharSequence_Array(" ", argv...))
	case "predict":
		code = Main_predict(a, sub, dbPath, out)
	default:
		out.Println_String("Unknown command '" + jrt.Str(cmd) + "'.\n")
		out.Print_String(Main_HELP)
		code = 1
	}
	unused := a.Unused()
	if !unused.IsEmpty() {
		out.Println_String("Note: ignored option(s) " + jrt.String_join_CharSequence_Iterable(", ", unused))
	}
	return code
}

func Main_assumed(dbPath, outDir *jrt.Path, out *jrt.PrintStream) *jrt.Path {
	if !jrt.Files_isRegularFile(dbPath) {
		panic(jrt.NewIllegalArgumentException("no profile at " + jrt.Str_Object(dbPath.ToAbsolutePath())))
	}
	jrt.Files_createDirectories(outDir)
	copy_ := outDir.Resolve_String("assumed_profile.db")
	jrt.Files_copy(dbPath, copy_, jrt.StandardCopyOption_REPLACE_EXISTING)
	var n int32
	func() {
		db := sim.ProfileDb_open(copy_)
		defer db.Close()
		sim.MeasuredPlant_writeTo(db, false)
		n = db.FillExamples()
	}()
	out.Println_String("--assume: running on " + jrt.Str_Object(copy_.ToAbsolutePath()) + " (" + jrt.Str_int(n) + " missing entries filled with PLACEHOLDER examples, real values kept, shared profile untouched)")
	out.Println()
	return copy_
}

func Main_profile(a *sim.Args, sub string, dbPath, outDir *jrt.Path, force bool, out *jrt.PrintStream) int32 {
	if sub == jrt.NullString {
		out.Print_String(Main_HELP)
		return 1
	}
	db := sim.ProfileDb_open(dbPath)
	defer db.Close()
	switch sub {
	case "init":
		out.Println_String("Profile ready: " + jrt.Str_Object(dbPath.ToAbsolutePath()))
		out.Println_String("  " + jrt.Str_int(sim.Catalog_PARAMS.Size()+sim.Catalog_CURVES.Size()+sim.Catalog_SURFACES.Size()+sim.Catalog_DISTS.Size()+sim.Catalog_ACTIONS.Size()) + " catalog entries (" + jrt.Str_int(sim.Catalog_PARAMS.Size()) + " parameters, " + jrt.Str_int(sim.Catalog_CURVES.Size()) + " curves, " + jrt.Str_int(sim.Catalog_SURFACES.Size()) + " surfaces, " + jrt.Str_int(sim.Catalog_DISTS.Size()) + " distributions, " + jrt.Str_int(sim.Catalog_ACTIONS.Size()) + " actions); game-manual values pre-filled.")
		if a.Flag("example") {
			sim.MeasuredPlant_writeTo(db, false)
			n := db.FillExamples()
			out.Println_String("  filled " + jrt.Str_int(n) + " empty entries with PLACEHOLDER example values (not your robot).")
			if dbPath.Normalize().EndsWith(jrt.Paths_get("data/robot_profile.db")) {
				out.Println_String("  Warning: that is the shared profile. Clear placeholders with 'profile clear <key>' as you add real data.")
			}
		}
		return 0
	case "report":
		sim.ProfileReport_text(db, out)
		if a.Flag("html") {
			f := outDir.Resolve_String("profile_report.html")
			sim.ProfileReport_html(db, f)
			out.Println_String("\n  HTML report: " + jrt.Str_Object(f.ToAbsolutePath()))
		}
		return 0
	case "list":
		var prefix string
		if a.Pos(2) != jrt.NullString {
			prefix = a.Pos(2)
		}
		for r := range db.Params(prefix).All() {
			var v string
			if r.Text() != jrt.NullString {
				v = r.Text()
			} else if !r.Value().Ok {
				v = "-"
			} else {
				v = sim.Csv_fmt(r.Value().Unbox())
			}
			var v2 any
			if r.SourceKind() == nil {
				v2 = ""
			} else {
				v2 = jrt.Obj(r.SourceKind().Id())
			}
			out.Printf_Locale_String_Array(jrt.Locale_ROOT, "  %-44s %14s %-10s %-12s%s%n", r.Key(), v, r.Unit(), v2, either[any](r.Required() && !r.HasData(), "  (required)", ""))
		}
		return 0
	case "get":
		return Main_get(db, a.Pos(2), out)
	case "set":
		key, val := Main_need(a.Pos(2), "profile set <key> <value>"), Main_need(a.Pos(3), "profile set <key> <value>")
		kind := sim.SourceKind_parse(a.Str("source", "manual"))
		if db.Param(key) == nil {
			if !a.Has("unit") {
				out.Println_String("'" + jrt.Str(key) + "' is not in the catalog. To add a team-specific parameter, also pass --unit and --description.")
				return 1
			}
			db.AddCustomParam(key, a.Str("unit", ""), a.Str("description", ""))
		}
		num := Main_parseNum(val)
		row := db.Param(key)
		if num.Ok && row.OutOfRange(num.Unbox()) {
			var v2 float64
			if !row.Min().Ok {
				v2 = jrt.Double_NaN
			} else {
				v2 = row.Min().Unbox()
			}
			v4 := jrt.Str(sim.Csv_fmt(v2))
			var v3 float64
			if !row.Max().Ok {
				v3 = jrt.Double_NaN
			} else {
				v3 = row.Max().Unbox()
			}
			out.Println_String("Warning: " + jrt.Str(val) + " is outside the usual range [" + v4 + ", " + jrt.Str(sim.Csv_fmt(v3)) + "] " + jrt.Str(row.Unit()) + " for " + jrt.Str(key) + ". Check the unit.")
		}
		var name2 string
		if a.Has("note") {
			name2 = a.Str("note", "")
		} else {
			name2 = "profile set"
		}
		src := db.AddSource(kind, name2, jrt.Str(key)+" = "+jrt.Str(val))
		var std jrt.Double
		if a.Has("std") {
			std = jrt.Double_valueOf(a.Num("std", jrt.Double_NaN))
		}
		w := db.SetParam(key, num, either(!num.Ok, val, jrt.NullString), std, src, force)
		var v2 string
		if w == sim.ProfileDb_Write_WRITTEN {
			v2 = jrt.Str(key) + " = " + jrt.Str(val) + " " + jrt.Str(row.Unit()) + " (" + jrt.Str(kind.Id()) + ")"
		} else {
			v2 = jrt.Str(key) + " kept: it already has a higher-priority value (" + jrt.Str(row.SourceKind().Id()) + "). Use --force to replace it."
		}
		out.Println_String(v2)
		return either[int32](w == sim.ProfileDb_Write_WRITTEN, 0, 1)
	case "set-dist":
		usage := "profile set-dist <name> <kind> <mean> <std>"
		name, kind := Main_need(a.Pos(2), usage), Main_need(a.Pos(3), usage)
		mean, std := Main_parseNum(Main_need(a.Pos(4), usage)), Main_parseNum(Main_need(a.Pos(5), usage))
		src := db.AddSource(sim.SourceKind_parse(a.Str("source", "manual")), "profile set-dist", jrt.String_join_CharSequence_Iterable(" ", a.Positional()))
		var min_ jrt.Double
		if a.Has("min") {
			min_ = jrt.Double_valueOf(a.Num("min", 0))
		}
		var max_ jrt.Double
		if a.Has("max") {
			max_ = jrt.Double_valueOf(a.Num("max", 0))
		}
		var mode jrt.Double
		if a.Has("mode") {
			mode = jrt.Double_valueOf(a.Num("mode", 0))
		}
		w := db.SetDist(name, kind, mean, std, min_, max_, mode, nil, src, force)
		out.Println_String(jrt.Str(name) + ": " + jrt.Str_Object(w))
		return either[int32](w == sim.ProfileDb_Write_WRITTEN, 0, 1)
	case "set-action":
		usage := "profile set-action <name> <mean_s> <std_s> <success 0-1>"
		name := Main_need(a.Pos(2), usage)
		src := db.AddSource(sim.SourceKind_parse(a.Str("source", "manual")), "profile set-action", jrt.String_join_CharSequence_Iterable(" ", a.Positional()))
		v3 := Main_parseNum(Main_need(a.Pos(3), usage))
		v4 := Main_parseNum(Main_need(a.Pos(4), usage))
		var minS jrt.Double
		if a.Has("min") {
			minS = jrt.Double_valueOf(a.Num("min", 0))
		}
		w := db.SetAction(name, v3, v4, minS, Main_parseNum(Main_need(a.Pos(5), usage)), src, force)
		out.Println_String(jrt.Str(name) + ": " + jrt.Str_Object(w))
		return either[int32](w == sim.ProfileDb_Write_WRITTEN, 0, 1)
	case "clear":
		key := Main_need(a.Pos(2), "profile clear <name>")
		kind := db.Clear(key)
		if kind == jrt.NullString {
			out.Println_String("No parameter, curve, surface, distribution or action named " + jrt.Str(key))
			return 1
		}
		out.Println_String(jrt.Str(kind) + " " + jrt.Str(key) + " cleared")
		return 0
	case "set-meta":
		db.PutMeta(Main_need(a.Pos(2), "profile set-meta <key> <value>"), Main_need(a.Pos(3), "profile set-meta <key> <value>"))
		return 0
	case "import-plant":
		out.Println_String(jrt.Str_int(sim.MeasuredPlant_writeTo(db, force)) + " values from Sim/data/sudoxe_plant.properties")
		return 0
	case "import-monitor":
		sim.MonitorImport_run(db, jrt.Paths_get(Main_need(a.Pos(2), "profile import-monitor <HardwareMonitor folder>")), out, force, outDir)
		return 0
	case "import-shots":
		sim.ObservationImport_importShots(db, jrt.Paths_get(Main_need(a.Pos(2), "profile import-shots <file.csv>")), out, force)
		return 0
	case "import-disconnects":
		sim.ObservationImport_importDisconnects(db, jrt.Paths_get(Main_need(a.Pos(2), "profile import-disconnects <file.csv>")), out, force)
		return 0
	case "import-autotune":
		var v5 string
		if a.Pos(2) == jrt.NullString {
			v5 = "../logs/TurretAutotune"
		} else {
			v5 = a.Pos(2)
		}
		return AutotuneImport_run(db, jrt.Paths_get(v5), out, force)
	case "import-poses":
		sim.ObservationImport_importPoses(db, jrt.Paths_get(Main_need(a.Pos(2), "profile import-poses <file.csv>")), out, force)
		return 0
	case "export":
		fmt := a.Str("format", "json")
		if jrt.String_equals_String(fmt, "json") {
			f := jrt.Paths_get(a.Str("file", outDir.Resolve_String("robot_profile.json").ToString()))
			sim.ProfileExport_json(db, f)
			out.Println_String("Wrote " + jrt.Str_Object(f.ToAbsolutePath()))
		} else if jrt.String_equals_String(fmt, "csv") {
			d := jrt.Paths_get(a.Str("file", outDir.Resolve_String("robot_profile_csv").ToString()))
			sim.ProfileExport_csv(db, d)
			out.Println_String("Wrote CSV tables to " + jrt.Str_Object(d.ToAbsolutePath()))
		} else {
			out.Println_String("--format must be json or csv")
			return 1
		}
		return 0
	case "docs":
		f := jrt.Paths_get(a.Str("file", "PROFILE.md"))
		jrt.Files_write(f, jrt.String_getBytes(sim.ProfileExport_docs(), jrt.StandardCharsets_UTF_8))
		out.Println_String("Wrote " + jrt.Str_Object(f.ToAbsolutePath()))
		return 0
	default:
		out.Println_String("Unknown profile command '" + jrt.Str(sub) + "'.")
		return 1
	}
}

func Main_get(db *sim.ProfileDb, name string, out *jrt.PrintStream) int32 {
	if name == jrt.NullString {
		out.Println_String("profile get <name>")
		return 1
	}
	p := db.Param(name)
	if p != nil {
		var v string
		if p.Text() != jrt.NullString {
			v = p.Text()
		} else if !p.Value().Ok {
			v = "(empty)"
		} else {
			v = sim.Csv_fmt(p.Value().Unbox())
		}
		v3 := jrt.Str(v)
		var v2 string
		if p.Std().Ok {
			v2 = "  +/- " + jrt.Str(sim.Csv_fmt(p.Std().Unbox()))
		}
		out.Println_String(jrt.Str(p.Key()) + " = " + v3 + " " + jrt.Str(p.Unit()) + v2)
		out.Println_String("  " + jrt.Str(p.Description()))
		var v4 string
		if p.SourceKind() != nil {
			v4 = ", source " + jrt.Str(p.SourceKind().Id()) + " (" + jrt.Str(p.SourceName()) + ", " + jrt.Str(p.Updated()) + ")"
		}
		out.Println_String("  role " + jrt.Str(p.Role()) + either(p.Required(), ", required", "") + v4)
		return 0
	}
	c := db.Curve(name)
	if c != nil {
		var v string
		if c.SourceKind() != nil {
			v = ", source " + jrt.Str(c.SourceKind().Id())
		}
		out.Println_String(jrt.Str(c.Name()) + ": " + jrt.Str(c.YName()) + " [" + jrt.Str(c.YUnit()) + "] vs " + jrt.Str(c.XName()) + " [" + jrt.Str(c.XUnit()) + "]" + v)
		out.Println_String("  " + jrt.Str(c.Description()))
		for q := range c.Points().All() {
			v3 := jrt.Str(sim.Csv_fmt(q[0]))
			v4 := jrt.Str(sim.Csv_fmt(q[1]))
			var v2 string
			if !jrt.Double_isNaN(q[2]) {
				v2 = "\t+/- " + jrt.Str(sim.Csv_fmt(q[2]))
			}
			out.Println_String("  " + v3 + "\t" + v4 + v2)
		}
		if c.Points().IsEmpty() {
			out.Println_String("  (no points yet)")
		}
		return 0
	}
	s := db.Surface(name)
	if s != nil {
		out.Println_String(jrt.Str(s.Name()) + ": " + jrt.Str(s.ZName()) + " [" + jrt.Str(s.ZUnit()) + "] by " + jrt.Str(s.XName()) + " [" + jrt.Str(s.XUnit()) + "] and " + jrt.Str(s.YName()) + " [" + jrt.Str(s.YUnit()) + "]")
		for q := range s.Points().All() {
			out.Println_String("  " + jrt.Str(sim.Csv_fmt(q[0])) + "\t" + jrt.Str(sim.Csv_fmt(q[1])) + "\t" + jrt.Str(sim.Csv_fmt(q[2])))
		}
		if s.Points().IsEmpty() {
			out.Println_String("  (no points yet)")
		}
		return 0
	}
	d := db.Dist(name)
	if d != nil {
		out.Println_String(jrt.Str(d.Name()) + ": " + d.ToDistribution().Describe() + " per " + jrt.Str(d.Per()))
		out.Println_String("  " + jrt.Str(d.Description()))
		return 0
	}
	ac := db.Action(name)
	if ac != nil {
		var v string
		if !ac.MeanTimeS().Ok {
			v = "(empty)"
		} else {
			v3 := jrt.Str(sim.Csv_fmt(ac.MeanTimeS().Unbox()))
			var v2 float64
			if !ac.StdTimeS().Ok {
				v2 = jrt.Double_NaN
			} else {
				v2 = ac.StdTimeS().Unbox()
			}
			v5 := jrt.Str(sim.Csv_fmt(v2))
			var v4 float64
			if !ac.SuccessProb().Ok {
				v4 = jrt.Double_NaN
			} else {
				v4 = ac.SuccessProb().Unbox()
			}
			v = v3 + " s +/- " + v5 + ", success " + jrt.Str(sim.Csv_fmt(v4))
		}
		out.Println_String(jrt.Str(ac.Name()) + ": " + v)
		out.Println_String("  " + jrt.Str(ac.Description()))
		return 0
	}
	out.Println_String("Nothing named " + jrt.Str(name) + " in the profile.")
	return 1
}

func Main_sim(a *sim.Args, sub string, dbPath, outDir *jrt.Path, force bool, out *jrt.PrintStream, command string) int32 {
	if sub == jrt.NullString {
		out.Print_String(Main_HELP)
		return 1
	}
	db := sim.ProfileDb_open(dbPath)
	defer db.Close()
	ctx := sim.NewSimContext(db, outDir, a.Flag("save"), force, jrt.D2L(a.Num("seed", 1)), a.Integer("trials", 1000), out, command)
	ctx.Args = a
	t0 := jrt.System_nanoTime()
	switch sub {
	case "drive":
		sim.DriveScenario_run(ctx)
	case "launcher":
		sim.LauncherScenario_run(ctx)
	case "localization":
		sim.LocalizationScenario_run(ctx)
	case "loop":
		sim.LoopTimingScenario_run(ctx)
	case "esd":
		sim.EsdScenario_run(ctx)
	case "turret":
		TurretScenario_run(ctx)
	case "flywheel":
		FlywheelCodeScenario_run(ctx)
	case "all":
		sim.DriveScenario_run(ctx)
		out.Println()
		sim.LocalizationScenario_run(ctx)
		out.Println()
		sim.LoopTimingScenario_run(ctx)
		out.Println()
		sim.LauncherScenario_run(ctx)
		out.Println()
		sim.EsdScenario_run(ctx)
		out.Println()
		TurretScenario_run(ctx)
		out.Println()
		FlywheelCodeScenario_run(ctx)
	default:
		out.Println_String("Unknown sim '" + jrt.Str(sub) + "' (drive, launcher, localization, loop, esd, turret, flywheel, all).")
		return 1
	}
	out.Printf_Locale_String_Array(jrt.Locale_ROOT, "Done in %.1f s.%n", float64(jrt.System_nanoTime()-t0)/1e9)
	return 0
}

func Main_predict(a *sim.Args, sub string, dbPath *jrt.Path, out *jrt.PrintStream) int32 {
	if sub == jrt.NullString {
		out.Print_String(Main_HELP)
		return 1
	}
	db := sim.ProfileDb_open(dbPath)
	defer db.Close()
	rp := sim.NewRobotParams(db)
	volts := a.Num("battery", jrt.Double_NaN)
	switch sub {
	case "shot":
		ball := a.Str("ball", "pollen")
		dist := a.Num("distance", jrt.Double_NaN)
		bearing := jrt.Math_toRadians(a.Num("bearing", 0))
		if dist != dist {
			panic(jrt.NewIllegalArgumentException("predict shot needs --distance (meters to the CELL center)"))
		}
		lp := rp.Launcher()
		cell := rp.Cell()
		var probe *sim.Battery
		if !(volts != volts) {
			probe = rp.Battery(volts)
		}
		var held float64
		if volts != volts {
			held = 1
		} else {
			held = rp.Req("robot.max_" + jrt.Str(ball) + "_held")
		}
		e := sim.LauncherScenario_errors(rp)
		rp.RequireAll()
		L := sim.NewLauncher(lp)
		s := sim.AimSolver_solve_Launcher_String_Aperture_double_double_DoubleUnaryOperator_double(L, ball, cell, dist, bearing, e.SpeedSigma(L, ball), e.AngleSigmaDeg())
		if !s.Reachable() {
			out.Printf_Locale_String_Array(jrt.Locale_ROOT, "%s from %.2f m: out of reach (max exit speed %.1f m/s)%n", jrt.String_toUpperCase(ball), dist, L.MaxExitSpeed(ball))
			return 0
		}
		p := sim.ShotPredictor_predict(L, ball, cell, s, bearing, jrt.Double_NaN, e, a.Integer("trials", 2000), sim.NewRng(jrt.D2L(a.Num("seed", 1))))
		out.Printf_Locale_String_Array(jrt.Locale_ROOT, "%s shot from %.2f m (bearing %.0f deg):%n", jrt.String_toUpperCase(ball), dist, jrt.Math_toDegrees(bearing))
		out.Printf_Locale_String_Array(jrt.Locale_ROOT, "  hood %.1f deg, flywheel %.0f rpm, exit speed %.2f m/s%n", s.HoodDeg(), s.Rpm(), s.ExitSpeed())
		out.Printf_Locale_String_Array(jrt.Locale_ROOT, "  scores with exit speed %.2f-%.2f m/s (+/-%.1f%%) and launch angle %.1f-%.1f deg%n", s.SpeedLow(), s.SpeedHigh(), 50*s.Tolerance(), s.HoodDeg()-s.AngleLowDeg(), s.HoodDeg()+s.AngleHighDeg())
		out.Printf_Locale_String_Array(jrt.Locale_ROOT, "  make probability %.1f%% (95%% interval %.1f-%.1f%%, %d trials); misses: %s%n", 100*p.Probability(), 100*p.Low95(), 100*p.High95(), p.Trials(), p.Outcomes())
		if probe != nil {
			count := max(1, int32(jrt.Math_round(held)))
			b := sim.LauncherScenario_burstMake(L, lp, probe.Fresh, volts, rp.ElectronicsCurrent(), ball, cell, s, e, count, max(200, a.Integer("trials", 2000)/2), sim.NewRng(jrt.D2L(a.Num("seed", 1))+1), dist)
			out.Printf_Locale_String_Array(jrt.Locale_ROOT, "  burst of %d on a %.2f V battery: %.1f%% per ball (+/-%.1f%%)%n", count, volts, 100*b[1], 100*b[2])
		}
		if !rp.Assumptions().IsEmpty() {
			out.Println_String("  assumptions: " + jrt.String_join_CharSequence_Iterable("; ", rp.Assumptions()))
		}
		if !rp.PlaceholderInputs().IsEmpty() {
			out.Println_String("  uses PLACEHOLDER inputs: " + jrt.String_join_CharSequence_Iterable(", ", rp.PlaceholderInputs()))
		}
		return 0
	case "drive", "turn":
		p := rp.Drive()
		probe := rp.Battery(volts)
		other := rp.ElectronicsCurrent()
		rp.RequireAll()
		voc := probe.OpenCircuitVolts()
		turn := jrt.String_equals_String(sub, "turn")
		var axis *sim.DriveTimePredictor_Axis
		if turn {
			axis = sim.DriveTimePredictor_Axis_TURN
		} else {
			axis = either(a.Flag("strafe"), sim.DriveTimePredictor_Axis_STRAFE, sim.DriveTimePredictor_Axis_FORWARD)
		}
		var amount float64
		if turn {
			amount = jrt.Math_toRadians(a.Num("angle", jrt.Double_NaN))
		} else {
			amount = a.Num("distance", jrt.Double_NaN)
		}
		if amount != amount {
			panic(jrt.NewIllegalArgumentException(either(turn, "predict turn needs --angle DEG", "predict drive needs --distance M")))
		}
		m := sim.DriveTimePredictor_timeTo(p, func() *sim.Battery { return rp.Battery(voc) }, other, axis, amount)
		overhead := rp.Opt("drive.path_overhead_factor", 1.0)
		var v2 any
		if turn {
			v2 = jrt.Str_double(a.Num("angle", 0)) + " deg"
		} else {
			v2 = jrt.Str_double(amount) + " m"
		}
		out.Printf_Locale_String_Array(jrt.Locale_ROOT, "%s %s on a %.2f V battery: %.2f s physics limit, about %.2f s with path overhead x%.2f%n", jrt.String_toLowerCase(axis.Name(), jrt.Locale_ROOT), v2, voc, m.TimeS(), m.TimeS()*overhead, overhead)
		var v3 float64
		if turn {
			v3 = jrt.Math_toDegrees(m.PeakSpeed())
		} else {
			v3 = m.PeakSpeed()
		}
		out.Printf_Locale_String_Array(jrt.Locale_ROOT, "  peak speed %.2f %s, peak drive current %.1f A, battery dips to %.2f V%n", v3, either[any](turn, "deg/s", "m/s"), m.PeakCurrentA(), m.MinBusV())
		if !rp.PlaceholderInputs().IsEmpty() {
			out.Println_String("  uses PLACEHOLDER inputs: " + jrt.String_join_CharSequence_Iterable(", ", rp.PlaceholderInputs()))
		}
		return 0
	case "loop":
		return sim.LoopTimingScenario_predict(db, a, out)
	case "disconnect":
		return sim.EsdScenario_predict(db, a, out)
	default:
		out.Println_String("Unknown prediction '" + jrt.Str(sub) + "' (shot, drive, turn, loop, disconnect).")
		return 1
	}
}

func Main_need(v, usage string) string {
	if v == jrt.NullString {
		panic(jrt.NewIllegalArgumentException("usage: " + jrt.Str(usage)))
	}
	return v
}

func Main_parseNum(s string) jrt.Double {
	var result jrt.Double
	if e := jrt.Try(func() { result = jrt.Double_valueOf(jrt.Double_parseDouble(s)) }); e != nil {
		if !e.Is(jrt.NumberFormatException_class) {
			panic(e)
		}
		return jrt.Double{}
	}
	return result
}
