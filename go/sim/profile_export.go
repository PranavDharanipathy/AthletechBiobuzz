package sim

import "biobuzz/jrt"

func ProfileExport_kind(k *SourceKind) string {
	if k == nil {
		return jrt.NullString
	}
	return k.Id()
}

func ProfileExport_toMap(db *ProfileDb) *jrt.Map[string, any] {
	root := jrt.NewLinkedHashMap[string, any]()
	root.Put("format", ProfileSchema_FORMAT+"/"+jrt.Str_int(ProfileSchema_VERSION))
	root.Put("meta", db.AllMeta())
	params := jrt.NewLinkedHashMap[string, any]()
	for r := range db.Params("").All() {
		m := jrt.NewLinkedHashMap[string, any]()
		var v any
		if r.Text() != jrt.NullString {
			v = jrt.Obj(r.Text())
		} else {
			v = jrt.Obj(r.Value())
		}
		m.Put("value", v)
		m.Put("unit", jrt.Obj(r.Unit()))
		if r.Std().Ok {
			m.Put("std", jrt.Obj(r.Std()))
		}
		m.Put("source", jrt.Obj(ProfileExport_kind(r.SourceKind())))
		m.Put("role", jrt.Obj(r.Role()))
		m.Put("required", r.Required())
		m.Put("description", jrt.Obj(r.Description()))
		params.Put(r.Key(), m)
	}
	root.Put("parameters", params)
	curves := jrt.NewLinkedHashMap[string, any]()
	for r := range db.Curves_String("").All() {
		m := jrt.NewLinkedHashMap[string, any]()
		m.Put("x", jrt.Str(r.XName())+" ["+jrt.Str(r.XUnit())+"]")
		m.Put("y", jrt.Str(r.YName())+" ["+jrt.Str(r.YUnit())+"]")
		m.Put("source", jrt.Obj(ProfileExport_kind(r.SourceKind())))
		m.Put("role", jrt.Obj(r.Role()))
		m.Put("required", r.Required())
		m.Put("description", jrt.Obj(r.Description()))
		pts := jrt.NewArrayList[any]()
		for p := range r.Points().All() {
			var v float64
			if jrt.Double_isNaN(p[2]) {
				v = jrt.Double_NaN
			} else {
				v = p[2]
			}
			pts.Add(jrt.Arrays_asList(jrt.Double_valueOf(p[0]), jrt.Double_valueOf(p[1]), jrt.Double_valueOf(v)))
		}
		m.Put("points_x_y_ystd", pts)
		curves.Put(r.Name(), m)
	}
	root.Put("curves", curves)
	surfaces := jrt.NewLinkedHashMap[string, any]()
	for r := range db.Surfaces("").All() {
		m := jrt.NewLinkedHashMap[string, any]()
		m.Put("x", jrt.Str(r.XName())+" ["+jrt.Str(r.XUnit())+"]")
		m.Put("y", jrt.Str(r.YName())+" ["+jrt.Str(r.YUnit())+"]")
		m.Put("z", jrt.Str(r.ZName())+" ["+jrt.Str(r.ZUnit())+"]")
		m.Put("source", jrt.Obj(ProfileExport_kind(r.SourceKind())))
		m.Put("required", r.Required())
		m.Put("description", jrt.Obj(r.Description()))
		pts := jrt.NewArrayList[any]()
		for p := range r.Points().All() {
			pts.Add(jrt.Arrays_asList(jrt.Double_valueOf(p[0]), jrt.Double_valueOf(p[1]), jrt.Double_valueOf(p[2]), jrt.Double_valueOf(p[3])))
		}
		m.Put("points_x_y_z_zstd", pts)
		surfaces.Put(r.Name(), m)
	}
	root.Put("surfaces", surfaces)
	dists := jrt.NewLinkedHashMap[string, any]()
	for r := range db.Dists("").All() {
		m := jrt.NewLinkedHashMap[string, any]()
		m.Put("kind", jrt.Obj(r.Kind()))
		m.Put("unit", jrt.Obj(r.Unit()))
		m.Put("per", jrt.Obj(r.Per()))
		m.Put("mean", jrt.Obj(r.Mean()))
		m.Put("std", jrt.Obj(r.Std()))
		m.Put("min", jrt.Obj(r.Min()))
		m.Put("max", jrt.Obj(r.Max()))
		m.Put("mode", jrt.Obj(r.Mode()))
		if len(r.Samples()) > 0 {
			m.Put("samples", jrt.Obj(r.Samples()))
		}
		m.Put("source", jrt.Obj(ProfileExport_kind(r.SourceKind())))
		m.Put("required", r.Required())
		m.Put("description", jrt.Obj(r.Description()))
		dists.Put(r.Name(), m)
	}
	root.Put("distributions", dists)
	actions := jrt.NewLinkedHashMap[string, any]()
	for r := range db.Actions("").All() {
		m := jrt.NewLinkedHashMap[string, any]()
		m.Put("mean_time_s", jrt.Obj(r.MeanTimeS()))
		m.Put("std_time_s", jrt.Obj(r.StdTimeS()))
		m.Put("min_time_s", jrt.Obj(r.MinTimeS()))
		m.Put("success_prob", jrt.Obj(r.SuccessProb()))
		m.Put("source", jrt.Obj(ProfileExport_kind(r.SourceKind())))
		m.Put("required", r.Required())
		m.Put("description", jrt.Obj(r.Description()))
		actions.Put(r.Name(), m)
	}
	root.Put("actions", actions)
	obs := jrt.NewLinkedHashMap[string, any]()
	obs.Put("shots", db.Count("shot_observations"))
	obs.Put("poses", db.Count("pose_observations"))
	obs.Put("disconnect_log_rows", db.Count("disconnect_observations"))
	root.Put("observations", obs)
	return root
}

func ProfileExport_json(db *ProfileDb, file *jrt.Path) {
	jrt.Files_createDirectories(file.ToAbsolutePath().GetParent())
	jrt.Files_write(file, jrt.String_getBytes(Json_write_Object(ProfileExport_toMap(db))+"\n", jrt.StandardCharsets_UTF_8))
}

func ProfileExport_csv(db *ProfileDb, dir *jrt.Path) {
	rows := jrt.NewArrayList[[]any]()
	for r := range db.Params("").All() {
		var v any
		if r.Text() != jrt.NullString {
			v = jrt.Obj(r.Text())
		} else {
			v = jrt.Obj(r.Value())
		}
		rows.Add([]any{jrt.Obj(r.Key()), v, jrt.Obj(r.Unit()), jrt.Obj(r.Std()), jrt.Obj(ProfileExport_kind(r.SourceKind())), jrt.Obj(r.Role()), either[int32](r.Required(), 1, 0), jrt.Obj(r.Description())})
	}
	Csv_write(dir.Resolve_String("parameters.csv"), jrt.Arrays_asList("key", "value", "unit", "std", "source", "role", "required", "description"), rows)
	rows = jrt.NewArrayList[[]any]()
	for r := range db.Curves_String("").All() {
		for p := range r.Points().All() {
			rows.Add([]any{jrt.Obj(r.Name()), p[0], p[1], p[2], p[3], jrt.Obj(r.XUnit()), jrt.Obj(r.YUnit()), jrt.Obj(ProfileExport_kind(r.SourceKind()))})
		}
	}
	Csv_write(dir.Resolve_String("curve_points.csv"), jrt.Arrays_asList("curve", "x", "y", "y_std", "n", "x_unit", "y_unit", "source"), rows)
	rows = jrt.NewArrayList[[]any]()
	for r := range db.Surfaces("").All() {
		for p := range r.Points().All() {
			rows.Add([]any{jrt.Obj(r.Name()), p[0], p[1], p[2], p[3], jrt.Obj(r.XUnit()), jrt.Obj(r.YUnit()), jrt.Obj(r.ZUnit()), jrt.Obj(ProfileExport_kind(r.SourceKind()))})
		}
	}
	Csv_write(dir.Resolve_String("surface_points.csv"), jrt.Arrays_asList("surface", "x", "y", "z", "z_std", "x_unit", "y_unit", "z_unit", "source"), rows)
	rows = jrt.NewArrayList[[]any]()
	for r := range db.Dists("").All() {
		rows.Add([]any{jrt.Obj(r.Name()), jrt.Obj(r.Kind()), jrt.Obj(r.Unit()), jrt.Obj(r.Per()), jrt.Obj(r.Mean()), jrt.Obj(r.Std()), jrt.Obj(r.Min()), jrt.Obj(r.Max()), jrt.Obj(r.Mode()), int32(len(r.Samples())), jrt.Obj(ProfileExport_kind(r.SourceKind())), jrt.Obj(r.Description())})
	}
	Csv_write(dir.Resolve_String("distributions.csv"), jrt.Arrays_asList("name", "kind", "unit", "per", "mean", "std", "min", "max", "mode", "samples", "source", "description"), rows)
	rows = jrt.NewArrayList[[]any]()
	for r := range db.Actions("").All() {
		rows.Add([]any{jrt.Obj(r.Name()), jrt.Obj(r.MeanTimeS()), jrt.Obj(r.StdTimeS()), jrt.Obj(r.MinTimeS()), jrt.Obj(r.SuccessProb()), jrt.Obj(ProfileExport_kind(r.SourceKind())), jrt.Obj(r.Description())})
	}
	Csv_write(dir.Resolve_String("actions.csv"), jrt.Arrays_asList("name", "mean_time_s", "std_time_s", "min_time_s", "success_prob", "source", "description"), rows)
}

func ProfileExport_docs() string {
	sb := jrt.NewStringBuilder()
	sb.Append_String("# Robot profile database (`Sim/data/robot_profile.db`)\n\n<!-- Generated by `./bb profile docs` from go/sim/catalog.go. Do not edit by hand. -->\n\nOne SQLite file holds everything a game simulator needs to know about this robot: how fast it drives\nand accelerates, how that changes as the battery sags under current draw, how accurate its shots are,\nhow its believed position drifts, and how long each game action takes. Any language can read it\n(Python `sqlite3`, C# `Microsoft.Data.Sqlite`, JavaScript `better-sqlite3`/`sql.js`, Unity via a SQLite\nplugin, or the JSON/CSV export).\n\nEvery value records **where it came from** (`source_kind`). Higher priority wins, so a sim never\noverwrites a measurement:\n\n| source_kind | meaning | priority |\n|---|---|---|\n| `measured` | logged on the real robot (HardwareMonitor import, shot/pose logs, scale, stopwatch) | 5 |\n| `game_manual` | official BIOBUZZ Competition Manual | 5 |\n| `manual` | typed in by a person (spec sheet, CAD, estimate) | 4 |\n| `sim` | computed by the `Sim` module from real inputs | 3 |\n| `placeholder` | example numbers, or sim output computed from any placeholder input. **Never trust.** | 1 |\n\nAn empty value (`NULL`) means \"not known yet\". `v_missing` lists what is still needed.\n\n## Tables\n\n| table | one row per | key columns |\n|---|---|---|\n| `meta` | setting | `key`, `value` (format, schema_version, season, robot_name, frames, units...) |\n| `parameters` | single number or text | `key`, `value` / `text_value`, `unit`, `std_dev`, `role`, `required`, `source_id` |\n| `curves` + `curve_points` | 1-D lookup table y(x) | `curve`, `x`, `y`, `y_std`, `n`; interpolate linearly, hold the end values outside the range |\n| `surfaces` + `surface_points` | 2-D table z(x, y) | `surface`, `x`, `y`, `z`, `z_std`, `n`; bilinear between grid points |\n| `distributions` + `distribution_samples` | random error / variation | `kind` (normal, uniform, triangular, lognormal, empirical, constant), `mean`, `std_dev`, `min`, `max`, `mode`, `per` |\n| `actions` | timed game action | `mean_time_s`, `std_time_s`, `min_time_s`, `success_prob` |\n| `shot_observations` | real shot (make/miss) | `ball`, `distance_m`, rpm/hood/battery..., `result` |\n| `pose_observations` | real localization check | true vs estimated pose, `distance_driven_m`, `elapsed_s` |\n| `disconnect_observations` | logged match or disconnect | `match`, `type` (none or a disconnect kind), `match_time_s`, `outage_s`, `humidity_pct`, `cause` |\n| `sources` | batch of values | `kind`, `name`, `detail` (command, sessions, assumptions), `created_utc` |\n\nViews: `v_parameters` (parameters with their source), `v_everything` (one row per entry of any type with\n`has_data`), `v_missing` (required and still empty), `v_placeholders` (filled with placeholder data).\n\n`role`: `input` = a property you put in, `derived` = computed by the sims from the inputs, `measured` =\nfrom real-robot logs.\n\nCurve notes for game sims:\n- Where both exist, prefer a `*.measured_*` curve (real logs) over the sim curve at x values whose\n  `n` is large (about 20+ shots or checks per bin); fall back to the sim curve elsewhere.\n- Make-probability curves cover 0.5 m out to the field diagonal. Distances the robot cannot reach\n  are stored as 0, so holding the end value never invents makes.\n- `launcher.<ball>.hood_vs_distance` / `target_rpm_vs_distance` may hold two points 1 mm apart where\n  the best arc switches (a big hood change). Interpolate between neighbours as usual; the pair keeps\n  the two arcs from being mixed.\n\n## Reading it\n\n```python\nimport sqlite3\ndb = sqlite3.connect(\"robot_profile.db\")\ntop = db.execute(\"SELECT value FROM parameters WHERE key='drive.max_speed_mps'\").fetchone()[0]\npts = db.execute(\"SELECT x, y FROM curve_points WHERE curve='drive.time_to_distance' ORDER BY x\").fetchall()\nmissing = db.execute(\"SELECT type, name FROM v_missing\").fetchall()\n```\n\n```csharp\nusing var c = new SqliteConnection(\"Data Source=robot_profile.db\"); c.Open();\nvar cmd = c.CreateCommand(); cmd.CommandText = \"SELECT value FROM parameters WHERE key = $k\";\ncmd.Parameters.AddWithValue(\"$k\", \"drive.max_speed_mps\"); var top = (double?)cmd.ExecuteScalar();\n```\n\nUnits are SI unless the name's suffix says otherwise (`_rpm`, `_deg`, `_dps`, `_mah`, `_ms`). Angles in the\ndata are degrees. Field frame: official FTC field coordinates (origin at the field center, +z up). Robot\nframe: +x forward, +y left, yaw counter-clockwise positive.\n\nHow a game sim typically uses it: drive moves with `drive.time_to_distance` x `drive.path_overhead_factor`\n(or `drive.time_to_distance_vs_battery` as the battery drains), shots with\n`launcher.<ball>.make_prob_vs_distance` / `burst_make_prob_vs_distance_battery` and\n`launcher.<ball>.burst_time_vs_battery_v`, intake/placing with `actions`, aim error from\n`localization.position_error_vs_time`, and randomness from `distributions`.\n\n## Contents\n")
	for cat := range Catalog_CATEGORIES.All() {
		c := cat[0]
		ps := jrt.Stream_collect(jrt.Stream_filter(jrt.List_stream(Catalog_PARAMS), func(p *Catalog_Param) bool { return jrt.String_equals_String(p.Category(), c) }), jrt.Collectors_toList[*Catalog_Param]())
		cs := jrt.Stream_collect(jrt.Stream_filter(jrt.List_stream(Catalog_CURVES), func(p *Catalog_Curve) bool { return jrt.String_equals_String(p.Category(), c) }), jrt.Collectors_toList[*Catalog_Curve]())
		ss := jrt.Stream_collect(jrt.Stream_filter(jrt.List_stream(Catalog_SURFACES), func(p *Catalog_Surface) bool { return jrt.String_equals_String(p.Category(), c) }), jrt.Collectors_toList[*Catalog_Surface]())
		ds := jrt.Stream_collect(jrt.Stream_filter(jrt.List_stream(Catalog_DISTS), func(p *Catalog_Dist) bool { return jrt.String_equals_String(p.Category(), c) }), jrt.Collectors_toList[*Catalog_Dist]())
		as := jrt.Stream_collect(jrt.Stream_filter(jrt.List_stream(Catalog_ACTIONS), func(p *Catalog_Action) bool { return jrt.String_equals_String(p.Category(), c) }), jrt.Collectors_toList[*Catalog_Action]())
		if ps.IsEmpty() && cs.IsEmpty() && ss.IsEmpty() && ds.IsEmpty() && as.IsEmpty() {
			continue
		}
		sb.Append_String("\n### `").Append_String(c).Append_String("`\n\n").Append_String(cat[1]).Append_String("\n\n")
		sb.Append_String("| type | name | unit | role | req | description |\n|---|---|---|---|---|---|\n")
		for p := range ps.All() {
			pre := ""
			if p.ExampleKind() == SourceKind_GAME_MANUAL {
				pre = "**" + jrt.Str(Csv_fmt(p.Example().Unbox())) + "** (manual). "
			}
			sb.Append_String(ProfileExport_line("parameter", p.Key(), p.Unit(), p.Role().Id(), p.Required(), pre+jrt.Str(p.Description())))
		}
		for i := range cs.Size() {
			x := cs.Get(i)
			sb.Append_String(ProfileExport_line("curve", x.Name(), jrt.Str(x.XUnit())+" -> "+jrt.Str(x.YUnit()), x.Role().Id(), x.Required(), x.Description()))
		}
		for i := range ss.Size() {
			x := ss.Get(i)
			sb.Append_String(ProfileExport_line("surface", x.Name(), jrt.Str(x.XUnit())+", "+jrt.Str(x.YUnit())+" -> "+jrt.Str(x.ZUnit()), x.Role().Id(), x.Required(), x.Description()))
		}
		for i := range ds.Size() {
			x := ds.Get(i)
			sb.Append_String(ProfileExport_line("distribution", x.Name(), jrt.Str(x.Unit())+" per "+jrt.Str(x.Per()), x.Role().Id(), x.Required(), x.Description()))
		}
		for i := range as.Size() {
			x := as.Get(i)
			sb.Append_String(ProfileExport_line("action", x.Name(), "s", x.Role().Id(), x.Required(), x.Description()))
		}
	}
	return sb.ToString()
}

func ProfileExport_line(type_, name, unit, role string, req bool, desc string) string {
	return "| " + jrt.Str(type_) + " | `" + jrt.Str(name) + "` | " + jrt.String_replace_CharSequence_CharSequence(unit, "|", "\\|") + " | " + jrt.Str(role) + " | " + either(req, "yes", "") + " | " + jrt.String_replace_CharSequence_CharSequence(desc, "|", "\\|") + " |\n"
}
