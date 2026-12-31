package tuningpull

import (
	"bytes"
	"compress/gzip"
	"crypto/md5"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// a robot in memory: files under /sdcard/FIRST/data
type fakeRobot struct {
	mu    sync.Mutex
	files map[string]string
	short bool // pulls lose the last byte
	dead  bool // pulls fail
	pulls []string
}

func (f *fakeRobot) adb(_ time.Duration, args ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch args[2] {
	case "shell":
		var b strings.Builder
		for _, command := range strings.Split(args[3], ";") {
			for name, text := range f.files {
				for _, glob := range strings.Fields(command) {
					if ok, _ := path.Match(glob, name); !ok {
						continue
					}
					if strings.HasPrefix(strings.TrimSpace(command), "md5sum") {
						fmt.Fprintf(&b, "%x  %s\r\n", md5.Sum([]byte(text)), name)
					} else {
						b.WriteString(name + " " + strconv.Itoa(len(text)) + "\r\n")
					}
				}
			}
		}
		return b.String(), nil
	case "pull":
		f.pulls = append(f.pulls, path.Base(args[3]))
		if f.dead {
			return "adb: error: device 'SECRET' offline", errors.New("exit status 1")
		}
		for name, text := range f.files {
			rel, ok := strings.CutPrefix(name, path.Dir(args[3])+"/")
			if !ok || !strings.HasPrefix(name, args[3]+"/") {
				continue
			}
			if f.short {
				text = text[:len(text)-1]
			}
			to := filepath.Join(args[4], filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				return "", err
			}
			if err := os.WriteFile(to, []byte(text), 0o644); err != nil {
				return "", err
			}
		}
		return "", nil
	}
	return "", errors.New("what?")
}

func (f *fakeRobot) pull(t *testing.T, logs string) string {
	t.Helper()
	f.pulls = nil
	p := &puller{adb: f.adb, logs: logs}
	out := strings.Join(p.from("SECRET"), "\n")
	if left, _ := filepath.Glob(filepath.Join(logs, ".pull-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	if strings.Contains(out, "SECRET") {
		t.Errorf("the serial is in the output: %s", out)
	}
	return out
}

func TestPull(t *testing.T) {
	logs := filepath.Join(t.TempDir(), "logs")
	f := &fakeRobot{files: map[string]string{
		robotData + "TurretAutotune/20280101-000000/result.csv":             "status,done",
		robotData + "TurretAutotune/20280101-000000/extra/trace.csv":        "1,2,3",
		robotData + "TurretAutotune/notarun/result.csv":                     "x",
		robotData + "FlywheelAgent/agent/20280101-000001/result.properties": "valid=false",
		robotData + "RobotLog/20280101-000002-RedTeleOp/frames.bin":         "0123456789",
		robotData + "RobotLog/20280101-000002-RedTeleOp/meta.tsv":           "k\tv",
		robotData + "RobotLog/20280101-000003-RedTeleOp/meta.tsv":           "no frames",
	}}
	read := func(name string) string {
		b, _ := os.ReadFile(filepath.Join(logs, filepath.FromSlash(name)))
		return string(b)
	}
	want := func(n int, why string) {
		t.Helper()
		if len(f.pulls) != n {
			t.Errorf("%s: pulled %v", why, f.pulls)
		}
	}
	const redRun = "RobotLog/20280101-000002-RedTeleOp/"

	f.short = true
	if out := f.pull(t, logs); !strings.Contains(out, "couldn't pull 20280101-000000 (only 10 of 11 bytes") || read("TurretAutotune/20280101-000000/result.csv") != "" {
		t.Errorf("a cut-off pull got in: %s", out)
	}
	f.short = false
	out := f.pull(t, logs)
	want(3, "first time")
	if !strings.Contains(out, "tuning: pulled 1 new from /sdcard/FIRST/data/RobotLog") || !strings.Contains(out, "tuning: nothing in /sdcard/FIRST/data/DriveAutotune") {
		t.Error(out)
	}
	if read("TurretAutotune/20280101-000000/extra/trace.csv") != "1,2,3" || read(redRun+"meta.tsv") != "k\tv" {
		t.Error("files missing")
	}
	f.pull(t, logs)
	want(0, "all here")

	f.files[robotData+"FlywheelAgent/agent/20280101-000001/result.properties"] = "valid=true"
	f.pull(t, logs)
	want(1, "rewritten on the robot")
	if read("FlywheelAgent/agent/20280101-000001/result.properties") != "valid=true" {
		t.Error("the rewritten result didn't replace the old one")
	}
	//Shot Cam's page saves the next table over the last one: other speeds, not a byte longer
	f.files[robotData+"FlywheelAgent/agent/20280101-000001/result.properties"] = "valid=TRUE"
	f.pull(t, logs)
	want(1, "rewritten, as long as before")
	f.pull(t, logs)
	want(0, "the same again")
	if read("FlywheelAgent/agent/20280101-000001/result.properties") != "valid=TRUE" {
		t.Error("a new table as long as the old one was never pulled")
	}

	frames := filepath.Join(logs, "RobotLog", "20280101-000002-RedTeleOp", "frames.bin")
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	w.Write([]byte("0123456789"))
	w.Close()
	os.WriteFile(frames+".gz", gz.Bytes(), 0o644)
	os.Remove(frames)
	f.pull(t, logs)
	want(0, "gzipped here")

	os.WriteFile(filepath.Join(filepath.Dir(frames), "IGNORED"), nil, 0o644)
	os.WriteFile(frames, []byte("0123"), 0o644)
	f.pull(t, logs)
	want(1, "cut off here")
	if _, err := os.Stat(filepath.Join(filepath.Dir(frames), "IGNORED")); err != nil || read(redRun+"frames.bin") != "0123456789" {
		t.Error("the run wasn't completed in place")
	}

	f.dead = true
	f.files[robotData+"DriveAutotune/20280101-000009/result.csv"] = "x"
	if out := f.pull(t, logs); !strings.Contains(out, "couldn't pull 20280101-000009 (exit status 1: adb: error: device 'robot' offline)") {
		t.Error(out)
	}
}
