package sim

import "biobuzz/jrt"

type ProfileReport_CategoryCount struct {
	Entries_        int32
	Filled_         int32
	Required_       int32
	RequiredFilled_ int32
	Placeholders_   int32
}

func NewProfileReport_CategoryCount(entries, filled, required, requiredFilled, placeholders int32) *ProfileReport_CategoryCount {
	return &ProfileReport_CategoryCount{Entries_: entries, Filled_: filled, Required_: required, RequiredFilled_: requiredFilled, Placeholders_: placeholders}
}

func (c *ProfileReport_CategoryCount) Entries() int32 { return c.Entries_ }

func (c *ProfileReport_CategoryCount) Filled() int32 { return c.Filled_ }

func (c *ProfileReport_CategoryCount) Required() int32 { return c.Required_ }

func (c *ProfileReport_CategoryCount) RequiredFilled() int32 { return c.RequiredFilled_ }

func (c *ProfileReport_CategoryCount) Placeholders() int32 { return c.Placeholders_ }

func (c *ProfileReport_CategoryCount) Equals(other any) bool {
	if c == other {
		return true
	}
	o, ok := other.(*ProfileReport_CategoryCount)
	if !ok {
		return false
	}
	return c.Entries_ == o.Entries_ && c.Filled_ == o.Filled_ && c.Required_ == o.Required_ && c.RequiredFilled_ == o.RequiredFilled_ && c.Placeholders_ == o.Placeholders_
}

func (c *ProfileReport_CategoryCount) HashCode() int32 {
	return jrt.Objects_hash(c.Entries_, c.Filled_, c.Required_, c.RequiredFilled_, c.Placeholders_)
}

func (c *ProfileReport_CategoryCount) ToString() string {
	return "CategoryCount[entries=" + jrt.Str_int(c.Entries_) + ", filled=" + jrt.Str_int(c.Filled_) + ", required=" + jrt.Str_int(c.Required_) + ", requiredFilled=" + jrt.Str_int(c.RequiredFilled_) + ", placeholders=" + jrt.Str_int(c.Placeholders_) + "]"
}

func ProfileReport_counts(all *jrt.List[*ProfileDb_Status], disabled *jrt.Set[string]) *jrt.Map[string, *ProfileReport_CategoryCount] {
	m := jrt.NewLinkedHashMap[string, []int32]()
	for c := range Catalog_CATEGORIES.All() {
		m.Put(c[0], make([]int32, 5))
	}
	for s := range all.All() {
		c := jrt.Map_computeIfAbsent(m, s.Category(), func(k string) []int32 { return make([]int32, 5) })
		c[0]++
		if s.HasData() {
			c[1]++
		}
		if ProfileReport_required(s.Name(), s.Required(), disabled) {
			c[2]++
		}
		if ProfileReport_required(s.Name(), s.Required(), disabled) && s.HasData() && s.SourceKind() != SourceKind_PLACEHOLDER {
			c[3]++
		}
		if s.HasData() && s.SourceKind() == SourceKind_PLACEHOLDER {
			c[4]++
		}
	}
	out := jrt.NewLinkedHashMap[string, *ProfileReport_CategoryCount]()
	jrt.Map_forEach(m, func(k string, c []int32) {
		if c[0] > 0 {
			out.Put(k, NewProfileReport_CategoryCount(c[0], c[1], c[2], c[3], c[4]))
		}
	})
	return out
}

func ProfileReport_disabledLaunchers(db *ProfileDb) *jrt.Set[string] {
	disabled := jrt.NewLinkedHashSet[string]()
	for ball := range Catalog_BALLS.All() {
		enabled := db.Value("launcher." + jrt.Str(ball) + ".enabled")
		if enabled.Ok && enabled.Unbox() == 0 {
			disabled.Add(ball)
		}
	}
	return disabled
}

func ProfileReport_required(name string, required bool, disabled *jrt.Set[string]) bool {
	if !required {
		return false
	}
	for ball := range disabled.All() {
		prefix := "launcher." + jrt.Str(ball) + "."
		if jrt.String_startsWith_String(name, prefix) && !jrt.String_equals_String(name, prefix+"enabled") {
			return false
		}
	}
	return true
}

func ProfileReport_text(db *ProfileDb, out *jrt.PrintStream) {
	all := db.Everything()
	disabled := ProfileReport_disabledLaunchers(db)
	counts := ProfileReport_counts(all, disabled)
	req, reqOk, ph, filled := int32(0), int32(0), int32(0), int32(0)
	out.Println_String("Robot profile: " + jrt.Str_Object(db.Path().ToAbsolutePath()))
	name := db.Meta("robot_name")
	var v string
	if !(name == jrt.NullString || jrt.String_isEmpty(name)) {
		v = ", robot " + jrt.Str(name)
	}
	v3 := jrt.Str(db.Meta("season"))
	v4 := jrt.Str(db.Meta("schema_version"))
	var v2 string
	if db.Meta("updated_utc") == jrt.NullString {
		v2 = "created " + jrt.Str(db.Meta("created_utc")) + ", no robot data yet"
	} else {
		v2 = "updated " + jrt.Str(db.Meta("updated_utc"))
	}
	out.Println_String("  season " + v3 + v + ", schema " + v4 + ", " + v2)
	out.Printf_String_Array("%n  %-14s %8s %9s %13s%n", "category", "entries", "filled", "required ok")
	for e := range jrt.Map_entrySet(counts).All() {
		c := e.GetValue()
		var v5 any
		if c.Placeholders() > 0 {
			v5 = "  (" + jrt.Str_int(c.Placeholders()) + " placeholder)"
		} else {
			v5 = ""
		}
		out.Printf_String_Array("  %-14s %8d %9d %8d / %-3d%s%n", e.GetKey(), c.Entries(), c.Filled(), c.RequiredFilled(), c.Required(), v5)
		req += c.Required()
		reqOk += c.RequiredFilled()
		ph += c.Placeholders()
		filled += c.Filled()
	}
	var v5 any
	if ph > 0 {
		v5 = "; " + jrt.Str_int(ph) + " placeholders"
	} else {
		v5 = ""
	}
	out.Printf_String_Array("%n  %d of %d entries have data; %d of %d required entries have real (non-placeholder) data%s.%n", filled, all.Size(), reqOk, req, v5)
	out.Println_String("  Observations: " + jrt.Str_int(db.Count("shot_observations")) + " shots, " + jrt.Str_int(db.Count("pose_observations")) + " pose checks, " + jrt.Str_int(db.Count("disconnect_observations")) + " disconnect-log rows.")
	if !disabled.IsEmpty() {
		out.Println_String("  Unsupported launcher ball types: " + jrt.String_join_CharSequence_Iterable(", ", disabled) + " (shot entries not required).")
	}
	missingInputs := jrt.Stream_collect(jrt.Stream_filter(jrt.List_stream(all), func(s *ProfileDb_Status) bool {
		return ProfileReport_required(s.Name(), s.Required(), disabled) && !s.HasData() && !("derived" == s.Role())
	}), jrt.Collectors_toList[*ProfileDb_Status]())
	missingDerived := jrt.Stream_collect(jrt.Stream_filter(jrt.List_stream(all), func(s *ProfileDb_Status) bool {
		return ProfileReport_required(s.Name(), s.Required(), disabled) && !s.HasData() && "derived" == s.Role()
	}), jrt.Collectors_toList[*ProfileDb_Status]())
	if !missingInputs.IsEmpty() {
		out.Println_String("\n  Still needed from you (inputs and measurements):")
		for s := range missingInputs.All() {
			out.Println_String("    " + jrt.Str(s.Type()) + "  " + jrt.Str(s.Name()))
		}
	}
	if !missingDerived.IsEmpty() {
		out.Println_String("\n  Filled by the sims once the inputs exist (sim all --save): " + jrt.Str_int(missingDerived.Size()) + " entries.")
	}
}

func ProfileReport_html(db *ProfileDb, file *jrt.Path) {
	all := db.Everything()
	disabled := ProfileReport_disabledLaunchers(db)
	counts := ProfileReport_counts(all, disabled)
	r := NewHtmlReport("Robot profile")
	v2 := jrt.Str(db.Meta("season"))
	var v string
	if db.Meta("updated_utc") == jrt.NullString {
		v = "created " + jrt.Str(db.Meta("created_utc"))
	} else {
		v = "updated " + jrt.Str(db.Meta("updated_utc"))
	}
	r.Paragraph(jrt.Str_Object(db.Path().ToAbsolutePath()) + " | season " + v2 + " | " + v)
	rows := jrt.NewArrayList[*jrt.List[string]]()
	jrt.Map_forEach(counts, func(k string, c *ProfileReport_CategoryCount) {
		rows.Add(jrt.Arrays_asList(k, jrt.Integer_toString(c.Entries()), jrt.Integer_toString(c.Filled()), jrt.Str_int(c.RequiredFilled())+" / "+jrt.Str_int(c.Required()), jrt.Integer_toString(c.Placeholders()), Catalog_categoryDescription(k)))
	})
	r.Heading("Completeness")
	r.Table(jrt.Arrays_asList("category", "entries", "filled", "required with real data", "placeholders", "what it is"), rows)
	if !disabled.IsEmpty() {
		r.Note("info", "Unsupported launcher ball types: "+jrt.String_join_CharSequence_Iterable(", ", disabled)+". Their shot entries are not required; historical data remains visible.")
	}
	missing := jrt.Stream_collect(jrt.Stream_filter(jrt.List_stream(all), func(s *ProfileDb_Status) bool {
		return ProfileReport_required(s.Name(), s.Required(), disabled) && !s.HasData()
	}), jrt.Collectors_toList[*ProfileDb_Status]())
	if !missing.IsEmpty() {
		r.Note("warn", jrt.Str_int(missing.Size())+" required entries are still empty: "+jrt.String_join_CharSequence_Iterable(", ", jrt.Stream_collect(jrt.Stream_map(jrt.List_stream(missing), (*ProfileDb_Status).Name), jrt.Collectors_toList[string]())))
	}
	r.Heading("Parameters")
	prow := jrt.NewArrayList[*jrt.List[string]]()
	for p := range db.Params("").All() {
		var v3 string
		if p.Text() != jrt.NullString {
			v3 = p.Text()
		} else if p.Value().Ok {
			v3 = Csv_fmt(p.Value().Unbox())
		}
		var v4 string
		if p.Std().Ok {
			v4 = Csv_fmt(p.Std().Unbox())
		}
		var v5 string
		if p.SourceKind() != nil {
			v5 = p.SourceKind().Id()
		}
		prow.Add(jrt.Arrays_asList(p.Key(), v3, p.Unit(), v4, v5, p.Role(), either(ProfileReport_required(p.Key(), p.Required(), disabled), "yes", "")))
	}
	r.Table(jrt.Arrays_asList("key", "value", "unit", "std", "source", "role", "required"), prow)
	r.Heading("Curves")
	for c := range db.Curves_String("").All() {
		if !c.HasData() {
			continue
		}
		var v3 string
		if c.SourceKind() != nil {
			v3 = "  [" + jrt.Str(c.SourceKind().Id()) + "]"
		}
		ch := NewSvgChart(jrt.Str(c.Name())+v3, jrt.Str(c.XName())+" ("+jrt.Str(c.XUnit())+")", c.YUnit())
		band := jrt.Stream_mapToDouble(jrt.List_stream(c.Points()), func(p []float64) float64 { return p[2] }).ToArray()
		hasBand := jrt.Arrays_stream_doubleArray(band).AnyMatch(jrt.Double_isFinite)
		ch.Add(NewSvgChart_Series_String_doubleArray_doubleArray_doubleArray(c.YName(), c.Xs(), c.Ys(), either[[]float64](hasBand, band, nil)))
		r.Chart(ch)
	}
	r.Heading("Surfaces")
	for s := range db.Surfaces("").All() {
		if !s.HasData() {
			continue
		}
		var v3 string
		if s.SourceKind() != nil {
			v3 = "  [" + jrt.Str(s.SourceKind().Id()) + "]"
		}
		ch := NewSvgChart(jrt.Str(s.Name())+v3, jrt.Str(s.XName())+" ("+jrt.Str(s.XUnit())+")", s.ZUnit())
		byY := jrt.NewLinkedHashMap[jrt.Double, *jrt.List[[]float64]]()
		for p := range s.Points().All() {
			jrt.Map_computeIfAbsent(byY, jrt.Double_valueOf(p[1]), func(k jrt.Double) *jrt.List[[]float64] { return jrt.NewArrayList[[]float64]() }).Add(p)
		}
		jrt.Map_forEach(byY, func(y jrt.Double, pts *jrt.List[[]float64]) {
			ch.Add(NewSvgChart_Series_String_doubleArray_doubleArray(jrt.Str(s.YName())+" "+jrt.Str(Csv_fmt(y.Unbox()))+" "+jrt.Str(s.YUnit()), jrt.Stream_mapToDouble(jrt.List_stream(pts), func(p []float64) float64 { return p[0] }).ToArray(), jrt.Stream_mapToDouble(jrt.List_stream(pts), func(p []float64) float64 { return p[2] }).ToArray()))
		})
		r.Chart(ch)
	}
	r.Heading("Distributions")
	drow := jrt.NewArrayList[*jrt.List[string]]()
	for d := range db.Dists("").All() {
		var v3 string
		if d.Kind() != jrt.NullString {
			v3 = d.Kind()
		}
		var v4 string
		if d.Mean().Ok {
			v4 = Csv_fmt(d.Mean().Unbox())
		}
		var v5 string
		if d.Std().Ok {
			v5 = Csv_fmt(d.Std().Unbox())
		}
		var v6 string
		if d.Per() != jrt.NullString {
			v6 = d.Per()
		}
		var v7 string
		if len(d.Samples()) != 0 {
			v7 = jrt.Integer_toString(int32(len(d.Samples())))
		}
		var v8 string
		if d.SourceKind() != nil {
			v8 = d.SourceKind().Id()
		}
		drow.Add(jrt.Arrays_asList(d.Name(), v3, v4, v5, d.Unit(), v6, v7, v8))
	}
	r.Table(jrt.Arrays_asList("name", "kind", "mean", "std", "unit", "per", "samples", "source"), drow)
	r.Heading("Actions")
	arow := jrt.NewArrayList[*jrt.List[string]]()
	for a := range db.Actions("").All() {
		var v3 string
		if a.MeanTimeS().Ok {
			v3 = Csv_fmt(a.MeanTimeS().Unbox())
		}
		var v4 string
		if a.StdTimeS().Ok {
			v4 = Csv_fmt(a.StdTimeS().Unbox())
		}
		var v5 string
		if a.SuccessProb().Ok {
			v5 = Csv_fmt(a.SuccessProb().Unbox())
		}
		var v6 string
		if a.SourceKind() != nil {
			v6 = a.SourceKind().Id()
		}
		arow.Add(jrt.Arrays_asList(a.Name(), v3, v4, v5, v6, a.Description()))
	}
	r.Table(jrt.Arrays_asList("action", "mean s", "std s", "success", "source", "description"), arow)
	r.Write(file)
}
