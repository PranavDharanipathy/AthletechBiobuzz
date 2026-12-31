package pollenenvelope

import (
	"math"

	"biobuzz/internal/tools/fieldgeometry/py"
)

var (
	inch    float64 = 0.0254
	pi      float64 = math.Pi
	radius          = scaled(1.4)
	targetZ         = scaled(59.55)
	k               = dragPerMass()
)

func scaled(in float64) float64 { return in * inch }

func dragPerMass() float64 {
	var half, air, mass, pound float64 = 0.5, 1.2, 0.055, 0.45359237
	return half * air * pi * float64(radius*radius) / (mass * pound)
}

func release(angle float64) float64 {
	return (9.30 + float64(2.82*math.Cos(py.Radians(angle)))) * inch
}

// x, z, vx, vz
type state [4]float64

func rhs(s state, cd, cl float64) state {
	vx, vz := s[2], s[3]
	v := py.Hypot(vx, vz)
	var g float64 = 9.80665
	return state{vx, vz, -k * v * (float64(cd*vx) + float64(cl*vz)), -g + float64(k*v*(float64(-cd*vz)+float64(cl*vx)))}
}

func step(s state, dt, cd, cl float64) state {
	at := func(d state, div float64) state {
		var out state
		for i := range out {
			out[i] = s[i] + float64(dt*d[i])/div
		}
		return out
	}
	a := rhs(s, cd, cl)
	b := rhs(at(a, 2), cd, cl)
	c := rhs(at(b, 2), cd, cl)
	d := rhs(at(c, 1), cd, cl)
	var out state
	for i := range out {
		out[i] = s[i] + float64(dt*(a[i]+float64(2*b[i])+float64(2*c[i])+d[i]))/6
	}
	return out
}

// where it crosses the mouth plane (or x = distance), ok=false if it falls short
func cross(distance, angle, speed, cd, cl, heightError float64, plane bool) (state, bool) {
	a := py.Radians(angle)
	s := state{0, release(angle) + heightError, speed * math.Cos(a), speed * math.Sin(a)}
	var three float64 = 3
	signed := func(p state) float64 {
		if plane {
			return float64((p[0]-distance)*math.Sqrt(three))/2 - float64((p[1]-targetZ)*0.5)
		}
		return p[0] - distance
	}
	for range 1600 {
		n := step(s, 0.005, cd, cl)
		if signed(s) <= 0 && 0 <= signed(n) {
			u := -signed(s) / (signed(n) - signed(s))
			var out state
			for i := range out {
				out[i] = s[i] + float64(u*(n[i]-s[i]))
			}
			return out, true
		}
		if n[1] < 0 || n[2] <= 0 {
			break
		}
		s = n
	}
	return state{}, false
}

func solve(distance, angle float64) float64 {
	low, high := 1.0, 25.0
	for range 32 {
		speed := (low + high) / 2
		q, ok := cross(distance, angle, speed, 0.45, 0.1, 0, false)
		if !ok || q[1] < targetZ {
			low = speed
		} else {
			high = speed
		}
	}
	return (low + high) / 2
}

var polygon = [][2]float64{{-10, 0}, {10, 0}, {10, 7.61}, {0, 14}, {-10, 7.61}}

type vec [3]float64

func dot(a, b vec) float64 {
	var s py.Adder
	for i := range a {
		s.Add(a[i] * b[i])
	}
	return s.Value()
}

func localMargin(distance float64, q state, lateral float64) float64 {
	x, z, vx, vz := q[0], q[1], q[2], q[3]
	speed := py.Hypot(vx, vz)
	u := vec{vx / speed, 0, vz / speed}
	p := vec{x, lateral, z}
	var three float64 = 3
	vertices := make([]vec, len(polygon))
	for i, v := range polygon {
		y, s := v[0], v[1]
		vertices[i] = vec{distance + float64((s-7)*inch*0.5), y * inch, targetZ + float64((s-7)*inch*math.Sqrt(three))/2}
	}
	minimum := 100.0
	for n, a := range vertices {
		b := vertices[(n+1)%len(vertices)]
		var av, ab vec
		for i := range 3 {
			av[i], ab[i] = a[i]-p[i], b[i]-a[i]
		}
		dotAV, dotAB := dot(av, u), dot(ab, u)
		for i := range 3 {
			av[i] -= float64(dotAV * u[i])
			ab[i] -= float64(dotAB * u[i])
		}
		f := math.Max(0, math.Min(1, -dot(av, ab)/dot(ab, ab)))
		var sq py.Adder
		for i := range 3 {
			d := av[i] + float64(f*ab[i])
			sq.Add(d * d)
		}
		minimum = math.Min(minimum, math.Sqrt(sq.Value()))
	}
	y := lateral / inch
	s := (z-targetZ)/(inch*math.Sqrt(three)/2) + 7
	inside := true
	for i, a := range polygon {
		b := polygon[(i+1)%len(polygon)]
		if float64((b[0]-a[0])*(s-a[1]))-float64((b[1]-a[1])*(y-a[0])) < 0 {
			inside = false
			break
		}
	}
	if !inside {
		minimum = -minimum
	}
	var ball, rim float64 = 0.002, 0.005
	return minimum - (radius + ball + rim)
}
