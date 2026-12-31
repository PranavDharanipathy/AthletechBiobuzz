package build

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Every declaration starts at a multiple of this line, so a longer function doesn't move the ones below it. What a package shows to
// others has their line numbers in it: unmoved, the packages that use it needn't be compiled again.
const stride = 512

const lastLine = 900_000 // the compiler counts to a million

// the lines where top level declarations (with their comments) start
func declarations(text []byte) []int {
	files := token.NewFileSet()
	f, err := parser.ParseFile(files, "", text, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	var at []int
	for _, d := range f.Decls {
		pos := d.Pos()
		var doc *ast.CommentGroup
		switch d := d.(type) {
		case *ast.FuncDecl:
			doc = d.Doc
		case *ast.GenDecl:
			doc = d.Doc
		}
		if doc != nil {
			pos = doc.Pos()
		}
		if p := files.PositionFor(pos, false); p.Column == 1 {
			at = append(at, p.Line)
		}
	}
	return at
}

// Spread pads a file. at[i] is the real line of its i-th declaration, which stands at line where[i] of the result
func Spread(text []byte) (out []byte, where, at []int) {
	at = declarations(text)
	if len(at) == 0 {
		return text, nil, nil
	}
	lines := bytes.SplitAfter(text, []byte("\n"))
	var b bytes.Buffer
	b.Grow(len(text) + len(at)*stride)
	n, next := 1, 0
	for i, l := range lines {
		if next < len(at) && at[next] == i+1 {
			for n%stride != 0 {
				b.WriteByte('\n')
				n++
			}
			where = append(where, n)
			next++
		}
		b.Write(l)
		n++
	}
	if n > lastLine {
		return text, nil, nil
	}
	return b.Bytes(), where, at
}

// RealLine turns a line of the padded file into the line of the file people see
func RealLine(text []byte, line int) int {
	_, where, at := Spread(text)
	for i := len(where) - 1; i >= 0; i-- {
		if line >= where[i] {
			return at[i] + line - where[i]
		}
	}
	return line
}

// the two ways a trace names a line of a padded package
var (
	jrtFrame = regexp.MustCompile(`(\bat (robot|simcode|sim)\.\S+\()([\w.-]+\.go):(\d+)`)
	goFrame  = regexp.MustCompile(`(go/(gen/robot|sim/simcode|sim)/)([\w.-]+\.go):(\d+)`)
)

// Real puts the real lines into a trace of this executable
func (e *Exe) Real(goDir, text string) string {
	if !e.Stamp.Padded || !strings.Contains(text, ".go:") {
		return text
	}
	files := map[string][]byte{}
	fix := func(re *regexp.Regexp) {
		text = re.ReplaceAllStringFunc(text, func(m string) string {
			g := re.FindStringSubmatch(m)
			p := goDir + "/" + g[2] + "/" + g[3]
			if g[2] == "robot" {
				p = goDir + "/gen/robot/" + g[3]
			}
			if _, ok := files[p]; !ok {
				files[p], _ = os.ReadFile(p)
			}
			n, _ := strconv.Atoi(g[4])
			return fmt.Sprintf("%s%s:%d", g[1], g[3], RealLine(files[p], n))
		})
	}
	fix(jrtFrame)
	fix(goFrame)
	return text
}
