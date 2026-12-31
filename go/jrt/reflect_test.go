package jrt

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type tuned struct{ Kp float64 }

var tunedN = int32(3)

func TestClassFields(t *testing.T) {
	made := 0
	c := NewClass("org.x.Tuned$Config", func() []*Field {
		made++
		return []*Field{
			NewField("kp", "double", func(o any) any { return o.(*tuned).Kp }, func(o, v any) { o.(*tuned).Kp = v.(float64) }),
			NewField("N", "int", func(any) any { return tunedN }, func(_, v any) { tunedN = v.(int32) }),
			NewField("NAME", "String", func(any) any { return NullString }, nil),
			NewPrivateField("hid", "int", func(any) any { return int32(9) }, nil),
		}
	})
	x := &tuned{1}
	c.GetDeclaredField("kp").SetDouble(x, 2.5)
	fs := c.GetFields()
	if x.Kp != 2.5 || len(fs) != 3 || fs[1].GetName() != "N" || fs[1].Get(nil) != any(int32(3)) || fs[2].Get(nil) != nil || fs[0].GetDouble(x) != 2.5 || len(c.GetDeclaredFields()) != 4 || made != 1 {
		t.Error("fields", x.Kp, len(fs), made)
	}
	if c.GetSimpleName() != "Config" || c.ToString() != "class org.x.Tuned$Config" {
		t.Error(c.GetSimpleName(), c.ToString())
	}
	for want, f := range map[string]func(){
		"java.lang.NoSuchFieldException: nope": func() { c.GetDeclaredField("nope") },
		"java.lang.NullPointerException":       func() { c.GetDeclaredField(NullString) },
		"java.lang.IllegalAccessException: Can not set final String field org.x.Tuned$Config.NAME to java.lang.String": func() { c.GetDeclaredField("NAME").Set(nil, "x") },
	} {
		if e := Try(f); e == nil || e.ToString() != want {
			t.Error(e, "want", want)
		}
	}
}

func TestResources(t *testing.T) {
	root := t.TempDir()
	at := filepath.Join(root, "go", "simtest", "testdata", "a")
	for _, d := range []string{at, filepath.Join(root, "Sim", "data"), filepath.Join(root, "go", "simtest")} {
		if err := os.MkdirAll(d, 0o777); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(at, "b.csv"), []byte("x,y\r\n1,2"), 0o666)
	c := NewClass("a.T", nil)
	for _, d := range []string{"go/simtest", "Sim", "."} {
		t.Chdir(filepath.Join(root, d))
		if c.GetResource("/a/b.csv") == nil || c.GetResource("b.csv") == nil || c.GetResource("/a/c.csv") != nil || !IsNull(c.GetResourceAsStream("/a/c.csv")) {
			t.Error("resource from", d)
		}
		if s := allLines(NewBufferedReader(NewInputStreamReader_InputStream_String(c.GetResourceAsStream("/a/b.csv"), "UTF-8"))); s != "[<x,y>, <1,2>]" {
			t.Error(s)
		}
	}
}

func TestNow(t *testing.T) {
	a := time.Now().UnixMilli()
	i := Instant_now()
	if d := i.ToEpochMilli() - a; d < 0 || d > 5000 {
		t.Error("now is off by", d, "ms")
	}
	if s := i.TruncatedTo(ChronoUnit_SECONDS).ToString(); len(s) != 20 || s[19] != 'Z' {
		t.Error(s)
	}
}

func TestAllocatedBytes(t *testing.T) {
	b := ManagementFactory_getThreadMXBean()
	id := Thread_currentThread().GetId()
	var keep [][]byte
	a := b.GetThreadAllocatedBytes(id)
	for range 100 {
		keep = append(keep, make([]byte, 1000))
	}
	if d := b.GetThreadAllocatedBytes(id) - a; d < 100000 || d > 200000 {
		t.Error("allocated", d, len(keep))
	}
}
