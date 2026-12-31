// Package logs is `bb logs` (was tools/logs.py): every log off the robot into logs/.
package logs

import (
	"fmt"
	"io"
	"os"

	"biobuzz/internal/cli"
)

const usage = `Move every log off the robot into logs/ (LOGS.md): pull, md5-verify, compress big files, then delete from the robot.

bb logs move      pull + verify everything, delete verified copies from the robot, say if it's safe to unplug
bb logs copy      the same without deleting anything on the robot
bb logs status    what's on the robot vs here
bb logs migrate   one-time: old tuning-data/* log folders -> logs/
bb logs compress  gzip (verified) frames.bin / events.bin / events.csv over 1 MB
`

func init() {
	cli.Register("logs", "move every log off the robot: move, copy, status, migrate, compress", func(args []string) int {
		return Run(args, os.Stdout, os.Stderr)
	})
}

func Run(args []string, stdout, stderr io.Writer) int {
	cmd := "status"
	if len(args) > 0 {
		cmd = args[0]
	}
	var err error
	code := 0
	switch cmd {
	case "move", "copy":
		code, err = move(stdout, cmd == "move")
	case "status":
		err = status(stdout)
	case "migrate":
		err = migrate(stdout)
	case "compress":
		err = compressAll(stdout)
	default:
		fmt.Fprint(stderr, usage, "\n")
		return 1
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return code
}
