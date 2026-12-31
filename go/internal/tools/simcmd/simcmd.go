package simcmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"

	"biobuzz/internal/cli"
	"biobuzz/internal/cycle/build"
	"biobuzz/internal/cycle/job"
	"biobuzz/internal/daemon"
	"biobuzz/internal/repo"
)

func init() {
	cli.Register("sim", "the sims, predictions and the robot profile, on the robot's code as it is now (bb sim help)", func(args []string) int { return run(arguments(args)) })
	cli.Register("profile", "the robot profile database: report, list, get, set, import-..., docs (bb sim help)", func(args []string) int {
		return run(append([]string{"profile"}, args...))
	})
}

var scenarios = []string{"drive", "launcher", "localization", "loop", "esd", "turret", "flywheel", "all"}

// "bb sim esd" is "bb sim sim esd"
func arguments(args []string) []string {
	if len(args) > 0 && slices.Contains(scenarios, args[0]) {
		return append([]string{"sim"}, args...)
	}
	return args
}

// its own program: bb can't have the generated robot code in it, a fresh clone or a Java error would leave no bb to generate it
func program(ctx context.Context) (string, error) {
	t := build.Target{Name: "sim", Dir: repo.Path("go"), Pkg: "./internal/tools/simcmd/prog"}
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
		fmt.Fprintln(os.Stderr, "bb sim:", err)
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
	fmt.Fprintln(os.Stderr, "bb sim:", err)
	return 2
}
