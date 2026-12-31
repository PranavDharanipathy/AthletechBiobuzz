// Package contextcheck keeps the docs true to the code and stops a turn with a known mistake in it (CONTEXT.md, MISTAKES.md;
// was tools/context_check.py).
package contextcheck

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"biobuzz/internal/cli"
	"biobuzz/internal/repo"
)

func init() {
	cli.Register("check", "docs, WIPTest, safety lint, auto clearance, test guard (ends every turn)", Run)
}

const help = `Keeps the docs true to the code (CONTEXT.md).

  bb check                             everything (exit 1 on an ERROR)
  bb check route <file>                the docs that belong to a file
  bb check index                       rewrite the doc index in AGENTS.md
  bb check wiptest-reviewed "<why>"    record why WIPTest still matches the robot after a mechanism change
`

// what the messages tell people to run
const self = "./bb check"

func Run(args []string) int {
	t, err := open(repo.Root())
	if err != nil {
		fmt.Fprintln(os.Stderr, "context check couldn't run:", err)
		return 1
	}
	defer t.git.Close()
	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	what := ""
	if len(args) > 0 {
		what = args[0]
	}
	switch {
	case what == "-h" || what == "--help":
		fmt.Fprint(out, help)
		return 0
	case what == "route" && len(args) > 1:
		err = t.route(out, args[1])
	case what == "index":
		err = t.writeIndex(out)
	case what == "wiptest-reviewed":
		err = t.recordReview(out, strings.Join(args[1:], " "))
	case what == "" || what == "check":
		return t.check(out)
	default:
		fmt.Fprint(os.Stderr, help)
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
