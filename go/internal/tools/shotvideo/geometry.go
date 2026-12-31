package shotvideo

import (
	"math"
	"sync"

	"biobuzz/internal/tools/fieldgeometry"
)

var geometry = sync.OnceValues(fieldgeometry.Load)

// speeds (ratio of the center hit) that still go in from the turret at tx, ty, and the angle off straight-on
func cellWindow(gx, gy, tx, ty float64) (lo, hi, approach float64, err error) {
	m, err := geometry()
	if err != nil {
		return math.NaN(), math.NaN(), math.NaN(), die("field geometry: %v", err)
	}
	w, err := m.Window(fieldgeometry.NewCell("", gx, gy), tx, ty)
	if err != nil {
		return math.NaN(), math.NaN(), math.NaN(), die("field geometry: %v", err)
	}
	return w.Lo, w.Hi, w.Approach, nil
}
