package review

import "strings"

type tk uint8

const (
	tEOF tk = iota
	tIdent
	tKey
	tInt
	tLong
	tFloat
	tDouble
	tChar
	tString
	tText
	tOp
)

type tok struct {
	k    tk
	s    string
	line int32
	off  int32
}

var keywords = map[string]bool{}

func init() {
	for _, k := range strings.Fields(`abstract assert boolean break byte case catch char class const continue default do double else enum extends final finally float for goto if implements import instanceof int interface long native new package private protected public return short static strictfp super switch synchronized this throw throws transient try void volatile while true false null`) {
		keywords[k] = true
	}
}

func isIdStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '$' || c >= 0x80
}
func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isOp2(a, b byte) bool {
	switch a {
	case '-':
		return b == '>' || b == '-' || b == '='
	case '+':
		return b == '+' || b == '='
	case ':':
		return b == ':'
	case '&':
		return b == '&' || b == '='
	case '|':
		return b == '|' || b == '='
	case '<':
		return b == '<' || b == '='
	case '=', '!', '*', '/', '^', '%':
		return b == '='
	}
	return false
}

// '>' always comes out alone (generics); the expression parser joins >>, >=, >>=
func lex(src string) (toks []tok, comments map[int32]string, bad string, badLine int32) {
	toks = make([]tok, 0, len(src)/4+8)
	comments = map[int32]string{}
	line := int32(1)
	i, n := 0, len(src)
	add := func(k tk, from, to int) {
		toks = append(toks, tok{k, src[from:to], line, int32(from)})
	}
	note := func(l int32, s string) {
		if old, ok := comments[l]; ok {
			s = old + " " + s
		}
		comments[l] = s
	}
	fail := func(msg string) ([]tok, map[int32]string, string, int32) {
		return append(toks, tok{tEOF, "", line, int32(n)}), comments, msg, line
	}
	quoted := func(q byte) int {
		j := i + 1
		for j < n && src[j] != q && src[j] != '\n' {
			if src[j] == '\\' {
				j++
			}
			j++
		}
		if j >= n || src[j] != q {
			return -1
		}
		return j + 1
	}
	for i < n {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r' || c == '\f':
			i++
		case c == '/' && i+1 < n && src[i+1] == '/':
			j := strings.IndexByte(src[i:], '\n')
			if j < 0 {
				j = n - i
			}
			note(line, strings.TrimSpace(src[i:i+j]))
			i += j
		case c == '/' && i+1 < n && src[i+1] == '*':
			j := strings.Index(src[i+2:], "*/")
			if j < 0 {
				return fail("comment never closed")
			}
			body := src[i : i+2+j+2]
			for k, part := range strings.Split(body, "\n") {
				note(line+int32(k), strings.TrimSpace(part))
			}
			line += int32(strings.Count(body, "\n"))
			i += len(body)
		case isIdStart(c):
			j := i + 1
			for j < n && (isIdStart(src[j]) || isDigit(src[j])) {
				j++
			}
			k := tIdent
			if keywords[src[i:j]] {
				k = tKey
			}
			add(k, i, j)
			i = j
		case isDigit(c) || c == '.' && i+1 < n && isDigit(src[i+1]):
			j, k := lexNumber(src, i)
			add(k, i, j)
			i = j
		case c == '"' && strings.HasPrefix(src[i:], `"""`):
			j := i + 3
			for j < n && !strings.HasPrefix(src[j:], `"""`) {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			if j >= n {
				return fail("text block never closed")
			}
			add(tText, i, j+3)
			line += int32(strings.Count(src[i:j], "\n"))
			i = j + 3
		case c == '"':
			j := quoted('"')
			if j < 0 {
				return fail("string never closed")
			}
			add(tString, i, j)
			i = j
		case c == '\'':
			j := quoted('\'')
			if j < 0 {
				return fail("char never closed")
			}
			add(tChar, i, j)
			i = j
		default:
			l := 1
			if strings.HasPrefix(src[i:], "...") || strings.HasPrefix(src[i:], "<<=") {
				l = 3
			} else if i+1 < n && isOp2(c, src[i+1]) {
				l = 2
			} else if strings.IndexByte("(){}[];,.@=<>!~?:+-*/&|^%", c) < 0 {
				return fail("stray character " + string(rune(c)))
			}
			add(tOp, i, i+l)
			i += l
		}
	}
	for range 4 {
		toks = append(toks, tok{tEOF, "", line, int32(n)})
	}
	return toks, comments, "", 0
}

func lexNumber(src string, i int) (int, tk) {
	n, j := len(src), i
	k := tInt
	digits := func() {
		for j < n && (isDigit(src[j]) || src[j] == '_') {
			j++
		}
	}
	if src[i] == '0' && i+1 < n && (src[i+1]|32 == 'x' || src[i+1]|32 == 'b') {
		j += 2
		for j < n && (isDigit(src[j]) || src[j]|32 >= 'a' && src[j]|32 <= 'f' || src[j] == '_') {
			j++
		}
		//0x1.8p3
		if e := j; src[i+1]|32 == 'x' && j < n && (src[j] == '.' || src[j]|32 == 'p') {
			for e < n && (isDigit(src[e]) || src[e] == '.' || src[e] == '_' || src[e]|32 >= 'a' && src[e]|32 <= 'f') {
				e++
			}
			if e < n && src[e]|32 == 'p' {
				j = e + 1
				if j < n && (src[j] == '+' || src[j] == '-') {
					j++
				}
				digits()
				if j < n && src[j]|32 == 'f' {
					return j + 1, tFloat
				}
				if j < n && src[j]|32 == 'd' {
					j++
				}
				return j, tDouble
			}
		}
		if j < n && src[j]|32 == 'l' {
			return j + 1, tLong
		}
		return j, tInt
	}
	digits()
	if j < n && src[j] == '.' && !(j+1 < n && src[j+1] == '.') {
		k = tDouble
		j++
		digits()
	}
	if j < n && src[j]|32 == 'e' {
		k = tDouble
		j++
		if j < n && (src[j] == '+' || src[j] == '-') {
			j++
		}
		digits()
	}
	if j < n {
		switch src[j] | 32 {
		case 'l':
			return j + 1, tLong
		case 'f':
			return j + 1, tFloat
		case 'd':
			return j + 1, tDouble
		}
	}
	return j, k
}
