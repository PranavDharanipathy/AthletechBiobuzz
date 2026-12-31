package matchreview

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"biobuzz/internal/proc"
)

// digits draws a number 5 times the size of the label font, bright on dark
func digits(m *Img, x, y int, s string) {
	for _, r := range s {
		for row, bits := range glyphs[r] {
			for col := range 5 {
				if bits&(16>>col) != 0 {
					m.fill(x+col*5, y+row*5, x+col*5+4, y+row*5+4, colour{240, 240, 240})
				}
			}
		}
		x += 32
	}
}

type board struct{ timer, red, blue int }

// boardAt is the scoreboard at a time: a match from 5 s, AUTO 30 s, 8 s of break, TELEOP
func boardAt(t float64) board {
	e := max(t-5, 0)
	timer := 150 - int(e)
	if e >= 30 {
		timer = 120
	}
	if e >= 38 {
		timer = 120 - int(e-38)
	}
	return board{timer, int(e / 7), int(e / 11)}
}

// the whole way from a video to a match: overlay, teach, read, matches, track, on a video with a clock of its own
func TestScoreboardVideo(t *testing.T) {
	t.Parallel()
	needFFmpeg(t)
	const w, h, fps, seconds = 400, 120, 10, 60
	var raw bytes.Buffer
	for i := range fps * seconds {
		m := newImg(w, h, 3)
		m.fill(0, 0, w, h, colour{60, 40, 30})
		b := boardAt(float64(i) / fps)
		digits(m, 20, 40, fmt.Sprintf("%d%02d", b.timer/60, b.timer%60))
		digits(m, 160, 40, strconv.Itoa(b.red))
		digits(m, 280, 40, strconv.Itoa(b.blue))
		raw.Write(m.Pix)
	}
	root := t.TempDir()
	path := filepath.Join(root, "le match é.mp4")
	c := proc.Command("ffmpeg", "-v", "error", "-y", "-f", "rawvideo", "-pix_fmt", "bgr24", "-s", fmt.Sprintf("%dx%d", w, h), "-r", strconv.Itoa(fps), "-i", "-",
		"-f", "lavfi", "-i", "aevalsrc='(0.001+0.6*between(t,20,21.5)+0.7*between(t,40,42))*sin(2*PI*600*t)':d=60:s=8000",
		"-vf", "select='not(eq(mod(n,13),5)+between(n,250,262))',setpts=PTS+0.4/TB", "-fps_mode", "passthrough", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-crf", "14", "-g", "40", "-c:a", "aac", path)
	c.Stdin = &raw
	if out, err := c.CombinedOutput(); err != nil {
		t.Skip("this ffmpeg can't make the video: ", string(out))
	}
	do := func(args ...string) string {
		t.Helper()
		var o, e bytes.Buffer
		if code := run(env{&o, &e, root}, args); code != 0 {
			t.Fatalf("%v: exit %d %s", args, code, e.String())
		}
		return o.String()
	}
	do("new", "m", path, "--team", "7")
	do("overlay", "m", "--timer", "0.03,0.25,0.26,0.5", "--red", "0.38,0.25,0.18,0.5", "--blue", "0.68,0.25,0.18,0.5")
	var known string
	for _, at := range []float64{3, 7.5, 13.5, 14.5, 16.5, 18.5, 19.5, 20.5, 21.5, 22.5, 24.5} {
		b := boardAt(at)
		known = do("teach", "m", strconv.FormatFloat(at, 'f', -1, 64), fmt.Sprintf("timer=%d%02d", b.timer/60, b.timer%60), fmt.Sprintf("red=%d", b.red), fmt.Sprintf("blue=%d", b.blue))
	}
	for _, d := range "0123456789" {
		if !strings.Contains(known, string(d)+" x") {
			t.Fatalf("digit %c was never taught: %s", d, known)
		}
	}
	if out := do("glyphs", "m", "30"); !strings.Contains(out, "timer: 3 pieces\nred: 1 pieces\nblue: 1 pieces\n") {
		t.Fatal(out)
	}
	do("read", "m", "--fps", "2")
	dir := filepath.Join(root, "tuning-data", "match-reviews", "m")
	all, err := rows(filepath.Join(dir, "overlay-0.csv"), "t", "timer_s", "red", "blue", "conf")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < 116 {
		t.Fatal(len(all), "rows")
	}
	wrong := 0
	for _, x := range all {
		at, _ := strconv.ParseFloat(x["t"], 64)
		// 1.3 s of pictures are missing there, any of the two sides is right
		if at > 24.4 && at < 26.8 {
			continue
		}
		// the nearest frame there is, which can be the one before
		ok := false
		for _, near := range []float64{-0.1, 0, 0.1, 0.2} {
			b := boardAt(at + near)
			ok = ok || x["timer_s"] == strconv.Itoa(b.timer) && x["red"] == strconv.Itoa(b.red) && x["blue"] == strconv.Itoa(b.blue)
		}
		if !ok {
			wrong++
			t.Logf("%v, should be %+v", x, boardAt(at))
		}
	}
	if wrong > 0 {
		t.Errorf("%d of %d rows read wrong", wrong, len(all))
	}
	first, _ := os.ReadFile(filepath.Join(dir, "overlay-0.csv"))
	do("read", "m", "--fps", "2")
	if again, _ := os.ReadFile(filepath.Join(dir, "overlay-0.csv")); string(again) != string(first) {
		t.Error("read twice, not the same: ", firstDiff(string(first), string(again)))
	}
	if out := do("matches", "m"); !strings.HasPrefix(out, "match 1: AUTO from video 5.0 s, TELEOP from 43.0 s\n1 matches") {
		t.Error(out)
	}
	if out := do("audio", "m"); !strings.HasPrefix(out, "2 loud") {
		t.Error(out)
	}
	if err := os.CopyFS(filepath.Join(root, "run"), os.DirFS("testdata/run")); err != nil {
		t.Fatal(err)
	}
	do("match", "m", "1", "--auto-run", filepath.Join(root, "run"))
	do("field", "m", "1", "--corners", "40,110;360,110;300,20;100,20")
	if out := do("track", "m", "1", "--every", "4"); strings.Count(out, ".png") != 1 {
		t.Error(out)
	}
	table, err := os.ReadFile(filepath.Join(dir, "match1-track.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.ReplaceAll(trackTable, "\n", "\r\n"); string(table) != want {
		t.Errorf("track: %s\n%q", firstDiff(want, string(table)), table)
	}
	if out := do("follow", "m", "1", "6", "--box", "10,30,110,55", "--to", "12", "--label", "clock"); strings.Count(out, "clock") != 2 {
		t.Error(out)
	}
}

// python's numbers for this run and these corners
const trackTable = `period,t_match,t_video,x,y,px,py
auto,0.00,5.00,23.0,97.9,123,40
auto,4.00,9.00,31.0,92.3,134,43
auto,8.00,13.00,39.0,86.7,146,46
auto,12.00,17.00,47.0,81.1,158,49
auto,16.00,21.00,55.0,75.5,171,53
auto,20.00,25.00,63.0,69.9,185,56
auto,24.00,29.00,71.0,64.3,198,59
auto,28.00,33.00,79.0,58.7,212,63
`
