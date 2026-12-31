package podskew

import (
	"os"
	"runtime"
	"testing"
)

// PODSKEW_LOGS=<logs/RobotLog>: on real logs
func BenchmarkReport(b *testing.B) {
	dir := os.Getenv("PODSKEW_LOGS")
	if dir == "" {
		dir = "testdata/tree/logs/RobotLog"
	}
	for b.Loop() {
		if _, err := report(dir, "20280611", "20991231"); err != nil {
			b.Fatal(err)
		}
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	b.ReportMetric(float64(m.Sys)/1e6, "MB-from-system")
}
