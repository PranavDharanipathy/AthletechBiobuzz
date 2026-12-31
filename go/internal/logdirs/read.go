package logdirs

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
)

// every reader takes "x" or "x.gz": the plain file wins, and a path that already says .gz is read as one

func resolve(path string) (string, bool) {
	if IsFile(path) {
		return path, strings.HasSuffix(path, ".gz")
	}
	if IsFile(path + ".gz") {
		return path + ".gz", true
	}
	if plain, ok := strings.CutSuffix(path, ".gz"); ok && IsFile(plain) {
		return plain, false
	}
	return path, false
}

func IsFile(path string) bool {
	s, err := os.Stat(path)
	return err == nil && s.Mode().IsRegular()
}

func IsDir(path string) bool {
	s, err := os.Stat(path)
	return err == nil && s.IsDir()
}

func Exists(path string) bool {
	p, _ := resolve(path)
	return IsFile(p)
}

type gzFile struct {
	*gzip.Reader
	f *os.File
}

func (g gzFile) Close() error {
	g.Reader.Close()
	return g.f.Close()
}

// a .gz up to this is unpacked in memory, which is several times faster than streaming it
const inMemory = 32 << 20

// Open streams the (decompressed) content.
func Open(path string) (io.ReadCloser, error) {
	p, gz := resolve(path)
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	if !gz {
		return f, nil
	}
	if s, err := f.Stat(); err == nil && s.Size() <= inMemory {
		f.Close()
		b, err := ReadBytes(p)
		if err != nil {
			return nil, err
		}
		return io.NopCloser(bytes.NewReader(b)), nil
	}
	r, err := gzip.NewReader(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	return gzFile{r, f}, nil
}

func ReadBytes(path string) ([]byte, error) {
	p, gz := resolve(path)
	raw, err := os.ReadFile(p)
	if err != nil || !gz {
		return raw, err
	}
	if out, ok := gunzip(raw); ok {
		return out, nil
	}
	r, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	return out, nil
}

// Buffer reads whole files into memory it keeps, for one big log after another
type Buffer struct{ raw, out []byte }

// Read is ReadBytes. What it gives is good until the next Read
func (b *Buffer) Read(path string) ([]byte, error) {
	p, gz := resolve(path)
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if n := int(s.Size()); cap(b.raw) < n {
		b.raw = make([]byte, n)
	}
	b.raw = b.raw[:s.Size()]
	if _, err := io.ReadFull(f, b.raw); err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	if !gz {
		return b.raw, nil
	}
	if n := len(b.raw); n >= 4 && cap(b.out) <= int(binary.LittleEndian.Uint32(b.raw[n-4:]))+slop {
		big := cap(b.out) > 1<<23
		b.out = nil
		if big {
			runtime.GC() //or tens of MB lie around until the heap is several times as big
		}
	}
	out, ok := gunzipInto(b.out, b.raw)
	if !ok {
		return ReadBytes(path)
	}
	b.out = out
	return out, nil
}

// ReadText is Python's text mode: \r\n and \r become \n.
func ReadText(path string) (string, error) {
	b, err := ReadBytes(path)
	if err != nil {
		return "", err
	}
	return Universal(string(b)), nil
}

func Universal(s string) string {
	if strings.IndexByte(s, '\r') < 0 {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// Lines of a text file without their \n; no empty last line.
func Lines(path string) ([]string, error) {
	s, err := ReadText(path)
	if err != nil || s == "" {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n"), nil
}

// Size of the decompressed content, -1 if neither form is there.
func Size(path string) int64 {
	p, gz := resolve(path)
	s, err := os.Stat(p)
	if err != nil || !s.Mode().IsRegular() {
		return -1
	}
	if !gz {
		return s.Size()
	}
	r, err := Open(p)
	if err != nil {
		return -1
	}
	defer r.Close()
	n, err := io.Copy(io.Discard, r)
	if err != nil {
		return -1
	}
	return n
}
