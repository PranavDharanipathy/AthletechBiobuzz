// Package pranavfmt is `bb fmt` (was tools/pranavfmt.py): Java to Pranav's style.
package pranavfmt

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// Python's \w, \s and \b are unicode aware, Go's are not
const (
	wd   = `[\p{L}\p{N}_]`
	sp   = `[\t\n\v\f\r\x1c-\x1f\x85\p{Z}]`
	endW = `(?:$|[^\p{L}\p{N}_])`
)

// compiled at first use: every bb command would pay for them otherwise
func lazy(rx string) func() *regexp.Regexp {
	return sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(rx) })
}

var (
	binaryEnd = byLength("&&", "||", "+", "-", "*", "/", "?", "=", "==", "!=", "<", ">", "<=", ">=", "%", "&", "|", "^")
	leading   = []string{"&&", "||", "?", "+", ":", "-", "*", "/"}

	strLit       = lazy(`"(\\.|[^"\\])*"|'(\\.|[^'\\])*'`)
	blockComment = lazy(`/\*.*?\*/`)
	generic      = lazy(`<(?:` + wd + `|` + sp + `|[,.<>?\[\]])*>$`)
	braceAfter   = lazy(`\)` + sp + `*\{$`)
	elseLine     = lazy(`^(` + sp + `*)\}` + sp + `+(else(?:[^\p{L}\p{N}_\n].*)?)$`)
	indentRx     = lazy(`^` + sp + `*`)

	method = lazy(strings.NewReplacer(`\w`, wd, `\s`, sp).Replace(
		`^\s*(?:@\w+\s+)*(?:(?:public|private|protected|static|final|synchronized|abstract|native)\s+)*(?:<[^>]+>\s+)?`) +
		`(?:` + wd + `|[<>\[\],.? ])+` + sp + `+` + wd + `+` + sp + `*\([^;]*\)` + sp + `*` + throws + sp + `*\{` + sp + `*(//.*)?$`)
	ctor = lazy(`^` + sp + `*(?:(?:public|private|protected)` + sp + `+)?[A-Z]` + wd + `*` + sp + `*\([^;]*\)` + sp + `*` + throws + sp + `*\{` + sp + `*(//.*)?$`)

	control = lazy(`^` + sp + `*(if|for|while|switch|catch|synchronized|else|try|do|return|new|throw)` + endW)
)

const throws = `(?:throws` + sp + `+(?:` + wd + `|[., ])+)?`

func byLength(ops ...string) []string {
	sort.SliceStable(ops, func(i, j int) bool { return len(ops[i]) > len(ops[j]) })
	return ops
}

func isSpace(r rune) bool { return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f }

func rstrip(s string) string { return strings.TrimRightFunc(s, isSpace) }
func lstrip(s string) string { return strings.TrimLeftFunc(s, isSpace) }
func strip(s string) string  { return strings.TrimFunc(s, isSpace) }

type split struct {
	code, comment     string
	inBlock, hasBlock bool
}

// code excludes a trailing // comment
func splitLine(line string, inBlock bool) split {
	n := len(line)
	var code strings.Builder
	hasBlock := inBlock
	for i := 0; i < n; {
		if inBlock {
			j := strings.Index(line[i:], "*/")
			if j < 0 {
				return split{code.String(), "", true, true}
			}
			j += i
			code.WriteString(line[i : j+2])
			i = j + 2
			inBlock = false
			continue
		}
		c := line[i]
		if c == '"' || c == '\'' {
			j := i + 1
			for j < n {
				if line[j] == '\\' {
					j += 2
					continue
				}
				if line[j] == c {
					break
				}
				j++
			}
			code.WriteString(line[i:min(j+1, n)])
			i = j + 1
			continue
		}
		if strings.HasPrefix(line[i:], "//") {
			return split{code.String(), line[i:], false, hasBlock}
		}
		if strings.HasPrefix(line[i:], "/*") {
			hasBlock = true
			inBlock = true
			code.WriteString("/*")
			i += 2
			continue
		}
		code.WriteByte(c)
		i++
	}
	return split{code.String(), "", inBlock, hasBlock}
}

func codeOf(line string) string { return splitLine(line, false).code }

func stripStrings(code string) string {
	if !strings.ContainsAny(code, `"'`) {
		return code
	}
	return strLit().ReplaceAllString(code, `""`)
}

func bracketDelta(code string, stack []byte) []byte {
	s := stripStrings(code)
	if strings.Contains(s, "/*") {
		s = blockComment().ReplaceAllString(s, "")
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			stack = append(stack, s[i])
		case ')', ']', '}':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	return stack
}

func endsWithOperator(code string) bool {
	c := rstrip(code)
	if strings.HasSuffix(c, "->") || strings.HasSuffix(c, "++") || strings.HasSuffix(c, "--") {
		return false
	}
	for _, op := range binaryEnd {
		if strings.HasSuffix(c, op) {
			if op == ">" && generic().MatchString(c) {
				return false
			}
			if (op == "*" || op == "/") && strings.HasSuffix(c, "*/") {
				return false
			}
			return true
		}
	}
	return false
}

func startsWithLeading(code string) bool {
	c := lstrip(code)
	for _, p := range []string{"::", "//", "/*", "*", "++", "--"} {
		if strings.HasPrefix(c, p) {
			return false
		}
	}
	return slices.ContainsFunc(leading, func(op string) bool { return strings.HasPrefix(c, op) })
}

func joinPieces(a, b string) string {
	a = rstrip(a)
	b = strip(b)
	if strings.HasSuffix(a, "(") || strings.HasSuffix(a, "[") || b != "" && strings.IndexByte(")].,;", b[0]) >= 0 {
		return a + b
	}
	return a + " " + b
}

func continues(code string, stack []byte, next *string) bool {
	s := rstrip(code)
	if s == "" || strings.HasSuffix(s, "{") || strings.HasSuffix(s, ";") {
		return false
	}
	if strings.HasPrefix(lstrip(s), "@") && len(stack) == 0 {
		return false
	}
	var top byte
	if len(stack) > 0 {
		top = stack[len(stack)-1]
	}
	if top == '(' || top == '[' {
		return true
	}
	if strings.HasSuffix(s, "}") || top == '{' && strings.HasSuffix(s, ",") {
		return false
	}
	return endsWithOperator(s) || next != nil && startsWithLeading(*next)
}

func nextCode(lines []string, i int) *string {
	if i >= len(lines) {
		return nil
	}
	c := codeOf(lines[i])
	return &c
}

func joinWrapped(lines []string, warnings *[]string, path string) []string {
	out := make([]string, 0, len(lines))
	inBlock := false
	var stack []byte
	for i := 0; i < len(lines); {
		line := lines[i]
		s := splitLine(line, inBlock)
		if s.hasBlock || inBlock {
			inBlock = s.inBlock
			stack = bracketDelta(s.code, stack)
			out = append(out, line)
			i++
			continue
		}
		inBlock = s.inBlock
		stripped := rstrip(s.code)

		if strings.HasSuffix(stripped, "(") {
			if k := findBlockEnd(lines, i); k >= 0 {
				for t := i; t <= k; t++ {
					out = append(out, lines[t])
					stack = bracketDelta(codeOf(lines[t]), stack)
				}
				i = k + 1
				continue
			}
		}

		before := slices.Clone(stack)
		stack = bracketDelta(s.code, stack)
		if !continues(stripped, stack, nextCode(lines, i+1)) {
			out = append(out, line)
			i++
			continue
		}

		indent := indentRx().FindString(line)
		joined := strip(stripped)
		var comments []string
		if c := strip(s.comment); c != "" {
			comments = append(comments, c)
		}
		j := i + 1
		ok := true
		cur := slices.Clone(stack)
		for j < len(lines) {
			n := splitLine(lines[j], false)
			if n.hasBlock || strip(lines[j]) == "" {
				ok = false
				break
			}
			r := rstrip(n.code)
			if strings.HasSuffix(r, "{") && !braceAfter().MatchString(r) && strings.Contains(n.code, "new ") && strings.Contains(n.code, "(") {
				ok = false
				break
			}
			joined = joinPieces(joined, n.code)
			if c := strip(n.comment); c != "" {
				comments = append(comments, c)
			}
			cur = bracketDelta(n.code, cur)
			j++
			if !continues(r, cur, nextCode(lines, j)) {
				break
			}
		}
		if !ok || j-i < 2 {
			*warnings = append(*warnings, fmt.Sprintf("%s:%d: left wrapped (comment block or blank inside)", path, i+1))
			out = append(out, line)
			stack = bracketDelta(s.code, before)
			i++
			continue
		}
		text := indent + joined
		if len(comments) > 0 {
			text += " " + strings.Join(comments, " ")
		}
		out = append(out, text)
		stack = cur
		i = j
	}
	return out
}

// the line of the ")" that closes a block list opened on line i, -1 if it isn't one
func findBlockEnd(lines []string, i int) int {
	s := stripStrings(codeOf(lines[i]))
	start := strings.Count(s, "(") - strings.Count(s, ")")
	if start <= 0 {
		return -1
	}
	depth := start
	for t := i + 1; t < min(len(lines), i+200); t++ {
		code := codeOf(lines[t])
		for _, ch := range []byte(stripStrings(code)) {
			switch ch {
			case '(':
				depth++
			case ')':
				depth--
				if depth < start {
					if strings.HasPrefix(lstrip(code), ")") {
						return t
					}
					return -1
				}
			}
		}
	}
	return -1
}

func splitElse(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.Contains(line, "else") {
			if m := elseLine().FindStringSubmatch(line); m != nil && !strings.HasPrefix(strip(line), "//") {
				out = append(out, m[1]+"}", m[1]+m[2])
				continue
			}
		}
		out = append(out, line)
	}
	return out
}

func methodBlankLines(out []string) []string {
	for i := 0; i < len(out); i++ {
		code := codeOf(out[i])
		if !strings.Contains(code, "{") || !(method().MatchString(code) || ctor().MatchString(code)) || control().MatchString(code) {
			continue
		}
		head, _, _ := strings.Cut(code, "(")
		if strings.Contains(code, " new ") || strings.Contains(head, "=") {
			continue
		}
		depth := len(bracketDelta(code, nil))
		k := i + 1
		for k < len(out) && depth > 0 {
			for _, ch := range []byte(stripStrings(codeOf(out[k]))) {
				if ch == '{' {
					depth++
				} else if ch == '}' {
					depth--
					if depth == 0 {
						break
					}
				}
			}
			if depth == 0 {
				break
			}
			k++
		}
		if k >= len(out) {
			continue
		}
		body := 0
		for t := i + 1; t < k; t++ {
			if strip(out[t]) != "" {
				body++
			}
		}
		firstBlank := i+1 < k && strip(out[i+1]) == ""
		if body >= 2 && !firstBlank {
			out = slices.Insert(out, i+1, "")
		} else if body == 1 && firstBlank {
			out = slices.Delete(out, i+1, i+2)
			k--
			if strip(out[k-1]) == "" && k-1 > i {
				out = slices.Delete(out, k-1, k)
			}
		}
	}
	return out
}

// Format returns the reformatted Java and what it left wrapped. path is only for the warnings.
func Format(text, path string) (string, []string) {
	nl := "\n"
	if strings.Contains(text, "\r\n") {
		nl = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var warnings []string
	lines = joinWrapped(lines, &warnings, path)
	lines = splitElse(lines)
	lines = methodBlankLines(lines)
	return strings.Join(lines, nl), warnings
}
