package sim

import (
	"math"

	"biobuzz/jrt"
)

const ObservationImport_DIST_BIN float64 = 0.25

func ObservationImport_importShots(db *ProfileDb, csv *jrt.Path, log *jrt.PrintStream, force bool) {
	t := Csv_read(csv)
	v := jrt.Arrays_asList("ball", "distance_m", "result")
	for i := range v.Size() {
		col := v.Get(i)
		if !t.Has(col) {
			panic(jrt.NewIOException(jrt.Str_Object(csv) + ": missing column '" + jrt.Str(col) + "' (see data/templates/shots_template.csv)"))
		}
	}
	shots := jrt.NewArrayList[*ProfileDb_ShotObs]()
	line := int32(1)
	for r := range t.Rows.All() {
		line++
		ball := jrt.String_toLowerCase(t.Str(r, "ball"), jrt.Locale_ROOT)
		result := jrt.String_toLowerCase(t.Str(r, "result"), jrt.Locale_ROOT)
		dist := t.Num(r, "distance_m")
		if !jrt.List_contains(Catalog_BALLS, ball) {
			panic(jrt.NewIOException(jrt.Str_Object(csv) + " row " + jrt.Str_int(line) + ": ball must be one of " + jrt.Str_Object(Catalog_BALLS) + ", got '" + ball + "'"))
		}
		if !jrt.List_contains(ProfileDb_SHOT_RESULTS, result) {
			panic(jrt.NewIOException(jrt.Str_Object(csv) + " row " + jrt.Str_int(line) + ": result must be one of " + jrt.Str_Object(ProfileDb_SHOT_RESULTS)))
		}
		if !jrt.Double_isFinite(dist) {
			panic(jrt.NewIOException(jrt.Str_Object(csv) + " row " + jrt.Str_int(line) + ": distance_m is required"))
		}
		target := t.Str(r, "target")
		burst := t.Num(r, "shot_in_burst")
		var v2 jrt.Integer
		if jrt.Double_isFinite(burst) {
			v2 = jrt.Integer_valueOf(jrt.D2I(burst))
		}
		shots.Add(NewProfileDb_ShotObs(t.Str(r, "recorded"), ball, either(jrt.String_isEmpty(target), "cell", target), dist, ObservationImport_opt(t, r, "bearing_deg"), ObservationImport_opt(t, r, "robot_speed_mps"), ObservationImport_opt(t, r, "target_rpm"), ObservationImport_opt(t, r, "actual_rpm"), ObservationImport_opt(t, r, "hood_deg"), ObservationImport_opt(t, r, "turret_error_deg"), ObservationImport_opt(t, r, "battery_v"), v2, result, t.Str(r, "notes")))
	}
	src := db.AddSource(SourceKind_MEASURED, "shot log "+jrt.Str_Object(csv.GetFileName()), csv.ToAbsolutePath().ToString())
	db.AddShots(shots, src)
	log.Println_String("Imported " + jrt.Str_int(shots.Size()) + " shots from " + jrt.Str_Object(csv))
	ObservationImport_rebuildShotCurves(db, src, log, force)
}

func ObservationImport_opt(t *Csv_Table, r []string, col string) jrt.Double {
	v := t.Num(r, col)
	return either(jrt.Double_isFinite(v), jrt.Double_valueOf(v), jrt.Double{})
}

func ObservationImport_rebuildShotCurves(db *ProfileDb, src int64, log *jrt.PrintStream, force bool) {
	rpmErr, aimErr := jrt.NewArrayList[jrt.Double](), jrt.NewArrayList[jrt.Double]()
	for ball := range Catalog_BALLS.All() {
		all := db.Shots(ball, "cell")
		if all.IsEmpty() {
			continue
		}
		single := jrt.Stream_collect(jrt.Stream_filter(jrt.List_stream(all), func(s *ProfileDb_ShotObs) bool { return !s.ShotInBurst().Ok || s.ShotInBurst().Unbox() <= 1 }), jrt.Collectors_toList[*ProfileDb_ShotObs]())
		burst := jrt.Stream_collect(jrt.Stream_filter(jrt.List_stream(all), func(s *ProfileDb_ShotObs) bool { return s.ShotInBurst().Ok }), jrt.Collectors_toList[*ProfileDb_ShotObs]())
		ObservationImport_write(db, "launcher."+jrt.Str(ball)+".measured_make_prob_vs_distance", single, src, force, log)
		ObservationImport_write(db, "launcher."+jrt.Str(ball)+".measured_burst_make_prob_vs_distance", burst, src, force, log)
		for s := range all.All() {
			if s.TargetRpm().Ok && s.ActualRpm().Ok {
				rpmErr.Add(jrt.Double_valueOf(s.ActualRpm().Unbox() - s.TargetRpm().Unbox()))
			}
			if s.TurretErrorDeg().Ok {
				aimErr.Add(s.TurretErrorDeg())
			}
		}
	}
	if rpmErr.Size() >= 10 {
		v := jrt.Stream_mapToDouble(jrt.List_stream(rpmErr), func(x jrt.Double) float64 { return x.Unbox() }).ToArray()
		db.SetDist("launcher.rpm_error", "normal", jrt.Double_valueOf(Stats_mean(v)), jrt.Double_valueOf(Stats_std(v)), jrt.Double{}, jrt.Double{}, jrt.Double{}, nil, src, force)
		log.Printf_String_Array("  launcher.rpm_error: mean %.1f, std %.1f rpm (%d shots)%n", Stats_mean(v), Stats_std(v), int32(len(v)))
	}
	if aimErr.Size() >= 10 {
		v := jrt.Stream_mapToDouble(jrt.List_stream(aimErr), func(x jrt.Double) float64 { return x.Unbox() }).ToArray()
		db.SetDist("turret.aim_error_deg", "normal", jrt.Double_valueOf(Stats_mean(v)), jrt.Double_valueOf(Stats_std(v)), jrt.Double{}, jrt.Double{}, jrt.Double{}, nil, src, force)
		log.Printf_String_Array("  turret.aim_error_deg: mean %.2f, std %.2f deg (%d shots)%n", Stats_mean(v), Stats_std(v), int32(len(v)))
	}
}

func ObservationImport_write(db *ProfileDb, curve string, shots *jrt.List[*ProfileDb_ShotObs], src int64, force bool, log *jrt.PrintStream) {
	if shots.IsEmpty() {
		return
	}
	bins := jrt.NewTreeMap[jrt.Long, []int64]()
	for s := range shots.All() {
		b := jrt.Map_computeIfAbsent(bins, jrt.Long_valueOf(jrt.Math_round(s.DistanceM()/ObservationImport_DIST_BIN)), func(k jrt.Long) []int64 { return make([]int64, 2) })
		b[1]++
		if s.Made() {
			b[0]++
		}
	}
	pts := jrt.NewArrayList[[]float64]()
	for e := range jrt.Map_entrySet(bins).All() {
		k, n := e.GetValue()[0], e.GetValue()[1]
		if n < 3 {
			continue
		}
		pts.Add([]float64{float64(e.GetKey().Unbox()) * ObservationImport_DIST_BIN, float64(k) / float64(n), Stats_proportionStd(k, n), float64(n)})
	}
	if pts.IsEmpty() {
		log.Println_String("  " + jrt.Str(curve) + ": not enough shots per distance yet (need 3+ in a 0.25 m bin)")
		return
	}
	w := db.SetCurve(curve, pts, src, force)
	log.Println_String("  " + jrt.Str(curve) + ": " + jrt.Str_int(pts.Size()) + " distance bins from " + jrt.Str_int(shots.Size()) + " shots" + either(w == ProfileDb_Write_WRITTEN, "", " (kept existing)"))
}

func ObservationImport_importPoses(db *ProfileDb, csv *jrt.Path, log *jrt.PrintStream, force bool) {
	t := Csv_read(csv)
	v := jrt.Arrays_asList("true_x_m", "true_y_m", "est_x_m", "est_y_m")
	for i := range v.Size() {
		col := v.Get(i)
		if !t.Has(col) {
			panic(jrt.NewIOException(jrt.Str_Object(csv) + ": missing column '" + jrt.Str(col) + "' (see data/templates/poses_template.csv)"))
		}
	}
	poses := jrt.NewArrayList[*ProfileDb_PoseObs]()
	line := int32(1)
	for r := range t.Rows.All() {
		line++
		v2 := jrt.Arrays_asList("true_x_m", "true_y_m", "est_x_m", "est_y_m")
		for i := range v2.Size() {
			col := v2.Get(i)
			if !jrt.Double_isFinite(t.Num(r, col)) {
				panic(jrt.NewIOException(jrt.Str_Object(csv) + " row " + jrt.Str_int(line) + ": " + jrt.Str(col) + " must be a number"))
			}
		}
		poses.Add(NewProfileDb_PoseObs(t.Str(r, "recorded"), ObservationImport_opt(t, r, "elapsed_s"), ObservationImport_opt(t, r, "distance_driven_m"), t.Num(r, "true_x_m"), t.Num(r, "true_y_m"), ObservationImport_opt(t, r, "true_heading_deg"), t.Num(r, "est_x_m"), t.Num(r, "est_y_m"), ObservationImport_opt(t, r, "est_heading_deg"), t.Str(r, "notes")))
	}
	src := db.AddSource(SourceKind_MEASURED, "pose log "+jrt.Str_Object(csv.GetFileName()), csv.ToAbsolutePath().ToString())
	db.AddPoses(poses, src)
	log.Println_String("Imported " + jrt.Str_int(poses.Size()) + " pose checks from " + jrt.Str_Object(csv))

	all := db.Poses()
	byDist, byTime := jrt.NewTreeMap[jrt.Long, *Stats_Running](), jrt.NewTreeMap[jrt.Long, *Stats_Running]()
	for p := range all.All() {
		e2 := p.PositionError() * p.PositionError()
		if p.DistanceDrivenM().Ok {
			jrt.Map_computeIfAbsent(byDist, jrt.Long_valueOf(jrt.D2L(math.Floor(p.DistanceDrivenM().Unbox()/0.5))), func(k jrt.Long) *Stats_Running { return NewStats_Running() }).Add(e2)
		}
		if p.ElapsedS().Ok {
			jrt.Map_computeIfAbsent(byTime, jrt.Long_valueOf(jrt.D2L(math.Floor(p.ElapsedS().Unbox()/10))), func(k jrt.Long) *Stats_Running { return NewStats_Running() }).Add(e2)
		}
	}
	ObservationImport_rms(db, "localization.measured_position_error_vs_distance", byDist, 0.5, src, force, log)
	ObservationImport_rms(db, "localization.measured_position_error_vs_time", byTime, 10, src, force, log)
}

func ObservationImport_importDisconnects(db *ProfileDb, csv *jrt.Path, log *jrt.PrintStream, force bool) {
	t := Csv_read(csv)
	v := jrt.Arrays_asList("match", "type")
	for i := range v.Size() {
		col := v.Get(i)
		if !t.Has(col) {
			panic(jrt.NewIOException(jrt.Str_Object(csv) + ": missing column '" + jrt.Str(col) + "' (see data/templates/disconnects_template.csv)"))
		}
	}
	types := jrt.NewHashSet_Collection[string](Catalog_disconnectModeIds())
	types.Add("none")
	types.Add("other")
	rows := jrt.NewArrayList[*ProfileDb_DisconnectObs]()
	line := int32(1)
	for r := range t.Rows.All() {
		line++
		match, type_ := t.Str(r, "match"), t.Str(r, "type")
		if match == jrt.NullString || jrt.String_isEmpty(jrt.String_trim(match)) {
			panic(jrt.NewIOException(jrt.Str_Object(csv) + " row " + jrt.Str_int(line) + ": match is empty"))
		}
		if type_ == jrt.NullString {
			type_ = ""
		} else {
			type_ = jrt.String_toLowerCase(jrt.String_trim(type_), jrt.Locale_ROOT)
		}
		if !types.Contains(type_) {
			panic(jrt.NewIOException(jrt.Str_Object(csv) + " row " + jrt.Str_int(line) + ": type must be one of " + jrt.Str_Object(types)))
		}
		rows.Add(NewProfileDb_DisconnectObs(t.Str(r, "recorded"), jrt.String_trim(match), ObservationImport_opt(t, r, "match_time_s"), type_, ObservationImport_opt(t, r, "outage_s"), ObservationImport_opt(t, r, "humidity_pct"), t.Str(r, "cause"), t.Str(r, "notes")))
	}
	src := db.AddSource(SourceKind_MEASURED, "disconnect log "+jrt.Str_Object(csv.GetFileName()), csv.ToAbsolutePath().ToString())
	db.AddDisconnects(rows, src)
	log.Println_String("Imported " + jrt.Str_int(rows.Size()) + " disconnect-log rows from " + jrt.Str_Object(csv))

	all := db.Disconnects()
	perMatch := jrt.NewLinkedHashMap[string, []int32]()
	humidity := jrt.NewHashMap[string, jrt.Double]()
	outages := jrt.NewArrayList[jrt.Double]()
	for o := range all.All() {
		c := jrt.Map_computeIfAbsent(perMatch, o.Match, func(k string) []int32 { return make([]int32, 1) })
		if !("none" == o.Type) {
			c[0]++
			if o.OutageS.Ok {
				outages.Add(o.OutageS)
			}
		}
		if o.HumidityPct.Ok && !humidity.ContainsKey(o.Match) {
			humidity.Put(o.Match, o.HumidityPct)
		}
	}
	matches, withAny, events := perMatch.Size(), int32(0), int32(0)
	byRh := jrt.NewTreeMap[jrt.Long, []int64]()
	for e := range jrt.Map_entrySet(perMatch).All() {
		events += e.GetValue()[0]
		any_ := e.GetValue()[0] > 0
		if any_ {
			withAny++
		}
		rh := humidity.Get(e.GetKey())
		if rh.Ok {
			b := jrt.Map_computeIfAbsent(byRh, jrt.Long_valueOf(jrt.D2L(math.Floor(rh.Unbox()/10))), func(k jrt.Long) []int64 { return make([]int64, 2) })
			b[1]++
			if any_ {
				b[0]++
			}
		}
	}
	if matches == 0 {
		return
	}
	db.SetParam("disconnect.measured_per_match", jrt.Double_valueOf(float64(events)/float64(matches)), jrt.NullString, jrt.Double{}, src, force)
	db.SetParam("disconnect.measured_prob_per_match", jrt.Double_valueOf(float64(withAny)/float64(matches)), jrt.NullString, jrt.Double{}, src, force)
	log.Printf_Locale_String_Array(jrt.Locale_ROOT, "  %d matches, %d disconnects: %.2f per match, %.0f%% of matches had one%n", matches, events, float64(events)/float64(matches), 100.0*float64(withAny)/float64(matches))
	if outages.Size() >= 2 {
		a := jrt.Stream_mapToDouble(jrt.List_stream(outages), func(x jrt.Double) float64 { return x.Unbox() }).ToArray()
		db.SetDist("disconnect.measured_outage_s", "empirical", jrt.Double_valueOf(Stats_mean(a)), jrt.Double_valueOf(Stats_std(a)), jrt.Double_valueOf(Stats_percentile(a, 0)), jrt.Double_valueOf(Stats_percentile(a, 100)), jrt.Double{}, a, src, force)
	}
	pts := jrt.NewArrayList[[]float64]()
	for e := range jrt.Map_entrySet(byRh).All() {
		k, n := e.GetValue()[0], e.GetValue()[1]
		pts.Add([]float64{(float64(e.GetKey().Unbox()) + 0.5) * 10, float64(k) / float64(n), Stats_proportionStd(k, n), float64(n)})
	}
	if !pts.IsEmpty() {
		db.SetCurve("disconnect.measured_prob_vs_humidity", pts, src, force)
		log.Println_String("  disconnect.measured_prob_vs_humidity: " + jrt.Str_int(pts.Size()) + " humidity bins")
	}
}

func ObservationImport_rms(db *ProfileDb, curve string, bins *jrt.Map[jrt.Long, *Stats_Running], w float64, src int64, force bool, log *jrt.PrintStream) {
	pts := jrt.NewArrayList[[]float64]()
	for e := range jrt.Map_entrySet(bins).All() {
		if e.GetValue().N() < 2 {
			continue
		}
		pts.Add([]float64{(float64(e.GetKey().Unbox()) + 0.5) * w, math.Sqrt(e.GetValue().Mean()), jrt.Double_NaN, float64(e.GetValue().N())})
	}
	if pts.IsEmpty() {
		return
	}
	db.SetCurve(curve, pts, src, force)
	log.Println_String("  " + jrt.Str(curve) + ": " + jrt.Str_int(pts.Size()) + " bins")
}
