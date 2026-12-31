package swarm

import (
	"os"
	"strings"
	"testing"
	"time"
)

func raceModule(t *testing.T, dir string) string {
	t.Helper()
	put(t, dir+"/go.mod", "module m\n\ngo 1.27\n")
	put(t, dir+"/m_test.go", `package m

import (
	"fmt"
	"testing"
)

func TestSum(t *testing.T) {
	n := 0
	if Sum([]int{1, 2, 3}, &n) != 6 {
		t.Fatal("wrong sum")
	}
	fmt.Println("score:", n)
}
`)
	return put(t, dir+"/m.go", "package m\n\nfunc Sum(xs []int, steps *int) (s int) {\n\tfor _, x := range xs {\n\t\ts += x\n\t\t*steps += 5\n\t}\n\treturn\n}\n")
}

func version(t *testing.T, dir, body string) string {
	t.Helper()
	put(t, dir+"/m.go", "package m\n\nfunc Sum(xs []int, steps *int) (s int) {\n"+body+"\n\treturn\n}\n")
	return dir
}

func TestRaceOverlay(t *testing.T) {
	f := raceModule(t, "race1")
	was := get(t, f)
	entries := strings.Join([]string{
		version(t, "v/slow", "\tfor _, x := range xs {\n\t\ts += x\n\t\t*steps += 3\n\t}"),
		version(t, "v/best", "\tfor _, x := range xs {\n\t\ts += x\n\t\t*steps++\n\t}"),
		version(t, "v/wrong", "\ts = 5"),
		version(t, "v/broken", "\ts = nope"),
	}, ",")
	args := []string{"race", "r1", f, "--entries", entries, "--score", "go test -count=1 -v . | grep -v nothing", "--best", "low"}
	out := ok(t, "", args...)
	t.Log(out)
	for _, want := range []string{"overlay", " 1  best", " 2  slow", " 3  now", "-  wrong", "wrong sum", "undefined: nope", "winner: best (lowest score)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("no %q in\n%s", want, out)
		}
	}
	same(t, get(t, f), was)
	no(t, "it can't be taken", "", "take", "r1", "wrong", "--by", "lead")
	ok(t, "", "take", "r1", "--by", "lead")
	if !strings.Contains(get(t, f), "*steps++") {
		t.Fatal(get(t, f))
	}
	ok(t, "", "undo", "r1", "--by", "lead")
	same(t, get(t, f), was)
	put(t, f, was+"\n// new\n")
	no(t, "changed since race 1", "", "take", "r1", "--by", "lead")
	// what's there wins a tie, and then nothing is taken
	version(t, "v/same", "\tfor _, x := range xs {\n\t\ts += x\n\t\t*steps += 5\n\t}")
	no(t, "nothing beats", "", "race", "r1", f, "--entries", "v/same", "--score", "go test -count=1 .  -v", "--best", "low", "--take", "--by", "lead")
}

func TestRaceCopy(t *testing.T) {
	f := put(t, "tool/run.sh", "echo score: 1\n")
	put(t, "tool/data.txt", "mine\n")
	put(t, "x/a/run.sh", "echo score: 7\n")
	put(t, "x/b/run.sh", "echo spoiled > tool/data.txt; echo score: 9.5\n")
	put(t, "x/c/run.sh", "echo score: 99; false\n")
	put(t, "x/d/run.sh", "echo score: nan\n")
	put(t, "x/e/run.sh", "echo hello\n")
	out := ok(t, "", "race", "r2", f, "--entries", "x/a,x/b,x/c,x/d,x/e", "--check", "grep -q mine tool/data.txt", "--score", "sh -e tool/run.sh | cat; test -f settings.gradle", "--take", "--by", "lead")
	t.Log(out)
	for _, want := range []string{", copy", " 1  b", " 2  a", " 3  now", "-  c", "-  d", "-  e", "isn't a number", "printed no score", "winner: b (highest score)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("no %q in\n%s", want, out)
		}
	}
	same(t, get(t, "tool/data.txt"), "mine\n")
	if !strings.Contains(get(t, f), "9.5") {
		t.Fatal(get(t, f))
	}
	if _, err := os.Stat(jobDir("r2", "race", "1", "b", "repo")); !os.IsNotExist(err) {
		t.Fatal("the copies are still there")
	}
}

func TestRaceGuards(t *testing.T) {
	f := raceModule(t, "race3")
	version(t, "g/hang", "\tfor {\n\t}")
	version(t, "g/fine", "\ts = 6")
	no(t, "is a test", "", "race", "r3", "race3/m_test.go", "--entries", "g", "--score", "go test .")
	begin := time.Now()
	out := no(t, "still running at the time limit", "", "race", "r3", f, "--entries", "g/hang", "--score", "go test -count=1 .", "--timeout", "8", "--no-now")
	if !strings.Contains(out, "nobody passed") || time.Since(begin) > 2*time.Minute {
		t.Fatal(time.Since(begin), out)
	}
	no(t, "ran no tests", "", "race", "r3", f, "--entries", "g/fine", "--score", "go test -count=1 -run Nope .")
	// a failure can't hide behind a pipe or a later command
	no(t, "nobody passed", "", "race", "r3", f, "--entries", "g/fine", "--score", "false | cat; echo score: 5")
	no(t, "none of", "", "race", "r3", f, "--entries", "x/a", "--score", "go test .")
}

func TestBenchmarksTakeTurns(t *testing.T) {
	f := put(t, "tool2/run.sh", "x=\"\"; [ -f was ] && x=1; touch was; [ -n \"$x\" ] && echo 'BenchmarkA-8  10  1000 ns/op' || echo 'BenchmarkA-8  10  3000 ns/op'\n")
	put(t, "y/same/run.sh", "echo 'BenchmarkA-8  10  990 ns/op'\n")
	put(t, "y/copy/run.sh", get(t, f))
	put(t, "y/fast/run.sh", "echo 'BenchmarkA-8  10  500 ns/op'\n")
	put(t, "y/lucky/run.sh", "x=2000; [ -f was ] && x=1900; [ -f was ] || x=500; touch was; echo \"BenchmarkA-8  10  $x ns/op\"\n")
	put(t, "y/flaky/run.sh", "[ -f was ] && exit 3; touch was; echo 'BenchmarkA-8  10  10 ns/op'\n")
	out := ok(t, "", "race", "r4", f, "--entries", "y/same,y/flaky", "--score", "sh tool2/run.sh")
	t.Log(out)
	for _, want := range []string{" 1  now ", "1000 ns/op", " 2  same ", "-  flaky", "exit status 3", "noise", "nothing beats"} {
		if !strings.Contains(out, want) {
			t.Fatalf("no %q in\n%s", want, out)
		}
	}
}

func TestNoiseAndCopiesDontWin(t *testing.T) {
	f := "tool2/run.sh"
	run := func(entry, want string) {
		t.Helper()
		if out := ok(t, "", "race", "r5", f, "--entries", entry, "--score", "sh tool2/run.sh"); !strings.Contains(out, want) {
			t.Fatalf("no %q in\n%s", want, out)
		}
	}
	run("y/lucky", "runs of the same code differ")
	run("y/copy", "nothing beats")
	run("y/fast", "winner: fast")
}

func TestOverlayOnlyWhereItWorks(t *testing.T) {
	for cmd, want := range map[string]bool{
		"go test ./internal/x":                           true,
		"go vet ./... && go test -run A . | tail -3":     true,
		"CGO_ENABLED=0 go build ./...":                   true,
		"go build ./cmd/bb":                              false,
		"go build -o x.exe ./cmd/bb":                     true,
		"gofmt -l . && go test .":                        false,
		"go test . > out.txt":                            false,
		"python -I tools/x.py":                           false,
		"cat m.go":                                       false,
		`go test -run "A|B" . && go test -bench 'C;D' .`: true,
		`go test -run "$(cat x)" .`:                      false,
	} {
		if got := overlayFits([]string{cmd}); got != want {
			t.Errorf("%s: %v", cmd, got)
		}
	}
}
