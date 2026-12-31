package fieldgeometry

import (
	"math"

	"biobuzz/internal/tools/fieldgeometry/py"
)

// Cell is one CELL tipped up. y > 72 opens toward +y, else -y; the opening leans back 30 deg, peak toward the pivot
type Cell struct {
	Name                    string
	U, H, N, Center, Bottom [3]float64
}

func NewCell(name string, x, y float64) *Cell {
	out := -1.0
	if y > 72 {
		out = 1
	}
	sin, cos := math.Sin(tilt), math.Cos(tilt)
	return &Cell{
		Name:   name,
		U:      [3]float64{1, 0, 0},
		H:      [3]float64{0, -out * sin, cos},
		N:      [3]float64{0, out * cos, sin},
		Center: [3]float64{x, y, AimZ},
		Bottom: [3]float64{x, y + float64(out*aimHeight*sin), OpeningBottomZ},
	}
}

// p in the opening's (across, up, out)
func (c *Cell) Local(p [3]float64) (u, h, n float64) {
	d := [3]float64{p[0] - c.Bottom[0], p[1] - c.Bottom[1], p[2] - c.Bottom[2]}
	return Dot(d, c.U), Dot(d, c.H), Dot(d, c.N)
}

func Dot(a, b [3]float64) float64 {
	return float64(a[0]*b[0]) + float64(a[1]*b[1]) + float64(a[2]*b[2])
}

// ball center at (u, h) is at least margin inside every edge of the pentagon
func Inside(u, h, margin float64) bool {
	for k, p := range Pentagon {
		q := Pentagon[(k+1)%len(Pentagon)]
		ex, ey := q[0]-p[0], q[1]-p[1]
		nx, ny := -ey, ex
		if (float64((u-p[0])*nx)+float64((h-p[1])*ny))/py.Hypot(nx, ny) < margin {
			return false
		}
	}
	return true
}

// Crossing is where the ball first crosses the opening's plane coming from the front
type Crossing struct {
	U, H, Z float64
	Vel     [3]float64
}

// exit, angle NaN = from the Constants
func (m *Model) Crossing(c *Cell, tx, ty, exit, angle, speed float64) (Crossing, bool, error) {
	f, err := m.Flight(angle, exit)
	if err != nil {
		return Crossing{}, false, err
	}
	x, ok := f.crossing(c, tx, ty, speed)
	return x, ok, nil
}

func (f *Flight) crossing(c *Cell, tx, ty, speed float64) (Crossing, bool) {
	psi := math.Atan2(c.Center[1]-ty, c.Center[0]-tx)
	p, ok := f.ToPlane(speed, psi, [2]float64{tx, ty}, c.Bottom, c.N)
	if !ok {
		return Crossing{}, false
	}
	u, h, _ := c.Local([3]float64{p[0], p[1], p[2]})
	return Crossing{u, h, p[2], [3]float64{p[3], p[4], p[5]}}, true
}

// Window: Lo, Hi are ratios of the aim-point-hit speed that still go in (NaN if none)
type Window struct {
	Lo, Hi   float64
	Approach float64 // deg off straight-on
	Speed    float64 // center hit, in/s
}

func (m *Model) Window(c *Cell, tx, ty float64) (Window, error) {
	return m.WindowAt(c, tx, ty, math.NaN(), math.NaN(), PollenDiameter/2)
}

// exit, angle NaN = from the Constants
func (m *Model) WindowAt(c *Cell, tx, ty, exit, angle, radius float64) (Window, error) {
	a, rise, err := m.ShotConstants()
	if err != nil {
		return Window{}, err
	}
	if math.IsNaN(angle) {
		angle = a
	}
	if math.IsNaN(exit) {
		exit = c.Center[2] - rise
	}
	f, err := m.Flight(angle, exit)
	if err != nil {
		return Window{}, err
	}
	w := Window{Lo: math.NaN(), Hi: math.NaN(), Speed: f.StillSpeed(py.Hypot(c.Center[0]-tx, c.Center[1]-ty))}
	w.Approach = py.Degrees(math.Atan2(math.Abs(c.Center[0]-tx), math.Abs(c.Center[1]-ty)))
	if math.IsNaN(w.Speed) {
		return w, nil
	}
	ok := func(r float64) bool {
		x, hit := f.crossing(c, tx, ty, w.Speed*r)
		if !hit {
			return false
		}
		// a rising ball comes at the bottom lip on a slant: its center has to cross higher to clear it
		if x.Vel[2] > 0 {
			into, up := -Dot(x.Vel, c.N), Dot(x.Vel, c.H)
			if x.H*into < radius*py.Hypot(into, up) {
				return false
			}
		}
		return Inside(x.U, x.H, radius)
	}
	if !ok(1) {
		return w, nil
	}
	edge := func(dir float64) float64 {
		lo, hi := 1.0, 1+float64(dir*0.3)
		for range 20 {
			mid := 0.5 * (lo + hi)
			if ok(mid) {
				lo = mid
			} else {
				hi = mid
			}
		}
		return lo
	}
	w.Lo, w.Hi = edge(-1), edge(1)
	return w, nil
}
