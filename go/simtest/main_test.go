package simtest

import (
	"fmt"
	"os"
	"runtime/debug"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/internal/evolve/knobs"
	"biobuzz/jrt"
)

func TestMain(m *testing.M) {
	// many short processes at once: let the heap grow instead of collecting 4 MB at a time
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(800)
		debug.SetMemoryLimit(1 << 30)
	}
	//BB_SET: bb evolve's constants
	if err := knobs.ApplyEnv(robot.Vars); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Exit(jrt.RunMain(m))
}
