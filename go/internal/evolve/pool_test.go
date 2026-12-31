package evolve

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func realPool(t testing.TB) (*Pool, *Binary) {
	t.Helper()
	b, err := selfBinary()
	if err != nil {
		t.Fatal(err)
	}
	p := NewPool(3)
	p.Timeout = 20 * time.Second
	t.Cleanup(p.Close)
	return p, b
}

func fakeTask(b *Binary, seed int64, set string) Task {
	s, err := ParseSet(set)
	if err != nil {
		panic(err)
	}
	return Task{Bin: b, Scorer: "fake-bowl", World: "nominal", Seed: seed, Set: s}
}

func answers(t testing.TB, e Evaluator, tasks []Task) []Outcome {
	t.Helper()
	out := make([]Outcome, len(tasks))
	times := make([]int, len(tasks))
	if err := e.Run(context.Background(), tasks, nil, func(i int, o Outcome) { out[i] = o; times[i]++ }); err != nil {
		t.Fatal(err)
	}
	for i, n := range times {
		if n != 1 {
			t.Fatalf("job %d was answered %d times", i, n)
		}
	}
	return out
}

func equal(a, b Outcome) bool {
	return a.Err == b.Err && math.Float64bits(a.Cost) == math.Float64bits(b.Cost) && sameMetrics(a.Metrics, b.Metrics)
}

// every way a job can go wrong, between good ones: the good ones' numbers don't change by a bit
func TestWorkersUnderFire(t *testing.T) {
	pool, bin := realPool(t)
	pool.Timeout = 8 * time.Second //2 were too few for a process to end on a full PC
	want := map[string]string{
		"panic": "made-up panic", "exit": "the process died", "hang": "no answer in 8s", "nan": "the cost is NaN", "error": "made-up error",
	}
	var tasks, clean []Task
	var kind []string
	for i := range 120 {
		set, k := fmt.Sprintf("Fake.A=%d", i%5), ""
		if i%6 == 0 {
			k = []string{"panic", "exit", "nan", "error", "exit", "panic", "garbage"}[i/6%7]
		}
		if i == 60 {
			k = "hang"
		}
		clean = append(clean, fakeTask(bin, int64(i), set))
		if k != "" {
			set += ";Fake.TROUBLE=" + k
		}
		tasks, kind = append(tasks, fakeTask(bin, int64(i), set)), append(kind, k)
	}
	truth := answers(t, &direct{}, clean)
	got := answers(t, pool, tasks)
	for i, k := range kind {
		switch {
		case k == "" || k == "garbage":
			if !equal(got[i], truth[i]) {
				t.Errorf("job %d (%s): %+v, want %+v", i, k, got[i], truth[i])
			}
		case !strings.Contains(got[i].Err, want[k]):
			t.Errorf("job %d (%s): %q", i, k, got[i].Err)
		case got[i].Crash != (k == "exit" || k == "hang"):
			t.Errorf("job %d (%s): crash %v", i, k, got[i].Crash)
		}
	}
	t.Logf("%d processes started, %d died", pool.started, pool.died)
}

// one job in four takes the process with it at random: what's answered is right, and only two crashes in a row lose a job
func TestRandomCrashesDontChangeNumbers(t *testing.T) {
	pool, bin := realPool(t)
	var tasks, clean []Task
	for i := range 300 {
		clean = append(clean, fakeTask(bin, int64(i), "Fake.B=0.7"))
		tasks = append(tasks, fakeTask(bin, int64(i), "Fake.B=0.7;Fake.TROUBLE=flaky"))
	}
	truth, got := answers(t, &direct{}, clean), answers(t, pool, tasks)
	lost := 0
	for i := range got {
		if got[i].Crash {
			lost++
			continue
		}
		if !equal(got[i], truth[i]) {
			t.Fatalf("job %d: %+v, want %+v", i, got[i], truth[i])
		}
	}
	t.Logf("%d processes died, %d of 300 jobs crashed twice", pool.died, lost)
	if pool.died < 20 || lost > 50 {
		t.Error("that isn't one in four")
	}
}

func TestAProgramThatOnlyDiesIsAnError(t *testing.T) {
	pool, bin := realPool(t)
	bin.Env = []string{"BB_EVOLVE_WORKER=", "GOFLAGS="}
	bin.Args = []string{"-test.run", "^$"}
	var tasks []Task
	for i := range 500 {
		tasks = append(tasks, fakeTask(bin, int64(i), ""))
	}
	err := pool.Run(context.Background(), tasks, nil, func(int, Outcome) {})
	if err == nil || !strings.Contains(err.Error(), "died in a row") {
		t.Error(err)
	}
	if _, err := pool.Describe(context.Background(), bin); err == nil {
		t.Error("it described itself")
	}
	if err := pool.Run(context.Background(), []Task{fakeTask(&Binary{ID: "x", Path: "no-such-program"}, 1, "")}, nil, func(int, Outcome) {}); err == nil {
		t.Error("a missing program ran")
	}
}

func TestNothingLeaksIntoTheNextJob(t *testing.T) {
	pool, bin := realPool(t)
	pool.Size = 1
	var tasks []Task
	for i := range 40 {
		set := ""
		if i%2 == 0 {
			set = "Fake.A=3;Fake.ON=true;Fake.N=8;Fake.DEAD=2"
		}
		tasks = append(tasks, fakeTask(bin, 5, set))
	}
	got := answers(t, pool, tasks)
	for i := range got {
		if !equal(got[i], got[i%2]) {
			t.Fatalf("job %d differs", i)
		}
	}
	if pool.started != 1 || got[0].Cost == got[1].Cost {
		t.Error(pool.started, got[0].Cost, got[1].Cost)
	}
}

func TestCancelAndStop(t *testing.T) {
	pool, bin := realPool(t)
	var tasks []Task
	for i := range 200 {
		tasks = append(tasks, fakeTask(bin, int64(i), ""))
	}
	skipped := 0
	if err := pool.Run(context.Background(), tasks, func(i int) bool { return i >= 50 }, func(i int, o Outcome) {
		if o.Cancelled != (i >= 50) {
			t.Errorf("job %d cancelled: %v", i, o.Cancelled)
		}
		if o.Cancelled {
			skipped++
		}
	}); err != nil || skipped != 150 {
		t.Error(err, skipped)
	}
	ctx, stop := context.WithCancel(context.Background())
	hang := []Task{fakeTask(bin, 1, "Fake.TROUBLE=hang"), fakeTask(bin, 2, "Fake.TROUBLE=hang")}
	time.AfterFunc(300*time.Millisecond, stop)
	began := time.Now()
	if err := pool.Run(ctx, hang, nil, func(int, Outcome) {}); err == nil || time.Since(began) > 5*time.Second {
		t.Error(err, time.Since(began))
	}
}

// bb itself gone, even mid-job: its workers go too
func TestWorkersDontOutliveBB(t *testing.T) {
	_, bin := realPool(t)
	p, err := start(bin)
	if err != nil {
		t.Fatal(err)
	}
	p.send(request{ID: 1, Scorer: "fake-bowl", World: "nominal", Set: Set{{Name: "Fake.TROUBLE", Value: "hang"}}})
	time.Sleep(200 * time.Millisecond)
	p.in.Close()
	select {
	case <-p.gone:
	case <-time.After(10 * time.Second):
		p.kill()
		t.Error("still there")
	}
}

func TestFrames(t *testing.T) {
	r := reply{ID: 4, Cost: number(math.Inf(1)), Metrics: map[string]number{"a": number(math.NaN()), "b": 0.1}}
	b, err := frame(r)
	if err != nil {
		t.Fatal(err)
	}
	line := bytes.TrimPrefix(b, []byte("\n"))
	got, is, err := unframe(line)
	if !is || err != nil || !math.IsInf(float64(got.Cost), 1) || !math.IsNaN(float64(got.Metrics["a"])) || got.Metrics["b"] != 0.1 {
		t.Fatal(got, is, err)
	}
	for i := len(mark); i < len(line)-1; i++ {
		bad := append([]byte(nil), line...)
		bad[i] ^= 1
		if _, is, err := unframe(bad); is && err == nil {
			t.Fatalf("byte %d wrong and nobody noticed", i)
		}
		if _, is, err := unframe(line[:i]); is && err == nil {
			t.Fatalf("cut at %d and nobody noticed", i)
		}
	}
	if _, is, _ := unframe([]byte("the sim says hello\n")); is {
		t.Fatal("a print is a reply")
	}
}

func parsed(t *testing.T, args ...string) options {
	t.Helper()
	o, err := parseArgs(args)
	if err == nil {
		err = o.check()
	}
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func verdictOf(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(home(), name, "verdict.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func newest(t *testing.T) string {
	t.Helper()
	if len(runs()) == 0 {
		t.Fatal("no run")
	}
	return runs()[0]
}

// the command as it's typed, on real processes
func TestTheWholeCommand(t *testing.T) {
	args := []string{"search", "Fake.A=0..4", "Fake.B=0..4", "--score", "fake-bowl", "--evals", "120", "-j", "3"}
	var out strings.Builder
	if err := begin(context.Background(), args, parsed(t, args...), &out); err != nil {
		t.Fatal(err)
	}
	whole := newest(t)
	for _, want := range []string{"## BETTER", "Ask before deploying", "Held-out seeds", "Training seeds", "Fake.A: 1 ->", "run again alone in a fresh process: same bits", "Held out ("} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}
	//again: all from the cache, same answer
	out.Reset()
	if err := begin(context.Background(), args, parsed(t, args...), &out); err != nil {
		t.Fatal(err)
	}
	again := newest(t)
	if again == whole || verdictOf(t, again) != verdictOf(t, whole) || !strings.Contains(out.String(), " 0 jobs run") {
		t.Errorf("the second run isn't the first: %s", out.String())
	}
	//the engine without processes says the same
	r := fakeRun(t, args...)
	v := r.judged(t)
	var saved struct {
		Verdicts []savedVerdict `json:"verdicts"`
	}
	if err := json.Unmarshal([]byte(verdictOf(t, whole)), &saved); err != nil {
		t.Fatal(err)
	}
	if v[0].Word != saved.Verdicts[0].Word || float64(saved.Verdicts[0].Worlds[2].Diff) != v[0].Worlds[2].Diff.Mean {
		t.Error("processes and goroutines disagree")
	}
	if err := show(nil, io.Discard); err != nil {
		t.Error(err)
	}
}

// stops a run a moment after so many lines of its log, wherever a PC of any speed is by then: a whole run takes 0.7 s here, a clock missed it
type stopper struct {
	out  io.Writer
	left int
	stop func()
}

func (s *stopper) Write(b []byte) (int, error) {
	if s.left--; s.left == 0 {
		time.AfterFunc(3*time.Millisecond, s.stop)
	}
	return s.out.Write(b)
}

// stopped again and again: resume ends with what an undisturbed run says
func TestStopAndResume(t *testing.T) {
	args := []string{"search", "Fake.A=0..4", "Fake.B=0..4", "Fake.C=0..4", "--score", "fake-bowl", "--evals", "150", "-j", "3", "--seed", "9"}
	o := parsed(t, args...)
	var out strings.Builder
	stops := 0
	for k := range 14 {
		ctx, stop := context.WithCancel(context.Background())
		log := &stopper{out: &out, left: 3 + 2*k, stop: stop}
		var err error
		if k == 0 {
			err = begin(ctx, args, o, log)
		} else {
			err = resume(ctx, nil, log)
		}
		stop()
		if err == nil {
			break
		}
		if !strings.HasPrefix(err.Error(), "stopped.") {
			t.Fatal(err)
		}
		stops++
		if k == 2 {
			//cut off in the middle of a line, as when the power goes
			files, _ := filepath.Glob(filepath.Join(home(), "cache", "*", "*.jsonl"))
			for _, f := range files {
				if i, err := os.Stat(f); err == nil && i.Size() > 10 {
					os.Truncate(f, i.Size()-5)
				}
			}
		}
	}
	broken := verdictOf(t, newest(t))
	r := fakeRun(t, args...)
	v := r.judged(t)
	t.Logf("stopped %d times, then: %s", stops, words(v))
	if stops < 3 {
		t.Error("it wasn't stopped often enough to lose half a line")
	}
	var saved struct {
		Verdicts []savedVerdict `json:"verdicts"`
		Ranks    []savedRank    `json:"candidates"`
	}
	if err := json.Unmarshal([]byte(broken), &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Ranks) != len(r.ranks) || saved.Verdicts[0].Word != v[0].Word || saved.Verdicts[0].Worlds[0].Diff != number(v[0].Worlds[0].Diff.Mean) {
		t.Errorf("resumed: %+v", saved.Verdicts)
	}
	if err := resume(context.Background(), []string{newest(t)}, io.Discard); err == nil {
		t.Error("a finished run was resumed")
	}
}

func TestASimThatRemembersIsCaught(t *testing.T) {
	args := []string{"compare", "--set", "Fake.A=2", "--score", "fake-memory", "-j", "2"}
	err := begin(context.Background(), args, parsed(t, args...), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "remembers the job before") {
		t.Fatal(err)
	}
	if has(newest(t), "verdict.json") {
		t.Error("it still wrote a verdict")
	}
	args = append(args, "--fresh", "--held", "16", "--train", "2", "--worlds", "nominal")
	if err := begin(context.Background(), args, parsed(t, args...), io.Discard); err != nil {
		t.Error("--fresh:", err)
	}
}

func TestRefusals(t *testing.T) {
	for _, c := range []struct{ args, want string }{
		{"sweep Fake.A=0..1", "needs --score"},
		{"sweep --score fake-bowl", "needs NAME"},
		{"sweep Fake.Z=0..1 --score fake-bowl", "no constant Fake.Z"},
		{"sweep Other.A=0..1 --score fake-bowl", "did you mean Fake.A"},
		{"sweep Fake.A=0..1 --score nope", "no scorer"},
		{"sweep Fake.A=0..1 --score fake-bowl --worlds mars", "no world"},
		{"sweep Fake.A=0..1:100 Fake.B=0..1:100 --score fake-bowl", "over 5000"},
		{"sweep Fake.A=1 --score fake-bowl", "nothing but the values there are now"},
		{"compare --set Fake.A=1 --score fake-bowl", "same as the first"},
		{"compare --set Fake.A=x --score fake-bowl", "isn't a double"},
		{"compare Fake.A=1 --score fake-bowl", "needs --set"},
		{"search Fake.A=0..1 --score fake-bowl --held 4", "from 16"},
		{"search Fake.A=0..1 --score fake-bowl --what 4", "no option"},
		{"code --score fake-bowl", "needs folders"},
		{"dance", "no command"},
	} {
		args := strings.Fields(c.args)
		o, err := parseArgs(args)
		if err == nil {
			err = o.check()
		}
		if err == nil {
			err = begin(context.Background(), args, o, io.Discard)
		}
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.args, err, c.want)
		}
	}
}

func TestRulersAndLimitsAreRefused(t *testing.T) {
	r := fakeRun(t, "sweep", "Fake.A=0..1", "--score", "fake-bowl")
	r.ruler = map[string]string{"Fake.A": "bursts_test.go"}
	if _, err := r.space(); err == nil || !strings.Contains(err.Error(), "moves the ruler") {
		t.Error(err)
	}
	r = fakeRun(t, "sweep", "Fake.MAX_SPEED=0..1", "--score", "fake-bowl")
	r.has.Vars["Fake.MAX_SPEED"] = VarInfo{"double", "2400"}
	if _, err := r.space(); err == nil || !strings.Contains(err.Error(), "protects the hardware") {
		t.Error(err)
	}
	r.o.allowSafety = true
	if _, err := r.space(); err != nil {
		t.Error(err)
	}
}
