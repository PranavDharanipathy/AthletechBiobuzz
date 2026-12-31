package simtest

import (
	"fmt"
	"os"
	"testing"

	"biobuzz/internal/evolve/knobs"
	"biobuzz/internal/evolve/testdata/mini/robot"
)

func TestMain(m *testing.M) {
	if err := knobs.ApplyEnv(robot.Vars); err != nil {
		fmt.Println(err)
		os.Exit(3)
	}
	os.Exit(m.Run())
}

func TestSmall(t *testing.T) {
	if robot.MiniConstants_MINI_B > 3 {
		t.Fatal("B is", robot.MiniConstants_MINI_B)
	}
}

func TestParts(t *testing.T) {
	t.Run("one", func(t *testing.T) {})
	t.Run("two", func(t *testing.T) {
		if robot.Mini_error() > 100 {
			t.Error("way off")
		}
	})
}

func TestFailsAnyway(t *testing.T) { t.Error("known") }

func TestSkipped(t *testing.T) { t.Skip("no logs") }
