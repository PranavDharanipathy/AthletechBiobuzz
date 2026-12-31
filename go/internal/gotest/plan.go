package gotest

import (
	"runtime"
	"sort"

	"biobuzz/internal/cycle/job"
)

const (
	quickMs   = 120 // slower tests get a process of their own
	groupMs   = 400
	defaultMB = 150
	reserveMB = 700 // left for whoever is working on this PC
	alwaysMB  = 300 // this much runs however little is free: most tests take 30 to 60, and one at a time took 18 minutes on a full PC
)

// tests that share a process, all of one class
type group struct {
	tests []string
	ms    float64
	mb    int
	more  bool // the PC was too busy for it the first time
}

// never run: alone, so its time and memory are its own. What failed last time goes first: it's the news
func plan(tests []string, known costs, failed map[string]bool) []*group {
	var all []*group
	open := map[string]*group{}
	for _, t := range tests {
		if failed[javaName(t)] {
			all = append(all, &group{tests: []string{t}, ms: 1e9, mb: max(defaultMB, known[javaName(t)].mb)})
			continue
		}
		c, ok := known[javaName(t)]
		if !ok {
			all = append(all, &group{tests: []string{t}, ms: 1000, mb: defaultMB})
			continue
		}
		if c.ms > quickMs {
			all = append(all, &group{tests: []string{t}, ms: c.ms, mb: c.mb})
			continue
		}
		g := open[class(t)]
		if g == nil || g.ms+c.ms > groupMs {
			g = &group{}
			open[class(t)] = g
			all = append(all, g)
		}
		g.tests = append(g.tests, t)
		g.ms += c.ms
		g.mb = max(g.mb, c.mb)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].ms > all[j].ms })
	return all
}

func workers(asked int) int {
	if asked > 0 {
		return asked
	}
	n := runtime.NumCPU()
	return max(1, n-max(1, n/8))
}

// hands out the longest group whose memory is there; one always runs, and a few small ones
type memory struct {
	used int
	free func() int
}

func newMemory() *memory { return &memory{free: job.FreeMB} }

// the running ones may not have grown to their peak yet, so half of what they'll take is held back
func (m *memory) pick(waiting []*group) int {
	if len(waiting) == 0 {
		return -1
	}
	if m.used == 0 {
		return 0
	}
	room := m.free() - reserveMB - m.used/2
	for i, g := range waiting {
		if g.mb <= room || m.used+g.mb <= alwaysMB {
			return i
		}
	}
	return -1
}
