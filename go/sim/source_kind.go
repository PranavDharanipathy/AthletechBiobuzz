package sim

import "biobuzz/jrt"

type SourceKind struct {
	jrt.Enum
	Priority int32
}

var (
	SourceKind_MEASURED    = newSourceKind("MEASURED", 0, 5)
	SourceKind_GAME_MANUAL = newSourceKind("GAME_MANUAL", 1, 5)
	SourceKind_MANUAL      = newSourceKind("MANUAL", 2, 4)
	SourceKind_SIM         = newSourceKind("SIM", 3, 3)
	SourceKind_PLACEHOLDER = newSourceKind("PLACEHOLDER", 4, 1)
)

func newSourceKind(name_ string, ordinal_, priority int32) *SourceKind {
	return &SourceKind{Enum: jrt.NewEnum(name_, ordinal_), Priority: priority}
}

func SourceKind_values() []*SourceKind {
	return []*SourceKind{SourceKind_MEASURED, SourceKind_GAME_MANUAL, SourceKind_MANUAL, SourceKind_SIM, SourceKind_PLACEHOLDER}
}

func SourceKind_valueOf(name string) *SourceKind {
	for _, e := range SourceKind_values() {
		if e.Name() == name {
			return e
		}
	}
	panic(jrt.NewIllegalArgumentException("No enum constant org.athletech.sim.config.SourceKind." + name))
}

func (sk *SourceKind) Id() string {
	return jrt.String_toLowerCase(sk.Name(), jrt.Locale_ROOT)
}

func SourceKind_parse(s string) *SourceKind {
	if s == jrt.NullString {
		return nil
	}
	return SourceKind_valueOf(jrt.String_replace_char_char(jrt.String_toUpperCase_Locale(jrt.String_trim(s), jrt.Locale_ROOT), '-', '_'))
}
