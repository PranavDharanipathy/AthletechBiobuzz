package tuneloop

import (
	"errors"
	"math"
	"os"
	"strings"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/robotlog"
)

// Python's csv.reader. encoding/csv eats the rows after `"a note" typed on`, and those balls would count as looked at
func rows(text string) [][]string {
	var out [][]string
	var row []string
	var cell strings.Builder
	begun, quoted := false, false // inside a cell, inside its quotes
	end := func() {
		row = append(row, cell.String())
		cell.Reset()
		begun = false
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case quoted && c == '"' && i+1 < len(text) && text[i+1] == '"':
			cell.WriteByte('"')
			i++
		case quoted && c == '"':
			quoted = false
		case quoted:
			cell.WriteByte(c)
		case c == '"' && !begun:
			begun, quoted = true, true
		case c == ',':
			end()
			if i+1 == len(text) {
				end()
			}
		case c == '\n' || c == '\r':
			if begun || len(row) > 0 {
				end()
				out, row = append(out, row), nil
			}
		default:
			begun = true
			cell.WriteByte(c)
		}
	}
	if begun {
		end()
	}
	if len(row) > 0 {
		out = append(out, row)
	}
	return out
}

// a csv of numbers: anything else is NaN, rows that were cut off are dropped
type table struct {
	head []string
	cols map[string][]float64
	n    int
}

func readTable(path string) (*table, error) {
	text, err := logdirs.ReadText(path)
	if err != nil {
		return nil, err
	}
	t := &table{cols: map[string][]float64{}}
	var all [][]string
	if strings.Contains(text, "\"") {
		all = rows(text)
	} else {
		for line := range strings.Lines(text) {
			if line = strings.TrimSuffix(line, "\n"); line != "" {
				all = append(all, strings.Split(line, ","))
			}
		}
	}
	if len(all) == 0 {
		return t, nil
	}
	for _, h := range all[0] {
		t.head = append(t.head, strings.TrimSpace(h))
	}
	columns := make([][]float64, len(t.head))
	for _, r := range all[1:] {
		if len(r) != len(t.head) {
			continue
		}
		t.n++
		for i, cell := range r {
			v, err := robotlog.ParseFloat(cell)
			if err != nil {
				v = math.NaN()
			}
			columns[i] = append(columns[i], v)
		}
	}
	for i, h := range t.head {
		t.cols[h] = columns[i]
	}
	return t, nil
}

func (t *table) has(names ...string) bool {
	for _, n := range names {
		if len(t.cols[n]) != t.n || t.n == 0 {
			return false
		}
	}
	return true
}

type shot map[string]string

// the balls of a review; none if it has no shots.csv yet
func reviewShots(review string) ([]shot, error) {
	b, err := os.ReadFile(reviewPath(review, "shots.csv"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	all := rows(string(b))
	if len(all) == 0 {
		return nil, nil
	}
	var out []shot
	for _, r := range all[1:] {
		s := shot{"review": review}
		for i, h := range all[0] {
			if i < len(r) {
				s[h] = r[i]
			}
		}
		out = append(out, s)
	}
	return out, nil
}

func (s shot) marked() bool { return s["outcome"] != "" && s["outcome"] != "unknown" }

func (s shot) number(key string) (float64, bool) {
	v, err := robotlog.ParseFloat(s[key])
	return v, err == nil && !math.IsNaN(v)
}
