package fieldgeometry

import (
	"math"

	"biobuzz/internal/tools/fieldgeometry/py"
)

// the same model as Systems/Flywheel/BallFlight (FlywheelBurstTest checks). RK4, inches and seconds
const (
	DT           = 0.01
	MaxT         = 3.0
	TableTop     = 700.0
	tableNear    = 24.0
	tableStep    = 1.5
	tableSize    = 85
	underSlowest = 0.98
)

// Steps in MaxT, Times[i] = when step i starts (summed up, as the Python does)
const Steps = 301

var Times = func() (t [Steps + 1]float64) {
	for i := range Steps {
		t[i+1] = t[i] + DT
	}
	if t[Steps-1] >= MaxT || t[Steps] < MaxT {
		panic("Steps doesn't fit MaxT / DT")
	}
	return
}()

// x, y, z, vx, vy, vz
type State [6]float64

// Shot is what a launch fixes for the whole flight
type Shot struct{ SX, SY, W0 float64 }

type Flight struct {
	Angle, ExitZ, Radius                          float64
	Physics                                       bool
	dragK, liftK, liftScale, spinRatio, spinDecay float64
	speed, dist, time, entry                      []float64
	slowest                                       float64
	spin                                          [2*Steps + 1]float64 // what's left of it, every half step
	slowestIndex                                  int
}

type FlightOptions struct {
	Angle, Exit float64 // NaN = from ShooterConstants
	Physics     *bool
	NoTable     bool
}

func (m *Model) NewFlight(o FlightOptions) (*Flight, error) {
	var err error
	get := func(name string, def float64) float64 {
		v, e := m.Constant(name, def)
		if e != nil && err == nil {
			err = e
		}
		return v
	}
	physics := get("SHOT_PHYSICS", 1) != 0
	diameter := get("SHOT_BALL_DIAMETER_INCHES", 2.8)
	grams := get("SHOT_BALL_MASS_GRAMS", 20)
	air := get("SHOT_AIR_DENSITY", 1.2)
	dragCoeff := get("SHOT_DRAG_COEFF", 0.5)
	liftMax := get("SHOT_LIFT_MAX", 0.35)
	liftScale := get("SHOT_LIFT_SPIN_SCALE", 0.3)
	spin := get("SHOT_SPIN_RATIO", 0.8)
	decay := get("SHOT_SPIN_DECAY_SECONDS", 3)
	if err != nil {
		return nil, err
	}
	angle, rise, err := m.ShotConstants()
	if err != nil {
		return nil, err
	}
	f := &Flight{Physics: physics, Angle: o.Angle, ExitZ: o.Exit, Radius: diameter / 2, slowest: math.NaN()}
	if o.Physics != nil {
		f.Physics = *o.Physics
	}
	if math.IsNaN(f.Angle) {
		f.Angle = angle
	}
	if math.IsNaN(f.ExitZ) {
		f.ExitZ = AimZ - rise
	}
	var pi, metres float64 = math.Pi, 0.0254
	r := diameter * metres / 2
	area := pi * float64(r*r)
	mass := grams / 1000
	perInch := 0.0
	if mass > 0 {
		perInch = 0.5 * air * area / mass * metres
	}
	if f.Physics {
		f.dragK, f.liftK = perInch*dragCoeff, perInch*liftMax
	}
	f.liftScale = math.Max(1e-6, liftScale)
	f.spinRatio = spin
	f.spinDecay = math.Inf(1)
	if decay > 0 {
		f.spinDecay = decay
	}
	for i := range Steps {
		f.spin[2*i] = math.Exp(-Times[i] / f.spinDecay)
		f.spin[2*i+1] = math.Exp(-(Times[i] + float64(0.5*DT)) / f.spinDecay)
	}
	f.spin[2*Steps] = math.Exp(-Times[Steps] / f.spinDecay)
	if !o.NoTable {
		f.table()
	}
	return f, nil
}

// cached per (angle, exit); NaN = the Constants' one
func (m *Model) Flight(angle, exit float64) (*Flight, error) {
	a, rise, err := m.ShotConstants()
	if err != nil {
		return nil, err
	}
	if math.IsNaN(angle) {
		angle = a
	}
	if math.IsNaN(exit) {
		exit = AimZ - rise
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	key := [2]float64{angle, exit}
	if f := m.flights[key]; f != nil {
		return f, nil
	}
	f, err := m.NewFlight(FlightOptions{Angle: angle, Exit: exit})
	if err == nil {
		m.flights[key] = f
	}
	return f, err
}

// acceleration at velocity u, spin = what's left of it
func (f *Flight) accel(ux, uy, uz, spin float64, s *Shot) (ax, ay, az float64) {
	v := math.Sqrt(float64(ux*ux) + float64(uy*uy) + float64(uz*uz))
	az = -float64(G)
	if f.dragK > 0 {
		d := f.dragK * v
		ax -= float64(d * ux)
		ay -= float64(d * uy)
		az -= float64(d * uz)
	}
	if f.liftK > 0 && v > 1e-6 {
		cl := 1 - math.Exp(-f.Radius*(s.W0*spin)/v/f.liftScale)
		k := f.liftK * cl * v
		ax += float64(k * s.SY * uz)
		ay -= float64(k * s.SX * uz)
		az += float64(k * (float64(s.SX*uy) - float64(s.SY*ux)))
	}
	return
}

func (f *Flight) Launch(speed, psi, rvx, rvy, ox, oy float64) (State, Shot) {
	a := py.Radians(f.Angle)
	c, sp, cp := math.Cos(a), math.Sin(psi), math.Cos(psi)
	s := State{ox, oy, f.ExitZ, float64(speed*c*cp) + rvx, float64(speed*c*sp) + rvy, speed * math.Sin(a)}
	return s, Shot{sp, -cp, f.spinRatio * speed / math.Max(1e-6, f.Radius)}
}

// the state after step i
func (f *Flight) Step(s *State, i int, shot *Shot) State {
	var h float64 = DT
	half, sixth := 0.5*h, h/6
	ux, uy, uz := s[3], s[4], s[5]
	ax, ay, az := f.accel(ux, uy, uz, f.spin[2*i], shot)
	ux2, uy2, uz2 := ux+float64(half*ax), uy+float64(half*ay), uz+float64(half*az)
	ax2, ay2, az2 := f.accel(ux2, uy2, uz2, f.spin[2*i+1], shot)
	ux3, uy3, uz3 := ux+float64(half*ax2), uy+float64(half*ay2), uz+float64(half*az2)
	ax3, ay3, az3 := f.accel(ux3, uy3, uz3, f.spin[2*i+1], shot)
	ux4, uy4, uz4 := ux+float64(h*ax3), uy+float64(h*ay3), uz+float64(h*az3)
	ax4, ay4, az4 := f.accel(ux4, uy4, uz4, f.spin[2*i+2], shot)
	next := func(now, k1, k2, k3, k4 float64) float64 {
		return now + float64(sixth*(k1+float64(2*k2)+float64(2*k3)+k4))
	}
	return State{
		next(s[0], ux, ux2, ux3, ux4), next(s[1], uy, uy2, uy3, uy4), next(s[2], uz, uz2, uz3, uz4),
		next(ux, ax, ax2, ax3, ax4), next(uy, ay, ay2, ay3, ay4), next(uz, az, az2, az3, az4),
	}
}

// from (0, 0, exit): where it comes down through height
func (f *Flight) ToHeight(speed, psi, rvx, rvy, height float64) (x, y, t float64, ok bool) {
	s, shot := f.Launch(speed, psi, rvx, rvy, 0, 0)
	down := false
	for i := range Steps {
		p := s
		s = f.Step(&p, i, &shot)
		down = down || s[5] < 0
		if down && p[2] >= height && height > s[2] {
			u := (p[2] - height) / (p[2] - s[2])
			return p[0] + float64(u*(s[0]-p[0])), p[1] + float64(u*(s[1]-p[1])), Times[i+1] - DT + float64(u*DT), true
		}
		if down && s[2] < height {
			break
		}
	}
	return 0, 0, 0, false
}

// still shot: z, entry deg (+ rising), t where it is d away, either side of the peak
func (f *Flight) HeightAt(speed, d float64) (z, entry, t float64, ok bool) {
	q, shot := f.Launch(speed, 0, 0, 0, 0, 0)
	for i := range Steps {
		p := q
		q = f.Step(&p, i, &shot)
		if q[0] >= d {
			u := (d - p[0]) / (q[0] - p[0])
			at := func(k int) float64 { return p[k] + float64(u*(q[k]-p[k])) }
			vz := at(5)
			return at(2), py.Degrees(math.Atan2(vz, py.Hypot(at(3), at(4)))), Times[i+1] - DT + float64(u*DT), true
		}
	}
	return 0, 0, 0, false
}

// still-shot speed that is at the aim height d away (height only goes up with speed), no table
func (f *Flight) ExactSpeed(d, guess float64) float64 {
	miss := func(v float64) float64 {
		z, _, _, ok := f.HeightAt(v, d)
		if !ok {
			return math.NaN()
		}
		return z - AimZ
	}
	if !math.IsNaN(guess) {
		s0, s1 := guess, guess+1
		e0, e1 := miss(s0), miss(s1)
		for range 10 {
			if math.IsNaN(e0) || math.IsNaN(e1) || e1 == e0 {
				break
			}
			s2 := s1 - e1*(s1-s0)/(e1-e0)
			if !(1 < s2 && s2 < TableTop) {
				break
			}
			e2 := miss(s2)
			if math.Abs(e2) < 1e-5 {
				return s2
			}
			s0, e0, s1, e1 = s1, e1, s2, e2
		}
	}
	lo, hi := 1.0, float64(TableTop)
	if !(miss(hi) >= 0) {
		return math.NaN()
	}
	for range 32 {
		mid := 0.5 * (lo + hi)
		if miss(mid) >= 0 {
			hi = mid
		} else {
			lo = mid
		}
	}
	if miss(hi) < 0.01 {
		return hi
	}
	return math.NaN()
}

// from origin (x, y): where it passes through the plane from its + side
func (f *Flight) ToPlane(speed, psi float64, origin [2]float64, point, normal [3]float64) (State, bool) {
	s, shot := f.Launch(speed, psi, 0, 0, origin[0], origin[1])
	side := func(q *State) float64 {
		var a py.Adder
		for k := range 3 {
			a.Add(normal[k] * (q[k] - point[k]))
		}
		return a.Value()
	}
	before := side(&s)
	for i := 0; i < Steps && s[2] > 0; i++ {
		p := s
		s = f.Step(&p, i, &shot)
		after := side(&s)
		if before > 0 && 0 >= after {
			u := before / (before - after)
			out := s
			for k := range 3 {
				out[k] = p[k] + float64(u*(s[k]-p[k]))
			}
			return out, true
		}
		before = after
	}
	return State{}, false
}

// still shots by distance: speed (U-shaped), time, entry angle
func (f *Flight) table() {
	v := math.NaN()
	for i := range tableSize {
		d := tableNear + tableStep*float64(i)
		v = f.ExactSpeed(d, v)
		if math.IsNaN(v) {
			if f.dist != nil {
				break
			}
			continue
		}
		_, entry, t, _ := f.HeightAt(v, d)
		f.speed = append(f.speed, v)
		f.dist = append(f.dist, d)
		f.entry = append(f.entry, entry)
		f.time = append(f.time, t)
		if v < f.speed[f.slowestIndex] {
			f.slowestIndex = len(f.speed) - 1
		}
	}
	if f.dist == nil {
		return
	}
	m := f.slowestIndex
	f.slowest = f.speed[m]
	if 0 < m && m < len(f.speed)-1 {
		a, b, c := f.speed[m-1], f.speed[m], f.speed[m+1]
		if a-2*b+c > 0 {
			f.slowest = b - (a-c)*(a-c)/(8*(a-2*b+c))
		}
	}
}

func (f *Flight) lookUp(table []float64, d float64) float64 {
	if len(f.dist) < 3 || !(f.dist[0] <= d && d <= f.dist[len(f.dist)-1]) {
		return math.NaN()
	}
	i := min(len(f.dist)-3, int((d-f.dist[0])/tableStep))
	u := (d - f.dist[i]) / tableStep
	return table[i] + u*(table[i+1]-table[i]) + 0.5*u*(u-1)*(table[i+2]-2*table[i+1]+table[i])
}

// launch speed of a still shot that is at the aim height d away
func (f *Flight) StillSpeed(d float64) float64 { return f.lookUp(f.speed, d) }

func (f *Flight) StillTime(d float64) float64 { return f.lookUp(f.time, d) }

// its vertical angle there, deg, + = rising
func (f *Flight) StillEntry(d float64) float64 { return f.lookUp(f.entry, d) }

// one speed can be two distances: the one nearest near (NaN: the far one)
func (f *Flight) StillDistance(speed, near float64) float64 {
	if len(f.dist) < 3 || !(speed >= underSlowest*f.slowest) {
		return math.NaN()
	}
	m, last := f.slowestIndex, len(f.dist)-1
	if speed <= f.speed[m] {
		return f.dist[m]
	}
	branch := func(end int) float64 {
		if m == end || !(speed <= f.speed[end]) {
			return math.NaN()
		}
		lo, hi := f.dist[m], f.dist[end]
		for range 24 {
			mid := 0.5 * (lo + hi)
			if f.lookUp(f.speed, mid) < speed {
				lo = mid
			} else {
				hi = mid
			}
		}
		return 0.5 * (lo + hi)
	}
	far, close := branch(last), branch(0)
	switch {
	case math.IsNaN(close):
		return far
	case math.IsNaN(far):
		if !math.IsNaN(near) || m == last {
			return close
		}
		return math.NaN()
	case !math.IsNaN(near) && math.Abs(close-near) < math.Abs(far-near):
		return close
	}
	return far
}
