// Package safetylint finds robot-code mistakes that already happened once (MISTAKES.md; was tools/safety_lint.py).
package safetylint

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"

	"biobuzz/internal/cli"
	"biobuzz/internal/repo"
	"biobuzz/internal/tools/testguard/ngit"
	"biobuzz/internal/tools/testguard/pytext"
)

func init() {
	cli.Register("lint", "robot-code mistakes that already happened once (MISTAKES.md)", Run)
}

const help = `Robot-code checks for mistakes that already happened once (MISTAKES.md). Run by bb check (errors block a turn).

  bb lint        list findings (exit 1 if any)

M1 exact equality on a sensor reading: "position == lastPosition" decided "not moving" in the turret's dead-encoder cutoff; the
   encoder flickers +-1 count, so a jammed turret was pushed at 5.7 V for 3 s and never cut (2026-12-10). Compare against a
   tolerance. A line that really means exact (an integer count, a NaN test "x == x") says why: "//exact ok: <why>".
M10 recorded but never read: WIPTest recorded intake_motor.velocity but never called intake.update() (the only read), so it
   logged 0 and the agent called a working encoder dead (2026-12-10). A file that records an IntakeMotor
   (RobotRecording.intakeMotor(r, x)) must call x.update() or hand x to an Intake subsystem (new Intake(x), or say
   on that line who reads it: "//read by: <who>".
`

type Source struct{ Path, Text string }

var (
	equality = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`\b(\w*(?:[Pp]osition|[Vv]elocity|[Rr]eading|[Mm]easured|[Rr]aw[A-Z]\w*|[Ee]ncoder|[Ss]peed|[Hh]eading|[Vv]olts?)\w*)\s*(==|!=)\s*([A-Za-z_]\w*(?:\.\w+)*(?:\(\))?)`)
	})
	records = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`RobotRecording\.intakeMotor\(\s*[\w.]+\s*,\s*([\w.]+)\s*\)`)
	})
	quoted = regexp.MustCompile(`"(?:\\.|[^"\\])*"`)
)

// Findings: files in the order to report them, .java only.
func Findings(files []Source) []string {
	exact, unread := make([][]string, len(files)), make([][]string, len(files))
	ngit.Each(len(files), func(i int) {
		exact[i] = exactEquality(files[i])
		unread[i] = neverRead(files[i])
	})
	var out []string
	for _, f := range append(exact, unread...) {
		out = append(out, f...)
	}
	return out
}

func exactEquality(f Source) (out []string) {
	n := 0
	for line := range strings.Lines(f.Text) {
		n++
		code := pytext.Before(line, "//")
		if !strings.Contains(code, "==") && !strings.Contains(code, "!=") || strings.Contains(line, "exact ok") {
			continue
		}
		code = quoted.ReplaceAllLiteralString(code, `""`)
		for _, m := range equality().FindAllStringSubmatch(code, -1) {
			a, op, b := m[1], m[2], m[3]
			if a == b || b == "null" || b == "true" || b == "false" || strings.Trim(b, "ABCDEFGHIJKLMNOPQRSTUVWXYZ_") == "" {
				continue
			}
			out = append(out, fmt.Sprintf("%s:%d: exact %s on a sensor value (%s %s %s): use a tolerance, or mark `//exact ok: why` (MISTAKES.md M1)", f.Path, n, op, a, op, b))
		}
	}
	return out
}

func neverRead(f Source) (out []string) {
	if !strings.Contains(f.Text, "RobotRecording.intakeMotor(") {
		return nil
	}
	for _, m := range records().FindAllStringSubmatchIndex(f.Text, -1) {
		v := f.Text[m[2]:m[3]]
		line := pytext.Before(f.Text[m[0]:], "\n")
		if strings.Contains(line, "read by:") || strings.HasSuffix(v, ".motor") || strings.Contains(f.Text, v+".update()") || strings.Contains(f.Text, "new Intake("+v) {
			continue
		}
		n := strings.Count(f.Text[:m[0]], "\n") + 1
		out = append(out, fmt.Sprintf("%s:%d: records IntakeMotor %s but never calls %s.update(), its only encoder read: it logs 0 (MISTAKES.md M10)", f.Path, n, v, v))
	}
	return out
}

func load(root string) ([]Source, error) {
	var files []Source
	for _, p := range pytext.Walk(root, repo.TeamCode) {
		if strings.HasSuffix(p, ".java") {
			files = append(files, Source{Path: p})
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no robot code in %s/%s", root, repo.TeamCode)
	}
	errs := make([]error, len(files))
	ngit.Each(len(files), func(i int) { files[i].Text, errs[i] = pytext.Read(root + "/" + files[i].Path) })
	return files, errors.Join(errs...)
}

func Run(args []string) int {
	if len(args) > 0 {
		fmt.Print(help)
		if args[0] == "-h" || args[0] == "--help" {
			return 0
		}
		return 2
	}
	files, err := load(repo.Root())
	if err != nil {
		fmt.Fprintln(os.Stderr, "safety lint:", err)
		return 1
	}
	found := Findings(files)
	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	for _, f := range found {
		fmt.Fprintln(out, "ERROR "+f)
	}
	fmt.Fprintf(out, "safety lint: %d findings\n", len(found))
	if len(found) > 0 {
		return 1
	}
	return 0
}
