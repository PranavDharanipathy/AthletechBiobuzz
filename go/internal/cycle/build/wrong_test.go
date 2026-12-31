package build

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ways to end up with a program that isn't what the sources say

func ensure(t *testing.T, g Target) *Exe {
	t.Helper()
	e, err := g.Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func swap(t *testing.T, path, from, to string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), from) {
		t.Fatal(path, err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(b), from, to, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// a copy of the whole folder, go/.bb with it
func TestCopiedFolder(t *testing.T) {
	g := module(t)
	ensure(t, g)
	c := g
	c.Dir = filepath.ToSlash(t.TempDir())
	if err := os.CopyFS(c.Dir, os.DirFS(g.Dir)); err != nil {
		t.Fatal(err)
	}
	swap(t, c.Dir+"/gen/robot/r.go", "return 40", "return 41")
	if passes(t, ensure(t, c)) {
		t.Fatal("the copy was judged by the folder it came from")
	}
	if !passes(t, ensure(t, g)) {
		t.Fatal("and the other way round")
	}
}

// zeros where the bytes were, with the old size and time
func lose(t *testing.T, path string) {
	t.Helper()
	i, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(path, make([]byte, i.Size()), 0o755)
	os.Chtimes(path, i.ModTime(), i.ModTime())
}

func TestPowerCut(t *testing.T) {
	g := module(t)
	robot := g.Dir + "/gen/robot/r.go"
	long := time.Now().Add(-time.Hour)
	os.Chtimes(robot, long, long)
	e := ensure(t, g)
	objects, _ := filepath.Glob(g.out("pkg/gen_robot-*.a"))
	was := Booted
	defer func() { Booted = was }()
	start := time.Now().UnixNano()
	Booted = func() int64 { return start }

	lose(t, e.Path)
	lose(t, objects[0])
	e = ensure(t, g)
	if !e.Built || !passes(t, e) {
		t.Fatal("a damaged program or package was kept")
	}
	if ensure(t, g).Built {
		t.Fatal("once is enough")
	}
	text, _ := os.ReadFile(robot)
	start = time.Now().UnixNano()
	lose(t, robot)
	if _, err := g.Ensure(context.Background()); err == nil {
		t.Fatal("a source lost its bytes and nobody saw it")
	}
	os.WriteFile(robot, text, 0o644)
	if !passes(t, ensure(t, g)) {
		t.Fatal("it doesn't come back")
	}
}

// the size and the time of a file say nothing changed, its bytes do (a restored backup)
func TestSeenIsWrong(t *testing.T) {
	g := module(t)
	robot := g.Dir + "/gen/robot/r.go"
	long := time.Now().Add(-time.Hour)
	os.Chtimes(robot, long, long)
	ensure(t, g)
	swap(t, robot, "return 40", "return 41")
	os.Chtimes(robot, long, long)
	swap(t, g.Dir+"/simtest/a_test.go", "n != 42", "n  != 43")
	os.RemoveAll(g.out("pkg"))
	if !passes(t, ensure(t, g)) {
		t.Fatal("41 + 2 isn't 43")
	}
}

func TestSavedAndUndone(t *testing.T) {
	d := filepath.ToSlash(t.TempDir())
	write(t, d, map[string]string{"a.go": "package a\n"})
	s := Take(map[string]Kind{d: GoCode}, []string{d + "/go.mod"})
	if !s.Untouched() {
		t.Fatal("nobody did")
	}
	time.Sleep(30 * time.Millisecond)
	write(t, d, map[string]string{"a.go": "package b\n"})
	time.Sleep(30 * time.Millisecond)
	write(t, d, map[string]string{"a.go": "package a\n"})
	if s.Untouched() {
		t.Fatal("whoever read it in between has the other one")
	}
	if what, _ := s.Changed(); what != "" {
		t.Fatal("it is what it was")
	}
	for _, change := range []func(){
		func() { write(t, d, map[string]string{"go.mod": "module a\n"}) },
		func() { write(t, d, map[string]string{"b.go": "package a\n"}) },
		func() { os.Remove(d + "/a.go") },
	} {
		s = Take(map[string]Kind{d: GoCode}, []string{d + "/go.mod"})
		change()
		if s.Untouched() {
			t.Fatal("a file came or went")
		}
	}
}

func TestSkeleton(t *testing.T) {
	base := "package a\n\nimport (\n\t\"testing\"\n)\n\nfunc TestA(t *testing.T) {\n\tt.Log(1)\n}\n"
	of := func(s string) string { return skeleton("a_test.go", []byte(s)) }
	if of(base) != of(strings.Replace(base, "Log(1)", "Log(2)", 1)) || of(base) != of(strings.ReplaceAll(base, "\n", "\r\n")) {
		t.Error("a body or line ends don't change the plan")
	}
	for _, x := range [][2]string{
		{"\t\"testing\"\n", "\t\"testing\"\n    \"strings\"\n"},
		{"func TestA(", "func TestB("},
		{"func TestA(t", "func TestGr\u00f6\u00dfe(t *testing.T) {}\n\nfunc TestA(t"},
		{"func TestA(t *testing.T)", "func TestA(t *testing.B)"},
		{"package a\n", "//go:build windows\n\npackage a\n"},
	} {
		for _, end := range []string{"\n", "\r\n"} {
			a, b := strings.ReplaceAll(base, "\n", end), strings.ReplaceAll(strings.Replace(base, x[0], x[1], 1), "\n", end)
			if of(a) == of(b) {
				t.Errorf("not seen (%q): %q", end, x[1])
			}
		}
	}
}

// a clock that was ahead leaves files from the future
func TestFutureFiles(t *testing.T) {
	g := module(t)
	soon := time.Now().Add(48 * time.Hour)
	for _, p := range []string{"jrt/jrt.go", "gen/robot/r.go", "go.mod"} {
		os.Chtimes(filepath.Join(g.Dir, p), soon, soon)
	}
	if !passes(t, ensure(t, g)) {
		t.Fatal("42")
	}
	g.Name, g.Pkg, g.Test = "plain", "./cmd", false
	write(t, g.Dir, map[string]string{"cmd/main.go": "package main\n\nimport \"biobuzz/gen/robot\"\n\nfunc main() { println(robot.Big()) }\n"})
	ensure(t, g)
}
