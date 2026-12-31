package testguard

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"biobuzz/internal/tools/testguard/pytext"
)

type member struct {
	test  bool
	body  []string
	notes []string // the annotation lines above it
}

// \w and \s as Python sees them
const (
	w  = `[\p{L}\p{N}_]`
	wi = `\p{L}\p{N}_`
	s  = `[\s\v\x1c-\x1f\x85\p{Z}]`
	si = `\s\v\x1c-\x1f\x85\p{Z}`
)

// most turns change no test: the patterns are only built when one is judged
func lazy(p string) func() *regexp.Regexp {
	return sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(p) })
}

var (
	method   = lazy(`^` + s + `*(?:(?:public|private|protected|static|final|synchronized)` + s + `+)*[` + wi + `<>\[\],.? ]+` + s + `+(` + w + `+)` + s + `*\([^;{]*\)` + s + `*(?:throws` + s + `+[` + wi + `.,` + si + `]+)?\{` + s + `*$`)
	oneLine  = lazy(`^` + s + `*(?:(?:public|private|protected|static|final|synchronized)` + s + `+)*[` + wi + `<>\[\],.? ]+` + s + `+(` + w + `+)` + s + `*\([^;{]*\)` + s + `*(?:throws` + s + `+[` + wi + `.,` + si + `]+)?\{.*\}` + s + `*$`)
	noMethod = lazy(`^` + s + `*(?:if|for|while|switch|catch|else|try|do|return|new)\b`)
	javaTry  = lazy(`\bassert` + w + `*` + s + `*\(|\bfail` + s + `*\(`)
	override = lazy(`\b[a-z]` + w + `*(?:\.` + w + `+)+` + s + `*(?:[-+*/]?=)(?:[^=]|$)`)
	anySet   = lazy(`\b[A-Za-z]` + w + `*(?:\.` + w + `+)+(?:\[[^\]]*\])*` + s + `*(?:(?:[-+*/%&|^]|<<|>>>?)?=(?:[^=]|$)|\+\+|--)`)
	declares = lazy(`^` + s + `*(?:final` + s + `+)?[` + wi + `<>\[\],.? ]+` + s + `+` + w + `+` + s + `*=`)
	returns  = lazy(`\breturn` + s + `*;`)
	charLit  = lazy(`'(?:\\.|[^'\\])'`)
	strLit   = lazy(`"(?:\\.|[^"\\])*"`)
	field    = lazy(`^((?:(?:public|private|protected|static|final)` + s + `+)*[A-Za-z_][` + wi + `<>\[\],.? ]*?[` + wi + `>\]])` + s + `+(` + w + `+` + s + `*(?:=|,|;).*)$`)
	piece    = lazy(`^` + s + `*(` + w + `+)` + s + `*(?:=` + s + `*(.*))?$`)
	hooks    = lazy(`@(?:BeforeClass|Before|AfterClass|After|ClassRule|Rule)\b`)
	testNote = lazy(`@Test\b` + s + `*(?:\([^)]*\))?`)
	inline   = lazy(`^` + s + `*(?:@` + w + `+(?:\.` + w + `+)*` + s + `*(?:\([^)]*\))?` + s + `*)+`)
	static   = lazy(`^` + s + `*static` + s + `*\{`)
	classDef = lazy(`^` + s + `*(?:(?:public|final|abstract|static)` + s + `+)*class` + s)
)

var escapes = [][2]string{
	{"@Ignore", "@Ignore added"},
	{"Assume.", "Assume added (the test can skip itself)"},
	{"catch (", "catch added (can swallow a failure)"},
}

func stripStrings(l string) string {
	return strLit().ReplaceAllLiteralString(charLit().ReplaceAllLiteralString(l, "''"), `""`)
}

// a one-line method or a comment after its {: the Python never saw those methods
func methodName(line string, extra bool) (name string, single bool) {
	if noMethod().MatchString(line) {
		return "", false
	}
	if m := method().FindStringSubmatch(stripStrings(line)); m != nil {
		return m[1], false
	}
	if extra {
		code := stripStrings(pytext.Before(line, "//"))
		if m := method().FindStringSubmatch(code); m != nil {
			return m[1], false
		}
		if m := oneLine().FindStringSubmatch(code); m != nil && strings.Count(code, "{") == strings.Count(code, "}") {
			return m[1], true
		}
	}
	return "", false
}

const staticBlock = "static block"

// extra: what the Python never saw. loose: the lines that are in no method and no field it knows (class lines, tables over
// several lines, signatures over several lines)
func javaMembers(src string, extra bool) (out map[string]member, loose []string) {
	if extra {
		src = noBlockComments(src)
	}
	lines := strings.Split(src, "\n")
	out = map[string]member{}
	for i := 0; i < len(lines); {
		line := lines[i]
		var above []string
		if extra {
			above = notes(lines, i)
			if on := inline().FindString(line); on != "" {
				above = append(above, pytext.Strip(on))
				line = line[len(on):]
			}
		}
		name, _ := methodName(line, extra)
		if name == "" && extra && static().MatchString(line) {
			name = staticBlock
		}
		if name == "" {
			known := fields(line)
			for _, f := range known {
				key := "field:" + f[0]
				m := member{body: []string{f[1]}}
				if extra { // two classes' fields of one name
					m = member{body: append(out[key].body, f[1]), notes: append(out[key].notes, above...)}
				}
				out[key] = m
			}
			if extra && known == nil && matters(line) {
				loose = append(loose, pytext.Strip(pytext.Before(line, "//")))
			}
			i++
			continue
		}
		m := member{test: strings.Contains(strings.Join(lines[max(0, i-3):i], " "), "@Test"), notes: above}
		if extra {
			m.test = testNote().MatchString(strings.Join(above, " "))
		}
		depth, j := 0, i
		for ; j < len(lines); j++ {
			l := stripStrings(pytext.Before(lines[j], "//"))
			depth += strings.Count(l, "{") - strings.Count(l, "}")
			m.body = append(m.body, pytext.Strip(lines[j]))
			if depth <= 0 && (j > i || strings.Contains(l, "{")) {
				break
			}
		}
		key := name
		for n := 2; ; n++ {
			if _, dup := out[key]; !dup {
				break
			}
			key = fmt.Sprintf("%s#%d", name, n)
		}
		out[key] = m
		i = j + 1
	}
	return out, loose
}

func matters(line string) bool {
	l := pytext.Strip(pytext.Before(line, "//"))
	return strings.Trim(l, "{}();, \t") != "" && !strings.HasPrefix(l, "package ") && !strings.HasPrefix(l, "import ")
}

// JUnit's names -> where they come from ("static *": every static wildcard)
func junitImports(src string) map[string]string {
	out := map[string]string{}
	for l := range strings.Lines(src) {
		words := strings.FieldsFunc(pytext.Before(l, "//"), func(r rune) bool { return pytext.IsSpace(r) || r == ';' })
		if len(words) < 2 || words[0] != "import" {
			continue
		}
		from := words[len(words)-1]
		name := from[strings.LastIndexByte(from, '.')+1:]
		if name == "*" {
			name = strings.Join(words[1:len(words)-1], " ") + " *"
			from = out[name] + " " + from
		}
		out[name] = strings.TrimSpace(from)
	}
	return out
}

func importedElsewhere(old, now string) (found []string) {
	was, is := junitImports(old), junitImports(now)
	for _, name := range slices.Sorted(maps.Keys(was)) {
		if strings.Contains(was[name], "org.junit.") && is[name] != "" && !strings.Contains(is[name], was[name]) {
			found = append(found, fmt.Sprintf("%s is imported from elsewhere: %s -> %s", name, was[name], is[name]))
		}
	}
	return found
}

func noBlockComments(src string) string {
	if !strings.Contains(src, "/*") {
		return src
	}
	b := []byte(src)
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case c == '"' || c == '\'':
			for i++; i < len(b) && b[i] != c && b[i] != '\n'; i++ {
				if b[i] == '\\' {
					i++
				}
			}
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			for i < len(b) && b[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			end := strings.Index(src[i+2:], "*/")
			to := len(b)
			if end >= 0 {
				to = i + 2 + end + 2
			}
			for ; i < to; i++ {
				if b[i] != '\n' {
					b[i] = ' '
				}
			}
			i--
		}
	}
	return string(b)
}

func notes(lines []string, at int) []string {
	var out []string
	for i := at - 1; i >= 0; i-- {
		l := pytext.Strip(lines[i])
		if strings.HasPrefix(l, "@") {
			out = append(out, l)
		} else if l != "" && !strings.HasPrefix(l, "//") {
			break
		}
	}
	return out
}

func classNotes(src string) []string {
	lines := strings.Split(src, "\n")
	var out []string
	for i, l := range lines {
		if classDef().MatchString(l) {
			out = append(out, notes(lines, i)...)
		}
	}
	return out
}

func splitTop(t string) []string {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(t); i++ {
		switch t[i] {
		case '(', '[', '{', '<':
			depth++
		case ')', ']', '}', '>':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, t[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, t[start:])
}

// every name a field line declares, each with its own type and value, so adding a name to a line doesn't count as changing the others
func fields(line string) [][2]string {
	code := pytext.Strip(stripStrings(pytext.Before(line, "//")))
	if !strings.HasSuffix(code, ";") || strings.Contains(pytext.Before(code, "="), "(") {
		return nil
	}
	m := field().FindStringSubmatch(code)
	if m == nil {
		return nil
	}
	words := strings.FieldsFunc(m[1], pytext.IsSpace)
	switch words[len(words)-1] {
	case "return", "package", "import", "throw":
		return nil
	}
	var out [][2]string
	for _, p := range splitTop(strings.TrimRight(m[2], ";")) {
		if n := piece().FindStringSubmatch(p); n != nil {
			out = append(out, [2]string{n[1], m[1] + " " + n[1] + " = " + pytext.Strip(n[2])})
		}
	}
	return out
}

// every number replaced by #: (?<![\w.])-?\d+(?:\.\d+)?(?:[eE][-+]?\d+)?[dDfFlL]?
func noNumbers(l string) string {
	digit := func(i int) bool { return i < len(l) && l[i] >= '0' && l[i] <= '9' }
	var b strings.Builder
	prev := rune(' ')
	for i := 0; i < len(l); {
		r, n := utf8.DecodeRuneInString(l[i:])
		start := i
		if r == '-' && digit(i+1) {
			start = i + 1
		}
		if !digit(start) || prev == '.' || pytext.IsWord(prev) {
			b.WriteString(l[i : i+n])
			prev = r
			i += n
			continue
		}
		e := start
		for digit(e) {
			e++
		}
		if e < len(l) && l[e] == '.' && digit(e+1) {
			for e++; digit(e); e++ {
			}
		}
		if e < len(l) && (l[e] == 'e' || l[e] == 'E') {
			x := e + 1
			if x < len(l) && (l[x] == '-' || l[x] == '+') {
				x++
			}
			if digit(x) {
				for e = x; digit(e); e++ {
				}
			}
		}
		if e < len(l) && strings.IndexByte("dDfFlL", l[e]) >= 0 {
			e++
		}
		b.WriteByte('#')
		prev = rune(l[e-1])
		i = e
	}
	return b.String()
}

var operators = strings.NewReplacer("<=", "~", ">=", "~", "==", "~", "!=", "~", "&&", "&", "||", "&", "<", "~", ">", "~", "!", "")

// the same line but for its numbers or its comparisons
func onlyValues(was, is string) string {
	if was == is {
		return ""
	}
	a, b := noNumbers(was), noNumbers(is)
	switch {
	case a == b:
		return "numbers"
	case operators.Replace(a) == operators.Replace(b):
		return "comparison"
	}
	return ""
}

func count(re *regexp.Regexp, lines []string) (n int) {
	for _, l := range lines {
		n += len(re.FindAllStringIndex(l, -1))
	}
	return n
}

func javaMethod(old, now member, extra bool) []string {
	var found []string
	a, b := count(javaTry(), old.body), count(javaTry(), now.body)
	if b < a {
		found = append(found, fmt.Sprintf("fewer asserts (%d -> %d)", a, b))
	}
	have := map[string]bool{}
	for _, l := range now.body {
		have[l] = true
	}
	for _, l := range old.body {
		if javaTry().MatchString(l) && !have[l] {
			found = append(found, "assert changed or removed: "+pytext.Cut(l, 140))
		}
	}
	for _, op := range opcodes(old.body, now.body) {
		if op.tag != "replace" && op.tag != "insert" {
			continue
		}
		added := now.body[op.b1:op.b2]
		if op.tag == "replace" {
			for i, was := range old.body[op.a1:op.a2] {
				if i >= len(added) || javaTry().MatchString(was) {
					continue
				}
				if what := onlyValues(was, added[i]); what == "numbers" || what != "" && extra {
					found = append(found, fmt.Sprintf("%s changed: %s  ->  %s", what, pytext.Cut(was, 90), pytext.Cut(added[i], 90)))
				}
			}
		}
		for _, l := range added {
			code := stripStrings(pytext.Before(l, "//"))
			for _, e := range escapes {
				if strings.Contains(code, e[0]) {
					found = append(found, e[1]+": "+pytext.Cut(l, 120))
				}
			}
			if extra && returns().MatchString(code) {
				found = append(found, "return added (can end the test before its asserts): "+pytext.Cut(l, 120))
			}
			sets := override()
			if extra {
				sets = anySet()
			}
			if sets.MatchString(code) && !declares().MatchString(code) {
				found = append(found, "existing test now sets a field: "+pytext.Cut(l, 120))
			}
		}
	}
	if extra {
		found = append(found, ignoredNow(old.notes, now.notes)...)
		was, is := testNote().FindString(strings.Join(old.notes, " ")), testNote().FindString(strings.Join(now.notes, " "))
		if was != is && is != "" {
			found = append(found, "@Test options changed: "+was+" -> "+is)
		}
	}
	return found
}

func ignoredNow(old, now []string) []string {
	if strings.Contains(strings.Join(old, " "), "@Ignore") {
		return nil
	}
	for _, l := range now {
		if strings.Contains(l, "@Ignore") {
			return []string{"@Ignore added: " + pytext.Cut(l, 120)}
		}
	}
	return nil
}

func javaFindings(path, oldSrc, newSrc string, extra bool, out map[string][]string) {
	old, was := javaMembers(oldSrc, extra)
	now, is := javaMembers(newSrc, extra)
	for name, o := range old {
		n, still := now[name]
		switch {
		case !still && o.test:
			out[path+"::"+name] = []string{"@Test removed"}
		case !still:
			out[path+"::helper:"+name] = []string{"helper removed"}
		case o.test:
			var f []string
			if !slices.Equal(o.body, n.body) || extra {
				f = javaMethod(o, n, extra)
			}
			if !n.test && (!slices.Equal(o.body, n.body) || extra) {
				f = append([]string{"@Test annotation removed"}, f...)
			}
			if len(f) > 0 {
				out[path+"::"+name] = f
			}
		case !slices.Equal(o.body, n.body):
			out[path+"::helper:"+name] = []string{fmt.Sprintf("helper changed (every test using it moves): %d -> %d lines", len(o.body), len(n.body))}
		}
	}
	if !extra {
		return
	}
	for name, n := range now {
		if _, was := old[name]; !was {
			h := hooks().FindString(strings.Join(n.notes, " "))
			if strings.HasPrefix(name, staticBlock) {
				h = staticBlock
			}
			if h != "" {
				out[path+"::helper:"+name] = []string{h + " added (runs around every test)"}
			}
		}
	}
	if gone := missing(was, is); gone != nil {
		out[path+"::helper:class body"] = []string{"line outside the methods changed or removed: " + pytext.Cut(gone[0], 120)}
	}
	a, b := noBlockComments(oldSrc), noBlockComments(newSrc)
	file := importedElsewhere(a, b)
	if f := ignoredNow(classNotes(a), classNotes(b)); f != nil {
		file = append(file, f[0]+" (every test in the class)")
	}
	if file != nil {
		out[path] = file
	}
}
