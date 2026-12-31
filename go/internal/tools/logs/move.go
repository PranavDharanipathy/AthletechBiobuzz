package logs

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"biobuzz/internal/logdirs"
)

type moved struct {
	files         int
	bytes         int64
	bad, kept     []string
	active        []string
	removed       int
	unknownCopied []string
}

// a run folder; FlywheelAgent and HardwareMonitor have one folder more
func top(rel string) string {
	parts := strings.Split(rel, "/")
	n := 2
	if (parts[0] == "FlywheelAgent" || parts[0] == "HardwareMonitor") && len(parts) > 2 {
		n = 3
	}
	return strings.Join(parts[:min(n, len(parts))], "/")
}

func tail(s string, n int) string {
	r := []rune(s)
	return string(r[max(0, len(r)-n):])
}

func (r *robot) pull(item string) error {
	dest := filepath.Dir(filepath.Join(logdirs.Logs(), filepath.FromSlash(item)))
	if err := os.MkdirAll(dest, 0o777); err != nil {
		return err
	}
	res, err := r.run(1800*time.Second, "pull", logdirs.RobotData+"/"+item, dest)
	if err != nil {
		return err
	}
	if res.code != 0 {
		return fmt.Errorf("%s", tail(strings.TrimSpace(res.errOut), 120))
	}
	return nil
}

func (r *robot) moveItem(item string, group []*remoteFile, now int64, newest string, delete bool, m *moved) {
	for _, f := range group {
		//under 0 = 'from the future': the hub's clock was reset, not an OpMode running
		if age := now - f.mtime; f.dated && age >= 0 && age < activeSeconds {
			m.active = append(m.active, item)
			return
		}
	}
	ok := make([]bool, len(group))
	check := func() {
		parallel(len(group), func(i int) { ok[i] = matches(group[i]) })
	}
	check()
	if slices.Contains(ok, false) {
		if err := r.pull(item); err != nil {
			m.bad = append(m.bad, fmt.Sprintf("%s (pull: %s)", item, err))
			return
		}
		check()
	}
	problems := make([]error, len(group))
	parallel(len(group), func(i int) {
		if ok[i] {
			_, problems[i] = compress(localFile(group[i].rel), group[i].md5)
		}
	})
	all, keep := true, item == newest
	for i, f := range group {
		keep = keep || logdirs.KeepFiles[f.rel]
		switch {
		case !ok[i]:
			all = false
			m.bad = append(m.bad, f.rel+" (md5 differs)")
		case !f.dated:
			all = false
			m.bad = append(m.bad, f.rel+" (the robot gave no date for it)")
		case problems[i] != nil:
			all = false
			m.bad = append(m.bad, fmt.Sprintf("%s (compress: %s)", f.rel, problems[i]))
		default:
			m.files++
			m.bytes += f.size
		}
	}
	if !all {
		return
	}
	if keep {
		m.kept = append(m.kept, item)
		return
	}
	if delete {
		err := r.unchanged(item, group)
		if err == nil {
			var out string
			var code int
			out, code, err = r.shell("rm -r " + quote(logdirs.RobotData+"/"+item) + " 2>&1")
			if err == nil && code != 0 {
				err = fmt.Errorf("%s", tail(strings.TrimSpace(out), 120))
			}
		}
		if err != nil {
			m.bad = append(m.bad, fmt.Sprintf("%s (delete: %s)", item, err))
			return
		}
		m.removed++
	}
}

func (r *robot) moveAll(delete bool, m *moved) error {
	known, unknown, err := r.kinds()
	if err != nil {
		return err
	}
	for _, kind := range known {
		files, now, err := r.listing(kind)
		if err != nil {
			return err
		}
		items := map[string][]*remoteFile{}
		for _, f := range files {
			items[top(f.rel)] = append(items[top(f.rel)], f)
		}
		names := make([]string, 0, len(items))
		for k := range items {
			names = append(names, k)
		}
		sort.Strings(names)
		newest := ""
		if logdirs.KeepNewest[kind] {
			for _, k := range names {
				if p := strings.Split(k, "/"); len(p) == 2 && !strings.Contains(p[1], ".") {
					newest = k
				}
			}
		}
		for _, item := range names {
			r.moveItem(item, items[item], now, newest, delete, m)
		}
	}
	for _, name := range unknown {
		dest := filepath.Join(logdirs.Logs(), "_other")
		if err := os.MkdirAll(dest, 0o777); err != nil {
			return err
		}
		res, err := r.run(1800*time.Second, "pull", logdirs.RobotData+"/"+name, dest)
		if err != nil {
			return err
		}
		if res.code != 0 {
			m.bad = append(m.bad, fmt.Sprintf("%s (pull: %s)", name, tail(strings.TrimSpace(res.errOut), 120)))
			continue
		}
		m.unknownCopied = append(m.unknownCopied, name)
	}
	return nil
}

func move(w io.Writer, delete bool) (int, error) {
	r, err := device()
	if err != nil {
		return 1, err
	}
	fmt.Fprintf(w, "robot %s: moving logs into %s\n", r.serial, rel(logdirs.Logs()))
	m := &moved{}
	if err := r.moveAll(delete, m); err != nil {
		return 1, fmt.Errorf("NOT SAFE TO UNPLUG: %w", err)
	}
	fmt.Fprintf(w, "%d files, %.1f MB on the robot, now here and md5-verified\n", m.files, float64(m.bytes)/1e6)
	if delete {
		fmt.Fprintf(w, "deleted %d verified run folders from the robot\n", m.removed)
	}
	if len(m.kept) > 0 {
		fmt.Fprintln(w, "kept on the robot (it reads them back): "+strings.Join(m.kept, ", "))
	}
	if len(m.unknownCopied) > 0 {
		fmt.Fprintln(w, "copied, not deleted (not a known log folder): "+strings.Join(m.unknownCopied, ", ")+" -> logs/_other")
	}
	if len(m.active) > 0 {
		fmt.Fprintf(w, "NOT moved, written in the last %d s (an OpMode running?): %s\n", activeSeconds, strings.Join(m.active[:min(8, len(m.active))], ", "))
	}
	if len(m.bad) > 0 {
		fmt.Fprintf(w, "NOT SAFE TO UNPLUG: %d problems, nothing of theirs was deleted:\n", len(m.bad))
		for _, b := range m.bad[:min(20, len(m.bad))] {
			fmt.Fprintln(w, "  "+b)
		}
		return 1, nil
	}
	if len(m.active) == 0 {
		fmt.Fprintln(w, "ALL LOGS LOADED: every log on the robot is on this computer and verified. Safe to unplug.")
	} else {
		fmt.Fprintln(w, "Loaded and verified everything not being written. Stop the OpMode and run again before unplugging.")
	}
	return 0, nil
}
