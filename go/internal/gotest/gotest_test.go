package gotest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"biobuzz/internal/cycle/build"
	"biobuzz/internal/repo"
)

func feed(text string) (*[]*Result, *parser) {
	got := &[]*Result{}
	p := &parser{seen: map[string]bool{}, real: func(s string) string { return s }, done: func(r *Result) { *got = append(*got, r) }}
	//in odd pieces, as a pipe gives it
	for len(text) > 0 {
		n := min(7, len(text))
		p.Write([]byte(text[:n]))
		text = text[n:]
	}
	return got, p
}

func TestParse(t *testing.T) {
	all, p := feed("\x16=== RUN   TestATest_one\nhello\r\nno newline\x16--- PASS: TestATest_one (1.50s)\n" +
		"\x16=== RUN   TestATest_two\n    \x0fa_test.go:12: java.lang.AssertionError: AssertionError: x expected:<1> but was:<2>\n        \tat jrt.AssertEquals(junit_assert.go:10)\n        \tat simtest.TestATest_two.func1(a_test.go:44)\n    a_test.go:9: AssertionError: x expected:<1> but was:<2>\x0e\n\x16--- FAIL: TestATest_two (0.00s)\n" +
		"\x16=== RUN   TestATest_three\n    a_test.go:3: not here\n\x16--- SKIP: TestATest_three (0.00s)\n" +
		"\x16=== RUN   TestATest_four\nx\x1b\x16--- PASS: TestATest_four (0.00s)\npanic: boom\n\ngoroutine 1 [running]:\nmain()\n\tC:/r/go/jrt/box.go:1 +0x1\nx()\n\tC:/r/go/sim/s.go:77 +0x2\n")
	p.end("CRASH")
	got := *all
	want := []string{
		"PASS ATest.one  1.50 s",
		"FAIL ATest.two  0 ms\n    go/simtest/a_test.go:44: AssertionError: x expected:<1> but was:<2>",
		"SKIP ATest.three  0 ms",
		"FAIL ATest.four  0 ms\n    go/sim/s.go:77: CRASH: boom",
	}
	if len(got) != len(want) {
		t.Fatalf("%d results: %v", len(got), got)
	}
	for i, r := range got {
		if r.Ms < 100 {
			r.Ms = 0
		}
		if r.String() != want[i] {
			t.Errorf("%q, want %q", r, want[i])
		}
	}
	if got[0].Output != "hello\nno newline\n" {
		t.Errorf("output %q", got[0].Output)
	}
}

func TestTimeoutSaysWhere(t *testing.T) {
	all, p := feed("\x16=== RUN   TestATest_hangs\npanic: test timed out after 3s\n\trunning tests:\n\t\tTestATest_hangs (3s)\n\ngoroutine 7 [select (no cases)]:\nbiobuzz/simtest.TestATest_hangs(0x1)\n\tC:/r/go/simtest/a_test.go:47 +0xaa\n")
	p.end("CRASH")
	got := *all
	if len(got) != 1 || !got[0].late || got[0].Where() != "go/simtest/a_test.go:47" || got[0].Message != "TIMEOUT: after 3s" {
		t.Fatalf("%+v", got[0])
	}
}

func TestStarved(t *testing.T) {
	for _, c := range []struct {
		used, usual int // seconds of a minute
		full, want  bool
	}{
		{20, 0, false, true},
		{0, 5, false, false}, // sleeps on a free PC
		{0, 5, true, true},
		{50, 40, true, true}, // seeds on many threads
		{50, 5, true, false}, // spins
		{50, 0, true, false},
		{300, 5, false, false},
	} {
		s := func(n int) time.Duration { return time.Duration(n) * time.Second }
		if starved(s(c.used), time.Minute, s(c.usual), c.full) != c.want {
			t.Errorf("%+v", c)
		}
	}
}

func TestPlan(t *testing.T) {
	known := costs{"A.slow": {5000, 300}, "A.q1": {10, 40}, "A.q2": {20, 60}, "B.q": {5, 40}, "B.big": {130, 40}, "C.bad": {1, 40}}
	var s []string
	for _, g := range plan([]string{"TestA_q1", "TestA_slow", "TestB_q", "TestA_q2", "TestB_big", "TestC_new", "TestC_bad"}, known, map[string]bool{"C.bad": true}) {
		s = append(s, strings.Join(g.tests, "+"))
	}
	want := "TestC_bad TestA_slow TestC_new TestB_big TestA_q1+TestA_q2 TestB_q"
	if strings.Join(s, " ") != want {
		t.Fatalf("%v, want %s", s, want)
	}
}

func TestMemoryHoldsBack(t *testing.T) {
	m := &memory{free: func() int { return 2000 }}
	q := []*group{{mb: 5000}, {mb: 900}}
	if m.pick(q) != 0 {
		t.Fatal("with nothing running the first one goes, whatever it takes")
	}
	m.used = 600
	if m.pick(q) != 1 {
		t.Fatal("the one that fits goes")
	}
	m.used = 1200
	if m.pick(q) != -1 {
		t.Fatal("nothing fits")
	}
	full := &memory{free: func() int { return 80 }, used: 200}
	if full.pick([]*group{{mb: 150}, {mb: 60}}) != 1 {
		t.Fatal("a few small ones run on a full PC too")
	}
	full.used = 260
	if full.pick([]*group{{mb: 150}, {mb: 60}}) != -1 {
		t.Fatal("but only a few")
	}
}

// a pass counts again only while everything it read is the same
func TestReuse(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "Sim/data"), 0o755)
	os.MkdirAll(filepath.Join(root, "go/.bb"), 0o755)
	os.MkdirAll(filepath.Join(root, "in"), 0o755)
	t.Setenv("BB_ROOT", root)
	if repo.Root() != filepath.ToSlash(root) {
		t.Skip("BB_ROOT was read before")
	}
	old := time.Now().Add(-time.Hour)
	file := func(p, text string) {
		p = filepath.Join(root, p)
		os.WriteFile(p, []byte(text), 0o644)
		os.Chtimes(p, old, old)
	}
	file("Sim/data/plant.properties", "a=1")
	file("in/x.txt", "x")
	log := filepath.Join(root, "log")
	made := func(lines string) *record {
		os.WriteFile(log, []byte("# test log\n"+lines), 0o644)
		return newRecord("e", []string{"TestA_x"}, []*Result{{Name: "A.x", Status: Pass}}, log, time.Now())
	}
	if made("getenv SystemRoot\nopen ../in/x.txt\n") != nil {
		t.Fatal("SQLite reads files nobody sees")
	}
	if made("open C:/tools/git.exe\n") != nil {
		t.Fatal("another program reads files nobody sees")
	}
	os.WriteFile(filepath.Join(root, "in/new.txt"), nil, 0o644)
	if made("open ../in/new.txt\n") != nil {
		t.Fatal("it wrote that file itself")
	}
	os.Remove(filepath.Join(root, "in/new.txt"))
	os.WriteFile(log, []byte("# test log\nopen ../in/x"), 0o644)
	if newRecord("e", []string{"TestA_x"}, []*Result{{Name: "A.x", Status: Pass}}, log, time.Now()) != nil {
		t.Fatal("a log that is cut short proves nothing")
	}

	exe := filepath.ToSlash(filepath.Join(root, "go/.bb/e"))
	again := func() bool {
		r := &runner{exe: fakeExe(exe), known: costs{}, results: map[string]*Result{}, each: func(*Result) {}}
		return len(r.reuse([]string{"TestA_x"})) == 0
	}
	keep := func() {
		looks.Clear() //it's for one run of bb
		rec := made("getenv FAKE\nchdir ../in\nopen x.txt\nstat y.txt\nopen .\n")
		if rec == nil {
			t.Fatal("nothing wrong with that one")
		}
		r := &runner{exe: fakeExe(exe), records: []*record{rec}}
		if err := r.remember(); err != nil {
			t.Fatal(err)
		}
	}
	for why, change := range map[string]func(){
		"a file it read":            func() { file("in/x.txt", "y") },
		"a file that wasn't there":  func() { file("in/y.txt", "") },
		"a folder it listed":        func() { file("in/z.txt", "") },
		"a variable it asked for":   func() { t.Setenv("FAKE", fmt.Sprint(time.Now().UnixNano())) },
		"the plant, read before it": func() { file("Sim/data/plant.properties", "a=2") },
	} {
		keep()
		if !again() {
			t.Fatal("nothing changed and it ran again")
		}
		change()
		if again() {
			t.Fatalf("%s changed and the old pass still counted", why)
		}
	}
	keep()
	exe += "2"
	if again() {
		t.Fatal("another program, and the old pass still counted")
	}
}

// a list that was cut short would leave tests out, and nobody would miss them
func TestListIsWhole(t *testing.T) {
	exe := filepath.ToSlash(filepath.Join(t.TempDir(), "e"))
	keep := func(text string) { os.WriteFile(exe+".list", []byte(text), 0o644) }
	keep("TestA_a\nTestA_b\n" + build.ListEnd)
	if l, err := list(context.Background(), exe); err != nil || strings.Join(l, " ") != "TestA_a TestA_b" {
		t.Fatal(l, err)
	}
	for _, cut := range []string{"", "TestA_a\n", "TestA_a\nTestA_b\n", "TestA_a\nTestA_b\ne", "TestA_a\n\x00\x00\x00\x00"} {
		keep(cut)
		if l, err := list(context.Background(), exe); err == nil {
			t.Errorf("%q counted as %v", cut, l) //it asks the program, which isn't there
		}
	}
}

// what's left in somebody's shell doesn't change what is tested
func TestForeignVariables(t *testing.T) {
	was := environment()
	for _, k := range []string{"BB_SET", "JRT_SIM", "JRT_OUT", "BB_FRESH", "GODEBUG"} {
		t.Setenv(k, "x")
		if asked()[k] != "" {
			t.Errorf("%s reaches the tests", k)
		}
	}
	if environment() != was {
		t.Error("and it counts as another environment")
	}
}
