package simtest

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"os"
	"path/filepath"
	"time"

	"biobuzz/internal/logdirs"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// frames.bin of a run: n numbers a loop. The channels `want` of it, one slice each
func replayColumns(dir *jrt.File, n int32, want ...int32) [][]float64 {
	for _, c := range want {
		if c < 0 || c >= n {
			panic(jrt.NewIndexOutOfBoundsException())
		}
	}
	plain := jrt.NewFile_File_String(dir, "frames.bin")
	gz := sim.Csv_orGz(plain.ToPath()).ToString()
	if filepath.Ext(gz) != ".gz" {
		return pickColumns(sim.Csv_readBytes(plain.ToPath()), n, want)
	}
	kept := filepath.Join(keptColumns, fmt.Sprint(dir.GetName(), want))
	key, when := columnsKey(gz, n, want)
	if key != "" && os.Getenv("BB_FRESH") == "" {
		if c := readColumns(kept, key, len(want)); c != nil {
			return c
		}
	}
	buf := <-unpackers
	defer func() { unpackers <- buf }()
	b, err := buf.Read(gz)
	if err != nil {
		b = sim.Csv_readBytes(plain.ToPath()) //fails, or doesn't, as Java's does
	}
	c := pickColumns(b, n, want)
	if key != "" {
		writeColumns(kept, key, c)
		os.Chtimes(kept, when, when) //as old as what it's made from
	}
	return c
}

// a few logs unpacked at a time: they're up to 80 MB
var unpackers = func() chan *logdirs.Buffer {
	c := make(chan *logdirs.Buffer, 3)
	for range cap(c) {
		c <- &logdirs.Buffer{}
	}
	return c
}()

func pickColumns(b []byte, n int32, want []int32) [][]float64 {
	rows := int32(len(b)) / (8 * n)
	c := array2[float64](int32(len(want)), rows)
	for r := range int(rows) {
		row := b[r*int(n)*8:]
		for k, w := range want {
			c[k][r] = math.Float64frombits(binary.LittleEndian.Uint64(row[8*w:]))
		}
	}
	return c
}

// Unpacking all the logs for five channels of 170 is most of a replay, so those are kept here. The key holds the .gz's size, time and
// its own checksum of what's in it (its last 8 bytes), and what's kept has a checksum too: a file that doesn't fit is made again.
// `bb test -fresh` doesn't look at them
const keptColumns = "../go/.bb/logs"

func columnsKey(gz string, n int32, want []int32) (string, time.Time) {
	f, err := os.Open(gz)
	if err != nil {
		return "", time.Time{}
	}
	defer f.Close()
	i, err := f.Stat()
	var end [8]byte
	if err != nil || i.Size() < 18 {
		return "", time.Time{}
	}
	if _, err := f.ReadAt(end[:], i.Size()-8); err != nil {
		return "", time.Time{}
	}
	return fmt.Sprintf("1 %s %d %d %x %d %v\n", gz, i.Size(), i.ModTime().UnixNano(), end, n, want), i.ModTime()
}

func readColumns(path, key string, n int) [][]float64 {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil || len(b) < len(key)+4 || string(b[:len(key)]) != key {
		return nil
	}
	sum, b := binary.LittleEndian.Uint32(b[len(key):]), b[len(key)+4:]
	rows := len(b) / 8 / n
	if len(b) != rows*8*n || crc32.ChecksumIEEE(b) != sum {
		return nil
	}
	c := array2[float64](int32(n), int32(rows))
	for k := range c {
		for r := range c[k] {
			c[k][r] = math.Float64frombits(binary.LittleEndian.Uint64(b[8*(k*rows+r):]))
		}
	}
	return c
}

// a help, not a must: if it can't be written the next run unpacks again
func writeColumns(path, key string, c [][]float64) {
	if _, err := os.Stat("../go/.bb"); err != nil || os.MkdirAll(keptColumns, 0o777) != nil {
		return
	}
	b := append([]byte(key), 0, 0, 0, 0)
	for _, x := range c {
		for _, v := range x {
			b = binary.LittleEndian.AppendUint64(b, math.Float64bits(v))
		}
	}
	binary.LittleEndian.PutUint32(b[len(key):], crc32.ChecksumIEEE(b[len(key)+4:]))
	f, err := os.CreateTemp(keptColumns, "new")
	if err != nil {
		return
	}
	_, err = f.Write(b)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil || os.Rename(f.Name(), path) != nil {
		os.Remove(f.Name())
	}
}
