// Package temporallog is `bb temporal` (was tools/temporal_log.py).
package temporallog

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"biobuzz/internal/cli"
	"biobuzz/internal/logdirs"
	"biobuzz/internal/logdirs/pycompat"
	"biobuzz/internal/proc"
)

const remote = logdirs.RobotData + "/TemporalLog"

func init() {
	cli.Register("temporal", "read Temporal Log sessions: pull, csv, decisions, summary, keys", Run)
}

func Run(args []string) int {
	a, code := parser.Parse(args)
	if a == nil {
		return code
	}
	w := bufio.NewWriterSize(os.Stdout, 1<<16)
	err := dispatch(w, a)
	if e := w.Flush(); err == nil {
		err = e
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

type filter struct {
	rx     *regexp.Regexp
	kinds  map[string]bool
	t0, t1 *float64
}

func newFilter(a *pycompat.Args) (filter, error) {
	var f filter
	var err error
	if g := a.Str("grep"); g != "" {
		if f.rx, err = regexp.Compile(g); err != nil {
			return f, fmt.Errorf("--grep: %w", err)
		}
	}
	if k := a.Str("kinds"); k != "" {
		f.kinds = map[string]bool{}
		for _, s := range strings.Split(k, ",") {
			f.kinds[s] = true
		}
	}
	for _, p := range []struct {
		name string
		to   **float64
	}{{"from", &f.t0}, {"to", &f.t1}} {
		if s, ok := a.Get(p.name); ok {
			v, err := pycompat.Float(s)
			if err != nil {
				return f, err
			}
			*p.to = &v
		}
	}
	return f, nil
}

type info struct {
	ok         bool
	kind, name string
	labels     map[int]string
}

// what the filter says about every key in the rows, once, so the regex isn't run on every record
func (f filter) infos(keys *Keys, rows []Record) *byKey[info] {
	m := &byKey[info]{}
	for i := range rows {
		id := rows[i].Key
		if m.get(id) != nil {
			continue
		}
		in := &info{kind: keys.kind(id), name: keys.name(id)}
		if k := keys.ByID[int(id)]; k != nil {
			in.labels = k.Labels
		}
		in.ok = (f.kinds == nil || f.kinds[in.kind]) && (f.rx == nil || f.rx.MatchString(in.name))
		m.put(id, in)
	}
	return m
}

func (f filter) inTime(t float64) bool {
	return !(f.t0 != nil && t < *f.t0 || f.t1 != nil && t > *f.t1)
}

func dispatch(w *bufio.Writer, a *pycompat.Args) error {
	if a.Cmd == "pull" {
		return pull(w)
	}
	session, err := Resolve(a.Str("session"))
	if err != nil {
		return err
	}
	keys, err := LoadKeys(session)
	if err != nil {
		return err
	}
	f, err := newFilter(a)
	if err != nil {
		return err
	}
	if a.Cmd == "keys" {
		listKeys(w, keys, f.rx)
		return nil
	}
	rows, err := Records(session)
	if err != nil {
		return err
	}
	switch a.Cmd {
	case "csv":
		return writeCSV(w, keys, rows, f, a.Str("out"))
	case "decisions":
		f.kinds = map[string]bool{"var": true, "phase": true}
		decisions(w, keys, rows, f)
		return nil
	}
	return summary(w, session, keys, rows)
}

func pull(w *bufio.Writer) error {
	local := logdirs.Temporal()
	if err := os.MkdirAll(local, 0o777); err != nil {
		return err
	}
	var stderr strings.Builder
	ls := proc.Command(logdirs.ADB(), "shell", "ls", remote)
	ls.Stderr = &stderr
	out, err := ls.Output()
	if err != nil {
		return fmt.Errorf("adb couldn't list %s: %s", remote, strings.TrimSpace(logdirs.Universal(stderr.String())))
	}
	failed := 0
	for _, name := range strings.Fields(string(out)) {
		if logdirs.Exists(filepath.Join(local, name, "events.bin")) {
			continue
		}
		fmt.Fprintln(w, "pulling", name)
		w.Flush()
		c := proc.Command(logdirs.ADB(), "pull", remote+"/"+name, filepath.Join(local, name))
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if c.Run() != nil {
			failed++
			//half a file would count as here and never be pulled again
			half := filepath.Join(local, name, "events.bin")
			if logdirs.IsFile(half) {
				if err := os.Rename(half, half+".partial"); err != nil {
					return err
				}
			}
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d sessions failed to pull", failed)
	}
	return nil
}

type count struct {
	name string
	n    int
}

func listKeys(w *bufio.Writer, keys *Keys, rx *regexp.Regexp) {
	sorted := slices.Clone(keys.Order)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	for _, k := range sorted {
		if rx != nil && !rx.MatchString(k.Name) {
			continue
		}
		extra := ""
		if len(k.Labels) > 0 {
			var ids []int
			for id := range k.Labels {
				ids = append(ids, id)
			}
			sort.Ints(ids)
			parts := make([]string, len(ids))
			for i, id := range ids {
				parts[i] = fmt.Sprintf("%d=%s", id, k.Labels[id])
			}
			extra = "  {" + strings.Join(parts, ", ") + "}"
		}
		fmt.Fprintf(w, "%6d  %-6s %s%s\n", k.ID, k.Kind, k.Name, extra)
	}
}
