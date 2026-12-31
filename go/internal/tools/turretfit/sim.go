package turretfit

import (
	"math"
	"slices"
	"sync"

	"biobuzz/internal/tools/flywheelfit/np"
)

type prepared struct {
	window
	since []float64 // the times in order: how many are over is which volts are on
	a     []float64 // robot alpha on the grid
	at    []int32   // grid step of each measured position
	want  []float64
	first int // into the flat prediction list
	steps int // up to the last measured one
}

type set struct {
	w    []prepared
	want []float64
	grid []float64
}

func pack(ws []window) set {
	steps := int(horizon/step) + 2
	s := set{grid: make([]float64, steps)}
	for i := range s.grid {
		s.grid[i] = float64(i) * step
	}
	h := horizon
	for _, w := range ws {
		p := prepared{window: w, a: make([]float64, steps), since: slices.Sorted(slices.Values(w.t)), first: len(s.want)}
		for i, g := range s.grid {
			p.a[i] = np.Interp(g, w.t, w.alpha)
		}
		for k := 2; k < len(w.t); k++ {
			if 0 < w.t[k] && w.t[k] <= h {
				at := min(int(w.t[k]/step), steps-1)
				p.steps = max(p.steps, at+1)
				p.at = append(p.at, int32(at))
				p.want = append(p.want, w.x[k]-w.x[1])
				s.want = append(s.want, w.x[k]-w.x[1])
			}
		}
		s.w = append(s.w, p)
	}
	return s
}

const params = 10

var names = [params]string{"gain", "tau", "dead", "kinetic", "breakaway", "start_delay", "max_accel", "max_speed", "coast_decel", "robot_coupling"}

func sign(x float64) float64 {
	if x > 0 {
		return 1
	}
	if x < 0 {
		return -1
	}
	if x == 0 {
		return 0
	}
	return x
}

func clip(x, lo, hi float64) float64 { return min(max(x, lo), hi) }

var degrees = -180 / math.Pi

// position at every grid step of out
func (p *prepared) simulate(q *vec, grid, out []float64) {
	gain, tau, dead, kc, ks, sd, acc, top, coast, couple := q[0], q[1], q[2], q[3], q[4], q[5], q[6], q[7], q[8], q[9]
	k, hard := degrees, 3*acc
	alpha := p.a[:len(out)]
	grid = grid[:len(out)]
	w, x, push := p.v, 0.0, math.NaN()
	seen := 0
	for s := 0; s < len(out); {
		for seen < len(p.since) && p.since[seen] <= grid[s]-dead {
			seen++
		}
		until := math.Inf(1)
		if seen < len(p.since) {
			until = p.since[seen]
		}
		u := p.u[max(seen-1, 0)]
		au, su := math.Abs(u), sign(u)
		weak := au <= ks
		wanted := 0.0
		if au > kc {
			wanted = su * min(top, gain*(au-kc))
		}
		aw := math.Abs(wanted)
		// the same volts until the next sample arrives
		for ; s < len(out) && !(until <= grid[s]-dead); s++ {
			rest := math.Abs(w) < 1
			if rest {
				if weak {
					w, push = 0, math.NaN()
					out[s] = x
					continue
				}
				now := grid[s]
				if math.IsNaN(push) {
					push = now
				}
				if now-push < sd-dead {
					w = 0
					out[s] = x
					continue
				}
				w = su * 1.5
			} else {
				push = math.NaN()
			}
			ra := couple * alpha[s]
			ra *= k
			ra *= tpd
			sw := sign(w)
			var next float64
			if coast <= 0 {
				rate := (clip(gain*(u-float64(kc*sw)), -top, top)-w)/tau - ra
				limit := hard
				if rate*w >= 0 {
					limit = acc
				}
				next = w + float64(step*clip(rate, -limit, limit))
			} else {
				var rate float64
				switch {
				case au <= 0.1:
					rate = -sw * min(coast, math.Abs(w)/step)
				case su != sw:
					rate = clip((wanted-w)/tau, -hard, hard)
				case aw >= math.Abs(w):
					rate = clip((wanted-w)/tau, -acc, acc)
				default:
					rate = -sw * min(coast, math.Abs(w-wanted)/step)
				}
				next = w + float64(step*(rate-ra))
			}
			if (weak || su == sw) && sign(next) != sw {
				next = 0
			}
			w = next
			x += float64(w * step)
			out[s] = x
		}
	}
}

var errorRoom sync.Pool

func cost(q [params]float64, d set) float64 {
	if q[0] <= 1000 || q[1] <= 0.005 || q[2] < 0 || q[3] < 0 || q[4] < q[3] || q[5] < q[2] || q[6] <= 1000 || q[7] <= 1000 || !(0 <= q[9] && q[9] <= 1.5) {
		return 1e18
	}
	room, _ := errorRoom.Get().(*[]float64)
	if room == nil || cap(*room) < len(d.want) {
		b := make([]float64, len(d.want))
		room = &b
	}
	defer errorRoom.Put(room)
	e := (*room)[:len(d.want)]
	const chunk = 32
	np.Parallel((len(d.w)+chunk-1)/chunk, func(c int) {
		var room [256]float64
		out := room[:]
		if len(d.grid) > len(room) {
			out = make([]float64, len(d.grid))
		}
		for i := c * chunk; i < min((c+1)*chunk, len(d.w)); i++ {
			p := &d.w[i]
			if len(p.at) == 0 {
				continue
			}
			p.simulate(&q, d.grid, out[:p.steps])
			for k, a := range p.at {
				off := (out[a] - p.want[k]) / tpd
				e[p.first+k] = min(float64(off*off), 400)
			}
		}
	})
	return np.Mean(e)
}
