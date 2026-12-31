package sim

import (
	"math"

	"biobuzz/jrt"
)

var MonitorImport_DRIVE_NAME = jrt.Pattern_compile("(?i)^(left|right)[_ ]?(front|back|rear)([_ ]?(motor|drive|wheel))?$|^(front|back|rear)[_ ]?(left|right)([_ ]?(motor|drive|wheel))?$|^(fl|fr|bl|br|lf|rf|lb|rb)([_ ]?(motor|drive))?$")

type MonitorImport_Session struct {
	Id_     string
	OpMode_ string
	Dir_    *jrt.Path
	T_      []float64
	Volts_  []float64
	Amps_   []float64
	LoopMs_ []float64
}

func NewMonitorImport_Session(id, opMode string, dir *jrt.Path, t, volts, amps, loopMs []float64) *MonitorImport_Session {
	return &MonitorImport_Session{Id_: id, OpMode_: opMode, Dir_: dir, T_: t, Volts_: volts, Amps_: amps, LoopMs_: loopMs}
}

func (s *MonitorImport_Session) Id() string { return s.Id_ }

func (s *MonitorImport_Session) OpMode() string { return s.OpMode_ }

func (s *MonitorImport_Session) Dir() *jrt.Path { return s.Dir_ }

func (s *MonitorImport_Session) T() []float64 { return s.T_ }

func (s *MonitorImport_Session) Volts() []float64 { return s.Volts_ }

func (s *MonitorImport_Session) Amps() []float64 { return s.Amps_ }

func (s *MonitorImport_Session) LoopMs() []float64 { return s.LoopMs_ }

func (s *MonitorImport_Session) Equals(other any) bool {
	if s == other {
		return true
	}
	o, ok := other.(*MonitorImport_Session)
	if !ok {
		return false
	}
	return jrt.Objects_equals(s.Id_, o.Id_) && jrt.Objects_equals(s.OpMode_, o.OpMode_) && jrt.Objects_equals(s.Dir_, o.Dir_) && jrt.Objects_equals(s.T_, o.T_) && jrt.Objects_equals(s.Volts_, o.Volts_) && jrt.Objects_equals(s.Amps_, o.Amps_) && jrt.Objects_equals(s.LoopMs_, o.LoopMs_)
}

func (s *MonitorImport_Session) HashCode() int32 {
	return jrt.Objects_hash(s.Id_, s.OpMode_, s.Dir_, s.T_, s.Volts_, s.Amps_, s.LoopMs_)
}

func (s *MonitorImport_Session) ToString() string {
	return "Session[id=" + jrt.Str(s.Id_) + ", opMode=" + jrt.Str(s.OpMode_) + ", dir=" + jrt.Str_Object(s.Dir_) + ", t=" + jrt.Str_Object(s.T_) + ", volts=" + jrt.Str_Object(s.Volts_) + ", amps=" + jrt.Str_Object(s.Amps_) + ", loopMs=" + jrt.Str_Object(s.LoopMs_) + "]"
}

func MonitorImport_findSessions(p *jrt.Path) *jrt.List[*jrt.Path] {
	out := jrt.NewArrayList[*jrt.Path]()
	if jrt.Files_isRegularFile(Csv_orGz(p.Resolve_String("system.csv"))) {
		out.Add(p)
		return out
	}
	root := p
	if jrt.Files_isDirectory(p.Resolve_String("sessions")) {
		root = p.Resolve_String("sessions")
	}
	if !jrt.Files_isDirectory(root) {
		panic(jrt.NewIOException("not a folder: " + jrt.Str_Object(p)))
	}
	func() {
		s := jrt.Files_list(root)
		defer jrt.Stream_close(s)
		jrt.Stream_forEach(jrt.Stream_sorted(jrt.Stream_filter(s, func(d *jrt.Path) bool { return jrt.Files_isRegularFile(Csv_orGz(d.Resolve_String("system.csv"))) })), func(x *jrt.Path) { out.Add(x) })
	}()
	return out
}

func MonitorImport_run(db *ProfileDb, path *jrt.Path, log *jrt.PrintStream, force bool, outDir *jrt.Path) {
	dirs := MonitorImport_findSessions(path)
	if dirs.IsEmpty() {
		panic(jrt.NewIOException("no HardwareMonitor sessions (folders with system.csv) under " + jrt.Str_Object(path)))
	}
	sessions := jrt.NewArrayList[*MonitorImport_Session]()
	for d := range dirs.All() {
		sessions.Add(MonitorImport_load(d))
	}
	log.Println_String("HardwareMonitor import: " + jrt.Str_int(sessions.Size()) + " session(s) from " + jrt.Str_Object(path))

	table := jrt.NewArrayList[*jrt.List[string]]()
	rs := jrt.NewArrayList[jrt.Double]()
	allPairs := jrt.NewArrayList[[]float64]()
	for s := range sessions.All() {
		pairs := jrt.NewArrayList[[]float64]()
		for i := 0; i < len(s.T()); i++ {
			if jrt.Double_isFinite(s.Volts()[i]) && jrt.Double_isFinite(s.Amps()[i]) {
				pairs.Add([]float64{s.Amps()[i], s.Volts()[i]})
			}
		}
		jrt.List_addAll(allPairs, pairs)
		x := jrt.Stream_mapToDouble(jrt.List_stream(pairs), func(q []float64) float64 { return q[0] }).ToArray()
		y := jrt.Stream_mapToDouble(jrt.List_stream(pairs), func(q []float64) float64 { return q[1] }).ToArray()
		rTxt := "not enough current variation"
		if len(x) >= 30 && Stats_percentile(x, 95)-Stats_percentile(x, 5) >= 2 {
			f := Stats_linearFit(x, y)
			r := -f.Slope()
			if r > 0 && r < 1 {
				rs.Add(jrt.Double_valueOf(r))
				rTxt = jrt.Str(Csv_fmt(MonitorImport_round(r, 4))) + " ohm (+/- " + jrt.Str(Csv_fmt(MonitorImport_round(f.SlopeStdErr(), 2))) + ", R^2 " + jrt.Str(Csv_fmt(MonitorImport_round(f.R2(), 2))) + ")"
			} else {
				rTxt = "fit rejected (" + jrt.Str(Csv_fmt(MonitorImport_round(r, 3))) + " ohm)"
			}
		}
		dur := 0.0
		if len(s.T()) > 0 {
			dur = s.T()[len(s.T())-1]
		}
		var v string
		if s.OpMode() != jrt.NullString {
			v = s.OpMode()
		}
		table.Add(jrt.Arrays_asList(s.Id(), v, Csv_fmt(MonitorImport_round(dur, 3)), jrt.Integer_toString(int32(len(x))), rTxt))
	}

	src := db.AddSource(SourceKind_MEASURED, "HardwareMonitor import", "Sessions: "+jrt.String_join_CharSequence_Iterable(", ", jrt.Stream_collect(jrt.Stream_map(jrt.List_stream(sessions), (*MonitorImport_Session).Id), jrt.Collectors_toList[string]()))+"\nFrom: "+jrt.Str_Object(path.ToAbsolutePath()))
	written, kept := jrt.NewArrayList[string](), jrt.NewArrayList[string]()
	w := NewMonitorImport_Writer(db, src, force, written, kept)

	if !rs.IsEmpty() {
		arr := jrt.Stream_mapToDouble(jrt.List_stream(rs), func(x jrt.Double) float64 { return x.Unbox() }).ToArray()
		r := Stats_percentile(arr, 50)
		var std jrt.Double
		if len(arr) > 1 {
			std = jrt.Double_valueOf(Stats_std(arr))
		}
		w.Param("battery.internal_resistance_ohm", r, std)
		log.Printf_String_Array("  battery internal resistance: %.4f ohm (median of %d session fits)%n", r, int32(len(arr)))
	} else {
		log.Println_String("  battery internal resistance: not enough current variation in these sessions (need a few amps of swing)")
	}
	sag := MonitorImport_bin(allPairs, 1.0, 5)
	w.Curve("battery.voltage_vs_current", sag)

	longest := jrt.Stream_max(jrt.List_stream(sessions), func(a, b *MonitorImport_Session) int32 {
		var v float64
		if len(a.T()) != 0 {
			v = a.T()[len(a.T())-1]
		}
		var v2 float64
		if len(b.T()) != 0 {
			v2 = b.T()[len(b.T())-1]
		}
		return jrt.Double_compare(v, v2)
	}).Get()
	vt := jrt.NewArrayList[[]float64]()
	for i := 0; i < len(longest.T()); i++ {
		if jrt.Double_isFinite(longest.Volts()[i]) {
			vt.Add([]float64{longest.T()[i], longest.Volts()[i]})
		}
	}
	vtBinned := MonitorImport_bin(vt, 2.0, 1)
	w.Curve("battery.voltage_vs_match_time", vtBinned)

	ends := jrt.NewArrayList[jrt.Double]()
	for s := range sessions.All() {
		if len(s.T()) == 0 || s.T()[len(s.T())-1] < 100 {
			continue
		}
		tail := MonitorImport_tail(s.Volts(), 20)
		if len(tail) > 0 {
			ends.Add(jrt.Double_valueOf(Stats_percentile(tail, 50)))
		}
	}
	if !ends.IsEmpty() {
		w.Param("battery.end_of_match_v", Stats_percentile(jrt.Stream_mapToDouble(jrt.List_stream(ends), func(x jrt.Double) float64 { return x.Unbox() }).ToArray(), 50), jrt.Double{})
	}

	amps := MonitorImport_concat(jrt.Stream_collect(jrt.Stream_map(jrt.List_stream(sessions), (*MonitorImport_Session).Amps), jrt.Collectors_toList[[]float64]()))
	volts := MonitorImport_concat(jrt.Stream_collect(jrt.Stream_map(jrt.List_stream(sessions), (*MonitorImport_Session).Volts), jrt.Collectors_toList[[]float64]()))
	loops := MonitorImport_concat(jrt.Stream_collect(jrt.Stream_map(jrt.List_stream(sessions), (*MonitorImport_Session).LoopMs), jrt.Collectors_toList[[]float64]()))
	if len(amps) > 0 {
		w.Param("power.avg_current_a", Stats_mean(amps), jrt.Double_valueOf(Stats_std(amps)))
		w.Param("power.peak_current_a", Stats_percentile(amps, 95), jrt.Double{})
	}
	if len(volts) > 0 {
		w.Param("power.min_battery_v", Stats_percentile(volts, 0), jrt.Double{})
	}
	if len(loops) > 0 {
		w.Param("control.loop_time_ms", Stats_mean(loops), jrt.Double_valueOf(Stats_std(loops)))
		w.Param("control.loop_time_p95_ms", Stats_percentile(loops, 95), jrt.Double{})
		sample := MonitorImport_subsample(loops, 2000)
		r := db.SetDist("control.loop_time_ms", "empirical", jrt.Double_valueOf(Stats_mean(loops)), jrt.Double_valueOf(Stats_std(loops)), jrt.Double_valueOf(Stats_percentile(loops, 0)), jrt.Double_valueOf(Stats_percentile(loops, 100)), jrt.Double{}, sample, src, force)
		either(r == ProfileDb_Write_WRITTEN, written, kept).Add("control.loop_time_ms (distribution)")
		log.Printf_String_Array("  loop time: %.2f ms average, %.2f ms p95 (%d samples)%n", Stats_mean(loops), Stats_percentile(loops, 95), int32(len(loops)))
	}
	if len(amps) > 0 {
		log.Printf_String_Array("  total current: %.1f A average, %.1f A p95%n", Stats_mean(amps), Stats_percentile(amps, 95))
	}

	parts := MonitorImport_loopParts(sessions, log)
	if parts != nil {
		parts.Write(w, db, src, force, written, kept)
	}

	topSpeed := MonitorImport_driveTopSpeed(db, sessions, log)
	if jrt.Double_isFinite(topSpeed) {
		w.Param("drive.measured_top_speed_mps", topSpeed, jrt.Double{})
	}

	var v3 string
	if !kept.IsEmpty() {
		v3 = "; kept higher-priority values for " + jrt.String_join_CharSequence_Iterable(", ", kept)
	}
	log.Println_String("  wrote " + jrt.Str_int(written.Size()) + " entries as measured" + v3)

	rep := NewHtmlReport("HardwareMonitor import")
	rep.Paragraph("Imported " + jrt.Str_int(sessions.Size()) + " session(s) from " + jrt.Str_Object(path.ToAbsolutePath()) + ".")
	rep.Table(jrt.Arrays_asList("session", "OpMode", "duration s", "V/I samples", "battery resistance fit"), table)
	rep.Chart(NewSvgChart("Battery voltage vs total current (binned)", "current (A)", "V").Add(MonitorImport_series("all sessions", sag)))
	rep.Chart(NewSvgChart("Battery voltage through "+jrt.Str(longest.Id()), "time (s)", "V").Add(MonitorImport_series("battery", vtBinned)))
	if len(loops) > 0 {
		hist := MonitorImport_histogram(loops, 30)
		rep.Chart(NewSvgChart("Loop time distribution", "loop time (ms)", "share of samples").ZeroBased().Add(MonitorImport_series("loops", hist)))
	}
	rep.Bullets(jrt.Stream_collect(jrt.Stream_map(jrt.List_stream(written), func(s string) string { return "saved " + jrt.Str(s) }), jrt.Collectors_toList[string]()))
	rep.Write(outDir.Resolve_String("import-monitor/report.html"))
	log.Println_String("  report: " + jrt.Str_Object(outDir.Resolve_String("import-monitor/report.html")))
}

type MonitorImport_Writer struct {
	Db_      *ProfileDb
	Src_     int64
	Force_   bool
	Written_ *jrt.List[string]
	Kept_    *jrt.List[string]
}

func NewMonitorImport_Writer(db *ProfileDb, src int64, force bool, written, kept *jrt.List[string]) *MonitorImport_Writer {
	return &MonitorImport_Writer{Db_: db, Src_: src, Force_: force, Written_: written, Kept_: kept}
}

func (w *MonitorImport_Writer) Db() *ProfileDb { return w.Db_ }

func (w *MonitorImport_Writer) Src() int64 { return w.Src_ }

func (w *MonitorImport_Writer) Force() bool { return w.Force_ }

func (w *MonitorImport_Writer) Written() *jrt.List[string] { return w.Written_ }

func (w *MonitorImport_Writer) Kept() *jrt.List[string] { return w.Kept_ }

func (w *MonitorImport_Writer) Equals(other any) bool {
	if w == other {
		return true
	}
	o, ok := other.(*MonitorImport_Writer)
	if !ok {
		return false
	}
	return jrt.Objects_equals(w.Db_, o.Db_) && w.Src_ == o.Src_ && w.Force_ == o.Force_ && jrt.Objects_equals(w.Written_, o.Written_) && jrt.Objects_equals(w.Kept_, o.Kept_)
}

func (w *MonitorImport_Writer) HashCode() int32 {
	return jrt.Objects_hash(w.Db_, w.Src_, w.Force_, w.Written_, w.Kept_)
}

func (w *MonitorImport_Writer) ToString() string {
	return "Writer[db=" + jrt.Str_Object(w.Db_) + ", src=" + jrt.Str_long(w.Src_) + ", force=" + jrt.Str_boolean(w.Force_) + ", written=" + jrt.Str_Object(w.Written_) + ", kept=" + jrt.Str_Object(w.Kept_) + "]"
}

func (w *MonitorImport_Writer) Param(key string, v float64, std jrt.Double) {
	if !jrt.Double_isFinite(v) {
		return
	}
	r := w.Db_.SetParam(key, jrt.Double_valueOf(v), jrt.NullString, std, w.Src_, w.Force_)
	either(r == ProfileDb_Write_WRITTEN, w.Written_, w.Kept_).Add(key)
}

func (w *MonitorImport_Writer) Curve(name string, pts *jrt.List[[]float64]) {
	if pts.IsEmpty() {
		return
	}
	r := w.Db_.SetCurve(name, pts, w.Src_, w.Force_)
	either(r == ProfileDb_Write_WRITTEN, w.Written_, w.Kept_).Add(name)
}

type MonitorImport_LoopParts struct {
	LogicMs, Cv, SpikeProb, JitterStd, SpikeMean, SpikeStd float64
	Ms, PerLoop                                            []float64
	Has                                                    []bool
}

func NewMonitorImport_LoopParts() *MonitorImport_LoopParts {
	return &MonitorImport_LoopParts{
		LogicMs:   jrt.Double_NaN,
		Cv:        jrt.Double_NaN,
		SpikeProb: jrt.Double_NaN,
		JitterStd: jrt.Double_NaN,
		SpikeMean: jrt.Double_NaN,
		SpikeStd:  jrt.Double_NaN,
		Ms:        make([]float64, len(MonitorImport_CLASSES)),
		PerLoop:   make([]float64, len(MonitorImport_CLASSES)),
		Has:       make([]bool, len(MonitorImport_CLASSES)),
	}
}

func (l *MonitorImport_LoopParts) Write(w *MonitorImport_Writer, db *ProfileDb, src int64, force bool, written, kept *jrt.List[string]) {
	w.Param("control.logic_time_ms", l.LogicMs, jrt.Double{})
	for k := range MonitorImport_CLASSES {
		if !l.Has[k] {
			continue
		}
		w.Param("control."+jrt.Str(MonitorImport_CLASSES[k])+"_ms", l.Ms[k], jrt.Double{})
		w.Param("control."+jrt.Str(MonitorImport_CLASSES[k])+"s_per_loop", l.PerLoop[k], jrt.Double{})
	}
	w.Param("control.io_latency_cv", l.Cv, jrt.Double{})
	w.Param("control.loop_spike_prob", l.SpikeProb, jrt.Double{})
	if jrt.Double_isFinite(l.JitterStd) {
		r := db.SetDist("control.loop_jitter_ms", "normal", jrt.Double_valueOf(0.0), jrt.Double_valueOf(l.JitterStd), jrt.Double{}, jrt.Double{}, jrt.Double{}, nil, src, force)
		either(r == ProfileDb_Write_WRITTEN, written, kept).Add("control.loop_jitter_ms (distribution)")
	}
	if jrt.Double_isFinite(l.SpikeMean) && jrt.Double_isFinite(l.SpikeStd) {
		r := db.SetDist("control.loop_spike_ms", "lognormal", jrt.Double_valueOf(l.SpikeMean), jrt.Double_valueOf(l.SpikeStd), jrt.Double{}, jrt.Double{}, jrt.Double{}, nil, src, force)
		either(r == ProfileDb_Write_WRITTEN, written, kept).Add("control.loop_spike_ms (distribution)")
	}
}

var MonitorImport_CLASSES = []string{"motor_read", "motor_write", "servo_write", "sensor_read", "other_read"}

func MonitorImport_classOf(type_ string, read bool) int32 {
	if type_ == jrt.NullString {
		return -1
	}
	switch type_ {
	case "DcMotor", "DcMotorEx":
		return either[int32](read, 0, 1)
	case "Servo", "CRServo":
		return either[int32](read, -1, 2)
	case "IMU", "ColorSensor", "DistanceSensor":
		return either[int32](read, 3, -1)
	case "TouchSensor", "DigitalChannel", "AnalogInput", "VoltageSensor":
		return either[int32](read, 4, -1)
	default:
		return -1
	}
}

func MonitorImport_loopParts(sessions *jrt.List[*MonitorImport_Session], log *jrt.PrintStream) *MonitorImport_LoopParts {
	logic, jitter, spikes := jrt.NewArrayList[jrt.Double](), jrt.NewArrayList[jrt.Double](), jrt.NewArrayList[jrt.Double]()
	loopSamples, spikeCount := int64(0), int64(0)
	lat := jrt.NewArrayList[*jrt.List[jrt.Double]]()
	for range MonitorImport_CLASSES {
		lat.Add(jrt.NewArrayList[jrt.Double]())
	}
	loopsWithEvents := 0.0
	for s := range sessions.All() {
		sys := Csv_read(s.Dir().Resolve_String("system.csv"))
		if sys.Has("loop_avg_ms") && sys.Has("hw_ms_per_loop") {
			for row := range sys.Rows.All() {
				l, h := sys.Num(row, "loop_avg_ms"), sys.Num(row, "hw_ms_per_loop")
				if jrt.Double_isFinite(l) && jrt.Double_isFinite(h) && l > 0 {
					logic.Add(jrt.Double_valueOf(fmax(0, l-h)))
				}
			}
		}
		lm := s.LoopMs()
		win := int32(10)
		for i := range lm {
			around := jrt.Arrays_copyOfRange(lm, max(0, int32(i)-win), min(int32(len(lm)), int32(i)+win+1))
			med := Stats_percentile(around, 50)
			if !(med > 0) {
				continue
			}
			loopSamples++
			if lm[i] > 2*med {
				spikeCount++
				spikes.Add(jrt.Double_valueOf(lm[i] - med))
			} else {
				jitter.Add(jrt.Double_valueOf(lm[i] - med))
			}
		}
		dev, ev := s.Dir().Resolve_String("devices.csv"), s.Dir().Resolve_String("events.csv")
		if !jrt.Files_isRegularFile(dev) || !jrt.Files_isRegularFile(Csv_orGz(ev)) {
			continue
		}
		types := jrt.NewHashMap[string, string]()
		dt := Csv_read(dev)
		for row := range dt.Rows.All() {
			types.Put(dt.Str(row, "name"), dt.Str(row, "type"))
		}
		et := Csv_read(ev)
		first, last := jrt.Double_NaN, jrt.Double_NaN
		for row := range et.Rows.All() {
			t := et.Num(row, "t_s")
			if jrt.Double_isFinite(t) {
				if first != first {
					first = t
				}
				last = t
			}
			read := "R" == et.Str(row, "kind")
			flagged := "1" == et.Str(row, "flag")
			if flagged {
				continue
			}
			k := MonitorImport_classOf(types.Get(et.Str(row, "device")), read)
			us := et.Num(row, "latency_us")
			if k >= 0 && jrt.Double_isFinite(us) {
				lat.Get(k).Add(jrt.Double_valueOf(us / 1000))
			}
		}
		var meanLoop float64
		if sys.Has("loop_avg_ms") {
			meanLoop = Stats_mean(jrt.Arrays_stream_doubleArray(sys.Column("loop_avg_ms")).Filter(jrt.Double_isFinite).ToArray())
		} else {
			meanLoop = Stats_mean(lm)
		}
		if jrt.Double_isFinite(first) && last > first && meanLoop > 0 {
			loopsWithEvents += (last - first) * 1000 / meanLoop
		}
	}
	if logic.IsEmpty() && loopsWithEvents == 0 {
		return nil
	}
	p := NewMonitorImport_LoopParts()
	if !logic.IsEmpty() {
		p.LogicMs = Stats_mean(jrt.Stream_mapToDouble(jrt.List_stream(logic), func(x jrt.Double) float64 { return x.Unbox() }).ToArray())
	}
	cvSum, cvW := 0.0, 0.0
	for k := range MonitorImport_CLASSES {
		a := jrt.Stream_mapToDouble(jrt.List_stream(lat.Get(int32(k))), func(x jrt.Double) float64 { return x.Unbox() }).ToArray()
		if len(a) == 0 || loopsWithEvents <= 0 {
			continue
		}
		p.Has[k] = true
		p.Ms[k] = Stats_mean(a)
		p.PerLoop[k] = float64(len(a)) / loopsWithEvents
		if len(a) > 1 && p.Ms[k] > 0 {
			cvSum += Stats_std(a) / p.Ms[k] * float64(len(a))
			cvW += float64(len(a))
		}
	}
	if cvW > 0 {
		p.Cv = cvSum / cvW
	}
	if loopSamples > 0 {
		p.SpikeProb = float64(spikeCount) / float64(loopSamples)
	}
	if jitter.Size() > 2 {
		p.JitterStd = Stats_std(jrt.Stream_mapToDouble(jrt.List_stream(jitter), func(x jrt.Double) float64 { return x.Unbox() }).ToArray())
	}
	if spikes.Size() > 2 {
		a := jrt.Stream_mapToDouble(jrt.List_stream(spikes), func(x jrt.Double) float64 { return x.Unbox() }).ToArray()
		p.SpikeMean = Stats_mean(a)
		p.SpikeStd = Stats_std(a)
	}
	sb := jrt.NewStringBuilder_String("  loop parts: logic " + jrt.Str(MonitorImport_fmt(p.LogicMs)) + " ms")
	for k := range MonitorImport_CLASSES {
		if p.Has[k] {
			sb.Append_String(", ").Append_String(jrt.String_replace_char_char(MonitorImport_CLASSES[k], '_', ' ')).Append_char(' ').Append_String(MonitorImport_fmt(p.PerLoop[k])).Append_String("/loop x ").Append_String(MonitorImport_fmt(p.Ms[k])).Append_String(" ms")
		}
	}
	log.Println_Object(sb)
	return p
}

func MonitorImport_fmt(v float64) string {
	return Csv_fmt(MonitorImport_round(v, 3))
}

func MonitorImport_load(dir *jrt.Path) *MonitorImport_Session {
	t := Csv_read(dir.Resolve_String("system.csv"))
	opMode := jrt.NullString
	summary := dir.Resolve_String("summary.json")
	if jrt.Files_isRegularFile(summary) {
		if e := jrt.Try(func() {
			j := Json_parse(jrt.NewString(jrt.Files_readAllBytes(summary), jrt.StandardCharsets_UTF_8))
			opMode = Json_str(jrt.Obj(Json_obj(j, "session")), "opMode")
		}); e != nil {
			if !e.Is(jrt.RuntimeException_class) {
				panic(e)
			}
		}
	}
	return NewMonitorImport_Session(dir.GetFileName().ToString(), opMode, dir, t.Column("t_s"), t.Column("battery_v"), t.Column("total_current_a"), func() []float64 {
		if t.Has("loop_ms") {
			return jrt.Arrays_stream_doubleArray(t.Column("loop_ms")).Filter(jrt.Double_isFinite).ToArray()
		}
		return make([]float64, 0)
	}())
}

func MonitorImport_driveTopSpeed(db *ProfileDb, sessions *jrt.List[*MonitorImport_Session], log *jrt.PrintStream) float64 {
	ticks := db.Value("drive.encoder_ticks_per_rev")
	wheel := db.Value("drive.wheel_diameter_m")
	gear := db.Value("drive.gear_ratio")
	if !ticks.Ok || !wheel.Ok {
		log.Println_String("  drive top speed: skipped (set drive.encoder_ticks_per_rev and drive.wheel_diameter_m)")
		return jrt.Double_NaN
	}
	namesRow := db.Param("drive.motor_names")
	var names *jrt.List[string]
	if namesRow != nil && namesRow.Text() != jrt.NullString {
		names = jrt.Stream_collect(jrt.Stream_filter(jrt.Stream_map(jrt.Arrays_stream_TArray(jrt.String_split_String(namesRow.Text(), ",")), func(x string) string { return jrt.String_trim(x) }), func(s string) bool { return !jrt.String_isEmpty(s) }), jrt.Collectors_toList[string]())
	}
	speeds := jrt.NewArrayList[jrt.Double]()
	for s := range sessions.All() {
		m := s.Dir().Resolve_String("motors.csv")
		if !jrt.Files_isRegularFile(Csv_orGz(m)) {
			continue
		}
		t := Csv_read(m)
		for row := range t.Rows.All() {
			name := t.Str(row, "motor")
			var drive bool
			if names != nil {
				drive = jrt.List_contains(names, name)
			} else {
				drive = MonitorImport_DRIVE_NAME.Matcher(name).Find()
			}
			v := t.Num(row, "velocity_tps")
			if drive && jrt.Double_isFinite(v) {
				speeds.Add(jrt.Double_valueOf(math.Abs(v)))
			}
		}
	}
	if speeds.Size() < 20 {
		log.Println_String("  drive top speed: no drive motor velocity samples found" + either(names == nil, " (set drive.motor_names)", ""))
		return jrt.Double_NaN
	}
	tps := Stats_percentile(jrt.Stream_mapToDouble(jrt.List_stream(speeds), func(x jrt.Double) float64 { return x.Unbox() }).ToArray(), 99)
	var g float64
	if !gear.Ok {
		g = 1
	} else {
		g = gear.Unbox()
	}
	mps := tps / ticks.Unbox() / g * jrt.Math_PI * wheel.Unbox()
	log.Printf_Locale_String_Array(jrt.Locale_ROOT, "  drive top speed seen: %.2f m/s (99th percentile of %d wheel samples)%n", mps, speeds.Size())
	return mps
}

func MonitorImport_bin(pts *jrt.List[[]float64], w float64, minN int32) *jrt.List[[]float64] {
	bins := jrt.NewTreeMap[jrt.Long, *Stats_Running]()
	for p := range pts.All() {
		jrt.Map_computeIfAbsent(bins, jrt.Long_valueOf(jrt.D2L(math.Floor(p[0]/w))), func(k jrt.Long) *Stats_Running { return NewStats_Running() }).Add(p[1])
	}
	out := jrt.NewArrayList[[]float64]()
	for e := range jrt.Map_entrySet(bins).All() {
		r := e.GetValue()
		if r.N() < int64(minN) {
			continue
		}
		out.Add([]float64{(float64(e.GetKey().Unbox()) + 0.5) * w, r.Mean(), r.Std(), float64(r.N())})
	}
	return out
}

func MonitorImport_histogram(v []float64, bins int32) *jrt.List[[]float64] {
	lo := Stats_percentile(v, 0)
	hi := Stats_percentile(v, 99.5)
	if !(hi > lo) {
		hi = lo + 1
	}
	w := (hi - lo) / float64(bins)
	c := make([]float64, bins)
	for _, x := range v {
		i := jrt.D2I(math.Floor((x - lo) / w))
		if i >= 0 && i < bins {
			c[i]++
		}
	}
	out := jrt.NewArrayList[[]float64]()
	for i := range bins {
		out.Add([]float64{lo + (float64(i)+0.5)*w, c[i] / float64(len(v))})
	}
	return out
}

func MonitorImport_tail(v []float64, n int32) []float64 {
	f := jrt.Arrays_stream_doubleArray(v).Filter(jrt.Double_isFinite).ToArray()
	return jrt.Arrays_copyOfRange(f, max(0, int32(len(f))-n), int32(len(f)))
}

func MonitorImport_concat(parts *jrt.List[[]float64]) []float64 {
	return jrt.Stream_flatMapToDouble(jrt.List_stream(parts), jrt.Arrays_stream_doubleArray).Filter(jrt.Double_isFinite).ToArray()
}

func MonitorImport_subsample(v []float64, max_ int32) []float64 {
	if int32(len(v)) <= max_ {
		return jrt.Array_clone(v)
	}
	out := make([]float64, max_)
	for i := range max_ {
		out[i] = v[int32(int64(i)*int64(len(v))/int64(max_))]
	}
	return out
}

func MonitorImport_round(v float64, sig int32) float64 {
	if !jrt.Double_isFinite(v) || v == 0 {
		return v
	}
	mag := jrt.Math_pow(10, float64(sig-1)-math.Floor(jrt.Math_log10(math.Abs(v))))
	return float64(jrt.Math_round(v*mag)) / mag
}

func MonitorImport_series(name string, pts *jrt.List[[]float64]) *SvgChart_Series {
	return NewSvgChart_Series_String_doubleArray_doubleArray(name, jrt.Stream_mapToDouble(jrt.List_stream(pts), func(p []float64) float64 { return p[0] }).ToArray(), jrt.Stream_mapToDouble(jrt.List_stream(pts), func(p []float64) float64 { return p[1] }).ToArray())
}
