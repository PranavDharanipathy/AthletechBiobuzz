package shotvideo

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"biobuzz/internal/proc"
)

func ffprobe(args ...string) ([]byte, []byte, error) {
	var errOut bytes.Buffer
	c := proc.Command("ffprobe", args...)
	c.Stderr = &errOut
	out, err := c.Output()
	return out, errOut.Bytes(), err
}

type probeInfo struct {
	Streams []struct {
		CodecType string            `json:"codec_type"`
		Width     int               `json:"width"`
		Height    int               `json:"height"`
		StartTime string            `json:"start_time"`
		SideData  []map[string]any  `json:"side_data_list"`
		Tags      map[string]string `json:"tags"`
	} `json:"streams"`
	Format struct {
		Duration string            `json:"duration"`
		Tags     map[string]string `json:"tags"`
	} `json:"format"`
}

func optFloat(s string) (float64, error) {
	if s == "" {
		return 0, nil
	}
	return parseFloat(s)
}

func probe(path string) (*obj, error) {
	// the packet list takes the longest: run both at once
	type result struct {
		out []byte
		err error
	}
	packets := make(chan result, 1)
	go func() {
		out, _, err := ffprobe("-v", "error", "-select_streams", "v:0", "-show_entries", "packet=pts_time", "-of", "csv=p=0", path)
		packets <- result{out, err}
	}()
	out, errOut, err := ffprobe("-v", "error", "-print_format", "json", "-show_format", "-show_streams", path)
	pk := <-packets
	if err != nil {
		if len(errOut) == 0 {
			return nil, die("ffprobe: %v", err)
		}
		return nil, die("ffprobe: %s", strings.TrimSpace(strings.ReplaceAll(string(errOut), "\r\n", "\n")))
	}
	var info probeInfo
	if err := json.Unmarshal(out, &info); err != nil {
		return nil, die("ffprobe: %v", err)
	}
	video, audio := -1, false
	for i, s := range info.Streams {
		if s.CodecType == "video" && video < 0 {
			video = i
		}
		audio = audio || s.CodecType == "audio"
	}
	if video < 0 {
		return nil, die("no video stream in %s", path)
	}
	v := info.Streams[video]
	rotation := 0
	for _, side := range v.SideData {
		if r, ok := side["rotation"].(float64); ok {
			rotation = int(r)
		}
	}
	if r, ok := v.Tags["rotate"]; ok {
		if rotation, err = strconv.Atoi(strings.TrimSpace(r)); err != nil {
			return nil, die("bad rotate tag %s", pyRepr(r))
		}
	}
	w, h := v.Width, v.Height
	if abs(rotation)%180 == 90 {
		w, h = h, w
	}
	// frame times straight from the packets: phones change frame rate mid-video
	var times []float64
	for _, p := range strings.Fields(string(pk.out)) {
		p = strings.TrimRight(p, ",")
		if p == "" || p == "N/A" {
			continue
		}
		t, err := parseFloat(p)
		if err != nil {
			return nil, die("ffprobe: bad packet time %s", pyRepr(p))
		}
		times = append(times, t)
	}
	slices.Sort(times)
	start, err := optFloat(v.StartTime)
	if err != nil {
		return nil, die("bad start_time %s", pyRepr(v.StartTime))
	}
	duration, err := optFloat(info.Format.Duration)
	if err != nil {
		return nil, die("bad duration %s", pyRepr(info.Format.Duration))
	}
	gaps := []float64{0}
	if len(times) > 1 {
		gaps = make([]float64, len(times)-1)
		for i := range gaps {
			gaps[i] = times[i+1] - times[i]
		}
	}
	lo, hi := minMax(gaps)
	mid := median(gaps)
	var fps any
	if len(times) > 1 {
		fps = round(1/mid, 3)
	}
	var created any
	if c := info.Format.Tags["creation_time"]; c != "" {
		created = c
	} else if c, ok := info.Format.Tags["com.apple.quicktime.creationdate"]; ok {
		created = c
	}
	abspath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	return newObj("path", abspath, "width", w, "height", h, "rotation", rotation, "start_time", start, "duration", duration,
		"frames", len(times), "fps_median", fps,
		"frame_gap_ms", newObj("min", round(1000*lo, 2), "median", round(1000*mid, 2), "max", round(1000*hi, 2)),
		"variable_frame_rate", len(times) > 1 && hi-lo > 0.002, "audio", audio, "created", created), nil
}

// Python's round(x, n): correct rounding of the exact binary value
func round(x float64, n int) float64 {
	if !finite(x) {
		return x
	}
	v, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', n, 64), 64)
	return v
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

type video struct {
	path          string
	width, height int
	start         float64
	duration      float64
	audio         bool
	noautorotate  bool
}

func videoOf(review *obj) video {
	v := review.obj("video")
	auto, ok := v.get("autorotate").(bool)
	return video{path: v.str("path"), width: int(v.num("width")), height: int(v.num("height")), start: v.num("start_time"),
		duration: v.num("duration"), audio: v.truth("audio"), noautorotate: ok && !auto}
}

// a phone held sideways can tag its video as turned when it isn't: then ignore the tag (new --no-autorotate)
func (v video) norotate() []string {
	if v.noautorotate {
		return []string{"-noautorotate"}
	}
	return nil
}

func floats(s string, n int, what string) ([]float64, error) {
	parts := strings.Split(s, ",")
	if n > 0 && len(parts) != n {
		return nil, die("%s needs %d numbers with commas, not %s", what, n, pyRepr(s))
	}
	out := make([]float64, len(parts))
	for i, p := range parts {
		v, err := parseFloat(p)
		if err != nil {
			return nil, die("%s: not a number: %s", what, pyRepr(p))
		}
		out[i] = v
	}
	return out, nil
}

func (v video) roiFilter(roi string, width int) ([]string, error) {
	var parts []string
	if roi != "" {
		r, err := floats(roi, 4, "--roi")
		if err != nil {
			return nil, err
		}
		fw, fh := float64(v.width), float64(v.height)
		cw := int(math.Floor(float64(int((r[2]-r[0])*fw))/2)) * 2
		ch := int(math.Floor(float64(int((r[3]-r[1])*fh))/2)) * 2
		parts = append(parts, fmt.Sprintf("crop=%d:%d:%d:%d", cw, ch, int(r[0]*fw), int(r[1]*fh)))
	}
	if width != 0 {
		parts = append(parts, fmt.Sprintf("scale=%d:-2", width))
	}
	return parts, nil
}

type frame struct {
	t  float64
	im *canvas
}

var ptsRx = regexp.MustCompile(`pts_time:\s*([-0-9.]+)`)

func readPPM(r *bufio.Reader) (*canvas, error) {
	var head [4]string
	for i := range head {
		var tok []byte
		for {
			c, err := r.ReadByte()
			if err != nil {
				return nil, err
			}
			if c == ' ' || c == '\n' || c == '\r' || c == '\t' {
				if len(tok) > 0 {
					break
				}
				continue
			}
			tok = append(tok, c)
		}
		head[i] = string(tok)
	}
	w, err1 := strconv.Atoi(head[1])
	h, err2 := strconv.Atoi(head[2])
	if head[0] != "P6" || err1 != nil || err2 != nil || w <= 0 || h <= 0 || w > 1<<15 || h > 1<<15 {
		return nil, fmt.Errorf("not a P6 picture")
	}
	rgb := make([]byte, w*h*3)
	if _, err := io.ReadFull(r, rgb); err != nil {
		return nil, err
	}
	im := newCanvas(w, h, 0, 0, 0)
	for i, j := 0, 0; i < len(rgb); i, j = i+3, j+4 {
		im.pix[j], im.pix[j+1], im.pix[j+2] = rgb[i], rgb[i+1], rgb[i+2]
	}
	return im, nil
}

// (video time, picture) for every frame shown in [start, end], or sampled at fps (fps 0 = every frame); most > 0 stops after that many
func (v video) grab(start, end, fps float64, roi string, width, most int) ([]frame, error) {
	filters, err := v.roiFilter(roi, width)
	if err != nil {
		return nil, err
	}
	if fps != 0 {
		filters = append([]string{"fps=" + fg(fps, 6)}, filters...)
	}
	// 8-bit RGB: phones record 10-bit HDR, which comes out as 16-bit PPM otherwise
	filters = append(filters, "format=rgb24", "showinfo")
	t0 := max(0.0, start)
	cmd := append([]string{"-v", "info", "-hide_banner"}, v.norotate()...)
	cmd = append(cmd, "-ss", ff(t0+v.start, 4), "-copyts", "-i", v.path, "-to", ff(end+v.start, 4),
		"-vf", strings.Join(filters, ","), "-fps_mode", "passthrough", "-an", "-f", "image2pipe", "-c:v", "ppm")
	if most > 0 {
		cmd = append(cmd, "-frames:v", strconv.Itoa(most))
	}
	cmd = append(cmd, "-")
	c := proc.Command("ffmpeg", cmd...)
	var errOut bytes.Buffer
	c.Stderr = &errOut
	pipe, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		return nil, die("ffmpeg: %v", err)
	}
	var images []*canvas
	r := bufio.NewReaderSize(pipe, 1<<20)
	for {
		im, err := readPPM(r)
		if err != nil {
			break
		}
		images = append(images, im)
	}
	_, _ = io.Copy(io.Discard, pipe)
	waitErr := c.Wait()
	var pairs []frame
	for i, m := range ptsRx.FindAllSubmatch(errOut.Bytes(), -1) {
		if i >= len(images) {
			break
		}
		t, err := parseFloat(string(m[1]))
		if err != nil {
			return nil, die("ffmpeg: bad frame time %s", pyRepr(string(m[1])))
		}
		t -= v.start
		if start-1e-3 <= t && t <= end+1e-3 {
			pairs = append(pairs, frame{t, images[i]})
		}
	}
	if len(pairs) == 0 && waitErr != nil {
		s := []rune(errOut.String())
		return nil, die("ffmpeg: %s", strings.ReplaceAll(string(s[max(0, len(s)-800):]), "\r\n", "\n"))
	}
	return pairs, nil
}

// raw output of one ffmpeg run over the whole video
func (v video) pipe(args ...string) ([]byte, error) {
	var out, errOut bytes.Buffer
	c := proc.Command("ffmpeg", args...)
	c.Stdout, c.Stderr = &out, &errOut
	if err := c.Run(); err != nil && out.Len() == 0 {
		return nil, die("ffmpeg: %v %s", err, strings.TrimSpace(errOut.String()))
	}
	return out.Bytes(), nil
}
