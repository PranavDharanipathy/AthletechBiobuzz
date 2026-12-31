package main

import (
	"math"

	"biobuzz/sim"
)

const turretH = 0.001

func plantTurret() *sim.CrServoTurret_Params {
	get := sim.MeasuredPlant_get
	k := get("turret.ticksPerDegree")
	p := sim.NewCrServoTurret_Params_double_double_double_double_double_double_double_double(get("turret.gain"), get("turret.timeConstant"), get("turret.deadTime"),
		get("turret.kinetic"), get("turret.breakaway"), 0, get("turret.maxSpeed")*k, get("turret.maxAccel")*k)
	p.StartDelay = get("turret.startDelay")
	p.Bends()
	p.CoastDecel, p.NeutralDecel = get("turret.coastDecel")*k, get("turret.coastDecel")*k
	return p
}

type turretLog struct {
	r                                    *rec
	t, pos, volts, w, target, rate, dead []float64
	spin                                 []float64 // robot, deg/s^2
	sent                                 []float64 // when row k's volts reached the servos
}

// A row is recorded at the top of a loop: its position was just read, but target, rate, volts and hub speed are the loop before's. So what the
// controller made of position k is in row k+1. 2 independent signs, 2026-12-30: turret.p worked back gives an angle 35 ms (one loop) older than the
// row's in 47 TeleOps, and HardwareMonitor's events have the servos written 17.8 / 19.6 ms after the encoder read, 0.62 of a 30.9 ms loop (54 TeleOps)
const (
	sendShare = 0.62
	sendMost  = 0.03
)

func turretOf(r *rec) *turretLog {
	if !r.has("time.t", "turret.position", "turret.volts", "turret.raw_velocity", "turret.target", "turret.target_velocity", "turret.encoder_frozen") {
		return nil
	}
	n := len(r.c["time.t"]) - 1
	if n < 1 {
		return nil
	}
	l := &turretLog{r: r, spin: spinAccel(r)[1:], t: r.c["time.t"][:n], pos: r.c["turret.position"][:n], volts: r.c["turret.volts"][1:], w: r.c["turret.raw_velocity"][1:], target: r.c["turret.target"][1:],
		rate: r.c["turret.target_velocity"][1:], dead: r.c["turret.encoder_frozen"][1:]}
	logged := r.c["turret.sent_time"]
	for k, t := range l.t {
		sent := t + min(sendShare*(r.c["time.t"][k+1]-t), sendMost)
		if logged != nil && logged[k+1] > t && logged[k+1] <= r.c["time.t"][k+1] {
			sent = logged[k+1]
		}
		l.sent = append(l.sent, sent)
	}
	return l
}

// volts in, angle out: no controller in it. Degrees at row e, and at half way
func (l *turretLog) open(p *sim.CrServoTurret_Params, i, e, mid int) (half, end float64) {
	turret := sim.NewCrServoTurret(p, 1)
	from := i
	for from > 0 && l.t[i]-l.t[from] < 0.15 {
		from--
	}
	v := 0.0
	for k := from; k < i; k++ {
		if l.sent[k]+p.DeadTime <= l.t[i] {
			v = zero(l.volts[k])
		}
	}
	turret.Place_double_double_double(l.pos[i]*l.r.tpd, l.w[i]*l.r.tpd, v)
	for k := from; k < i; k++ {
		if l.sent[k]+p.DeadTime > l.t[i] {
			turret.Command(l.sent[k], zero(l.volts[k]), zero(l.volts[k]))
		}
	}
	now := l.t[i]
	for k := i; k < e; k++ {
		if k == mid {
			half = turret.Position() / l.r.tpd
		}
		turret.Command(l.sent[k], zero(l.volts[k]), zero(l.volts[k]))
		turret.SetRobotAcceleration(-l.spin[k] * l.r.tpd)
		for now < l.t[k+1] {
			turret.Step(now, turretH)
			now += turretH
		}
	}
	return half, turret.Position() / l.r.tpd
}

func (t *table) turret(l *turretLog, p *sim.CrServoTurret_Params) {
	const sys = "TURRET, logged volts through the Sim's turret (no controller)"
	n := len(l.t)
	for i := 10; i < n; {
		e, mid := i, i
		ok, busy, arm := true, false, 0.0
		for e < n && l.t[e]-l.t[i] < 0.6 {
			ok = ok && finite(l.pos[e], l.volts[e], l.w[e]) && l.dead[e] == 0
			busy = busy || math.Abs(l.w[e]) > 40
			if l.t[e]-l.t[i] < 0.3 {
				mid = e
			}
			if l.r.has("fiarm.servo") {
				arm += l.r.c["fiarm.servo"][e]
			}
			e++
		}
		if e >= n {
			break
		}
		if !ok || !busy || !finite(l.pos[e]) || l.t[i] < 1.6 || l.t[e]-l.t[i] > 0.8 {
			i += 4
			continue
		}
		half, end := l.open(p, i, e, mid)
		class := "moving"
		if math.Abs(l.w[i]) < 5 {
			class = "from still"
		}
		if min(l.pos[i], l.pos[e]) < -145 {
			class = "at the chain (log < -145)"
		} else if arm/float64(e-i) < 0.7 && l.r.has("fiarm.servo") {
			class += ", FIArm not up"
		}
		t.pair(l.r.name, sys, class+": turned in 0.6 s", "deg", math.Abs(l.pos[e]-l.pos[i]), math.Copysign(end-l.pos[i], (end-l.pos[i])*(l.pos[e]-l.pos[i])))
		t.pair(l.r.name, sys, class+": off after 0.3 s", "deg", 0, math.Abs(half-l.pos[mid]))
		t.pair(l.r.name, sys, class+": off after 0.6 s", "deg", 0, math.Abs(end-l.pos[e]))
		t.worst = append(t.worst, bad{l.r.name, l.t[i], "turret " + class, math.Abs(end - l.pos[e])})
		i = e
	}
}

// the TurretController with the run's own constants on the logged aim, from the logged state 1 s before each stop: what the driver sees when the robot stops turning
func (t *table) turnStops(l *turretLog, p *sim.CrServoTurret_Params) {
	const sys = "TURRET, the controller with that run's constants in the Sim on the logged aim, when the aim stops (> 60 deg/s, >= 15 deg)"
	n := len(l.t)
	clean := func(a, b int) bool {
		for k := a; k <= b; k++ {
			if !finite(l.target[k], l.rate[k], l.pos[k]) || l.dead[k] != 0 || l.pos[k] < -145 || k > a && math.Abs(l.target[k]-l.target[k-1]) > 40 {
				return false
			}
		}
		return true
	}
	for i := 5; i < n-5; i++ {
		if !(math.Abs(l.rate[i-1]) >= 5 && math.Abs(l.rate[i]) < 5) {
			continue
		}
		from, e := i, i
		peak := 0.0
		for from > 0 && l.t[i]-l.t[from] < 1.0 {
			from--
			peak = math.Max(peak, math.Abs(l.rate[from]))
		}
		for e < n-1 && l.t[e]-l.t[i] < 1.0 && math.Abs(l.target[e]-l.target[i]) < 4 {
			e++
		}
		move := l.target[i] - l.target[from]
		if peak < 60 || math.Abs(move) < 15 || l.t[e]-l.t[i] < 1.0 || !clean(from, e) {
			continue
		}
		c := controllerOf(l.r)
		turret := sim.NewCrServoTurret(p, 1)
		turret.Place_double_double_double(l.pos[from]*l.r.tpd, l.w[from]*l.r.tpd, zero(l.volts[max(0, from-1)]))
		now := l.t[from]
		last := now
		sgn := math.Copysign(1, move)
		realOver, simOver := 0.0, 0.0
		for k := from; k <= e; k++ {
			for now < l.t[k] {
				turret.Step(now, turretH)
				now += turretH
			}
			at := turret.Position() / l.r.tpd
			if k >= i {
				realOver = math.Max(realOver, sgn*(l.pos[k]-l.target[k]))
				simOver = math.Max(simOver, sgn*(at-l.target[k]))
			}
			if k == e {
				t.pair(l.r.name, sys, "past the goal", "deg", realOver, simOver)
				t.pair(l.r.name, sys, "off 1 s after", "deg", math.Abs(l.pos[k]-l.target[k]), math.Abs(at-l.target[k]))
				far := func(x float64) float64 {
					if math.Abs(x-l.target[k]) > 2 {
						return 100
					}
					return 0
				}
				t.share(l.r.name, sys, "still > 2 deg off 1 s after", far(l.pos[k]), far(at))
				break
			}
			v := c.Update(l.t[k]-last, l.target[k]*l.r.tpd, l.rate[k]*l.r.tpd, turret.EncoderPosition())
			last = l.t[k]
			v = math.Max(-12, math.Min(12, v))
			turret.Command(l.sent[k], v, v)
			turret.SetRobotAcceleration(-l.spin[k] * l.r.tpd)
		}
		i = e
	}
}

// how fast it turns on volts that stay the same, the robot not turning: the Sim's line is gain x (volts - friction) up to the top speed
func (t *table) steadySpeed(l *turretLog, p *sim.CrServoTurret_Params, each func(k int, volts, speed, simmed float64)) {
	const sys = "TURRET, steady speed on steady volts (robot turning < 60 deg/s)"
	k0 := sim.MeasuredPlant_get("turret.ticksPerDegree")
	omega := l.r.c["pose.omega"]
	last := -1.0
	for k := 12; k < len(l.t); k++ {
		a := k
		for a > 0 && l.t[k]-l.t[a] < 0.1 {
			a--
		}
		b := k
		lo, hi, s, n, ok := math.Inf(1), math.Inf(-1), 0.0, 0.0, true
		for b > 0 && l.t[k]-l.t[b] < 0.26 {
			ok = ok && finite(l.volts[b], l.pos[b], l.w[b]) && l.dead[b] == 0 && l.pos[b] > -140 && l.pos[b] < 170 && (omega == nil || math.Abs(omega[b]) < 60)
			lo, hi = math.Min(lo, l.volts[b]), math.Max(hi, l.volts[b])
			if l.t[k]-l.t[b] > 0.04 {
				s += l.volts[b]
				n++
			}
			b--
		}
		if !ok || n < 3 || lo*hi <= 0 || l.t[k]-last < 0.1 {
			continue
		}
		v := math.Abs(s / n)
		if hi-lo > 0.35*v || l.t[k]-l.t[a] > 0.2 {
			continue
		}
		speed := math.Copysign(1, s) * (l.pos[k] - l.pos[a]) / (l.t[k] - l.t[a])
		half := (a + b) / 2
		before := math.Copysign(1, s) * (l.pos[a] - l.pos[b]) / (l.t[a] - l.t[b])
		if half >= a || speed < 30 || math.Abs(speed-before) > 0.2*speed {
			continue
		}
		last = l.t[k]
		bin := math.Floor(v*2) / 2
		if bin < 1 || bin >= 6 {
			continue
		}
		simmed := p.SteadySpeed(math.Max(0, v-p.KineticFriction)) / k0
		if each != nil {
			each(k, math.Copysign(v, s), speed, simmed)
		}
		t.pair(l.r.name, sys, "all volts: speed as a share of the Sim's", "%", 100*speed/math.Max(20, simmed), 100)
		if bat := l.r.c["power.battery_v"]; bat != nil {
			t.pair(l.r.name, sys, "battery then", "V", bat[k], sim.MeasuredPlant_get("fly.startVolts"))
		}
		t.pair(l.r.name, sys, num(bin)+"-"+num(bin+0.5)+" V", "deg/s", speed, simmed)
	}
}
