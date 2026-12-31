package matchreview

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os/exec"
	"slices"
	"strings"

	"biobuzz/internal/proc"
	. "biobuzz/internal/tools/matchreview/pyfmt"
)

const audioRate = 8000

// loudness in dB of every tenth of a second, float32 like numpy did it
func loudness(raw []byte) []float32 {
	const hop = audioRate / 10
	db := make([]float32, len(raw)/2/hop)
	sq := make([]float32, hop)
	for i := range db {
		for j := range sq {
			x := float32(int16(binary.LittleEndian.Uint16(raw[2*(i*hop+j):]))) / 32768
			sq[j] = x * x
		}
		rms := float32(math.Sqrt(float64(sum32(sq)/hop + float32(1e-12))))
		db[i] = 20 * float32(math.Log10(float64(rms)))
	}
	return db
}

// backgrounds is the median of the last 101 values at each place, from a window kept sorted
func backgrounds(db []float32) []float32 {
	base := make([]float32, len(db))
	var window []float32
	for i, v := range db {
		if i > 100 {
			k, _ := slices.BinarySearch(window, db[i-101])
			window = slices.Delete(window, k, k+1)
		}
		k, _ := slices.BinarySearch(window, v)
		window = slices.Insert(window, k, v)
		n := len(window)
		if n%2 == 1 {
			base[i] = window[n/2]
		} else {
			base[i] = (window[n/2-1] + window[n/2]) / 2
		}
	}
	return base
}

func cmdAudio(e env, a Values) error {
	r, err := e.load(a.Str("name"))
	if err != nil {
		return err
	}
	k := a.Int("video")
	v, err := r.video(k)
	if err != nil {
		return err
	}
	var raw bytes.Buffer
	c := proc.Command("ffmpeg", "-v", "error", "-nostdin", "-i", v.path, "-vn", "-ac", "1", "-ar", "8000", "-f", "s16le", "-")
	c.Stdout = &raw
	// a video with no sound makes ffmpeg fail; that is "no audio" below
	failed := c.Run()
	db := loudness(raw.Bytes())
	if len(db) == 0 {
		if _, missing := exec.LookPath("ffmpeg"); missing != nil {
			return failed
		}
		return errText("no audio")
	}
	base := backgrounds(db)
	n := len(db)
	loud := func(i int) bool { return db[i]-base[i] > 12 }
	type sound struct{ t, s, d float64 }
	var out []sound
	for i := 0; i < n; i++ {
		if !loud(i) {
			continue
		}
		j := i
		for j < n && loud(j) {
			j++
		}
		if j-i >= 5 {
			out = append(out, sound{float64(i) / 10, float64(j-i) / 10, float64(slices.Max(db[i:j]) - base[i])})
		}
		i = j - 1
	}
	path := r.file(fmt.Sprintf("audio-%d.csv", k))
	var b strings.Builder
	CSVRow(&b, "t", "seconds", "db_over")
	for _, s := range out {
		CSVRow(&b, F("%.1f", s.t), F("%.1f", s.s), F("%.1f", s.d))
	}
	if err := writeFile(path, b.String()); err != nil {
		return err
	}
	fmt.Fprintf(e.out, "%d loud sustained sounds (horn/buzzer candidates) -> %s\n", len(out), path)
	for _, s := range out[:min(len(out), 40)] {
		fmt.Fprintf(e.out, "  %8.1f s  %.1f s long  +%.0f dB\n", s.t, s.s, s.d)
	}
	return nil
}
