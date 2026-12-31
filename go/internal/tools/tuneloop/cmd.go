// Package tuneloop is bb tune-loop: a Shooter Hyper Tuner session + its video -> reviewed changes in the code (docs/TUNE_LOOP.md).
package tuneloop

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"biobuzz/internal/cli"
	"biobuzz/internal/logdirs"
	"biobuzz/internal/proc"
	. "biobuzz/internal/tools/matchreview/pyfmt"
)

//go:embed help/*.help
var helpFiles embed.FS

func init() {
	cli.Register("tune-loop", "SHT session + video -> flywheel table, gains, pods: start, checkpoint, analyze, apply, status (docs/TUNE_LOOP.md)", run)
}

// how the plan tells people to run this
const self = "bb tune-loop"

func parser() *Parser {
	help := func(name string) string {
		b, err := helpFiles.ReadFile("help/" + name + ".help")
		if err != nil {
			panic(err)
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	sub := func(name string, args ...Arg) *Parser {
		return &Parser{Name: name, Prog: "bb tune-loop " + name, Help: help(name), Args: args}
	}
	text := func(name string) Arg { return Arg{Name: name, Kind: 's'} }
	number := func(name string) Arg { return Arg{Name: name, Kind: 'f'} }
	flag := func(name string) Arg { return Arg{Name: name, Kind: 'b'} }
	return &Parser{Name: "tune_loop", Prog: "bb tune-loop", Help: help("root"), Subs: []*Parser{
		sub("start", text("name"), Arg{Name: "videos", Kind: 's', Nargs: '+'}, text("--sht"), text("--run"), text("--temporal"), flag("--no-pull")),
		sub("checkpoint", text("name"), number("t"), number("x"), number("y"), number("--heading"), text("--review"), Arg{Name: "--conf", Kind: 'f', Default: int64(1)}, text("--note")),
		sub("analyze", text("name")),
		sub("apply", text("name"), text("--only"), flag("--pods")),
		sub("status", Arg{Name: "name", Kind: 's', Nargs: '?'}),
	}}
}

func run(argv []string) int {
	cmd, a, code := parser().Parse(argv, os.Stdout, os.Stderr)
	if code >= 0 {
		return code
	}
	var err error
	switch cmd {
	case "start":
		err = start(a)
	case "checkpoint":
		err = checkpoint(a)
	case "analyze":
		err = analyze(a.Str("name"))
	case "apply":
		err = apply(a)
	case "status":
		err = status(a.Str("name"))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// another bb command, in a process of its own so its output can be kept
func tool(out io.Writer, args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	c := proc.Command(exe, args...)
	c.Dir = logdirs.Root()
	c.Env = append(os.Environ(), "BB_ROOT="+logdirs.Root())
	c.Stdout, c.Stderr = out, out
	if out == os.Stdout {
		c.Stderr = os.Stderr
	}
	return c.Run()
}

func toolLine(args ...string) string { return "$ bb " + strings.Join(args, " ") + "\n" }

var capture = runCaptured // the tests answer themselves

// stdout then stderr, as text; ok is exit code 0
func runCaptured(args ...string) (text string, ok bool, err error) {
	exe, err := os.Executable()
	if err != nil {
		return "", false, err
	}
	var out, bad bytes.Buffer
	c := proc.Command(exe, args...)
	c.Dir = logdirs.Root()
	c.Env = append(os.Environ(), "BB_ROOT="+logdirs.Root())
	c.Stdout, c.Stderr = &out, &bad
	err = c.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return "", false, fmt.Errorf("bb %s: %w", args[0], err)
	}
	return logdirs.Universal(out.String() + bad.String()), err == nil, nil
}
