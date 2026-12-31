// Package self runs before main: go/.bb/bb-<hash>.exe checks its own sources and hands over to a new build when they changed.
package self

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"

	"biobuzz/internal/cycle/build"
)

func target(goDir string) build.Target {
	return build.Target{Name: "bb", Dir: goDir, Pkg: "./cmd/bb", NoSQL: true}
}

func init() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	var overlay bool
	for f := range strings.FieldsSeq(os.Getenv("GOFLAGS")) {
		overlay = overlay || strings.Contains(f, "-overlay")
	}
	dir := filepath.Dir(exe)
	boot := os.Getenv("BB_BOOT")
	if boot == "" && (filepath.Base(dir) != ".bb" || !strings.HasPrefix(filepath.Base(exe), "bb-")) {
		return
	}
	if overlay {
		fmt.Fprintln(os.Stderr, "bb: GOFLAGS has an -overlay, and bb builds what is in the folder: it would judge the wrong code (bb swarm race: --mode copy)")
		os.Exit(2)
	}
	//a child of a bb that has just looked
	same := os.Getenv("BB_SAME")
	os.Unsetenv("BB_SAME")
	if boot == "" && same != "" && strings.EqualFold(filepath.ToSlash(exe), same) {
		return
	}
	goDir := filepath.Dir(dir)
	if boot != "" {
		goDir = boot
		os.Unsetenv("BB_BOOT")
		if d := os.Getenv("BB_CWD"); d != "" {
			os.Chdir(d)
		}
	}
	goDir = filepath.ToSlash(goDir)
	if d, err := os.Getwd(); err == nil {
		os.Setenv("BB_CWD", filepath.ToSlash(d))
	}
	if os.Getenv("BB_ROOT") == "" {
		os.Setenv("BB_ROOT", filepath.ToSlash(filepath.Dir(goDir)))
	}
	if boot == "" {
		if target(goDir).Own(filepath.ToSlash(exe)) {
			return
		}
	}
	os.Exit(handOver(goDir))
}

// Same adds to a child bb's variables that this very executable needn't be looked over again
func Same(env []string) []string {
	exe, _ := os.Executable()
	return append(env, "BB_SAME="+filepath.ToSlash(exe))
}

func handOver(goDir string) int {
	e, err := target(goDir).Ensure(context.Background())
	if err != nil {
		var c *build.CompileError
		if errors.As(err, &c) {
			fmt.Fprintf(os.Stderr, "bb's own source doesn't compile (nothing was run):\n%s\n", c.Text)
		} else {
			fmt.Fprintln(os.Stderr, "bb:", err)
		}
		return 2
	}
	return Run(e.Path)
}

// the same command line in another bb, as if it had been this one
func Run(exe string) int {
	c := exec.Command(exe, os.Args[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	signal.Notify(make(chan os.Signal, 1), os.Interrupt)
	if err := c.Run(); err != nil {
		if x, ok := err.(*exec.ExitError); ok && x.ExitCode() >= 0 {
			return x.ExitCode()
		}
		fmt.Fprintln(os.Stderr, "bb:", err)
		return 2
	}
	return 0
}

// Update builds a new bb when its sources changed
func Update(ctx context.Context) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	e, err := target(filepath.ToSlash(filepath.Dir(filepath.Dir(exe)))).Ensure(ctx)
	if err != nil {
		return "", err
	}
	return e.Path, nil
}
