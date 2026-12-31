package fieldgeometry

import (
	"math"
	"testing"
)

func BenchmarkExactSpeed(b *testing.B) {
	f := testFlight(b)
	for b.Loop() {
		f.ExactSpeed(60, math.NaN())
	}
}

func BenchmarkWindow(b *testing.B) {
	m := testModel(b)
	c := NewCell("", 60, 86)
	m.Window(c, 40, 120)
	for b.Loop() {
		m.Window(c, 40, 120)
	}
}

func BenchmarkTable(b *testing.B) {
	m := testModel(b)
	for b.Loop() {
		m.NewFlight(FlightOptions{Angle: 59, Exit: 11})
	}
}
