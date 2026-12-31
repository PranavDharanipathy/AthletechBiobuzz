package shotvideo

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// argparse's own algorithm (Python 3.14): the arguments become a string of A (value), O (option), - (--) and positionals match on it

type kind int

const (
	str kind = iota
	float
	integer
	flag
	floatList
	helpFlag
)

type opt struct {
	name     string
	kind     kind
	required bool
}

type pos struct {
	name  string
	kind  kind
	nargs byte // 0 one, '+', '*', 'P' the command and everything after it
	late  bool // listed after the options
}

type spec struct {
	pos  []pos
	opts []opt
	run  func(a *args) error
}

type args struct {
	s     map[string]string
	list  []string // the nargs positional
	bools map[string]bool
}

func (a *args) str(name string) string { return a.s[name] }
func (a *args) has(name string) bool   { _, ok := a.s[name]; return ok }

func (a *args) float(name string, def float64) float64 {
	if v, ok := a.s[name]; ok {
		f, _ := parseFloat(v)
		return f
	}
	return def
}

func (a *args) int(name string, def int) int {
	if v, ok := a.s[name]; ok {
		n, _ := parseInt(v)
		return n
	}
	return def
}

func parseInt(s string) (int, error) { return strconv.Atoi(underscores(strings.TrimSpace(s))) }

func check(k kind, name, v string) string {
	switch k {
	case floatList:
		if _, err := floats(v, 0, name); err != nil {
			// argparse names the converter, a lambda there
			return fmt.Sprintf("argument %s: invalid <lambda> value: %s", name, pyRepr(v))
		}
	case float:
		if _, err := parseFloat(v); err != nil {
			return fmt.Sprintf("argument %s: invalid float value: %s", name, pyRepr(v))
		}
	case integer:
		if _, err := parseInt(v); err != nil {
			return fmt.Sprintf("argument %s: invalid int value: %s", name, pyRepr(v))
		}
	}
	return ""
}

func (o opt) display() string {
	if o.kind == helpFlag {
		return "-h/--help"
	}
	return "--" + o.name
}

type hit struct {
	o        *opt
	full     string // as argparse names it
	value    string
	hasValue bool
}

var negativeRx = regexp.MustCompile(`^-\.?[0-9]`)

// nil = a value; a hit without o = an option nobody knows
func classify(opts []opt, s string) []hit {
	if len(s) < 2 || s[0] != '-' {
		return nil
	}
	name, value, has := strings.Cut(s, "=")
	if strings.HasPrefix(s, "-h") {
		if name == "-h" {
			return []hit{{&opts[0], "-h", value, has}}
		}
		return []hit{{&opts[0], "-h", s[2:], true}}
	}
	if strings.HasPrefix(s, "--") {
		var hits []hit
		for i := range opts {
			full := "--" + opts[i].name
			if full == name {
				return []hit{{&opts[i], full, value, has}}
			}
			if strings.HasPrefix(full, name) {
				hits = append(hits, hit{&opts[i], full, value, has})
			}
		}
		if hits != nil {
			return hits
		}
	}
	if negativeRx.MatchString(s) || strings.Contains(s, " ") {
		return nil
	}
	return []hit{{}}
}

var posPattern = map[byte]string{0: `(-*A-*)`, '*': `(-*[A-]*)`, '+': `(-*A[A-]*)`, 'P': `(-*A[-AO]*)`}

// how many arguments each of the first positionals takes: as many positionals as possible
func matchPositionals(ps []pos, pattern string) []int {
	for n := len(ps); n > 0; n-- {
		rx := "^"
		for _, p := range ps[:n] {
			rx += posPattern[p.nargs]
		}
		m := regexp.MustCompile(rx).FindStringSubmatchIndex(pattern)
		if m == nil {
			continue
		}
		counts := make([]int, n)
		for i := range counts {
			counts[i] = m[2*i+3] - m[2*i+2]
		}
		if m[1] < len(pattern) && pattern[m[1]] == 'O' {
			for len(counts) > 0 && counts[len(counts)-1] == 0 {
				counts = counts[:len(counts)-1]
			}
		}
		return counts
	}
	return nil
}

type helpExit struct{ cmd string }

func (helpExit) Error() string { return "help" }

type parser struct {
	cmd     string // "" is the top parser
	ps      []pos  // the ones still to fill
	argv    []string
	hits    [][]hit
	pattern string
	a       *args
	taken   map[string]bool
	rest    []string // what nobody took
}

func (p *parser) values(at int) (int, error) {
	counts := matchPositionals(p.ps, p.pattern[at:])
	for i, n := range counts {
		want, vals := p.ps[i], append([]string(nil), p.argv[at:at+n]...)
		if k := strings.IndexByte(p.pattern[at:at+n], '-'); k >= 0 && (want.nargs != 'P' || k == 0) {
			vals = append(vals[:k], vals[k+1:]...)
		}
		for _, v := range vals {
			if msg := check(want.kind, want.name, v); msg != "" {
				return 0, usageError(p.cmd, msg)
			}
		}
		if want.nargs == 0 {
			p.a.s[want.name] = vals[0]
		} else {
			p.a.list = vals
		}
		at += n
	}
	p.ps = p.ps[len(counts):]
	return at, nil
}

func (p *parser) option(i int) (int, error) {
	if len(p.hits[i]) > 1 {
		names := make([]string, len(p.hits[i]))
		for k, h := range p.hits[i] {
			names[k] = h.full
		}
		return 0, usageError(p.cmd, fmt.Sprintf("ambiguous option: %s could match %s", p.argv[i], strings.Join(names, ", ")))
	}
	h := p.hits[i][0]
	if h.o == nil {
		p.rest = append(p.rest, p.argv[i])
		return i + 1, nil
	}
	if h.o.kind == flag || h.o.kind == helpFlag {
		// -hx is -h and then -x
		glued := h.full == "-h" && len(p.argv[i]) > 2 && p.argv[i][2] != '=' && p.argv[i][2] != '-'
		if h.hasValue && !glued {
			return 0, usageError(p.cmd, fmt.Sprintf("argument %s: ignored explicit argument %s", h.o.display(), pyRepr(h.value)))
		}
		if h.o.kind == helpFlag {
			return 0, helpExit{p.cmd}
		}
		p.a.bools[h.o.name] = true
		return i + 1, nil
	}
	next := i + 1
	if !h.hasValue {
		if next >= len(p.argv) || p.pattern[next] != 'A' {
			return 0, usageError(p.cmd, fmt.Sprintf("argument %s: expected one argument", h.o.display()))
		}
		h.value = p.argv[next]
		next++
	}
	if msg := check(h.o.kind, h.o.display(), h.value); msg != "" {
		return 0, usageError(p.cmd, msg)
	}
	p.a.s[h.o.name], p.taken[h.o.name] = h.value, true
	return next, nil
}

func parse(cmd string, ps []pos, named []opt, argv []string) (*args, []string, error) {
	opts := append([]opt{{"help", helpFlag, false}}, named...)
	p := &parser{cmd: cmd, ps: ps, argv: argv, hits: make([][]hit, len(argv)), taken: map[string]bool{},
		a: &args{s: map[string]string{}, bools: map[string]bool{}}}
	pattern := []byte(strings.Repeat("A", len(argv)))
	lastOpt := -1
	for i, s := range argv {
		if s == "--" {
			pattern[i] = '-'
			break
		}
		if p.hits[i] = classify(opts, s); p.hits[i] != nil {
			pattern[i], lastOpt = 'O', i
		}
	}
	p.pattern = string(pattern)
	at := 0
	var err error
	for at <= lastOpt {
		next := at
		for p.hits[next] == nil {
			next++
		}
		if at != next {
			end, err := p.values(at)
			if err != nil {
				return nil, nil, err
			}
			if end > at {
				at = end
				continue
			}
			p.rest = append(p.rest, argv[at:next]...)
		}
		if at, err = p.option(next); err != nil {
			return nil, nil, err
		}
	}
	if at, err = p.values(at); err != nil {
		return nil, nil, err
	}
	var missing, late []string
	for _, want := range p.ps {
		switch {
		case want.late:
			late = append(late, want.name)
		case want.nargs != '*':
			missing = append(missing, want.name)
		}
	}
	for _, o := range named {
		if o.required && !p.taken[o.name] {
			missing = append(missing, "--"+o.name)
		}
	}
	missing = append(missing, late...)
	if len(missing) > 0 {
		return nil, nil, usageError(cmd, "the following arguments are required: "+strings.Join(missing, ", "))
	}
	return p.a, append(p.rest, argv[at:]...), nil
}
