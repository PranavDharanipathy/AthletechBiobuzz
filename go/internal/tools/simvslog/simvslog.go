// Package simvslog is bb sim-vs-log: the commands of a recorded run through the Sim's own models, and how far the Sim ends from the log.
package simvslog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"

	"biobuzz/internal/cli"
	"biobuzz/internal/cycle/build"
	"biobuzz/internal/cycle/job"
	"biobuzz/internal/daemon"
	"biobuzz/internal/repo"
)

func init() {
	cli.Register("sim-vs-log", "[run ...|comp|all] [--set key=value] [--split]: how far the Sim ends from what the robot's logs show, per system", run)
}

// its own program, as bb sim: it has the generated robot code in it
func program(ctx context.Context) (string, error) {
	t := build.Target{Name: "simvslog", Dir: repo.Path("go"), Pkg: "./internal/tools/simvslog/prog"}
	for range 5 {
		if _, err := daemon.Translate(ctx); err != nil {
			return "", err
		}
		exe, err := t.Ensure(ctx)
		again, terr := daemon.Translate(ctx)
		if terr == nil && again.Did {
			continue
		}
		if err != nil {
			return "", err
		}
		if exe.Changed() == "" {
			return exe.Path, nil
		}
	}
	return "", errors.New("the code kept changing while it was compiled")
}

// through a pipe: a hidden child can't be sure of our terminal
type through struct{ io.Writer }

func run(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	exe, err := program(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bb sim-vs-log:", err)
		return 2
	}
	c := job.New(ctx, exe, args...)
	c.Normal = true
	c.Dir = repo.Path("Sim")
	c.Env = append(os.Environ(), "PWD="+c.Dir, "BB_ROOT="+repo.Root())
	c.Stdout, c.Stderr = through{os.Stdout}, through{os.Stderr}
	err = c.Run()
	if ctx.Err() != nil {
		fmt.Fprintln(os.Stderr, "stopped")
		return 130
	}
	if code := job.ExitCode(err); code >= 0 {
		return code
	}
	fmt.Fprintln(os.Stderr, "bb sim-vs-log:", err)
	return 2
}
