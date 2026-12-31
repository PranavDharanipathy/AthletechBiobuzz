package translate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"biobuzz/internal/cycle/build"
	"biobuzz/internal/daemon"
	"biobuzz/internal/proc"
	"biobuzz/internal/repo"
)

func run(dir, name string, args ...string) error {
	c := proc.Command(name, args...)
	c.Dir = dir
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w\n%s", filepath.Base(name), err, out)
	}
	return nil
}

// all of it at once
func together(t *testing.T, parts ...func() error) {
	t.Helper()
	errs := make([]error, len(parts))
	build.Parallel(len(parts), len(parts), func(i int) { errs[i] = parts[i]() })
	for _, err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if t.Failed() {
		t.FailNow()
	}
}

func jar(folder, name string) string {
	home, _ := os.UserHomeDir()
	l, _ := filepath.Glob(filepath.Join(home, ".gradle/caches/modules-2/files-2.1", folder, "*", name))
	if len(l) == 0 {
		return ""
	}
	return l[0]
}

func read(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")), err
}

// testdata/*Test.java in Java and as Go: the same status and the same bytes from every test. It isn't about the robot, only the translator
func TestSameAsJava(t *testing.T) {
	jdk, err := daemon.JDK()
	junit, hamcrest := jar("junit/junit/4.13.2", "junit-4.13.2.jar"), jar("org.hamcrest/hamcrest-core/1.3", "hamcrest-core-1.3.jar")
	if err != nil || junit == "" || hamcrest == "" {
		t.Skip("needs a JDK and gradle's junit:", err)
	}
	bin := func(n string) string { return filepath.Join(jdk, "bin", n) }
	here, d := repo.Path("go/translate"), t.TempDir()
	at := func(n string) string {
		p := filepath.Join(d, n)
		os.MkdirAll(p, 0o755)
		return p
	}
	j2g, cls, java := at("j2g"), at("cls"), at("java")
	cp := junit + string(os.PathListSeparator) + hamcrest
	//short lives: the quick compiler and the simple collector start faster
	quick := []string{"-XX:TieredStopAtLevel=1", "-XX:+UseSerialGC"}
	javac := []string{"-J" + quick[0], "-J" + quick[1], "-nowarn", "-encoding", "UTF-8", "-d"}
	own, _ := filepath.Glob(filepath.Join(here, "*.java"))
	translator := append(javac[:len(javac):len(javac)], j2g)
	for _, f := range own {
		if filepath.Base(f) != "Server.java" {
			translator = append(translator, f)
		}
	}
	src, _ := filepath.Glob(filepath.Join(here, "testdata", "*Test.java"))
	tests := append(javac[:len(javac):len(javac)], cls, "-cp", cp, filepath.Join(here, "testdata/Run.java"))
	runner := []string{"-XX:+UnlockDiagnosticVMOptions", "-XX:-UseLibmIntrinsic", "-cp", cls + string(os.PathListSeparator) + cp, "Run", java}
	for _, f := range src {
		runner = append(runner, "org.athletech.torture."+strings.TrimSuffix(filepath.Base(f), ".java"))
	}

	modes := []string{"readable", "generated"}
	translate := func(mode string) error {
		args := append(quick[:2:2], "-cp", j2g, "J2G", "--cp", cp, "--out", at("gen-"+mode), "--pkg", "torture", "--tests", "--no-gofmt")
		if mode == "readable" {
			args = append(args, "--readable")
		}
		return run(here, bin("java"), append(append(args, "--jdk", filepath.Join(here, "jdk-go.tsv"), "--src"), src...)...)
	}
	together(t,
		func() error {
			if err := run(here, bin("javac"), append(tests, src...)...); err != nil {
				return err
			}
			return run(here, bin("java"), runner...)
		},
		func() error {
			if err := run(here, bin("javac"), translator...); err != nil {
				return err
			}
			errs := make([]error, 2)
			build.Parallel(2, 2, func(i int) { errs[i] = translate(modes[i]) })
			return errors.Join(errs...)
		})

	//one go command for both, or each compiles jrt
	overlay := map[string]map[string]string{"Replace": {}}
	args := []string{"test", "-vet=off", "-overlay", filepath.Join(d, "overlay.json"), "-ldflags=-s -w", "-c", "-o", at("exe") + string(filepath.Separator)}
	for _, mode := range modes {
		files, _ := filepath.Glob(filepath.Join(at("gen-"+mode), "*.go"))
		for _, f := range files {
			overlay["Replace"][repo.Path("go/torture", mode, filepath.Base(f))] = f
		}
		args = append(args, "./torture/"+mode)
	}
	b, _ := json.Marshal(overlay)
	if err := os.WriteFile(filepath.Join(d, "overlay.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := build.Go(context.Background(), repo.Path("go"), args...).CombinedOutput(); err != nil {
		t.Fatalf("go test -c: %v\n%s", err, out)
	}
	build.Parallel(2, 2, func(i int) {
		exe, _ := filepath.Glob(filepath.Join(at("exe"), modes[i]+".test*"))
		if len(exe) != 1 {
			t.Errorf("%s: %d programs", modes[i], len(exe))
			return
		}
		c := proc.Command(exe[0])
		c.Dir, c.Env = repo.Path("go"), append(os.Environ(), "JRT_OUT="+at("go-"+modes[i]))
		c.Run() //some of them fail on purpose
	})

	want, _ := filepath.Glob(filepath.Join(java, "*"))
	if len(want) < 30 {
		t.Fatalf("Java wrote only %d files", len(want))
	}
	for _, mode := range modes {
		for _, f := range want {
			a, _ := read(f)
			g, err := read(filepath.Join(at("go-"+mode), filepath.Base(f)))
			if err != nil || !bytes.Equal(a, g) {
				t.Errorf("%s %s\nJava: %s\nGo:   %s %v", mode, filepath.Base(f), a, g, err)
			}
		}
	}
}
