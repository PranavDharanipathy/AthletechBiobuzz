// Package skills lists, lints, tests and switches the skills in .claude/skills (was tools/skills.py).
package skills

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"biobuzz/internal/cli"
	"biobuzz/internal/repo"
	"biobuzz/internal/tools/testguard/pytext"
)

func init() {
	cli.Register("skills", "Claude Code skills: list, lint, test, switch on and off", func(args []string) int {
		return run(repo.Root(), os.Stdout, os.Stderr, args)
	})
}

const help = `Claude Code skills in .claude/skills: list, lint, test, and switch them on/off (.claude/skills/README.md).

  bb skills list              name, listing chars, body tokens, paths, fork, on/off
  bb skills check             lint every skill (exit 1 on ERROR)
  bb skills test              run every skill's scripts/test_*.py
  bb skills off NAME|GROUP..  move to .claude/skills-off (out of the listing, never loads)
  bb skills on NAME|GROUP..   move back
  bb skills focus GROUP..     only CORE + these groups on
  bb skills all               everything on
Groups: electrical, control, libs, ftc, core.
`

const self = "bb skills"

const (
	descCap      = 1536
	bodyTokens   = 5000
	listingChars = 12000
)

var core = []string{"robustness-audit", "log-power-analysis", "ftc-code-review", "ftc-diagnostics"}

func (t *tool) group(name string) []string {
	switch name {
	case "core":
		return core
	case "electrical":
		return []string{"power-budget", "electrical-transients", "motor-actuator-models", "log-power-analysis"}
	case "control":
		return []string{"control-theory", "controller-tuning", "prediction-estimation", "loop-timing-dt", "vibration-noise", "robustness-audit"}
	case "libs":
		return []string{"pedro-pathing", "pinpoint", "limelight", "ftc-dashboard"}
	case "ftc":
		return slices.DeleteFunc(append(skillDirs(t.on), skillDirs(t.off)...), func(d string) bool { return !strings.HasPrefix(d, "ftc-") })
	}
	return []string{name}
}

type tool struct {
	root, on, off string
	out           io.Writer
	err           error
}

func run(root string, out, stderr io.Writer, args []string) int {
	t := &tool{root: root, on: root + "/.claude/skills", off: root + "/.claude/skills-off", out: out}
	code := 0
	cmd := "help"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "help", "-h", "--help":
		fmt.Fprint(out, help)
	case "list":
		t.list()
	case "check":
		code = t.check()
	case "test":
		code = t.test()
	case "off":
		t.move(args, t.on, t.off)
	case "on":
		t.move(args, t.off, t.on)
	case "focus":
		t.focus(args)
	case "all":
		t.move(skillDirs(t.off), t.off, t.on)
	default:
		fmt.Fprint(out, help)
		return 2
	}
	if t.err != nil {
		fmt.Fprintln(stderr, t.err)
		return 1
	}
	return code
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func isDir(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }

func skillDirs(base string) (out []string) {
	list, _ := os.ReadDir(base)
	for _, e := range list {
		if st, err := os.Stat(base + "/" + e.Name() + "/SKILL.md"); err == nil && st.Mode().IsRegular() {
			out = append(out, e.Name())
		}
	}
	return out
}

type skill struct {
	meta map[string]string // nil: no frontmatter
	body string
}

var (
	front = regexp.MustCompile(`(?s)^---\n(.*?)\n---\n`)
	key   = regexp.MustCompile(`^([A-Za-z_-]+):\s*(.*)$`)
)

func parse(path string) (skill, error) {
	text, err := pytext.Read(path)
	if err != nil {
		return skill{}, err
	}
	m := front.FindStringSubmatchIndex(text)
	if m == nil {
		return skill{body: text}, nil
	}
	s := skill{map[string]string{}, text[m[1]:]}
	k := ""
	for _, l := range pytext.SplitLines(text[m[2]:m[3]]) {
		if km := key.FindStringSubmatch(l); km != nil {
			k = km[1]
			s.meta[k] = pytext.Strip(km[2])
		} else if k != "" {
			s.meta[k] += " " + pytext.Strip(l)
		}
	}
	return s, nil
}

func (s skill) listing() int {
	return utf8.RuneCountInString(s.meta["description"]) + utf8.RuneCountInString(s.meta["when_to_use"])
}

func (s skill) tokens() int { return utf8.RuneCountInString(s.body) / 4 }

func (s skill) listed() bool { return s.meta["disable-model-invocation"] != "true" }

func (t *tool) list() {
	total := 0
	fmt.Fprintf(t.out, "%-30s %4s %6s %6s %-5s %s\n", "skill", "on", "list", "body", "fork", "paths")
	for _, base := range []string{t.on, t.off} {
		state := "off"
		if base == t.on {
			state = "on"
		}
		for _, d := range skillDirs(base) {
			s, err := parse(base + "/" + d + "/SKILL.md")
			if err != nil {
				t.err = err
				continue
			}
			if state == "on" && s.listed() {
				total += s.listing()
			}
			fork := ""
			if s.meta["context"] == "fork" {
				fork = "fork"
			}
			fmt.Fprintf(t.out, "%-30s %4s %6d %6d %-5s %s\n", d, state, s.listing(), s.tokens(), fork, pytext.Cut(s.meta["paths"], 50))
		}
	}
	fmt.Fprintf(t.out, "listing: %d chars on (~%d tokens, kept every turn); bodies load only when a skill is used\n", total, total/4)
}

func (t *tool) expand(names []string) []string {
	var out []string
	for _, n := range names {
		out = append(out, t.group(n)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (t *tool) move(names []string, from, to string) {
	if t.err = os.MkdirAll(to, 0o755); t.err != nil {
		return
	}
	for _, n := range t.expand(names) {
		a, b := from+"/"+n, to+"/"+n
		switch {
		case n == "" || n != filepath.Base(n) || n == "." || n == "..":
			fmt.Fprintln(t.out, "no skill "+n)
		case isDir(a) && exists(b):
			t.err = fmt.Errorf("%s is in both %s and %s: merge them by hand", n, filepath.Base(from), filepath.Base(to))
		case isDir(a):
			if err := os.Rename(a, b); err != nil {
				t.err = err
				continue
			}
			fmt.Fprintf(t.out, "%s -> %s\n", n, filepath.Base(to))
		case !isDir(b):
			fmt.Fprintln(t.out, "no skill "+n)
		}
	}
	if list, err := os.ReadDir(t.off); err == nil && len(list) == 0 {
		os.Remove(t.off)
	}
}

func (t *tool) focus(names []string) {
	keep := append(t.expand(names), core...)
	in := func(d string) bool { return slices.Contains(keep, d) }
	t.move(slices.DeleteFunc(skillDirs(t.off), func(d string) bool { return !in(d) }), t.off, t.on)
	if t.err == nil {
		t.move(slices.DeleteFunc(skillDirs(t.on), in), t.on, t.off)
	}
}
