package robotlogcmd

import (
	"fmt"
	"io"
	"math"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"biobuzz/internal/logdirs/pycompat"
	"biobuzz/internal/robotlog"
)

type f = pycompat.F

var (
	nan    = math.NaN()
	finite = robotlog.Finite
	pct    = robotlog.Pct
)

// cols fetches channels; a missing one is an error, not a crash
type cols struct {
	run     *robotlog.Run
	missing []string
}

func (c *cols) col(name string) []float64 {
	v := c.run.Col(name)
	if v == nil {
		c.missing = append(c.missing, name)
		v = make([]float64, c.run.Rows)
	}
	return v
}

func (c *cols) err() error {
	if len(c.missing) == 0 {
		return nil
	}
	return fmt.Errorf("no channel %s in this run", strings.Join(c.missing, ", "))
}

func has(run *robotlog.Run, names ...string) bool {
	for _, n := range names {
		if !run.Has(n) {
			return false
		}
	}
	return true
}

func median(v []float64) float64 {
	s := slices.Clone(v)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func summary(w io.Writer, run *robotlog.Run) error {
	meta, err := run.Meta()
	if err != nil {
		return err
	}
	events, err := run.Events()
	if err != nil {
		return err
	}
	c := &cols{run: run}
	rows := run.Rows
	t := c.col("time.t")
	if err := c.err(); err != nil {
		return err
	}
	last := 0.0
	if rows > 0 {
		last = t[rows-1]
	}
	fmt.Fprintf(w, "%s: %s, %d rows, %.0f s, %d channels\n", filepath.Base(run.Folder), meta.Get("opmode", "?"), rows, f(last), run.N)
	fmt.Fprintln(w, "start:", meta.Get("start_from", "?"))
	if run.Has("loop.loop_ms") {
		lm := c.col("loop.loop_ms")
		fmt.Fprintf(w, "loop: median %.1f ms, p95 %.1f, p99 %.1f, worst %.1f\n", f(pct(lm, .5)), f(pct(lm, .95)), f(pct(lm, .99)), f(pct(lm, 1)))
	}
	if run.Has("power.battery_v") {
		b := c.col("power.battery_v")
		start := nan
		for _, x := range b {
			if finite(x) && x > 0 {
				start = x
				break
			}
		}
		var up []float64
		for _, x := range b {
			if x > 0 {
				up = append(up, x)
			}
		}
		fmt.Fprintf(w, "battery: %.2f V at start, lowest %.2f V\n", f(start), f(pct(up, 0)))
	}
	kinds := map[string]int{}
	for _, e := range events {
		k, _, _ := strings.Cut(e.What, " to")
		k, _, _ = strings.Cut(k, "=")
		kinds[k]++
	}
	if len(kinds) > 0 {
		var keys []string
		for k := range kinds {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for i, k := range keys {
			keys[i] = fmt.Sprintf("%s x%d", k, kinds[k])
		}
		fmt.Fprintln(w, "events:", strings.Join(keys, ", "))
	}
	turretError(w, c, t)
	shots(w, c, t)
	if has(run, "flywheel.error", "shooter.on") {
		fe, on := c.col("flywheel.error"), c.col("shooter.on")
		var s []float64
		for i := range fe {
			if on[i] == 1 && finite(fe[i]) {
				s = append(s, math.Abs(fe[i]))
			}
		}
		if len(s) > 0 {
			fmt.Fprintf(w, "flywheel while on: error median %.0f ticks/s, p90 %.0f\n", f(pct(s, .5)), f(pct(s, .9)))
		}
	}
	if err := c.err(); err != nil {
		return err
	}
	powerCheck(w, run)
	poseCheck(w, run, events)
	odometryCheck(w, run)
	if err := turretTurns(w, run, meta); err != nil {
		return err
	}
	deadEncoders(w, run)
	return nil
}

func turretError(w io.Writer, c *cols, t []float64) {
	run, rows := c.run, c.run.Rows
	if !run.Has("turret.error") {
		return
	}
	errc := turretErrors(run)
	om, aiming, locked, usable := run.Col("pose.omega"), run.Col("shooter.auto_aim"), run.Col("shooter.locked"), run.Col("shooter.aim_usable")
	fmt.Fprintln(w, "turret error by how fast the robot turns (aiming, inside the travel):")
	for _, band := range [][2]float64{{0, 10}, {10, 60}, {60, 150}, {150, 1e9}} {
		lo, hi := band[0], band[1]
		var s []float64
		for i := 0; i < rows; i++ {
			if !finite(errc[i]) {
				continue
			}
			if om != nil && !(lo <= math.Abs(om[i]) && math.Abs(om[i]) < hi) {
				continue
			}
			if (aiming == nil || aiming[i] == 1) && (locked == nil || locked[i] == 0) && (usable == nil || usable[i] == 1) {
				s = append(s, math.Abs(errc[i]))
			}
		}
		if len(s) > 0 {
			top := ""
			if hi <= 1e8 {
				top = fmt.Sprint(int(hi))
			}
			fmt.Fprintf(w, "  %4d-%-5s deg/s: %5d rows, median %.1f deg, p90 %.1f\n", int(lo), top, len(s), f(pct(s, .5)), f(pct(s, .9)))
		}
	}
	target, pos := c.col("turret.target"), c.col("turret.position")
	var settle [3][]float64
	for i := 0; i < rows-1; i++ {
		j := i
		for j < rows && math.Abs(target[j]-target[i]) < 0.7 && t[j]-t[i] < 1.2 {
			j++
		}
		if j < rows && t[j]-t[i] >= 1.2 {
			k := i
			for k > 0 && t[i]-t[k] < 1.0 {
				k--
			}
			if math.Abs(target[k]-target[i]) > 5 && math.Abs(target[i]-pos[i]) > 2 {
				for n, dt := range []float64{0.25, 0.5, 1.0} {
					m := i
					for m < rows && t[m]-t[i] < dt {
						m++
					}
					m = min(m, rows-1)
					settle[n] = append(settle[n], math.Abs(target[m]-pos[m]))
				}
				i = j - 1
			}
		}
	}
	if n := len(settle[0]); n > 0 {
		fmt.Fprintf(w, "after the aim stops moving (%d times): off %.1f / %.1f / %.1f deg (median) at 0.25 / 0.5 / 1 s\n", n, f(median(settle[0])), f(median(settle[1])), f(median(settle[2])))
	}
}

// Rows are taken at the top of a loop: position is new, target is the loop before's, so turret.error is too small while the robot turns (6.5 for 11.6 deg over
// 150 deg/s). The target made from position i is in row i + 1; newer logs have the pair itself
func turretErrors(run *robotlog.Run) []float64 {
	if run.Has("turret.used_error") {
		return run.Col("turret.used_error")
	}
	target, pos := run.Col("turret.target"), run.Col("turret.position")
	if target == nil || pos == nil {
		return run.Col("turret.error")
	}
	out := make([]float64, run.Rows)
	for i := range out {
		out[i] = nan
		if i+1 < run.Rows {
			out[i] = target[i+1] - pos[i]
		}
	}
	return out
}

func shots(w io.Writer, c *cols, t []float64) {
	run, rows := c.run, c.run.Rows
	if !run.Has("blocker.clear") {
		return
	}
	clear := c.col("blocker.clear")
	var at []int
	for i := 1; i < rows; i++ {
		if clear[i] == 1 && clear[i-1] == 0 {
			at = append(at, i)
		}
	}
	fmt.Fprintf(w, "shots: %d\n", len(at))
	aim := run.Col("shooter.aim")
	for _, i := range at {
		v := func(name string) f { return f(run.At(name, i)) }
		j := i
		for aim != nil && j > 0 && math.Abs(aim[j]-aim[i]) < 2 {
			j--
		}
		k := i
		for k < rows && clear[k] == 1 {
			k++
		}
		on := "NOT on target"
		if run.At("turret.on_target", i) == 1 {
			on = "on target"
		}
		still := nan
		if aim != nil {
			still = t[i] - t[j]
		}
		fmt.Fprintf(w, "  %6.1f s  turret off %5.1f deg (%s)  aim still %.1f s  flywheel %5.0f / %5.0f  robot %3.0f in/s %4.0f deg/s  open %.2f s  dist %3.0f in\n",
			f(t[i]), v("turret.error"), on, f(still), v("flywheel.velocity"), v("flywheel.target"), v("pose.speed"), v("pose.omega"), f(t[min(k, rows-1)]-t[i]), v("shooter.distance"))
	}
}

// round(x, 3)
func round3(x float64) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', 3, 64), 64)
	return v
}

func deadEncoders(w io.Writer, run *robotlog.Run) {
	for _, p := range [][2]string{{"intake_motor.velocity", "intake_motor.power"}, {"turret.position", "turret.volts"}} {
		enc, pw := p[0], p[1]
		if !has(run, enc, pw) {
			continue
		}
		e, v := run.Col(enc), run.Col(pw)
		pushed, seen, first := 0, 0, 0.0
		for i := range v {
			if finite(v[i]) && math.Abs(v[i]) > 0.3 {
				pushed++
				if seen < 2 && finite(e[i]) {
					if r := round3(e[i]); seen == 0 || r != first {
						first = r
						seen++
					}
				}
			}
		}
		if pushed > 50 && seen < 2 {
			fmt.Fprintf(w, "ENCODER DEAD: %s never changed in %d pushed rows (%s): dead or never read (MISTAKES.md M10: check the OpMode reads it before blaming the sensor)\n", enc, pushed, pw)
		}
	}
}
