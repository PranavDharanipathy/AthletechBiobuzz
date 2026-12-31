//go:build simvslog

// run by ../simvslog_test.go from the Sim folder: the sims read their robot from there before any test starts
package main

import (
	"math"
	"strings"
	"testing"

	"biobuzz/sim"
)

// a "log" the Sim itself made has to come back with no error: the comparison adds none of its own
func TestTheSimAgainstItselfIsZero(t *testing.T) {
	p, delay := params().Drive(), sim.MeasuredPlant_get("drive.commandDelay")
	d := &driveLog{run: "own"}
	n := 200
	for i := range n {
		d.t = append(d.t, 0.03*float64(i))
		d.volts = append(d.volts, 12)
		push := 0.0
		if i > 20 && i < 90 {
			push = 0.8
		}
		for w := range 4 {
			d.wheel[w] = append(d.wheel[w], push)
		}
		d.fwd, d.lat, d.tn = append(d.fwd, push), append(d.lat, 0), append(d.tn, 0)
	}
	zeros := func() []float64 { return make([]float64, n) }
	d.x, d.y, d.h, d.vf, d.vl, d.w = zeros(), zeros(), zeros(), zeros(), zeros(), zeros()
	end := d.replay(p, delay, 0, n-1, func(k int, s driveEnd) { d.x[k], d.vf[k] = s.x, s.vf })
	d.x[n-1], d.vf[n-1] = end.x, end.vf
	d.stretch = [][2]int{{0, n}}
	if d.x[n-1] < 60 {
		t.Fatalf("it drove %.1f in", d.x[n-1])
	}
	tab := &table{}
	tab.drive(d, p, delay)
	tab.moves(d, p, delay)
	seen := 0
	for _, k := range tab.order {
		for _, e := range tab.lines[k].err.all(nil) {
			seen++
			if math.Abs(e) > 0.35 {
				t.Errorf("%s: off %.3f %s", tab.lines[k].what, e, tab.lines[k].unit)
			}
		}
	}
	if seen < 6 {
		t.Fatalf("only %d numbers compared", seen)
	}
	// and a wrong delay has to show
	wrong := &table{}
	wrong.moves(d, p, delay+0.08)
	if e := median(wrong.lines["DRIVE, whole moves (Sim runs from the start of the move)|sticks let go at > 30 in/s: rolls on"].err.all(nil)); e < 3 {
		t.Errorf("80 ms more delay rolls on only %.1f in further", e)
	}
}

// the same for the turret, recorded as the robot does: a row has this loop's angle beside the volts, speed and target of the loop before, and the volts went out
// 0.62 of a loop after their angle was read. Taken as one moment (until 2026-12-30) the Sim's turret came out a loop too quick
func TestTheSimsTurretAgainstItselfIsZero(t *testing.T) {
	p := plantTurret()
	turret := sim.NewCrServoTurret(p, 1)
	const loop, n = 0.03, 400
	cols := map[string][]float64{}
	add := func(name string, v float64) { cols[name] = append(cols[name], v) }
	k0 := sim.MeasuredPlant_get("turret.ticksPerDegree")
	now, volts, speed := 0.0, 0.0, 0.0
	for k := range n {
		at := loop * float64(k)
		for now < at-1e-9 {
			turret.Step(now, turretH)
			now += turretH
		}
		add("time.t", at)
		add("turret.position", turret.Position()/k0)
		add("turret.volts", volts)
		add("turret.raw_velocity", speed)
		add("turret.target", 0)
		add("turret.target_velocity", 0)
		add("turret.encoder_frozen", 0)
		add("pose.omega", 0)
		speed = turret.Velocity() / k0
		volts = 4.5 * math.Copysign(1, math.Sin(2*math.Pi*at/1.1))
		turret.Command(at+sendShare*loop, volts, volts)
	}
	r := &rec{name: "own", rows: n, c: cols, tpd: k0}
	tab := &table{}
	tab.turret(turretOf(r), p)
	seen := 0
	for _, key := range tab.order {
		if l := tab.lines[key]; strings.Contains(l.what, "off after") {
			for _, e := range l.err.all(nil) {
				seen++
				if e > 1 {
					t.Errorf("%s: %.2f deg", l.what, e)
				}
			}
		}
	}
	if seen < 10 {
		t.Fatalf("only %d numbers compared", seen)
	}
}

func TestMedianAndRange(t *testing.T) {
	var s sample
	for _, r := range []string{"a", "b", "c", "d"} {
		for i := range 9 {
			s.add(r, float64(i))
		}
	}
	s.add("a", math.NaN())
	if m := median(s.all(nil)); m != 4 {
		t.Errorf("median %v", m)
	}
	if lo, hi := s.range95(nil, median); lo != 4 || hi != 4 {
		t.Errorf("four runs all alike give %v..%v", lo, hi)
	}
	if held("20280612-111243-BlueTeleOp") || !held("20280612-135349-RedTeleOp") {
		t.Error("a run changed sides: numbers fitted before are no longer checked on unseen runs")
	}
}

func TestALastingLoadSagsFurther(t *testing.T) {
	b := params().Battery(13)
	b.VocDropPerAh = 0
	load := func(amps, seconds float64) float64 {
		for range int(seconds * 100) {
			b.Solve(func(float64) float64 { return amps })
			b.Drain(0.01)
		}
		return b.LastVolts()
	}
	at, later := load(20, 0.01), load(20, 60)
	if math.Abs(13-at-20*b.Resistance()) > 0.01 || math.Abs(at-later-20*b.SlowOhms) > 0.02 {
		t.Errorf("20 A: %.2f V at once, %.2f V after a minute", at, later)
	}
	if v := load(0, 60); math.Abs(v-13) > 0.02 {
		t.Errorf("rested a minute it is at %.2f V", v)
	}
	if f := b.Fresh(12); f.SlowDrop != 0 || f.SlowOhms != b.SlowOhms || f.OpenCircuitVolts() != 12 {
		t.Error("a fresh one isn't")
	}
}

func TestTheTurretBendsTowardItsTop(t *testing.T) {
	p := plantTurret()
	low, high := p.SteadySpeed(0.5)/p.Gain, p.SteadySpeed(20)
	if low < 0.47 || low > 0.5 || high != p.MaxSpeed || p.SteadySpeed(-3) != -p.SteadySpeed(3) {
		t.Errorf("0.5 V counts as %.2f V, 20 V gives %.0f of %.0f", low, high, p.MaxSpeed)
	}
}
