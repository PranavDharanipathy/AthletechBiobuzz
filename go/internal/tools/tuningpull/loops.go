package tuningpull

import (
	"math"
	"slices"
	"strings"
)

const minImprovement = 0.02

func (a *analyzer) sessions(all []*session) {
	names := make([]string, len(all))
	for i, s := range all {
		names[i] = s.name
	}
	a.putName("SESSIONS", strings.Join(names, " "))
	loopMs := a.loopTimes(all)
	if why := filtersOutdated(); why != "" {
		a.add("Voltage and velocity filters kept: %s.", why)
		a.say("FILTERS NOT TUNED: %s", why)
	} else {
		a.voltageFilters(all)
		a.velocityFilter(all, "FLYWHEEL", "fw_raw", loopMs)
		a.velocityFilter(all, "TURRET", "tu_raw", loopMs)
	}
	a.shotGate(all, loopMs)
	a.turretVibration(all)
}

func (a *analyzer) loopTimes(all []*session) float64 {
	var loops []float64
	for _, s := range all {
		loop, extra := s.col("loop_ms"), s.col("extra_read_ms")
		for i := range loop {
			if v := loop[i] - extra[i]; finite(v) && v > 0 && v < 1000 {
				loops = append(loops, v)
			}
		}
	}
	n := len(loops)
	if n < minRows {
		a.keepAll("not enough loop data", "LOOP_TIME_MS", "LOOP_TIME_P95_MS")
		return a.current["LOOP_TIME_MS"]
	}
	slices.Sort(loops)
	median, p95, p99 := loops[n/2], loops[int(float64(n)*0.95)], loops[int(float64(n)*0.99)]
	a.putNumber("LOOP_TIME_MS", roundHalfUp(median))
	a.putNumber("LOOP_TIME_P95_MS", round(p95, 1))
	a.add("**Loop time** (logging reads removed): median %s ms, p95 %s ms, p99 %s ms, worst %s ms over %d loops.", fixed(median, 1), fixed(p95, 1), fixed(p99, 1), fixed(loops[n-1], 1), n)
	return median
}

func (a *analyzer) voltageFilters(all []*session) {
	fw := bestVoltageFit(all, "fw_hub_volts", "flywheel")
	if fw == nil {
		a.keepAll("no trusted voltage sag", "FLYWHEEL_VOLTAGE_SAMPLE_PERIOD", "FLYWHEEL_VOLTAGE_FILTER_TAU")
	} else {
		a.putNumber("FLYWHEEL_VOLTAGE_SAMPLE_PERIOD", fw.period)
		a.putNumber("FLYWHEEL_VOLTAGE_FILTER_TAU", fw.tau)
		a.add("**Flywheel voltage filter:** period %s s, tau %s s. Tracking error %s V vs %s V with the old one. Sag seen %s V.", fixed(fw.period, 3), fixed(fw.tau, 3), fixed(fw.rms, 4), fixed(fw.currentRms, 4), fixed(fw.sag, 2))
	}

	tu, same := fw, " (same hub as the flywheel)"
	if slices.ContainsFunc(all, func(s *session) bool { return s.flag("separate_turret_hub") }) {
		tu, same = bestVoltageFit(all, "tu_hub_volts", "turret"), ""
	}
	if tu == nil {
		a.keepAll("no trusted voltage sag", "TURRET_VOLTAGE_SAMPLE_PERIOD", "TURRET_VOLTAGE_FILTER_TAU")
		return
	}
	a.putNumber("TURRET_VOLTAGE_SAMPLE_PERIOD", tu.period)
	a.putNumber("TURRET_VOLTAGE_FILTER_TAU", tu.tau)
	a.add("**Turret voltage filter:** period %s s, tau %s s%s.", fixed(tu.period, 3), fixed(tu.tau, 3), same)
}

// the session whose battery sagged the most
func bestVoltageFit(all []*session, column, who string) (best *voltageFit) {
	for _, s := range all {
		reads, sum := 1.0, 0.0
		if s.flag("separate_turret_hub") {
			reads = 2
		}
		for _, v := range s.col("extra_read_ms") {
			sum += v
		}
		r := fitVoltage(s.col("t"), s.col(column), sum/float64(s.rows)/1000/reads, s.number(who+"_voltage_sample_period", 0.02), s.number(who+"_voltage_filter_tau", 0.1))
		if r != nil && r.sag >= trustedSagVolts && finite(r.sag) && (best == nil || r.sag > best.sag) {
			best = r
		}
	}
	return best
}

type bank struct{ lo, hi, memory float64 }

func (a *analyzer) velocityFilter(all []*session, name, column string, loopMs float64) {
	prefix := name + "_FILTER_"
	now := bank{a.current[prefix+"MIN_BANDWIDTH"], a.current[prefix+"MAX_BANDWIDTH"], a.current[prefix+"SCORE_MEMORY"]}
	stale := a.current[prefix+"STALE_TIME"]
	update := hubUpdatePeriod(all, column)
	if finite(update) {
		stale = clamp(round(2.5*update, 3), 0.02, 0.2)
	}

	//the cap often makes several candidates the same
	cap := 0.4 * 1000 / math.Max(loopMs, 1)
	tries := []bank{now}
	for _, memory := range []float64{0.8, 0.9, 0.95, 0.98} {
		for _, lo := range []float64{0.25, 0.5, 1} {
			for _, hi := range []float64{16, 32, 64} {
				b := bank{lo, math.Min(hi, cap), memory}
				if b.hi > b.lo*4 && !slices.Contains(tries[1:], b) {
					tries = append(tries, b)
				}
			}
		}
	}
	errors := make([]float64, len(tries))
	parallel(len(tries), func(i int) { errors[i] = predictionError(all, column, tries[i], stale) })

	current := errors[0]
	if !finite(current) {
		a.keepAll("not enough "+column+" data", prefix+"MIN_BANDWIDTH", prefix+"MAX_BANDWIDTH", prefix+"SCORE_MEMORY", prefix+"STALE_TIME")
		return
	}
	best, bestError := now, current
	for i, e := range errors {
		if finite(e) && e < bestError {
			best, bestError = tries[i], e
		}
	}
	if bestError > current*(1-minImprovement) {
		best, bestError = now, current
	}
	a.putNumber(prefix+"MIN_BANDWIDTH", best.lo)
	a.putNumber(prefix+"MAX_BANDWIDTH", round(best.hi, 1))
	a.putNumber(prefix+"SCORE_MEMORY", best.memory)
	a.putNumber(prefix+"STALE_TIME", stale)
	a.add("**%s velocity filter:** %s-%s Hz, memory %s, stale %s s (hub updates every %s s). Next-reading error %s ticks/s (was %s).", strings.ToLower(name), fixed(best.lo, 2), fixed(best.hi, 1), fixed(best.memory, 2), fixed(stale, 3), fixed(update, 3), fixed(math.Sqrt(bestError), 1), fixed(math.Sqrt(current), 1))
}

func hubUpdatePeriod(all []*session, column string) float64 {
	var gaps []float64
	broken := 0 // NaN: past every number, like Java sorts them
	for _, s := range all {
		t, raw := s.col("t"), s.col(column)
		last := math.NaN()
		for i := 1; i < s.rows; i++ {
			if raw[i] != raw[i-1] && math.Abs(raw[i]) > 50 {
				if gap := t[i] - last; !math.IsNaN(gap) && finite(last) {
					gaps = append(gaps, gap)
				} else if finite(last) {
					broken++
				}
				last = t[i]
			}
		}
	}
	n := len(gaps) + broken
	if n < 50 || n/2 >= len(gaps) {
		return math.NaN()
	}
	slices.Sort(gaps)
	return gaps[n/2]
}

// how well the filter guesses the hub's next reading
func predictionError(all []*session, column string, b bank, stale float64) float64 {
	sum, count := 0.0, 0
	for _, s := range all {
		t, raw := s.col("t"), s.col(column)
		f := newVelocityFilter(b.lo, b.hi, b.memory, stale)
		prevT, prevRaw := math.NaN(), math.NaN()
		for i := range t {
			if !finite(t[i]) || !finite(raw[i]) {
				continue
			}
			if finite(prevT) && raw[i] != prevRaw && i > 50 {
				e := raw[i] - (f.outVelocity + float64(f.outAcceleration*(t[i]-prevT)))
				sum += float64(e * e)
				count++
			}
			f.update(t[i], raw[i])
			prevT, prevRaw = t[i], raw[i]
		}
	}
	if count < 200 {
		return math.NaN()
	}
	return sum / float64(count)
}

func sign(v float64) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

func (a *analyzer) shotGate(all []*session, loopMs float64) {
	sum, crossings, seconds, count := 0.0, 0.0, 0.0, 0
	for _, s := range all {
		t, target, vel, on, clear := s.col("t"), s.col("fw_target"), s.col("fw_vel"), s.col("shooter_on"), s.col("blocker_clear")
		targetSince, lastClear, lastError, lastT := 0.0, -1e9, math.NaN(), math.NaN()
		for i := 1; i < s.rows; i++ {
			if math.Abs(target[i]-target[i-1]) > 1 {
				targetSince = t[i]
			}
			if clear[i] > 0.5 {
				lastClear = t[i]
			}
			e := vel[i] - target[i]
			if !(on[i] > 0.5 && target[i] > 0 && t[i]-targetSince > 0.5 && t[i]-lastClear > 0.5 && math.Abs(e) < 150) {
				lastError = math.NaN()
				continue
			}
			sum += float64(e * e)
			count++
			if finite(lastError) {
				seconds += t[i] - lastT
				if sign(e) != sign(lastError) {
					crossings++
				}
			}
			lastError, lastT = e, t[i]
		}
	}
	if count < 1000 {
		a.keepAll("not enough steady flywheel time", "SHOT_GATE_ENTER_BAND", "SHOT_GATE_HOLD_BAND", "SHOT_GATE_DWELL", "FLYWHEEL_VIBRATION_RMS")
		return
	}
	rms := math.Sqrt(sum / float64(count))
	enter := clamp(roundHalfUp(2*rms), 10, 150)
	dwell := clamp(roundHalfUp(2*loopMs/5)*0.005, 0.02, 0.1)
	hz := math.NaN()
	if seconds > 0 {
		hz = crossings / (2 * seconds)
	}
	a.putNumber("SHOT_GATE_ENTER_BAND", enter)
	a.putNumber("SHOT_GATE_HOLD_BAND", 2*enter)
	a.putNumber("SHOT_GATE_DWELL", round(dwell, 3))
	a.putNumber("FLYWHEEL_VIBRATION_RMS", round(rms, 1))
	a.add("**Flywheel vibration** (shooter on, settled, not feeding): %s ticks/s RMS, about %s Hz. Shot gate bands %s / %s, dwell %s s.", fixed(rms, 1), fixed(hz, 1), number(enter), number(2*enter), fixed(dwell, 3))
}

func (a *analyzer) turretVibration(all []*session) {
	sum, count := 0.0, 0
	for _, s := range all {
		tpd := s.number("turret_ticks_per_degree", 68.27)
		t, target, targetVel, off, vel := s.col("t"), s.col("tu_target"), s.col("tu_target_vel"), s.col("tu_error"), s.col("tu_vel")
		targetSince := 0.0
		for i := 1; i < s.rows; i++ {
			if math.Abs(target[i]-target[i-1]) > 1 {
				targetSince = t[i]
			}
			if math.Abs(targetVel[i]) < 100 && math.Abs(off[i]) < 2*tpd && t[i]-targetSince > 0.5 {
				v := vel[i] / tpd
				sum += float64(v * v)
				count++
			}
		}
	}
	if count < 500 {
		a.keep("TURRET_VIBRATION_RMS", "not enough turret holding time")
		return
	}
	rms := math.Sqrt(sum / float64(count))
	a.putNumber("TURRET_VIBRATION_RMS", round(rms, 2))
	a.add("**Turret vibration** (holding a still target): %s deg/s RMS.", fixed(rms, 2))
}
