package limelight

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"biobuzz/internal/proc"
	"biobuzz/internal/repo"
)

type fake struct {
	mu      sync.Mutex
	log     []string
	index   int
	reads   int
	fail    string            // a path that answers 500
	answers map[string]string // a path that answers this instead
	slow    time.Duration     // between pieces of an answer
}

func (f *fake) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log, f.index, f.reads, f.fail, f.answers, f.slow = nil, 2, 0, "", nil, 0
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	if r.URL.Path != "/status" {
		f.log = append(f.log, fmt.Sprintf("%s %s %q %q", r.Method, r.RequestURI, r.Header.Get("Content-Type"), body))
	}
	if r.URL.Path == f.fail {
		http.Error(w, "no", 500)
		return
	}
	if text, ok := f.answers[r.URL.Path]; ok {
		if f.slow == 0 {
			io.WriteString(w, text)
			return
		}
		for i := range len(text) {
			w.Write([]byte{text[i]})
			w.(http.Flusher).Flush()
			time.Sleep(f.slow)
		}
		return
	}
	switch r.URL.Path {
	case "/status":
		fmt.Fprintf(w, `{"pipelineIndex": %d, "fps": 89.6, "temp": 54, "name": "limelight \u00e9"}`, f.index)
	case "/results":
		f.reads++
		switch f.reads % 3 {
		case 0:
			fmt.Fprintf(w, `{"pID": %d, "v": 0, "tx": 0, "ty": 0, "ta": 0, "cl": 11, "tl": 12}`, f.index)
		case 1:
			fmt.Fprintf(w, `{"Results": {"pID": %d, "v": 1, "tx": 3.5, "ty": -2.25, "ta": 0.12345, "cl": 11.5, "tl": 12, "Retro": [{}, {}], "Fiducial": [], "Detector": [{"class": "pollen", "conf": 0.5}, {"class": "nectar", "conf": 0.91}], "PythonOut": [1, 2.5, -3, 0, 0, 0, 0, 0, 9]}}`, f.index)
		default:
			fmt.Fprintf(w, `{"pID": %d, "v": 1, "tx": "nan", "ty": 1e3, "cl": 1, "tl": 2}`, f.index)
		}
	case "/pipeline-atindex":
		i, _ := strconv.Atoi(r.URL.Query().Get("index"))
		if i == 7 {
			return
		}
		fmt.Fprintf(w, `{"desc": "Pollen  Yellow #%d!", "exposure": 1200, "sensor_gain": 15.0, "area": [0.5, 100], "note": "%s", "crosshair": {"b": 1, "a": null}}`, i, strings.Repeat("x", 120))
	case "/pipeline-switch":
		f.index, _ = strconv.Atoi(r.URL.Query().Get("index"))
		io.WriteString(w, "OK")
	case "/snapshotmanifest":
		io.WriteString(w, `["a.png", "b.png"]`)
	}
}

func serve(t *testing.T) *fake {
	l, err := net.Listen("tcp", "127.0.0.1:5807")
	if err != nil {
		t.Skip("port 5807 is taken: ", err)
	}
	f := &fake{}
	s := &http.Server{Handler: f}
	go s.Serve(l)
	t.Cleanup(func() { s.Close() })
	f.reset()
	return f
}

var stamped = regexp.MustCompile(`\d{8}_\d{6}`)

var times = regexp.MustCompile(`(?m)^\d+\.\d{3},`)

func norm(s string) string {
	return stamped.ReplaceAllString(strings.ReplaceAll(s, "\r\n", "\n"), "STAMP")
}

// tree is every file under dir with its bytes, stamps and times blanked
func tree(dir string) string {
	var b strings.Builder
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".py") || strings.HasSuffix(p, ".pyc") {
			return nil
		}
		data, _ := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		fmt.Fprintf(&b, "== %s\n%q\n", stamped.ReplaceAllString(rel, "STAMP"), times.ReplaceAllString(string(data), "T,"))
		return nil
	})
	return b.String()
}

func scratch(t *testing.T) string {
	dir := t.TempDir()
	assets := filepath.Join(dir, "TeamCode", "src", "main", "assets", "limelight")
	for _, d := range []string{assets, filepath.Join(dir, "tools")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"p1_color.json": "{\"a\": 1}\n", "p0_tags.py": "def runPipeline():\n  pass\n", "p0_x.json": "{}", "notes.txt": "no"} {
		os.WriteFile(filepath.Join(assets, name), []byte(body), 0o644)
	}
	if src, err := os.ReadFile(repo.Path("tools/limelight.py")); err == nil {
		os.WriteFile(filepath.Join(dir, "tools", "limelight.py"), src, 0o644)
	}
	return dir
}

func runGo(root, input string, args ...string) (string, string, int) {
	var out, errs bytes.Buffer
	code := run(env{out: &out, err: &errs, in: strings.NewReader(input), root: root}, args)
	return out.String(), errs.String(), code
}

func runPy(root, input string, args ...string) (string, string, int) {
	c := proc.Command("python", append([]string{"-I", "-X", "utf8", filepath.Join(root, "tools", "limelight.py")}, args...)...)
	c.Stdin = strings.NewReader(input)
	c.Env = append(os.Environ(), "NO_PROXY=*")
	var out, errs bytes.Buffer
	c.Stdout, c.Stderr = &out, &errs
	c.Run()
	return out.String(), errs.String(), c.ProcessState.ExitCode()
}

const goldenFile = "testdata/python.json"

// what the test machine's slashes and line ends would change
func portable(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, `\\r\\n`, `\\n`), `\r\n`, `\n`)
	return regexp.MustCompile(`\\+`).ReplaceAllString(s, "/")
}

// Every case against testdata/python.json, which is what tools/limelight.py answered; with python here also against it now.
// LL_GOLD=1 writes the file, from python only.
func TestAgainstPython(t *testing.T) {
	t.Setenv("LIMELIGHT_HOST", "")
	live := exec.Command("python", "-V")
	proc.Hide(live)
	_, gone := os.Stat(repo.Path("tools/limelight.py"))
	python := gone == nil && live.Run() == nil
	golden, fresh := map[string]string{}, map[string]string{}
	if data, err := os.ReadFile(goldenFile); err == nil {
		if err := json.Unmarshal(data, &golden); err != nil {
			t.Fatal(err)
		}
	} else if !python {
		t.Fatal(err)
	}
	f := serve(t)
	h := []string{"--host", "127.0.0.1"}
	const result = `{"Results": {"pID": 1, "v": true, "tx": null, "ty": "7.126", "ta": 1e400, "cl": null, "tl": 1.25, "Retro": [], "Fiducial": [1], "Detector": [{"class": null}, {"conf": 0}], "PythonOut": [true, null, "x", 1e22, -0.004, NaN]}}`
	settings := `{"b": 1.50, "a": "\ud83e\udd16 \ud800 \u00e9", "Z": -0.0, "big": 123456789012345678901234567890, "exposure": 1e-7, "deep": {"y": [], "x": {}}, "exposure ": Infinity, "desc": " --\u00c9t\u00e9 9-- "}`
	cases := []struct {
		input, fail string
		args        []string
		answers     map[string]string
	}{
		{args: []string{"find"}}, {args: []string{"status"}}, {args: []string{"results"}}, {args: []string{"results", "--raw"}},
		{args: []string{"switch", "9"}}, {args: []string{"get"}}, {args: []string{"get", "EXP"}}, {args: []string{"get", "--index", "7"}},
		{args: []string{"set", "exposure=1200", "name=abc", "x=[1,2.0]", "exposure=5"}}, {args: []string{"set", "a=1e99", "--save"}},
		{args: []string{"set", "bad"}},
		{args: []string{"sweep", "exposure", "300", "900", "300", "--settle", "0", "--samples", "4"}},
		{args: []string{"sweep", "nokey", "1", "0", "-0.5", "--settle", "0", "--samples", "3"}},
		{args: []string{"sweep", "x", "1", "2", "0"}},
		{args: []string{"record", "0.3", "--hz", "1000", "--out", "rec.csv"}},
		{args: []string{"inputs", "100", "1.5", "-3"}},
		{args: []string{"pull", "0"}}, {args: []string{"pull", "5"}}, {args: []string{"pull", "all"}},
		{input: "n\n", args: []string{"push"}}, {input: "Y\n", args: []string{"push"}}, {args: []string{"push", "--yes"}},
		{args: []string{"snap", "a b/c?&é"}}, {args: []string{"snaps"}}, {args: []string{"urls"}},
		{fail: "/results", args: []string{"results"}}, {fail: "/reload-pipeline", args: []string{"push", "--yes"}},
		{args: []string{}}, {args: []string{"zz"}}, {args: []string{"-h"}}, {args: []string{"sweep", "-h"}},
		{args: []string{"sweep", "exposure", "3", "1", "-1e0", "--settle", "0", "--samples", "0"}},
		{args: []string{"sweep", "exposure", "0.1", "0.3", "0.1", "--settle", "0", "--samples", "1"}},
		{args: []string{"sweep", "exposure", "2", "1", "1"}}, {args: []string{"set", "=1", "a=b=c", "a", "b"}}, {args: []string{"set", "n=NaN", "u=\"\\ud800\"", "t= 1 ", "s=01", "l=[1, 2", "big=100000000000000000000"}},
		{args: []string{"get", "--index", "-1"}}, {args: []string{"switch", "-3"}}, {args: []string{"inputs", "1e400", "-0", "nan", "1_0", "0.1"}}, {args: []string{"inputs", "0x1"}},
		{args: []string{"pull", "x"}}, {args: []string{"pull", " 3 "}}, {args: []string{"pull", "-1"}}, {input: "\r\n", args: []string{"push"}}, {input: " y \r\n", args: []string{"push", "--yes"}}, {input: "", args: []string{"push"}},
		{input: "y", args: []string{"push", "TeamCode/src/main/assets/limelight/p0_tags.py", "TeamCode/src/main/assets/limelight/p1_color.json"}}, {args: []string{"push", "--yes", "p12_x.json"}},
		{args: []string{"results"}, answers: map[string]string{"/results": result}}, {args: []string{"results", "--raw"}, answers: map[string]string{"/results": result}},
		{args: []string{"results"}, answers: map[string]string{"/results": `[1, 2]`}}, {args: []string{"results"}, answers: map[string]string{"/results": ""}}, {args: []string{"results"}, answers: map[string]string{"/results": `{"Results": 3, "pID": "a", "v": 1.0, "tx": 1e5}`}},
		{args: []string{"results"}, answers: map[string]string{"/results": `{"v": 1, "tx": 2.675, "ty": -0.125, "ta": 0.0005, "cl": 0.25, "tl": 0.2`}},
		{args: []string{"get"}, answers: map[string]string{"/pipeline-atindex": settings}}, {args: []string{"get", "É"}, answers: map[string]string{"/pipeline-atindex": settings}},
		{args: []string{"get"}, answers: map[string]string{"/pipeline-atindex": " not json \n"}}, {args: []string{"get"}, answers: map[string]string{"/pipeline-atindex": `[1.0, "a'b", null, true]`}},
		{args: []string{"pull", "4"}, answers: map[string]string{"/pipeline-atindex": settings}}, {args: []string{"pull", "4"}, answers: map[string]string{"/pipeline-atindex": `{"desc": null}`}}, {args: []string{"pull", "4"}, answers: map[string]string{"/pipeline-atindex": `{"desc": "!!"}`}},
		{args: []string{"push", "--yes"}, answers: map[string]string{"/pipeline-atindex": settings}}, {args: []string{"push", "--yes"}, answers: map[string]string{"/pipeline-atindex": ""}},
		{args: []string{"sweep", "exposure", "1", "1", "1", "--settle", "0", "--samples", "1"}, answers: map[string]string{"/pipeline-atindex": settings}},
		{args: []string{"status"}, answers: map[string]string{"/status": "[]"}}, {args: []string{"status"}, answers: map[string]string{"/status": "\ufeff{}"}}, {args: []string{"status"}, answers: map[string]string{"/status": "{}"}},
		{args: []string{"get"}, answers: map[string]string{"/status": `{"fps": 1}`}}, {args: []string{"get"}, answers: map[string]string{"/status": `{"pipelineIndex": "4"}`}}, {args: []string{"snaps"}, answers: map[string]string{"/snapshotmanifest": ""}},
		{args: []string{"--time", "2", "urls"}}, {args: []string{"--ti=2", "urls"}}, {args: []string{"--timeout", "x", "urls"}}, {args: []string{"set", "--sa", "a=1"}}, {args: []string{"set", "a=1", "--save", "b=2"}}, {args: []string{"results", "--raw=1"}},
		{args: []string{"sweep", "a", "1", "2"}}, {args: []string{"switch", "x"}}, {args: []string{"get", "a", "b"}},
		{args: []string{"--zz", "urls"}}, {args: []string{"set"}},
	}
	for _, c := range cases {
		args := append(append([]string{}, h...), c.args...)
		name := strings.Join(c.args, " ")
		id := fmt.Sprintf("%s | %q %s %v", name, c.input, c.fail, c.answers)
		var got [2]string
		var trace bool
		for i, call := range []func(string, string, ...string) (string, string, int){runPy, runGo} {
			if i == 0 && !python {
				continue
			}
			root := scratch(t)
			f.reset()
			f.fail, f.answers = c.fail, c.answers
			cwd, _ := os.Getwd()
			os.Chdir(root)
			out, errs, code := call(root, c.input, args...)
			os.Chdir(cwd)
			if i == 0 {
				trace = strings.HasPrefix(errs, "Traceback")
			}
			// the record loop's sample count depends on the clock
			text := fmt.Sprintf("exit %d\nOUT %s\nERR %s\n%s\n%s", code, norm(out), norm(errs), strings.Join(f.log, "\n"), tree(root))
			if len(c.args) > 0 && c.args[0] == "record" {
				text = fmt.Sprintf("exit %d\nrecorded %v", code, strings.Contains(out, "target lost"))
				rec, _ := os.ReadFile(filepath.Join(root, "rec.csv"))
				rows := strings.SplitAfter(times.ReplaceAllString(string(rec), "T,"), "\n")
				text += fmt.Sprintf("\n%q", rows[:min(len(rows), 4)])
			}
			got[i] = portable(strings.ReplaceAll(strings.ReplaceAll(text, strings.ReplaceAll(root, `\`, `\\`), "ROOT"), root, "ROOT"))
		}
		if python {
			if trace {
				// one line here instead of the traceback
				got[0] = traced.ReplaceAllString(got[0], "ERR ...\n$1")
				got[1] = traced.ReplaceAllString(got[1], "ERR ...\n$1")
			}
			fresh[id] = got[0]
			if got[0] != got[1] {
				t.Errorf("%s differs\n--- python\n%s\n--- go\n%s", id, got[0], got[1])
			}
		}
		if want, ok := golden[id]; !ok && os.Getenv("LL_GOLD") == "" {
			t.Errorf("%s is not in %s", id, goldenFile)
		} else if ok {
			if strings.Contains(want, "ERR ...\n") {
				got[1] = traced.ReplaceAllString(got[1], "ERR ...\n$1")
			}
			if got[1] != want {
				t.Errorf("%s is not what python gave\n--- python\n%s\n--- go\n%s", id, want, got[1])
			}
		}
	}
	if python && os.Getenv("LL_GOLD") != "" {
		data, _ := json.MarshalIndent(fresh, "", " ")
		os.MkdirAll("testdata", 0o755)
		os.WriteFile(goldenFile, append(data, '\n'), 0o644)
	}
	t.Logf("%d cases compared", len(cases))
}

// from ERR to the camera's log
var traced = regexp.MustCompile(`(?s)ERR .*?\n((?:GET|POST) |\n== |\n$)`)

// a big transfer may take longer than --timeout as long as it keeps moving; one that stops is an error
func TestTimeoutIsForEachStep(t *testing.T) {
	t.Setenv("LIMELIGHT_HOST", "")
	f := serve(t)
	f.answers = map[string]string{"/snapshotmanifest": `["` + strings.Repeat("a", 30) + `"]`}
	f.slow = 30 * time.Millisecond
	out, errs, code := runGo(t.TempDir(), "", "--host", "127.0.0.1", "--timeout", "0.6", "snaps")
	if code != 0 || !strings.Contains(out, "aaa") {
		t.Fatal(code, errs)
	}
	f.slow = 1500 * time.Millisecond
	began := time.Now()
	_, errs, code = runGo(t.TempDir(), "", "--host", "127.0.0.1", "--timeout", "0.6", "snaps")
	if code != 1 || !strings.Contains(errs, "could not reach the Limelight") || time.Since(began) > 1400*time.Millisecond {
		t.Fatal(code, errs, time.Since(began))
	}
}

// Ctrl-C in the middle of a sweep has to put the setting back
func TestStopRestores(t *testing.T) {
	t.Setenv("LIMELIGHT_HOST", "")
	f := serve(t)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(700*time.Millisecond, cancel)
	var out, errs bytes.Buffer
	code := run(env{out: &out, err: &errs, in: strings.NewReader(""), root: t.TempDir(), stop: ctx}, []string{"--host", "127.0.0.1", "sweep", "exposure", "1", "900", "1", "--settle", "0.05", "--samples", "1"})
	f.mu.Lock()
	last := f.log[len(f.log)-1]
	f.mu.Unlock()
	if code != 130 || !strings.Contains(last, "update-pipeline") || !strings.Contains(last, "1200") || !strings.Contains(out.String(), "restored exposure = 1200") {
		t.Fatal(code, last, out.String(), errs.String())
	}
	for _, args := range [][]string{{"watch", "--hz", "50"}, {"record", "9", "--out", filepath.Join(t.TempDir(), "r.csv")}, {"push"}} {
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(400*time.Millisecond, cancel)
		in, hold := io.Pipe()
		defer hold.Close()
		out.Reset()
		began := time.Now()
		code := run(env{out: &out, err: &errs, in: in, root: scratch(t), stop: ctx}, append([]string{"--host", "127.0.0.1"}, args...))
		want := map[string]int{"watch": 0, "record": 130, "push": 130}[args[0]]
		if code != want || time.Since(began) > 3*time.Second {
			t.Fatal(args, code, time.Since(began), out.String(), errs.String())
		}
	}
}

func TestBrokenFileLeavesCameraAlone(t *testing.T) {
	t.Setenv("LIMELIGHT_HOST", "")
	f := serve(t)
	root := scratch(t)
	os.WriteFile(filepath.Join(root, "TeamCode", "src", "main", "assets", "limelight", "p3_bad.json"), []byte("{oops"), 0o644)
	_, errs, code := runGo(root, "", "--host", "127.0.0.1", "push", "--yes")
	if code != 1 || !strings.Contains(errs, "nothing was pushed") {
		t.Fatal(code, errs)
	}
	if _, errs, code := runGo(root, "", "--host", "127.0.0.1", "push", "--yes", filepath.Join(root, "p3_gone.py"), filepath.Join(root, "TeamCode/src/main/assets/limelight/p1_color.json")); code != 1 {
		t.Fatal(code, errs)
	}
	for _, l := range f.log {
		if strings.HasPrefix(l, "POST") {
			t.Fatal("camera was changed: ", l)
		}
	}
}

func TestHelpAgainstPython(t *testing.T) {
	if _, err := os.Stat(repo.Path("tools/limelight.py")); err != nil {
		t.Skip("tools/limelight.py is gone")
	}
	for _, sub := range strings.Fields("find status results watch switch get set sweep record inputs pull push snap snaps urls") {
		c := proc.Command("python", "-I", "-X", "utf8", repo.Path("tools/limelight.py"), sub, "-h")
		c.Env = append(os.Environ(), "COLUMNS=80")
		want, err := c.Output()
		if err != nil {
			t.Skip("no python")
		}
		var o, e bytes.Buffer
		run(env{out: &o, err: &e, root: t.TempDir()}, []string{sub, "-h"})
		if got, py := strings.ReplaceAll(o.String(), "\r\n", "\n"), strings.ReplaceAll(string(want), "\r\n", "\n"); got != py {
			t.Errorf("%s -h:\npython %q\ngo     %q", sub, py, got)
		}
	}
}

func TestNobodyThere(t *testing.T) {
	old := restPort
	defer func() { restPort = old }()
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	restPort = l.Addr().(*net.TCPAddr).Port
	l.Close()
	_, errs, code := runGo(t.TempDir(), "", "--host", "127.0.0.1", "status")
	if code != 1 || !strings.Contains(errs, "No Limelight answered on 127.0.0.1") {
		t.Fatal(code, errs)
	}
}
