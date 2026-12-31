// Package flywheelfit is bb flywheel-fit: the flywheel's wheel model (FlywheelModel.java) from robot logs, fitted on encoder counts.
package flywheelfit

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"biobuzz/internal/cli"
	"biobuzz/internal/tools/flywheelfit/np"
)

const help = `usage: bb flywheel-fit [-h] {fit,compare,balls} ...

Robot logs -> the flywheel's wheel model (the one in Systems/Flywheel/FlywheelModel.java), fitted on encoder COUNTS.

  bb flywheel-fit fit RUN...       fit each run (and all of them together), say if it can be trusted
  bb flywheel-fit fit RUN --no-save   print only
  bb flywheel-fit compare RUN...   the code's constants, the session's result and a fresh fit flown open
                                                   loop for 0.3 / 1 / 3 s against what the wheel really did
  bb flywheel-fit balls RUN...     what each ball took and how far apart they were

New logs have flywheel.count1 / count2 / count_time. Old logs (the one-motor shooter, labelled) give counts as
cumsum(round(estimate x loop_dt)). Old Autotuner runs are fitted on their IDENTIFY stage (--all: every ball-free stretch).
Writes tuning-data/flywheel-fit/<run>.properties. plant.properties there is the old robot's and is never touched.

positional arguments:
  {fit,compare,balls}

options:
  -h, --help           show this help message and exit`

const top = "usage: bb flywheel-fit [-h] {fit,compare,balls} ..."

var commands = map[string]*np.Parser{
	"fit": {Usage: "usage: bb flywheel-fit fit [-h] [--all] [--no-save] runs [runs ...]", Options: []np.Option{{Name: "--all"}, {Name: "--no-save"}},
		Help: `usage: bb flywheel-fit fit [-h] [--all] [--no-save] runs [runs ...]

positional arguments:
  runs

options:
  -h, --help  show this help message and exit
  --all       old Autotuner runs: every ball-free stretch, not just IDENTIFY
  --no-save`},
	"compare": {Usage: "usage: bb flywheel-fit compare [-h] runs [runs ...]",
		Help: `usage: bb flywheel-fit compare [-h] runs [runs ...]

positional arguments:
  runs

options:
  -h, --help  show this help message and exit`},
	"balls": {Usage: "usage: bb flywheel-fit balls [-h] [--model MODEL] runs [runs ...]", Options: []np.Option{{Name: "--model", Value: true}},
		Help: `usage: bb flywheel-fit balls [-h] [--model MODEL] runs [runs ...]

positional arguments:
  runs

options:
  -h, --help     show this help message and exit
  --model MODEL  part of a saved fit's run name (default: own fit if trusted,
                 else the newest trusted one)`},
}

func init() {
	cli.Register("flywheel-fit", "fit / compare / balls RUN...: the flywheel's wheel model from robot logs", run)
}

func run(args []string) int {
	main := &np.Parser{Prog: "bb flywheel-fit", Usage: top, Help: help}
	n := slices.IndexFunc(args, func(a string) bool { return !np.IsOption(a) })
	if n < 0 {
		n = len(args)
	}
	early, code := main.Parse(args[:n])
	if code >= 0 {
		return code
	}
	if args = args[n:]; len(args) == 0 {
		return main.Fail("the following arguments are required: cmd")
	}
	p, ok := commands[args[0]]
	if !ok {
		return main.Fail("argument cmd: invalid choice: '" + args[0] + "' (choose from fit, compare, balls)")
	}
	p.Prog = "bb flywheel-fit " + args[0]
	got, code := p.Parse(args[1:])
	if code >= 0 {
		return code
	}
	if len(got.Rest) == 0 {
		return p.Fail("the following arguments are required: runs")
	}
	if extra := append(early.Extra, got.Extra...); len(extra) > 0 {
		return main.Fail("unrecognized arguments: " + strings.Join(extra, " "))
	}
	var err error
	_, all := got.Flags["--all"]
	_, keep := got.Flags["--no-save"]
	switch args[0] {
	case "fit":
		err = cmdFit(got.Rest, all, !keep)
	case "compare":
		err = cmdCompare(got.Rest)
	case "balls":
		err = cmdBalls(got.Rest, got.Flags["--model"])
	}
	if err != nil {
		var q quit
		if errors.As(err, &q) {
			fmt.Fprintln(os.Stderr, string(q))
		} else {
			fmt.Fprintln(os.Stderr, "flywheel-fit:", err)
		}
		return 1
	}
	return 0
}

// sys.exit(message)
type quit string

func (q quit) Error() string { return string(q) }
