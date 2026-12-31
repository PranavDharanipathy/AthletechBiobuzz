// Package robotlog reads the robot's recordings (TeamCode Utility/Recording): frames.bin (float64 rows), channels.tsv, events.tsv, meta.tsv.
package robotlog

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/logdirs/pycompat"
)

type Channel struct{ Name, Unit, What string }

type Event struct {
	T                   float64
	Source, What, Value string
}

type Run struct {
	Folder   string
	Channels []Channel
	Index    map[string]int // a repeated name: the last one wins
	Rows, N  int
	Data     []float64 // Rows*N, row by row
}

// Find takes a run folder, a run name (substring, newest match) or "last".
func Find(run string) (string, error) {
	if logdirs.IsDir(run) {
		return run, nil
	}
	local := logdirs.Runs()
	runs := Names(local)
	if run == "last" && len(runs) > 0 {
		return filepath.Join(local, runs[len(runs)-1]), nil
	}
	for i := len(runs) - 1; i >= 0; i-- {
		if strings.Contains(runs[i], run) {
			return filepath.Join(local, runs[i]), nil
		}
	}
	return "", fmt.Errorf("no run like %s in %s", PyRepr(run), local)
}

// PyRepr quotes a string like Python's %r (printable text).
func PyRepr(s string) string { return pycompat.PyRepr(s) }

// Names in a folder, sorted by bytes; nil if there is no folder.
func Names(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Name()
	}
	sort.Strings(out)
	return out
}

func Open(folder string) (*Run, error) {
	lines, err := logdirs.Lines(filepath.Join(folder, "channels.tsv"))
	if err != nil {
		return nil, err
	}
	r := &Run{Folder: folder, Index: map[string]int{}}
	for i := 1; i < len(lines); i++ {
		p := strings.Split(lines[i], "\t")
		if len(p) < 4 {
			return nil, fmt.Errorf("%s: channels.tsv line %d has %d fields", folder, i+1, len(p))
		}
		c := Channel{Name: p[1] + "." + p[2], Unit: p[3]}
		if len(p) > 4 {
			c.What = p[4]
		}
		r.Index[c.Name] = len(r.Channels)
		r.Channels = append(r.Channels, c)
	}
	raw, err := logdirs.ReadBytes(filepath.Join(folder, "frames.bin"))
	if err != nil {
		return nil, err
	}
	r.N = len(r.Channels)
	if r.N == 0 {
		return nil, fmt.Errorf("%s: no channels", folder)
	}
	r.Rows = len(raw) / 8 / r.N
	r.Data = make([]float64, r.Rows*r.N)
	for i := range r.Data {
		r.Data[i] = math.Float64frombits(binary.LittleEndian.Uint64(raw[i*8:]))
	}
	return r, nil
}

// OpenRun is Find then Open.
func OpenRun(run string) (*Run, error) {
	folder, err := Find(run)
	if err != nil {
		return nil, err
	}
	return Open(folder)
}

func (r *Run) Has(name string) bool {
	_, ok := r.Index[name]
	return ok
}

// Col copies one column; nil if the run has no such channel.
func (r *Run) Col(name string) []float64 {
	k, ok := r.Index[name]
	if !ok {
		return nil
	}
	out := make([]float64, r.Rows)
	for i := range out {
		out[i] = r.Data[i*r.N+k]
	}
	return out
}

// At is one value; NaN if the run has no such channel.
func (r *Run) At(name string, row int) float64 {
	k, ok := r.Index[name]
	if !ok {
		return math.NaN()
	}
	return r.Data[row*r.N+k]
}

// Events of events.tsv; none if the file isn't there.
func (r *Run) Events() ([]Event, error) {
	path := filepath.Join(r.Folder, "events.tsv")
	if !logdirs.IsFile(path) {
		return nil, nil
	}
	text, err := logdirs.ReadText(path)
	if err != nil || text == "" {
		return nil, err
	}
	whole := strings.HasSuffix(text, "\n")
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	var out []Event
	for i := 1; i < len(lines); i++ {
		p := strings.Split(lines[i], "\t")
		//the robot lost power while writing it
		cutOff := !whole && i == len(lines)-1
		if len(p) < 3 {
			if cutOff {
				break
			}
			return nil, fmt.Errorf("%s: line %d has %d fields", path, i+1, len(p))
		}
		t, err := ParseFloat(p[0])
		if err != nil && cutOff {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s: line %d: %w", path, i+1, err)
		}
		e := Event{T: t, Source: p[1], What: p[2]}
		if len(p) > 3 {
			e.Value = p[3]
		}
		out = append(out, e)
	}
	return out, nil
}

// ParseFloat is Python's float().
func ParseFloat(s string) (float64, error) { return pycompat.Float(s) }

// Meta keeps file order (a repeated key keeps its first place, last value), like the Python dict.
type Meta struct {
	Keys []string
	M    map[string]string
}

func (m *Meta) Get(key, def string) string {
	if v, ok := m.M[key]; ok {
		return v
	}
	return def
}

func (r *Run) Meta() (*Meta, error) {
	m := &Meta{M: map[string]string{}}
	path := filepath.Join(r.Folder, "meta.tsv")
	if !logdirs.IsFile(path) {
		return m, nil
	}
	lines, err := logdirs.Lines(path)
	if err != nil {
		return nil, err
	}
	for i := 1; i < len(lines); i++ {
		k, v, ok := strings.Cut(lines[i], "\t")
		if !ok {
			continue
		}
		if _, seen := m.M[k]; !seen {
			m.Keys = append(m.Keys, k)
		}
		m.M[k] = v
	}
	return m, nil
}

func Finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// Pct of the finite values: sorted[int(p*(n-1))], NaN if none.
func Pct(values []float64, p float64) float64 {
	v := make([]float64, 0, len(values))
	for _, x := range values {
		if Finite(x) {
			v = append(v, x)
		}
	}
	if len(v) == 0 {
		return math.NaN()
	}
	sort.Float64s(v)
	return v[min(len(v)-1, int(p*float64(len(v)-1)))]
}
