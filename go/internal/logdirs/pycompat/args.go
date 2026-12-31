package pycompat

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
)

// the part of argparse (Python 3.14's) the tools use: subcommands with positionals and one-value options. Same steps as argparse's
// own, so odd command lines end the same way too

type Opt struct {
	Short, Long string // "-o", "--out"; either may be empty
	Float       bool
}

type Sub struct {
	Name     string
	Pos      []string // required
	Optional []string // optional, after Pos
	Opts     []Opt
	Help     string // whole -h text
}

type Parser struct {
	Prog  string // "robot_log.py"
	Usage string // "usage: ...\n" of the top parser
	Help  string // whole -h text
	Subs  []Sub
}

type Args struct {
	Cmd    string
	values map[string]string
}

// Get takes the positional name or the option's long name (else short) without dashes.
func (a *Args) Get(name string) (string, bool) {
	v, ok := a.values[name]
	return v, ok
}

func (a *Args) Str(name string) string { return a.values[name] }

// Parse returns nil and the exit code when there is nothing to run (-h or an error).
func (p *Parser) Parse(argv []string) (*Args, int) { return p.parse(argv, os.Stdout, os.Stderr) }

type usageError struct{ usage, prog, msg string }

func (e *usageError) Error() string { return e.usage + e.prog + ": error: " + e.msg }

type helpAsked struct{ text string }

func (helpAsked) Error() string { return "help" }

func (p *Parser) parse(argv []string, stdout, stderr io.Writer) (*Args, int) {
	a := &Args{values: map[string]string{}}
	top := &level{usage: p.Usage, prog: p.Prog, help: p.Help, opts: withHelp(nil)}
	var subExtras []string
	top.pos = []positional{{name: "cmd", pattern: `(-*A[-AO]*)`, required: true, sub: true, take: func(args []string) error {
		names := make([]string, len(p.Subs))
		for i, s := range p.Subs {
			names[i] = s.Name
		}
		k := slices.Index(names, args[0])
		if k < 0 {
			return top.fail("argument cmd: invalid choice: %s (choose from %s)", PyRepr(args[0]), strings.Join(names, ", "))
		}
		a.Cmd = args[0]
		var err error
		subExtras, err = p.Subs[k].level(p.Prog, a).run(args[1:])
		return err
	}}}
	extras, err := top.run(argv)
	if err == nil {
		if extras = append(extras, subExtras...); len(extras) > 0 {
			err = top.fail("unrecognized arguments: %s", strings.Join(extras, " "))
		}
	}
	switch e := err.(type) {
	case nil:
		return a, 0
	case helpAsked:
		fmt.Fprint(stdout, e.text)
		return nil, 0
	default:
		fmt.Fprintln(stderr, err)
		return nil, 2
	}
}

func (s *Sub) level(prog string, a *Args) *level {
	usage, _, _ := strings.Cut(s.Help, "\n\n")
	l := &level{usage: strings.TrimSuffix(usage, "\n") + "\n", prog: prog + " " + s.Name, help: s.Help, opts: withHelp(s.Opts), values: a.values}
	add := func(name, pattern string, required bool) {
		l.pos = append(l.pos, positional{name: name, pattern: pattern, required: required, take: func(args []string) error {
			if len(args) > 0 {
				a.values[name] = args[0]
			}
			return nil
		}})
	}
	for _, n := range s.Pos {
		add(n, `(-*A-*)`, true)
	}
	for _, n := range s.Optional {
		add(n, `(-*A?-*)`, false)
	}
	return l
}

type positional struct {
	name, pattern string
	required, sub bool
	take          func(args []string) error
}

type option struct {
	Opt
	help bool
}

func withHelp(opts []Opt) []*option {
	out := []*option{{Opt: Opt{Short: "-h", Long: "--help"}, help: true}}
	for _, o := range opts {
		out = append(out, &option{Opt: o})
	}
	return out
}

func (o *option) key() string {
	if o.Long != "" {
		return strings.TrimLeft(o.Long, "-")
	}
	return strings.TrimLeft(o.Short, "-")
}

func (o *option) display() string {
	if o.Short != "" && o.Long != "" {
		return o.Short + "/" + o.Long
	}
	return o.Short + o.Long
}

// one parser: the top one or a subcommand's
type level struct {
	usage, prog, help string
	opts              []*option
	pos               []positional
	values            map[string]string
}

func (l *level) fail(format string, args ...any) error {
	return &usageError{l.usage, l.prog, fmt.Sprintf(format, args...)}
}

// how one argument can be read as an option; a nil opt is an option nobody knows
type reading struct {
	opt      *option
	name     string
	sep      bool
	explicit *string
}

func (l *level) each(f func(name string, o *option)) {
	for _, o := range l.opts {
		if o.Short != "" {
			f(o.Short, o)
		}
		if o.Long != "" {
			f(o.Long, o)
		}
	}
}

func (l *level) named(name string) (found *option) {
	l.each(func(n string, o *option) {
		if n == name {
			found = o
		}
	})
	return found
}

var negativeNumber = regexp.MustCompile(`^-\.?\d`)

// nil: it's a positional
func (l *level) readings(s string) []reading {
	if s == "" || s[0] != '-' {
		return nil
	}
	if o := l.named(s); o != nil {
		return []reading{{opt: o, name: s}}
	}
	if len(s) == 1 {
		return nil
	}
	prefix, value, sep := strings.Cut(s, "=")
	var explicit *string
	if sep {
		explicit = &value
		if o := l.named(prefix); o != nil {
			return []reading{{o, prefix, true, explicit}}
		}
	}
	var out []reading
	l.each(func(name string, o *option) {
		if s[1] != '-' && name == s[:2] {
			rest := s[2:]
			out = append(out, reading{o, name, false, &rest})
		} else if strings.HasPrefix(name, prefix) {
			out = append(out, reading{o, name, sep, explicit})
		}
	})
	if out != nil {
		return out
	}
	if negativeNumber.MatchString(s) || strings.Contains(s, " ") {
		return nil
	}
	return []reading{{name: s}}
}

type taken struct {
	opt   *option
	value string
}

func (l *level) run(argv []string) (extras []string, err error) {
	options := map[int][]reading{}
	last := -1
	var kinds strings.Builder
	for i := 0; i < len(argv); i++ {
		if argv[i] == "--" {
			kinds.WriteString("-" + strings.Repeat("A", len(argv)-i-1))
			break
		}
		if r := l.readings(argv[i]); r != nil {
			options[i] = r
			last = i
			kinds.WriteByte('O')
		} else {
			kinds.WriteByte('A')
		}
	}
	pattern := kinds.String()

	left := l.pos
	missing := map[string]bool{}
	for _, p := range l.pos {
		missing[p.name] = p.required
	}
	positionals := func(at int) (int, error) {
		var counts []int
		for n := len(left); n > 0; n-- {
			rx := "^"
			for _, p := range left[:n] {
				rx += p.pattern
			}
			if m := regexp.MustCompile(rx).FindStringSubmatch(pattern[at:]); m != nil {
				for _, g := range m[1:] {
					counts = append(counts, len(g))
				}
				//an optional one waits if there's only an option next
				if end := at + len(m[0]); end < len(pattern) && pattern[end] == 'O' {
					for len(counts) > 0 && counts[len(counts)-1] == 0 {
						counts = counts[:len(counts)-1]
					}
				}
				break
			}
		}
		for i, n := range counts {
			args := slices.Clone(argv[at : at+n])
			//a subcommand keeps the later ones for its own parser
			if k := strings.IndexByte(pattern[at:at+n], '-'); k == 0 || k > 0 && !left[i].sub {
				args = slices.Delete(args, k, k+1)
			}
			at += n
			missing[left[i].name] = false
			if err := left[i].take(args); err != nil {
				return at, err
			}
		}
		left = left[len(counts):]
		return at, nil
	}

	at := 0
	for at <= last {
		next := at
		for options[next] == nil {
			next++
		}
		if at != next {
			end, err := positionals(at)
			if err != nil {
				return nil, err
			}
			if end > at {
				at = end
				continue
			}
		}
		if options[at] == nil {
			extras = append(extras, argv[at:next]...)
			at = next
		}
		var more []string
		if at, more, err = l.option(argv, pattern, at, options[at]); err != nil {
			return nil, err
		}
		extras = append(extras, more...)
	}
	end, err := positionals(at)
	if err != nil {
		return nil, err
	}
	extras = append(extras, argv[end:]...)
	var need []string
	for _, p := range l.pos {
		if missing[p.name] {
			need = append(need, p.name)
		}
	}
	if len(need) > 0 {
		return nil, l.fail("the following arguments are required: %s", strings.Join(need, ", "))
	}
	return extras, nil
}

// the option at argv[at] and its value; returns where the next argument is
func (l *level) option(argv []string, pattern string, at int, rs []reading) (next int, extras []string, err error) {
	if len(rs) > 1 {
		names := make([]string, len(rs))
		for i, r := range rs {
			names[i] = r.name
		}
		return 0, nil, l.fail("ambiguous option: %s could match %s", argv[at], strings.Join(names, ", "))
	}
	r := rs[0]
	next = at + 1
	if r.opt == nil {
		return next, []string{argv[at]}, nil
	}
	var actions []taken
	for {
		if r.explicit == nil {
			if r.opt.help {
				actions = append(actions, taken{opt: r.opt})
			} else if next < len(pattern) && pattern[next] == 'A' {
				actions = append(actions, taken{r.opt, argv[next]})
				next++
			} else {
				return 0, nil, l.fail("argument %s: expected one argument", r.opt.display())
			}
			break
		}
		x := *r.explicit
		if !r.opt.help {
			actions = append(actions, taken{r.opt, x})
			break
		}
		//-hx is -h -x
		if r.name[1] == '-' || x == "" || r.sep || x[0] == '-' {
			return 0, nil, l.fail("argument %s: ignored explicit argument %s", r.opt.display(), PyRepr(x))
		}
		actions = append(actions, taken{opt: r.opt})
		o := l.named("-" + x[:1])
		if o == nil {
			extras = append(extras, "-"+x)
			break
		}
		r = reading{opt: o, name: "-" + x[:1]}
		if rest := x[1:]; rest != "" {
			r.sep = rest[0] == '='
			rest = strings.TrimPrefix(rest, "=")
			r.explicit = &rest
		}
	}
	for _, t := range actions {
		if t.opt.help {
			return 0, nil, helpAsked{l.help}
		}
		if t.opt.Float {
			if _, err := Float(t.value); err != nil {
				return 0, nil, l.fail("argument %s: invalid float value: %s", t.opt.display(), PyRepr(t.value))
			}
		}
		l.values[t.opt.key()] = t.value
	}
	return next, extras, nil
}

// PyRepr quotes a string like Python's %r (printable text).
func PyRepr(s string) string {
	q := "'"
	if strings.Contains(s, "'") && !strings.Contains(s, "\"") {
		q = "\""
	}
	s = strings.ReplaceAll(s, "\\", "\\\\")
	if q == "'" {
		s = strings.ReplaceAll(s, "'", "\\'")
	}
	return q + strings.NewReplacer("\n", "\\n", "\r", "\\r", "\t", "\\t").Replace(s) + q
}
