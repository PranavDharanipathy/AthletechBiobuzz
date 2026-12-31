package robotlogcmd

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/logdirs/pycompat"
)

func output(t *testing.T, args ...string) (string, error) {
	t.Helper()
	a, code := parser.Parse(args)
	if a == nil {
		t.Fatal("exit", code)
	}
	var b bytes.Buffer
	w := bufio.NewWriter(&b)
	err := dispatch(w, a)
	w.Flush()
	return b.String(), err
}

// testdata/*.txt is what tools/robot_log.py printed for testdata/run. summary.txt has the turret errors of one loop (120 deg/s x 34 ms more) and the last turn, 0.6 s before
// the log ends, left out of the overshoot since 2026-12-30
func TestSameAsPython(t *testing.T) {
	for name, args := range map[string][]string{
		"summary": {"summary"}, "events": {"events"}, "channels": {"channels"}, "meta": {"meta"}, "aim-marks": {"aim-marks"}, "interp": {"interp"},
		"meta-turret": {"meta", "TURRET"}, "csv": {"csv", "-c", "time.t,turret.error,pose.x,gamepad1.left_y"},
	} {
		want, err := logdirs.ReadText("testdata/" + name + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		got, err := output(t, append([]string{args[0], "testdata/run"}, args[1:]...)...)
		if err != nil || got != want {
			g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
			for i := range min(len(g), len(w)) {
				if g[i] != w[i] {
					t.Errorf("%s line %d\n got %s\nwant %s", name, i+1, g[i], w[i])
					break
				}
			}
			t.Errorf("%s: %d lines, want %d, %v", name, len(g), len(w), err)
		}
	}
}

func TestCSVFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a b.csv")
	if _, err := output(t, "csv", "testdata/run", "-c", "time.t,turret.error,pose.x,gamepad1.left_y", "-o", path); err != nil {
		t.Fatal(err)
	}
	got, _ := logdirs.ReadText(path)
	want, _ := logdirs.ReadText("testdata/csv.txt")
	if got != want {
		t.Error("file differs from stdout")
	}
	if _, err := output(t, "csv", "testdata/run", "-c", "nope"); err == nil {
		t.Error("a channel that isn't there")
	}
}

func TestBrokenRuns(t *testing.T) {
	dir := t.TempDir()
	put := func(run, name, text string) {
		os.MkdirAll(filepath.Join(dir, run), 0o777)
		if err := os.WriteFile(filepath.Join(dir, run, name), []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	const channels = "k\tgroup\tname\tunit\r\n0\ttime\tt\ts\r\n1\tpose\tx\tin\r\n2\tpose\ty\tin\r\n"
	const events = "t\tsource\twhat\tvalue\n1.5\ta\tb\t2\n"
	put("empty", "channels.tsv", channels)
	put("empty", "frames.bin", "1234567")
	put("cut", "channels.tsv", channels)
	put("cut", "frames.bin", strings.Repeat("\x00", 24*3+5))
	put("cut", "events.tsv", events+"2.")
	put("bad", "channels.tsv", channels)
	put("bad", "frames.bin", "")
	put("bad", "events.tsv", events+"oops\n")
	put("noframes", "channels.tsv", channels)
	put("noframes", "events.tsv", events)
	put("notarun", "x.txt", "")
	for _, c := range []struct{ run, cmd, has string }{
		{"empty", "summary", "empty: ?, 0 rows, 0 s, 3 channels\nstart: ?\n"},
		{"empty", "channels", "3 channels, 0 rows"},
		{"cut", "summary", "cut: ?, 3 rows, 0 s, 3 channels\nstart: ?\nevents: b x1\nPOSE: 0 relocalizations"},
		{"cut", "events", "   1.500  a        b 2\n"},
		{"noframes", "events", "   1.500  a        b 2\n"},
		{"empty", "aim-marks", "no aim marks"},
		{"empty", "interp", "no interpolation points"},
		{"bad", "summary", ""},
		{"noframes", "summary", ""},
		{"notarun", "events", ""},
		{"notarun", "summary", ""},
	} {
		got, err := output(t, c.cmd, filepath.Join(dir, c.run))
		if (err != nil) != (c.has == "") || !strings.Contains(got, c.has) {
			t.Errorf("%s %s: %q %v", c.cmd, c.run, got, err)
		}
	}
}

func TestRound3(t *testing.T) {
	for in, want := range map[float64]float64{2.0005: 2.001, 1.0005: 1.0, 2.6755: 2.675, 0.0015: 0.002, -0.0004: 0, 1e300: 1e300} {
		if got := round3(in); got != want {
			t.Errorf("round(%s, 3) = %s", pycompat.Repr(in), pycompat.Repr(got))
		}
	}
}
