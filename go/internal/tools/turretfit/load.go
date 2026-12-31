package turretfit

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/robotlog"
	"biobuzz/internal/tools/flywheelfit/np"
)

const tpd = 68.27

type record struct {
	name           string
	t, x, u, omega []float64
	skipped        string
}

type table struct {
	path string
	cols map[string][]float64 // nil: no rows
}

func (t table) need(names ...string) ([][]float64, error) {
	out := make([][]float64, len(names))
	for i, n := range names {
		c, ok := t.cols[n]
		if !ok {
			return nil, fmt.Errorf("%s: no column %s", t.path, n)
		}
		out[i] = c
	}
	return out, nil
}

// the wanted columns, from rows as long as the header; an empty field or nan is NaN
func loadCSV(path string, wanted ...string) (table, error) {
	out := table{path: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out, err
	}
	next := plainRows(logdirs.Universal(string(raw)))
	if bytes.IndexByte(raw, '"') >= 0 {
		r := csv.NewReader(bytes.NewReader(raw))
		r.FieldsPerRecord = -1
		r.LazyQuotes = true
		r.ReuseRecord = true
		next = r.Read
	}
	first, err := next()
	if err == io.EOF {
		return out, fmt.Errorf("%s: empty", path)
	}
	if err != nil {
		return out, err
	}
	head := slices.Clone(first)
	at := make([]int, len(wanted))
	for i, n := range wanted {
		at[i] = -1
		for k, h := range head {
			if h == n {
				at[i] = k
			}
		}
	}
	cols := make([][]float64, len(wanted))
	rows := 0
	for {
		row, err := next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return out, err
		}
		if len(row) != len(head) {
			continue
		}
		rows++
		for i, k := range at {
			if k < 0 {
				continue
			}
			v := math.NaN()
			if f := row[k]; f != "" && f != "NaN" && f != "nan" {
				if v, err = strconv.ParseFloat(f, 64); err != nil {
					if v, err = robotlog.ParseFloat(f); err != nil {
						return out, fmt.Errorf("%s: %w", path, err)
					}
				}
			}
			cols[i] = append(cols[i], v)
		}
	}
	if rows == 0 {
		return out, nil
	}
	out.cols = map[string][]float64{}
	for i, n := range wanted {
		if at[i] >= 0 {
			out.cols[n] = cols[i]
		}
	}
	return out, nil
}

// lines without quotes, split at the commas; a row is only good until the next one
func plainRows(text string) func() ([]string, error) {
	var row []string
	return func() ([]string, error) {
		for {
			if text == "" {
				return nil, io.EOF
			}
			line, rest, _ := strings.Cut(text, "\n")
			text = rest
			if line == "" {
				continue
			}
			row = row[:0]
			for {
				k := strings.IndexByte(line, ',')
				if k < 0 {
					break
				}
				row = append(row, line[:k])
				line = line[k+1:]
			}
			row = append(row, line)
			return row, nil
		}
	}
}

// like glob('*'): no hidden names
func globbed(dir string) []string {
	var out []string
	for _, n := range robotlog.Names(dir) {
		if !strings.HasPrefix(n, ".") {
			out = append(out, n)
		}
	}
	return out
}

type source struct {
	dir, prefix string
	auto        bool
	volts       float64 // match logs have no volts
}

func runs() ([]record, error) {
	var list []source
	for _, n := range globbed(logdirs.TurretAutotune()) {
		d := filepath.Join(logdirs.TurretAutotune(), n)
		if _, err := os.Stat(filepath.Join(d, "IGNORED")); err != nil {
			list = append(list, source{dir: d, auto: true})
		}
	}
	for _, n := range globbed(logdirs.TunerTeleOp()) {
		list = append(list, source{dir: filepath.Join(logdirs.TunerTeleOp(), n), prefix: "sht-"})
	}
	matches := filepath.Join(logdirs.Root(), "tuning-data", "match-logs")
	for _, n := range globbed(matches) {
		list = append(list, source{dir: filepath.Join(matches, n), prefix: "match-", volts: 12.6})
	}
	got := make([]*record, len(list))
	errs := make([]error, len(list))
	np.Parallel(len(list), func(i int) { got[i], errs[i] = load(list[i]) })
	var out []record
	for i := range list {
		if errs[i] != nil {
			return nil, errs[i]
		}
		switch {
		case got[i] == nil:
		case got[i].skipped != "":
			fmt.Println(got[i].skipped)
		default:
			out = append(out, *got[i])
		}
	}
	return out, nil
}

func load(s source) (*record, error) {
	file, wanted := "loop.csv", []string{"t", "tu_pos", "tu_power", "omega", "tu_volts_comp"}
	if s.auto {
		file, wanted = "samples.csv", []string{"t", "position", "left_volts", "right_volts", "volts", "omega"}
	}
	c, err := loadCSV(filepath.Join(s.dir, file), wanted...)
	if err != nil {
		return nil, err
	}
	r := &record{name: s.prefix + filepath.Base(s.dir)}
	if s.auto {
		if c.cols == nil {
			return nil, nil
		}
		volts := []string{"left_volts", "right_volts"}
		if _, ok := c.cols["left_volts"]; !ok {
			volts = []string{"volts", "volts"}
			// newer runs, maybe on another gearing: tick numbers don't mix
			if ticks := ticksPerDegree(s.dir); math.Abs(ticks/tpd-1) > 0.02 {
				r.skipped = np.Sprintf("skipped %s: %.2f ticks/deg, this fit is in %.2f", r.name, ticks, tpd)
				return r, nil
			}
		}
		v, err := c.need("t", "position", volts[0], volts[1])
		if err != nil {
			return nil, err
		}
		r.t, r.x = v[0], v[1]
		r.u = make([]float64, len(r.t))
		for i := range r.u {
			r.u[i] = 0.5 * (v[2][i] + v[3][i])
		}
		if r.omega = c.cols["omega"]; r.omega == nil {
			r.omega = make([]float64, len(r.t))
		}
		return r, nil
	}
	v, err := c.need("t", "tu_pos", "tu_power", "omega")
	if err != nil {
		return nil, err
	}
	r.t, r.x, r.omega = v[0], v[1], v[3]
	r.u = make([]float64, len(r.t))
	gain := []float64(nil)
	if s.volts == 0 {
		g, err := c.need("tu_volts_comp")
		if err != nil {
			return nil, err
		}
		gain = g[0]
	}
	for i := range r.u {
		m := s.volts
		if gain != nil {
			m = gain[i]
		}
		r.u[i] = v[2][i] * m
	}
	return r, nil
}

// from result.csv (name,value lines); the fit's own scale if it doesn't say
func ticksPerDegree(dir string) float64 {
	lines, err := logdirs.Lines(filepath.Join(dir, "result.csv"))
	if err != nil {
		return tpd
	}
	for _, l := range lines {
		if v, ok := strings.CutPrefix(l, "ticks_per_degree,"); ok {
			if f, err := robotlog.ParseFloat(v); err == nil && f > 0 {
				return f
			}
		}
	}
	return tpd
}
