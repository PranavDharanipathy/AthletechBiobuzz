package jrt

import "strings"

// java.util.Properties.load

func (p *Properties) Load_InputStream(in InputStream) {
	if IsNull(in) {
		throwNull()
	}
	p.load(slurp(newTextIn(in, StandardCharsets_ISO_8859_1, false)))
}

func (p *Properties) Load_Reader(r Reader) {
	if IsNull(r) {
		throwNull()
	}
	p.load(slurp(r.source()))
}

func slurp(t *textIn) ([]string, bool) {
	var out []string
	for l := t.readLine(); l != NullString; l = t.readLine() {
		out = append(out, l)
	}
	return out, t.crlf
}

func propSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\f' }

// crlf: the text ends in \r\n
func (p *Properties) load(lines []string, crlf bool) {
next:
	for len(lines) > 0 {
		l := strings.TrimLeft(lines[0], " \t\f")
		lines = lines[1:]
		if l == "" || l[0] == '#' || l[0] == '!' {
			continue
		}
		//an odd number of \ at the end: the next line goes on
		for (len(l)-len(strings.TrimRight(l, `\`)))%2 == 1 {
			l = l[:len(l)-1]
			if len(lines) == 0 {
				if l == "" && crlf { //Java gives an empty key after "\" and "\n", but not after "\r\n"
					return
				}
				break
			}
			if l == "" { //nothing before the \: the next line is a new one
				continue next
			}
			l += strings.TrimLeft(lines[0], " \t\f")
			lines = lines[1:]
		}
		p.pair(l)
	}
}

func (p *Properties) pair(l string) {
	k, v, sep, esc := 0, len(l), false, false
	for ; k < len(l); k++ {
		c := l[k]
		if !esc && (c == '=' || c == ':') {
			v, sep = k+1, true
			break
		}
		if !esc && propSpace(c) {
			v = k + 1
			break
		}
		esc = c == '\\' && !esc
	}
	for ; v < len(l); v++ {
		if c := l[v]; !propSpace(c) {
			if sep || c != '=' && c != ':' {
				break
			}
			sep = true
		}
	}
	p.Put(propText(l[:k]), propText(l[v:]))
}

func propText(s string) string {
	if strings.IndexByte(s, '\\') < 0 {
		return s
	}
	var o []byte
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			o = append(o, s[i])
			continue
		}
		if i++; i == len(s) {
			break
		}
		switch s[i] {
		case 'u':
			v := uint16(0)
			for j := i + 1; j < i+5; j++ {
				d := -1
				if j < len(s) {
					d = strings.IndexByte("0123456789abcdef", s[j]|0x20)
				}
				if d < 0 || s[j] < '0' {
					panic(NewIllegalArgumentException("Malformed \\uxxxx encoding."))
				}
				v = v<<4 | uint16(d)
			}
			i += 4
			o = appendChar(o, v)
		case 't':
			o = append(o, '\t')
		case 'n':
			o = append(o, '\n')
		case 'r':
			o = append(o, '\r')
		case 'f':
			o = append(o, '\f')
		default:
			o = append(o, s[i])
		}
	}
	return string(o)
}
