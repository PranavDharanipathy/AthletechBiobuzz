package matchreview

import (
	"bytes"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"biobuzz/internal/proc"
)

// starts: when the video stream and the file begin. cv2 counts from the first, ffmpeg's -ss from the second
type starts struct{ video, file float64 }

func startsOf(path string) starts {
	out, _ := proc.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=start_time:format=start_time", "-of", "csv", path).Output()
	return parseScan(out).starts
}

// frames is the time of every frame in the video file, so a video that skips frames is still read at the right times
type frames struct {
	starts
	at  []float64
	key []bool
}

func parseScan(out []byte) (f frames) {
	type shot struct {
		t   float64
		key bool
	}
	var all []shot
	var video, file []float64
	for line := range strings.Lines(string(out)) {
		p := strings.Split(strings.TrimSpace(line), ",")
		if len(p) < 2 {
			continue
		}
		t, err := strconv.ParseFloat(p[1], 64)
		switch p[0] {
		case "packet":
			if len(p) < 4 {
				continue
			}
			if err != nil {
				t, err = strconv.ParseFloat(p[2], 64)
			}
			flags := p[3]
			// D: cut away by the file itself, never shown
			if strings.Contains(flags, "D") {
				continue
			}
			if err == nil {
				all = append(all, shot{t, strings.Contains(flags, "K")})
			}
		case "stream":
			if err == nil && video == nil {
				video = []float64{t}
			}
		case "format":
			if err == nil {
				file = []float64{t}
			}
		}
	}
	slices.SortStableFunc(all, func(a, b shot) int {
		if a.t < b.t {
			return -1
		}
		if a.t > b.t {
			return 1
		}
		return 0
	})
	for _, s := range all {
		f.at = append(f.at, s.t)
		f.key = append(f.key, s.key)
	}
	if video != nil {
		f.video = video[0]
	} else if len(f.at) > 0 {
		f.video = f.at[0]
	}
	f.file = f.video
	if file != nil {
		f.file = file[0]
	}
	return f
}

// scan lists the frames between two times of the video, read without decoding
func (v video) scan(from, to float64) (*frames, error) {
	args := []string{"-v", "error", "-select_streams", "v:0", "-show_entries", "packet=pts_time,dts_time,flags:stream=start_time:format=start_time", "-of", "csv"}
	if v.duration > 600 && to-from < v.duration/2 {
		s := v.starts().video
		args = append(args, "-read_intervals", fmt.Sprintf("%.3f%%%.3f", s+max(from-1, 0), s+max(to, from)+5))
	}
	var errs bytes.Buffer
	c := proc.Command("ffprobe", append(args, v.path)...)
	c.Stderr = &errs
	out, err := c.Output()
	if err != nil {
		return nil, errText("ffprobe: " + strings.TrimSpace(errs.String()+" "+err.Error()))
	}
	f := parseScan(out)
	if len(f.at) == 0 {
		// no times in the file: take them as even
		for i := range int(math.Min(v.duration*v.fps, 1e7)) {
			f.at = append(f.at, f.video+float64(i)/v.fps)
			f.key = append(f.key, false)
		}
	}
	return &f, nil
}

// find is the first frame at or after cv2's frame n, len(at) past the end
func (f *frames) find(n int, fps float64) int {
	return sort.Search(len(f.at), func(i int) bool { return int(math.Floor((f.at[i]-f.video)*fps+0.5)) >= n })
}

// gap to the nearest other frame
func (f *frames) gap(i int, fps float64) float64 {
	g := 1 / fps
	if i > 0 && f.at[i] > f.at[i-1] {
		g = min(g, f.at[i]-f.at[i-1])
	}
	if i+1 < len(f.at) && f.at[i+1] > f.at[i] {
		g = min(g, f.at[i+1]-f.at[i])
	}
	return g
}

// lead is how many seconds early a seek has to start: a .ts has no index, ffmpeg lands late in it
func (v video) lead() float64 {
	switch strings.ToLower(filepath.Ext(v.path)) {
	case ".ts", ".mts", ".m2ts":
		return 10
	}
	return 0
}

const mostPicks = 400 // a command line has room for this many

// grab hands over the frame at each time, nil where there is none. It decodes straight through in several pieces at
// once: each runs concurrently, in any order, and may get a k again (the last one counts).
func (v video) grab(f *frames, times []float64, filter string, each func(k int, m *Img) error) error {
	want := map[int][]int{}
	var picks []int
	for k, t := range times {
		i := f.find(v.index(t), v.fps)
		if i == len(f.at) {
			if err := each(k, nil); err != nil {
				return err
			}
			continue
		}
		if want[i] == nil {
			picks = append(picks, i)
		}
		want[i] = append(want[i], k)
	}
	slices.Sort(picks)
	parts := max((len(picks)+mostPicks-1)/mostPicks, min(workers, (len(picks)+7)/8))
	return parallel(parts, func(p int) error {
		mine := picks[len(picks)*p/parts : len(picks)*(p+1)/parts]
		return v.take(f, mine, true, v.lead(), filter, func(i int, m *Img) error {
			for _, k := range want[i] {
				if err := each(k, m); err != nil {
					return err
				}
			}
			return nil
		})
	})
}

// pickTree is true for exactly the frames at these times
func pickTree(at []float64, near float64) string {
	if len(at) == 1 {
		return fmt.Sprintf("lt(abs(t-%.6f),%.6f)", at[0], near)
	}
	m := len(at) / 2
	return fmt.Sprintf("if(lt(t,%.6f),%s,%s)", (at[m-1]+at[m])/2, pickTree(at[:m], near), pickTree(at[m:], near))
}

func (v video) take(f *frames, picks []int, fast bool, lead float64, filter string, each func(i int, m *Img) error) error {
	if len(picks) == 0 {
		return nil
	}
	near, onlyKeys := math.Inf(1), fast
	for _, i := range picks {
		near = min(near, f.gap(i, v.fps)/4)
		onlyKeys = onlyKeys && f.key[i]
	}
	var in []string
	if onlyKeys {
		in = append(in, "-skip_frame", "nokey")
	}
	if i := picks[0]; i > 0 {
		if from := f.at[i] - 2*near - f.file - lead; from > 0 {
			in = append(in, "-ss", strconv.FormatFloat(from, 'f', 6, 64))
		}
	}
	at := make([]float64, len(picks))
	for n, i := range picks {
		at[n] = f.at[i]
	}
	got := 0
	err := v.decode(in, len(picks), "select='"+pickTree(at, near)+"',"+filter, func(n int, m *Img) error {
		got++
		return each(picks[n], m)
	})
	if err != nil || got == len(picks) {
		return err
	}
	// a frame didn't come out, so what came may be the wrong ones: again in halves until it is the one alone
	switch {
	case onlyKeys || lead == 0:
		return v.take(f, picks, false, 10, filter, each)
	case len(picks) == 1:
		return each(picks[0], nil)
	}
	m := len(picks) / 2
	if err := v.take(f, picks[:m], false, lead, filter, each); err != nil {
		return err
	}
	return v.take(f, picks[m:], false, lead, filter, each)
}

// at is what makes ffmpeg give the frame at t first: options for the input, and a filter
func (v video) at(t float64, s starts) (in []string, filter string) {
	n := v.index(t)
	if n == 0 {
		return nil, "null"
	}
	at := (float64(n)-0.5)/v.fps + s.video
	if from := at - s.file - v.lead(); from > 0 {
		in = []string{"-ss", strconv.FormatFloat(from, 'f', 6, 64)}
	}
	if v.lead() > 0 {
		return in, fmt.Sprintf("select='gte(t,%.6f)'", at)
	}
	return in, "null"
}

// seek is one frame, found by time without a scan; nil past the end
func (v video) seek(t float64, s starts) (*Img, error) {
	in, filter := v.at(t, s)
	var got *Img
	err := v.decode(in, 1, filter, func(_ int, m *Img) error { got = m; return nil })
	return got, err
}

// seekAll is seek for a few times in one ffmpeg: starting the program costs more than a frame does
func (v video) seekAll(times []float64, s starts, out []*Img) error {
	if len(times) > 1 {
		var args []string
		var graph, ends strings.Builder
		for i, t := range times {
			in, filter := v.at(t, s)
			args = append(append(append(args, "-threads", "1"), in...), "-i", v.path)
			fmt.Fprintf(&graph, "[%d:v:0]%s,trim=end_frame=1[p%d];", i, filter, i)
			fmt.Fprintf(&ends, "[p%d]", i)
		}
		got := 0
		err := v.pictures(append(args, "-filter_complex", fmt.Sprintf("%s%sconcat=n=%d:v=1:a=0", graph.String(), ends.String(), len(times))), len(times), func(i int, m *Img) error {
			out[i] = m
			got++
			return nil
		})
		if err == nil && got == len(times) {
			return nil
		}
	}
	// one alone, or one of them wasn't there and it can't be told which
	for i, t := range times {
		m, err := v.seek(t, s)
		if err != nil {
			return err
		}
		out[i] = m
	}
	return nil
}

func (v video) framesAt(times []float64) ([]*Img, error) {
	// nearly every file starts at 0, so it goes ahead with that while ffprobe looks
	var s starts
	if v.lead() > 0 {
		s = v.starts()
	} else {
		go v.starts()
	}
	for {
		out := make([]*Img, len(times))
		n := max(min(len(times), workers), (len(times)+7)/8)
		err := parallel(n, func(i int) error {
			a, b := len(times)*i/n, len(times)*(i+1)/n
			return v.seekAll(times[a:b], s, out[a:b])
		})
		if s == v.starts() || s == (starts{}) && math.Abs(v.starts().video-v.starts().file) < 1e-4 {
			return out, err
		}
		s = v.starts()
	}
}

func (v video) frameAt(t float64) (*Img, error) {
	m, err := v.framesAt([]float64{t})
	return m[0], err
}
