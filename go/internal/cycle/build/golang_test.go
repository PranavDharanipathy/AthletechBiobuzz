package build

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"biobuzz/internal/proc"
)

func TestSettings(t *testing.T) {
	for _, c := range []struct {
		goos, goarch string
		sqlite       bool
		want         string
	}{
		{"windows", "amd64", true, "GOFLAGS=-buildvcs=false CGO_ENABLED=0"},
		{"darwin", "arm64", true, "GOFLAGS=-buildvcs=false -gcflags=all=-d=fmahash=qn CGO_ENABLED=1"},
		{"darwin", "arm64", false, "GOFLAGS=-buildvcs=false -gcflags=all=-d=fmahash=qn CGO_ENABLED=0"},
		{"darwin", "amd64", true, "GOFLAGS=-buildvcs=false CGO_ENABLED=1"},
		{"linux", "amd64", true, "GOFLAGS=-buildvcs=false CGO_ENABLED=1"},
	} {
		if got := strings.Join(settings(c.goos, c.goarch, c.sqlite), " "); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

func TestNoCompiler(t *testing.T) {
	for _, c := range []struct{ goos, cc, there, says string }{
		{"windows", "", "", ""},
		{"darwin", "", "xcode-select -p", ""},
		{"darwin", "", "gcc", "xcode-select --install"},
		{"darwin", "zig cc", "zig", ""},
		{"linux", "", "gcc", ""},
		{"linux", "", "", "sudo apt install gcc libsqlite3-dev"},
		{"linux", "nocc", "gcc", "CC is nocc"},
	} {
		err := compilerThere(c.goos, c.cc, func(name string, args ...string) error {
			if strings.Join(append([]string{name}, args...), " ") == c.there {
				return nil
			}
			return errors.New("no")
		})
		if (err != nil) != (c.says != "") || err != nil && !strings.Contains(err.Error(), c.says) {
			t.Errorf("%+v: %v", c, err)
		}
	}
	if s := hint("fatal error: sqlite3.h: No such file"); !strings.Contains(s, "libsqlite3-dev") {
		t.Error(s)
	}
}

// for a while this PC builds as another one would
func builtOn(t *testing.T, os, arch string) {
	a, b := goos, goarch
	goos, goarch = os, arch
	t.Cleanup(func() { goos, goarch = a, b })
}

var fused = regexp.MustCompile(`\bFN?M(ADD|SUB)[SD]?\b`)

// everything a new Mac does but start the program: Go's own commands with bb's flags, no multiply and add in one rounding
func TestMac(t *testing.T) {
	builtOn(t, "darwin", "arm64")
	g := module(t)
	g.NoSQL = true
	swap(t, g.Dir+"/gen/robot/r.go", "func Other()", "//go:noinline\nfunc Fused(a, b, c float64) float64 { return a*b + c }\n\nfunc Other()")
	swap(t, g.Dir+"/simtest/a_test.go", "robot.Other())", "robot.Other(), robot.Fused(1, 2, 3))")
	e := ensure(t, g)
	b, err := os.ReadFile(e.Path)
	if err != nil || !strings.HasPrefix(string(b), "\xcf\xfa\xed\xfe") {
		t.Fatal("not a Mac's program:", err)
	}
	l, _ := filepath.Glob(g.out("pkg/gen_robot-*.a"))
	text, err := proc.Command("go", "tool", "objdump", "-s", "robot.Fused", l[0]).CombinedOutput()
	if err != nil || !strings.Contains(string(text), "FMUL") {
		t.Fatalf("%v\n%s", err, text)
	}
	if fused.Match(text) {
		t.Errorf("a*b + c is rounded once:\n%s", text)
	}
	p := readPlan(g.out("simtest.plan"))
	if p == nil || !strings.Contains(p.How, "fmahash=qn") {
		t.Fatal("not bb's own build")
	}
}

// a package in C under the robot's, as jrt's SQLite is on a Mac
func TestWithC(t *testing.T) {
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skip("no gcc")
	}
	was := needsC
	needsC = func(string) bool { return true }
	defer func() { needsC = was }()
	g := module(t)
	write(t, g.Dir, map[string]string{"jrt/c.go": "package jrt\n\n/*\n#include <math.h>\n#cgo LDFLAGS: -lm\nstatic double three(double x) { return sqrt(x); }\n*/\nimport \"C\"\n\nfunc Three() int { return int(C.three(9)) }\n"})
	swap(t, g.Dir+"/gen/robot/r.go", "40 + jrt.Two()", "39 + jrt.Three()")
	e, err := g.Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !e.Stamp.Padded {
		b, _ := os.ReadFile(g.out("simtest.steps"))
		t.Fatalf("the go command built it, not bb:\n%s", b)
	}
	if !passes(t, e) {
		t.Fatal("42 isn't 42")
	}
	if n := fmt.Sprint(built(t, g, "jrt"), built(t, g, "gen_robot")); n != "0 1" {
		t.Fatal(n)
	}
}
