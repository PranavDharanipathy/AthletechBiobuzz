package cycle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSavedMeanwhile(t *testing.T) {
	t.Setenv("BB_ROOT", filepath.ToSlash(t.TempDir()))
	root := os.Getenv("BB_ROOT")
	old := time.Now().Add(-time.Hour)
	put := func(p string, at time.Time) {
		p = filepath.Join(root, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
		os.Chtimes(p, at, at)
	}
	put("TeamCode/src/main/java/A.java", old)
	put("go/sim/s.go", old)
	put("logs/a/b/c/d/e.gz", time.Now().Add(time.Hour)) //the clock was wrong once
	put("AGENTS.md", old)
	during := func(change func()) string {
		s := lookAround()
		<-s.ready
		change()
		return strings.Join(s.saved(), " ")
	}
	if m := lookAround(); len(m.saved()) != 0 || len(m.files) != 4 {
		t.Skipf("BB_ROOT was read before: %v", m.files)
	}
	for want, change := range map[string]func(){
		"": func() {
			put("go/.bb/x", time.Now())
			put("go/gen/robot/r.go", time.Now())
			put("docs/.a.md.swp", time.Now())
		},
		"TeamCode/src/main/java/A.java": func() { put("TeamCode/src/main/java/A.java", old.Add(time.Second)) },
		"go/sim/new.go":                 func() { put("go/sim/new.go", old) },
		"AGENTS.md":                     func() { os.Remove(filepath.Join(root, "AGENTS.md")) },
	} {
		if got := during(change); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	//written after the start, before the look got there
	s := lookAround()
	<-s.ready
	put("go/sim/s.go", time.Now())
	s.files = files()
	if got := strings.Join(s.saved(), " "); got != "go/sim/s.go" {
		t.Errorf("%q", got)
	}
}
