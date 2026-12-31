package cycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"time"

	"biobuzz/internal/cycle/build"
	"biobuzz/internal/cycle/build/self"
	"biobuzz/internal/cycle/job"
	"biobuzz/internal/repo"
)

const quiet = 40 * time.Millisecond

var (
	watched = map[string]bool{".java": true, ".kt": true, ".go": true, ".s": true, ".py": true, ".md": true, ".gradle": true, ".kts": true, ".xml": true, ".tsv": true, ".csv": true, ".json": true,
		".properties": true, ".db": true, ".txt": true}
	ignored = []string{".git/", ".gradle/", ".idea/", ".kotlin/", "build/", "go/.bb/", "go/gen/", "logs/", "temporal-logs/", "Sim/out/", "Sim/build/", "TeamCode/build/", "FtcRobotController/"}
)

func counts(rel string) bool {
	if !watched[path.Ext(rel)] || strings.HasPrefix(path.Base(rel), ".") {
		return false
	}
	for _, p := range ignored {
		if strings.HasPrefix(rel, p) {
			return false
		}
	}
	return true
}

func runWatch(args []string) int {
	if _, err := parseTest(args, true); err != nil {
		fmt.Fprintln(os.Stderr, "bb watch:", err)
		return 2
	}
	ctx, stop := interruptible()
	defer stop()
	saves := make(chan string, 1024)
	bad := make(chan error, 1)
	go func() { bad <- watchTree(ctx, repo.Root(), saves) }()
	seen := map[string]string{}
	//editors write a file several times, and a tool may write the same bytes again
	news := func(f string) bool {
		if f == "" {
			return true
		}
		if !counts(f) {
			return false
		}
		h := build.ReadFile(repo.Path(f)).Hash
		old, known := seen[f]
		seen[f] = h
		return !known || old != h
	}

	why := "start"
	for {
		run, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { defer close(done); once(run, why, args) }()
		changed := map[string]bool{}
		note := func(f string) {
			if news(f) {
				changed[f] = true
			}
		}
		for len(changed) == 0 {
			select {
			case f := <-saves:
				note(f)
			case err := <-bad:
				cancel()
				<-done
				if ctx.Err() != nil {
					return 0
				}
				fmt.Fprintln(os.Stderr, "bb watch:", err)
				return 2
			}
		}
		cancel()
		for settled := false; !settled; {
			select {
			case f := <-saves:
				note(f)
			case <-time.After(quiet):
				settled = true
			}
		}
		<-done
		why = ""
		for f := range changed {
			if why != "" {
				why = fmt.Sprintf("%d files", len(changed))
				break
			}
			why = path.Base(f)
		}
	}
}

// a bb cycle of its own, so a change to bb itself counts from the next save on
func once(ctx context.Context, why string, args []string) {
	fmt.Printf("\n%s  %s\n", time.Now().Format("15:04:05"), why)
	exe, err := self.Update(ctx)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		var c *build.CompileError
		if errors.As(err, &c) {
			fmt.Println("RED  bb's own source doesn't compile:\n" + clip(c.Text, 15))
			return
		}
		fmt.Println("RED ", err)
		return
	}
	c := job.New(ctx, exe, append([]string{"cycle"}, args...)...)
	c.Env = self.Same(append(os.Environ(), "BB_ROOT="+repo.Root()))
	text, err := c.CombinedOutput()
	if ctx.Err() != nil {
		return
	}
	fmt.Print(string(text))
	if job.ExitCode(err) < 0 {
		fmt.Println(err)
	}
}
