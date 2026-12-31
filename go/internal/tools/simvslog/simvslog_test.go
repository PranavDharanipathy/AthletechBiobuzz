package simvslog

import (
	"os/exec"
	"path/filepath"
	"testing"

	"biobuzz/internal/proc"
	"biobuzz/internal/repo"
)

func TestProgram(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "prog.test.exe")
	build := exec.Command("go", "test", "-tags", "simvslog", "-c", "-o", exe, "./internal/tools/simvslog/prog")
	build.Dir = repo.Path("go")
	proc.Hide(build)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	run := exec.Command(exe, "-test.v")
	run.Dir = repo.Path("Sim")
	proc.Hide(run)
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Logf("%s", out)
}
