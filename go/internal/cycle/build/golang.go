package build

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"biobuzz/internal/cycle/job"
	"biobuzz/internal/proc"
)

// what it's built for: this PC, and a Mac in the tests
var goos, goarch = runtime.GOOS, runtime.GOARCH

// the usual places: an app that wasn't started from a terminal has a short PATH. The script bb has the same list
func goFolders() []string {
	home, _ := os.UserHomeDir()
	return []string{"C:/Program Files/Go/bin", home + "/sdk/go/bin", "/usr/local/go/bin", "/opt/homebrew/bin", "/usr/local/bin", "/usr/lib/go/bin", "/snap/bin"}
}

func lookGo() (string, error) {
	g, err := exec.LookPath("go")
	if err != nil {
		for _, d := range goFolders() {
			if _, e := os.Stat(d + "/go" + exeSuffix()); e == nil {
				g, err = d+"/go"+exeSuffix(), nil
				break
			}
		}
	}
	if err != nil {
		return "", errors.New("bb needs Go 1.27 or newer to build what changed, and there is none here: https://go.dev/dl")
	}
	if real, err := filepath.EvalSymlinks(g); err == nil {
		g = real
	}
	return g, nil
}

// Go is the go command for code that may open the profile database
func Go(ctx context.Context, dir string, args ...string) *job.Cmd {
	return golang(ctx, dir, true, args...)
}

func golang(ctx context.Context, dir string, sqlite bool, args ...string) *job.Cmd {
	g, err := lookGo()
	if err != nil {
		g = "go"
	}
	c := job.New(ctx, g, args...)
	c.Dir, c.Normal = dir, true
	if err != nil {
		c.Err = err
	}
	c.Env = append(append(os.Environ(), plain()...), settings(goos, goarch, sqlite)...)
	c.Env = append(c.Env, "GOTOOLCHAIN=local", "GOWORK=off", "PWD="+dir)
	return c
}

// what somebody's shell or `go env -w` says about other work doesn't count here
func plain() []string {
	return []string{"GOENV=off", "GOOS=" + goos, "GOARCH=" + goarch, "GOAMD64=v1", "GOARM64=", "GOEXPERIMENT=", "GODEBUG=", "GOROOT="}
}

func settings(goos, goarch string, sqlite bool) []string {
	flags, cgo := "GOFLAGS=-buildvcs=false", "CGO_ENABLED=0"
	for _, f := range mathFlags(goarch) {
		flags += " -gcflags=all=" + f
	}
	if sqlite && needsC(goos) {
		cgo = "CGO_ENABLED=1"
	}
	return []string{flags, cgo}
}

// only amd64 leaves a*b + c alone: elsewhere (new Macs) Go rounds once where Java rounds twice, unless it's told not to
func mathFlags(goarch string) []string {
	if goarch == "amd64" {
		return nil
	}
	return []string{"-d=fmahash=qn"}
}

// Windows brings an SQLite that jrt calls without C, the others have a library to link
var needsC = func(goos string) bool { return goos != "windows" }

// CompilerThere says what to install when SQLite can't be linked
func CompilerThere() error {
	return compilerThere(goos, os.Getenv("CC"), func(name string, args ...string) error {
		if len(args) == 0 {
			_, err := exec.LookPath(name)
			return err
		}
		return proc.Command(name, args...).Run()
	})
}

func compilerThere(goos, cc string, try func(name string, args ...string) error) error {
	const why = "the sims and the tests open the profile database, and SQLite needs a C compiler here: "
	f := strings.Fields(cc)
	switch {
	case !needsC(goos):
	case len(f) > 0:
		if try(f[0]) != nil {
			return errors.New(why + "CC is " + cc + ", and there is no such program")
		}
	case goos == "darwin":
		//cc is there on every Mac, but without Apple's tools it only opens a window
		if try("xcode-select", "-p") != nil {
			return errors.New(why + "run  xcode-select --install  and then this again (bb build, check, lint, guard and review work without)")
		}
	case try("gcc") != nil:
		return errors.New(why + "install gcc and SQLite's header (Debian, Ubuntu: sudo apt install gcc libsqlite3-dev), then this again")
	}
	return nil
}

// a missing library in words that help
func hint(text string) string {
	if strings.Contains(text, "sqlite3.h") || strings.Contains(text, "lsqlite3") {
		return text + "\nSQLite's header or library is missing. Debian, Ubuntu: sudo apt install libsqlite3-dev. Mac: xcode-select --install"
	}
	return text
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}
