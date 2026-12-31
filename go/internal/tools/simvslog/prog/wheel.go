package main

import (
	"math"

	"biobuzz/sim"
)

// the wheel as the burst tests simulate it (simtest/flywheel_bursts_test.go, Step): fly.* two motors, old.* the one-motor wheel of the comp
type wheel struct {
	accel, kv, ks, coast, f0, f1, f2, fade float64
	old                                    bool
}

func plantWheel(old bool) wheel {
	get := sim.MeasuredPlant_get
	if old {
		return wheel{accel: get("old.accel"), kv: get("old.kv"), ks: get("old.ks"), coast: get("old.coast"), old: true}
	}
	return wheel{accel: get("fly.accel"), kv: get("fly.kv"), ks: get("fly.ks"), f0: get("fly.f0"), f1: get("fly.f1"), f2: get("fly.f2"), fade: get("fly.fade")}
}

func (w *wheel) speedup(v, power, bus float64) float64 {
	if w.old {
		return w.accel * math.Max(power*bus-w.kv*v-w.ks, -w.coast)
	}
	drive := 0.0
	if power < 0 {
		drive = power*bus - w.kv*v
	} else if power > 0 {
		x := power*bus - w.ks - w.kv*v
		drive = 0.5 * (x + math.Sqrt(x*x+w.fade*w.fade))
	}
	r := v / 1500
	return w.accel * (drive - (w.f0+w.f1*r+w.f2*r*r)*math.Min(1, v/20))
}

// hub speed: the count of the last 50 ms, on average 25 ms old plus the reading's own age
const hubLate = 0.03

func (t *table) wheel(r *rec, plant wheel, ballDrop float64) {
	if !r.has("time.t", "flywheel.raw_velocity", "flywheel.power", "power.battery_v", "flywheel.contacts", "flywheel.contact_ago", "blocker.clear") {
		return
	}
	tm, raw, power, volts := r.c["time.t"], r.c["flywheel.raw_velocity"], r.c["flywheel.power"], r.c["power.battery_v"]
	if f := r.c["flywheel.volts"]; f != nil {
		volts = f
	}
	//a row has the speed and power of the loop before (turret.go): bb flywheel-fit dates them the same way
	raw, power = append(append([]float64{}, raw[1:]...), raw[len(raw)-1]), append(append([]float64{}, power[1:]...), power[len(power)-1])
	contacts, ago, open := r.c["flywheel.contacts"], r.c["flywheel.contact_ago"], r.c["blocker.clear"]
	which := "FLYWHEEL (two motors), logged power through the Sim's wheel"
	if plant.old {
		which = "FLYWHEEL (the comp's one-motor wheel, old.*), logged power through the Sim's wheel"
	}
	n := len(tm)
	mean := func(k int) float64 {
		s, c := 0.0, 0.0
		for j := max(0, k-1); j <= min(n-1, k+1); j++ {
			s += raw[j]
			c++
		}
		return s / c
	}
	// speeds the hub would read at the rows after i, balls taking their drop as they hit
	run := func(i, e int, balls []float64) []float64 {
		v, now := mean(i), tm[i]-hubLate
		k, b := i, 0
		for k > 0 && tm[k] > now {
			k--
		}
		out := make([]float64, 0, e-i+1)
		for j := i; j <= e; j++ {
			for now < tm[j]-hubLate {
				for k+1 < n && tm[k+1] <= now {
					k++
				}
				for b < len(balls) && balls[b] <= now {
					v -= ballDrop
					b++
				}
				v = math.Max(0, v+0.001*plant.speedup(v, zero(power[k]), zero(volts[k])))
				now += 0.001
			}
			out = append(out, v)
		}
		return out
	}
	at := func(i int, after float64) int {
		k := i
		for k < n-1 && tm[k]-tm[i] < after {
			k++
		}
		return k
	}
	hits := []float64{}
	for k := 1; k < n; k++ {
		if contacts[k] > contacts[k-1] && finite(ago[k]) {
			hits = append(hits, tm[k]-ago[k])
		}
	}
	near := func(a, b float64) (got []float64) {
		for _, h := range hits {
			if h > a && h < b {
				got = append(got, h)
			}
		}
		return
	}
	quiet := func(a, b int) bool {
		for k := max(0, a-15); k <= b; k++ {
			if open[k] > 0 || !finite(raw[k]) {
				return false
			}
		}
		return len(near(tm[a]-0.5, tm[b])) == 0
	}
	for i := 5; i < n-5; {
		e := at(i, 1)
		if e >= n-2 || tm[e]-tm[i] > 1.2 {
			break
		}
		if !quiet(i, e) || !(raw[i] > 100 || power[i] > 0.05) || r.c["flywheel.target"] != nil && !(r.c["flywheel.target"][i] > 0) {
			i += 5
			continue
		}
		s := run(i, e, nil)
		change := math.Abs(mean(e) - mean(i))
		class := "holding"
		if change > 150 {
			class = "changing speed"
		}
		t.pair(r.name, which, class+": speed 1 s ahead", "ticks/s", mean(e), s[len(s)-1])
		i = e
	}
	// balls: from just before the first one, the dip and the way back
	for q := 0; q < len(hits); {
		last := q
		for last+1 < len(hits) && hits[last+1]-hits[last] < 0.5 {
			last++
		}
		i := 0
		for i < n-1 && tm[i+1] < hits[q]-0.02 {
			i++
		}
		e := at(i, hits[last]-tm[i]+0.5)
		if i > 3 && e < n-2 && raw[i] > 900 && tm[e]-tm[i] < 4 {
			s := run(i, e, near(hits[q]-0.01, hits[last]+0.01))
			low, slow := math.Inf(1), math.Inf(1)
			for k := i; k <= e; k++ {
				low = math.Min(low, raw[k])
				slow = math.Min(slow, s[k-i])
			}
			kind := "several balls"
			if last == q {
				kind = "one ball"
			}
			if !plant.old {
				kind += " (its drop is the one-motor wheel's, not measured on this one)"
			}
			t.pair(r.name, which, kind+": deepest dip", "ticks/s", raw[i]-low, raw[i]-slow)
			t.pair(r.name, which, kind+": speed 0.5 s after the last - before", "ticks/s", mean(e)-raw[i], s[len(s)-1]-raw[i])
		}
		q = last + 1
	}
	balls := "BALLS of the comp's wheel, times its observer saw (a pair < 0.12 s apart counts as one)"
	if !plant.old {
		balls = "BALLS of the two-motor wheel, times its observer saw"
	}
	opened := math.NaN()
	hit := 0
	for k := 1; k < n; k++ {
		if open[k] > 0 && open[k-1] == 0 {
			opened = tm[k]
			for hit < len(hits) && hits[hit] < opened {
				hit++
			}
			if hit < len(hits) && hits[hit]-opened < 0.8 && (hit == 0 || opened-hits[hit-1] > 1.5) {
				t.at(balls, "blocker open to the first ball", "s").robot.add(r.name, hits[hit]-opened)
			}
		}
	}
	for q := 1; q < len(hits); q++ {
		if g := hits[q] - hits[q-1]; g < 0.6 {
			t.at(balls, "gap to the next ball", "s").robot.add(r.name, g)
		}
	}
}
