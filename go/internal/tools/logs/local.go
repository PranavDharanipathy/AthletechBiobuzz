package logs

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"biobuzz/internal/logdirs"
)

func status(w io.Writer) error {
	r, err := device()
	if err != nil {
		return err
	}
	known, unknown, err := r.kinds()
	if err != nil {
		return err
	}
	for _, kind := range known {
		files, _, err := r.listing(kind)
		if err != nil {
			return err
		}
		ok := make([]bool, len(files))
		parallel(len(files), func(i int) { ok[i] = matches(files[i]) })
		here, size := 0, int64(0)
		for i, f := range files {
			size += f.size
			if ok[i] {
				here++
			}
		}
		fmt.Fprintf(w, "%-20s on robot %4d files %7.1f MB, already here %4d\n", kind, len(files), float64(size)/1e6, here)
	}
	if len(unknown) > 0 {
		fmt.Fprintln(w, "other folders on the robot: "+strings.Join(unknown, ", "))
	}
	fmt.Fprintln(w, "robot "+r.serial)
	return nil
}

var migrations = [][2]string{
	{"tuning-data/robot-logs", "RobotLog"}, {"tuning-data/sessions", "TunerTeleOp"}, {"tuning-data/turret-autotune", "TurretAutotune"},
	{"tuning-data/drive-autotune", "DriveAutotune"}, {"tuning-data/hypertuning", "ShooterHyperTuning"},
	{"tuning-data/flywheel-agent", "FlywheelAgent"}, {"tuning-data/hardware-monitor", "HardwareMonitor"}, {"temporal-logs", "TemporalLog"},
}

func migrate(w io.Writer) error {
	for _, m := range migrations {
		old, kind := m[0], m[1]
		src := filepath.Join(logdirs.Root(), filepath.FromSlash(old))
		if !logdirs.IsDir(src) {
			continue
		}
		dest := filepath.Join(logdirs.Logs(), kind)
		if err := os.MkdirAll(dest, 0o777); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		n := 0
		for _, e := range entries {
			target := filepath.Join(dest, e.Name())
			if _, err := os.Stat(target); err == nil {
				continue
			}
			if err := os.Rename(filepath.Join(src, e.Name()), target); err != nil {
				return err
			}
			n++
		}
		fmt.Fprintf(w, "%s -> logs/%s: %d moved\n", old, kind, n)
	}
	return compressAll(w)
}

func compressAll(w io.Writer) error {
	files, err := walk(logdirs.Logs())
	if err != nil {
		return err
	}
	type job struct {
		path          string
		before, after int64
		err           error
	}
	var jobs []*job
	for _, p := range files {
		if strings.HasSuffix(p, ".gz") || !logdirs.GzipNames[filepath.Base(p)] {
			continue
		}
		s, err := os.Stat(p)
		if err != nil {
			return err
		}
		if s.Size() > logdirs.GzipOver {
			jobs = append(jobs, &job{path: p, before: s.Size()})
		}
	}
	parallel(len(jobs), func(i int) {
		j := jobs[i]
		q, err := compress(j.path, "")
		if err != nil {
			j.err = err
			return
		}
		if s, err := os.Stat(q); err != nil {
			j.err = err
		} else {
			j.after = s.Size()
		}
	})
	var before, after int64
	for _, j := range jobs {
		if j.err != nil {
			return j.err
		}
		before += j.before
		after += j.after
	}
	fmt.Fprintf(w, "compressed %d files: %.0f MB -> %.0f MB (verified)\n", len(jobs), float64(before)/1e6, float64(after)/1e6)
	files, err = walk(logdirs.Logs())
	if err != nil {
		return err
	}
	var big []string
	for _, p := range files {
		s, err := os.Stat(p)
		if err != nil {
			return err
		}
		if s.Size() > 90e6 {
			big = append(big, rel(p))
		}
	}
	if len(big) > 0 {
		fmt.Fprintln(w, "over 90 MB (GitHub refuses 100 MB files): "+strings.Join(big, ", "))
	}
	return nil
}
