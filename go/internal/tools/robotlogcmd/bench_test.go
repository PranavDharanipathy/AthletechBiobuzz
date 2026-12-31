package robotlogcmd

import (
	"bufio"
	"io"
	"os"
	"testing"
)

// BENCH_RUN: a run folder of a real robot
func BenchmarkCommands(b *testing.B) {
	run := os.Getenv("BENCH_RUN")
	if run == "" {
		b.Skip("BENCH_RUN not set")
	}
	for _, args := range [][]string{{"summary", run}, {"csv", run}, {"events", run}, {"meta", run}, {"channels", run}} {
		b.Run(args[0], func(b *testing.B) {
			a, _ := parser.Parse(args)
			for b.Loop() {
				if err := dispatch(bufio.NewWriter(io.Discard), a); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
