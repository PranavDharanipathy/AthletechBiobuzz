package cycle

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGradleErrors(t *testing.T) {
	t.Setenv("BB_ROOT", "C:/r")
	java := "> Task :TeamCode:compileDebugJavaWithJavac FAILED\r\nC:\\r\\TeamCode\\src\\main\\java\\X.java:12: error: ';' expected\r\n        int x\r\n             ^\r\n" +
		"C:\\r\\TeamCode\\src\\main\\java\\Y.java:3: warning: [deprecation] old\r\n1 error\r\n\r\nFAILURE: Build failed\r\n\r\n* What went wrong:\r\nExecution failed\r\n"
	if got := gradleErrors(java); len(got) != 1 || got[0] != "TeamCode/src/main/java/X.java:12: ';' expected" {
		t.Errorf("%q", got)
	}
	kotlin := "e: file:///C:/r/TeamCode/src/main/java/Recorder.kt:40:9 Unresolved reference 'x'.\n* What went wrong:\nExecution failed\n"
	if got := gradleErrors(kotlin); len(got) != 1 || !strings.HasSuffix(got[0], "Recorder.kt:40: Unresolved reference 'x'.") {
		t.Errorf("%q", got)
	}
	why := "x\nFAILURE: Build failed with an exception.\n\n* What went wrong:\nCould not resolve all files.\n> No cached version of a:b:1 available for offline mode.\n\n* Try:\n> Run with --stacktrace\n"
	if got := gradleErrors(why); len(got) != 1 || got[0] != "Could not resolve all files.\n> No cached version of a:b:1 available for offline mode." {
		t.Errorf("%q", got)
	}
}

func TestArguments(t *testing.T) {
	a, err := parseTest([]string{"--apk", "-n", "3", "turret", "-timeout", "5s", "-v", "-fresh"}, true)
	if err != nil || !a.apk || a.Workers != 3 || a.Filter != "turret" || a.Timeout != 5*time.Second || !a.verbose || !a.Fresh {
		t.Fatalf("%+v %v", a, err)
	}
	for _, bad := range [][]string{{"-n"}, {"-n", "0"}, {"-n", "x"}, {"a", "b"}, {"--wat"}, {"-timeout", "5"}} {
		if _, err := parseTest(bad, true); err == nil {
			t.Errorf("%q went through", bad)
		}
	}
	if _, err := parseTest([]string{"--apk"}, false); err == nil {
		t.Error("bb test --apk went through")
	}
}

func TestWhatWatchLooksAt(t *testing.T) {
	for p, want := range map[string]bool{
		"TeamCode/src/main/java/a/B.java": true, "go/sim/a.go": true, "AGENTS.md": true, "Sim/data/robot_profile.db": true, "tools/a.py": true,
		"go/.bb/last.json": false, "go/gen/robot/a.go": false, "logs/x/meta.tsv": false, "Sim/out/a.csv": false, "TeamCode/build/x/R.java": false,
		".git/index": false, "TeamCode/src/B.java~": false, "a.tmp": false, "docs/.x.md": false,
	} {
		if counts(p) != want {
			t.Errorf("%s: %v", p, !want)
		}
	}
}

func TestWatchTree(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "docs/deep"), 0o755)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	saves := make(chan string, 100)
	end := make(chan error, 1)
	go func() { end <- watchTree(ctx, root, saves) }()
	time.Sleep(500 * time.Millisecond)
	os.WriteFile(filepath.Join(root, "docs/deep/ü a.md"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(root, "docs/deep/a.tmp"), []byte("x"), 0o644)
	select {
	case f := <-saves:
		if f != "docs/deep/ü a.md" {
			t.Fatalf("saw %q", f)
		}
	case err := <-end:
		t.Fatal(err)
	case <-time.After(10 * time.Second):
		t.Fatal("saw nothing")
	}
	stop()
	select {
	case <-end:
	case <-time.After(10 * time.Second):
		t.Fatal("doesn't stop")
	}
}

func TestVerdict(t *testing.T) {
	ok, bad, old, open := &outcome{name: "build", ok: true}, &outcome{name: "lint"}, &outcome{name: "test", known: true}, &outcome{name: "go", ok: true, open: true}
	for _, c := range []struct {
		all   []*outcome
		moved bool
		line  string
		code  int
	}{
		{[]*outcome{ok, ok}, false, "GREEN  1 s", 0},
		{[]*outcome{ok, old}, false, "RED, only the known failure  1 s", 3},
		{[]*outcome{old, bad}, false, "RED  1 s  lint  (and the known failure)", 1},
		{[]*outcome{bad, ok}, false, "RED  1 s  lint", 1},
		{[]*outcome{bad}, true, "RED  1 s  lint", 1},
		{[]*outcome{old}, true, "MOVED  1 s", 1},
		{[]*outcome{ok, open}, false, "GREEN  1 s  (bb's own code changed, its tests aren't through)", 0},
		{[]*outcome{old, open}, false, "RED, only the known failure  1 s  (bb's own code changed", 3},
	} {
		if line, code := verdict(c.all, c.moved, "1 s"); !strings.HasPrefix(line, c.line) || code != c.code || strings.Contains(line, "\n") {
			t.Errorf("%q %d, want %q %d", line, code, c.line, c.code)
		}
	}
}
