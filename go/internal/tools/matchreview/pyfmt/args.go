package pyfmt

import (
	"fmt"
	"io"
	"regexp"
	"strings"
)

// the parts of argparse the tools use. Help is python's -h output verbatim.
type Arg struct {
	Name     string // "--team" or "t0"
	Kind     byte   // 's' string, 'f' float, 'i' int, 'b' flag
	Nargs    byte   // positionals: 0 one, '?', '+', '*'
	Required bool
	Default  any
}

type Parser struct {
	Name, Prog, Help string
	Args             []Arg
	Subs             []*Parser // root only
}

type Values map[string]any

func (v Values) Str(k string) string    { s, _ := v[k].(string); return s }
func (v Values) Float(k string) float64 { f, _ := v[k].(float64); return f }
func (v Values) Int(k string) int       { n, _ := v[k].(int); return n }
func (v Values) Bool(k string) bool     { b, _ := v[k].(bool); return b }
func (v Values) Strs(k string) []string { s, _ := v[k].([]string); return s }

func (v Values) Floats(k string) []float64 {
	a, _ := v[k].([]any)
	out := make([]float64, len(a))
	for i, x := range a {
		out[i], _ = x.(float64)
	}
	return out
}

type argError struct {
	p   *Parser
	msg string
}

func key(name string) string { return strings.ReplaceAll(strings.TrimLeft(name, "-"), "-", "_") }

// python 3.14 takes anything that starts like a negative number as a value
var negative = regexp.MustCompile(`^-\.?\d`)

func (p *Parser) isOption(a string) bool {
	if len(a) < 2 || a[0] != '-' {
		return false
	}
	name, _, _ := strings.Cut(a, "=")
	if x, full, hits := p.match(name); x != nil || full != "" || hits != nil {
		return true
	}
	return !negative.MatchString(a) && !strings.Contains(a, " ")
}

func (p *Parser) find(name string) *Arg {
	for i := range p.Args {
		if p.Args[i].Name == name {
			return &p.Args[i]
		}
	}
	return nil
}

// match takes the unique-prefix abbreviations argparse takes
func (p *Parser) match(name string) (a *Arg, full string, hits []string) {
	if a := p.find(name); a != nil {
		return a, name, nil
	}
	if !strings.HasPrefix(name, "--") {
		if strings.HasPrefix(name, "-h") {
			return nil, "--help", nil
		}
		return nil, "", nil
	}
	if strings.HasPrefix("--help", name) {
		hits = append(hits, "--help")
	}
	for _, a := range p.Args {
		if strings.HasPrefix(a.Name, name) {
			hits = append(hits, a.Name)
		}
	}
	if len(hits) == 1 {
		return p.find(hits[0]), hits[0], nil
	}
	return nil, "", hits
}

func (p *Parser) convert(a *Arg, s string) (any, *argError) {
	switch a.Kind {
	case 'f':
		f, ok := Num(s)
		if !ok {
			return nil, &argError{p, fmt.Sprintf("argument %s: invalid float value: %s", a.Name, ReprString(s))}
		}
		return f, nil
	case 'i':
		n, ok := Whole(s)
		if !ok {
			return nil, &argError{p, fmt.Sprintf("argument %s: invalid int value: %s", a.Name, ReprString(s))}
		}
		return n, nil
	}
	return s, nil
}

func (p *Parser) parse(args []string, v Values, extras *[]string) (help, sub *Parser, fail *argError) {
	seen := map[string]bool{}
	var pos []*Arg
	for i := range p.Args {
		a := &p.Args[i]
		v[key(a.Name)] = a.Default
		if a.Name[0] != '-' {
			pos = append(pos, a)
		}
	}
	dashes := false // after "--"
	option := func(s string) bool { return !dashes && (s == "--" || p.isOption(s)) }
	for i := 0; i < len(args); {
		s := args[i]
		if s == "--" && !dashes {
			dashes = true
			i++
			continue
		}
		if option(s) {
			name, val, has := strings.Cut(s, "=")
			a, full, hits := p.match(name)
			i++
			switch {
			case len(hits) > 1:
				return nil, nil, &argError{p, fmt.Sprintf("ambiguous option: %s could match %s", s, strings.Join(hits, ", "))}
			case full == "--help":
				return p, nil, nil
			case a == nil:
				*extras = append(*extras, s)
				continue
			case a.Kind == 'b':
				if has {
					return nil, nil, &argError{p, fmt.Sprintf("argument %s: ignored explicit argument %s", a.Name, ReprString(val))}
				}
				v[key(a.Name)] = true
				continue
			}
			if !has {
				if i >= len(args) || option(args[i]) {
					return nil, nil, &argError{p, fmt.Sprintf("argument %s: expected one argument", a.Name)}
				}
				val = args[i]
				i++
			}
			x, err := p.convert(a, val)
			if err != nil {
				return nil, nil, err
			}
			v[key(a.Name)] = x
			seen[a.Name] = true
			continue
		}
		if p.Subs != nil {
			names := make([]string, len(p.Subs))
			for k, c := range p.Subs {
				names[k] = c.Name
				if c.Name == s {
					h, _, err := c.parse(args[i+1:], v, extras)
					return h, c, err
				}
			}
			return nil, nil, &argError{p, fmt.Sprintf("argument cmd: invalid choice: %s (choose from %s)", ReprString(s), strings.Join(names, ", "))}
		}
		var run []string
		for i < len(args) && !option(args[i]) {
			run = append(run, args[i])
			i++
		}
		// as many positionals as the run can fill, the open ones take the rest
		take, need := 0, 0
		for take < len(pos) {
			n := 1
			if pos[take].Nargs == '?' || pos[take].Nargs == '*' {
				n = 0
			}
			if need+n > len(run) {
				break
			}
			need += n
			take++
		}
		spare := len(run) - need
		for _, a := range pos[:take] {
			n := 1
			switch a.Nargs {
			case '?':
				n = min(spare, 1)
				spare -= n
			case '*':
				n, spare = spare, 0
			case '+':
				n, spare = 1+spare, 0
			}
			vals := make([]any, n)
			strs := make([]string, n)
			for k := 0; k < n; k++ {
				x, err := p.convert(a, run[k])
				if err != nil {
					return nil, nil, err
				}
				vals[k], strs[k] = x, run[k]
			}
			run = run[n:]
			switch {
			case a.Nargs == '+' || a.Nargs == '*':
				if a.Kind == 's' {
					v[key(a.Name)] = strs
				} else {
					v[key(a.Name)] = vals
				}
			case n == 1:
				v[key(a.Name)] = vals[0]
			}
			seen[a.Name] = true
		}
		pos = pos[take:]
		*extras = append(*extras, run...)
	}
	var missing []string
	for _, a := range p.Args {
		required := a.Required || a.Name[0] != '-' && a.Nargs != '?' && a.Nargs != '*'
		if required && !seen[a.Name] {
			missing = append(missing, a.Name)
		}
	}
	if p.Subs != nil {
		missing = append(missing, "cmd")
	}
	if missing != nil {
		return nil, nil, &argError{p, "the following arguments are required: " + strings.Join(missing, ", ")}
	}
	return nil, nil, nil
}

func (p *Parser) usage() string {
	u, _, _ := strings.Cut(p.Help, "\n\n")
	return strings.TrimSuffix(u, "\n") + "\n"
}

// Parse returns the chosen command and its values. code >= 0: stop with that exit code (help or a usage error).
func (p *Parser) Parse(args []string, stdout, stderr io.Writer) (cmd string, v Values, code int) {
	v = Values{}
	var extras []string
	help, sub, fail := p.parse(args, v, &extras)
	switch {
	case fail != nil:
		fmt.Fprintf(stderr, "%s%s: error: %s\n", fail.p.usage(), fail.p.Prog, fail.msg)
		return "", nil, 2
	case help != nil:
		io.WriteString(stdout, help.Help)
		return "", nil, 0
	case len(extras) > 0:
		fmt.Fprintf(stderr, "%s%s: error: unrecognized arguments: %s\n", p.usage(), p.Prog, strings.Join(extras, " "))
		return "", nil, 2
	}
	return sub.Name, v, -1
}
