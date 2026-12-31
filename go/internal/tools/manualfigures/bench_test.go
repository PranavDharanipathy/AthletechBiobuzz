package manualfigures

import (
	"os"
	"testing"
)

func BenchmarkExtract(b *testing.B) {
	pdf := os.Getenv("MANUAL_PDF")
	if pdf == "" {
		b.Skip("set MANUAL_PDF")
	}
	for b.Loop() {
		if _, err := extract(pdf, b.TempDir()); err != nil {
			b.Fatal(err)
		}
	}
}
