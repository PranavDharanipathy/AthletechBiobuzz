package flywheelfit

import (
	"math"

	"biobuzz/internal/tools/flywheelfit/np"
)

const (
	ref     = 1500.0
	cmdLag  = 0.005
	maxStep = 0.0125
)

var names = [7]string{"accel_per_volt", "kv", "ks", "friction_f0", "friction_f1", "friction_f2", "softness"}

type model struct {
	accel, kv, ks, f0, f1, f2, soft, load float64
	coast                                 float64
	old                                   bool // the old one-motor shooter's model
}

func (m *model) values() [7]float64 { return [7]float64{m.accel, m.kv, m.ks, m.f0, m.f1, m.f2, m.soft} }

func fromValues(v [7]float64) model {
	return model{accel: v[0], kv: v[1], ks: v[2], f0: v[3], f1: v[4], f2: v[5], soft: v[6]}
}

// FlywheelModel.java; an old-shooter model (with coast) is accel * max(volts left over, -coast)
func (m *model) acceleration(w, p, v float64) float64 {
	if m.old {
		return m.accel * np.PyMax(float64(p*v)-float64(m.kv*w)-float64(m.ks*math.Tanh(w/35)), -m.coast)
	}
	r := w / ref
	slow := 1.0
	if w < 20 {
		slow = w / 20
	}
	friction := (m.f0 + float64(m.f1*r) + float64(m.f2*r*r)) * slow
	drive := 0.0
	switch {
	case p == 0:
	case p < 0:
		drive = float64(p*v) - float64(m.kv*w)
	default:
		s := m.soft
		z := (float64(p*v) - m.ks - m.load - float64(m.kv*w)) / s
		if z > 0 {
			drive = s * (z + math.Log1p(math.Exp(-z)))
		} else {
			drive = s * math.Log1p(math.Exp(z))
		}
	}
	return m.accel * (drive - friction)
}

// open loop from the segment's first speed with the logged power and volts: (position, speed) at each row
func (m *model) fly(s *segment) ([]float64, []float64) {
	t, p, v := s.t, s.p, s.v
	delay := cmdLag
	if m.old {
		delay = 0
	}
	n := len(t)
	out := make([]float64, 2*n)
	xs, ws := out[:n], out[n:]
	w, x := s.w0, 0.0
	ws[0] = w
	for i := 0; i < n-1; i++ {
		dt := t[i+1] - t[i]
		first := np.PyMin(delay, dt)
		for part := range 2 {
			length, power := first, 0.0
			if part == 0 {
				if i > 0 {
					power = p[i-1]
				}
			} else {
				length, power = dt-first, p[i]
			}
			if length <= 0 {
				continue
			}
			steps := int(length/maxStep) + 1
			h := length / float64(steps)
			for range steps {
				k1 := m.acceleration(w, power, v[i])
				k2 := m.acceleration(np.PyMax(0, w+float64(0.5*h*k1)), power, v[i])
				next := np.PyMax(0, w+float64(h*k2))
				x += float64(0.5 * (w + next) * h)
				w = next
			}
		}
		xs[i+1], ws[i+1] = x, w
	}
	return xs, ws
}

func holdVolts(m *model, w float64) float64 {
	if m.old {
		return float64(m.kv*w) + m.ks
	}
	r := w / ref
	f := np.PyMax(0.02, m.f0+float64(m.f1*(w/ref))+float64(m.f2*(r*r))) / m.soft
	return float64(m.kv*w) + m.ks + m.load + float64(m.soft*math.Log(math.Expm1(f)))
}

func describe(m *model) string {
	if m.old {
		return np.Sprintf("accel %.0f/V, kv %.5f, ks %.2f V, coast %.2f V (old-shooter model), holds 1500 at %.2f V",
			m.accel, m.kv, m.ks, m.coast, holdVolts(m, 1500))
	}
	return np.Sprintf("accel %.0f/V, kv %.5f, ks %.2f V, friction %.2f + %.2f + %.2f V, softness %.2f, holds 1500 at %.2f V",
		m.accel, m.kv, m.ks, m.f0, m.f1, m.f2, m.soft, holdVolts(m, 1500))
}
