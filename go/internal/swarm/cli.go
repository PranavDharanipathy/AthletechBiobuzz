package swarm

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"biobuzz/internal/cli"
)

func init() {
	cli.Register("swarm", "many agents build at once: plan, claim, edit, parts, weave, race, undo", func(args []string) int {
		return run(args, os.Stdin, os.Stdout, os.Stderr)
	})
}

const usage = `bb swarm: many agents on the same files at once, nobody's edit gets lost (state: go/.bb/swarm/<job>)
  plan <job> <file>... [--agents N] [--again] [--json]    cut files into slices and show what each needs from the others
  slice <job> <slice> [--json]                            one slice in full: members, signatures, what it uses
  claim <job> <slice> --by <name> [--force]               it's yours: nobody else's edit gets into it
  release <job> <slice|all> --by <name> [--done] [--force]
  status [job] [--json]                                   who owns what, last activity, conflicts
  read <file> [member]                                    the text now, with line numbers (a member: its text and id for --was)
  edit <file> --by <name> [--job J] [--dry] [--unbalanced]          old text -> new text, from stdin or --from <file>
  replace-member <file> <member> --by <name> [--job J] [--was id]   the whole method from stdin or --from <file>
  parts <job> <file> [--contract] [--put <part> --by <name>]        a file made of parts; --contract and --put read stdin or --from
  weave <job> <file> --by <name> [--check] [--over]       put the parts together; only if all are in and fit the contract
  race <job> <file>... --entries dir1,dir2 --score "cmd" [--check "cmd"]... [--best low|high] [--take] [--by name]
       [--mode overlay|copy] [--with path,...] [--jobs 3] [--timeout 600] [--no-now] [--keep]
  take <job> [entry] --by <name> [--race N]               copy a race's winner (or a passing entry) in
  log <job> [--json]                                      the job's journal
  undo <job> --by <name> [--agent <name>] [--partial]     every file as it was before the job (or one agent's edits out)
files are repo paths; --from <file> takes the text from a file instead of stdin`

type usageError struct{ msg string }

func (u usageError) Error() string { return u.msg }

type flags struct {
	pos []string
	val map[string][]string
}

func (f *flags) on(n string) bool { return f.val[n] != nil }

func (f *flags) get(n string) string {
	if v := f.val[n]; len(v) > 0 {
		return v[len(v)-1]
	}
	return ""
}

func (f *flags) list(n string) []string {
	var out []string
	for _, v := range f.val[n] {
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" {
				out = append(out, x)
			}
		}
	}
	return out
}

// names ending in = take a value
func parseFlags(args []string, names string) (*flags, error) {
	takes := map[string]bool{}
	for _, n := range strings.Fields(names) {
		takes[strings.TrimSuffix(n, "=")] = strings.HasSuffix(n, "=")
	}
	f := &flags{val: map[string][]string{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			f.pos = append(f.pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "--") {
			f.pos = append(f.pos, a)
			continue
		}
		n, v, given := strings.Cut(a[2:], "=")
		value, known := takes[n]
		switch {
		case !known:
			return nil, usageError{fmt.Sprintf("no option --%s here", n)}
		case !value && given:
			return nil, usageError{fmt.Sprintf("--%s takes no value", n)}
		case value && !given:
			if i++; i >= len(args) {
				return nil, usageError{fmt.Sprintf("--%s needs a value", n)}
			}
			v = args[i]
		}
		f.val[n] = append(f.val[n], v)
	}
	return f, nil
}

func (f *flags) want(least, most int, what string) error {
	if len(f.pos) < least || most >= 0 && len(f.pos) > most {
		return usageError{"usage: bb swarm " + what}
	}
	return nil
}

func (f *flags) by() (string, error) {
	by := f.get("by")
	if by == "" || len(by) > 64 || strings.ContainsAny(by, "\r\n\t") {
		return "", usageError{"say who you are: --by <name>, the same name every time"}
	}
	return by, nil
}

type terminal struct {
	in       io.Reader
	out, err io.Writer
}

func (t *terminal) text(f *flags) ([]byte, error) {
	if p := f.get("from"); p != "" {
		return os.ReadFile(fromHere(p))
	}
	if in, ok := t.in.(*os.File); ok {
		if st, err := in.Stat(); err != nil || st.Mode()&os.ModeCharDevice != 0 {
			return nil, usageError{"no text on stdin (or --from <file>)"}
		}
	}
	return io.ReadAll(t.in)
}

func here() string {
	if d := os.Getenv("BB_CWD"); d != "" {
		return filepath.FromSlash(d)
	}
	d, _ := os.Getwd()
	return d
}

func fromHere(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(here(), p)
}

// repo path first, else from where the agent stands
func filePath(p string) (string, error) {
	rel, err := relPath(p)
	if filepath.IsAbs(filepath.FromSlash(p)) {
		return rel, err
	}
	if err == nil {
		if _, e := os.Stat(absPath(rel)); e == nil {
			return rel, nil
		}
	}
	if near := fromHere(p); err != nil || fileThere(near) {
		if r, e := relPath(near); e == nil {
			return r, nil
		}
	}
	return rel, err
}

func fileThere(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func filePaths(ps []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, p := range ps {
		rel, err := filePath(p)
		if err != nil {
			return nil, err
		}
		if st, err := os.Stat(absPath(rel)); err == nil && st.IsDir() {
			return nil, usageError{rel + " is a folder; name the files"}
		}
		if !seen[slug(rel)] {
			seen[slug(rel)] = true
			out = append(out, rel)
		}
	}
	return out, nil
}

func (t *terminal) json(v any) error {
	e := json.NewEncoder(t.out)
	e.SetIndent("", " ")
	e.SetEscapeHTML(false)
	return e.Encode(v)
}

func (t *terminal) say(f string, a ...any) { fmt.Fprintf(t.out, f+"\n", a...) }

var verbs = map[string]struct {
	flags string
	do    func(*terminal, *flags) error
}{
	"plan":           {"agents= again json", (*terminal).plan},
	"slice":          {"json", (*terminal).slice},
	"claim":          {"by= force", (*terminal).claim},
	"release":        {"by= done force", (*terminal).release},
	"status":         {"json", (*terminal).status},
	"read":           {"", (*terminal).read},
	"edit":           {"by= job= from= dry unbalanced", (*terminal).edit},
	"replace-member": {"by= job= from= was= dry", (*terminal).replaceMember},
	"parts":          {"by= from= put= contract json", (*terminal).parts},
	"weave":          {"by= check over", (*terminal).weave},
	"race":           {"by= entries= score= check= best= mode= with= jobs= timeout= take no-now keep", (*terminal).race},
	"take":           {"by= race=", (*terminal).take},
	"log":            {"json", (*terminal).log},
	"undo":           {"by= agent= partial", (*terminal).undo},
}

func run(args []string, in io.Reader, out, errw io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(out, usage)
		return 0
	}
	v, ok := verbs[args[0]]
	if !ok {
		var ns []string
		for n := range verbs {
			ns = append(ns, n)
		}
		sort.Strings(ns)
		fmt.Fprintf(errw, "no bb swarm %s (%s)\n", args[0], strings.Join(ns, ", "))
		return 2
	}
	f, err := parseFlags(args[1:], v.flags)
	if err == nil {
		err = v.do(&terminal{in, out, errw}, f)
	}
	var u usageError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &u):
		fmt.Fprintln(errw, u.msg)
		return 2
	}
	if err.Error() != "" {
		fmt.Fprintln(errw, err)
	}
	return 1
}
