package logs

import (
	"bytes"
	"crypto/md5"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"biobuzz/internal/logdirs"
)

// this test binary, copied to <sdk>/platform-tools/adb, is a pretend robot: FAKE_ROBOT is its /sdcard/FIRST/data, FAKE_TROUBLE what goes wrong

func TestMain(m *testing.M) {
	if root := os.Getenv("FAKE_ROBOT"); root != "" {
		os.Exit(fakeADB(root, os.Args[1:]))
	}
	//repo.Root is read once per process, so every test shares one tree (and one adb: Windows checks each new exe)
	root, err := os.MkdirTemp("", "logs-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("BB_ROOT", root)
	os.Setenv("ANDROID_HOME", filepath.Join(root, "sdk"))
	name := "adb"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	tools := filepath.Join(root, "sdk", "platform-tools")
	os.MkdirAll(tools, 0o777)
	self, err := os.Executable()
	if err != nil {
		panic(err)
	}
	exe, err := os.ReadFile(self)
	if err == nil {
		err = os.WriteFile(filepath.Join(tools, name), exe, 0o777)
	}
	if err != nil {
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(root)
	os.Exit(code)
}

func trouble(name string) (string, bool) {
	k, v, _ := strings.Cut(os.Getenv("FAKE_TROUBLE"), "=")
	return v, k == name
}

func fakeADB(root string, a []string) int {
	if a[0] == "-s" {
		a = a[2:]
	}
	if f, err := os.OpenFile(root+".log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o666); err == nil {
		fmt.Fprintln(f, strings.Join(a, " "))
		f.Close()
	}
	local := func(p string) string { return filepath.Join(root, strings.TrimPrefix(p, logdirs.RobotData)) }
	switch a[0] {
	case "devices":
		fmt.Print("List of devices attached\nFAKE1\tdevice\n\n")
	case "pull":
		if v, ok := trouble("nopull"); ok && strings.Contains(a[1], v) {
			fmt.Fprintln(os.Stderr, "adb: error: failed to copy")
			return 1
		}
		if err := fakePull(local(a[1]), a[2]); err != nil {
			fmt.Fprintln(os.Stderr, "adb: error:", err)
			return 1
		}
		if v, ok := trouble("writes"); ok && strings.Contains(a[1], v) {
			os.WriteFile(filepath.Join(local(a[1]), "late.tsv"), []byte("more"), 0o666)
		}
	case "shell":
		cmd, ok := strings.CutSuffix(a[1], "; echo bb-end:$?")
		if !ok {
			return 3
		}
		if v, ok := trouble("drop"); ok && strings.Contains(cmd, v) {
			//half an answer and a happy exit
			fmt.Println("d41d8cd98f00b204e9800998ecf8427e  RobotLog/half")
			return 0
		}
		fmt.Printf("bb-end:%d\n", fakeShell(root, local, cmd))
	}
	return 0
}

func fakePull(from, dir string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		r, _ := filepath.Rel(filepath.Dir(from), p)
		to := filepath.Join(dir, r)
		if d.IsDir() {
			return os.MkdirAll(to, 0o777)
		}
		b, err := os.ReadFile(p)
		if v, ok := trouble("corrupt"); ok && strings.Contains(p, v) {
			b = append(b, 'x')
		}
		if err != nil {
			return err
		}
		return os.WriteFile(to, b, 0o666)
	})
}

var findArg = regexp.MustCompile(`find '?([^']+?)'? -type f`)

func fakeShell(root string, local func(string) string, c string) int {
	unquote := func(s string) string { return strings.ReplaceAll(s, "\x00", "'") }
	c = strings.ReplaceAll(c, `'\''`, "\x00")
	switch {
	case c == "date +%s":
		if _, ok := trouble("noclock"); !ok {
			fmt.Println(time.Now().Unix())
		}
	case strings.HasPrefix(c, "ls "):
		e, err := os.ReadDir(root)
		if err != nil {
			return 1
		}
		for _, x := range e {
			fmt.Println(x.Name())
		}
	case strings.HasPrefix(c, "cd "):
		filepath.WalkDir(local("/"+unquote(findArg.FindStringSubmatch(c)[1])), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			r, _ := filepath.Rel(root, p)
			r = filepath.ToSlash(r)
			if strings.Contains(c, "md5sum") {
				if v, ok := trouble("nomd5"); !ok || !strings.Contains(r, v) {
					b, _ := os.ReadFile(p)
					fmt.Printf("%x  %s\n", md5.Sum(b), r)
				}
			} else if v, ok := trouble("nodate"); !ok || !strings.Contains(r, v) {
				s, _ := d.Info()
				fmt.Printf("%d %d %s\n", s.ModTime().Unix(), s.Size(), r)
			}
			return nil
		})
	case strings.HasPrefix(c, "rm -r '"):
		if _, ok := trouble("keeps"); ok {
			fmt.Println("rm: Read-only file system")
			return 1
		}
		if os.RemoveAll(local(unquote(strings.TrimSuffix(c[len("rm -r '"):], "' 2>&1")))) != nil {
			return 1
		}
	default:
		return 127
	}
	return 0
}

type world struct {
	t     *testing.T
	robot string
	big   []byte
}

func newWorld(t *testing.T, troubles string) *world {
	if !strings.Contains(logdirs.Logs(), "logs-test") {
		t.Fatal("this would write to the real logs/")
	}
	if err := os.RemoveAll(logdirs.Logs()); err != nil {
		t.Fatal(err)
	}
	w := &world{t, filepath.Join(t.TempDir(), "robot"), bytes.Repeat([]byte("0123456789abcdef"), 100000)}
	t.Setenv("FAKE_ROBOT", w.robot)
	t.Setenv("FAKE_TROUBLE", troubles)
	old := time.Now().Add(-time.Hour)
	w.put("RobotLog/1-Red/frames.bin", w.big, old)
	w.put("RobotLog/1-Red/meta.tsv", []byte("k\tv\n"), old)
	w.put("My Stuff/a.txt", []byte("s"), old)
	if troubles != "" {
		return w
	}
	w.put("RobotLog/2 it's a/meta.tsv", []byte("x"), old)
	w.put("RobotLog/3-Running/frames.bin", []byte("live"), time.Now().Add(-5*time.Second))
	w.put("RobotLog/4-Future/frames.bin", []byte("clock was reset"), time.Now().Add(99999*time.Second))
	w.put("ShooterHyperTuning/1/gains.csv", []byte("a"), old)
	w.put("ShooterHyperTuning/2/gains.csv", []byte("b"), old)
	w.put("ShooterHyperTuning/notes.txt", []byte("n"), old)
	w.put("FlywheelAgent/latest-wheel.properties", []byte("w"), old)
	w.put("HardwareMonitor/sessions/1/motors.csv", w.big, old)
	return w
}

func (w *world) put(rel string, b []byte, when time.Time) {
	p := filepath.Join(w.robot, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(p), 0o777)
	if err := os.WriteFile(p, b, 0o666); err != nil {
		w.t.Fatal(err)
	}
	os.Chtimes(p, when, when)
}

func (w *world) onRobot() string {
	var out []string
	filepath.WalkDir(w.robot, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			r, _ := filepath.Rel(w.robot, p)
			out = append(out, filepath.ToSlash(r))
		}
		return nil
	})
	return strings.Join(out, "|")
}

func (w *world) logs(args ...string) (string, int) {
	//still being written
	if live := filepath.Join(w.robot, "RobotLog", "3-Running", "frames.bin"); logdirs.IsFile(live) {
		os.Chtimes(live, time.Now(), time.Now())
	}
	var out, errOut bytes.Buffer
	code := Run(args, &out, &errOut)
	return out.String() + errOut.String(), code
}

func (w *world) has(text string, want ...string) {
	w.t.Helper()
	for _, s := range want {
		if !strings.Contains(text, s) {
			w.t.Errorf("no %q in:\n%s", s, text)
		}
	}
}

func TestMove(t *testing.T) {
	w := newWorld(t, "")
	before := w.onRobot()
	out, code := w.logs("copy")
	if code != 0 || w.onRobot() != before {
		t.Fatal(code, out)
	}
	w.has(out, "9 files, 3.2 MB", "kept on the robot (it reads them back): FlywheelAgent/latest-wheel.properties, ShooterHyperTuning/2\n", "NOT moved, written in the last 60 s (an OpMode running?): RobotLog/3-Running\n",
		"copied, not deleted (not a known log folder): My Stuff -> logs/_other", "Stop the OpMode and run again")
	if out, _ := w.logs("status"); !strings.Contains(out, "RobotLog             on robot    5 files     1.6 MB, already here    4\n") {
		t.Error(out)
	}
	out, code = w.logs("move")
	if code != 0 {
		t.Fatal(code, out)
	}
	w.has(out, "deleted 6 verified run folders")
	if got := w.onRobot(); got != "FlywheelAgent/latest-wheel.properties|My Stuff/a.txt|RobotLog/3-Running/frames.bin|ShooterHyperTuning/2/gains.csv" {
		t.Error(got)
	}
	b, err := logdirs.ReadBytes(filepath.Join(logdirs.Runs(), "1-Red", "frames.bin"))
	if err != nil || !bytes.Equal(b, w.big) || logdirs.IsFile(filepath.Join(logdirs.Runs(), "1-Red", "frames.bin")) {
		t.Error("frames.bin should be here as .gz only", err)
	}
	//the second pass found everything already here
	log, _ := os.ReadFile(w.robot + ".log")
	if n := strings.Count(string(log), "pull "+logdirs.RobotData+"/RobotLog/1-Red "); n != 1 {
		t.Errorf("pulled %d times", n)
	}
}

// whatever goes wrong: not "safe", exit 1, and nothing unverified leaves the robot
func TestTroubleKeepsLogs(t *testing.T) {
	const red = "RobotLog/1-Red/frames.bin|RobotLog/1-Red/meta.tsv"
	for _, c := range []struct{ trouble, says, stays string }{
		{"corrupt=1-Red", "RobotLog/1-Red/frames.bin (md5 differs)", red},
		{"nopull=1-Red", "RobotLog/1-Red (pull: adb: error: failed to copy)", red},
		{"nomd5=1-Red/meta", "RobotLog/1-Red/meta.tsv (md5 differs)", red},
		{"nodate=1-Red/meta", "RobotLog/1-Red/meta.tsv (the robot gave no date for it)", red},
		{"writes=1-Red", "RobotLog/1-Red (delete: RobotLog/1-Red/late.tsv was written meanwhile)", "RobotLog/1-Red/late.tsv"},
		{"keeps", "(delete: rm: Read-only file system)", red},
		{"nopull=My Stuff", "My Stuff (pull: adb: error: failed to copy)", "My Stuff/a.txt"},
		{"drop=ls ", "the robot stopped answering", red},
		{"drop=md5sum", "the robot stopped answering", red},
		{"drop=stat", "the robot stopped answering", red},
		{"drop=rm ", "the robot stopped answering", red},
		{"noclock", "robot clock", red},
	} {
		t.Run(c.trouble, func(t *testing.T) {
			w := newWorld(t, c.trouble)
			out, code := w.logs("move")
			if code != 1 || strings.Contains(out, "Safe to unplug") {
				t.Errorf("exit %d", code)
			}
			w.has(out, "NOT SAFE TO UNPLUG", c.says)
			if got := w.onRobot(); !strings.Contains(got, c.stays) {
				t.Error("gone from the robot: " + got)
			}
		})
	}
}

func TestMigrateAndCompress(t *testing.T) {
	w := newWorld(t, "")
	old := filepath.Join(logdirs.Root(), "tuning-data", "robot-logs", "r1")
	os.MkdirAll(old, 0o777)
	os.WriteFile(filepath.Join(old, "frames.bin"), w.big, 0o666)
	out, code := w.logs("migrate")
	if code != 0 || out != "tuning-data/robot-logs -> logs/RobotLog: 1 moved\ncompressed 1 files: 2 MB -> 0 MB (verified)\n" {
		t.Error(code, out)
	}
	if out, _ = w.logs("compress"); out != "compressed 0 files: 0 MB -> 0 MB (verified)\n" {
		t.Error(out)
	}
	files, err := walk(logdirs.Logs())
	if err != nil || !slices.Equal(files, []string{filepath.Join(logdirs.Runs(), "r1", "frames.bin.gz")}) {
		t.Error(files, err)
	}
}

func TestUsage(t *testing.T) {
	newWorld(t, "")
	var out, errOut bytes.Buffer
	if code := Run([]string{"bogus"}, &out, &errOut); code != 1 || out.Len() > 0 || !strings.HasPrefix(errOut.String(), "Move every log") {
		t.Error(code, out.String(), errOut.String())
	}
}
