package shottable

import (
	"math"

	fg "biobuzz/internal/tools/fieldgeometry"
	"biobuzz/internal/tools/fieldgeometry/py"
)

var (
	surf    = wheelSurface(36, 25.4, 28) // in/s of wheel surface per wheel tick/s
	radius  = half(fg.PollenDiameter)
	angles  = span(58, steepest, 1) // as many as ShotLaunchGrid.java has
	dists   = span(33, 72, 3)
	etas    = etaGrid()
	lnEtas  = logs(etas)
	nanVals = [4]float64{math.NaN(), math.NaN(), math.NaN(), math.NaN()}
)

const (
	steepest   = 76 // over that the far windows blow up or vanish and the wheel can't reach them anyway
	axle       = 10.24
	sigma      = 0.02
	missChance = 0.06
	cadSD      = 1.5
	etaPrior   = 0.485
	etaPriorSD = 0.05
)

func wheelSurface(mm, perInch, ticks float64) float64 {
	var pi float64 = math.Pi
	return 2 * pi * (mm / perInch) / ticks
}

func half(x float64) float64 { return x / 2 }

func span(from, to, step float64) []float64 {
	var out []float64
	for x := from; x <= to; x += step {
		out = append(out, x)
	}
	return out
}

func etaGrid() []float64 {
	out := make([]float64, 80)
	var base, step float64 = 0.30, 0.01
	for j := range out {
		out[j] = base * math.Exp(step*float64(j))
	}
	return out
}

func logs(xs []float64) []float64 {
	out := make([]float64, len(xs))
	for i, x := range xs {
		out[i] = math.Log(x)
	}
	return out
}

func exitZ(angle float64) float64 {
	var mm, in, gap float64 = 36, 25.4, 0.12
	return axle + float64((mm/in+radius-gap)*math.Cos(py.Radians(angle)))
}

// z and vertical angle deg at horizontal distance d, ok=false if it never gets there
func heightAt(f *fg.Flight, speed, d float64) (z, deg float64, ok bool) {
	s, shot := f.Launch(speed, 0, 0, 0, 0, 0)
	for i := range fg.Steps {
		p := s
		s = f.Step(&p, i, &shot)
		if s[0] >= d {
			u := (d - p[0]) / (s[0] - p[0])
			at := func(k int) float64 { return p[k] + float64(u*(s[k]-p[k])) }
			return at(2), py.Degrees(math.Atan2(at(5), at(3))), true
		}
		if s[2] < 0 {
			break
		}
	}
	return 0, 0, false
}

// (aim, lo, hi) launch in/s straight on from d away, then the vertical angle there. NaN if there is none
func edges(m *fg.Model, angle, exit, d float64) ([4]float64, error) {
	f, err := m.NewFlight(fg.FlightOptions{Angle: angle, Exit: exit, NoTable: true})
	if err != nil {
		return nanVals, err
	}
	cell := fg.NewCell("STRAIGHT", 0, 100)
	turret := [2]float64{0, 100 + d}
	var pi float64 = math.Pi

	reaches := func(u float64) bool {
		z, _, ok := heightAt(f, u, d)
		return ok && z >= fg.AimZ
	}
	good := func(u float64) bool {
		p, ok := f.ToPlane(u, -pi/2, turret, cell.Bottom, cell.N)
		if !ok {
			return false
		}
		across, up, _ := cell.Local([3]float64{p[0], p[1], p[2]})
		// rising: the bottom lip needs more room, same as fieldgeometry.Window / CellGeometry
		if p[5] > 0 {
			vel := [3]float64{p[3], p[4], p[5]}
			into, along := -fg.Dot(vel, cell.N), fg.Dot(vel, cell.H)
			if up*into < radius*py.Hypot(into, along) {
				return false
			}
		}
		return fg.Inside(across, up, radius)
	}

	// scan up: at steep angles a very fast ball is pushed back by its spin and never gets there, so the first speed that does is the one
	hi := math.NaN()
	for u := 100; u < 601; u += 5 {
		if reaches(float64(u)) {
			hi = float64(u)
			break
		}
	}
	if math.IsNaN(hi) {
		return nanVals, nil
	}
	lo := hi - 5
	for hi-lo > 0.02 {
		mid := 0.5 * (lo + hi)
		if reaches(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	aim := hi
	seed := math.NaN()
search:
	for k := range 40 {
		for _, u := range [2]float64{aim - float64(2*k), aim + float64(2*k)} {
			if good(u) {
				seed = u
				break search
			}
		}
	}
	if math.IsNaN(seed) {
		return [4]float64{aim, math.NaN(), math.NaN(), math.NaN()}, nil
	}
	edge := func(step float64) float64 {
		inner, outer := seed, seed+step
		for good(outer) && math.Abs(outer-seed) < 200 {
			inner, outer = outer, outer+step
		}
		for math.Abs(outer-inner) > 0.02 {
			mid := 0.5 * (inner + outer)
			if good(mid) {
				inner = mid
			} else {
				outer = mid
			}
		}
		return inner
	}
	_, deg, _ := heightAt(f, aim, d)
	return [4]float64{aim, edge(-4), edge(4), deg}, nil
}
