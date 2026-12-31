package main

import (
	"math"

	"biobuzz/sim"
)

const (
	inch    = 39.3701
	driveH  = 0.002
	horizon = 1.0
)

type driveLog struct {
	run          string
	t, volts     []float64
	x, y, h      []float64 // in, in, rad
	vf, vl, w    []float64 // in/s, in/s, rad/s, robot frame
	wheel        [4][]float64
	stretch      [][2]int
	fwd, lat, tn []float64
}

func driveOf(r *rec) *driveLog {
	if !r.has("time.t", "pose.x", "pose.y", "pose.heading", "pose.vx", "pose.vy", "pose.omega", "drive.wheel_lf", "drive.wheel_rf", "drive.wheel_lb", "drive.wheel_rb", "power.battery_v") {
		return nil
	}
	d := &driveLog{run: r.name, t: r.c["time.t"], volts: r.c["power.battery_v"], x: r.c["pose.x"], y: r.c["pose.y"]}
	for i, n := range []string{"lf", "rf", "lb", "rb"} {
		d.wheel[i] = r.c["drive.wheel_"+n]
	}
	for i := range r.rows {
		h := r.c["pose.heading"][i] * math.Pi / 180
		c, s := math.Cos(h), math.Sin(h)
		vx, vy := r.c["pose.vx"][i], r.c["pose.vy"][i]
		d.h = append(d.h, h)
		d.vf = append(d.vf, c*vx+s*vy)
		d.vl = append(d.vl, -s*vx+c*vy)
		d.w = append(d.w, r.c["pose.omega"][i]*math.Pi/180)
		a, b, e, f := d.wheel[0][i], d.wheel[1][i], d.wheel[2][i], d.wheel[3][i]
		d.fwd = append(d.fwd, (a+b+e+f)/4)
		d.lat = append(d.lat, (-a+b+e-f)/4)
		d.tn = append(d.tn, (-a+b-e+f)/4)
	}
	d.stretch = r.stretches()
	//battery_v is ~0.5 s old (HardwareMonitor samples it in turn), the flywheel reads the supply every loop
	if f := r.c["flywheel.volts"]; f != nil {
		d.volts = append([]float64{}, d.volts...)
		for i, v := range f {
			if v > 4 {
				d.volts[i] = v
			}
		}
	}
	return d
}

type driveEnd struct {
	x, y, h, vf, vl, w float64 // from the start pose, robot frame of the start
	amps, steps        float64 // mean, of how many
}

// the Sim's drive from the robot's state at row i, given the logged wheel powers and battery, to row e. at() sees every logged row on the way
func (d *driveLog) replay(p *sim.MecanumDrive_Params, delay float64, i, e int, at func(k int, s driveEnd)) driveEnd {
	m := sim.NewMecanumDrive(p)
	m.Reset(0, 0, 0)
	m.Vx_, m.Vy_, m.Omega_ = d.vf[i]/inch, d.vl[i]/inch, d.w[i]
	battery := sim.NewBattery(12, 0, 0)
	cmd := i
	for cmd > 0 && d.t[cmd]+delay > d.t[i] {
		cmd--
	}
	now, k, amps, n := d.t[i], i, 0.0, 0.0
	state := func() driveEnd {
		return driveEnd{m.X() * inch, m.Y() * inch, m.Heading(), m.ForwardSpeed() * inch, m.LeftSpeed() * inch, m.Omega(), amps / math.Max(n, 1), n}
	}
	for now < d.t[e] {
		for cmd+1 < len(d.t) && d.t[cmd+1]+delay <= now {
			cmd++
		}
		for k+1 <= e && d.t[k+1] <= now {
			k++
			if at != nil {
				at(k, state())
			}
		}
		v := d.volts[k]
		if !(v > 4) {
			v = 12
		}
		battery.VocFull, battery.LastVolts_ = v, v
		m.SetPowers(zero(d.wheel[0][cmd]), zero(d.wheel[1][cmd]), zero(d.wheel[2][cmd]), zero(d.wheel[3][cmd]))
		h := math.Min(driveH, d.t[e]-now)
		m.Step(h, battery, 0)
		amps += m.BatteryCurrent()
		n++
		now += h
		if h < 1e-6 {
			break
		}
	}
	return state()
}

func zero(v float64) float64 {
	if !finite(v) {
		return 0
	}
	return v
}

type driveWindow struct {
	d          *driveLog
	i, e       int
	class      string
	dx, dy, dh float64 // the robot, in the frame of the start
}

// windows of a second, one after the other, wherever the robot is moving or told to
func (d *driveLog) windows(delay float64) []driveWindow {
	var out []driveWindow
	for _, s := range d.stretch {
		for i := s[0] + 8; i < s[1]; {
			e := i
			for e < s[1] && d.t[e]-d.t[i] < horizon {
				e++
			}
			if e >= s[1] {
				break
			}
			push, turn, off, n := 0.0, 0.0, 0.0, 0.0
			for k := i; k <= e; k++ {
				a := math.Hypot(d.fwd[k], d.lat[k])
				push += a
				turn += math.Abs(d.tn[k])
				if a+math.Abs(d.tn[k]) < 0.05 {
					off++
				}
				n++
			}
			push, turn, off = push/n, turn/n, off/n
			v0, w0 := math.Hypot(d.vf[i], d.vl[i]), math.Abs(d.w[i])
			w := driveWindow{d: d, i: i, e: e}
			switch {
			case off > 0.7 && (v0 > 20 || w0 > 1.5):
				w.class = "stopping"
			case off > 0.7:
				w.class = ""
			case turn > 0.2 || w0 > 1.5:
				w.class = "turning"
			case push > 0.25 && v0 < 8:
				w.class = "speeding up"
			case push > 0.25:
				w.class = "driving"
			default:
				w.class = "slow"
			}
			if w.class == "" {
				i += 5
				continue
			}
			c, sn := math.Cos(d.h[i]), math.Sin(d.h[i])
			gx, gy := d.x[e]-d.x[i], d.y[e]-d.y[i]
			w.dx, w.dy, w.dh = c*gx+sn*gy, -sn*gx+c*gy, d.h[e]-d.h[i]
			out = append(out, w)
			i = e
		}
	}
	return out
}

// told to go and the Sim goes, the robot doesn't: against a wall, a robot or POLLEN, which the Sim has no way to know
func (w *driveWindow) blocked(s driveEnd) bool {
	sim, real := math.Hypot(s.x, s.y), math.Hypot(w.dx, w.dy)
	return sim > 8 && real < 0.35*sim && w.class != "stopping" || math.Abs(s.h) > 0.6 && math.Abs(w.dh) < 0.35*math.Abs(s.h) && w.class == "turning"
}

func (t *table) drive(d *driveLog, p *sim.MecanumDrive_Params, delay float64) (blocked, total int) {
	for _, w := range d.windows(delay) {
		s := d.replay(p, delay, w.i, w.e, nil)
		total++
		if w.blocked(s) {
			blocked++
			continue
		}
		sys := "DRIVE, 1 s ahead from the robot's own state (logged wheel powers and battery)"
		t.pair(d.run, sys, w.class+": place", "in", 0, math.Hypot(s.x-w.dx, s.y-w.dy))
		t.worst = append(t.worst, bad{d.run, d.t[w.i], "drive " + w.class, math.Hypot(s.x-w.dx, s.y-w.dy)})
		t.pair(d.run, sys, w.class+": distance", "in", math.Hypot(w.dx, w.dy), math.Hypot(s.x, s.y))
		if w.class == "turning" || w.class == "stopping" {
			t.pair(d.run, sys, w.class+": turned", "deg", math.Abs(w.dh)*180/math.Pi, math.Copysign(s.h, s.h*w.dh)*180/math.Pi)
		}
	}
	return
}

// launches, top speed and stops, each as the driver would say it
func (t *table) moves(d *driveLog, p *sim.MecanumDrive_Params, delay float64) {
	const sys = "DRIVE, whole moves (Sim runs from the start of the move)"
	speed := func(k int) float64 { return math.Hypot(d.vf[k], d.vl[k]) }
	for _, s := range d.stretch {
		for i := s[0] + 8; i < s[1]-5; i++ {
			// a stop: every wheel let go while it goes over 30 in/s, and left alone until it stands
			push := math.Abs(d.fwd[i]) + math.Abs(d.lat[i]) + math.Abs(d.tn[i])
			before := math.Abs(d.fwd[i-1]) + math.Abs(d.lat[i-1]) + math.Abs(d.tn[i-1])
			if push < 0.03 && before >= 0.03 && (speed(i) > 30 || math.Abs(d.w[i]) > 2.5) {
				e := i
				for e < s[1]-1 && d.t[e]-d.t[i] < 1.0 && math.Abs(d.fwd[e])+math.Abs(d.lat[e])+math.Abs(d.tn[e]) < 0.03 {
					e++
				}
				if d.t[e]-d.t[i] < 0.6 || speed(e) > 4 {
					continue
				}
				dist := func(k int) float64 { return math.Hypot(d.x[k]-d.x[i], d.y[k]-d.y[i]) }
				realStop, simStop := math.NaN(), math.NaN()
				for k := i; k <= e; k++ {
					if math.IsNaN(realStop) && speed(k) < 6 && math.Abs(d.w[k]) < 0.35 {
						realStop = d.t[k] - d.t[i]
					}
				}
				end := d.replay(p, delay, i, e, func(k int, q driveEnd) {
					if math.IsNaN(simStop) && math.Hypot(q.vf, q.vl) < 6 && math.Abs(q.w) < 0.35 {
						simStop = d.t[k] - d.t[i]
					}
				})
				if speed(i) > 30 {
					t.pair(d.run, sys, "sticks let go at > 30 in/s: rolls on", "in", dist(e), math.Hypot(end.x, end.y))
					t.pair(d.run, sys, "sticks let go at > 30 in/s: stands after", "s", realStop, simStop)
				}
				if math.Abs(d.w[i]) > 2.5 {
					t.pair(d.run, sys, "sticks let go at > 143 deg/s: turns on", "deg", math.Abs(d.h[e]-d.h[i])*180/math.Pi, math.Abs(end.h)*180/math.Pi)
				}
			}
			// a launch: stood still, then pushed hard for 0.8 s
			if speed(i) < 4 && math.Abs(d.w[i]) < 0.2 && before < 0.05 && push >= 0.05 {
				e, a := i, i
				straight, hard, n := 0.0, 0.0, 0.0
				for e < s[1]-1 && d.t[e]-d.t[i] < 1.0 {
					straight += math.Abs(d.fwd[e])
					hard += math.Abs(d.fwd[e]) + math.Abs(d.lat[e]) + math.Abs(d.tn[e])
					n++
					if d.t[e]-d.t[i] < 0.6 {
						a = e
					}
					e++
				}
				if d.t[e]-d.t[i] < 1.0 || hard/n < 0.4 || straight < 0.8*hard {
					continue
				}
				var mid driveEnd
				realMoves, simMoves := math.NaN(), math.NaN()
				for k := e; k > i; k-- {
					if math.Abs(d.vf[k]) > 5 {
						realMoves = d.t[k] - d.t[i]
					}
				}
				end := d.replay(p, delay, i, e, func(k int, q driveEnd) {
					if math.IsNaN(simMoves) && math.Abs(q.vf) > 5 {
						simMoves = d.t[k] - d.t[i]
					}
					if k == a {
						mid = q
					}
				})
				if math.Abs(d.vf[e]) < 0.3*math.Abs(end.vf) {
					continue
				}
				t.pair(d.run, sys, "launch forward: command to 5 in/s", "s", realMoves, simMoves)
				t.pair(d.run, sys, "launch forward: speed after 0.6 s", "in/s", math.Abs(d.vf[a]), math.Abs(mid.vf))
				t.pair(d.run, sys, "launch forward: speed after 1 s", "in/s", math.Abs(d.vf[e]), math.Abs(end.vf))
			}
		}
		// flat out: the last of 0.7 s of steady hard power along one axis, the speed no longer changing
		for i := s[0] + 8; i < s[1]; {
			e := i
			steady := func(k int) (string, bool) {
				f, l, r := math.Abs(d.fwd[k]), math.Abs(d.lat[k]), math.Abs(d.tn[k])
				switch {
				case f > 0.85 && l < 0.12 && r < 0.12:
					return "forward", true
				case l > 0.85 && f < 0.12 && r < 0.12:
					return "sideways", true
				case r > 0.85 && f < 0.12 && l < 0.12:
					return "turning", true
				}
				return "", false
			}
			axis, ok := steady(i)
			if !ok {
				i++
				continue
			}
			for e+1 < s[1] {
				if a, ok := steady(e + 1); !ok || a != axis {
					break
				}
				e++
			}
			if d.t[e]-d.t[i] > 0.7 {
				q := d.replay(p, delay, i, e, nil)
				real, simmed, unit, floor := math.Abs(d.vf[e]), math.Abs(q.vf), "in/s", 25.0
				if axis == "sideways" {
					real, simmed = math.Abs(d.vl[e]), math.Abs(q.vl)
				} else if axis == "turning" {
					real, simmed, unit, floor = math.Abs(d.w[e])*180/math.Pi, math.Abs(q.w)*180/math.Pi, "deg/s", 100
				}
				back := e
				for back > i && d.t[e]-d.t[back] < 0.15 {
					back--
				}
				settled := math.Abs(math.Hypot(d.vf[e], d.vl[e])-math.Hypot(d.vf[back], d.vl[back])) < 5
				if real > floor && settled {
					t.pair(d.run, sys, "full power "+axis+" > 0.7 s: speed", unit, real, simmed)
				}
			}
			i = e + 1
		}
	}
}
