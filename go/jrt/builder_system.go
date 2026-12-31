package jrt

import (
	"os"
	"strings"
	_ "unsafe"
)

//go:linkname nanotime runtime.nanotime
func nanotime() int64

func System_nanoTime() int64 { return nanotime() }

func System_exit(code int32) {
	FlushOut()
	os.Exit(int(code))
}

func System_getenv_String(name string) string {
	nn(name)
	if v, ok := os.LookupEnv(name); ok {
		return v
	}
	return NullString
}

func System_getenv() *Map[string, string] {
	m := NewHashMap[string, string]()
	for _, e := range os.Environ() {
		// Windows has "=C:=C:\dir" entries
		if i := strings.IndexByte(e[min(1, len(e)):], '='); i >= 0 {
			m.Put(e[:i+1], e[i+2:])
		}
	}
	return m
}

func System_lineSeparator() string { return lineSep() }

func System_identityHashCode(x any) int32 {
	if IsNull(x) {
		return 0
	}
	return IdentityHash(x)
}

func System_arraycopy[T any](src []T, from int32, dst []T, to, n int32) {
	if src == nil || dst == nil {
		throwNull()
	}
	if n < 0 || from < 0 || to < 0 || int64(from)+int64(n) > int64(len(src)) || int64(to)+int64(n) > int64(len(dst)) {
		throwCopy(ClassName(src), int64(len(src)), int64(len(dst)), int64(from), int64(to), int64(n))
	}
	copy(dst[to:to+n], src[from:from+n])
}

func throwCopy(class string, a, b, from, to, n int64) {
	t := "object array["
	switch class {
	case "[D":
		t = "double["
	case "[I":
		t = "int["
	case "[J":
		t = "long["
	case "[B":
		t = "byte["
	case "[Z":
		t = "boolean["
	case "[F":
		t = "float["
	case "[C":
		t = "char["
	}
	m := ""
	switch {
	case from < 0:
		m = "source index " + Str_long(from) + " out of bounds for " + t + Str_long(a) + "]"
	case to < 0:
		m = "destination index " + Str_long(to) + " out of bounds for " + t + Str_long(b) + "]"
	case n < 0:
		m = "length " + Str_long(n) + " is negative"
	case from+n > a:
		m = "last source index " + Str_long(from+n) + " out of bounds for " + t + Str_long(a) + "]"
	default:
		m = "last destination index " + Str_long(to+n) + " out of bounds for " + t + Str_long(b) + "]"
	}
	panic(newThrowable(ArrayIndexOutOfBoundsException_class, "arraycopy: "+m, nil))
}
