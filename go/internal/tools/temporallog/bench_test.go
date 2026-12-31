package temporallog

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"testing"

	"biobuzz/internal/logdirs"
)

// BENCH_SESSION: a session folder of a real robot
func session(b *testing.B) string {
	s := os.Getenv("BENCH_SESSION")
	if s == "" {
		b.Skip("BENCH_SESSION not set")
	}
	return s
}

func BenchmarkRead(b *testing.B) {
	s := session(b)
	for b.Loop() {
		raw, err := logdirs.ReadBytes(filepath.Join(s, "events.bin"))
		if err != nil {
			b.Fatal(err)
		}
		b.SetBytes(int64(len(raw)))
	}
}

func BenchmarkCommands(b *testing.B) {
	s := session(b)
	for _, args := range [][]string{{"summary", s}, {"decisions", s}, {"csv", s}, {"csv", s, "--grep", "turret"}, {"keys", s}} {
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
