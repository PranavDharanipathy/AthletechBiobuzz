package evolve

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// a static field of TeamCode, as far as its Java text says
type decl struct {
	Class, Name, Type string
	Final             bool
	Init              []token
	File              string
	Line              int
	//a static { } block: reads constants, can't be set
	block bool
}

func (d *decl) key() string { return d.Class + "." + d.Name }

type token struct {
	text string
	line int
	//i identifier, n number, s string or char, p anything else
	kind byte
}

func lexJava(src string) []token {
	var out []token
	line := 1
	word := func(c byte) bool {
		return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
	}
	for i := 0; i < len(src); {
		c := src[i]
		j := i
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case strings.HasPrefix(src[i:], "//"):
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return out
			}
			line += strings.Count(src[i:i+2+end], "\n")
			i += end + 4
		case c == '"' || c == '\'':
			j++
			for j < len(src) && src[j] != c && src[j] != '\n' {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j+1, len(src))
			out = append(out, token{src[i:j], line, 's'})
			i = j
		case c >= '0' && c <= '9' || c == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9':
			hex := strings.HasPrefix(src[i:], "0x") || strings.HasPrefix(src[i:], "0X")
			for j < len(src) && (word(src[j]) || src[j] == '.' || !hex && (src[j] == '+' || src[j] == '-') && (src[j-1] == 'e' || src[j-1] == 'E')) {
				j++
			}
			out = append(out, token{src[i:j], line, 'n'})
			i = j
		case word(c):
			for j < len(src) && word(src[j]) {
				j++
			}
			out = append(out, token{src[i:j], line, 'i'})
			i = j
		default:
			out = append(out, token{src[i : i+1], line, 'p'})
			i++
		}
	}
	return out
}

func opens(s string) bool { return s == "(" || s == "[" || s == "{" }

// the index just past the bracket that closes the one at i
func closing(t []token, i int) int {
	depth := 0
	for ; i < len(t); i++ {
		if opens(t[i].text) {
			depth++
		}
		if s := t[i].text; s == ")" || s == "]" || s == "}" {
			if depth--; depth == 0 {
				return i + 1
			}
		}
	}
	return len(t)
}

type javaCode struct {
	statics []*decl
	byKey   map[string]*decl
	//class -> its constructors' parameter names
	ctors map[string][][]string
	//constant -> the statics whose initializers read it
	feeds map[string][]*decl
}

func readJava(root string) (*javaCode, error) {
	var files []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".java") {
			files = append(files, p)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	parts := make([]*javaCode, len(files))
	errs := make([]error, len(files))
	var wait sync.WaitGroup
	slots := make(chan struct{}, 16)
	for i, f := range files {
		wait.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			b, err := os.ReadFile(f)
			if err != nil {
				errs[i] = err
				return
			}
			rel, _ := filepath.Rel(root, f)
			parts[i] = &javaCode{ctors: map[string][][]string{}}
			parts[i].file(filepath.ToSlash(rel), lexJava(string(b)))
		})
	}
	wait.Wait()
	j := &javaCode{byKey: map[string]*decl{}, ctors: map[string][][]string{}, feeds: map[string][]*decl{}}
	for i, p := range parts {
		if errs[i] != nil {
			return nil, errs[i]
		}
		j.statics = append(j.statics, p.statics...)
		for c, list := range p.ctors {
			j.ctors[c] = append(j.ctors[c], list...)
		}
	}
	for _, d := range j.statics {
		if !d.block {
			j.byKey[d.key()] = d
		}
	}
	for _, d := range j.statics {
		seen := map[string]bool{}
		for i := range d.Init {
			if k, _ := j.ref(d, i); k != "" && !seen[k] {
				seen[k] = true
				j.feeds[k] = append(j.feeds[k], d)
			}
		}
	}
	return j, nil
}

// the constant named at token i of d's initializer, and how many tokens it takes
func (j *javaCode) ref(d *decl, i int) (string, int) {
	t := d.Init
	if t[i].kind != 'i' || i > 0 && t[i-1].text == "." && !(i > 2 && j.packaged(t, i)) {
		return "", 0
	}
	if i+2 < len(t) && t[i+1].text == "." {
		if k := t[i].text + "." + t[i+2].text; j.byKey[k] != nil {
			return k, 3
		}
		return "", 0
	}
	if k := d.Class + "." + t[i].text; j.byKey[k] != nil && (i == 0 || t[i-1].text != ".") {
		return k, 1
	}
	return "", 0
}

// org.firstinspires....Constants.FlywheelConstants.X: only a package in front of the class
func (j *javaCode) packaged(t []token, i int) bool {
	w := t[i-2].text
	return t[i-2].kind == 'i' && (strings.Contains(w, "Constants") || w[0] >= 'a' && w[0] <= 'z')
}

func isType(s string) bool { return s == "class" || s == "interface" || s == "enum" }

func (j *javaCode) file(name string, t []token) {
	for i := 0; i+1 < len(t); i++ {
		if t[i].kind == 'i' && isType(t[i].text) && (i == 0 || t[i-1].text != ".") {
			i = j.class(name, t, i) - 1
		}
	}
}

func (j *javaCode) class(file string, t []token, i int) int {
	kind, name := t[i].text, t[i+1].text
	for i < len(t) && t[i].text != "{" {
		i++
	}
	end := closing(t, i)
	i++
	if kind == "enum" {
		for i < end-1 && t[i].text != ";" {
			if opens(t[i].text) {
				i = closing(t, i)
				continue
			}
			i++
		}
		i++
	}
	for i < end-1 {
		i = j.member(file, name, t, i, end-1, kind == "interface")
	}
	return end
}

func (j *javaCode) member(file, class string, t []token, from, end int, inInterface bool) int {
	equals, method := false, false
	for i := from; i < end; {
		x := t[i].text
		switch {
		case x == ";":
			if equals || !method {
				j.field(file, class, t[from:i], inInterface)
			}
			return i + 1
		case x == "=":
			equals = true
			i++
		case !equals && isType(x) && (i == from || t[i-1].text != "."):
			return j.class(file, t, i)
		case !equals && x == "(":
			stop := closing(t, i)
			if i > from && t[i-1].text == class {
				j.ctors[class] = append(j.ctors[class], paramNames(t[i+1:stop-1]))
			}
			//an annotation's brackets aren't a method's
			method = method || i < from+2 || t[i-2].text != "@"
			i = stop
		case !equals && x == "{":
			stop := closing(t, i)
			if i == from+1 && t[from].text == "static" {
				j.statics = append(j.statics, &decl{Class: class, Name: "static {}", Init: t[i:stop], File: file, Line: t[i].line, block: true})
			}
			return stop
		case opens(x):
			i = closing(t, i)
		default:
			i++
		}
	}
	return end
}

func paramNames(t []token) []string {
	names := []string{}
	last, depth := "", 0
	for _, x := range t {
		switch {
		case x.text == "<":
			depth++
		case x.text == ">":
			depth--
		case x.text == "," && depth == 0:
			names = append(names, last)
		case x.kind == 'i':
			last = x.text
		}
	}
	if last != "" {
		names = append(names, last)
	}
	return names
}

func modifiers(t []token) (rest int, static, final bool) {
	for i := 0; i < len(t); i++ {
		switch t[i].text {
		case "static":
			static = true
		case "final":
			final = true
		case "public", "private", "protected", "volatile", "transient":
		case "@":
			i++
			if i+1 < len(t) && t[i+1].text == "(" {
				i = closing(t, i+1) - 1
			}
		default:
			return i, static, final
		}
	}
	return len(t), static, final
}

func (j *javaCode) field(file, class string, t []token, inInterface bool) {
	i, static, final := modifiers(t)
	static, final = static || inInterface, final || inInterface
	if !static || i >= len(t) {
		return
	}
	//the type runs up to the name, the last word before = , or the end
	at, depth := i, 0
	for at < len(t) {
		if t[at].text == "<" {
			depth++
		}
		if t[at].text == ">" {
			depth--
		}
		if depth == 0 && (t[at].text == "=" || t[at].text == ",") {
			break
		}
		at++
	}
	name := at - 1
	for name > i && t[name].kind != 'i' {
		name--
	}
	if name <= i {
		return
	}
	kind := ""
	for _, x := range t[i:name] {
		kind += x.text
	}
	for name < len(t) {
		d := &decl{Class: class, Name: t[name].text, Type: kind, Final: final, File: file, Line: t[name].line}
		k := name + 1
		for k < len(t) && (t[k].text == "[" || t[k].text == "]") {
			if t[k].text == "[" {
				d.Type += "[]"
			}
			k++
		}
		if k < len(t) && t[k].text == "=" {
			k++
			from := k
			for k < len(t) && t[k].text != "," {
				if opens(t[k].text) {
					k = closing(t, k)
					continue
				}
				k++
			}
			d.Init = t[from:k]
		}
		j.statics = append(j.statics, d)
		name = k + 1
	}
}
