package cycle

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"biobuzz/internal/cli"
	"biobuzz/internal/cycle/own"
	"biobuzz/internal/daemon"
	"biobuzz/internal/gotest"
)

func init() {
	cli.Register("build", "does all of TeamCode compile (Java 8, only calls the hub has); a hot javac, no apk", runBuild)
	cli.Register("apk", "the real app: gradle :TeamCode:assembleDebug [gradle arguments]", runApk)
	cli.Register("test", "the robot's tests in Go: [regex] [-v] [-n workers] [-timeout 60s] [-fresh] [-now]", runTest)
	cli.Register("selftest", "bb's own Go tests (go/jrt, translate, internal), when something there changed: [-fresh] [-now]", runOwn)
	cli.Register("cycle", "build, test and every check at once. Last line = verdict, exit 0 green, 1 red, 3 red with only the known failure: [--apk] [test arguments]", runCycle)
	cli.Register("watch", "bb cycle on every save, the running one is dropped when a newer save lands", runWatch)
}

func interruptible() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt)
}

func runBuild(args []string) int {
	ctx, stop := interruptible()
	defer stop()
	t := time.Now()
	c, err := daemon.Check(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bb build:", err)
		return 2
	}
	for _, p := range c.Bad {
		fmt.Println(p)
	}
	if c.Note != "" {
		fmt.Println("note:", c.Note)
	}
	if len(c.Bad) > 0 {
		fmt.Printf("build FAIL  %s  %d errors in %d Java files (%s)\n", took(time.Since(t)), len(c.Bad), c.Files, c.Mode)
		return 1
	}
	fmt.Printf("build ok  %s  %d Java files (%s)\n", took(time.Since(t)), c.Files, c.Mode)
	return 0
}

type testArgs struct {
	gotest.Options
	verbose, apk bool
}

func parseTest(args []string, cycle bool) (*testArgs, error) {
	a := &testArgs{}
	value := func(i *int) (string, error) {
		*i++
		if *i >= len(args) {
			return "", fmt.Errorf("%s needs a value", args[*i-1])
		}
		return args[*i], nil
	}
	for i := 0; i < len(args); i++ {
		x := args[i]
		switch strings.TrimLeft(x, "-") {
		case "v":
			a.verbose = true
		case "fresh":
			a.Fresh = true
		case "now":
			a.Now = true
		case "apk":
			if !cycle {
				return nil, errors.New("--apk belongs to bb cycle")
			}
			a.apk = true
		case "n":
			v, err := value(&i)
			if err != nil {
				return nil, err
			}
			if a.Workers, err = strconv.Atoi(v); err != nil || a.Workers < 1 {
				return nil, fmt.Errorf("-n %s: how many processes at once?", v)
			}
		case "timeout":
			v, err := value(&i)
			if err != nil {
				return nil, err
			}
			if a.Timeout, err = time.ParseDuration(v); err != nil || a.Timeout <= 0 {
				return nil, fmt.Errorf("-timeout %s: like 60s", v)
			}
		default:
			if strings.HasPrefix(x, "-") || a.Filter != "" {
				return nil, fmt.Errorf("don't know %q: [regex] [-v] [-n workers] [-timeout 60s] [-fresh] [-now]", x)
			}
			a.Filter = x
		}
	}
	return a, nil
}

func runTest(args []string) int {
	a, err := parseTest(args, false)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bb test:", err)
		return 2
	}
	ctx, stop := interruptible()
	defer stop()
	a.Each = func(t *gotest.Result) {
		if t.Bad() || a.verbose {
			fmt.Println(t)
		}
		if a.verbose && !t.Cached && strings.TrimSpace(t.Output) != "" {
			fmt.Println("    | " + strings.ReplaceAll(strings.TrimRight(t.Output, "\n"), "\n", "\n    | "))
		}
	}
	r, err := gotest.Run(ctx, a.Options)
	if ctx.Err() != nil {
		fmt.Println("stopped")
		return 130
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bb test:", explain(err, 40))
		return 2
	}
	for _, n := range r.News {
		fmt.Println(n)
	}
	if r.Moved {
		fmt.Println("note: the code was saved while they ran, this is about how it was before that")
	}
	word, code := "FAIL", 1
	switch {
	case r.Green():
		word, code = r.Status, 0
	case r.OnlyKnown():
		word, code = "FAIL, only the known failure", knownRed
	}
	fmt.Printf("%s  %s  %s, %d at once\n", word, took(time.Duration(r.WallMs*1e6)), summary(r), r.Workers)
	return code
}

func runOwn(args []string) int {
	fresh, now := false, false
	for _, a := range args {
		switch strings.TrimLeft(a, "-") {
		case "fresh":
			fresh = true
		case "now":
			now = true
		default:
			fmt.Fprintf(os.Stderr, "bb selftest: don't know %q: [-fresh] [-now]\n", a)
			return 2
		}
	}
	ctx, stop := interruptible()
	defer stop()
	t := time.Now()
	r, err := own.Run(ctx, fresh, now)
	if ctx.Err() != nil {
		fmt.Println("stopped")
		return 130
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bb selftest:", err)
		return 2
	}
	for _, f := range r.Failed {
		fmt.Println("FAIL " + strings.ReplaceAll(f, "\n", "\n    "))
	}
	word, code := "ok", 0
	if r.Elsewhere {
		word, code = "?", 2
	}
	if len(r.Failed) > 0 {
		word, code = "FAIL", 1
	}
	fmt.Printf("%s  %s  %s\n", word, took(time.Since(t)), ownLine(r))
	return code
}

func runCycle(args []string) int {
	a, err := parseTest(args, true)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bb cycle:", err)
		return 2
	}
	ctx, stop := interruptible()
	defer stop()
	return whole(ctx, a.apk, a.Options)
}

func runApk(args []string) int {
	ctx, stop := interruptible()
	defer stop()
	t := time.Now()
	var w io.Writer
	if len(args) > 0 && args[0] == "-v" {
		args, w = args[1:], os.Stdout
	}
	o := apk(ctx, args, w)
	if ctx.Err() != nil {
		fmt.Println("stopped")
		return 130
	}
	for _, d := range o.detail {
		fmt.Println(d)
	}
	if !o.ok {
		fmt.Printf("apk FAIL  %s  %s\n", took(time.Since(t)), o.line)
		return 1
	}
	fmt.Printf("apk ok  %s  %s\n", took(time.Since(t)), o.line)
	return 0
}
