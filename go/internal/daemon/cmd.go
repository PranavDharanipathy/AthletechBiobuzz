package daemon

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"biobuzz/internal/cli"
)

func init() {
	cli.Register("server", "the hot javac behind bb build: status | start | stop", run)
}

func run(args []string) int {
	what := "status"
	if len(args) > 0 {
		what = args[0]
	}
	if err := do(what); err != nil {
		fmt.Fprintln(os.Stderr, "bb server:", err)
		return 1
	}
	return 0
}

func do(what string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	s, err := current()
	if err != nil {
		return err
	}
	switch what {
	case "status":
		a, err := readAddress()
		if err != nil {
			fmt.Println("not running")
			return nil
		}
		lines, _, err := talk(ctx, a, []string{"ping"})
		if err != nil {
			fmt.Println("not running (server.txt is left over)")
			return nil
		}
		old := ""
		if a.id != s.id {
			old = ", an old version: the next build replaces it"
		}
		fmt.Printf("running, pid %s, port %s, %s%s\n", a.pid, a.port, strings.Join(lines[0][1:], " "), old)
	case "start":
		_, _, err := s.ask(ctx, "ping")
		return err
	case "stop":
		if a, err := readAddress(); err == nil {
			talk(ctx, a, []string{"stop"})
			forget(a)
		}
	default:
		return fmt.Errorf("no %q: status | start | stop", what)
	}
	return nil
}
