package flywheelfit

import (
	"os"
	"testing"
)

// BB_ROOT + FLYWHEELFIT_GOLDEN=x BENCH_RUN=name: on a real log
func benchRun() string {
	if n := os.Getenv("BENCH_RUN"); n != "" {
		return n
	}
	return "20280612-004738-BlueTeleOp"
}

func BenchmarkLoad(b *testing.B) {
	for b.Loop() {
		if _, err := load(benchRun()); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkJudge(b *testing.B) {
	d, err := load(benchRun())
	if err != nil {
		b.Fatal(err)
	}
	segs, _ := d.fitSegments(false)
	for b.Loop() {
		judge(d, segs)
	}
}

func BenchmarkBalls(b *testing.B) {
	d, err := load(benchRun())
	if err != nil {
		b.Fatal(err)
	}
	m, _, err := d.ballModel("20280612-054720")
	if err != nil {
		b.Fatal(err)
	}
	bursts := d.openings()
	for b.Loop() {
		d.balls(&m, bursts)
	}
}
