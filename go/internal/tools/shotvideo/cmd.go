// Package shotvideo is `bb shot-video`: match video + robot logs -> which balls scored -> flywheel table changes (docs/VIDEO_SHOT_REVIEW.md).
package shotvideo

import (
	"bufio"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"biobuzz/internal/cli"
)

func init() {
	cli.Register("shot-video", "match video + robot logs -> marked balls -> flywheel table (docs/VIDEO_SHOT_REVIEW.md)", Run)
}

//go:embed help.txt
var helpText string

var stdout io.Writer = os.Stdout
var stderr io.Writer = os.Stderr

// a Python sys.exit: the text goes to stderr
type exit struct {
	code int
	msg  string
}

func (e exit) Error() string { return e.msg }

func die(format string, a ...any) error { return exit{1, fmt.Sprintf(format, a...)} }

func printf(format string, a ...any) { fmt.Fprintf(stdout, format, a...) }
func println(a ...any)               { fmt.Fprintln(stdout, a...) }

func help(cmd string) string {
	for _, part := range strings.Split(strings.ReplaceAll(helpText, "\r\n", "\n"), "@@")[1:] {
		name, text, _ := strings.Cut(part, "\n")
		if name == cmd {
			return text
		}
	}
	return ""
}

func usageError(cmd, msg string) error {
	u, _, _ := strings.Cut(help(cmd), "\n\n")
	prog := "bb shot-video"
	if cmd != "" {
		prog += " " + cmd
	}
	return exit{2, u + "\n" + prog + ": error: " + msg}
}

var commandOrder = []string{"new", "balls", "audio", "report", "motion", "sheet", "frame", "sync", "shot", "link", "at", "temporal", "mark", "compare", "fit"}

func specs() map[string]spec {
	name := pos{name: "name"}
	return map[string]spec{
		"new":    {[]pos{name, {name: "video"}, {name: "runs", nargs: '+'}}, []opt{{"no-autorotate", flag, false}}, cmdNew},
		"balls":  {[]pos{name}, nil, cmdBalls},
		"audio":  {[]pos{name}, nil, cmdAudio},
		"report": {[]pos{name}, nil, cmdReport},
		"motion": {[]pos{name}, []opt{{"roi", str, true}, {"fps", float, false}}, cmdMotion},
		"sheet": {[]pos{name}, []opt{{"from", float, true}, {"to", float, true}, {"fps", float, false}, {"roi", str, false},
			{"width", integer, false}, {"cols", integer, false}}, cmdSheet},
		"frame": {[]pos{name, {name: "t", kind: float}}, []opt{{"roi", str, false}, {"width", integer, false}}, cmdFrame},
		"sync": {[]pos{name}, []opt{{"run", str, true}, {"events", str, false}, {"audio", flag, false}, {"anchor", str, false},
			{"window", str, false}, {"tol", float, false}}, cmdSync},
		"shot": {[]pos{name, {name: "ball"}}, []opt{{"roi", str, false}, {"width", integer, false}, {"before", float, false},
			{"after", float, false}, {"step", integer, false}, {"cols", integer, false}}, cmdShot},
		"link": {[]pos{name, {name: "session", late: true}}, []opt{{"run", str, true}}, cmdLink},
		"at": {[]pos{name, {name: "t", kind: float}}, []opt{{"run", str, false}, {"window", float, false}, {"grep", str, false},
			{"kinds", str, false}}, cmdAt},
		"temporal": {[]pos{name, {name: "ball"}}, []opt{{"before", float, false}, {"after", float, false}, {"grep", str, false},
			{"kinds", str, false}}, cmdTemporal},
		"mark":    {[]pos{name, {name: "ball"}, {name: "outcome"}}, []opt{{"conf", float, false}, {"note", str, false}}, cmdMark},
		"compare": {[]pos{{name: "run"}}, nil, cmdCompare},
		"fit": {[]pos{{name: "names", nargs: '*'}}, []opt{{"apply", flag, false}, {"max-step", float, false}, {"min-change", float, false},
			{"window", float, false}, {"sigma", float, false}, {"gain", float, false}, {"gains", floatList, false}, {"spread", float, false},
			{"trust", float, false}, {"prior-offset", float, false}, {"prior-slope", float, false}}, cmdFit},
	}
}

func dispatch(argv []string) error {
	top, rest, err := parse("", []pos{{name: "cmd", nargs: 'P'}}, nil, argv)
	if err != nil {
		return err
	}
	cmd := top.list[0]
	sp, ok := specs()[cmd]
	if !ok {
		return usageError("", fmt.Sprintf("argument cmd: invalid choice: %s (choose from %s)", pyRepr(cmd), strings.Join(commandOrder, ", ")))
	}
	a, more, err := parse(cmd, sp.pos, sp.opts, top.list[1:])
	if err != nil {
		return err
	}
	if rest = append(rest, more...); len(rest) > 0 {
		return usageError("", "unrecognized arguments: "+strings.Join(rest, " "))
	}
	if cmd == "sync" && a.str("events") == "" && !a.bools["audio"] && a.str("anchor") == "" {
		return die("sync needs --events, --audio or --anchor")
	}
	return sp.run(a)
}

func Run(argv []string) (code int) {
	console := stdout
	out := bufio.NewWriterSize(console, 1<<16)
	stdout = out
	// bad input files: say what broke instead of a Go crash dump
	defer func() {
		r := recover()
		if err := out.Flush(); err != nil && code == 0 {
			code = 1
		}
		stdout = console
		if r != nil {
			fmt.Fprintf(stderr, "shot-video: %v\n", r)
			if os.Getenv("BB_TRACE") != "" {
				fmt.Fprintf(stderr, "%s", debug.Stack())
			}
			code = 1
		}
	}()
	err := dispatch(argv)
	var e exit
	var h helpExit
	switch {
	case err == nil:
		return 0
	case errors.As(err, &h):
		printf("%s", help(h.cmd))
		return 0
	case errors.As(err, &e):
		fmt.Fprintln(stderr, e.msg)
		return e.code
	}
	fmt.Fprintf(stderr, "shot-video: %v\n", err)
	return 1
}
