//go:build wire

package simtest

import (
	"fmt"
	"os"

	"biobuzz/gen/robot"
	"biobuzz/internal/evolve"
	"biobuzz/internal/evolve/knobs"
)

// evolveJava is written at the build (evolve.javaValues)
var javaConstants = knobs.OfferJava(evolveJava)

func init() {
	knobs.OfferFields("FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS", func() any { return robot.FlywheelConstants_FLYWHEEL_PIDVS_COEFFICIENTS })
}

// the workers, and BB_SET for the tests: after every other init of the package, whatever its file is called
func evolveStart() {
	if evolve.IsWorker() {
		evolve.WorkerMain(robot.Vars)
	}
	if err := knobs.ApplyEnv(robot.Vars); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
}
