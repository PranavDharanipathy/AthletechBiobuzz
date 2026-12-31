package matchreview

import (
	"bytes"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"biobuzz/internal/proc"
)

const testBits = 10

// numbered is a picture that says its own number in black and white blocks
func numbered(n int) *Img {
	m := newImg(testBits*16, 48, 3)
	for i := range m.Pix {
		if n>>(i/3%m.W/16)&1 == 1 {
			m.Pix[i] = 230
		} else {
			m.Pix[i] = 20
		}
	}
	return m
}

func numberOf(m *Img) int {
	if m == nil {
		return -1
	}
	n := 0
	for b := range testBits {
		if m.Pix[(m.H/2*m.W+(b*16+8))*3] > 128 {
			n |= 1 << b
		}
	}
	return n
}

func needFFmpeg(t *testing.T) {
	for _, x := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(x); err != nil {
			t.Skip("no " + x)
		}
	}
}

// encode makes a video of count numbered pictures at fps
func encode(t *testing.T, path string, count int, fps string, args ...string) {
	var raw bytes.Buffer
	for i := range count {
		raw.Write(numbered(i).Pix)
	}
	all := append([]string{"-v", "error", "-y", "-f", "rawvideo", "-pix_fmt", "bgr24", "-s", fmt.Sprintf("%dx48", testBits*16), "-r", fps, "-i", "-"}, args...)
	c := proc.Command("ffmpeg", append(all, path)...)
	c.Stdin = &raw
	if out, err := c.CombinedOutput(); err != nil {
		t.Skipf("this ffmpeg can't make %s: %s", filepath.Base(path), out)
	}
}

func openVideo(t *testing.T, path string) video {
	o, err := probe(path)
	if err != nil {
		t.Fatal(err)
	}
	v, err := videoOf(o)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// every frame read has to be the one on screen at that time, whatever the file does with its clock
func TestRightFrameAtEveryTime(t *testing.T) {
	needFFmpeg(t)
	// the sound first, the pictures 0.7 s later
	late := []string{"-f", "lavfi", "-i", "sine=d=14", "-map", "0:v", "-map", "1:a", "-c:a", "aac", "-vf", "setpts=PTS+0.7/TB", "-fps_mode", "passthrough"}
	h264 := []string{"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p"}
	with := func(parts ...[]string) []string { return slices.Concat(parts...) }
	for _, c := range []struct {
		name, fps string
		rate      float64
		args      []string
	}{
		{"plain.mp4", "30", 30, with(h264, []string{"-g", "30", "-bf", "0"})},
		{"bframes.mp4", "30000/1001", 30000.0 / 1001, with(h264, []string{"-g", "48", "-bf", "3"})},
		{"opengop.mkv", "30", 30, with(h264, []string{"-g", "40", "-bf", "3", "-x264-params", "open-gop=1"})},
		{"skips.mp4", "30", 30, with(h264, []string{"-g", "50", "-bf", "2", "-vf", "select='not(between(n,40,70)+eq(mod(n,7),3)+between(n,200,204))'", "-fps_mode", "passthrough"})},
		{"late.mp4", "30", 30, with(late, h264, []string{"-g", "30"})},
		{"late.ts", "25", 25, with(late, h264, []string{"-g", "25"})},
		{"late.mkv", "60", 60, with(late, h264, []string{"-g", "77"})},
		{"vp9.webm", "30", 30, []string{"-c:v", "libvpx-vp9", "-deadline", "realtime", "-cpu-used", "8", "-auto-alt-ref", "1", "-lag-in-frames", "16", "-g", "60"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), c.name)
			encode(t, path, 400, c.fps, c.args...)
			v := openVideo(t, path)
			all, err := v.scan(0, math.Inf(1))
			if err != nil {
				t.Fatal(err)
			}
			shown := func(n int) bool {
				return c.name != "skips.mp4" || !(n >= 40 && n <= 70 || n%7 == 3 || n >= 200 && n <= 204)
			}
			want := func(at float64) int {
				n := v.index(at)
				for i := range 400 {
					if shown(i) && int(float64(i)/c.rate*v.fps+0.5) >= n {
						return i
					}
				}
				return -1
			}
			for _, step := range []float64{1, 0.25, 0.013, 0.7} {
				var times []float64
				for x := 0.0; x < 15 && len(times) < 500; x += step {
					times = append(times, x)
				}
				got := make([]int, len(times))
				if err := v.grab(all, times, "null", func(k int, m *Img) error { got[k] = numberOf(m); return nil }); err != nil {
					t.Fatal(err)
				}
				wrong := 0
				for k, x := range times {
					if got[k] != want(x) {
						if wrong++; wrong < 4 {
							t.Errorf("straight, step %g, %.3f s: frame %d, want %d", step, x, got[k], want(x))
						}
					}
				}
			}
			times := []float64{0, 0.5, 1.7, 2.05, 6.6, 9.99, 13.2, 14.5}
			ims, err := v.framesAt(times)
			if err != nil {
				t.Fatal(err)
			}
			for i, x := range times {
				if numberOf(ims[i]) != want(x) {
					t.Errorf("seek %.3f s: frame %d, want %d", x, numberOf(ims[i]), want(x))
				}
			}
		})
	}
}

// frames the file promises but the decoder never gives must come back as missing, the others as themselves
func TestMissingFramesDontShiftTheRest(t *testing.T) {
	t.Parallel()
	needFFmpeg(t)
	path := filepath.Join(t.TempDir(), "a b é.mp4")
	encode(t, path, 60, "30", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-g", "30")
	v := openVideo(t, path)
	all, err := v.scan(0, math.Inf(1))
	if err != nil {
		t.Fatal(err)
	}
	if len(all.at) != 60 {
		t.Fatal(len(all.at), "frames listed")
	}
	// two ghosts between real frames and one after the end
	want := map[float64]int{}
	for i, x := range all.at {
		want[x] = i
	}
	for _, x := range []float64{0.5166667, 1.05, 2.5} {
		i, _ := slices.BinarySearch(all.at, x)
		all.at, all.key = slices.Insert(all.at, i, x), slices.Insert(all.key, i, false)
		want[x] = -1
	}
	picks, got := make([]int, len(all.at)), make([]int, len(all.at))
	for i := range picks {
		picks[i], got[i] = i, -2
	}
	if err := v.take(all, picks, true, 0, "null", func(i int, m *Img) error { got[i] = numberOf(m); return nil }); err != nil {
		t.Fatal(err)
	}
	var bad []string
	for i, x := range all.at {
		if got[i] != want[x] {
			bad = append(bad, fmt.Sprintf("%.3f s: %d, want %d", x, got[i], want[x]))
		}
	}
	if len(bad) > 0 {
		t.Fatal(strings.Join(bad, "; "))
	}
}

func TestParseScan(t *testing.T) {
	f := parseScan([]byte("packet,1.500000,1.4,K__,\r\npacket,1.7,1.5,___\npacket,1.6,1.6,_D_\npacket,N/A,1.8,__C\npacket,1.55,1.7,___,x\npacket,N/A,N/A,___\nprogram,stream,1.5\n\nstream,1.500000\nformat,1.400000\n"))
	if fmt.Sprint(f) != "{{1.5 1.4} [1.5 1.55 1.7 1.8] [true false false false]}" {
		t.Fatal(f)
	}
	if f := parseScan([]byte("stream,N/A\nformat,N/A\n")); f.video != 0 || f.file != 0 || f.at != nil {
		t.Fatal(f)
	}
}
