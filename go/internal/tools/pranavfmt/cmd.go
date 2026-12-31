package pranavfmt

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"biobuzz/internal/cli"
)

const usage = `usage: bb fmt [--check] files.java...
Pranav's Java style (DEV_NOTES): wrapped statements joined, else on its own line, blank line after a method's {.
`

func init() {
	cli.Register("fmt", "format Java to Pranav's style: [--check] files", func(args []string) int {
		return run(args, os.Stdout, os.Stderr)
	})
}

type result struct {
	changed  bool
	text     string
	warnings []string
	err      error
}

func one(path string) result {
	b, err := os.ReadFile(path)
	if err != nil {
		return result{err: err}
	}
	if !utf8.Valid(b) {
		return result{err: errors.New(path + ": not UTF-8")}
	}
	out, w := Format(string(b), path)
	return result{changed: out != string(b), text: out, warnings: w}
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprint(stdout, usage)
		return 0
	}
	check := len(args) > 0 && args[0] == "--check"
	if check {
		args = args[1:]
	}
	//it reads anything as Java and mangles it: nothing is touched if one argument isn't Java
	bad := false
	for _, p := range args {
		if !strings.HasSuffix(strings.ToLower(p), ".java") {
			fmt.Fprintf(stderr, "not a Java file: %s\n", p)
			bad = true
		}
	}
	if bad {
		return 2
	}
	results := make([]result, len(args))
	var wg sync.WaitGroup
	slots := make(chan struct{}, min(8, runtime.NumCPU()))
	for i, p := range args {
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = one(p)
			<-slots
		}()
	}
	wg.Wait()
	var warnings []string
	changed := 0
	written := map[string]bool{}
	for i, p := range args {
		r := results[i]
		//named twice: look again at what's there now
		if written[p] {
			r = one(p)
		}
		if r.err != nil {
			fmt.Fprintln(stderr, r.err)
			return 1
		}
		warnings = append(warnings, r.warnings...)
		if !r.changed {
			continue
		}
		changed++
		fmt.Fprintln(stdout, "changed:", p)
		if !check {
			if err := os.WriteFile(p, []byte(r.text), 0o666); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			written[p] = true
		}
	}
	for _, w := range warnings {
		fmt.Fprintln(stdout, "warning:", w)
	}
	what := "changed"
	if check {
		what = "would change"
	}
	fmt.Fprintf(stdout, "%d file(s) %s\n", changed, what)
	return 0
}
