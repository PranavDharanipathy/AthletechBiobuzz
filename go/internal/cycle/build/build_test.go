package build

import (
	"context"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const sample = "package p\n\nimport \"fmt\"\n\n// A is\n// two lines\nfunc A() {\n\tfmt.Println(`\nfunc notMine() {\n`)\n}\n\nvar x = 1\n\n//go:noinline\nfunc B() int {\n\treturn x\n}\n"

func TestSpreadKeepsTheProgram(t *testing.T) {
	out, where, at := Spread([]byte(sample))
	want := []int{3, 5, 13, 15}
	if fmt.Sprint(at) != fmt.Sprint(want) {
		t.Fatalf("declarations at %v, want %v", at, want)
	}
	for _, w := range where {
		if w%stride != 0 {
			t.Fatalf("a declaration at line %d", w)
		}
	}
	back, err := format.Source(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(back) != sample {
		t.Fatalf("changed the program:\n%s", back)
	}
	lines := strings.Split(string(out), "\n")
	real := strings.Split(sample, "\n")
	for i, l := range lines {
		if l != "" && real[RealLine([]byte(sample), i+1)-1] != l {
			t.Fatalf("line %d %q is really line %d %q", i+1, l, RealLine([]byte(sample), i+1), real[RealLine([]byte(sample), i+1)-1])
		}
	}
}

func TestSpreadHoldsTheRestStill(t *testing.T) {
	_, a, _ := Spread([]byte(sample))
	_, b, _ := Spread([]byte(strings.Replace(sample, "\tfmt.Println", "\tx++\n\tx++\n\tfmt.Println", 1)))
	if fmt.Sprint(a) != fmt.Sprint(b) {
		t.Fatalf("%v moved to %v", a, b)
	}
}

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, s := range files {
		p = filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func module(t *testing.T) Target {
	root := filepath.ToSlash(t.TempDir())
	write(t, root, map[string]string{
		"go.mod":            "module biobuzz\n\ngo 1.27\n",
		"jrt/jrt.go":        "package jrt\n\n//go:noinline\nfunc Two() int { return 2 }\n",
		"gen/robot/r.go":    "package robot\n\nimport \"biobuzz/jrt\"\n\nvar State int\n\n//go:noinline\nfunc Big() int {\n\treturn 40 + jrt.Two()\n}\n\nfunc Other() string { return \"other\" }\n",
		"sim/s.go":          "package sim\n\nimport \"biobuzz/gen/robot\"\n\nfunc Run() int { return robot.Big() }\n",
		"simtest/a_test.go": "package simtest\n\nimport (\n\t\"testing\"\n\n\t\"biobuzz/gen/robot\"\n\t\"biobuzz/sim\"\n)\n\nfunc TestA(t *testing.T) {\n\tif n := sim.Run(); n != 42 {\n\t\tt.Fatal(n, robot.Other())\n\t}\n}\n",
	})
	return Target{Name: "simtest", Dir: root, Pkg: "./simtest", Test: true}
}

func passes(t *testing.T, e *Exe) bool {
	t.Helper()
	c := exec.Command(e.Path, "-test.run", ".")
	text, err := c.CombinedOutput()
	if err != nil && !strings.Contains(string(text), "FAIL") {
		t.Fatalf("%v\n%s", err, text)
	}
	return err == nil
}

func built(t *testing.T, g Target, name string) int {
	t.Helper()
	l, _ := filepath.Glob(g.out("pkg/" + name + "-*.a"))
	return len(l)
}

func TestOnlyWhatChangedIsCompiled(t *testing.T) {
	g := module(t)
	ctx := context.Background()
	e, err := g.Ensure(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !e.Stamp.Padded {
		t.Fatal("the go command built it, not bb")
	}
	if !passes(t, e) {
		t.Fatal("42 isn't 42")
	}
	if again, err := g.Ensure(ctx); err != nil || again.Built || again.Path != e.Path {
		t.Fatalf("built again without a change: %+v %v", again, err)
	}

	//a longer body: only robot
	robot := filepath.Join(g.Dir, "gen/robot/r.go")
	b, _ := os.ReadFile(robot)
	os.WriteFile(robot, []byte(strings.Replace(string(b), "\treturn 40 +", "\tState++\n\n\treturn 41 +", 1)), 0o644)
	e, err = g.Ensure(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if passes(t, e) {
		t.Fatal("a stale robot was tested")
	}
	if built(t, g, "gen_robot") != 2 || built(t, g, "sim") != 1 || built(t, g, "simtest") != 1 {
		t.Fatalf("robot %d, sim %d, simtest %d", built(t, g, "gen_robot"), built(t, g, "sim"), built(t, g, "simtest"))
	}

	//the same for a package under all others
	jrt := filepath.Join(g.Dir, "jrt/jrt.go")
	two, _ := os.ReadFile(jrt)
	os.WriteFile(jrt, []byte(strings.Replace(string(two), "return 2", "return 1", 1)), 0o644)
	if e, err = g.Ensure(ctx); err != nil || !passes(t, e) {
		t.Fatalf("41 + 1 isn't 42: %v", err)
	}
	if built(t, g, "jrt") != 2 || built(t, g, "gen_robot") != 2 || built(t, g, "sim") != 1 {
		t.Fatalf("jrt %d, robot %d, sim %d", built(t, g, "jrt"), built(t, g, "gen_robot"), built(t, g, "sim"))
	}
	os.WriteFile(jrt, two, 0o644)

	//what others can see: everything above it
	os.WriteFile(robot, []byte(strings.Replace(string(b), "func Big() int {", "func Big() int32 {", 1)), 0o644)
	if _, err = g.Ensure(ctx); err == nil || !strings.Contains(err.Error(), "gen/robot/r.go:9:9: cannot use") {
		t.Fatalf("the wrong type compiled, or the line is off: %v", err)
	}

	//a library function that isn't there
	os.WriteFile(robot, []byte(strings.Replace(string(b), "jrt.Two()", "jrt.Three()", 1)), 0o644)
	if _, err = g.Ensure(ctx); err == nil || !strings.Contains(err.Error(), "gen/robot/r.go:9:18: undefined: jrt.Three") {
		t.Fatal(err)
	}
	//and now it is: the library's change must be seen
	write(t, g.Dir, map[string]string{"jrt/three.go": "package jrt\n\nfunc Three() int { return 2 }\n"})
	if e, err = g.Ensure(ctx); err != nil || !passes(t, e) {
		t.Fatal(err)
	}
	//a new test file
	write(t, g.Dir, map[string]string{"simtest/b_test.go": "package simtest\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) { t.Fatal(\"b\") }\n"})
	if e, err = g.Ensure(ctx); err != nil || passes(t, e) {
		t.Fatalf("the new test didn't run: %v", err)
	}
	//and gone again
	os.Remove(filepath.Join(g.Dir, "simtest/b_test.go"))
	if e, err = g.Ensure(ctx); err != nil || !passes(t, e) {
		t.Fatalf("the old test still runs: %v", err)
	}
}

// the go command does a package with assembler, bb the ones above it
func TestAssembler(t *testing.T) {
	g := module(t)
	write(t, g.Dir, map[string]string{"jrt/five.go": "package jrt\n\nfunc five() int\n\n//go:noinline\nfunc Five() int { return five() }\n",
		"jrt/five_amd64.s": "TEXT \u00b7five(SB), 4, $0-8\n\tMOVQ $5, ret+0(FP)\n\tRET\n", "jrt/five_arm64.s": "TEXT \u00b7five(SB), 4, $0-8\n\tMOVD $5, R0\n\tMOVD R0, ret+0(FP)\n\tRET\n"})
	robot := filepath.Join(g.Dir, "gen/robot/r.go")
	b, _ := os.ReadFile(robot)
	os.WriteFile(robot, []byte(strings.Replace(string(b), "40 + jrt.Two()", "37 + jrt.Five()", 1)), 0o644)
	e, err := g.Ensure(context.Background())
	if err != nil || !e.Stamp.Padded || !passes(t, e) {
		t.Fatal(err)
	}
	if built(t, g, "jrt") != 0 || built(t, g, "gen_robot") != 1 {
		t.Fatalf("jrt %d, robot %d", built(t, g, "jrt"), built(t, g, "gen_robot"))
	}
	five := filepath.Join(g.Dir, "jrt/five.go")
	b, _ = os.ReadFile(five)
	os.WriteFile(five, []byte(strings.Replace(string(b), "return five()", "return five() + 1", 1)), 0o644)
	if e, err = g.Ensure(context.Background()); err != nil || passes(t, e) {
		t.Fatalf("a stale library was linked: %v", err)
	}
	if built(t, g, "gen_robot") != 1 {
		t.Fatal("the robot was compiled again though the library shows the same")
	}
}

func TestManyAtOnce(t *testing.T) {
	g := module(t)
	var all sync.WaitGroup
	paths := make([]string, 8)
	for i := range paths {
		all.Go(func() {
			e, err := g.Ensure(context.Background())
			if err != nil {
				t.Error(err)
				return
			}
			paths[i] = e.Path
		})
	}
	all.Wait()
	for _, p := range paths {
		if p != paths[0] {
			t.Fatal(paths)
		}
	}
}

func TestStampSeesEveryChange(t *testing.T) {
	d := filepath.ToSlash(t.TempDir())
	write(t, d, map[string]string{"a.go": "package a\n", "notes.txt": "x"})
	s := Take(map[string]Kind{d: GoCode}, []string{d + "/go.mod"})
	b := s.Bytes()
	s, err := ParseStamp(b)
	if err != nil || string(s.Bytes()) != string(b) {
		t.Fatal("doesn't read back", err)
	}
	same := func(want bool, why string) {
		t.Helper()
		if what, _ := s.Changed(); (what == "") != want {
			t.Fatalf("%s: changed %q", why, what)
		}
	}
	same(true, "nothing")
	i, _ := os.Stat(d + "/a.go")
	os.WriteFile(d+"/a.go", []byte("package b\n"), 0o644)
	os.Chtimes(d+"/a.go", i.ModTime(), i.ModTime())
	same(false, "same size and time, other bytes, just written")
	os.WriteFile(d+"/a.go", []byte("package a\n"), 0o644)
	later := time.Now().Add(time.Hour)
	os.Chtimes(d+"/a.go", later, later)
	same(true, "only the time")
	write(t, d, map[string]string{"a_test.go": "package a\n", "more.txt": "x"})
	same(true, "a test and a text don't go into it")
	write(t, d, map[string]string{"go.mod": "module a\n"})
	same(false, "a file that wasn't there")
	os.Remove(d + "/go.mod")
	write(t, d, map[string]string{"b.go": "package a\n"})
	same(false, "a new file")
}
