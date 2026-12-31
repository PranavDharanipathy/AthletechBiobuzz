package tuningpull

import (
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

const (
	maxSessions = 5
	minRows     = 300
)

type session struct {
	name    string
	meta    map[string]string
	columns map[string][]float64
	rows    int
}

func (s *session) col(name string) []float64 {
	if c, ok := s.columns[name]; ok {
		return c
	}
	return make([]float64, s.rows)
}

func (s *session) flag(key string) bool { return strings.EqualFold(s.meta[key], "true") }

func (s *session) number(key string, fallback float64) float64 {
	if v, ok := parseDouble(s.meta[key]); ok {
		return v
	}
	return fallback
}

func parallel(n int, do func(i int)) {
	workers := min(n, runtime.GOMAXPROCS(0))
	if workers <= 1 {
		for i := 0; i < n; i++ {
			do(i)
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				do(i)
			}
		})
	}
	wg.Wait()
}

// the newest sessions with enough rows, oldest first
func loadSessions(dir string, warn func(format string, a ...any)) []*session {
	var out []*session
	for _, name := range runs(dir) {
		if len(out) == maxSessions {
			break
		}
		loop := filepath.Join(dir, name, "loop.csv")
		if !isFile(loop) {
			continue
		}
		s, err := readSession(name, loop, filepath.Join(dir, name, "meta.csv"))
		if err != nil {
			warn("session %s skipped: %v", name, err)
			continue
		}
		if s.rows >= minRows {
			out = append([]*session{s}, out...)
		}
	}
	return out
}

func readSession(name, loop, meta string) (*session, error) {
	s := &session{name: name, meta: map[string]string{}, columns: map[string][]float64{}}
	if isFile(meta) {
		m, err := readKeyValues(meta, true)
		if err != nil {
			return nil, err
		}
		s.meta = m.m
	}
	lines, err := readLines(loop)
	if err != nil || len(lines) == 0 {
		return s, err
	}
	header := split(lines[0])
	lines = lines[1:]

	const chunk = 512
	parts := make([][]float64, (len(lines)+chunk-1)/chunk)
	parallel(len(parts), func(i int) {
		from := i * chunk
		to := min(from+chunk, len(lines))
		rows := make([]float64, 0, (to-from)*len(header))
		for _, line := range lines[from:to] {
			rows = appendRow(rows, line, len(header))
		}
		parts[i] = rows
	})
	for _, p := range parts {
		s.rows += len(p) / max(len(header), 1)
	}
	cols := make([][]float64, len(header))
	parallel(len(header), func(c int) {
		col := make([]float64, 0, s.rows)
		for _, p := range parts {
			for i := c; i < len(p); i += len(header) {
				col = append(col, p[i])
			}
		}
		cols[c] = col
	})
	for c, h := range header {
		s.columns[trim(h)] = cols[c]
	}
	return s, nil
}

// a row with a missing field or anything that isn't a number is left out whole
func appendRow(rows []float64, line string, n int) []float64 {
	line = strings.TrimRight(line, ",")
	start := len(rows)
	for k := 0; ; k++ {
		field, rest, more := strings.Cut(line, ",")
		v, ok := fastDouble(field)
		if !ok || k >= n {
			return rows[:start]
		}
		rows = append(rows, v)
		if !more {
			if k != n-1 {
				return rows[:start]
			}
			return rows
		}
		line = rest
	}
}

func fastDouble(s string) (float64, bool) {
	if len(s) > 1 && s[len(s)-1] <= '9' && (s[0] <= '9' && s[0] >= '0' || s[1] <= '9') && strings.IndexByte(s, '_') < 0 {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			return v, true
		}
	}
	return parseDouble(s)
}
