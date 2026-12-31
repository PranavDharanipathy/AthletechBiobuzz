package jrt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeT struct {
	got  string
	logs []string
}

func (f *fakeT) Helper()        {}
func (f *fakeT) Log(a ...any)   { f.logs = append(f.logs, ToString(a[0])) }
func (f *fakeT) Fatal(a ...any) { f.got = "fatal " + ToString(a[0]) }
func (f *fakeT) Skip(a ...any)  { f.got = "skip " + ToString(a[0]) }

type noteRule struct{ add func(string) }

func (n noteRule) before() { n.add("rule") }
func (n noteRule) after()  { n.add("unrule") }

func TestRunTestOrder(t *testing.T) {
	var log []string
	note := func(s string) func() { return func() { log = append(log, s) } }
	add := func(s string) { log = append(log, s) }
	fail := func(s string) func() { return func() { add(s); Assert_fail_String(s) } }
	open, shut := note("open"), note("shut")
	one := func(name string, before, test, after func(), class bool) string {
		log = nil
		f := &fakeT{}
		RunTest(f, name, func(r *TestRun) {
			if class {
				r.BeforeClass("A", open)
				r.AfterClass("A", shut)
			}
			r.Rule(noteRule{add})
			r.Before(before)
			r.After(after)
			r.Test(test)
		})
		return f.got + "|" + strings.Join(log, " ")
	}
	var x []int32
	var p *TemporaryFolder
	n := func(s string) func() { return note(s) }
	for _, c := range [][2]string{
		{one("A.a", n("b"), n("t"), n("a"), true), "|open rule b t a unrule"},
		{one("A.b", n("b"), fail("t"), n("a"), true), "fatal AssertionError: t|rule b t a unrule"},
		{one("B.a", fail("b"), n("t"), n("a"), false), "fatal AssertionError: b|shut rule b a unrule"},
		{one("A.c", n("b"), fail("t"), fail("a"), true), "fatal AssertionError: a|open rule b t a unrule"},
		{one("C.a", n("b"), func() { Assume_assumeTrue_String_boolean("why", false) }, n("a"), false), "skip why|shut rule b a unrule"},
		{one("C.b", n("b"), func() { x[3]++ }, n("a"), false), "fatal ArrayIndexOutOfBoundsException: Index 3 out of bounds for length 0|rule b a unrule"},
		{one("C.c", n("b"), func() { p.folder = nil }, n("a"), false), "fatal NullPointerException: null|rule b a unrule"},
		{one("C.d", n("b"), func() { panic(NewIOException("x\ny")) }, n("a"), false), "fatal IOException: x\ny|rule b a unrule"},
	} {
		if c[0] != c[1] {
			t.Errorf("got  %s\nwant %s", c[0], c[1])
		}
	}
	f, calls := &fakeT{}, 0
	for _, m := range []string{"D.a", "D.b"} {
		RunTest(f, m, func(r *TestRun) {
			r.BeforeClass("D", func() { calls++; Assert_fail_String("no class") })
			r.Test(func() { t.Error("ran") })
		})
		if f.got != "fatal AssertionError: no class" || calls != 1 {
			t.Errorf("%s: %s, %d calls", m, f.got, calls)
		}
		f.got = ""
	}
}

func TestRunTestFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("JRT_OUT", dir)
	RunTest(&fakeT{}, "E.a", func(r *TestRun) {
		r.BeforeClass("E", func() { System_out.Println_String("not the test's") })
		r.Before(func() { System_out.Print_String("h\u00e9 ") })
		r.Test(func() { System_out.Println_String("there"); Assert_assertEquals_long_long(1, 2) })
	})
	RunTest(&fakeT{}, "E.b", func(r *TestRun) { r.Test(func() { Assume_assumeTrue_boolean(false) }) })
	RunTest(&fakeT{}, "E.c", func(r *TestRun) { r.Test(func() {}) })
	for name, want := range map[string]string{"E.a.out": "h\u00e9 there" + lineSep(), "E.a.status": "FAIL AssertionError: expected:<1> but was:<2>", "E.b.status": "SKIP", "E.b.out": "", "E.c.status": "PASS"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(b) != want {
			t.Errorf("%s: %q %v, want %q", name, b, err, want)
		}
	}
}

func TestTemporaryFolder(t *testing.T) {
	f := NewTemporaryFolder()
	if m := Try(func() { f.GetRoot() }).GetMessage(); m != "the temporary folder has not yet been created" {
		t.Error(m)
	}
	f.before()
	root := f.GetRoot()
	Files_write(root.ToPath().Resolve_String("x"), []byte("1"))
	d := f.NewFolder_String("a", "b")
	if !root.IsDirectory() || !d.IsDirectory() || !f.NewFile().IsFile() || !f.NewFile_String("n").IsFile() || !f.NewFolder().IsDirectory() {
		t.Error("not made")
	}
	if m := Try(func() { f.NewFile_String("n") }).GetMessage(); m != "a file with the name 'n' already exists in the test folder" {
		t.Error(m)
	}
	f.after()
	if root.Exists() {
		t.Error("still there")
	}
}
