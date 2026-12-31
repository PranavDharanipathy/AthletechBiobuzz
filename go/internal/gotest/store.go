// Package gotest runs the robot's tests (go/simtest) as many processes at once.
package gotest

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"biobuzz/internal/cycle/build"
	"biobuzz/internal/repo"
)

func out(name string) string { return repo.Path("go/.bb", name) }

type Result struct {
	Name    string  `json:"name"` // Class.method, as in Java
	Status  string  `json:"status"`
	Ms      float64 `json:"ms"`
	File    string  `json:"file,omitempty"`
	Line    int     `json:"line,omitempty"`
	Message string  `json:"message,omitempty"`
	Cached  bool    `json:"cached,omitempty"`
	Before  bool    `json:"failed_before,omitempty"` // it already failed in the run before this one
	Known   string  `json:"known,omitempty"`         // it fails as known-failures.txt says: why

	Output string `json:"-"`
	test   string
	late   bool
}

const (
	Pass = "PASS"
	Fail = "FAIL"
	Skip = "SKIP"
)

func (r *Result) Bad() bool { return r.Status != Pass && r.Status != Skip }

func (r *Result) Where() string {
	if r.File == "" {
		return ""
	}
	return fmt.Sprintf("%s:%d", r.File, r.Line)
}

type Report struct {
	When    string    `json:"when"`
	Status  string    `json:"status"`
	WallMs  float64   `json:"wall_ms"`
	JavaMs  float64   `json:"translate_ms"`
	BuildMs float64   `json:"build_ms"`
	Exe     string    `json:"exe"`
	Filter  string    `json:"filter,omitempty"`
	Passed  int       `json:"passed"`
	Failed  int       `json:"failed"`
	Known   int       `json:"known"` // of the failed ones, those that fail as known-failures.txt says
	Skipped int       `json:"skipped"`
	Cached  int       `json:"cached"`
	Workers int       `json:"workers"`
	Moved   bool      `json:"code_changed_meanwhile,omitempty"`
	News    []string  `json:"news,omitempty"` // what isn't as known-failures.txt says any more
	Tests   []*Result `json:"tests"`
}

func (r *Report) count() {
	r.Passed, r.Failed, r.Skipped, r.Cached = 0, 0, 0, 0
	for _, t := range r.Tests {
		switch {
		case t.Bad():
			r.Failed++
		case t.Status == Skip:
			r.Skipped++
		default:
			r.Passed++
		}
		if t.Cached {
			r.Cached++
		}
	}
	r.Status = Pass
	if r.Failed > 0 {
		r.Status = Fail
	}
}

func lastReport() *Report {
	r := &Report{}
	if b, err := os.ReadFile(out("last.json")); err != nil || json.Unmarshal(b, r) != nil {
		return &Report{}
	}
	return r
}

func (r *Report) save() error {
	b, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		return err
	}
	return build.WriteFile(out("last.json"), append(b, '\n'))
}

// what a test took when it ran last
type cost struct {
	ms float64
	mb int
}

type costs map[string]cost

func readCosts() costs {
	c := costs{}
	b, _ := os.ReadFile(out("times.tsv"))
	for l := range strings.Lines(string(b)) {
		p := strings.Split(strings.TrimSpace(l), "\t")
		if len(p) != 3 {
			continue
		}
		ms, err1 := strconv.ParseFloat(p[1], 64)
		mb, err2 := strconv.Atoi(p[2])
		if err1 == nil && err2 == nil {
			c[p[0]] = cost{ms, mb}
		}
	}
	return c
}

func (c costs) save() error {
	l := make([]string, 0, len(c))
	for n, x := range c {
		l = append(l, fmt.Sprintf("%s\t%.1f\t%d\n", n, x.ms, x.mb))
	}
	sort.Strings(l)
	return build.WriteFile(out("times.tsv"), []byte(strings.Join(l, "")))
}

// TestFeedGateTest_waits_x -> FeedGateTest.waits_x
func javaName(test string) string {
	c, m, ok := strings.Cut(strings.TrimPrefix(test, "Test"), "_")
	if !ok {
		return test
	}
	return c + "." + m
}

func class(test string) string {
	c, _, _ := strings.Cut(test, "_")
	return c
}
