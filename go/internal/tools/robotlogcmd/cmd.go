// Package robotlogcmd is `bb robotlog` (was tools/robot_log.py).
package robotlogcmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"biobuzz/internal/cli"
	"biobuzz/internal/logdirs"
	"biobuzz/internal/logdirs/pycompat"
	"biobuzz/internal/proc"
	"biobuzz/internal/robotlog"
)

func init() {
	cli.Register("robotlog", "read the robot's recordings: pull, list, channels, events, meta, csv, summary", Run)
}

func Run(args []string) int {
	a, code := parser.Parse(args)
	if a == nil {
		return code
	}
	out := bufio.NewWriterSize(os.Stdout, 1<<16)
	err := dispatch(out, a)
	if e := out.Flush(); err == nil {
		err = e
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func dispatch(w *bufio.Writer, a *pycompat.Args) error {
	switch a.Cmd {
	case "pull":
		return pull(w)
	case "list":
		list(w)
		return nil
	}
	folder, err := robotlog.Find(a.Str("run"))
	if err != nil {
		return err
	}
	//these two don't need the frames
	if a.Cmd == "events" || a.Cmd == "meta" {
		if _, err := os.Stat(filepath.Join(folder, "channels.tsv")); err != nil {
			return err
		}
		run := &robotlog.Run{Folder: folder}
		if a.Cmd == "events" {
			return events(w, run)
		}
		return meta(w, run, a.Str("filter"))
	}
	run, err := robotlog.Open(folder)
	if err != nil {
		return err
	}
	switch a.Cmd {
	case "channels":
		for _, c := range run.Channels {
			fmt.Fprintf(w, "%-34s %-10s %s\n", c.Name, c.Unit, c.What)
		}
		fmt.Fprintf(w, "%d channels, %d rows\n", run.N, run.Rows)
		return nil
	case "csv":
		return csv(w, run, a)
	case "summary":
		return summary(w, run)
	case "aim-marks":
		return aimMarks(w, run)
	case "interp":
		return interp(w, run)
	}
	return errors.New("no such command " + a.Cmd)
}

const remote = logdirs.RobotData + "/RobotLog"

func pull(w *bufio.Writer) error {
	local := logdirs.Runs()
	if err := os.MkdirAll(local, 0o777); err != nil {
		return err
	}
	var stderr strings.Builder
	ls := proc.Command(logdirs.ADB(), "shell", "ls", remote)
	ls.Stderr = &stderr
	out, err := ls.Output()
	if err != nil {
		return fmt.Errorf("adb: %s", strings.TrimSpace(logdirs.Universal(stderr.String())))
	}
	failed := 0
	for _, name := range strings.Fields(string(out)) {
		if logdirs.IsFile(filepath.Join(local, name, "meta.tsv")) {
			size := logdirs.Size(filepath.Join(local, name, "frames.bin"))
			r, _ := proc.Command(logdirs.ADB(), "shell", "stat", "-c", "%s", remote+"/"+name+"/frames.bin").Output()
			n, err := strconv.ParseInt(strings.TrimSpace(string(r)), 10, 64)
			if err == nil && n == size {
				continue
			}
		}
		//the python said "pulled" even when adb failed
		if msg, err := proc.Command(logdirs.ADB(), "pull", remote+"/"+name, local).CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "adb pull %s failed: %s\n", name, strings.TrimSpace(logdirs.Universal(string(msg))))
			failed++
			continue
		}
		fmt.Fprintln(w, "pulled", name)
		w.Flush()
	}
	if failed > 0 {
		return fmt.Errorf("%d runs failed to pull", failed)
	}
	return nil
}

func list(w io.Writer) {
	local := logdirs.Runs()
	for _, r := range robotlog.Names(local) {
		path := filepath.Join(local, r, "frames.bin")
		if !logdirs.IsFile(path) {
			path += ".gz"
		}
		size := ""
		if s, err := os.Stat(path); err == nil && s.Mode().IsRegular() {
			size = fmt.Sprintf("%.1f MB", float64(s.Size())/1e6)
		}
		fmt.Fprintln(w, r, size)
	}
}

func events(w io.Writer, run *robotlog.Run) error {
	ev, err := run.Events()
	for _, e := range ev {
		v := e.Value
		if v == "NaN" {
			v = ""
		}
		fmt.Fprintf(w, "%8.3f  %-8s %s %s\n", pycompat.F(e.T), e.Source, e.What, v)
	}
	return err
}

func meta(w io.Writer, run *robotlog.Run, filter string) error {
	m, err := run.Meta()
	if err != nil {
		return err
	}
	filter = strings.ToLower(filter)
	for _, k := range m.Keys {
		if filter == "" || strings.Contains(strings.ToLower(k), filter) {
			fmt.Fprintf(w, "%s = %s\n", k, m.M[k])
		}
	}
	return nil
}

func csv(w *bufio.Writer, run *robotlog.Run, a *pycompat.Args) error {
	var names []string
	if c := a.Str("c"); c != "" {
		names = strings.Split(c, ",")
	} else {
		for _, c := range run.Channels {
			names = append(names, c.Name)
		}
	}
	cols := make([]int, len(names))
	for i, n := range names {
		k, ok := run.Index[n]
		if !ok {
			return fmt.Errorf("no channel %s in this run (channels RUN lists them)", robotlog.PyRepr(n))
		}
		cols[i] = k
	}
	var out io.Writer = w
	path, eol := a.Str("o"), "\n"
	var file *os.File
	if path != "" {
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		file, out = f, f
		if runtime.GOOS == "windows" {
			eol = "\r\n"
		}
	}
	if _, err := io.WriteString(out, strings.Join(names, ",")+eol); err != nil {
		return err
	}
	err := pycompat.InOrder(out, run.Rows, 256, func(b []byte, from, to int) []byte {
		for i := from; i < to; i++ {
			row := run.Data[i*run.N : (i+1)*run.N]
			for j, k := range cols {
				if j > 0 {
					b = append(b, ',')
				}
				b = pycompat.AppendRepr(b, row[k])
			}
			b = append(b, eol...)
		}
		return b
	})
	if err != nil {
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
