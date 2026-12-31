package pyfmt

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const maxDepth = 1000

type parser struct {
	s     string
	i     int
	depth int
}

// Loads is json.loads: keeps key order and int vs float, takes NaN and Infinity.
func Loads(s string) (any, error) {
	p := &parser{s: s}
	v, err := p.value()
	if err != nil {
		return nil, err
	}
	p.space()
	if p.i < len(p.s) {
		return nil, fmt.Errorf("extra data at %d", p.i)
	}
	return v, nil
}

func (p *parser) space() {
	for p.i < len(p.s) && strings.IndexByte(" \t\r\n", p.s[p.i]) >= 0 {
		p.i++
	}
}

func (p *parser) bad() error { return fmt.Errorf("bad JSON at %d", p.i) }

func (p *parser) eat(c byte) bool {
	p.space()
	if p.i < len(p.s) && p.s[p.i] == c {
		p.i++
		return true
	}
	return false
}

var words = []struct {
	t string
	v any
}{{"null", nil}, {"true", true}, {"false", false}, {"NaN", math.NaN()}, {"Infinity", math.Inf(1)}, {"-Infinity", math.Inf(-1)}}

func (p *parser) value() (any, error) {
	p.space()
	if p.i >= len(p.s) {
		return nil, p.bad()
	}
	for _, w := range words {
		if strings.HasPrefix(p.s[p.i:], w.t) {
			p.i += len(w.t)
			return w.v, nil
		}
	}
	switch p.s[p.i] {
	case '"':
		return p.str()
	case '[', '{':
		p.depth++
		if p.depth > maxDepth {
			return nil, fmt.Errorf("JSON nested too deep")
		}
		defer func() { p.depth-- }()
		if p.s[p.i] == '[' {
			return p.array()
		}
		return p.object()
	}
	return p.number()
}

func (p *parser) array() (any, error) {
	p.i++
	a := []any{}
	if p.eat(']') {
		return a, nil
	}
	for {
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		a = append(a, v)
		if p.eat(']') {
			return a, nil
		}
		if !p.eat(',') {
			return nil, p.bad()
		}
	}
}

func (p *parser) object() (any, error) {
	p.i++
	o := NewObj()
	if p.eat('}') {
		return o, nil
	}
	for {
		p.space()
		if p.i >= len(p.s) || p.s[p.i] != '"' {
			return nil, p.bad()
		}
		k, err := p.str()
		if err != nil {
			return nil, err
		}
		if !p.eat(':') {
			return nil, p.bad()
		}
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		o.Set(k, v)
		if p.eat('}') {
			return o, nil
		}
		if !p.eat(',') {
			return nil, p.bad()
		}
	}
}

func (p *parser) digits() int {
	n := 0
	for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
		p.i++
		n++
	}
	return n
}

func (p *parser) number() (any, error) {
	start := p.i
	if p.s[p.i] == '-' {
		p.i++
	}
	if p.i < len(p.s) && p.s[p.i] == '0' {
		p.i++
	} else if p.digits() == 0 {
		return nil, p.bad()
	}
	float := false
	if p.i+1 < len(p.s) && p.s[p.i] == '.' && p.s[p.i+1] >= '0' && p.s[p.i+1] <= '9' {
		p.i++
		p.digits()
		float = true
	}
	if p.i < len(p.s) && (p.s[p.i] == 'e' || p.s[p.i] == 'E') {
		mark := p.i
		p.i++
		if p.i < len(p.s) && (p.s[p.i] == '+' || p.s[p.i] == '-') {
			p.i++
		}
		if p.digits() == 0 {
			p.i = mark
		} else {
			float = true
		}
	}
	text := p.s[start:p.i]
	if float {
		// a range error still gives the inf or 0 python gives
		f, _ := strconv.ParseFloat(text, 64)
		return f, nil
	}
	if n, err := strconv.ParseInt(text, 10, 64); err == nil {
		return n, nil
	}
	return Int(text), nil
}

func (p *parser) hex4() (rune, error) {
	if p.i+4 > len(p.s) {
		return 0, p.bad()
	}
	n, err := strconv.ParseUint(p.s[p.i:p.i+4], 16, 32)
	if err != nil {
		return 0, p.bad()
	}
	p.i += 4
	return rune(n), nil
}

func (p *parser) str() (string, error) {
	p.i++
	var b strings.Builder
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == '"':
			p.i++
			return b.String(), nil
		case c < 32:
			return "", p.bad()
		case c != '\\':
			r, n := utf8.DecodeRuneInString(p.s[p.i:])
			b.WriteRune(r)
			p.i += n
			continue
		}
		p.i += 2
		if p.i > len(p.s) {
			break
		}
		switch e := p.s[p.i-1]; e {
		case '"', '\\', '/':
			b.WriteByte(e)
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'u':
			r, err := p.hex4()
			if err != nil {
				return "", err
			}
			if mark := p.i; utf16.IsSurrogate(r) && strings.HasPrefix(p.s[p.i:], `\u`) {
				p.i += 2
				lo, err := p.hex4()
				if err != nil {
					return "", err
				}
				if both := utf16.DecodeRune(r, lo); both != utf8.RuneError {
					r = both
				} else {
					p.i = mark
				}
			}
			putRune(&b, r)
		default:
			return "", p.bad()
		}
	}
	return "", p.bad()
}
