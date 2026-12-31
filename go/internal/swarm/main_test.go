package swarm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"biobuzz/internal/proc"
)

// the test binary is also the bb the tests start: BB_SWARM_CHILD picks what it does
func TestMain(m *testing.M) {
	switch os.Getenv("BB_SWARM_CHILD") {
	case "run":
		os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	case "hold":
		holdLock(os.Args[1])
	case "count":
		os.Exit(countUp(os.Args[1], os.Args[2]))
	}
	root, err := os.MkdirTemp("", "swarm")
	if err != nil {
		panic(err)
	}
	for _, f := range []string{"settings.gradle", "AGENTS.md"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte("x\n"), 0o644); err != nil {
			panic(err)
		}
	}
	os.Setenv("BB_ROOT", filepath.ToSlash(root))
	os.Unsetenv("BB_CWD")
	code := m.Run()
	os.RemoveAll(root)
	os.Exit(code)
}

func child(kind string, args ...string) (c *procCmd) {
	c = &procCmd{Cmd: proc.Command(os.Args[0], args...)}
	c.Env = append(os.Environ(), "BB_SWARM_CHILD="+kind)
	c.Stdout, c.Stderr = &c.out, &c.err
	return
}

func put(t *testing.T, rel, text string) string {
	t.Helper()
	p := absPath(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return rel
}

func get(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(absPath(rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// runs a command as an agent would and gives its exit code and all it said
func sw(in string, args ...string) (int, string) {
	var out bytes.Buffer
	n := run(args, strings.NewReader(in), &out, &out)
	return n, out.String()
}

func ok(t *testing.T, in string, args ...string) string {
	t.Helper()
	n, out := sw(in, args...)
	if n != 0 {
		t.Fatalf("bb swarm %s: exit %d\n%s", strings.Join(args, " "), n, out)
	}
	return out
}

func no(t *testing.T, want, in string, args ...string) string {
	t.Helper()
	n, out := sw(in, args...)
	if n == 0 || !strings.Contains(out, want) {
		t.Fatalf("bb swarm %s: exit %d, want a refusal with %q\n%s", strings.Join(args, " "), n, want, out)
	}
	return out
}

func edits(pairs ...string) string {
	var es []map[string]string
	for i := 0; i < len(pairs); i += 2 {
		es = append(es, map[string]string{"old": pairs[i], "new": pairs[i+1]})
	}
	b, _ := json.Marshal(es)
	return string(b)
}

func same(t *testing.T, got, want any) {
	t.Helper()
	if g, w := fmt.Sprint(got), fmt.Sprint(want); g != w {
		t.Fatalf("got:\n%s\nwant:\n%s", g, w)
	}
}
