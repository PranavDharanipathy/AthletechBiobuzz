package py

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

// argparse (3.14), as far as the tools use it. Usage and Help are argparse's own text, kept word for word
type Parser struct {
	Prog, Usage, Help string
	Options           []Option
	Positionals       []Positional
}

type Option struct {
	Name  string
	Float bool
}

type Positional struct {
	Name     string
	Optional bool // nargs='?'
	Rest     bool // subcommand: takes everything after it too
	Float    bool
	Choices  []string
}

type Args struct {
	Str   map[string]string
	Float map[string]float64
	Rest  []string
	Extra []string
}

func (a Args) Has(name string) bool {
	_, ok := a.Str[name]
	return ok
}

func (a Args) F(name string, def float64) float64 {
	if v, ok := a.Float[name]; ok {
		return v
	}
	return def
}

func (a Args) S(name, def string) string {
	if v, ok := a.Str[name]; ok {
		return v
	}
	return def
}

// usage + "prog: error: msg", returns 2
func (p *Parser) Error(msg string) int {
	fmt.Fprintf(os.Stderr, "%s%s: error: %s\n", p.Usage, p.Prog, msg)
	return 2
}

// Extra is empty or it's an error
func (p *Parser) ParseAll(argv []string) (a Args, code int, ok bool) {
	a, code, ok = p.Parse(argv)
	if ok && len(a.Extra) > 0 {
		return a, p.Error("unrecognized arguments: " + strings.Join(a.Extra, " ")), false
	}
	return a, code, ok
}

var negative = regexp.MustCompile(`^-\.?\d`)

type hit struct {
	name  string // "" = no such option
	eq    bool   // val came after a =
	val   string
	given bool // there is a val
}

func isHelp(name string) bool { return name == "-h" || name == "--help" }

// nil = it's a positional
func (p *Parser) option(s string) []hit {
	if s == "" || s[0] != '-' {
		return nil
	}
	names := []string{"-h", "--help"}
	for _, o := range p.Options {
		names = append(names, o.Name)
	}
	if slices.Contains(names, s) {
		return []hit{{name: s}}
	}
	if len(s) == 1 {
		return nil
	}
	name, val, eq := strings.Cut(s, "=")
	if eq && slices.Contains(names, name) {
		return []hit{{name, true, val, true}}
	}
	var hits []hit
	for _, n := range names {
		switch {
		case s[1] != '-' && n == s[:2]:
			hits = append(hits, hit{n, false, s[2:], true})
		case strings.HasPrefix(n, name):
			hits = append(hits, hit{n, eq, val, eq})
		}
	}
	if hits == nil {
		if negative.MatchString(s) || strings.Contains(s, " ") {
			return nil
		}
		return []hit{{}}
	}
	return hits
}

type stop struct{ code int }

// ok=false: stop with code (help or a bad line). Unknown ones are left in Extra for the top parser to report
func (p *Parser) Parse(argv []string) (a Args, code int, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			s, mine := r.(stop)
			if !mine {
				panic(r)
			}
			code, ok = s.code, false
		}
	}()
	a = Args{Str: map[string]string{}, Float: map[string]float64{}}
	fail := func(format string, v ...any) { panic(stop{p.Error(fmt.Sprintf(format, v...))}) }
	set := func(name, v string, float bool) {
		if float {
			f, err := ParseFloat(v)
			if err != nil {
				fail("argument %s: invalid float value: %s", name, Quote(v))
			}
			a.Float[name] = f
		}
		a.Str[name] = v
	}

	// O an option, A an argument, - a --
	options := map[int][]hit{}
	var shape strings.Builder
	last := -1
	for i, s := range argv {
		if s == "--" {
			shape.WriteString("-" + strings.Repeat("A", len(argv)-i-1))
			break
		}
		if hits := p.option(s); hits != nil {
			options[i], last = hits, i
			shape.WriteByte('O')
		} else {
			shape.WriteByte('A')
		}
	}
	pattern := shape.String()

	left := p.Positionals
	positionals := func(at int) int {
		counts := matchPartial(left, pattern[at:])
		for i, n := range counts {
			q, args, hasDash := left[i], slices.Clone(argv[at:at+n]), strings.Contains(pattern[at:at+n], "-")
			if q.Rest {
				hasDash = pattern[at] == '-'
			}
			if k := slices.Index(args, "--"); hasDash && k >= 0 {
				args = slices.Delete(args, k, k+1)
			}
			at += n
			if len(args) == 0 {
				continue
			}
			set(q.Name, args[0], q.Float)
			if q.Choices != nil && !slices.Contains(q.Choices, args[0]) {
				fail("argument %s: invalid choice: %s (choose from %s)", q.Name, Quote(args[0]), strings.Join(q.Choices, ", "))
			}
			if q.Rest {
				a.Rest = args[1:]
			}
		}
		left = left[len(counts):]
		return at
	}
	option := func(at int) int {
		hits := options[at]
		if len(hits) > 1 {
			names := make([]string, len(hits))
			for i, h := range hits {
				names[i] = h.name
			}
			fail("ambiguous option: %s could match %s", argv[at], strings.Join(names, ", "))
		}
		help := false
		for h := hits[0]; ; {
			if h.name == "" {
				a.Extra = append(a.Extra, argv[at])
				return at + 1
			}
			if isHelp(h.name) {
				help = true
				if !h.given {
					break
				}
				if h.name == "--help" || h.val == "" || h.eq || h.val[0] == '-' {
					fail("argument -h/--help: ignored explicit argument %s", Quote(h.val))
				}
				// -hx = -h -x
				next := "-" + h.val[:1]
				if !isHelp(next) && !slices.ContainsFunc(p.Options, func(o Option) bool { return o.Name == next }) {
					break
				}
				rest := h.val[1:]
				h = hit{name: next, val: rest, given: rest != ""}
				h.val, h.eq = strings.CutPrefix(rest, "=")
				continue
			}
			o := p.Options[slices.IndexFunc(p.Options, func(o Option) bool { return o.Name == h.name })]
			if !h.given {
				if at+1 >= len(argv) || pattern[at+1] != 'A' {
					fail("argument %s: expected one argument", o.Name)
				}
				at++
				h.val = argv[at]
			}
			if !help {
				set(o.Name, h.val, o.Float)
			}
			break
		}
		if help {
			fmt.Print(p.Help)
			panic(stop{0})
		}
		return at + 1
	}

	at := 0
	for at <= last {
		next := at
		for options[next] == nil {
			next++
		}
		if at != next {
			if end := positionals(at); end > at {
				at = end
				continue
			}
			a.Extra = append(a.Extra, argv[at:next]...)
		}
		at = option(next)
	}
	at = positionals(at)
	a.Extra = append(a.Extra, argv[at:]...)

	var missing []string
	for _, q := range left {
		if !q.Optional {
			missing = append(missing, q.Name)
		}
	}
	if missing != nil {
		fail("the following arguments are required: %s", strings.Join(missing, ", "))
	}
	return a, 0, true
}

// how many arguments each of the first positionals takes
func matchPartial(list []Positional, shape string) []int {
	for n := len(list); n > 0; n-- {
		var expr strings.Builder
		expr.WriteByte('^')
		for _, q := range list[:n] {
			switch {
			case q.Rest:
				expr.WriteString(`(-*A[-AO]*)`)
			case q.Optional:
				expr.WriteString(`(-*A?-*)`)
			default:
				expr.WriteString(`(-*A-*)`)
			}
		}
		m := pattern(expr.String()).FindStringSubmatchIndex(shape)
		if m == nil {
			continue
		}
		var counts []int
		for i := 2; i < len(m); i += 2 {
			counts = append(counts, m[i+1]-m[i])
		}
		if m[1] < len(shape) && shape[m[1]] == 'O' {
			for len(counts) > 0 && counts[len(counts)-1] == 0 {
				counts = counts[:len(counts)-1]
			}
		}
		return counts
	}
	return nil
}

func pattern(expr string) *regexp.Regexp { return regexp.MustCompile(expr) }
