package temporallog

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"biobuzz/internal/logdirs"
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
	return logdirs.Universal(b.String()), err
}

// testdata/*.txt is what tools/temporal_log.py printed for testdata/session
func TestSameAsPython(t *testing.T) {
	const s = "testdata/session"
	for name, args := range map[string][]string{
		"summary": {"summary", s}, "keys": {"keys", s}, "keys-grep": {"keys", s, "--grep", `^t.*\.(on|power)$`}, "decisions": {"decisions", s},
		"decisions-part": {"decisions", s, "--grep=route", "--from", "0.2", "--to", ".9"}, "csv": {"csv", s},
		"csv-part": {"csv", s, "--kinds", "loop,read", "--from=0.4", "--to=0.6"},
	} {
		want, err := logdirs.ReadText("testdata/" + name + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		got, err := output(t, args...)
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

func TestFilesAndErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a b.csv")
	if out, err := output(t, "csv", "testdata/session", "--out", path); err != nil || out != "wrote "+path+"\n" {
		t.Fatal(out, err)
	}
	raw, _ := os.ReadFile(path)
	want, _ := logdirs.ReadText("testdata/csv.txt")
	if logdirs.Universal(string(raw)) != want || bytes.Count(raw, []byte("\r\n")) != strings.Count(want, "\n") {
		t.Error("the csv file differs from stdout")
	}
	empty := filepath.Join(dir, "empty")
	os.MkdirAll(empty, 0o777)
	os.WriteFile(filepath.Join(empty, "keys.tsv"), nil, 0o666)
	os.WriteFile(filepath.Join(empty, "events.bin"), []byte("short"), 0o666)
	if out, err := output(t, "csv", empty); err != nil || out != "t_s,kind,name,value,label,duration_us,flag\n" {
		t.Errorf("%q %v", out, err)
	}
	for _, args := range [][]string{{"summary", empty}, {"summary", dir}, {"keys", "testdata/session", "--grep", "("}, {"csv", "testdata/session", "-o", filepath.Join(dir, "no", "x.csv")}} {
		if _, err := output(t, args...); err == nil {
			t.Errorf("%q: no error", args)
		}
	}
}
