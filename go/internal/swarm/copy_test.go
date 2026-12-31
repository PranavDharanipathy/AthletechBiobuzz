package swarm

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCopyRepo(t *testing.T) {
	put(t, "TeamCode/src/A.java", "class A {}\n")
	put(t, "TeamCode/build/big.class", "x")
	put(t, "logs/run/a.tsv", "1\n")
	put(t, "logs/other/a.tsv", "1\n")
	put(t, "go/x.go", "package x\n")
	put(t, "go/.bb/bb.exe", "x")
	put(t, "go/internal/cycle/build/plan.go", "package build\n")
	put(t, "go/.bb/own.passed", "x")
	if l := copyList([]string{"go/x.go"}, nil); slices.Contains(l, "TeamCode") || !slices.Contains(l, "go") || !slices.Contains(l, "settings.gradle") {
		t.Fatal(l)
	}
	d := t.TempDir()
	if err := copyRepo(copyList([]string{"TeamCode/src/A.java"}, []string{"logs/run"}), []string{filepath.Join(d, "1"), filepath.Join(d, "2")}); err != nil {
		t.Fatal(err)
	}
	for f, want := range map[string]bool{"TeamCode/src/A.java": true, "TeamCode/build/big.class": false, "logs/run/a.tsv": true, "logs/other/a.tsv": false, "go/x.go": true, "go/.bb/bb.exe": false, "go/internal/cycle/build/plan.go": true, "go/.bb/own.passed": true} {
		for _, n := range []string{"1", "2"} {
			if got := fileThere(filepath.Join(d, n, f)); got != want {
				t.Errorf("%s in copy %s: %v", f, n, got)
			}
		}
	}
	// writing into a copy never reaches the repo
	if err := os.WriteFile(filepath.Join(d, "1/TeamCode/src/A.java"), []byte("spoiled"), 0o644); err != nil {
		t.Fatal(err)
	}
	same(t, get(t, "TeamCode/src/A.java"), "class A {}\n")
	if err := copyRepo([]string{"../x"}, []string{d}); err == nil {
		t.Fatal("copied from outside the repo")
	}
}
