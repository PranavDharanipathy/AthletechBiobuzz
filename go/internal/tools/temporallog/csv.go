package temporallog

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"biobuzz/internal/logdirs/pycompat"
)

func field(s string) string {
	if !strings.ContainsAny(s, ",\"\r\n") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// %.6f; the exact way only when it's too close to call
func appendTime(b []byte, t float64) []byte {
	us := math.Abs(t) * 1e6
	n := math.Floor(us)
	part := us - n
	if !(us < 1e12) || math.Abs(part-0.5) < 1e-3 {
		return strconv.AppendFloat(b, t, 'f', 6, 64)
	}
	if part > 0.5 {
		n++
	}
	if math.Signbit(t) {
		b = append(b, '-')
	}
	v := uint64(n)
	b = strconv.AppendUint(b, v/1e6, 10)
	b = append(b, '.')
	at := len(b)
	b = append(b, "000000"...)
	for i, r := at+5, v%1e6; r > 0; i, r = i-1, r/10 {
		b[i] = byte('0' + r%10)
	}
	return b
}

type column struct {
	names      string // ,kind,name,
	labels     map[int]string
	isIO, loop bool
}

// csv ends lines with \r\n everywhere (the python doubled the \r on stdout)
func writeCSV(w *bufio.Writer, keys *Keys, rows []Record, f filter, path string) error {
	infos := f.infos(keys, rows)
	cols := &byKey[column]{}
	for _, r := range rows {
		if cols.get(r.Key) != nil {
			continue
		}
		in := infos.get(r.Key)
		c := &column{names: "," + field(in.kind) + "," + field(in.name) + ",", labels: map[int]string{},
			isIO: in.kind == "read" || in.kind == "write", loop: in.kind == "loop"}
		for v, l := range in.labels {
			c.labels[v] = field(l)
		}
		cols.put(r.Key, c)
	}
	lines := func(b []byte, from, to int) []byte {
		for _, r := range rows[from:to] {
			if !infos.get(r.Key).ok || !f.inTime(r.T) {
				continue
			}
			c := cols.get(r.Key)
			b = append(appendTime(b, r.T), c.names...)
			b = append(appendValue(b, r.Value), ',')
			b = append(append(b, label(c.labels, r.Value)...), ',')
			switch {
			case c.isIO:
				b = strconv.AppendInt(b, int64(r.Aux&(flagBit-1)), 10)
				if r.Aux&flagBit != 0 {
					b = append(b, ",1"...)
				} else {
					b = append(b, ",0"...)
				}
			case c.loop:
				b = strconv.AppendInt(append(b, ','), int64(r.Aux), 10)
			default:
				b = append(b, ',')
			}
			b = append(b, '\r', '\n')
		}
		return b
	}

	var out io.Writer = w
	var file *os.File
	if path != "" {
		var err error
		if file, err = os.Create(path); err != nil {
			return err
		}
		defer file.Close()
		out = file
	}
	if _, err := io.WriteString(out, "t_s,kind,name,value,label,duration_us,flag\r\n"); err != nil {
		return err
	}
	if err := pycompat.InOrder(out, len(rows), 1<<14, lines); err != nil {
		return err
	}
	if file != nil {
		if err := file.Close(); err != nil {
			return err
		}
		fmt.Fprintln(w, "wrote", path)
	}
	return nil
}

func decisions(w *bufio.Writer, keys *Keys, rows []Record, f filter) {
	infos := f.infos(keys, rows)
	seen := map[string]bool{}
	var b []byte
	for _, r := range rows {
		in := infos.get(r.Key)
		if !in.ok || in.kind != "phase" && len(in.labels) == 0 || !f.inTime(r.T) {
			continue
		}
		if in.kind == "phase" {
			fmt.Fprintf(w, "%10.3f s  == %s\n", r.T, in.name)
			continue
		}
		if !seen[in.name] {
			seen[in.name] = true
			continue
		}
		b = append(b[:0], label(in.labels, r.Value)...)
		if len(b) == 0 {
			b = appendValue(b, r.Value)
		}
		fmt.Fprintf(w, "%10.3f s  %s -> %s\n", r.T, in.name, b)
	}
}
