package tuningpull

import (
	"fmt"
	"os"

	"biobuzz/internal/cli"
)

const usage = `bb tuning             pull, then analyze (what every robot build does)
bb tuning pull        new tuner runs off the robot into logs/, if one is on adb
bb tuning analyze [SESSIONS CONSTANTS REPORT TURRET DRIVE ACCEPTED FLYWHEEL SHOOTER]
                      logs/ -> Constants/TunedConstants.java, the ShooterConstants shot table and tuning-data/REPORT.md
A missing robot, adb or file is said and never an error.`

func init() {
	cli.Register("tuning", "pull|analyze: the robot's tuner runs into the constants (every build does both)", run)
}

func run(args []string) int {
	what := "all"
	if len(args) > 0 {
		what, args = args[0], args[1:]
	}
	p := DefaultPaths()
	fields := []*string{&p.Sessions, &p.Constants, &p.Report, &p.Turret, &p.Drive, &p.Accepted, &p.Flywheel, &p.Shooter}
	if len(args) > len(fields) || (what != "analyze" && len(args) > 0) || (what != "all" && what != "pull" && what != "analyze") {
		fmt.Fprintln(os.Stderr, usage)
		if what == "help" || what == "-h" || what == "--help" {
			return 0
		}
		return 2
	}
	for i, a := range args {
		*fields[i] = a
	}
	if what != "analyze" {
		print(Pull())
	}
	if what != "pull" {
		lines, err := Analyze(p)
		print(lines)
		if err != nil {
			fmt.Printf("tuning: CONSTANTS NOT UPDATED: %v\n", err)
		}
	}
	return 0
}

func print(lines []string) {
	for _, l := range lines {
		fmt.Println(l)
	}
}
