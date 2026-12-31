package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
)

func sorted(v []float64) []float64 {
	s := make([]float64, 0, len(v))
	for _, x := range v {
		if finite(x) {
			s = append(s, x)
		}
	}
	sort.Float64s(s)
	return s
}

func pct(v []float64, p float64) float64 {
	s := sorted(v)
	if len(s) == 0 {
		return math.NaN()
	}
	k := p * float64(len(s)-1)
	lo := int(k)
	hi := min(lo+1, len(s)-1)
	return s[lo] + (k-float64(lo))*(s[hi]-s[lo])
}

func absAll(v []float64) []float64 {
	out := make([]float64, len(v))
	for i, x := range v {
		out[i] = math.Abs(x)
	}
	return out
}

func rms(v []float64) float64 {
	s, n := 0.0, 0.0
	for _, x := range v {
		if finite(x) {
			s += x * x
			n++
		}
	}
	return math.Sqrt(s / n)
}

// one number's samples, kept by run: windows of one run aren't independent, so the range draws whole runs again
type sample struct {
	byRun map[string][]float64
}

func (s *sample) add(run string, v float64) {
	if s.byRun == nil {
		s.byRun = map[string][]float64{}
	}
	if finite(v) {
		s.byRun[run] = append(s.byRun[run], v)
	}
}

func (s *sample) runs(which func(string) bool) []string {
	var names []string
	for n := range s.byRun {
		if which == nil || which(n) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	return names
}

func (s *sample) all(which func(string) bool) []float64 {
	var v []float64
	for _, n := range s.runs(which) {
		v = append(v, s.byRun[n]...)
	}
	return v
}

func (s *sample) range95(which func(string) bool, stat func([]float64) float64) (float64, float64) {
	names := s.runs(which)
	if len(names) < 3 {
		return math.NaN(), math.NaN()
	}
	rnd := rand.New(rand.NewSource(1))
	var got []float64
	for range 400 {
		var v []float64
		for range names {
			v = append(v, s.byRun[names[rnd.Intn(len(names))]]...)
		}
		got = append(got, stat(v))
	}
	return pct(got, 0.025), pct(got, 0.975)
}

func median(v []float64) float64    { return pct(v, 0.5) }
func medianAbs(v []float64) float64 { return pct(absAll(v), 0.5) }

func num(v float64) string {
	a := math.Abs(v)
	switch {
	case math.IsNaN(v):
		return "-"
	case a >= 100:
		return fmt.Sprintf("%.0f", v)
	case a >= 10:
		return fmt.Sprintf("%.1f", v)
	}
	return fmt.Sprintf("%.2f", v)
}

func signed(v float64) string {
	if v > 0 {
		return "+" + num(v)
	}
	return num(v)
}

// a line of the report
type line struct {
	system, what, unit string
	err                sample // Sim - log
	robot, sim         sample
}

type table struct {
	worst []bad
	order []string
	lines map[string]*line
}

func (t *table) at(system, what, unit string) *line {
	k := system + "|" + what
	if t.lines == nil {
		t.lines = map[string]*line{}
	}
	l := t.lines[k]
	if l == nil {
		l = &line{system: system, what: what, unit: unit}
		t.lines[k] = l
		t.order = append(t.order, k)
	}
	return l
}

// the same moment on the robot and in the Sim
func (t *table) pair(run, system, what, unit string, robot, sim float64) {
	l := t.at(system, what, unit)
	if !finite(robot, sim) {
		return
	}
	l.robot.add(run, robot)
	l.sim.add(run, sim)
	l.err.add(run, sim-robot)
}

func (t *table) print(which func(string) bool) {
	last := ""
	for _, k := range t.bySystem() {
		l := t.lines[k]
		e := l.err.all(which)
		if len(e) == 0 {
			continue
		}
		if l.system != last {
			fmt.Printf("\n%s\n  %-46s %8s %8s %18s %18s %9s %6s %5s\n", l.system, "", "robot", "Sim", "Sim-robot (95%)", "|error| (95%)", "p90 |e|", "count", "runs")
			last = l.system
		}
		lo, hi := l.err.range95(which, median)
		alo, ahi := l.err.range95(which, medianAbs)
		fmt.Printf("  %-46s %8s %8s %18s %18s %9s %6d %5d %s\n", l.what+", "+l.unit, num(median(l.robot.all(which))), num(median(l.sim.all(which))),
			signed(median(e))+span(lo, hi, signed), num(medianAbs(e))+span(alo, ahi, num), num(pct(absAll(e), 0.9)), len(e), len(l.err.runs(which)), l.shares(which))
	}
}

func span(lo, hi float64, f func(float64) string) string {
	if !finite(lo, hi) {
		return ""
	}
	return " (" + f(lo) + ".." + f(hi) + ")"
}

func (t *table) bySystem() []string {
	var systems, out []string
	keys := map[string][]string{}
	for _, k := range t.order {
		s := t.lines[k].system
		if keys[s] == nil {
			systems = append(systems, s)
		}
		keys[s] = append(keys[s], k)
	}
	sort.Strings(systems)
	for _, s := range systems {
		out = append(out, keys[s]...)
	}
	return out
}

func (l *line) shares(which func(string) bool) string {
	if l.unit != "% of times" {
		return ""
	}
	return "mean " + num(mean(l.robot.all(which))) + " % on the robot, " + num(mean(l.sim.all(which))) + " % in the Sim"
}

// every run's own median of the lines with this text
func (t *table) each(text string) {
	for _, k := range t.bySystem() {
		l := t.lines[k]
		if !strings.Contains(l.system+" "+l.what, text) {
			continue
		}
		fmt.Printf("%s: %s, %s\n", l.system, l.what, l.unit)
		for _, r := range l.err.runs(nil) {
			fmt.Printf("  %-42s robot %8s  Sim %8s  off %8s  %4d\n", r, num(median(l.robot.byRun[r])), num(median(l.sim.byRun[r])), num(medianAbs(l.err.byRun[r])), len(l.err.byRun[r]))
		}
	}
}
