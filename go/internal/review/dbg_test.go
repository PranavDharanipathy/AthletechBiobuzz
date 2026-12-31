package review

import (
	"os"
	"strings"
	"testing"
	"time"
)

// REVIEW_DBG=1: every hit on the working tree. REVIEW_HISTORY="ref ref": hits those commits had and today's code doesn't
func TestDbg(t *testing.T) {
	if os.Getenv("REVIEW_DBG") == "" {
		t.Skip()
	}
	s := time.Now()
	tr, err := readTree(javaDirs...)
	if err != nil {
		t.Fatal(err)
	}
	r := time.Since(s)
	p := load(tr)
	l := time.Since(s)
	fs := check(p)
	t.Log("read", r, "load", l, "all", time.Since(s))
	n := map[string]int{}
	now := map[string]bool{}
	for _, f := range fs {
		n[f.Rule]++
		now[f.key] = true
		if os.Getenv("REVIEW_HISTORY") == "" {
			t.Logf("%s\t%s:%d\t%d\t%s\t|| %s", f.Rule, f.File[min(len(f.File), 59):], f.Line, f.Confidence, f.Claim, f.Code)
		}
	}
	t.Log(len(fs), n)
	for _, ref := range strings.Fields(os.Getenv("REVIEW_HISTORY")) {
		tr, err := treeAt(ref, srcRoot)
		if err != nil {
			t.Log(err)
			continue
		}
		p := load(tr)
		for _, f := range check(p) {
			if now[f.key] {
				continue
			}
			now[f.key] = true
			t.Logf("%s\t%s %s:%d\t%d\t%s\t|| %s", f.Rule, ref, f.File[min(len(f.File), 59):], f.Line, f.Confidence, f.Claim, f.Code)
		}
	}
}
