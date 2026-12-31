package matchreview

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"biobuzz/internal/proc"
	"biobuzz/internal/repo"
)

var havePython = sync.OnceValue(func() bool { return proc.Command("python", "-I", "-c", "import cv2, numpy").Run() == nil })

func needPython(t *testing.T) {
	if _, err := os.Stat(repo.Path("tools/match_review.py")); err != nil {
		t.Skip("tools/match_review.py is gone")
	}
	if !havePython() {
		t.Skip("no python with cv2")
	}
}

// the pixel work has to be cv2's to the bit, or glyphs taught by one tool read differently in the other
// (testdata/cv2.json has the checksums of cv2's answers, for a PC without it; MR_GOLD=1 writes them, from cv2 only)
func TestImageOpsAgainstCv2(t *testing.T) {
	sums := map[string]uint32{}
	if data, err := os.ReadFile("testdata/cv2.json"); err == nil {
		if err := json.Unmarshal(data, &sums); err != nil {
			t.Fatal(err)
		}
	}
	live := havePython()
	if len(sums) == 0 && !live {
		t.Fatal("no testdata/cv2.json and no cv2")
	}
	fresh := map[string]uint32{}
	dir := t.TempDir()
	rng := rand.New(rand.NewPCG(1, 2))
	type size struct{ w, h int }
	sizes := []size{{130, 60}, {37, 61}, {16, 24}, {32, 48}, {48, 48}, {5, 40}, {90, 130}, {11, 90}, {33, 25}, {200, 50}, {8, 12}, {64, 24}, {1, 1}, {1, 9}, {17, 1}, {2, 2}, {480, 270}, {15, 23}, {17, 25}}
	for range 80 {
		sizes = append(sizes, size{1 + rng.IntN(150), 1 + rng.IntN(90)})
	}
	var ims []*Img
	for i, s := range sizes {
		m := newImg(s.w, s.h, 3)
		for j := range m.Pix {
			m.Pix[j] = byte(rng.IntN(256))
		}
		if i%2 == 0 {
			// blobs like digits, not only noise
			for j := range m.Pix {
				x, y := j/3%s.w, j/3/s.w
				m.Pix[j] = byte(40 + 180*((x/5+y/7)%2) + rng.IntN(30))
			}
		}
		ims = append(ims, m)
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("in%d_%d_%d", i, s.h, s.w)), m.Pix, 0o644)
	}
	script := `
import sys, os, cv2, numpy as np
cv2.ipp.setUseIPP(False)
d = sys.argv[1]
for n in os.listdir(d):
    if not n.startswith('in'): continue
    i, h, w = [int(v) for v in n[2:].split('_')]
    im = np.fromfile(os.path.join(d, n), np.uint8).reshape(h, w, 3)
    g = cv2.cvtColor(im, cv2.COLOR_BGR2GRAY)
    big = cv2.resize(g, (w * 3, h * 3), interpolation=cv2.INTER_CUBIC)
    th, b = cv2.threshold(big, 0, 255, cv2.THRESH_BINARY + cv2.THRESH_OTSU)
    stats = cv2.connectedComponentsWithStats(b)[2][1:]
    for name, a in (('gray', g), ('cubic', big), ('bin', b),
                    ('area', cv2.resize(g, (16, 24), interpolation=cv2.INTER_AREA)),
                    ('linear', cv2.resize(im, (480, max(1, int(h * (480 / w))))))):
        a.tofile(os.path.join(d, '%s%d' % (name, i)))
    open(os.path.join(d, 'cc%d' % i), 'w').write(' '.join(','.join(str(v) for v in s[:4]) for s in stats))
`
	if live {
		if out, err := proc.Command("python", "-I", "-c", script, dir).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	for i, m := range ims {
		g := gray(m)
		big := resizeCubic(g, m.W*3, m.H*3)
		th := otsu(big)
		b := newImg(big.W, big.H, 1)
		for j, v := range big.Pix {
			if int(v) > th {
				b.Pix[j] = 255
			}
		}
		check := func(name string, got []byte) {
			if want, ok := sums[name+strconv.Itoa(i)]; ok && want != crc32.ChecksumIEEE(got) {
				t.Errorf("%s of %dx%d is not what cv2 gave when testdata/cv2.json was made", name, m.W, m.H)
			}
			if !live {
				return
			}
			want, err := os.ReadFile(filepath.Join(dir, name+strconv.Itoa(i)))
			if err != nil {
				t.Fatal(err)
			}
			fresh[name+strconv.Itoa(i)] = crc32.ChecksumIEEE(want)
			if !bytes.Equal(got, want) {
				n, most := 0, 0
				for j := range min(len(got), len(want)) {
					if d := abs(int(got[j]) - int(want[j])); d > 0 {
						n, most = n+1, max(most, d)
					}
				}
				t.Errorf("%s of %dx%d: %d of %d bytes differ, most by %d (lengths %d %d)", name, m.W, m.H, n, len(want), most, len(got), len(want))
				for j := range got {
					if got[j] != want[j] {
						t.Log("first at", j, "x", j%(m.W*3), "y", j/(m.W*3), "go", got[j], "cv2", want[j])
						break
					}
				}
			}
		}
		check("gray", g.Pix)
		check("cubic", big.Pix)
		check("bin", b.Pix)
		check("area", resizeArea(g, 16, 24).Pix)
		check("linear", resizeLinear(m, 480, max(1, int(float64(m.H)*(480/float64(m.W))))).Pix)
		var cc []string
		for _, c := range components(b) {
			cc = append(cc, fmt.Sprintf("%d,%d,%d,%d", c.x, c.y, c.w, c.h))
		}
		check("cc", []byte(strings.Join(cc, " ")))
	}
	if live && os.Getenv("MR_GOLD") != "" {
		data, _ := json.Marshal(fresh)
		os.WriteFile("testdata/cv2.json", append(data, '\n'), 0o644)
	}
}

const fakeMatches = `[{"tournamentLevel": "Quals", "matchNum": 1, "actualStartTime": "2026-11-14T10:00:00Z", "teams": [{"teamNumber": 1, "alliance": "Red"}]},
 {"tournamentLevel": "Quals", "matchNum": 2, "actualStartTime": null, "teams": [{"teamNumber": 2, "alliance": "Blue"}]}]`

const fakeTeams = `[{"teamNumber": 1, "stats": {"avg": 12.5, "name": "é"}}, {"teamNumber": 2, "stats": null}]`

func fakeScout(t *testing.T) *httptest.Server {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/v1/events/2026/EV/matches":
			io.WriteString(w, fakeMatches)
		case "/rest/v1/events/2026/EV/teams":
			io.WriteString(w, fakeTeams)
		default:
			http.Error(w, "no", 404)
		}
	}))
	old := scoutBase
	scoutBase = s.URL + "/rest/v1/events/"
	t.Cleanup(func() { s.Close(); scoutBase = old })
	return s
}

// content of every output file; pictures by name only (their pixels are checked above)
func snapshot(root string) map[string]string {
	out := map[string]string{}
	base := filepath.Join(root, "tuning-data")
	filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		data, _ := os.ReadFile(p)
		switch filepath.Ext(p) {
		case ".png":
			data = nil
		case ".npz":
			z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				return nil
			}
			var b bytes.Buffer
			for _, f := range z.File {
				r, _ := f.Open()
				x, _ := io.ReadAll(r)
				fmt.Fprintf(&b, "%s %x\n", f.Name, x)
			}
			data = b.Bytes()
		}
		out[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	return out
}

// two matches as `read` would write them, with misreads and gaps
func fakeOverlay() []byte {
	var b strings.Builder
	b.WriteString("t,timer_s,red,blue,conf\r\n")
	for _, at := range []float64{10, 400} {
		for i := range 170 {
			t := at + float64(i)
			timer := 150 - i
			if i > 38 {
				timer = 120 - (i - 38)
			}
			conf := 0.9
			if i%11 == 0 {
				conf = 0.3
			}
			if i%17 == 0 {
				timer = 7
			}
			fmt.Fprintf(&b, "%.2f,%d,%d,%d,%.2f\r\n", t, max(timer, 0), i/9, i/13, conf)
			if i%23 == 0 {
				fmt.Fprintf(&b, "%.2f,,,,0.60\r\n", t+0.5)
			}
		}
	}
	return []byte(b.String())
}

func realRuns(t *testing.T) (auto, tele string) {
	entries, _ := os.ReadDir(repo.Path("logs/RobotLog"))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), "-RedPark") {
			auto = filepath.FromSlash(repo.Path("logs/RobotLog", e.Name()))
		}
		if strings.HasSuffix(e.Name(), "-RedTeleOp") {
			tele = filepath.FromSlash(repo.Path("logs/RobotLog", e.Name()))
		}
	}
	if auto == "" || tele == "" {
		t.Skip("no real runs in logs/RobotLog")
	}
	return auto, tele
}

func firstDiff(a, b string) string {
	la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range max(len(la), len(lb)) {
		x, y := "<end>", "<end>"
		if i < len(la) {
			x = la[i]
		}
		if i < len(lb) {
			y = lb[i]
		}
		if x != y {
			return fmt.Sprintf("line %d of %d/%d\n  python %.300q\n  go     %.300q", i+1, len(la), len(lb), x, y)
		}
	}
	return "same lines"
}

func TestAgainstPython(t *testing.T) {
	t.Parallel()
	needPython(t)
	videoPath := filepath.FromSlash(repo.Path("tuning-data/videos/match-20261114.mp4"))
	if _, err := os.Stat(videoPath); err != nil {
		t.Skip("no real match video")
	}
	auto, tele := realRuns(t)
	srv := fakeScout(t)

	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "tools"), 0o755)
	for _, f := range []string{"match_review.py", "robot_log.py", "logdirs.py"} {
		src, err := os.ReadFile(repo.Path("tools", f))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(root, "tools", f), src, 0o644)
	}
	// python with FTCScout's host swapped for the fake one
	wrap := `import sys, urllib.request
sys.path.insert(0, sys.argv[1])
import match_review as m
m.cv2.ipp.setUseIPP(False)
real, fake = m.fetch, sys.argv[2]
m.fetch = lambda url: real(url.replace('https://api.ftcscout.org', fake))
sys.argv = [sys.argv[1] + '/match_review.py'] + sys.argv[3:]
m.main()`

	review := filepath.Join(root, "tuning-data", "match-reviews")
	broken := func() {
		os.MkdirAll(filepath.Join(review, "broken"), 0o755)
		os.WriteFile(filepath.Join(review, "broken", "review.json"), []byte("{nope"), 0o644)
		os.MkdirAll(filepath.Join(review, "ev"), 0o755)
		os.WriteFile(filepath.Join(review, "ev", "overlay-1.csv"), fakeOverlay(), 0o644)
	}
	cases := [][]string{
		{"new", "ev", videoPath, "--team", "1"},
		{"new", "noteam", videoPath},
		{"sheet", "ev", "10", "40", "--every", "7.5"},
		{"sheet", "ev", "50", "54", "--every", "2", "--roi", "0.4,0.05,0.2,0.2"},
		{"audio", "ev"},
		{"overlay", "ev", "--timer", "0.45107,0.09048,0.06626,0.07143", "--red", "0.45107,0.09048,0.01784,0.07143", "--blue", "0.47655,0.09048,0.04077,0.07143"},
		{"read", "ev"},
		{"glyphs", "ev", "60"},
		{"teach", "ev", "49", "timer=148"},
		{"teach", "ev", "60", "timer=137", "red=1", "blue=37"},
		{"teach", "ev", "88", "timer=109"},
		{"teach", "ev", "101", "timer=056"},
		{"teach", "ev", "105", "timer=052", "blue=52"},
		{"teach", "ev", "105", "timer=05"},
		{"read", "ev"},
		{"read", "ev", "--fps", "0.7"},
		{"read", "ev", "--fps", "4"},
		{"read", "ev"},
		{"matches", "ev"},
		{"matches", "ev", "--min-conf", "0.8"},
		{"match", "ev", "1", "--auto-run", auto, "--teleop-run", tele, "--alliance", "red", "--auto-lag", "0.5", "--label", "it's us"},
		{"match", "ev", "2", "--video", "0", "--auto-start", "5", "--teleop-start", "43", "--end", "163"},
		{"matches", "ev", "--video", "1"},
		{"matches", "ev", "--video", "1", "--min-conf", "0.7"},
		{"match", "ev", "1", "--video", "0", "--auto-start", "8", "--teleop-start", "46", "--end", "166"},
		{"field", "ev", "1", "--corners", "290,770;1640,765;1255,365;665,365"},
		{"track", "ev", "1", "--every", "9"},
		{"follow", "ev", "1", "60", "--box", "960,470,115,105", "--to", "62", "--label", "bot"},
		{"timeline", "ev", "1"},
		{"timeline", "ev", "2"},
		{"scout", "ev", "EV"},
		{"sheet", "ev", "500", "505"},
		{"glyphs", "ev", "900"},
		{"sheet", "nope", "0", "1"},
		{"sheet", "ev", "0", "1", "--video", "3"},
		{"sheet", "ev", "0", "1", "--roi", "1,2,3"},
		{"timeline", "ev", "9"},
		{"track", "ev", "2"},
		{"field", "ev", "1", "--corners", "1,2;3,4"},
		{"sheet", "broken", "0", "1"},
		{"sheet", "ev", "a", "1"},
		{"new", "x"},
		{},
		{"-h"},
		{"match", "-h"},
		{"overlay", "ev"},
		{"matches", "ev", "--auto", "x"},
		{"read", "ev", "extra"},
	}
	type result struct {
		out, errs string
		code      int
		files     map[string]string
	}
	runAll := func(python bool) []result {
		os.RemoveAll(filepath.Join(root, "tuning-data"))
		broken()
		var all []result
		for _, args := range cases {
			var r result
			began := time.Now()
			if python {
				c := proc.Command("python", append([]string{"-I", "-X", "utf8", "-c", wrap, filepath.Join(root, "tools"), srv.URL}, args...)...)
				c.Env = append(os.Environ(), "NO_PROXY=*")
				var o, e bytes.Buffer
				c.Stdout, c.Stderr = &o, &e
				c.Run()
				r = result{o.String(), e.String(), c.ProcessState.ExitCode(), nil}
			} else {
				var o, e bytes.Buffer
				r.code = run(env{&o, &e, root}, args)
				r.out, r.errs = o.String(), e.String()
			}
			r.out = strings.ReplaceAll(r.out, "\r\n", "\n")
			r.errs = strings.ReplaceAll(r.errs, "\r\n", "\n")
			if len(args) > 0 && slices.Contains([]string{"read", "sheet", "audio", "track", "follow", "matches", "timeline"}, args[0]) && r.code == 0 {
				t.Logf("%.2f s python=%v %s", time.Since(began).Seconds(), python, strings.Join(args[:min(len(args), 4)], " "))
			}
			r.files = snapshot(root)
			all = append(all, r)
		}
		return all
	}
	py := runAll(true)
	got := runAll(false)
	seen := map[string]bool{}
	for i, args := range cases {
		p, g := py[i], got[i]
		name := strings.Join(args, " ")
		if p.code != g.code {
			t.Errorf("%s: exit python %d go %d\n%s\n%s", name, p.code, g.code, p.errs, g.errs)
		}
		follow := len(args) > 0 && args[0] == "follow"
		if p.out != g.out && !follow {
			t.Errorf("%s: stdout %s", name, firstDiff(p.out, g.out))
		}
		// a python traceback is one line here
		if p.errs != g.errs && !strings.HasPrefix(p.errs, "Traceback") {
			t.Errorf("%s: stderr %s", name, firstDiff(p.errs, g.errs))
		}
		var keys []string
		for k := range p.files {
			keys = append(keys, k)
		}
		for k := range g.files {
			if _, ok := p.files[k]; !ok {
				keys = append(keys, k)
			}
		}
		slices.Sort(keys)
		for _, k := range keys {
			a, ina := p.files[k]
			b, inb := g.files[k]
			// cv2's MIL tracker is random, only the shape of its table can be compared
			if strings.Contains(k, "follow") && strings.HasSuffix(k, ".csv") {
				a, b = fmt.Sprint(strings.Count(a, "\n")), fmt.Sprint(strings.Count(b, "\n"))
			}
			if (ina != inb || a != b) && !seen[k] {
				seen[k] = true
				t.Errorf("after %s: %s (python %v, go %v) %s", name, k, ina, inb, firstDiff(a, b))
			}
		}
	}
	for k, v := range got[len(got)-1].files {
		t.Logf("%s %d bytes", k, len(v))
	}
	if d := got[slices.IndexFunc(cases, func(c []string) bool { return len(c) > 3 && c[0] == "matches" && c[2] == "--video" })].out; d != "" {
		t.Log(d)
	}
	for i, args := range cases {
		if len(args) > 0 && args[0] == "follow" {
			t.Log("python follow:\n" + py[i].files["match-reviews/ev/match1-follow-bot.csv"])
			t.Log("go follow:\n" + got[i].files["match-reviews/ev/match1-follow-bot.csv"])
		}
	}
	if keep := os.Getenv("MR_KEEP"); keep != "" {
		os.CopyFS(keep, os.DirFS(filepath.Join(root, "tuning-data")))
	}
}

func TestHelpAgainstPython(t *testing.T) {
	needPython(t)
	for _, sub := range strings.Fields("new sheet audio overlay glyphs teach read matches match field track follow timeline scout") {
		c := proc.Command("python", "-I", "-X", "utf8", repo.Path("tools/match_review.py"), sub, "-h")
		c.Env = append(os.Environ(), "COLUMNS=80")
		want, err := c.Output()
		if err != nil {
			t.Fatal(err)
		}
		var o, e bytes.Buffer
		run(env{&o, &e, t.TempDir()}, []string{sub, "-h"})
		if got, py := o.String(), strings.ReplaceAll(string(want), "\r\n", "\n"); strings.ReplaceAll(got, "\r\n", "\n") != py {
			t.Errorf("%s -h: %s", sub, firstDiff(py, got))
		}
	}
}

func TestJSONRoundTrip(t *testing.T) {
	// guards the review.json writer against Go's own reader
	root := t.TempDir()
	dir := filepath.Join(root, "tuning-data", "match-reviews", "x")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "review.json"), []byte(`{"team": null, "videos": [], "overlay": {}, "matches": {"1": {"auto_start": 1e-7, "label": "é \" \\"}}}`), 0o644)
	var o, e bytes.Buffer
	if code := run(env{&o, &e, root}, []string{"match", "x", "1", "--end", "3"}); code != 0 {
		t.Fatal(e.String())
	}
	data, _ := os.ReadFile(filepath.Join(dir, "review.json"))
	if !json.Valid(data) || !strings.Contains(string(data), `"auto_start": 1e-07`) || !strings.Contains(string(data), `\u00e9`) {
		t.Fatal(string(data))
	}
}
