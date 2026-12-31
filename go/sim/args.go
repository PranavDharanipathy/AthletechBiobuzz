package sim

import "biobuzz/jrt"

type Args struct {
	Positional_ *jrt.List[string]
	Options     *jrt.Map[string, string]
	Used        *jrt.Set[string]
}

func NewArgs(argv []string) *Args {
	args := &Args{Positional_: jrt.NewArrayList[string](), Options: jrt.NewHashMap[string, string](), Used: jrt.NewHashSet[string]()}
	for i := int32(0); i < int32(len(argv)); i++ {
		a := argv[i]
		if jrt.String_startsWith_String(a, "--") && jrt.String_length(a) > 2 {
			name := jrt.String_substring_int(a, 2)
			eq := jrt.String_indexOf(name, '=')
			if eq >= 0 {
				args.Options.Put(jrt.String_substring_int_int(name, 0, eq), jrt.String_substring_int(name, eq+1))
			} else if i+1 < int32(len(argv)) && !Args_looksLikeOption(argv[i+1]) {
				i++
				args.Options.Put(name, argv[i])
			} else {
				args.Options.Put(name, "true")
			}
		} else {
			args.Positional_.Add(a)
		}
	}
	return args
}

func Args_looksLikeOption(s string) bool {
	return jrt.String_startsWith_String(s, "--") && jrt.String_length(s) > 2 && !jrt.Character_isDigit(jrt.String_charAt(s, 2))
}

func (args *Args) Positional() *jrt.List[string] {
	return args.Positional_
}

func (args *Args) Pos(i int32) string {
	if i < args.Positional_.Size() {
		return args.Positional_.Get(i)
	}
	return jrt.NullString
}

func (args *Args) Flag(name string) bool {
	args.Used.Add(name)
	v := args.Options.Get(name)
	return v != jrt.NullString && !jrt.String_equalsIgnoreCase(v, "false") && !jrt.String_equals_String(v, "0")
}

func (args *Args) Str(name, fallback string) string {
	args.Used.Add(name)
	return jrt.Map_getOrDefault(args.Options, name, fallback)
}

func (args *Args) Num(name string, fallback float64) float64 {
	args.Used.Add(name)
	v := args.Options.Get(name)
	if v == jrt.NullString {
		return fallback
	}
	var result float64
	if e := jrt.Try(func() { result = jrt.Double_parseDouble(v) }); e != nil {
		if !e.Is(jrt.NumberFormatException_class) {
			panic(e)
		}
		panic(jrt.NewIllegalArgumentException("--" + jrt.Str(name) + " needs a number, got '" + jrt.Str(v) + "'"))
	}
	return result
}

func (args *Args) Integer(name string, fallback int32) int32 {
	return int32(jrt.Math_round(args.Num(name, float64(fallback))))
}

func (args *Args) Has(name string) bool {
	args.Used.Add(name)
	return args.Options.ContainsKey(name)
}

func (args *Args) Unused() *jrt.List[string] {
	out := jrt.NewArrayList[string]()
	for k := range jrt.Map_keySet(args.Options).All() {
		if !args.Used.Contains(k) {
			out.Add("--" + jrt.Str(k))
		}
	}
	return out
}
