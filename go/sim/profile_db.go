package sim

import "biobuzz/jrt"

type ProfileDb struct {
	C     *jrt.Connection
	Path_ *jrt.Path
}

func NewProfileDb(c *jrt.Connection, path *jrt.Path) *ProfileDb { return &ProfileDb{C: c, Path_: path} }

type ProfileDb_Write struct {
	jrt.Enum
}

var (
	ProfileDb_Write_WRITTEN              = &ProfileDb_Write{jrt.NewEnum("WRITTEN", 0)}
	ProfileDb_Write_KEPT_HIGHER_PRIORITY = &ProfileDb_Write{jrt.NewEnum("KEPT_HIGHER_PRIORITY", 1)}
	ProfileDb_Write_UNKNOWN              = &ProfileDb_Write{jrt.NewEnum("UNKNOWN", 2)}
)

func ProfileDb_Write_values() []*ProfileDb_Write {
	return []*ProfileDb_Write{ProfileDb_Write_WRITTEN, ProfileDb_Write_KEPT_HIGHER_PRIORITY, ProfileDb_Write_UNKNOWN}
}

func ProfileDb_Write_valueOf(name string) *ProfileDb_Write {
	for _, e := range ProfileDb_Write_values() {
		if e.Name() == name {
			return e
		}
	}
	panic(jrt.NewIllegalArgumentException("No enum constant org.athletech.sim.config.ProfileDb.Write." + name))
}

func ProfileDb_open(path *jrt.Path) *ProfileDb {
	if e := jrt.Try(func() {
		parent := path.ToAbsolutePath().GetParent()
		if parent != nil {
			jrt.Files_createDirectories(parent)
		}
	}); e != nil {
		if !e.Is(jrt.IOException_class) {
			panic(e)
		}
		panic(jrt.NewSQLException_String_Throwable("cannot create folder for "+jrt.Str_Object(path)+": "+jrt.Str(e.GetMessage()), e))
	}
	c := jrt.DriverManager_getConnection("jdbc:sqlite:" + jrt.Str_Object(path.ToAbsolutePath()))
	db := NewProfileDb(c, path)
	db.Exec("PRAGMA foreign_keys = ON")
	db.Exec("PRAGMA busy_timeout = 5000")
	db.Migrate()
	if !(Catalog_fingerprint() == db.Meta("catalog_fingerprint")) {
		db.SyncCatalog()
		db.PutMeta("catalog_fingerprint", Catalog_fingerprint())
	}
	return db
}

func (pd *ProfileDb) Path() *jrt.Path { return pd.Path_ }

func (pd *ProfileDb) Close() {
	pd.C.Close()
}

func ProfileDb_now() string {
	return jrt.Instant_now().TruncatedTo(jrt.ChronoUnit_SECONDS).ToString()
}

func (pd *ProfileDb) Exec(sql string) {
	s := pd.C.CreateStatement()
	defer s.Close()
	s.Execute(sql)
}

func ProfileDb_Transaction[T any](pd *ProfileDb, body ProfileDb_SqlBody[T]) T {
	auto := pd.C.GetAutoCommit()
	if !auto {
		return body()
	}
	pd.C.SetAutoCommit(false)
	defer func() { pd.C.SetAutoCommit(auto) }()
	var result T
	if e := jrt.Try(func() {
		r := body()
		pd.C.Commit()
		result = r
	}); e != nil {
		if !(e.Is(jrt.SQLException_class) || e.Is(jrt.RuntimeException_class)) {
			panic(e)
		}
		pd.C.Rollback()
		panic(e)
	}
	return result
}

type ProfileDb_SqlBody[T any] = func() T

func (pd *ProfileDb) Migrate() {
	var version int32
	func() {
		s := pd.C.CreateStatement()
		defer s.Close()
		rs := s.ExecuteQuery("PRAGMA user_version")
		defer rs.Close()
		if rs.Next() {
			version = rs.GetInt_int(1)
		} else {
			version = 0
		}
	}()
	if version > ProfileSchema_VERSION {
		panic(jrt.NewSQLException_String(jrt.Str_Object(pd.Path_) + " was written by a newer version of the sim (schema " + jrt.Str_int(version) + ", this code understands " + jrt.Str_int(ProfileSchema_VERSION) + "). Update the Sim module."))
	}
	if version == ProfileSchema_VERSION {
		return
	}
	ProfileDb_Transaction(pd, func() any {
		for i := range ProfileSchema_DDL.Size() {
			ddl := ProfileSchema_DDL.Get(i)
			pd.Exec(ddl)
		}
		pd.Exec("PRAGMA user_version = " + jrt.Str_int(ProfileSchema_VERSION))
		pd.PutMetaIfAbsent("format", ProfileSchema_FORMAT)
		pd.PutMetaIfAbsent("created_utc", ProfileDb_now())
		pd.PutMetaIfAbsent("season", "BIOBUZZ (FTC 2026-2027)")
		pd.PutMetaIfAbsent("robot_name", "")
		pd.PutMetaIfAbsent("team_number", "")
		pd.PutMetaIfAbsent("units", "SI unless the name's suffix says otherwise (_rpm, _deg, _mah, _ms, ...).")
		pd.PutMetaIfAbsent("frames", "Field: official FTC field coordinates, origin at the field center, +z up. Robot: +x forward, +y left, yaw counter-clockwise positive. Angles in the data are degrees.")
		pd.PutMeta("schema_version", jrt.Integer_toString(ProfileSchema_VERSION))
		return nil
	})
}

func (pd *ProfileDb) SyncCatalog() int32 {
	return ProfileDb_Transaction(pd, func() jrt.Integer {
		var added int32
		manualSource := int64(-1)
		v := jrt.Arrays_asList("parameters", "curves", "surfaces", "distributions", "actions")
		for i := range v.Size() {
			table := v.Get(i)
			pd.Exec("UPDATE " + jrt.Str(table) + " SET in_catalog = 0")
		}
		for p := range Catalog_PARAMS.All() {
			exists := pd.Exists("parameters", "key", p.Key())
			if !exists {
				func() {
					ps := pd.C.PrepareStatement_String("INSERT INTO parameters(key, category, unit, role, required, description, min_valid, max_valid, in_catalog) VALUES (?,?,?,?,?,?,?,?,1)")
					defer ps.Close()
					ps.SetString(1, p.Key())
					ps.SetString(2, p.Category())
					ps.SetString(3, p.Unit())
					ps.SetString(4, p.Role().Id())
					ps.SetInt(5, either[int32](p.Required(), 1, 0))
					ps.SetString(6, p.Description())
					ProfileDb_setNullable(ps, 7, jrt.Double_valueOf(p.Min()))
					ProfileDb_setNullable(ps, 8, jrt.Double_valueOf(p.Max()))
					ps.ExecuteUpdate()
				}()
				added++
				if p.ExampleKind() == SourceKind_GAME_MANUAL && p.Example().Ok {
					if manualSource < 0 {
						manualSource = pd.AddSource(SourceKind_GAME_MANUAL, "FTC BIOBUZZ Competition Manual", "Sections 9 and 10, ftc-resources.firstinspires.org/ftc/game")
					}
					pd.WriteParam(p.Key(), p.Example(), jrt.NullString, jrt.Double{}, manualSource)
				}
			} else {
				func() {
					ps := pd.C.PrepareStatement_String("UPDATE parameters SET category=?, unit=?, role=?, required=?, description=?, min_valid=?, max_valid=?, in_catalog=1 WHERE key=?")
					defer ps.Close()
					ps.SetString(1, p.Category())
					ps.SetString(2, p.Unit())
					ps.SetString(3, p.Role().Id())
					ps.SetInt(4, either[int32](p.Required(), 1, 0))
					ps.SetString(5, p.Description())
					ProfileDb_setNullable(ps, 6, jrt.Double_valueOf(p.Min()))
					ProfileDb_setNullable(ps, 7, jrt.Double_valueOf(p.Max()))
					ps.SetString(8, p.Key())
					ps.ExecuteUpdate()
				}()
			}
		}
		for x := range Catalog_CURVES.All() {
			if !pd.Exists("curves", "name", x.Name()) {
				added++
			}
			pd.Upsert("INSERT INTO curves(name, category, x_name, x_unit, y_name, y_unit, role, required, description, in_catalog) VALUES (?,?,?,?,?,?,?,?,?,1) ON CONFLICT(name) DO UPDATE SET category=excluded.category, x_name=excluded.x_name, x_unit=excluded.x_unit, y_name=excluded.y_name, y_unit=excluded.y_unit, role=excluded.role, required=excluded.required, description=excluded.description, in_catalog=1", jrt.Obj(x.Name()), jrt.Obj(x.Category()), jrt.Obj(x.XName()), jrt.Obj(x.XUnit()), jrt.Obj(x.YName()), jrt.Obj(x.YUnit()), jrt.Obj(x.Role().Id()), either[int32](x.Required(), 1, 0), jrt.Obj(x.Description()))
		}
		for x := range Catalog_SURFACES.All() {
			if !pd.Exists("surfaces", "name", x.Name()) {
				added++
			}
			pd.Upsert("INSERT INTO surfaces(name, category, x_name, x_unit, y_name, y_unit, z_name, z_unit, role, required, description, in_catalog) VALUES (?,?,?,?,?,?,?,?,?,?,?,1) ON CONFLICT(name) DO UPDATE SET category=excluded.category, x_name=excluded.x_name, x_unit=excluded.x_unit, y_name=excluded.y_name, y_unit=excluded.y_unit, z_name=excluded.z_name, z_unit=excluded.z_unit, role=excluded.role, required=excluded.required, description=excluded.description, in_catalog=1", jrt.Obj(x.Name()), jrt.Obj(x.Category()), jrt.Obj(x.XName()), jrt.Obj(x.XUnit()), jrt.Obj(x.YName()), jrt.Obj(x.YUnit()), jrt.Obj(x.ZName()), jrt.Obj(x.ZUnit()), jrt.Obj(x.Role().Id()), either[int32](x.Required(), 1, 0), jrt.Obj(x.Description()))
		}
		for x := range Catalog_DISTS.All() {
			if !pd.Exists("distributions", "name", x.Name()) {
				added++
			}
			pd.Upsert("INSERT INTO distributions(name, category, unit, per, role, required, description, in_catalog) VALUES (?,?,?,?,?,?,?,1) ON CONFLICT(name) DO UPDATE SET category=excluded.category, unit=excluded.unit, per=excluded.per, role=excluded.role, required=excluded.required, description=excluded.description, in_catalog=1", jrt.Obj(x.Name()), jrt.Obj(x.Category()), jrt.Obj(x.Unit()), jrt.Obj(x.Per()), jrt.Obj(x.Role().Id()), either[int32](x.Required(), 1, 0), jrt.Obj(x.Description()))
		}
		for x := range Catalog_ACTIONS.All() {
			if !pd.Exists("actions", "name", x.Name()) {
				added++
			}
			pd.Upsert("INSERT INTO actions(name, category, role, required, description, in_catalog) VALUES (?,?,?,?,?,1) ON CONFLICT(name) DO UPDATE SET category=excluded.category, role=excluded.role, required=excluded.required, description=excluded.description, in_catalog=1", jrt.Obj(x.Name()), jrt.Obj(x.Category()), jrt.Obj(x.Role().Id()), either[int32](x.Required(), 1, 0), jrt.Obj(x.Description()))
		}
		v2 := jrt.Arrays_asList("parameters", "curves", "surfaces", "distributions", "actions")
		for i := range v2.Size() {
			table := v2.Get(i)
			pd.Exec("UPDATE " + jrt.Str(table) + " SET required = 0 WHERE in_catalog = 0")
		}
		return jrt.Integer_valueOf(added)
	}).Unbox()
}

func (pd *ProfileDb) FillExamples() int32 {
	return ProfileDb_Transaction(pd, func() jrt.Integer {
		src := pd.AddSource(SourceKind_PLACEHOLDER, "catalog example values", "profile init --example: generic FTC-robot numbers so the sims can run. Replace with real data.")
		var n int32
		for p := range Catalog_PARAMS.All() {
			if !p.Example().Ok || p.ExampleKind() != SourceKind_PLACEHOLDER {
				continue
			}
			r := pd.Param(p.Key())
			if r != nil && !r.Value().Ok && r.Text() == jrt.NullString {
				pd.WriteParam(p.Key(), p.Example(), jrt.NullString, jrt.Double{}, src)
				n++
			}
		}
		for d := range Catalog_DISTS.All() {
			if d.ExampleKind() == jrt.NullString {
				continue
			}
			r := pd.Dist(d.Name())
			if r != nil && r.Kind() == jrt.NullString {
				pd.WriteDist(d.Name(), d.ExampleKind(), d.ExampleMean(), d.ExampleStd(), jrt.Double{}, jrt.Double{}, jrt.Double{}, nil, src)
				n++
			}
		}
		for a := range Catalog_ACTIONS.All() {
			if !a.ExampleMeanS().Ok {
				continue
			}
			r := pd.Action(a.Name())
			if r != nil && !r.MeanTimeS().Ok {
				pd.WriteAction(a.Name(), a.ExampleMeanS(), a.ExampleStdS(), jrt.Double{}, a.ExampleSuccess(), src)
				n++
			}
		}
		return jrt.Integer_valueOf(n)
	}).Unbox()
}

func (pd *ProfileDb) Exists(table, keyCol, key string) bool {
	ps := pd.C.PrepareStatement_String("SELECT 1 FROM " + jrt.Str(table) + " WHERE " + jrt.Str(keyCol) + " = ?")
	defer ps.Close()
	ps.SetString(1, key)
	rs := ps.ExecuteQuery()
	defer rs.Close()
	return rs.Next()
}

func (pd *ProfileDb) Upsert(sql string, args ...any) {
	ps := pd.C.PrepareStatement_String(sql)
	defer ps.Close()
	for i := range args {
		ProfileDb_bind(ps, int32(i+1), args[i])
	}
	ps.ExecuteUpdate()
}

func ProfileDb_bind(ps *jrt.PreparedStatement, i int32, v any) {
	if v == nil {
		ps.SetNull(i, jrt.Types_NULL)
	} else if jrt.Is[float64](v) {
		ProfileDb_setNullable(ps, i, jrt.CastBox[float64](v))
	} else if jrt.Is[int32](v) {
		ps.SetInt(i, jrt.CastBox[int32](v).Unbox())
	} else if jrt.Is[int64](v) {
		ps.SetLong(i, jrt.CastBox[int64](v).Unbox())
	} else {
		ps.SetString(i, jrt.ToString(v))
	}
}

func ProfileDb_setNullable(ps *jrt.PreparedStatement, i int32, v jrt.Double) {
	if !v.Ok || jrt.Box_isNaN(v) || jrt.Box_isInfinite(v) {
		ps.SetNull(i, jrt.Types_REAL)
	} else {
		ps.SetDouble(i, v.Unbox())
	}
}

func ProfileDb_getNullable(rs *jrt.ResultSet, col string) jrt.Double {
	v := rs.GetDouble_String(col)
	return either(rs.WasNull(), jrt.Double{}, jrt.Double_valueOf(v))
}

func (pd *ProfileDb) PutMeta(key, value string) {
	pd.Upsert("INSERT INTO meta(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", jrt.Obj(key), jrt.Obj(value))
}

func (pd *ProfileDb) PutMetaIfAbsent(key, value string) {
	pd.Upsert("INSERT OR IGNORE INTO meta(key, value) VALUES (?, ?)", jrt.Obj(key), jrt.Obj(value))
}

func (pd *ProfileDb) Meta(key string) string {
	ps := pd.C.PrepareStatement_String("SELECT value FROM meta WHERE key = ?")
	defer ps.Close()
	ps.SetString(1, key)
	rs := ps.ExecuteQuery()
	defer rs.Close()
	if rs.Next() {
		return rs.GetString_int(1)
	}
	return jrt.NullString
}

func (pd *ProfileDb) AllMeta() *jrt.Map[string, string] {
	m := jrt.NewLinkedHashMap[string, string]()
	func() {
		s := pd.C.CreateStatement()
		defer s.Close()
		rs := s.ExecuteQuery("SELECT key, value FROM meta ORDER BY key")
		defer rs.Close()
		for rs.Next() {
			m.Put(rs.GetString_int(1), rs.GetString_int(2))
		}
	}()
	return m
}

func (pd *ProfileDb) AddSource(kind *SourceKind, name, detail string) int64 {
	ps := pd.C.PrepareStatement_String_int("INSERT INTO sources(kind, name, detail, created_utc) VALUES (?,?,?,?)", jrt.Statement_RETURN_GENERATED_KEYS)
	defer ps.Close()
	ps.SetString(1, kind.Id())
	ps.SetString(2, name)
	ps.SetString(3, detail)
	ps.SetString(4, ProfileDb_now())
	ps.ExecuteUpdate()
	rs := ps.GetGeneratedKeys()
	defer rs.Close()
	rs.Next()
	return rs.GetLong_int(1)
}

func (pd *ProfileDb) SourceKind(sourceId int64) *SourceKind {
	ps := pd.C.PrepareStatement_String("SELECT kind FROM sources WHERE id = ?")
	defer ps.Close()
	ps.SetLong(1, sourceId)
	rs := ps.ExecuteQuery()
	defer rs.Close()
	if !rs.Next() {
		panic(jrt.NewSQLException_String("no source with id " + jrt.Str_long(sourceId)))
	}
	return SourceKind_parse(rs.GetString_int(1))
}

type ProfileDb_SourceRow struct {
	Id_         int64
	Kind_       *SourceKind
	Name_       string
	Detail_     string
	CreatedUtc_ string
}

func NewProfileDb_SourceRow(id int64, kind *SourceKind, name, detail, createdUtc string) *ProfileDb_SourceRow {
	return &ProfileDb_SourceRow{Id_: id, Kind_: kind, Name_: name, Detail_: detail, CreatedUtc_: createdUtc}
}

func (s *ProfileDb_SourceRow) Id() int64 { return s.Id_ }

func (s *ProfileDb_SourceRow) Kind() *SourceKind { return s.Kind_ }

func (s *ProfileDb_SourceRow) Name() string { return s.Name_ }

func (s *ProfileDb_SourceRow) Detail() string { return s.Detail_ }

func (s *ProfileDb_SourceRow) CreatedUtc() string { return s.CreatedUtc_ }

func (s *ProfileDb_SourceRow) Equals(other any) bool {
	if s == other {
		return true
	}
	o, ok := other.(*ProfileDb_SourceRow)
	if !ok {
		return false
	}
	return s.Id_ == o.Id_ && jrt.Objects_equals(s.Kind_, o.Kind_) && jrt.Objects_equals(s.Name_, o.Name_) && jrt.Objects_equals(s.Detail_, o.Detail_) && jrt.Objects_equals(s.CreatedUtc_, o.CreatedUtc_)
}

func (s *ProfileDb_SourceRow) HashCode() int32 {
	return jrt.Objects_hash(s.Id_, s.Kind_, s.Name_, s.Detail_, s.CreatedUtc_)
}

func (s *ProfileDb_SourceRow) ToString() string {
	return "SourceRow[id=" + jrt.Str_long(s.Id_) + ", kind=" + jrt.Str_Object(s.Kind_) + ", name=" + jrt.Str(s.Name_) + ", detail=" + jrt.Str(s.Detail_) + ", createdUtc=" + jrt.Str(s.CreatedUtc_) + "]"
}

func (pd *ProfileDb) Sources() *jrt.List[*ProfileDb_SourceRow] {
	out := jrt.NewArrayList[*ProfileDb_SourceRow]()
	func() {
		s := pd.C.CreateStatement()
		defer s.Close()
		rs := s.ExecuteQuery("SELECT * FROM sources ORDER BY id")
		defer rs.Close()
		for rs.Next() {
			out.Add(NewProfileDb_SourceRow(rs.GetLong_String("id"), SourceKind_parse(rs.GetString_String("kind")), rs.GetString_String("name"), rs.GetString_String("detail"), rs.GetString_String("created_utc")))
		}
	}()
	return out
}

func (pd *ProfileDb) MayReplace(existingSourceId jrt.Long, newSource int64, force bool) bool {
	if force || !existingSourceId.Ok {
		return true
	}
	return pd.SourceKind(newSource).Priority >= pd.SourceKind(existingSourceId.Unbox()).Priority
}

func (pd *ProfileDb) CurrentSource(table, keyCol, key string) jrt.Long {
	ps := pd.C.PrepareStatement_String("SELECT source_id FROM " + jrt.Str(table) + " WHERE " + jrt.Str(keyCol) + " = ?")
	defer ps.Close()
	ps.SetString(1, key)
	rs := ps.ExecuteQuery()
	defer rs.Close()
	if !rs.Next() {
		return jrt.Long{}
	}
	v := rs.GetLong_int(1)
	return either(rs.WasNull(), jrt.Long{}, jrt.Long_valueOf(v))
}

func (pd *ProfileDb) Touch() {
	pd.PutMeta("updated_utc", ProfileDb_now())
}

type ProfileDb_ParamRow struct {
	Key_         string
	Category_    string
	Value_       jrt.Double
	Text_        string
	Unit_        string
	Std_         jrt.Double
	Min_         jrt.Double
	Max_         jrt.Double
	Role_        string
	Required_    bool
	InCatalog_   bool
	Description_ string
	SourceKind_  *SourceKind
	SourceName_  string
	Updated_     string
}

func NewProfileDb_ParamRow(key, category string, value jrt.Double, text, unit string, std, min_, max_ jrt.Double, role string, required, inCatalog bool, description string, sourceKind *SourceKind, sourceName, updated string) *ProfileDb_ParamRow {
	return &ProfileDb_ParamRow{
		Key_:         key,
		Category_:    category,
		Value_:       value,
		Text_:        text,
		Unit_:        unit,
		Std_:         std,
		Min_:         min_,
		Max_:         max_,
		Role_:        role,
		Required_:    required,
		InCatalog_:   inCatalog,
		Description_: description,
		SourceKind_:  sourceKind,
		SourceName_:  sourceName,
		Updated_:     updated,
	}
}

func (p *ProfileDb_ParamRow) Key() string { return p.Key_ }

func (p *ProfileDb_ParamRow) Category() string { return p.Category_ }

func (p *ProfileDb_ParamRow) Value() jrt.Double { return p.Value_ }

func (p *ProfileDb_ParamRow) Text() string { return p.Text_ }

func (p *ProfileDb_ParamRow) Unit() string { return p.Unit_ }

func (p *ProfileDb_ParamRow) Std() jrt.Double { return p.Std_ }

func (p *ProfileDb_ParamRow) Min() jrt.Double { return p.Min_ }

func (p *ProfileDb_ParamRow) Max() jrt.Double { return p.Max_ }

func (p *ProfileDb_ParamRow) Role() string { return p.Role_ }

func (p *ProfileDb_ParamRow) Required() bool { return p.Required_ }

func (p *ProfileDb_ParamRow) InCatalog() bool { return p.InCatalog_ }

func (p *ProfileDb_ParamRow) Description() string { return p.Description_ }

func (p *ProfileDb_ParamRow) SourceKind() *SourceKind { return p.SourceKind_ }

func (p *ProfileDb_ParamRow) SourceName() string { return p.SourceName_ }

func (p *ProfileDb_ParamRow) Updated() string { return p.Updated_ }

func (p *ProfileDb_ParamRow) Equals(other any) bool {
	if p == other {
		return true
	}
	o, ok := other.(*ProfileDb_ParamRow)
	if !ok {
		return false
	}
	return jrt.Objects_equals(p.Key_, o.Key_) && jrt.Objects_equals(p.Category_, o.Category_) && jrt.Objects_equals(p.Value_, o.Value_) && jrt.Objects_equals(p.Text_, o.Text_) && jrt.Objects_equals(p.Unit_, o.Unit_) && jrt.Objects_equals(p.Std_, o.Std_) && jrt.Objects_equals(p.Min_, o.Min_) && jrt.Objects_equals(p.Max_, o.Max_) && jrt.Objects_equals(p.Role_, o.Role_) && p.Required_ == o.Required_ && p.InCatalog_ == o.InCatalog_ && jrt.Objects_equals(p.Description_, o.Description_) && jrt.Objects_equals(p.SourceKind_, o.SourceKind_) && jrt.Objects_equals(p.SourceName_, o.SourceName_) && jrt.Objects_equals(p.Updated_, o.Updated_)
}

func (p *ProfileDb_ParamRow) HashCode() int32 {
	return jrt.Objects_hash(p.Key_, p.Category_, p.Value_, p.Text_, p.Unit_, p.Std_, p.Min_, p.Max_, p.Role_, p.Required_, p.InCatalog_, p.Description_, p.SourceKind_, p.SourceName_, p.Updated_)
}

func (p *ProfileDb_ParamRow) ToString() string {
	return "ParamRow[key=" + jrt.Str(p.Key_) + ", category=" + jrt.Str(p.Category_) + ", value=" + jrt.Str_Object(p.Value_) + ", text=" + jrt.Str(p.Text_) + ", unit=" + jrt.Str(p.Unit_) + ", std=" + jrt.Str_Object(p.Std_) + ", min=" + jrt.Str_Object(p.Min_) + ", max=" + jrt.Str_Object(p.Max_) + ", role=" + jrt.Str(p.Role_) + ", required=" + jrt.Str_boolean(p.Required_) + ", inCatalog=" + jrt.Str_boolean(p.InCatalog_) + ", description=" + jrt.Str(p.Description_) + ", sourceKind=" + jrt.Str_Object(p.SourceKind_) + ", sourceName=" + jrt.Str(p.SourceName_) + ", updated=" + jrt.Str(p.Updated_) + "]"
}

func (p *ProfileDb_ParamRow) HasData() bool { return p.Value_.Ok || p.Text_ != jrt.NullString }

func (p *ProfileDb_ParamRow) OutOfRange(v float64) bool {
	return p.Min_.Ok && v < p.Min_.Unbox() || p.Max_.Ok && v > p.Max_.Unbox()
}

const ProfileDb_PARAM_SELECT = "SELECT p.*, s.kind AS skind, s.name AS sname FROM parameters p LEFT JOIN sources s ON s.id = p.source_id"

func ProfileDb_paramRow(rs *jrt.ResultSet) *ProfileDb_ParamRow {
	kind := rs.GetString_String("skind")
	var v *SourceKind
	if kind != jrt.NullString {
		v = SourceKind_parse(kind)
	}
	return NewProfileDb_ParamRow(rs.GetString_String("key"), rs.GetString_String("category"), ProfileDb_getNullable(rs, "value"), rs.GetString_String("text_value"), rs.GetString_String("unit"), ProfileDb_getNullable(rs, "std_dev"), ProfileDb_getNullable(rs, "min_valid"), ProfileDb_getNullable(rs, "max_valid"), rs.GetString_String("role"), rs.GetInt_String("required") == 1, rs.GetInt_String("in_catalog") == 1, rs.GetString_String("description"), v, rs.GetString_String("sname"), rs.GetString_String("updated_utc"))
}

func (pd *ProfileDb) Param(key string) *ProfileDb_ParamRow {
	ps := pd.C.PrepareStatement_String(ProfileDb_PARAM_SELECT + " WHERE p.key = ?")
	defer ps.Close()
	ps.SetString(1, key)
	rs := ps.ExecuteQuery()
	defer rs.Close()
	if rs.Next() {
		return ProfileDb_paramRow(rs)
	}
	return nil
}

func (pd *ProfileDb) Params(prefix string) *jrt.List[*ProfileDb_ParamRow] {
	out := jrt.NewArrayList[*ProfileDb_ParamRow]()
	func() {
		ps := pd.C.PrepareStatement_String(ProfileDb_PARAM_SELECT + " WHERE p.key LIKE ? ORDER BY p.key")
		defer ps.Close()
		ps.SetString(1, jrt.Str(either(prefix == jrt.NullString, "", prefix))+"%")
		rs := ps.ExecuteQuery()
		defer rs.Close()
		for rs.Next() {
			out.Add(ProfileDb_paramRow(rs))
		}
	}()
	return out
}

func (pd *ProfileDb) Value(key string) jrt.Double {
	r := pd.Param(key)
	if r == nil {
		return jrt.Double{}
	}
	return r.Value()
}

func (pd *ProfileDb) SetParam(key string, value jrt.Double, text string, std jrt.Double, sourceId int64, force bool) *ProfileDb_Write {
	if !pd.Exists("parameters", "key", key) {
		return ProfileDb_Write_UNKNOWN
	}
	if !pd.MayReplace(pd.CurrentSource("parameters", "key", key), sourceId, force) {
		return ProfileDb_Write_KEPT_HIGHER_PRIORITY
	}
	pd.WriteParam(key, value, text, std, sourceId)
	pd.Touch()
	return ProfileDb_Write_WRITTEN
}

func (pd *ProfileDb) AddCustomParam(key, unit, description string) {
	pd.Upsert("INSERT OR IGNORE INTO parameters(key, category, unit, role, required, description, in_catalog) VALUES (?,?,?,?,0,?,0)", jrt.Obj(key), jrt.Obj(Catalog_category(key)), jrt.Obj(unit), "input", either(description == jrt.NullString, "", jrt.Obj(description)))
}

func (pd *ProfileDb) WriteParam(key string, value jrt.Double, text string, std jrt.Double, sourceId int64) {
	ps := pd.C.PrepareStatement_String("UPDATE parameters SET value=?, text_value=?, std_dev=?, source_id=?, updated_utc=? WHERE key=?")
	defer ps.Close()
	ProfileDb_setNullable(ps, 1, value)
	ps.SetString(2, text)
	ProfileDb_setNullable(ps, 3, std)
	ps.SetLong(4, sourceId)
	ps.SetString(5, ProfileDb_now())
	ps.SetString(6, key)
	ps.ExecuteUpdate()
}

func (pd *ProfileDb) ClearParam(key string) {
	pd.Upsert("UPDATE parameters SET value=NULL, text_value=NULL, std_dev=NULL, source_id=NULL, updated_utc=? WHERE key=?", ProfileDb_now(), jrt.Obj(key))
	pd.Touch()
}

func (pd *ProfileDb) Clear(name string) string {
	return ProfileDb_Transaction(pd, func() string {
		if pd.Exists("parameters", "key", name) {
			pd.ClearParam(name)
			return "parameter"
		}
		if pd.Exists("curves", "name", name) {
			pd.Upsert("DELETE FROM curve_points WHERE curve = ?", jrt.Obj(name))
			pd.Upsert("UPDATE curves SET source_id = NULL, updated_utc = ? WHERE name = ?", ProfileDb_now(), jrt.Obj(name))
			pd.Touch()
			return "curve"
		}
		if pd.Exists("surfaces", "name", name) {
			pd.Upsert("DELETE FROM surface_points WHERE surface = ?", jrt.Obj(name))
			pd.Upsert("UPDATE surfaces SET source_id = NULL, updated_utc = ? WHERE name = ?", ProfileDb_now(), jrt.Obj(name))
			pd.Touch()
			return "surface"
		}
		if pd.Exists("distributions", "name", name) {
			pd.Upsert("DELETE FROM distribution_samples WHERE distribution = ?", jrt.Obj(name))
			pd.Upsert("UPDATE distributions SET kind=NULL, mean=NULL, std_dev=NULL, min=NULL, max=NULL, mode=NULL, source_id=NULL, updated_utc=? WHERE name=?", ProfileDb_now(), jrt.Obj(name))
			pd.Touch()
			return "distribution"
		}
		if pd.Exists("actions", "name", name) {
			pd.Upsert("UPDATE actions SET mean_time_s=NULL, std_time_s=NULL, min_time_s=NULL, success_prob=NULL, source_id=NULL, updated_utc=? WHERE name=?", ProfileDb_now(), jrt.Obj(name))
			pd.Touch()
			return "action"
		}
		return jrt.NullString
	})
}

type ProfileDb_CurveRow struct {
	Name_        string
	Category_    string
	XName_       string
	XUnit_       string
	YName_       string
	YUnit_       string
	Role_        string
	Required_    bool
	Description_ string
	SourceKind_  *SourceKind
	SourceName_  string
	Updated_     string
	Points_      *jrt.List[[]float64]
}

func NewProfileDb_CurveRow(name, category, xName, xUnit, yName, yUnit, role string, required bool, description string, sourceKind *SourceKind, sourceName, updated string, points *jrt.List[[]float64]) *ProfileDb_CurveRow {
	return &ProfileDb_CurveRow{
		Name_:        name,
		Category_:    category,
		XName_:       xName,
		XUnit_:       xUnit,
		YName_:       yName,
		YUnit_:       yUnit,
		Role_:        role,
		Required_:    required,
		Description_: description,
		SourceKind_:  sourceKind,
		SourceName_:  sourceName,
		Updated_:     updated,
		Points_:      points,
	}
}

func (c *ProfileDb_CurveRow) Name() string { return c.Name_ }

func (c *ProfileDb_CurveRow) Category() string { return c.Category_ }

func (c *ProfileDb_CurveRow) XName() string { return c.XName_ }

func (c *ProfileDb_CurveRow) XUnit() string { return c.XUnit_ }

func (c *ProfileDb_CurveRow) YName() string { return c.YName_ }

func (c *ProfileDb_CurveRow) YUnit() string { return c.YUnit_ }

func (c *ProfileDb_CurveRow) Role() string { return c.Role_ }

func (c *ProfileDb_CurveRow) Required() bool { return c.Required_ }

func (c *ProfileDb_CurveRow) Description() string { return c.Description_ }

func (c *ProfileDb_CurveRow) SourceKind() *SourceKind { return c.SourceKind_ }

func (c *ProfileDb_CurveRow) SourceName() string { return c.SourceName_ }

func (c *ProfileDb_CurveRow) Updated() string { return c.Updated_ }

func (c *ProfileDb_CurveRow) Points() *jrt.List[[]float64] { return c.Points_ }

func (c *ProfileDb_CurveRow) Equals(other any) bool {
	if c == other {
		return true
	}
	o, ok := other.(*ProfileDb_CurveRow)
	if !ok {
		return false
	}
	return jrt.Objects_equals(c.Name_, o.Name_) && jrt.Objects_equals(c.Category_, o.Category_) && jrt.Objects_equals(c.XName_, o.XName_) && jrt.Objects_equals(c.XUnit_, o.XUnit_) && jrt.Objects_equals(c.YName_, o.YName_) && jrt.Objects_equals(c.YUnit_, o.YUnit_) && jrt.Objects_equals(c.Role_, o.Role_) && c.Required_ == o.Required_ && jrt.Objects_equals(c.Description_, o.Description_) && jrt.Objects_equals(c.SourceKind_, o.SourceKind_) && jrt.Objects_equals(c.SourceName_, o.SourceName_) && jrt.Objects_equals(c.Updated_, o.Updated_) && jrt.Objects_equals(c.Points_, o.Points_)
}

func (c *ProfileDb_CurveRow) HashCode() int32 {
	return jrt.Objects_hash(c.Name_, c.Category_, c.XName_, c.XUnit_, c.YName_, c.YUnit_, c.Role_, c.Required_, c.Description_, c.SourceKind_, c.SourceName_, c.Updated_, c.Points_)
}

func (c *ProfileDb_CurveRow) ToString() string {
	return "CurveRow[name=" + jrt.Str(c.Name_) + ", category=" + jrt.Str(c.Category_) + ", xName=" + jrt.Str(c.XName_) + ", xUnit=" + jrt.Str(c.XUnit_) + ", yName=" + jrt.Str(c.YName_) + ", yUnit=" + jrt.Str(c.YUnit_) + ", role=" + jrt.Str(c.Role_) + ", required=" + jrt.Str_boolean(c.Required_) + ", description=" + jrt.Str(c.Description_) + ", sourceKind=" + jrt.Str_Object(c.SourceKind_) + ", sourceName=" + jrt.Str(c.SourceName_) + ", updated=" + jrt.Str(c.Updated_) + ", points=" + jrt.Str_Object(c.Points_) + "]"
}

func (c *ProfileDb_CurveRow) HasData() bool { return !c.Points_.IsEmpty() }

func (c *ProfileDb_CurveRow) Xs() []float64 {
	return jrt.Stream_mapToDouble(jrt.List_stream(c.Points_), func(p []float64) float64 { return p[0] }).ToArray()
}

func (c *ProfileDb_CurveRow) Ys() []float64 {
	return jrt.Stream_mapToDouble(jrt.List_stream(c.Points_), func(p []float64) float64 { return p[1] }).ToArray()
}

func (pd *ProfileDb) Curve(name string) *ProfileDb_CurveRow {
	l := pd.Curves_String_boolean(name, true)
	if l.IsEmpty() {
		return nil
	}
	return l.Get(0)
}

func (pd *ProfileDb) Curves_String(prefix string) *jrt.List[*ProfileDb_CurveRow] {
	return pd.Curves_String_boolean(prefix, false)
}

func (pd *ProfileDb) Curves_String_boolean(key string, exact bool) *jrt.List[*ProfileDb_CurveRow] {
	out := jrt.NewArrayList[*ProfileDb_CurveRow]()
	sql := "SELECT k.*, s.kind AS skind, s.name AS sname FROM curves k LEFT JOIN sources s ON s.id = k.source_id WHERE k.name " + either(exact, "= ?", "LIKE ?") + " ORDER BY k.name"
	func() {
		ps := pd.C.PrepareStatement_String(sql)
		defer ps.Close()
		var v string
		if exact {
			v = key
		} else {
			v = jrt.Str(either(key == jrt.NullString, "", key)) + "%"
		}
		ps.SetString(1, v)
		rs := ps.ExecuteQuery()
		defer rs.Close()
		for rs.Next() {
			kind := rs.GetString_String("skind")
			var v2 *SourceKind
			if kind != jrt.NullString {
				v2 = SourceKind_parse(kind)
			}
			out.Add(NewProfileDb_CurveRow(rs.GetString_String("name"), rs.GetString_String("category"), rs.GetString_String("x_name"), rs.GetString_String("x_unit"), rs.GetString_String("y_name"), rs.GetString_String("y_unit"), rs.GetString_String("role"), rs.GetInt_String("required") == 1, rs.GetString_String("description"), v2, rs.GetString_String("sname"), rs.GetString_String("updated_utc"), jrt.NewArrayList[[]float64]()))
		}
	}()
	for r := range out.All() {
		func() {
			ps := pd.C.PrepareStatement_String("SELECT x, y, y_std, n FROM curve_points WHERE curve = ? ORDER BY x")
			defer ps.Close()
			ps.SetString(1, r.Name())
			rs := ps.ExecuteQuery()
			defer rs.Close()
			for rs.Next() {
				ys := ProfileDb_getNullable(rs, "y_std")
				n := rs.GetDouble_String("n")
				nNull := rs.WasNull()
				var v2 float64
				if !ys.Ok {
					v2 = jrt.Double_NaN
				} else {
					v2 = ys.Unbox()
				}
				r.Points().Add([]float64{rs.GetDouble_String("x"), rs.GetDouble_String("y"), v2, either(nNull, jrt.Double_NaN, n)})
			}
		}()
	}
	return out
}

func (pd *ProfileDb) SetCurve(name string, points *jrt.List[[]float64], sourceId int64, force bool) *ProfileDb_Write {
	if !pd.Exists("curves", "name", name) {
		return ProfileDb_Write_UNKNOWN
	}
	if !pd.MayReplace(pd.CurrentSource("curves", "name", name), sourceId, force) {
		return ProfileDb_Write_KEPT_HIGHER_PRIORITY
	}
	ProfileDb_Transaction(pd, func() any {
		pd.Upsert("DELETE FROM curve_points WHERE curve = ?", jrt.Obj(name))
		func() {
			ps := pd.C.PrepareStatement_String("INSERT OR REPLACE INTO curve_points(curve, x, y, y_std, n) VALUES (?,?,?,?,?)")
			defer ps.Close()
			for i := range points.Size() {
				p := points.Get(i)
				if jrt.Double_isNaN(p[0]) || jrt.Double_isNaN(p[1]) {
					continue
				}
				ps.SetString(1, name)
				ps.SetDouble(2, p[0])
				ps.SetDouble(3, p[1])
				var v jrt.Double
				if len(p) > 2 {
					v = jrt.Double_valueOf(p[2])
				}
				ProfileDb_setNullable(ps, 4, v)
				if len(p) > 3 && !jrt.Double_isNaN(p[3]) {
					ps.SetLong(5, jrt.Math_round(p[3]))
				} else {
					ps.SetNull(5, jrt.Types_INTEGER)
				}
				ps.AddBatch()
			}
			ps.ExecuteBatch()
		}()
		pd.Upsert("UPDATE curves SET source_id = ?, updated_utc = ? WHERE name = ?", sourceId, ProfileDb_now(), jrt.Obj(name))
		pd.Touch()
		return nil
	})
	return ProfileDb_Write_WRITTEN
}

type ProfileDb_SurfaceRow struct {
	Name_        string
	Category_    string
	XName_       string
	XUnit_       string
	YName_       string
	YUnit_       string
	ZName_       string
	ZUnit_       string
	Role_        string
	Required_    bool
	Description_ string
	SourceKind_  *SourceKind
	SourceName_  string
	Updated_     string
	Points_      *jrt.List[[]float64]
}

func NewProfileDb_SurfaceRow(name, category, xName, xUnit, yName, yUnit, zName, zUnit, role string, required bool, description string, sourceKind *SourceKind, sourceName, updated string, points *jrt.List[[]float64]) *ProfileDb_SurfaceRow {
	return &ProfileDb_SurfaceRow{
		Name_:        name,
		Category_:    category,
		XName_:       xName,
		XUnit_:       xUnit,
		YName_:       yName,
		YUnit_:       yUnit,
		ZName_:       zName,
		ZUnit_:       zUnit,
		Role_:        role,
		Required_:    required,
		Description_: description,
		SourceKind_:  sourceKind,
		SourceName_:  sourceName,
		Updated_:     updated,
		Points_:      points,
	}
}

func (s *ProfileDb_SurfaceRow) Name() string { return s.Name_ }

func (s *ProfileDb_SurfaceRow) Category() string { return s.Category_ }

func (s *ProfileDb_SurfaceRow) XName() string { return s.XName_ }

func (s *ProfileDb_SurfaceRow) XUnit() string { return s.XUnit_ }

func (s *ProfileDb_SurfaceRow) YName() string { return s.YName_ }

func (s *ProfileDb_SurfaceRow) YUnit() string { return s.YUnit_ }

func (s *ProfileDb_SurfaceRow) ZName() string { return s.ZName_ }

func (s *ProfileDb_SurfaceRow) ZUnit() string { return s.ZUnit_ }

func (s *ProfileDb_SurfaceRow) Role() string { return s.Role_ }

func (s *ProfileDb_SurfaceRow) Required() bool { return s.Required_ }

func (s *ProfileDb_SurfaceRow) Description() string { return s.Description_ }

func (s *ProfileDb_SurfaceRow) SourceKind() *SourceKind { return s.SourceKind_ }

func (s *ProfileDb_SurfaceRow) SourceName() string { return s.SourceName_ }

func (s *ProfileDb_SurfaceRow) Updated() string { return s.Updated_ }

func (s *ProfileDb_SurfaceRow) Points() *jrt.List[[]float64] { return s.Points_ }

func (s *ProfileDb_SurfaceRow) Equals(other any) bool {
	if s == other {
		return true
	}
	o, ok := other.(*ProfileDb_SurfaceRow)
	if !ok {
		return false
	}
	return jrt.Objects_equals(s.Name_, o.Name_) && jrt.Objects_equals(s.Category_, o.Category_) && jrt.Objects_equals(s.XName_, o.XName_) && jrt.Objects_equals(s.XUnit_, o.XUnit_) && jrt.Objects_equals(s.YName_, o.YName_) && jrt.Objects_equals(s.YUnit_, o.YUnit_) && jrt.Objects_equals(s.ZName_, o.ZName_) && jrt.Objects_equals(s.ZUnit_, o.ZUnit_) && jrt.Objects_equals(s.Role_, o.Role_) && s.Required_ == o.Required_ && jrt.Objects_equals(s.Description_, o.Description_) && jrt.Objects_equals(s.SourceKind_, o.SourceKind_) && jrt.Objects_equals(s.SourceName_, o.SourceName_) && jrt.Objects_equals(s.Updated_, o.Updated_) && jrt.Objects_equals(s.Points_, o.Points_)
}

func (s *ProfileDb_SurfaceRow) HashCode() int32 {
	return jrt.Objects_hash(s.Name_, s.Category_, s.XName_, s.XUnit_, s.YName_, s.YUnit_, s.ZName_, s.ZUnit_, s.Role_, s.Required_, s.Description_, s.SourceKind_, s.SourceName_, s.Updated_, s.Points_)
}

func (s *ProfileDb_SurfaceRow) ToString() string {
	return "SurfaceRow[name=" + jrt.Str(s.Name_) + ", category=" + jrt.Str(s.Category_) + ", xName=" + jrt.Str(s.XName_) + ", xUnit=" + jrt.Str(s.XUnit_) + ", yName=" + jrt.Str(s.YName_) + ", yUnit=" + jrt.Str(s.YUnit_) + ", zName=" + jrt.Str(s.ZName_) + ", zUnit=" + jrt.Str(s.ZUnit_) + ", role=" + jrt.Str(s.Role_) + ", required=" + jrt.Str_boolean(s.Required_) + ", description=" + jrt.Str(s.Description_) + ", sourceKind=" + jrt.Str_Object(s.SourceKind_) + ", sourceName=" + jrt.Str(s.SourceName_) + ", updated=" + jrt.Str(s.Updated_) + ", points=" + jrt.Str_Object(s.Points_) + "]"
}

func (s *ProfileDb_SurfaceRow) HasData() bool { return !s.Points_.IsEmpty() }

func (pd *ProfileDb) Surfaces(prefix string) *jrt.List[*ProfileDb_SurfaceRow] {
	out := jrt.NewArrayList[*ProfileDb_SurfaceRow]()
	func() {
		ps := pd.C.PrepareStatement_String("SELECT f.*, s.kind AS skind, s.name AS sname FROM surfaces f LEFT JOIN sources s ON s.id = f.source_id WHERE f.name LIKE ? ORDER BY f.name")
		defer ps.Close()
		ps.SetString(1, jrt.Str(either(prefix == jrt.NullString, "", prefix))+"%")
		rs := ps.ExecuteQuery()
		defer rs.Close()
		for rs.Next() {
			kind := rs.GetString_String("skind")
			var v *SourceKind
			if kind != jrt.NullString {
				v = SourceKind_parse(kind)
			}
			out.Add(NewProfileDb_SurfaceRow(rs.GetString_String("name"), rs.GetString_String("category"), rs.GetString_String("x_name"), rs.GetString_String("x_unit"), rs.GetString_String("y_name"), rs.GetString_String("y_unit"), rs.GetString_String("z_name"), rs.GetString_String("z_unit"), rs.GetString_String("role"), rs.GetInt_String("required") == 1, rs.GetString_String("description"), v, rs.GetString_String("sname"), rs.GetString_String("updated_utc"), jrt.NewArrayList[[]float64]()))
		}
	}()
	for r := range out.All() {
		func() {
			ps := pd.C.PrepareStatement_String("SELECT x, y, z, z_std, n FROM surface_points WHERE surface = ? ORDER BY y, x")
			defer ps.Close()
			ps.SetString(1, r.Name())
			rs := ps.ExecuteQuery()
			defer rs.Close()
			for rs.Next() {
				zs := ProfileDb_getNullable(rs, "z_std")
				n := rs.GetDouble_String("n")
				nNull := rs.WasNull()
				var v float64
				if !zs.Ok {
					v = jrt.Double_NaN
				} else {
					v = zs.Unbox()
				}
				r.Points().Add([]float64{rs.GetDouble_String("x"), rs.GetDouble_String("y"), rs.GetDouble_String("z"),
					v, either(nNull, jrt.Double_NaN, n),
				})
			}
		}()
	}
	return out
}

func (pd *ProfileDb) Surface(name string) *ProfileDb_SurfaceRow {
	v := pd.Surfaces(name)
	for i := range v.Size() {
		r := v.Get(i)
		if jrt.String_equals_String(r.Name(), name) {
			return r
		}
	}
	return nil
}

func (pd *ProfileDb) SetSurface(name string, points *jrt.List[[]float64], sourceId int64, force bool) *ProfileDb_Write {
	if !pd.Exists("surfaces", "name", name) {
		return ProfileDb_Write_UNKNOWN
	}
	if !pd.MayReplace(pd.CurrentSource("surfaces", "name", name), sourceId, force) {
		return ProfileDb_Write_KEPT_HIGHER_PRIORITY
	}
	ProfileDb_Transaction(pd, func() any {
		pd.Upsert("DELETE FROM surface_points WHERE surface = ?", jrt.Obj(name))
		func() {
			ps := pd.C.PrepareStatement_String("INSERT OR REPLACE INTO surface_points(surface, x, y, z, z_std, n) VALUES (?,?,?,?,?,?)")
			defer ps.Close()
			for i := range points.Size() {
				p := points.Get(i)
				if jrt.Double_isNaN(p[2]) {
					continue
				}
				ps.SetString(1, name)
				ps.SetDouble(2, p[0])
				ps.SetDouble(3, p[1])
				ps.SetDouble(4, p[2])
				var v jrt.Double
				if len(p) > 3 {
					v = jrt.Double_valueOf(p[3])
				}
				ProfileDb_setNullable(ps, 5, v)
				if len(p) > 4 && !jrt.Double_isNaN(p[4]) {
					ps.SetLong(6, jrt.Math_round(p[4]))
				} else {
					ps.SetNull(6, jrt.Types_INTEGER)
				}
				ps.AddBatch()
			}
			ps.ExecuteBatch()
		}()
		pd.Upsert("UPDATE surfaces SET source_id = ?, updated_utc = ? WHERE name = ?", sourceId, ProfileDb_now(), jrt.Obj(name))
		pd.Touch()
		return nil
	})
	return ProfileDb_Write_WRITTEN
}

type ProfileDb_DistRow struct {
	Name_        string
	Category_    string
	Kind_        string
	Unit_        string
	Per_         string
	Mean_        jrt.Double
	Std_         jrt.Double
	Min_         jrt.Double
	Max_         jrt.Double
	Mode_        jrt.Double
	Samples_     []float64
	Role_        string
	Required_    bool
	Description_ string
	SourceKind_  *SourceKind
	SourceName_  string
	Updated_     string
}

func NewProfileDb_DistRow(name, category, kind, unit, per string, mean, std, min_, max_, mode jrt.Double, samples []float64, role string, required bool, description string, sourceKind *SourceKind, sourceName, updated string) *ProfileDb_DistRow {
	return &ProfileDb_DistRow{
		Name_:        name,
		Category_:    category,
		Kind_:        kind,
		Unit_:        unit,
		Per_:         per,
		Mean_:        mean,
		Std_:         std,
		Min_:         min_,
		Max_:         max_,
		Mode_:        mode,
		Samples_:     samples,
		Role_:        role,
		Required_:    required,
		Description_: description,
		SourceKind_:  sourceKind,
		SourceName_:  sourceName,
		Updated_:     updated,
	}
}

func (dr *ProfileDb_DistRow) Name() string { return dr.Name_ }

func (dr *ProfileDb_DistRow) Category() string { return dr.Category_ }

func (dr *ProfileDb_DistRow) Kind() string { return dr.Kind_ }

func (dr *ProfileDb_DistRow) Unit() string { return dr.Unit_ }

func (dr *ProfileDb_DistRow) Per() string { return dr.Per_ }

func (dr *ProfileDb_DistRow) Mean() jrt.Double { return dr.Mean_ }

func (dr *ProfileDb_DistRow) Std() jrt.Double { return dr.Std_ }

func (dr *ProfileDb_DistRow) Min() jrt.Double { return dr.Min_ }

func (dr *ProfileDb_DistRow) Max() jrt.Double { return dr.Max_ }

func (dr *ProfileDb_DistRow) Mode() jrt.Double { return dr.Mode_ }

func (dr *ProfileDb_DistRow) Samples() []float64 { return dr.Samples_ }

func (dr *ProfileDb_DistRow) Role() string { return dr.Role_ }

func (dr *ProfileDb_DistRow) Required() bool { return dr.Required_ }

func (dr *ProfileDb_DistRow) Description() string { return dr.Description_ }

func (dr *ProfileDb_DistRow) SourceKind() *SourceKind { return dr.SourceKind_ }

func (dr *ProfileDb_DistRow) SourceName() string { return dr.SourceName_ }

func (dr *ProfileDb_DistRow) Updated() string { return dr.Updated_ }

func (dr *ProfileDb_DistRow) Equals(other any) bool {
	if dr == other {
		return true
	}
	o, ok := other.(*ProfileDb_DistRow)
	if !ok {
		return false
	}
	return jrt.Objects_equals(dr.Name_, o.Name_) && jrt.Objects_equals(dr.Category_, o.Category_) && jrt.Objects_equals(dr.Kind_, o.Kind_) && jrt.Objects_equals(dr.Unit_, o.Unit_) && jrt.Objects_equals(dr.Per_, o.Per_) && jrt.Objects_equals(dr.Mean_, o.Mean_) && jrt.Objects_equals(dr.Std_, o.Std_) && jrt.Objects_equals(dr.Min_, o.Min_) && jrt.Objects_equals(dr.Max_, o.Max_) && jrt.Objects_equals(dr.Mode_, o.Mode_) && jrt.Objects_equals(dr.Samples_, o.Samples_) && jrt.Objects_equals(dr.Role_, o.Role_) && dr.Required_ == o.Required_ && jrt.Objects_equals(dr.Description_, o.Description_) && jrt.Objects_equals(dr.SourceKind_, o.SourceKind_) && jrt.Objects_equals(dr.SourceName_, o.SourceName_) && jrt.Objects_equals(dr.Updated_, o.Updated_)
}

func (dr *ProfileDb_DistRow) HashCode() int32 {
	return jrt.Objects_hash(dr.Name_, dr.Category_, dr.Kind_, dr.Unit_, dr.Per_, dr.Mean_, dr.Std_, dr.Min_, dr.Max_, dr.Mode_, dr.Samples_, dr.Role_, dr.Required_, dr.Description_, dr.SourceKind_, dr.SourceName_, dr.Updated_)
}

func (dr *ProfileDb_DistRow) ToString() string {
	return "DistRow[name=" + jrt.Str(dr.Name_) + ", category=" + jrt.Str(dr.Category_) + ", kind=" + jrt.Str(dr.Kind_) + ", unit=" + jrt.Str(dr.Unit_) + ", per=" + jrt.Str(dr.Per_) + ", mean=" + jrt.Str_Object(dr.Mean_) + ", std=" + jrt.Str_Object(dr.Std_) + ", min=" + jrt.Str_Object(dr.Min_) + ", max=" + jrt.Str_Object(dr.Max_) + ", mode=" + jrt.Str_Object(dr.Mode_) + ", samples=" + jrt.Str_Object(dr.Samples_) + ", role=" + jrt.Str(dr.Role_) + ", required=" + jrt.Str_boolean(dr.Required_) + ", description=" + jrt.Str(dr.Description_) + ", sourceKind=" + jrt.Str_Object(dr.SourceKind_) + ", sourceName=" + jrt.Str(dr.SourceName_) + ", updated=" + jrt.Str(dr.Updated_) + "]"
}

func (dr *ProfileDb_DistRow) HasData() bool { return dr.Kind_ != jrt.NullString }

func (dr *ProfileDb_DistRow) ToDistribution() *Distribution {
	if dr.Kind_ == jrt.NullString {
		return Distribution_none(dr.Name_, dr.Unit_)
	}
	return NewDistribution(dr.Name_, Distribution_Kind_parse(dr.Kind_), ProfileDb_DistRow_nan(dr.Mean_), ProfileDb_DistRow_nan(dr.Std_), ProfileDb_DistRow_nan(dr.Min_), ProfileDb_DistRow_nan(dr.Max_), ProfileDb_DistRow_nan(dr.Mode_), dr.Samples_, dr.Unit_)
}

func ProfileDb_DistRow_nan(d jrt.Double) float64 {
	if !d.Ok {
		return jrt.Double_NaN
	}
	return d.Unbox()
}

func (pd *ProfileDb) Dists(prefix string) *jrt.List[*ProfileDb_DistRow] {
	out := jrt.NewArrayList[*ProfileDb_DistRow]()
	func() {
		ps := pd.C.PrepareStatement_String("SELECT d.*, s.kind AS skind, s.name AS sname FROM distributions d LEFT JOIN sources s ON s.id = d.source_id WHERE d.name LIKE ? ORDER BY d.name")
		defer ps.Close()
		ps.SetString(1, jrt.Str(either(prefix == jrt.NullString, "", prefix))+"%")
		rs := ps.ExecuteQuery()
		defer rs.Close()
		for rs.Next() {
			kind := rs.GetString_String("skind")
			var v *SourceKind
			if kind != jrt.NullString {
				v = SourceKind_parse(kind)
			}
			out.Add(NewProfileDb_DistRow(rs.GetString_String("name"), rs.GetString_String("category"), rs.GetString_String("kind"), rs.GetString_String("unit"), rs.GetString_String("per"), ProfileDb_getNullable(rs, "mean"), ProfileDb_getNullable(rs, "std_dev"), ProfileDb_getNullable(rs, "min"), ProfileDb_getNullable(rs, "max"), ProfileDb_getNullable(rs, "mode"), nil, rs.GetString_String("role"), rs.GetInt_String("required") == 1, rs.GetString_String("description"), v, rs.GetString_String("sname"), rs.GetString_String("updated_utc")))
		}
	}()
	full := jrt.NewArrayList[*ProfileDb_DistRow]()
	for r := range out.All() {
		s := jrt.NewArrayList[jrt.Double]()
		func() {
			ps := pd.C.PrepareStatement_String("SELECT value FROM distribution_samples WHERE distribution = ? ORDER BY rowid")
			defer ps.Close()
			ps.SetString(1, r.Name())
			rs := ps.ExecuteQuery()
			defer rs.Close()
			for rs.Next() {
				s.Add(jrt.Double_valueOf(rs.GetDouble_int(1)))
			}
		}()
		full.Add(NewProfileDb_DistRow(r.Name(), r.Category(), r.Kind(), r.Unit(), r.Per(), r.Mean(), r.Std(), r.Min(), r.Max(), r.Mode(), jrt.Stream_mapToDouble(jrt.List_stream(s), func(x jrt.Double) float64 { return x.Unbox() }).ToArray(), r.Role(), r.Required(), r.Description(), r.SourceKind(), r.SourceName(), r.Updated()))
	}
	return full
}

func (pd *ProfileDb) Dist(name string) *ProfileDb_DistRow {
	v := pd.Dists(name)
	for i := range v.Size() {
		r := v.Get(i)
		if jrt.String_equals_String(r.Name(), name) {
			return r
		}
	}
	return nil
}

func (pd *ProfileDb) SetDist(name, kind string, mean, std, min_, max_, mode jrt.Double, samples []float64, sourceId int64, force bool) *ProfileDb_Write {
	if !pd.Exists("distributions", "name", name) {
		return ProfileDb_Write_UNKNOWN
	}
	if !pd.MayReplace(pd.CurrentSource("distributions", "name", name), sourceId, force) {
		return ProfileDb_Write_KEPT_HIGHER_PRIORITY
	}
	ProfileDb_Transaction(pd, func() any {
		pd.WriteDist(name, kind, mean, std, min_, max_, mode, samples, sourceId)
		return nil
	})
	pd.Touch()
	return ProfileDb_Write_WRITTEN
}

func (pd *ProfileDb) WriteDist(name, kind string, mean, std, min_, max_, mode jrt.Double, samples []float64, sourceId int64) {
	func() {
		ps := pd.C.PrepareStatement_String("UPDATE distributions SET kind=?, mean=?, std_dev=?, min=?, max=?, mode=?, source_id=?, updated_utc=? WHERE name=?")
		defer ps.Close()
		var v2 string
		if kind == jrt.NullString {
			v2 = jrt.NullString
		} else {
			v2 = jrt.String_toLowerCase(kind, jrt.Locale_ROOT)
		}
		ps.SetString(1, v2)
		ProfileDb_setNullable(ps, 2, mean)
		ProfileDb_setNullable(ps, 3, std)
		ProfileDb_setNullable(ps, 4, min_)
		ProfileDb_setNullable(ps, 5, max_)
		ProfileDb_setNullable(ps, 6, mode)
		ps.SetLong(7, sourceId)
		ps.SetString(8, ProfileDb_now())
		ps.SetString(9, name)
		ps.ExecuteUpdate()
	}()
	pd.Upsert("DELETE FROM distribution_samples WHERE distribution = ?", jrt.Obj(name))
	if samples != nil && len(samples) > 0 {
		ps := pd.C.PrepareStatement_String("INSERT INTO distribution_samples(distribution, value) VALUES (?, ?)")
		defer ps.Close()
		for _, v := range samples {
			ps.SetString(1, name)
			ps.SetDouble(2, v)
			ps.AddBatch()
		}
		ps.ExecuteBatch()
	}
}

func (pd *ProfileDb) Distribution(name string) *Distribution {
	r := pd.Dist(name)
	if r == nil {
		return Distribution_none(name, "")
	}
	return r.ToDistribution()
}

type ProfileDb_ActionRow struct {
	Name_        string
	Category_    string
	MeanTimeS_   jrt.Double
	StdTimeS_    jrt.Double
	MinTimeS_    jrt.Double
	SuccessProb_ jrt.Double
	Role_        string
	Required_    bool
	Description_ string
	SourceKind_  *SourceKind
	SourceName_  string
	Updated_     string
}

func NewProfileDb_ActionRow(name, category string, meanTimeS, stdTimeS, minTimeS, successProb jrt.Double, role string, required bool, description string, sourceKind *SourceKind, sourceName, updated string) *ProfileDb_ActionRow {
	return &ProfileDb_ActionRow{
		Name_:        name,
		Category_:    category,
		MeanTimeS_:   meanTimeS,
		StdTimeS_:    stdTimeS,
		MinTimeS_:    minTimeS,
		SuccessProb_: successProb,
		Role_:        role,
		Required_:    required,
		Description_: description,
		SourceKind_:  sourceKind,
		SourceName_:  sourceName,
		Updated_:     updated,
	}
}

func (a *ProfileDb_ActionRow) Name() string { return a.Name_ }

func (a *ProfileDb_ActionRow) Category() string { return a.Category_ }

func (a *ProfileDb_ActionRow) MeanTimeS() jrt.Double { return a.MeanTimeS_ }

func (a *ProfileDb_ActionRow) StdTimeS() jrt.Double { return a.StdTimeS_ }

func (a *ProfileDb_ActionRow) MinTimeS() jrt.Double { return a.MinTimeS_ }

func (a *ProfileDb_ActionRow) SuccessProb() jrt.Double { return a.SuccessProb_ }

func (a *ProfileDb_ActionRow) Role() string { return a.Role_ }

func (a *ProfileDb_ActionRow) Required() bool { return a.Required_ }

func (a *ProfileDb_ActionRow) Description() string { return a.Description_ }

func (a *ProfileDb_ActionRow) SourceKind() *SourceKind { return a.SourceKind_ }

func (a *ProfileDb_ActionRow) SourceName() string { return a.SourceName_ }

func (a *ProfileDb_ActionRow) Updated() string { return a.Updated_ }

func (a *ProfileDb_ActionRow) Equals(other any) bool {
	if a == other {
		return true
	}
	o, ok := other.(*ProfileDb_ActionRow)
	if !ok {
		return false
	}
	return jrt.Objects_equals(a.Name_, o.Name_) && jrt.Objects_equals(a.Category_, o.Category_) && jrt.Objects_equals(a.MeanTimeS_, o.MeanTimeS_) && jrt.Objects_equals(a.StdTimeS_, o.StdTimeS_) && jrt.Objects_equals(a.MinTimeS_, o.MinTimeS_) && jrt.Objects_equals(a.SuccessProb_, o.SuccessProb_) && jrt.Objects_equals(a.Role_, o.Role_) && a.Required_ == o.Required_ && jrt.Objects_equals(a.Description_, o.Description_) && jrt.Objects_equals(a.SourceKind_, o.SourceKind_) && jrt.Objects_equals(a.SourceName_, o.SourceName_) && jrt.Objects_equals(a.Updated_, o.Updated_)
}

func (a *ProfileDb_ActionRow) HashCode() int32 {
	return jrt.Objects_hash(a.Name_, a.Category_, a.MeanTimeS_, a.StdTimeS_, a.MinTimeS_, a.SuccessProb_, a.Role_, a.Required_, a.Description_, a.SourceKind_, a.SourceName_, a.Updated_)
}

func (a *ProfileDb_ActionRow) ToString() string {
	return "ActionRow[name=" + jrt.Str(a.Name_) + ", category=" + jrt.Str(a.Category_) + ", meanTimeS=" + jrt.Str_Object(a.MeanTimeS_) + ", stdTimeS=" + jrt.Str_Object(a.StdTimeS_) + ", minTimeS=" + jrt.Str_Object(a.MinTimeS_) + ", successProb=" + jrt.Str_Object(a.SuccessProb_) + ", role=" + jrt.Str(a.Role_) + ", required=" + jrt.Str_boolean(a.Required_) + ", description=" + jrt.Str(a.Description_) + ", sourceKind=" + jrt.Str_Object(a.SourceKind_) + ", sourceName=" + jrt.Str(a.SourceName_) + ", updated=" + jrt.Str(a.Updated_) + "]"
}

func (a *ProfileDb_ActionRow) HasData() bool { return a.MeanTimeS_.Ok }

func (pd *ProfileDb) Actions(prefix string) *jrt.List[*ProfileDb_ActionRow] {
	out := jrt.NewArrayList[*ProfileDb_ActionRow]()
	func() {
		ps := pd.C.PrepareStatement_String("SELECT a.*, s.kind AS skind, s.name AS sname FROM actions a LEFT JOIN sources s ON s.id = a.source_id WHERE a.name LIKE ? ORDER BY a.name")
		defer ps.Close()
		ps.SetString(1, jrt.Str(either(prefix == jrt.NullString, "", prefix))+"%")
		rs := ps.ExecuteQuery()
		defer rs.Close()
		for rs.Next() {
			kind := rs.GetString_String("skind")
			var v *SourceKind
			if kind != jrt.NullString {
				v = SourceKind_parse(kind)
			}
			out.Add(NewProfileDb_ActionRow(rs.GetString_String("name"), rs.GetString_String("category"), ProfileDb_getNullable(rs, "mean_time_s"), ProfileDb_getNullable(rs, "std_time_s"), ProfileDb_getNullable(rs, "min_time_s"), ProfileDb_getNullable(rs, "success_prob"), rs.GetString_String("role"), rs.GetInt_String("required") == 1, rs.GetString_String("description"), v, rs.GetString_String("sname"), rs.GetString_String("updated_utc")))
		}
	}()
	return out
}

func (pd *ProfileDb) Action(name string) *ProfileDb_ActionRow {
	v := pd.Actions(name)
	for i := range v.Size() {
		r := v.Get(i)
		if jrt.String_equals_String(r.Name(), name) {
			return r
		}
	}
	return nil
}

func (pd *ProfileDb) SetAction(name string, meanS, stdS, minS, success jrt.Double, sourceId int64, force bool) *ProfileDb_Write {
	if !pd.Exists("actions", "name", name) {
		return ProfileDb_Write_UNKNOWN
	}
	if !pd.MayReplace(pd.CurrentSource("actions", "name", name), sourceId, force) {
		return ProfileDb_Write_KEPT_HIGHER_PRIORITY
	}
	pd.WriteAction(name, meanS, stdS, minS, success, sourceId)
	pd.Touch()
	return ProfileDb_Write_WRITTEN
}

func (pd *ProfileDb) WriteAction(name string, meanS, stdS, minS, success jrt.Double, sourceId int64) {
	ps := pd.C.PrepareStatement_String("UPDATE actions SET mean_time_s=?, std_time_s=?, min_time_s=?, success_prob=?, source_id=?, updated_utc=? WHERE name=?")
	defer ps.Close()
	ProfileDb_setNullable(ps, 1, meanS)
	ProfileDb_setNullable(ps, 2, stdS)
	ProfileDb_setNullable(ps, 3, minS)
	ProfileDb_setNullable(ps, 4, success)
	ps.SetLong(5, sourceId)
	ps.SetString(6, ProfileDb_now())
	ps.SetString(7, name)
	ps.ExecuteUpdate()
}

type ProfileDb_ShotObs struct {
	Recorded_       string
	Ball_           string
	Target_         string
	DistanceM_      float64
	BearingDeg_     jrt.Double
	RobotSpeedMps_  jrt.Double
	TargetRpm_      jrt.Double
	ActualRpm_      jrt.Double
	HoodDeg_        jrt.Double
	TurretErrorDeg_ jrt.Double
	BatteryV_       jrt.Double
	ShotInBurst_    jrt.Integer
	Result_         string
	Notes_          string
}

func NewProfileDb_ShotObs(recorded, ball, target string, distanceM float64, bearingDeg, robotSpeedMps, targetRpm, actualRpm, hoodDeg, turretErrorDeg, batteryV jrt.Double, shotInBurst jrt.Integer, result, notes string) *ProfileDb_ShotObs {
	return &ProfileDb_ShotObs{
		Recorded_:       recorded,
		Ball_:           ball,
		Target_:         target,
		DistanceM_:      distanceM,
		BearingDeg_:     bearingDeg,
		RobotSpeedMps_:  robotSpeedMps,
		TargetRpm_:      targetRpm,
		ActualRpm_:      actualRpm,
		HoodDeg_:        hoodDeg,
		TurretErrorDeg_: turretErrorDeg,
		BatteryV_:       batteryV,
		ShotInBurst_:    shotInBurst,
		Result_:         result,
		Notes_:          notes,
	}
}

func (s *ProfileDb_ShotObs) Recorded() string { return s.Recorded_ }

func (s *ProfileDb_ShotObs) Ball() string { return s.Ball_ }

func (s *ProfileDb_ShotObs) Target() string { return s.Target_ }

func (s *ProfileDb_ShotObs) DistanceM() float64 { return s.DistanceM_ }

func (s *ProfileDb_ShotObs) BearingDeg() jrt.Double { return s.BearingDeg_ }

func (s *ProfileDb_ShotObs) RobotSpeedMps() jrt.Double { return s.RobotSpeedMps_ }

func (s *ProfileDb_ShotObs) TargetRpm() jrt.Double { return s.TargetRpm_ }

func (s *ProfileDb_ShotObs) ActualRpm() jrt.Double { return s.ActualRpm_ }

func (s *ProfileDb_ShotObs) HoodDeg() jrt.Double { return s.HoodDeg_ }

func (s *ProfileDb_ShotObs) TurretErrorDeg() jrt.Double { return s.TurretErrorDeg_ }

func (s *ProfileDb_ShotObs) BatteryV() jrt.Double { return s.BatteryV_ }

func (s *ProfileDb_ShotObs) ShotInBurst() jrt.Integer { return s.ShotInBurst_ }

func (s *ProfileDb_ShotObs) Result() string { return s.Result_ }

func (s *ProfileDb_ShotObs) Notes() string { return s.Notes_ }

func (s *ProfileDb_ShotObs) Equals(other any) bool {
	if s == other {
		return true
	}
	o, ok := other.(*ProfileDb_ShotObs)
	if !ok {
		return false
	}
	return jrt.Objects_equals(s.Recorded_, o.Recorded_) && jrt.Objects_equals(s.Ball_, o.Ball_) && jrt.Objects_equals(s.Target_, o.Target_) && jrt.Double_compare(s.DistanceM_, o.DistanceM_) == 0 && jrt.Objects_equals(s.BearingDeg_, o.BearingDeg_) && jrt.Objects_equals(s.RobotSpeedMps_, o.RobotSpeedMps_) && jrt.Objects_equals(s.TargetRpm_, o.TargetRpm_) && jrt.Objects_equals(s.ActualRpm_, o.ActualRpm_) && jrt.Objects_equals(s.HoodDeg_, o.HoodDeg_) && jrt.Objects_equals(s.TurretErrorDeg_, o.TurretErrorDeg_) && jrt.Objects_equals(s.BatteryV_, o.BatteryV_) && jrt.Objects_equals(s.ShotInBurst_, o.ShotInBurst_) && jrt.Objects_equals(s.Result_, o.Result_) && jrt.Objects_equals(s.Notes_, o.Notes_)
}

func (s *ProfileDb_ShotObs) HashCode() int32 {
	return jrt.Objects_hash(s.Recorded_, s.Ball_, s.Target_, s.DistanceM_, s.BearingDeg_, s.RobotSpeedMps_, s.TargetRpm_, s.ActualRpm_, s.HoodDeg_, s.TurretErrorDeg_, s.BatteryV_, s.ShotInBurst_, s.Result_, s.Notes_)
}

func (s *ProfileDb_ShotObs) ToString() string {
	return "ShotObs[recorded=" + jrt.Str(s.Recorded_) + ", ball=" + jrt.Str(s.Ball_) + ", target=" + jrt.Str(s.Target_) + ", distanceM=" + jrt.Str_double(s.DistanceM_) + ", bearingDeg=" + jrt.Str_Object(s.BearingDeg_) + ", robotSpeedMps=" + jrt.Str_Object(s.RobotSpeedMps_) + ", targetRpm=" + jrt.Str_Object(s.TargetRpm_) + ", actualRpm=" + jrt.Str_Object(s.ActualRpm_) + ", hoodDeg=" + jrt.Str_Object(s.HoodDeg_) + ", turretErrorDeg=" + jrt.Str_Object(s.TurretErrorDeg_) + ", batteryV=" + jrt.Str_Object(s.BatteryV_) + ", shotInBurst=" + jrt.Str_Object(s.ShotInBurst_) + ", result=" + jrt.Str(s.Result_) + ", notes=" + jrt.Str(s.Notes_) + "]"
}

func (s *ProfileDb_ShotObs) Made() bool { return "make" == s.Result_ }

var ProfileDb_SHOT_RESULTS = jrt.Arrays_asList("make", "miss_short", "miss_long", "miss_left", "miss_right", "miss_other", "bounce_out")

func (pd *ProfileDb) AddShots(shots *jrt.List[*ProfileDb_ShotObs], sourceId int64) {
	ProfileDb_Transaction(pd, func() any {
		func() {
			ps := pd.C.PrepareStatement_String("INSERT INTO shot_observations(source_id, recorded, ball, target, distance_m, bearing_deg, robot_speed_mps, target_rpm, actual_rpm, hood_deg, turret_error_deg, battery_v, shot_in_burst, result, notes) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)")
			defer ps.Close()
			for i := range shots.Size() {
				s := shots.Get(i)
				ps.SetLong(1, sourceId)
				ps.SetString(2, s.Recorded())
				ps.SetString(3, s.Ball())
				var v string
				if s.Target() == jrt.NullString {
					v = "cell"
				} else {
					v = s.Target()
				}
				ps.SetString(4, v)
				ps.SetDouble(5, s.DistanceM())
				ProfileDb_setNullable(ps, 6, s.BearingDeg())
				ProfileDb_setNullable(ps, 7, s.RobotSpeedMps())
				ProfileDb_setNullable(ps, 8, s.TargetRpm())
				ProfileDb_setNullable(ps, 9, s.ActualRpm())
				ProfileDb_setNullable(ps, 10, s.HoodDeg())
				ProfileDb_setNullable(ps, 11, s.TurretErrorDeg())
				ProfileDb_setNullable(ps, 12, s.BatteryV())
				if !s.ShotInBurst().Ok {
					ps.SetNull(13, jrt.Types_INTEGER)
				} else {
					ps.SetInt(13, s.ShotInBurst().Unbox())
				}
				ps.SetString(14, s.Result())
				ps.SetString(15, s.Notes())
				ps.AddBatch()
			}
			ps.ExecuteBatch()
		}()
		pd.Touch()
		return nil
	})
}

func (pd *ProfileDb) Shots(ball, target string) *jrt.List[*ProfileDb_ShotObs] {
	out := jrt.NewArrayList[*ProfileDb_ShotObs]()
	func() {
		ps := pd.C.PrepareStatement_String("SELECT * FROM shot_observations WHERE ball = ? AND target = ? ORDER BY id")
		defer ps.Close()
		ps.SetString(1, ball)
		ps.SetString(2, target)
		rs := ps.ExecuteQuery()
		defer rs.Close()
		for rs.Next() {
			burst := rs.GetInt_String("shot_in_burst")
			b := either(rs.WasNull(), jrt.Integer{}, jrt.Integer_valueOf(burst))
			out.Add(NewProfileDb_ShotObs(rs.GetString_String("recorded"), rs.GetString_String("ball"), rs.GetString_String("target"), rs.GetDouble_String("distance_m"), ProfileDb_getNullable(rs, "bearing_deg"), ProfileDb_getNullable(rs, "robot_speed_mps"), ProfileDb_getNullable(rs, "target_rpm"), ProfileDb_getNullable(rs, "actual_rpm"), ProfileDb_getNullable(rs, "hood_deg"), ProfileDb_getNullable(rs, "turret_error_deg"), ProfileDb_getNullable(rs, "battery_v"), b, rs.GetString_String("result"), rs.GetString_String("notes")))
		}
	}()
	return out
}

type ProfileDb_PoseObs struct {
	Recorded_        string
	ElapsedS_        jrt.Double
	DistanceDrivenM_ jrt.Double
	TrueX_           float64
	TrueY_           float64
	TrueHeadingDeg_  jrt.Double
	EstX_            float64
	EstY_            float64
	EstHeadingDeg_   jrt.Double
	Notes_           string
}

func NewProfileDb_PoseObs(recorded string, elapsedS, distanceDrivenM jrt.Double, trueX, trueY float64, trueHeadingDeg jrt.Double, estX, estY float64, estHeadingDeg jrt.Double, notes string) *ProfileDb_PoseObs {
	return &ProfileDb_PoseObs{
		Recorded_:        recorded,
		ElapsedS_:        elapsedS,
		DistanceDrivenM_: distanceDrivenM,
		TrueX_:           trueX,
		TrueY_:           trueY,
		TrueHeadingDeg_:  trueHeadingDeg,
		EstX_:            estX,
		EstY_:            estY,
		EstHeadingDeg_:   estHeadingDeg,
		Notes_:           notes,
	}
}

func (p *ProfileDb_PoseObs) Recorded() string { return p.Recorded_ }

func (p *ProfileDb_PoseObs) ElapsedS() jrt.Double { return p.ElapsedS_ }

func (p *ProfileDb_PoseObs) DistanceDrivenM() jrt.Double { return p.DistanceDrivenM_ }

func (p *ProfileDb_PoseObs) TrueX() float64 { return p.TrueX_ }

func (p *ProfileDb_PoseObs) TrueY() float64 { return p.TrueY_ }

func (p *ProfileDb_PoseObs) TrueHeadingDeg() jrt.Double { return p.TrueHeadingDeg_ }

func (p *ProfileDb_PoseObs) EstX() float64 { return p.EstX_ }

func (p *ProfileDb_PoseObs) EstY() float64 { return p.EstY_ }

func (p *ProfileDb_PoseObs) EstHeadingDeg() jrt.Double { return p.EstHeadingDeg_ }

func (p *ProfileDb_PoseObs) Notes() string { return p.Notes_ }

func (p *ProfileDb_PoseObs) Equals(other any) bool {
	if p == other {
		return true
	}
	o, ok := other.(*ProfileDb_PoseObs)
	if !ok {
		return false
	}
	return jrt.Objects_equals(p.Recorded_, o.Recorded_) && jrt.Objects_equals(p.ElapsedS_, o.ElapsedS_) && jrt.Objects_equals(p.DistanceDrivenM_, o.DistanceDrivenM_) && jrt.Double_compare(p.TrueX_, o.TrueX_) == 0 && jrt.Double_compare(p.TrueY_, o.TrueY_) == 0 && jrt.Objects_equals(p.TrueHeadingDeg_, o.TrueHeadingDeg_) && jrt.Double_compare(p.EstX_, o.EstX_) == 0 && jrt.Double_compare(p.EstY_, o.EstY_) == 0 && jrt.Objects_equals(p.EstHeadingDeg_, o.EstHeadingDeg_) && jrt.Objects_equals(p.Notes_, o.Notes_)
}

func (p *ProfileDb_PoseObs) HashCode() int32 {
	return jrt.Objects_hash(p.Recorded_, p.ElapsedS_, p.DistanceDrivenM_, p.TrueX_, p.TrueY_, p.TrueHeadingDeg_, p.EstX_, p.EstY_, p.EstHeadingDeg_, p.Notes_)
}

func (p *ProfileDb_PoseObs) ToString() string {
	return "PoseObs[recorded=" + jrt.Str(p.Recorded_) + ", elapsedS=" + jrt.Str_Object(p.ElapsedS_) + ", distanceDrivenM=" + jrt.Str_Object(p.DistanceDrivenM_) + ", trueX=" + jrt.Str_double(p.TrueX_) + ", trueY=" + jrt.Str_double(p.TrueY_) + ", trueHeadingDeg=" + jrt.Str_Object(p.TrueHeadingDeg_) + ", estX=" + jrt.Str_double(p.EstX_) + ", estY=" + jrt.Str_double(p.EstY_) + ", estHeadingDeg=" + jrt.Str_Object(p.EstHeadingDeg_) + ", notes=" + jrt.Str(p.Notes_) + "]"
}

func (p *ProfileDb_PoseObs) PositionError() float64 {
	return jrt.Math_hypot(p.EstX_-p.TrueX_, p.EstY_-p.TrueY_)
}

func (pd *ProfileDb) AddPoses(poses *jrt.List[*ProfileDb_PoseObs], sourceId int64) {
	ProfileDb_Transaction(pd, func() any {
		func() {
			ps := pd.C.PrepareStatement_String("INSERT INTO pose_observations(source_id, recorded, elapsed_s, distance_driven_m, true_x_m, true_y_m, true_heading_deg, est_x_m, est_y_m, est_heading_deg, notes) VALUES (?,?,?,?,?,?,?,?,?,?,?)")
			defer ps.Close()
			for i := range poses.Size() {
				p := poses.Get(i)
				ps.SetLong(1, sourceId)
				ps.SetString(2, p.Recorded())
				ProfileDb_setNullable(ps, 3, p.ElapsedS())
				ProfileDb_setNullable(ps, 4, p.DistanceDrivenM())
				ps.SetDouble(5, p.TrueX())
				ps.SetDouble(6, p.TrueY())
				ProfileDb_setNullable(ps, 7, p.TrueHeadingDeg())
				ps.SetDouble(8, p.EstX())
				ps.SetDouble(9, p.EstY())
				ProfileDb_setNullable(ps, 10, p.EstHeadingDeg())
				ps.SetString(11, p.Notes())
				ps.AddBatch()
			}
			ps.ExecuteBatch()
		}()
		pd.Touch()
		return nil
	})
}

func (pd *ProfileDb) Poses() *jrt.List[*ProfileDb_PoseObs] {
	out := jrt.NewArrayList[*ProfileDb_PoseObs]()
	func() {
		s := pd.C.CreateStatement()
		defer s.Close()
		rs := s.ExecuteQuery("SELECT * FROM pose_observations ORDER BY id")
		defer rs.Close()
		for rs.Next() {
			out.Add(NewProfileDb_PoseObs(rs.GetString_String("recorded"), ProfileDb_getNullable(rs, "elapsed_s"), ProfileDb_getNullable(rs, "distance_driven_m"), rs.GetDouble_String("true_x_m"), rs.GetDouble_String("true_y_m"), ProfileDb_getNullable(rs, "true_heading_deg"), rs.GetDouble_String("est_x_m"), rs.GetDouble_String("est_y_m"), ProfileDb_getNullable(rs, "est_heading_deg"), rs.GetString_String("notes")))
		}
	}()
	return out
}

type ProfileDb_DisconnectObs struct {
	Recorded, Match, Type, Cause, Notes string
	MatchTimeS, OutageS, HumidityPct    jrt.Double
}

func NewProfileDb_DisconnectObs(recorded, match string, matchTimeS jrt.Double, type_ string, outageS, humidityPct jrt.Double, cause, notes string) *ProfileDb_DisconnectObs {
	return &ProfileDb_DisconnectObs{Recorded: recorded, Match: match, MatchTimeS: matchTimeS, Type: type_, OutageS: outageS, HumidityPct: humidityPct, Cause: cause, Notes: notes}
}

func (pd *ProfileDb) AddDisconnects(rows *jrt.List[*ProfileDb_DisconnectObs], sourceId int64) {
	ProfileDb_Transaction(pd, func() any {
		func() {
			ps := pd.C.PrepareStatement_String("INSERT INTO disconnect_observations(source_id, recorded, match, match_time_s, type, outage_s, humidity_pct, cause, notes) VALUES (?,?,?,?,?,?,?,?,?)")
			defer ps.Close()
			for i := range rows.Size() {
				r := rows.Get(i)
				ps.SetLong(1, sourceId)
				ps.SetString(2, r.Recorded)
				ps.SetString(3, r.Match)
				ProfileDb_setNullable(ps, 4, r.MatchTimeS)
				ps.SetString(5, r.Type)
				ProfileDb_setNullable(ps, 6, r.OutageS)
				ProfileDb_setNullable(ps, 7, r.HumidityPct)
				ps.SetString(8, r.Cause)
				ps.SetString(9, r.Notes)
				ps.AddBatch()
			}
			ps.ExecuteBatch()
		}()
		pd.Touch()
		return nil
	})
}

func (pd *ProfileDb) Disconnects() *jrt.List[*ProfileDb_DisconnectObs] {
	out := jrt.NewArrayList[*ProfileDb_DisconnectObs]()
	func() {
		s := pd.C.CreateStatement()
		defer s.Close()
		rs := s.ExecuteQuery("SELECT * FROM disconnect_observations ORDER BY id")
		defer rs.Close()
		for rs.Next() {
			out.Add(NewProfileDb_DisconnectObs(rs.GetString_String("recorded"), rs.GetString_String("match"), ProfileDb_getNullable(rs, "match_time_s"), rs.GetString_String("type"), ProfileDb_getNullable(rs, "outage_s"), ProfileDb_getNullable(rs, "humidity_pct"), rs.GetString_String("cause"), rs.GetString_String("notes")))
		}
	}()
	return out
}

func (pd *ProfileDb) Count(table string) int32 {
	s := pd.C.CreateStatement()
	defer s.Close()
	rs := s.ExecuteQuery("SELECT COUNT(*) FROM " + jrt.Str(table))
	defer rs.Close()
	if rs.Next() {
		return rs.GetInt_int(1)
	}
	return 0
}

type ProfileDb_Status struct {
	Type_       string
	Name_       string
	Category_   string
	Role_       string
	Required_   bool
	HasData_    bool
	SourceKind_ *SourceKind
}

func NewProfileDb_Status(type_, name, category, role string, required, hasData bool, sourceKind *SourceKind) *ProfileDb_Status {
	return &ProfileDb_Status{Type_: type_, Name_: name, Category_: category, Role_: role, Required_: required, HasData_: hasData, SourceKind_: sourceKind}
}

func (s *ProfileDb_Status) Type() string { return s.Type_ }

func (s *ProfileDb_Status) Name() string { return s.Name_ }

func (s *ProfileDb_Status) Category() string { return s.Category_ }

func (s *ProfileDb_Status) Role() string { return s.Role_ }

func (s *ProfileDb_Status) Required() bool { return s.Required_ }

func (s *ProfileDb_Status) HasData() bool { return s.HasData_ }

func (s *ProfileDb_Status) SourceKind() *SourceKind { return s.SourceKind_ }

func (s *ProfileDb_Status) Equals(other any) bool {
	if s == other {
		return true
	}
	o, ok := other.(*ProfileDb_Status)
	if !ok {
		return false
	}
	return jrt.Objects_equals(s.Type_, o.Type_) && jrt.Objects_equals(s.Name_, o.Name_) && jrt.Objects_equals(s.Category_, o.Category_) && jrt.Objects_equals(s.Role_, o.Role_) && s.Required_ == o.Required_ && s.HasData_ == o.HasData_ && jrt.Objects_equals(s.SourceKind_, o.SourceKind_)
}

func (s *ProfileDb_Status) HashCode() int32 {
	return jrt.Objects_hash(s.Type_, s.Name_, s.Category_, s.Role_, s.Required_, s.HasData_, s.SourceKind_)
}

func (s *ProfileDb_Status) ToString() string {
	return "Status[type=" + jrt.Str(s.Type_) + ", name=" + jrt.Str(s.Name_) + ", category=" + jrt.Str(s.Category_) + ", role=" + jrt.Str(s.Role_) + ", required=" + jrt.Str_boolean(s.Required_) + ", hasData=" + jrt.Str_boolean(s.HasData_) + ", sourceKind=" + jrt.Str_Object(s.SourceKind_) + "]"
}

func (pd *ProfileDb) Everything() *jrt.List[*ProfileDb_Status] {
	out := jrt.NewArrayList[*ProfileDb_Status]()
	func() {
		s := pd.C.CreateStatement()
		defer s.Close()
		rs := s.ExecuteQuery("SELECT * FROM v_everything ORDER BY category, type, name")
		defer rs.Close()
		for rs.Next() {
			kind := rs.GetString_String("source_kind")
			var v *SourceKind
			if kind != jrt.NullString {
				v = SourceKind_parse(kind)
			}
			out.Add(NewProfileDb_Status(rs.GetString_String("type"), rs.GetString_String("name"), rs.GetString_String("category"), rs.GetString_String("role"), rs.GetInt_String("required") == 1, rs.GetInt_String("has_data") == 1, v))
		}
	}()
	return out
}
