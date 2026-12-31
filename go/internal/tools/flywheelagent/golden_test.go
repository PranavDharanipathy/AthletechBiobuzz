package flywheelagent

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"biobuzz/internal/repo"
)

// testdata/in: made sessions and constants. testdata/want.txt: what the Python flywheel_agent.py said and wrote, command by command

func TestMain(m *testing.M) {
	os.Exit(func() int {
		root, err := os.MkdirTemp("", "flywheelagent")
		if err != nil {
			panic(err)
		}
		defer os.RemoveAll(root)
		os.Setenv("BB_ROOT", root)
		return m.Run()
	}())
}

func output(t *testing.T, args ...string) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	out, bad := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = w, w
	text := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		text <- string(b)
	}()
	code := run(args)
	os.Stdout, os.Stderr = out, bad
	w.Close()
	return fmt.Sprintf("> %s\n%s= %d\n", strings.Join(args, " "), <-text, code)
}

func TestLikePython(t *testing.T) {
	root := repo.Root()
	constants := filepath.Join(root, filepath.FromSlash(repo.TeamCode), "Constants")
	err := filepath.WalkDir("testdata/in", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel("testdata/in", p)
		to := filepath.Join(root, rel)
		if name, ok := strings.CutPrefix(filepath.ToSlash(rel), "Constants/"); ok {
			to = filepath.Join(constants, name)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		return os.WriteFile(to, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("testdata/want.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.ReplaceAll(string(b), "\r\n", "\n")
	got := ""
	for _, line := range regexp.MustCompile(`(?m)^> .*`).FindAllString(want, -1) {
		got += output(t, strings.Fields(line[2:])...)
	}
	for _, p := range []string{filepath.Join(constants, "TunedConstants.java"), filepath.Join(constants, "ShooterConstants.java"), filepath.Join(root, "logs/FlywheelAgent/CHANGES.md")} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		got += "# " + filepath.Base(p) + "\n" + string(b)
	}
	got = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(got, "\r\n", "\n"), filepath.FromSlash(root), "ROOT"), `\`, "/")
	got = regexp.MustCompile(`(?m)^- 20\d\d-\d\d-\d\d,`).ReplaceAllString(got, "- TODAY,")
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range min(len(g), len(w)) {
		if g[i] != w[i] {
			t.Fatalf("line %d:\n  go     %q\n  python %q", i+1, g[i], w[i])
		}
	}
	if len(g) != len(w) {
		t.Errorf("%d lines, python %d", len(g), len(w))
	}
}
