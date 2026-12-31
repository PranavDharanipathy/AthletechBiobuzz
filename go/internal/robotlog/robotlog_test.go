package robotlog

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"biobuzz/internal/logdirs"
)

func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "robotlog-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("BB_ROOT", root)
	code := m.Run()
	os.RemoveAll(root)
	os.Exit(code)
}

func put(t *testing.T, run, name string, b []byte) string {
	dir := filepath.Join(logdirs.Runs(), run)
	os.MkdirAll(dir, 0o777)
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o666); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestFind(t *testing.T) {
	if _, err := Find("last"); err == nil {
		t.Error("last of nothing")
	}
	a, b := put(t, "20280101-Red it's", "x", nil), put(t, "20280102-Blue é", "x", nil)
	c := put(t, "20280103-Red", "x", nil)
	for in, want := range map[string]string{"last": c, "Red": c, "Red ": a, "é": b, "0102": b, a: a, "": c} {
		if got, err := Find(in); err != nil || got != want {
			t.Errorf("Find(%q) = %s %v", in, got, err)
		}
	}
	if _, err := Find("it's no"); err == nil || err.Error() != `no run like "it's no" in `+logdirs.Runs() {
		t.Error(err)
	}
}

func TestOpen(t *testing.T) {
	var raw []byte
	for _, v := range []float64{1, 2, 3, math.NaN(), 5, 6, 7} {
		raw = binary.LittleEndian.AppendUint64(raw, math.Float64bits(v))
	}
	dir := put(t, "r", "frames.bin", append(raw, 1, 2, 3))
	put(t, "r", "channels.tsv", []byte("k\tg\tn\tu\twhat\r\n0\ta\tx\tV\tsome\r\n1\ta\ty\t\r\n2\ta\tx\tV\ttwice"))
	put(t, "r", "events.tsv", []byte("t\tsource\twhat\tvalue\n1_0\ts\tw\n-nan\ts\tw\tv\textra\n3.\ts"))
	put(t, "r", "meta.tsv", []byte("key\tvalue\na\t1\nb\t2\tx\njunk\na\t3\n"))
	r, err := OpenRun("r")
	if err != nil || r.Folder != dir || r.N != 3 || r.Rows != 2 || !slices.Equal(r.Col("a.x"), []float64{3, 6}) || r.At("a.y", 1) != 5 || r.Col("no") != nil || !math.IsNaN(r.At("no", 0)) {
		t.Fatalf("%+v %v", r, err)
	}
	if !slices.Equal(r.Channels, []Channel{{"a.x", "V", "some"}, {"a.y", "", ""}, {"a.x", "V", "twice"}}) {
		t.Error(r.Channels)
	}
	//the last line was cut off by a power loss
	ev, err := r.Events()
	if err != nil || len(ev) != 2 || ev[0] != (Event{10, "s", "w", ""}) || !math.IsNaN(ev[1].T) || ev[1].Value != "v" {
		t.Error(ev, err)
	}
	m, err := r.Meta()
	if err != nil || !slices.Equal(m.Keys, []string{"a", "b"}) || m.Get("a", "") != "3" || m.Get("b", "") != "2\tx" || m.Get("c", "?") != "?" {
		t.Error(m, err)
	}
	put(t, "r", "events.tsv", []byte("t\tsource\twhat\tvalue\n1\ts\n2\ts\tw\n"))
	if _, err := r.Events(); err == nil {
		t.Error("a broken line in the middle is an error")
	}
}

func TestPct(t *testing.T) {
	v := []float64{5, math.NaN(), 1, math.Inf(1), 3, 2, 4}
	if Pct(v, 0) != 1 || Pct(v, .5) != 3 || Pct(v, .9) != 4 || Pct(v, 1) != 5 || !math.IsNaN(Pct([]float64{math.NaN()}, .5)) {
		t.Error("pct")
	}
}
