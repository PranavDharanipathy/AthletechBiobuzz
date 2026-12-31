package sim

import "biobuzz/jrt"

type SimContext struct {
	Db      *ProfileDb
	OutDir  *jrt.Path
	Save    bool
	Force   bool
	Seed    int64
	Trials  int32
	Log     *jrt.PrintStream
	Command string

	Args *Args
}

func NewSimContext(db *ProfileDb, outDir *jrt.Path, save, force bool, seed int64, trials int32, log *jrt.PrintStream, command string) *SimContext {
	return &SimContext{Db: db, OutDir: outDir, Save: save, Force: force, Seed: seed, Trials: trials, Log: log, Command: command}
}

type SimContext_Saver struct {
	Outer    *SimContext
	Rp       *RobotParams
	Name     string
	SourceId int64
	Written  *jrt.List[string]
	Kept     *jrt.List[string]
}

func NewSimContext_Saver(outer *SimContext, rp *RobotParams, name string) *SimContext_Saver {
	return &SimContext_Saver{Outer: outer, SourceId: -1, Written: jrt.NewArrayList[string](), Kept: jrt.NewArrayList[string](), Rp: rp, Name: name}
}

func (s *SimContext_Saver) Source() int64 {
	if s.SourceId < 0 {
		s.SourceId = s.Outer.Db.AddSource(s.Rp.OutputKind(), s.Name, s.Rp.Provenance(s.Outer.Command))
	}
	return s.SourceId
}

func (s *SimContext_Saver) Record(what string, w *ProfileDb_Write) {
	switch w {
	case ProfileDb_Write_WRITTEN:
		s.Written.Add(what)
	case ProfileDb_Write_KEPT_HIGHER_PRIORITY:
		s.Kept.Add(what)
	case ProfileDb_Write_UNKNOWN:
		panic(jrt.NewIllegalStateException_String(jrt.Str(what) + " is not in the profile catalog"))
	}
}

func (s *SimContext_Saver) Param(key string, value float64) {
	if !s.Outer.Save {
		return
	}
	s.Record(key, s.Outer.Db.SetParam(key, either(jrt.Double_isFinite(value), jrt.Double_valueOf(value), jrt.Double{}), jrt.NullString, jrt.Double{}, s.Source(), s.Outer.Force))
}

func (s *SimContext_Saver) Curve(name string, points *jrt.List[[]float64]) {
	if !s.Outer.Save {
		return
	}
	s.Record(name, s.Outer.Db.SetCurve(name, points, s.Source(), s.Outer.Force))
}

func (s *SimContext_Saver) Surface(name string, points *jrt.List[[]float64]) {
	if !s.Outer.Save {
		return
	}
	s.Record(name, s.Outer.Db.SetSurface(name, points, s.Source(), s.Outer.Force))
}

func (s *SimContext_Saver) Dist(name, kind string, mean, std float64) {
	if !s.Outer.Save {
		return
	}
	ok := jrt.Double_isFinite(mean) && jrt.Double_isFinite(std)
	s.Record(name, s.Outer.Db.SetDist(name, either(ok, kind, jrt.NullString), either(ok, jrt.Double_valueOf(mean), jrt.Double{}), either(ok, jrt.Double_valueOf(std), jrt.Double{}), jrt.Double{}, jrt.Double{}, jrt.Double{}, nil, s.Source(), s.Outer.Force))
}

func (s *SimContext_Saver) Action(name string, meanS, stdS, success float64) {
	if !s.Outer.Save {
		return
	}
	ok := jrt.Double_isFinite(meanS)
	s.Record(name, s.Outer.Db.SetAction(name, either(ok, jrt.Double_valueOf(meanS), jrt.Double{}), either(ok, jrt.Double_valueOf(stdS), jrt.Double{}), jrt.Double{}, either(ok, jrt.Double_valueOf(success), jrt.Double{}), s.Source(), s.Outer.Force))
}

func (s *SimContext_Saver) Kind() *SourceKind {
	return s.Rp.OutputKind()
}

func (s *SimContext_Saver) Report() {
	if !s.Outer.Save {
		s.Outer.Log.Println_String("  (not saved: add --save to store these results in " + jrt.Str_Object(s.Outer.Db.Path()) + ")")
		return
	}
	s.Outer.Log.Println_String("  saved " + jrt.Str_int(s.Written.Size()) + " entries to " + jrt.Str_Object(s.Outer.Db.Path()) + " as " + jrt.Str(s.Kind().Id()))
	if !s.Kept.IsEmpty() {
		s.Outer.Log.Println_String("  kept existing higher-priority values for: " + jrt.String_join_CharSequence_Iterable(", ", s.Kept) + " (use --force to overwrite)")
	}
}

func (s *SimContext) Saver(rp *RobotParams, name string) *SimContext_Saver {
	return NewSimContext_Saver(s, rp, name)
}
