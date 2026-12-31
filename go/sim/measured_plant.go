package sim

import (
	"sync"

	"biobuzz/jrt"
)

// the robot as measured (Sim/data/sudoxe_plant.properties): every sim starts from it

var MeasuredPlant_static = sync.OnceFunc(func() {
	MeasuredPlant_load()
})

const MeasuredPlant_NAME = "sudoxe_plant.properties"

var (
	MeasuredPlant_VALUES = jrt.NewLinkedHashMap[string, jrt.Double]()
	MeasuredPlant_FROM   = jrt.NewLinkedHashMap[string, string]()
)

func MeasuredPlant_load() {
	var file *jrt.Path
	for _, dir := range []string{"data", "Sim/data", "../Sim/data"} {
		p := jrt.Paths_get(dir, MeasuredPlant_NAME)
		if file == nil && jrt.Files_isRegularFile(p) {
			file = p
		}
	}
	if file == nil {
		panic(jrt.NewIllegalStateException_String("Sim/data/" + MeasuredPlant_NAME + " not found from " + jrt.Str_Object(jrt.Paths_get("").ToAbsolutePath())))
	}
	if e := jrt.Try(func() {
		for line := range jrt.Files_readAllLines(file, jrt.StandardCharsets_UTF_8).All() {
			s := jrt.String_trim(line)
			if jrt.String_isEmpty(s) || jrt.String_startsWith_String(s, "#") {
				continue
			}
			eq, bar := jrt.String_indexOf(s, '='), jrt.String_indexOf(s, '|')
			key := jrt.String_trim(jrt.String_substring_int_int(s, 0, eq))
			var v int32
			if bar < 0 {
				v = jrt.String_length(s)
			} else {
				v = bar
			}
			MeasuredPlant_VALUES.Put(key, jrt.Double_valueOf(jrt.Double_parseDouble(jrt.String_trim(jrt.String_substring_int_int(s, eq+1, v)))))
			var v2 string
			if !(bar < 0) {
				v2 = jrt.String_trim(jrt.String_substring_int(s, bar+1))
			}
			MeasuredPlant_FROM.Put(key, v2)
		}
	}); e != nil {
		if !e.Is(jrt.IOException_class) {
			panic(e)
		}
		panic(jrt.NewIllegalStateException_String_Throwable("can't read "+jrt.Str_Object(file), e))
	}
}

func MeasuredPlant_get(key string) float64 {
	MeasuredPlant_static()
	v := MeasuredPlant_VALUES.Get(key)
	if !v.Ok {
		panic(jrt.NewIllegalArgumentException(MeasuredPlant_NAME + " has no " + jrt.Str(key)))
	}
	return v.Unbox()
}

// "db." = measured on the robot, "cad." = from the CAD
func MeasuredPlant_profileKeys(prefix string) *jrt.List[string] {
	MeasuredPlant_static()
	keys := jrt.NewArrayList[string]()
	for key := range jrt.Map_keySet(MeasuredPlant_VALUES).All() {
		if jrt.String_startsWith_String(key, prefix) {
			keys.Add(jrt.String_substring_int(key, jrt.String_length(prefix)))
		}
	}
	return keys
}

// every "db.<profile key>" into a profile as measured, every "cad.<profile key>" as manual. A db one whose note says "not measured"
// goes in as manual too, over the old robot's measurement
func MeasuredPlant_writeTo(db *ProfileDb, force bool) int32 {
	MeasuredPlant_static()
	var n int32
	for e := range jrt.Map_entrySet(MeasuredPlant_VALUES).All() {
		cad := jrt.String_startsWith_String(e.GetKey(), "cad.")
		if !cad && !jrt.String_startsWith_String(e.GetKey(), "db.") {
			continue
		}
		key := jrt.String_substring_int(e.GetKey(), either[int32](cad, 4, 3))
		guess := !cad && jrt.String_contains(MeasuredPlant_FROM.Get(e.GetKey()), "not measured")
		source := db.AddSource(either(cad || guess, SourceKind_MANUAL, SourceKind_MEASURED), "Sim/data/"+MeasuredPlant_NAME, MeasuredPlant_FROM.Get(e.GetKey()))
		w := db.SetParam(key, e.GetValue(), jrt.NullString, jrt.Double{}, source, force || guess)
		if w == ProfileDb_Write_UNKNOWN {
			panic(jrt.NewIllegalStateException_String(MeasuredPlant_NAME + ": the Catalog has no " + key))
		}
		if w == ProfileDb_Write_WRITTEN {
			n++
		}
	}
	return n
}
