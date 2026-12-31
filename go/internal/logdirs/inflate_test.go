package logdirs

import (
	"bytes"
	"compress/gzip"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
)

func std(raw []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

func pack(t testing.TB, data []byte, level int) []byte {
	var b bytes.Buffer
	w, err := gzip.NewWriterLevel(&b, level)
	if err != nil {
		t.Fatal(err)
	}
	w.Write(data)
	w.Close()
	return b.Bytes()
}

// runs, text-like and random bytes, so every block type and distance turns up
func sample(r *rand.Rand, n int) []byte {
	b := make([]byte, 0, n+600)
	for len(b) < n {
		switch r.IntN(5) {
		case 0:
			for k := r.IntN(300); k > 0; k-- {
				b = append(b, byte(r.Uint32()))
			}
		case 1:
			b = append(b, bytes.Repeat([]byte{byte(r.Uint32())}, r.IntN(600))...)
		case 2:
			for k := r.IntN(200); k > 0; k-- {
				b = append(b, "etaoin shrdlu,0123456789.\n"[min(r.IntN(26), r.IntN(26))])
			}
		default:
			if len(b) > 0 {
				back := 1 + r.IntN(min(len(b), 40000))
				for k := r.IntN(400); k > 0; k-- {
					b = append(b, b[len(b)-back])
				}
			}
		}
	}
	return b[:n]
}

func TestGunzipIsGzip(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	var several []byte
	for i := range 120 {
		data := sample(r, []int{0, 1, 7, 300, 70000, 400000}[i%6])
		for _, level := range []int{0, 1, 6, 9, gzip.HuffmanOnly} {
			raw := pack(t, data, level)
			got, ok := gunzip(raw)
			if !ok || !bytes.Equal(got, data) {
				t.Fatalf("%d: %d bytes at level %d: ok %v, %d bytes", i, len(data), level, ok, len(got))
			}
			if len(data) == 300 && level == 6 {
				several = append(several, raw...)
			}
		}
	}
	want, err := std(several)
	if got, ok := gunzip(several); err != nil || !ok || !bytes.Equal(got, want) {
		t.Fatal("several members", err, ok)
	}
}

// whatever it takes is what compress/gzip makes of it, and it leaves nothing good (but a header checksum) to compress/gzip
func same(t *testing.T, raw []byte) {
	got, ok := gunzip(raw)
	want, err := std(raw)
	if ok && (err != nil || !bytes.Equal(got, want)) {
		t.Fatalf("took %x: %d bytes, gzip says %d %v", raw, len(got), len(want), err)
	}
	if !ok && err == nil && raw[3]&2 == 0 {
		t.Fatalf("refused good input %x", raw)
	}
}

func TestGunzipBroken(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for i := range 3000 {
		raw := pack(t, sample(r, r.IntN(3000)), []int{0, 1, 6}[i%3])
		if i%2 == 0 {
			raw = raw[:r.IntN(len(raw))]
		} else {
			raw[r.IntN(len(raw))] ^= 1 << r.IntN(8)
		}
		same(t, raw)
	}
}

func FuzzGunzip(f *testing.F) {
	r := rand.New(rand.NewPCG(5, 6))
	for _, level := range []int{0, 1, 6, gzip.HuffmanOnly} {
		f.Add(pack(f, sample(r, 500), level))
	}
	f.Fuzz(func(t *testing.T, raw []byte) { same(t, raw) })
}

func TestReadBytesForms(t *testing.T) {
	dir := t.TempDir()
	data := bytes.Repeat([]byte("abc\r\n"), 50000)
	raw := pack(t, data, 6)
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o666); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("only.bin.gz", raw)
	write("both.bin", data[:10])
	write("both.bin.gz", raw)
	write("plain.bin", data)
	write("cut.bin.gz", raw[:len(raw)/2])
	write("empty.bin.gz", nil)
	for name, want := range map[string]int{"only.bin": len(data), "only.bin.gz": len(data), "both.bin": 10, "both.bin.gz": len(data), "plain.bin": len(data), "plain.bin.gz": len(data)} {
		p := filepath.Join(dir, name)
		b, err := ReadBytes(p)
		if err != nil || len(b) != want || Size(p) != int64(want) || !Exists(p) {
			t.Errorf("%s: %d bytes, size %d, exists %v, %v", name, len(b), Size(p), Exists(p), err)
		}
	}
	for _, name := range []string{"cut.bin", "empty.bin", "none.bin"} {
		p := filepath.Join(dir, name)
		if b, err := ReadBytes(p); err == nil || Size(p) != -1 {
			t.Errorf("%s: %d bytes, size %d, no error", name, len(b), Size(p))
		}
	}
	lines, err := Lines(write("l.tsv", []byte("a\r\nb\rc\n\n")))
	if err != nil || len(lines) != 4 || lines[2] != "c" || lines[3] != "" {
		t.Errorf("%q %v", lines, err)
	}
}

// REAL_LOGS: a logs folder; every .gz in it, both ways
func TestRealLogs(t *testing.T) {
	dir := os.Getenv("REAL_LOGS")
	if dir == "" {
		t.Skip("REAL_LOGS not set")
	}
	files, size := 0, 0
	err := filepath.WalkDir(dir, func(p string, _ os.DirEntry, err error) error {
		if err != nil || filepath.Ext(p) != ".gz" {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		got, ok := gunzip(raw)
		want, stdErr := std(raw)
		if ok != (stdErr == nil) || ok && !bytes.Equal(got, want) {
			t.Errorf("%s: ok %v, gzip %v", p, ok, stdErr)
		}
		files++
		size += len(want)
		return nil
	})
	t.Logf("%d files, %d MB, %v", files, size>>20, err)
}
