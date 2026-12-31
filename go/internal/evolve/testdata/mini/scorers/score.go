//go:build wire

package simtest

import (
	"math/rand/v2"

	"biobuzz/internal/evolve"
	"biobuzz/internal/evolve/knobs"
	"biobuzz/internal/evolve/scorers"
	"biobuzz/internal/evolve/testdata/mini/robot"
)

func init() {
	extra := knobs.OfferJava(evolveJava)
	scorers.Register(scorers.Scorer{
		Info: scorers.Info{Name: "mini", Help: "a robot of one line", Worlds: []string{"nominal", "far"}, Sim: []string{"Mini"},
			Metrics: []scorers.Metric{{Name: "error", Better: -1}}},
		Run: func(world string, seed int64) (scorers.Result, error) {
			x := robot.Mini_error()
			if world == "far" {
				x *= 2
			}
			if extra.Get("DrivetrainConstants.DRIVE_DAMPING") <= 0 {
				x = 1e9
			}
			return scorers.Result{Cost: x + Mini_world() + 0.1*rand.New(rand.NewPCG(uint64(seed), 1)).NormFloat64(), Metrics: map[string]float64{"error": x}}, nil
		},
	})
	if evolve.IsWorker() {
		evolve.WorkerMain(robot.Vars)
	}
}
