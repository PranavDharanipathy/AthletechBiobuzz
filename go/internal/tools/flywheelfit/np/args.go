package np

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

type Option struct {
	Name  string // --name
	Value bool   // takes a value
}

// the part of argparse these tools use: options anywhere, --a=b, unique prefixes
type Parser struct {
	Prog, Usage, Help string
	Options           []Option
}

type Parsed struct {
	Flags map[string]string
	Rest  []string
	Extra []string // unrecognized
}

var negative = regexp.MustCompile(`^-(\d+(\.\d+)?|\.\d+)$`)

// what argparse takes for an option: not a lone dash, a negative number or anything with a space
func IsOption(s string) bool {
	return len(s) > 1 && s[0] == '-' && !negative.MatchString(s) && !strings.Contains(s, " ")
}

func (p *Parser) Fail(msg string) int {
	fmt.Fprintf(os.Stderr, "%s\n%s: error: %s\n", p.Usage, p.Prog, msg)
	return 2
}

// code >= 0: stop with it
func (p *Parser) Parse(args []string) (Parsed, int) {
	out := Parsed{Flags: map[string]string{}}
	options := append([]Option{{Name: "--help"}}, p.Options...)
	// argparse takes one unbroken run of positionals: a later one is unrecognized
	taken := false
	rest := func(a ...string) {
		if taken {
			out.Extra = append(out.Extra, a...)
		} else {
			out.Rest = append(out.Rest, a...)
		}
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest(args[i+1:]...)
			break
		}
		if a == "-h" {
			fmt.Println(p.Help)
			return out, 0
		}
		if !IsOption(a) {
			rest(a)
			continue
		}
		taken = len(out.Rest) > 0
		name, value, eq := strings.Cut(a, "=")
		var hits []Option
		for _, o := range options {
			if o.Name == name {
				hits = []Option{o}
				break
			}
			if len(name) > 2 && strings.HasPrefix(o.Name, name) {
				hits = append(hits, o)
			}
		}
		if len(hits) > 1 {
			names := make([]string, len(hits))
			for k, h := range hits {
				names[k] = h.Name
			}
			return out, p.Fail("ambiguous option: " + a + " could match " + strings.Join(names, ", "))
		}
		if len(hits) == 0 {
			out.Extra = append(out.Extra, a)
			continue
		}
		o := hits[0]
		if o.Name == "--help" {
			fmt.Println(p.Help)
			return out, 0
		}
		if o.Value && !eq {
			if i+1 >= len(args) || IsOption(args[i+1]) {
				return out, p.Fail("argument " + o.Name + ": expected one argument")
			}
			i++
			value = args[i]
		} else if !o.Value && eq {
			return out, p.Fail("argument " + o.Name + ": ignored explicit argument '" + value + "'")
		}
		out.Flags[o.Name] = value
	}
	return out, -1
}
