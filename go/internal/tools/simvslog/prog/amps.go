package main

import (
	"math"
	"strings"

	"biobuzz/sim"
)

// what the Sim's motors draw on the logged powers, speeds and volts, each row: the hubs' own readings come 1.5 times a second, late
func ownAmps(r *rec, p *sim.MecanumDrive_Params, delay float64) []float64 {
	d := driveOf(r)
	volts := r.c["flywheel.volts"]
	if d == nil || volts == nil || twoMotors(r.name) {
		return nil
	}
	out := make([]float64, r.rows)
	for i := 0; i < r.rows-2; {
		e := i + 1
		for e < r.rows-1 && d.t[e]-d.t[i] < 0.5 {
			e++
		}
		if finite(d.vf[i], d.vl[i], d.w[i]) {
			sum, n := 0.0, 0.0
			d.replay(p, delay, i, e, func(k int, s driveEnd) {
				if s.steps > n {
					out[k] = (s.amps*s.steps - sum) / (s.steps - n)
				}
				sum, n = s.amps*s.steps, s.steps
			})
		}
		i = e
	}
	m := sim.NewDcMotor(sim.MotorSpec_fromRpm(sim.MeasuredPlant_get("cad.launcher.motor_stall_torque_nm"), sim.MeasuredPlant_get("cad.launcher.motor_stall_current_a"),
		sim.MeasuredPlant_get("cad.launcher.motor_free_speed_rpm"), sim.MeasuredPlant_get("cad.launcher.motor_free_current_a"), 12))
	bare := func(power, speed []float64, k int) float64 {
		if power == nil || speed == nil || !finite(power[k], speed[k], volts[k]) {
			return 0
		}
		m.SetDuty(math.Abs(power[k]))
		return max(0, m.BatteryCurrent(m.Current(volts[k], math.Abs(speed[k])/28*2*math.Pi)))
	}
	for k := range out {
		out[k] += 0.3 + bare(r.c["flywheel.power"], r.c["flywheel.velocity"], k) + 2*bare(r.c["intake_motor.power"], r.c["intake_motor.velocity"], k)
	}
	return out
}

const ownSys = "BATTERY, the Sim's own motor currents against the supply read every loop (runs never under 8.3 V)"

func (t *table) supply(r *rec, p *sim.MecanumDrive_Params, delay float64, b *sim.Battery) {
	tm := r.c["time.t"]
	amps := ownAmps(r, p, delay)
	if amps == nil || tm[len(tm)-1] < 25 || strings.Contains(r.name, "Tuner") {
		return
	}
	v, slow := r.c["flywheel.volts"], r.c["power.battery_v"]
	for k := range tm {
		if tm[k] > 1 && slow[k] > 3 && slow[k] < 8.3 {
			return
		}
	}
	run := func(open float64) []float64 {
		c, read, out := b.Fresh(open), open, make([]float64, len(tm))
		for k := range tm {
			if k > 0 {
				dt := tm[k] - tm[k-1]
				c.Solve(func(float64) float64 { return amps[k] })
				c.Drain(dt)
				read += (c.LastVolts() - read) * (1 - math.Exp(-dt/0.04)) // the code's own filter
			}
			out[k] = read
		}
		return out
	}
	ok := func(k int) bool { return tm[k] > 2.5 && finite(v[k]) && v[k] > 8.3 }
	s := run(b.VocFull)
	var early []float64
	for k := range tm {
		if ok(k) && tm[k] < 15 {
			early = append(early, v[k]-s[k])
		}
	}
	if len(early) < 20 {
		return
	}
	own := run(b.VocFull + median(early))
	for _, w := range []struct {
		name string
		s    []float64
	}{{"", s}, {", from the run's own charge", own}} {
		lowReal, lowSim, next := math.Inf(1), math.Inf(1), 0.0
		for k := range tm {
			if !ok(k) {
				continue
			}
			lowReal, lowSim = min(lowReal, v[k]), min(lowSim, w.s[k])
			if tm[k] >= next {
				next = tm[k] + 0.25
				t.pair(r.name, ownSys, "volts, 4 times a second"+w.name, "V", v[k], w.s[k])
				if amps[k] > 15 {
					t.pair(r.name, ownSys, "volts while over 15 A"+w.name, "V", v[k], w.s[k])
				}
			}
		}
		t.pair(r.name, ownSys, "lowest of a run over 25 s"+w.name, "V", lowReal, lowSim)
	}
}
