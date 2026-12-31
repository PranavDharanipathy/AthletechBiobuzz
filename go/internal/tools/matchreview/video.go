package matchreview

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"biobuzz/internal/proc"
	. "biobuzz/internal/tools/matchreview/pyfmt"
)

// ffmpegs at once
var workers = min(max(runtime.NumCPU()/4, 2), 6)

type video struct {
	path          string
	width, height int
	fps, duration float64
	starts        func() starts
}

func probe(path string) (*Obj, error) {
	var out, errs bytes.Buffer
	c := proc.Command("ffprobe", "-v", "error", "-print_format", "json", "-show_format", "-show_streams", path)
	c.Stdout, c.Stderr = &out, &errs
	if err := c.Run(); err != nil {
		if errs.Len() == 0 {
			return nil, fmt.Errorf("ffprobe: %w", err)
		}
		return nil, errText("ffprobe: " + strings.TrimSpace(errs.String()))
	}
	v, err := Loads(out.String())
	info, ok := v.(*Obj)
	if err != nil || !ok {
		return nil, errText("ffprobe: unreadable answer for " + path)
	}
	streams, _ := info.Get("streams").([]any)
	var s *Obj
	audio := false
	for _, x := range streams {
		o, _ := x.(*Obj)
		switch o.Get("codec_type") {
		case "video":
			if s == nil {
				s = o
			}
		case "audio":
			audio = true
		}
	}
	if s == nil {
		return nil, errText("no video stream in " + path)
	}
	rate := "30/1"
	if r, ok := s.Get("avg_frame_rate").(string); ok {
		rate = r
	}
	a, b, _ := strings.Cut(rate, "/")
	num, ok1 := Num(a)
	den, ok2 := Num(b)
	width, ok3 := Num(s.Get("width"))
	height, ok4 := Num(s.Get("height"))
	format, _ := info.Get("format").(*Obj)
	duration, ok5 := 0.0, true
	if format.Has("duration") {
		duration, ok5 = Num(format.Get("duration"))
	}
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
		return nil, errText("ffprobe: no size or rate for " + path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	return NewObj("path", abs, "width", int64(width), "height", int64(height), "fps", num/math.Max(1, den), "duration", duration, "audio", audio), nil
}

func videoOf(o *Obj) (video, error) {
	path, ok := o.Get("path").(string)
	v := video{path: path}
	v.fps, _ = Num(o.Get("fps"))
	v.duration, _ = Num(o.Get("duration"))
	w, _ := Num(o.Get("width"))
	h, _ := Num(o.Get("height"))
	v.width, v.height = int(w), int(h)
	if !ok {
		return v, errText("review.json has a video with no path")
	}
	if _, err := os.Stat(path); err != nil {
		return v, errText("video file is gone: " + path)
	}
	if !(v.fps > 0) {
		v.fps = 30
	}
	v.starts = sync.OnceValue(func() starts { return startsOf(path) })
	return v, nil
}

// index is the frame cv2 lands on for CAP_PROP_POS_MSEC = t
func (v video) index(t float64) int { return max(int(t*v.fps+0.5), 0) }

// readBMP reads one picture of an image2pipe bmp stream; io.EOF at its end
func readBMP(r io.Reader) (*Img, error) {
	var head [54]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return nil, err
	}
	size := int(binary.LittleEndian.Uint32(head[2:]))
	offset := int(binary.LittleEndian.Uint32(head[10:]))
	w := int(int32(binary.LittleEndian.Uint32(head[18:])))
	h := int(int32(binary.LittleEndian.Uint32(head[22:])))
	flip := h > 0
	if h < 0 {
		h = -h
	}
	stride := (w*3 + 3) &^ 3
	if head[0] != 'B' || head[28] != 24 || w <= 0 || w > 16384 || h > 16384 || offset < 54 || size < offset+stride*h || size > offset+stride*h+4096 {
		return nil, errText("ffmpeg sent a picture this can't read")
	}
	data := make([]byte, size-54)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}
	m := newImg(w, h, 3)
	for y := range h {
		from := y
		if flip {
			from = h - 1 - y
		}
		copy(m.row(y), data[offset-54+from*stride:])
	}
	return m, nil
}

// decode hands each picture the filter lets through to each; `in` are options for the input
func (v video) decode(in []string, count int, filter string, each func(i int, m *Img) error) error {
	return v.pictures(append(append([]string{"-threads", "4"}, in...), "-i", v.path, "-map", "0:v:0", "-vf", filter), count, each)
}

func (v video) pictures(in []string, count int, each func(i int, m *Img) error) error {
	args := append([]string{"-v", "error", "-nostdin", "-copyts"}, in...)
	args = append(args, "-fps_mode", "passthrough", "-frames:v", strconv.Itoa(count), "-pix_fmt", "bgr24", "-c:v", "bmp", "-f", "image2pipe", "-")
	c := proc.Command("ffmpeg", args...)
	var errs bytes.Buffer
	c.Stderr = &errs
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}
	r := bufio.NewReaderSize(out, 1<<20)
	for i := 0; ; i++ {
		m, err := readBMP(r)
		if err == nil {
			err = each(i, m)
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			c.Process.Kill()
			c.Wait()
			return err
		}
	}
	if err := c.Wait(); err != nil {
		return errText("ffmpeg: " + strings.TrimSpace(errs.String()))
	}
	return nil
}

// parallel runs f(0..n-1), `workers` at a time, and returns the first error in order
func parallel(n int, f func(i int) error) error {
	errs := make([]error, n)
	var wg sync.WaitGroup
	gate := make(chan struct{}, workers)
	for i := range n {
		gate <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = f(i)
			<-gate
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
