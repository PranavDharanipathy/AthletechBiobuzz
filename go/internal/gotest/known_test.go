package gotest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"biobuzz/internal/known"
	"biobuzz/internal/repo"
)

func TestMain(m *testing.M) {
	code := m.Run()
	if os.Getenv("FAKE_END") == "crash" {
		panic("left running")
	}
	os.Exit(code)
}

// for TestACrashAfterTheKnownFailure, which runs this program again
func TestFake_fails(t *testing.T) {
	if os.Getenv("FAKE_END") != "" {
		t.Error("as always")
	}
}

// the known failure ends as written down, then its process crashes: that's news
func TestACrashAfterTheKnownFailure(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	//TestReuse may have left another root, a folder that is gone
	os.MkdirAll(repo.Path("Sim"), 0o755)
	os.MkdirAll(out(""), 0o755)
	list := []known.Failure{{Test: "Fake.fails", Says: "as always", Why: "x"}}
	for _, c := range []struct {
		end  string
		only bool
	}{{"normal", true}, {"crash", false}} {
		t.Setenv("FAKE_END", c.end)
		r := &runner{o: Options{Timeout: time.Minute}, exe: fakeExe(filepath.ToSlash(exe)), known: costs{}, results: map[string]*Result{}, each: func(*Result) {}}
		if _, err := r.process(context.Background(), &group{tests: []string{"TestFake_fails"}, ms: 10, mb: 10}); err != nil {
			t.Fatal(err)
		}
		rep := &Report{Tests: []*Result{r.results["TestFake_fails"]}}
		rep.count()
		rep.compare(list, nil)
		if rep.OnlyKnown() != c.only {
			t.Errorf("%s: only the known failure %v: %s", c.end, rep.OnlyKnown(), rep.Tests[0].Message)
		}
	}
}

func TestKnownFailures(t *testing.T) {
	list := []known.Failure{{Test: "A.a", Says: "AssertionError: 26.3% now", Why: "DEV_NOTES"}}
	for _, c := range []struct {
		name, status, message, filter, news string
		other, only, green                  bool
	}{
		{name: "as written down", status: Fail, message: "AssertionError: 26.3%   now", only: true},
		{name: "and another one", status: Fail, message: "AssertionError: 26.3% now", other: true},
		{name: "another number", status: Fail, message: "AssertionError: 26.4% now", news: "fails in another way"},
		{name: "crashed", status: Fail, message: "CRASH (exit status 2): AssertionError: 26.3% now", news: "fails in another way"},
		{name: "passes", status: Pass, news: "passes now"},
		{name: "skipped", status: Skip, message: "AssertionError: 26.3% now", news: "was skipped"},
		{name: "gone", news: "no such test"},
		{name: "not asked for", filter: "B", green: true},
	} {
		r := &Report{Filter: c.filter, Tests: []*Result{{Name: "B.b", Status: Pass}}}
		if c.status != "" {
			r.Tests = append(r.Tests, &Result{Name: "A.a", Status: c.status, Message: c.message})
		}
		if c.other {
			r.Tests = append(r.Tests, &Result{Name: "C.c", Status: Fail, Message: "x"})
		}
		r.count()
		r.compare(list, nil)
		if r.OnlyKnown() != c.only || r.Green() != c.green || !strings.Contains(strings.Join(r.News, "\n"), c.news) || c.news == "" && len(r.News) > 0 {
			t.Errorf("%s: only known %v, green %v, news %q", c.name, r.OnlyKnown(), r.Green(), r.News)
		}
	}
}
