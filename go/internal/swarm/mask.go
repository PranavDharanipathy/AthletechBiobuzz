package swarm

import (
	"fmt"
	"path/filepath"
	"strings"
)

const (
	java     = "java"
	kotlin   = "kotlin"
	golang   = "go"
	python   = "python"
	markdown = "markdown"
	plain    = "text"
)

func langOf(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".java":
		return java
	case ".kt", ".kts":
		return kotlin
	case ".go":
		return golang
	case ".py":
		return python
	case ".md":
		return markdown
	}
	return plain
}

type masker struct {
	src, out []byte
	i        int
	lang     string
	raw      map[int]bool // newlines inside a string
}

// same length as src, with comments, strings and (markdown) code fences turned to spaces; newlines stay
func mask(src []byte, lang string) []byte {
	m := &masker{src: src, out: append([]byte(nil), src...), lang: lang}
	switch lang {
	case plain:
	case markdown:
		m.fences()
	default:
		m.code(false)
	}
	return m.out
}

func (m *masker) at(s string) bool {
	return m.i+len(s) <= len(m.src) && string(m.src[m.i:m.i+len(s)]) == s
}

func (m *masker) blank(n int) {
	for ; n > 0 && m.i < len(m.src); n-- {
		if c := m.src[m.i]; c != '\n' && c != '\r' {
			m.out[m.i] = ' '
		}
		m.i++
	}
}

func (m *masker) code(inTemplate bool) {
	depth := 0
	for m.i < len(m.src) {
		c := m.src[m.i]
		switch {
		case m.lang == python && c == '#':
			m.line()
		case m.lang != python && m.at("//"):
			m.line()
		case m.lang != python && m.at("/*"):
			m.block()
		case m.lang != golang && (m.at(`"""`) || m.lang == python && m.at("'''")):
			m.quoted(string(m.src[m.i:m.i+3]), m.lang != kotlin)
		case m.lang == golang && c == '`':
			m.quoted("`", false)
		case c == '"' || c == '\'':
			m.quoted(string(c), true)
		case inTemplate && c == '{':
			depth++
			m.blank(1)
		case inTemplate && c == '}':
			m.blank(1)
			if depth--; depth < 0 {
				return
			}
		case inTemplate:
			m.blank(1)
		default:
			m.i++
		}
	}
}

func (m *masker) line() {
	for m.i < len(m.src) && m.src[m.i] != '\n' {
		m.blank(1)
	}
}

func (m *masker) block() {
	m.blank(2)
	depth := 1
	for m.i < len(m.src) {
		if m.lang == kotlin && m.at("/*") {
			depth++
			m.blank(2)
			continue
		}
		if m.at("*/") {
			m.blank(2)
			if depth--; depth == 0 {
				return
			}
			continue
		}
		m.blank(1)
	}
}

func (m *masker) quoted(q string, escapes bool) {
	m.blank(len(q))
	for m.i < len(m.src) {
		switch {
		case escapes && m.src[m.i] == '\\':
			m.blank(2)
		case m.at(q):
			m.blank(len(q))
			for m.lang == kotlin && len(q) == 3 && m.at(`"`) {
				m.blank(1)
			}
			return
		case m.lang == kotlin && q != "'" && m.at("${"):
			m.blank(2)
			m.code(true)
		case len(q) == 1 && q != "`" && m.src[m.i] == '\n':
			return
		default:
			if m.raw != nil && m.src[m.i] == '\n' {
				m.raw[m.i] = true
			}
			m.blank(1)
		}
	}
}

func (m *masker) fences() {
	fence := ""
	for m.i < len(m.src) {
		end := lineEnd(m.src, m.i)
		t := strings.TrimSpace(string(m.src[m.i:end]))
		mark := ""
		for _, c := range []string{"`", "~"} {
			if n := len(t) - len(strings.TrimLeft(t, c)); n >= 3 {
				mark = t[:n]
			}
		}
		switch {
		case fence != "":
			closes := mark != "" && mark[0] == fence[0] && len(mark) >= len(fence) && strings.Trim(t, mark[:1]) == ""
			m.blank(end - m.i)
			if closes {
				fence = ""
			}
		case mark != "":
			fence = mark
			m.blank(end - m.i)
		}
		m.i = end
	}
}

// past the newline
func lineEnd(b []byte, i int) int {
	for i < len(b) {
		i++
		if b[i-1] == '\n' {
			return i
		}
	}
	return i
}

func lineStart(b []byte, i int) int {
	for i > 0 && b[i-1] != '\n' {
		i--
	}
	return i
}

func lineNo(b []byte, i int) int {
	n := 1
	for _, c := range b[:min(i, len(b))] {
		if c == '\n' {
			n++
		}
	}
	return n
}

// "" when every bracket closes
func unbalanced(src []byte, lang string) string {
	if lang != java && lang != kotlin && lang != golang {
		return ""
	}
	m := mask(src, lang)
	closer := map[byte]byte{'{': '}', '(': ')', '[': ']'}
	var open []int
	for i, c := range m {
		switch c {
		case '{', '(', '[':
			open = append(open, i)
		case '}', ')', ']':
			if len(open) == 0 {
				return fmt.Sprintf("'%c' at line %d closes nothing", c, lineNo(src, i))
			}
			o := open[len(open)-1]
			if closer[m[o]] != c {
				return fmt.Sprintf("'%c' at line %d is closed by '%c' at line %d", m[o], lineNo(src, o), c, lineNo(src, i))
			}
			open = open[:len(open)-1]
		}
	}
	if len(open) > 0 {
		o := open[len(open)-1]
		return fmt.Sprintf("'%c' at line %d is never closed", m[o], lineNo(src, o))
	}
	return ""
}
