package main

import (
	"math"

	"biobuzz/sim"
)

const powerSys = "BATTERY, the Sim's volts and ohms on the logged current"

func (t *table) battery(r *rec, fresh *sim.Battery) {
	if !r.has("time.t", "power.battery_v", "power.current_a") {
		return
	}
	tm, v, a := r.c["time.t"], r.c["power.battery_v"], r.c["power.current_a"]
	b := fresh.Fresh(fresh.VocFull)
	var worstReal, worstSim = math.Inf(1), math.Inf(1)
	next := 0.0
	var first []float64
	for i := 1; i < len(tm); i++ {
		if !finite(v[i], a[i]) || v[i] < 5 {
			continue
		}
		s := b.Solve(func(float64) float64 { return math.Max(0, a[i]) })
		b.Drain(tm[i] - tm[i-1])
		if tm[i] < 3 {
			first = append(first, v[i]+b.Resistance()*math.Max(0, a[i]))
		}
		worstReal, worstSim = math.Min(worstReal, v[i]), math.Min(worstSim, s)
		if tm[i] >= next {
			next = tm[i] + 1
			t.pair(r.name, powerSys, "volts, once a second", "V", v[i], s)
			if a[i] > 15 {
				t.pair(r.name, powerSys, "volts while over 15 A", "V", v[i], s)
			}
		}
	}
	if tm[len(tm)-1] > 60 {
		t.pair(r.name, powerSys, "lowest of a run over 60 s", "V", worstReal, worstSim)
		t.pair(r.name, powerSys, "at rest, first 3 s", "V", median(first), b.VocFull)
	}
}

// V = open - ohms*I - fall*Ah of one run, least squares
func batteryFit(r *rec) (open, ohms, fall float64, ok bool) {
	if !r.has("time.t", "power.battery_v", "power.current_a") {
		return
	}
	tm, v, a := r.c["time.t"], r.c["power.battery_v"], r.c["power.current_a"]
	if tm[len(tm)-1] < 60 {
		return
	}
	var m [3][4]float64
	ah := 0.0
	for i := 1; i < len(tm); i++ {
		if !finite(v[i], a[i]) || v[i] < 5 {
			continue
		}
		ah += math.Max(0, a[i]) * (tm[i] - tm[i-1]) / 3600
		x := [4]float64{1, -a[i], -ah, v[i]}
		for p := range 3 {
			for q := range 4 {
				m[p][q] += x[p] * x[q]
			}
		}
	}
	for p := range 3 {
		if math.Abs(m[p][p]) < 1e-9 {
			return
		}
		for q := range 3 {
			if q == p {
				continue
			}
			f := m[q][p] / m[p][p]
			for k := range 4 {
				m[q][k] -= f * m[p][k]
			}
		}
	}
	return m[0][3] / m[0][0], m[1][3] / m[1][1], m[2][3] / m[2][2], true
}

const loopSys = "LOOP TIME, the Sim draws as many loops as the run had"

func (t *table) loops(r *rec) {
	tm := r.c["time.t"]
	if len(tm) < 600 {
		return
	}
	loop := sim.NewCodeLoop(sim.MeasuredPlant_get("loop.median"), sim.CodeLoop_SPREAD, 7)
	var real, simmed []float64
	for i := 40; i < len(tm); i++ {
		real = append(real, 1000*(tm[i]-tm[i-1]))
		simmed = append(simmed, 1000*loop.Next())
	}
	for _, p := range []struct {
		name string
		at   float64
	}{{"median loop", 0.5}, {"p95 loop", 0.95}, {"p99 loop", 0.99}} {
		t.pair(r.name, loopSys, p.name, "ms", pct(real, p.at), pct(simmed, p.at))
	}
	long := func(v []float64) float64 {
		n := 0.0
		for _, x := range v {
			if x > 80 {
				n++
			}
		}
		return 1000 * n / float64(len(v))
	}
	t.pair(r.name, loopSys, "loops over 80 ms in 1000", "", long(real), long(simmed))
	// does one long loop bring another? the Sim draws each alone
	corr := func(v []float64) float64 {
		m, c, s := median(v), 0.0, 0.0
		for i := 1; i < len(v); i++ {
			c += (v[i] - m) * (v[i-1] - m)
			s += (v[i] - m) * (v[i] - m)
		}
		return c / s
	}
	t.pair(r.name, loopSys, "a loop follows the one before (-1..1)", "", corr(real), corr(simmed))
}

func (t *table) share(run, system, what string, robot, simmed float64) {
	l := t.at(system, what, "% of times")
	l.robot.add(run, robot)
	l.sim.add(run, simmed)
	l.err.add(run, simmed-robot)
}

func mean(v []float64) float64 {
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}
