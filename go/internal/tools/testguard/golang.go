package testguard

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/format"
	"go/parser"
	"go/token"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"biobuzz/internal/tools/testguard/pytext"
)

type goMember struct {
	test  bool
	src   string // as written: the same text needs no closer look
	lines func() []string
	fn    *ast.FuncDecl
	early bool // runs before every test of the package
}

type goFile struct {
	fset    *token.FileSet
	members map[string]goMember
	t       map[string]bool // names a *testing.T goes by
	build   string
	links   []string
	pkg     string
	imports map[string]string   // name -> path
	bodies  map[string][]string // a converted JUnit test's method (AimProfileTest.X) -> the Test functions that run it
	tries   map[string]bool     // functions of this file that assert (".name" for methods)
	looks   map[string]bool     // goTry's answers
}

func parseGo(src string) (*goFile, error) {
	g := &goFile{fset: token.NewFileSet(), members: map[string]goMember{}, t: map[string]bool{"t": true, "tb": true}, imports: map[string]string{}, bodies: map[string][]string{}, tries: map[string]bool{}, looks: map[string]bool{}}
	f, err := parser.ParseFile(g.fset, "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	g.pkg = f.Name.Name
	for _, c := range f.Comments {
		for _, l := range c.List {
			switch {
			case constraint.IsGoBuild(l.Text) && l.Pos() < f.Package:
				g.build = l.Text
			case strings.HasPrefix(l.Text, "//go:linkname "), strings.HasPrefix(l.Text, "//go:embed "):
				g.links = append(g.links, l.Text)
			}
		}
	}
	for _, i := range f.Imports {
		to, _ := strconv.Unquote(i.Path.Value)
		name := path.Base(to)
		if i.Name != nil {
			name = i.Name.Name
		}
		g.imports[name] = to
	}
	comments := f.Comments
	f.Comments = nil
	ast.Inspect(f, func(n ast.Node) bool {
		if x, ok := n.(*ast.Field); ok && strings.HasPrefix(dotted(x.Type), "testing.") {
			for _, i := range x.Names {
				g.t[i.Name] = true
			}
		}
		return true
	})
	from := func(n ast.Node) string { return src[g.fset.Position(n.Pos()).Offset:g.fset.Position(n.End()).Offset] }
	add := func(name string, m goMember) {
		key := name
		for n := 2; ; n++ {
			if _, dup := g.members[key]; !dup {
				break
			}
			key = fmt.Sprintf("%s#%d", name, n)
		}
		g.members[key] = m
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			d.Doc = nil
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				name = dotted(d.Recv.List[0].Type) + "." + name
			}
			if d.Recv == nil && strings.HasPrefix(name, "Benchmark") {
				continue // no asserts, and never run with the tests
			}
			m := goMember{test: g.isTest(d), src: from(d), fn: d, early: d.Recv == nil && (name == "init" || name == "TestMain")}
			m.lines = sync.OnceValue(func() []string {
				out := g.lines(d)
				if d.Recv == nil && strings.HasPrefix(d.Name.Name, "Example") { // its // Output: is the assert
					for _, c := range comments {
						if c.Pos() > d.Pos() && c.End() < d.End() {
							out = append(out, strings.TrimSpace(c.Text()))
						}
					}
				}
				return out
			})
			add(name, m)
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}
			d.Doc = nil
			whole := d.Tok == token.CONST && len(d.Specs) > 1 && slices.ContainsFunc(d.Specs, func(s ast.Spec) bool { return len(s.(*ast.ValueSpec).Values) == 0 })
			for _, s := range d.Specs {
				node, text := ast.Node(s), sync.OnceValue(func() []string { return g.lines(s) })
				if whole { // iota, or a value repeated from the line above
					node, text = d, sync.OnceValue(func() []string { return g.lines(d) })
				}
				switch s := s.(type) {
				case *ast.ValueSpec:
					for i, n := range s.Names {
						one := text
						if !whole && len(s.Names) > 1 && len(s.Values) == len(s.Names) {
							one = func() []string { return []string{n.Name + " " + g.text(s.Type) + " = " + g.text(s.Values[i])} }
						}
						add(n.Name, goMember{src: from(node), lines: one, early: i < len(s.Values) && runsCode(n.Name, s.Values[i])})
					}
				case *ast.TypeSpec:
					add(s.Name.Name, goMember{src: from(node), lines: text})
				}
			}
		}
	}
	g.findBodies()
	g.findTries()
	return g, nil
}

// var _ = f() or var x = func() int { ... }(): an init by another name
func runsCode(name string, v ast.Expr) bool {
	c, ok := v.(*ast.CallExpr)
	if !ok {
		return false
	}
	switch c.Fun.(type) {
	case *ast.FuncLit:
		return true
	case *ast.ParenExpr: // var _ I = (*T)(nil)
		return false
	}
	return name == "_"
}

func (g *goFile) findBodies() {
	for name, m := range g.members {
		if !m.test {
			continue
		}
		ast.Inspect(m.fn.Body, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok {
				if p, ok := s.X.(*ast.ParenExpr); ok {
					if k := dotted(p.X) + "." + s.Sel.Name; g.members[k].fn != nil {
						g.bodies[k] = append(g.bodies[k], name)
					}
				}
			}
			return true
		})
	}
	for k := range g.bodies {
		m := g.members[k]
		m.test = true
		g.members[k] = m
	}
}

func (g *goFile) findTries() {
	for grew := true; grew; {
		grew = false
		for _, m := range g.members {
			if m.fn == nil || m.fn.Body == nil || m.test || m.early {
				continue
			}
			key := m.fn.Name.Name
			if m.fn.Recv != nil {
				key = "." + key
			}
			if !g.tries[key] && g.asserts(m.fn.Body, g.tries) {
				g.tries[key] = true
				grew = true
			}
		}
	}
}

func (g *goFile) asserts(n ast.Node, tries map[string]bool) (yes bool) {
	ast.Inspect(n, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && (g.isMethod(c, failCall) || g.isTry(c, tries)) {
			yes = true
		}
		return !yes
	})
	return yes
}

func (g *goFile) isTry(c *ast.CallExpr, tries map[string]bool) bool {
	name := calleeName(c)
	look, known := g.looks[name]
	if !known {
		look = goTry().MatchString(name)
		g.looks[name] = look
	}
	if look {
		return true
	}
	if s, ok := c.Fun.(*ast.SelectorExpr); ok {
		if i, ok := s.X.(*ast.Ident); ok && g.imports[i.Name] != "" {
			return false
		}
		return tries["."+name]
	}
	return tries[name]
}

func funcArg(c *ast.CallExpr) bool {
	return slices.ContainsFunc(c.Args, func(a ast.Expr) bool { _, f := a.(*ast.FuncLit); return f })
}

var testName = lazy(`^(?:Test|Fuzz)(?:$|[^\p{Ll}])`)

func (g *goFile) isTest(d *ast.FuncDecl) bool {
	if d.Recv != nil || d.Body == nil || !testName().MatchString(d.Name.Name) || d.Name.Name == "TestMain" || len(d.Type.Params.List) != 1 {
		return false
	}
	p, ok := d.Type.Params.List[0].Type.(*ast.StarExpr)
	return ok && strings.HasPrefix(dotted(p.X), "testing.")
}

// *a.b[T] -> a.b, "" for anything that isn't a plain name
func dotted(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		if a := dotted(x.X); a != "" {
			return a + "." + x.Sel.Name
		}
	case *ast.StarExpr:
		return dotted(x.X)
	case *ast.IndexExpr:
		return dotted(x.X)
	case *ast.IndexListExpr:
		return dotted(x.X)
	}
	return ""
}

func (g *goFile) text(n ast.Node) string {
	if n == nil || n == ast.Expr(nil) {
		return ""
	}
	var b bytes.Buffer
	if format.Node(&b, g.fset, n) != nil {
		return ""
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func (g *goFile) lines(n any) []string {
	var b bytes.Buffer
	if format.Node(&b, g.fset, n) != nil {
		return nil
	}
	var out []string
	for l := range strings.Lines(b.String()) {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// what one test does that can make it pass or fail
type goBody struct {
	asserts, skips, jumps, sets, subtests []string
	defs                                  map[string][]string // local name -> the statements that give it a value
	uses                                  map[string]bool     // names the asserts depend on
	cases                                 int
}

var (
	failCall = map[string]bool{"Error": true, "Errorf": true, "Fatal": true, "Fatalf": true, "Fail": true, "FailNow": true}
	leaves   = map[string]bool{"testing.Short": true, "recover": true, "os.Exit": true, "syscall.Exit": true, "runtime.Goexit": true, "jrt.Try": true}
	skipCall = map[string]bool{"Skip": true, "Skipf": true, "SkipNow": true}
	goTry    = lazy(`(?i)(?:^|_)(?:assert|require|expect|must|check|want|fail|verify|compare)`)
	goTryRow = lazy(`(?i)\b\w*(?:assert|require|expect|fail|verify)\w*\(|\.(?:Error|Errorf|Fatal|Fatalf|Fail|FailNow)\(`)
)

// tries: the old file's asserting functions, so calling them less shows
func (g *goFile) body(fn *ast.FuncDecl, tries map[string]bool) *goBody {
	b := &goBody{defs: map[string][]string{}, uses: map[string]bool{}}
	local := map[string]bool{}
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Field:
			for _, i := range n.Names {
				local[i.Name] = true
			}
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE {
				for _, l := range n.Lhs {
					if i, ok := l.(*ast.Ident); ok {
						local[i.Name] = true
					}
				}
			}
		case *ast.ValueSpec:
			for _, i := range n.Names {
				local[i.Name] = true
			}
		case *ast.RangeStmt:
			for _, e := range []ast.Expr{n.Key, n.Value} {
				if i, ok := e.(*ast.Ident); ok && n.Tok == token.DEFINE {
					local[i.Name] = true
				}
			}
		}
		return true
	})
	tries = maps.Clone(tries)
	closure := func(name ast.Expr, v ast.Expr) {
		if f, ok := v.(*ast.FuncLit); ok && g.asserts(f, tries) {
			if i, ok := name.(*ast.Ident); ok {
				tries[i.Name] = true
			}
		}
	}
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i := range min(len(n.Lhs), len(n.Rhs)) {
				closure(n.Lhs[i], n.Rhs[i])
			}
		case *ast.ValueSpec:
			for i := range min(len(n.Names), len(n.Values)) {
				closure(n.Names[i], n.Values[i])
			}
		}
		return true
	})
	deps := map[string]map[string]bool{}
	names := func(n ast.Node, into map[string]bool) {
		ast.Inspect(n, func(n ast.Node) bool {
			if i, ok := n.(*ast.Ident); ok && local[i.Name] && !g.t[i.Name] {
				into[i.Name] = true
			}
			return true
		})
	}
	var around []string // the ifs and loops a statement sits in
	var aroundNodes []ast.Node
	define := func(name, text string, from ...ast.Node) {
		if text != "" {
			text = strings.Join(append(slices.Clone(around), text), " ")
		}
		from = append(from, aroundNodes...)
		b.defs[name] = append(b.defs[name], text)
		if deps[name] == nil {
			deps[name] = map[string]bool{}
		}
		for _, n := range from {
			names(n, deps[name])
		}
	}
	var stack []func()
	enter := func(text string, nodes ...ast.Node) {
		a, c := len(around), len(aroundNodes)
		around = append(around, text)
		for _, n := range nodes {
			if n != nil && n != ast.Node(ast.Expr(nil)) && n != ast.Node(ast.Stmt(nil)) {
				aroundNodes = append(aroundNodes, n)
			}
		}
		stack = append(stack, func() { around, aroundNodes = around[:a], aroundNodes[:c] })
	}
	leave := func() { stack[len(stack)-1](); stack = stack[:len(stack)-1] }
	var visit func(n ast.Node)
	children := func(n ast.Node) {
		first := true
		ast.Inspect(n, func(c ast.Node) bool {
			if first {
				first = false
				return true
			}
			if c != nil {
				visit(c)
			}
			return false
		})
	}
	try := func(c ast.Node) {
		text := g.text(c)
		if len(around) > 0 {
			text = strings.Join(around, " ") + " " + text
		}
		b.asserts = append(b.asserts, text)
		names(c, b.uses)
		for _, n := range aroundNodes {
			names(n, b.uses)
		}
	}
	call := func(c *ast.CallExpr) {
		if funcArg(c) { // what's inside it is judged by itself
			b.asserts = append(b.asserts, strings.Join(append(slices.Clone(around), calleeName(c)+"(...)"), " "))
			return
		}
		try(c)
	}
	// t := new(testing.T) or jrt := fake{}: the asserts after it go nowhere
	hides := func(e ast.Expr, text string) {
		if i, ok := e.(*ast.Ident); ok && (g.t[i.Name] || g.imports[i.Name] != "") {
			b.skips = append(b.skips, text)
		}
	}
	depth := 0
	visit = func(n ast.Node) {
		switch n := n.(type) {
		case *ast.IfStmt:
			if n.Init != nil {
				visit(n.Init)
			}
			visit(n.Cond)
			head := "if " + g.text(n.Cond) + ":"
			enter(head, n.Cond)
			visit(n.Body)
			leave()
			if n.Else != nil {
				enter("else of "+head, n.Cond)
				visit(n.Else)
				leave()
			}
			return
		case *ast.ForStmt:
			enter("for "+strings.TrimSpace(g.text(n.Init)+"; "+g.text(n.Cond)+"; "+g.text(n.Post))+":", stmtOf(n.Init), exprOf(n.Cond), stmtOf(n.Post))
			children(n)
			leave()
			return
		case *ast.RangeStmt:
			head := "range " + g.text(n.X)
			for _, e := range []ast.Expr{n.Key, n.Value} {
				if i, ok := e.(*ast.Ident); ok {
					define(i.Name, head, n.X)
				}
			}
			enter("for "+head+":", n.X)
			children(n)
			leave()
			return
		case *ast.CaseClause:
			var list []string
			var nodes []ast.Node
			for _, e := range n.List {
				list = append(list, g.text(e))
				nodes = append(nodes, e)
			}
			enter("case "+strings.Join(list, ", ")+":", nodes...)
			children(n)
			leave()
			return
		case *ast.SwitchStmt:
			enter("switch "+g.text(n.Tag)+":", exprOf(n.Tag))
			children(n)
			leave()
			return
		case *ast.ExprStmt:
			c, ok := n.X.(*ast.CallExpr)
			switch {
			case !ok || g.isSubtest(c) || g.isMethod(c, nil) || g.isTry(c, tries):
			case slices.ContainsFunc(c.Args, g.isT):
				call(c)
			case slices.ContainsFunc(around, func(a string) bool { return strings.HasPrefix(a, "if ") || strings.HasPrefix(a, "else ") }):
				// if bad { worse.Append(...) }: what worse ends up as hangs on the if
				if to, ok := outside(c.Fun, local); ok && to != "" && !g.t[to] && !hasFunc(c) {
					define(to, g.text(c), c)
				}
			}
		case *ast.CallExpr:
			name := dotted(n.Fun)
			switch {
			case g.isMethod(n, failCall), name == "panic":
				try(n)
			case g.isMethod(n, skipCall), leaves[name], strings.Contains(strings.ToLower(calleeName(n)), "assume"):
				if funcArg(n) {
					b.skips = append(b.skips, calleeName(n)+"(...)")
				} else {
					b.skips = append(b.skips, g.text(n))
				}
			case g.isSubtest(n):
				b.subtests = append(b.subtests, g.text(n.Args[0]))
				if len(around) > 0 {
					b.subtests[len(b.subtests)-1] = strings.Join(around, " ") + " " + g.text(n.Args[0])
				}
			case g.isTry(n, tries):
				call(n)
			}
		case *ast.ReturnStmt:
			if len(n.Results) == 0 {
				b.jumps = append(b.jumps, strings.Join(append(slices.Clone(around), "return"), " "))
			}
		case *ast.BranchStmt:
			b.jumps = append(b.jumps, strings.Join(append(slices.Clone(around), g.text(n)), " "))
		case *ast.AssignStmt:
			text := g.text(n)
			var from []ast.Node
			for _, r := range n.Rhs {
				from = append(from, r)
			}
			if hasFunc(n) {
				text = ""
			}
			for i, l := range n.Lhs {
				hides(l, g.text(n))
				if id, ok := l.(*ast.Ident); ok && local[id.Name] {
					if len(n.Lhs) == len(n.Rhs) {
						define(id.Name, text, n.Rhs[i])
					} else {
						define(id.Name, text, from...)
					}
					continue
				}
				if t, ok := outside(l, local); ok {
					b.sets = append(b.sets, g.text(n))
					if t != "" {
						define(t, text, from...)
					}
				}
			}
		case *ast.IncDecStmt:
			if _, ok := outside(n.X, local); ok {
				b.sets = append(b.sets, g.text(n))
			}
			if i, ok := n.X.(*ast.Ident); ok && local[i.Name] {
				define(i.Name, g.text(n))
			}
		case *ast.ValueSpec:
			for i, id := range n.Names {
				hides(id, g.text(n))
				if i < len(n.Values) && !hasFunc(n) {
					define(id.Name, id.Name+" "+g.text(n.Type)+" = "+g.text(n.Values[i]), n.Values[i])
				}
			}
		case *ast.CompositeLit:
			switch n.Type.(type) {
			case *ast.ArrayType, *ast.MapType:
				if depth == 0 {
					b.cases += len(n.Elts)
				}
			}
			depth++
			children(n)
			depth--
			return
		}
		children(n)
	}
	visit(fn.Body)
	for grew := true; grew; {
		grew = false
		for name := range b.uses {
			for d := range deps[name] {
				if !b.uses[d] {
					b.uses[d] = true
					grew = true
				}
			}
		}
	}
	return b
}

func stmtOf(s ast.Stmt) ast.Node {
	if s == nil {
		return nil
	}
	return s
}

func exprOf(e ast.Expr) ast.Node {
	if e == nil {
		return nil
	}
	return e
}

func hasFunc(n ast.Node) (has bool) {
	ast.Inspect(n, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			has = true
		}
		return !has
	})
	return has
}

// a field, a global or something behind a pointer: not the test's own variable. local: the test's own variable it hangs on
func outside(e ast.Expr, own map[string]bool) (local string, ok bool) {
	field := false
	for {
		switch x := e.(type) {
		case *ast.SelectorExpr:
			field, e = true, x.X
		case *ast.StarExpr:
			field, e = true, x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		case *ast.CallExpr:
			e = x.Fun
		case *ast.Ident:
			if own[x.Name] {
				return x.Name, field
			}
			return "", x.Name != "_"
		default:
			return "", true
		}
	}
}

func calleeName(c *ast.CallExpr) string {
	f := c.Fun
	for {
		switch x := f.(type) {
		case *ast.IndexExpr:
			f = x.X
		case *ast.IndexListExpr:
			f = x.X
		case *ast.SelectorExpr:
			return x.Sel.Name
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

func (g *goFile) isT(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return g.t[x.Name]
	case *ast.SelectorExpr:
		return g.t[x.Sel.Name]
	}
	return false
}

// names nil: any method of t
func (g *goFile) isMethod(c *ast.CallExpr, names map[string]bool) bool {
	s, ok := c.Fun.(*ast.SelectorExpr)
	return ok && g.isT(s.X) && (names == nil || names[s.Sel.Name])
}

func (g *goFile) isSubtest(c *ast.CallExpr) bool {
	return len(c.Args) == 2 && g.isMethod(c, map[string]bool{"Run": true})
}

// what of a isn't in b, each as often as it's missing
func missing(a, b []string) []string {
	n := map[string]int{}
	for _, x := range b {
		n[x]++
	}
	var out []string
	for _, x := range a {
		if n[x]--; n[x] < 0 {
			out = append(out, x)
		}
	}
	return out
}

func goMethod(g1, g2 *goFile, old, now goMember) []string {
	a, b := g1.body(old.fn, g1.tries), g2.body(now.fn, g1.tries)
	var found []string
	if len(b.asserts) < len(a.asserts) {
		found = append(found, fmt.Sprintf("fewer asserts (%d -> %d)", len(a.asserts), len(b.asserts)))
	}
	for _, x := range missing(a.asserts, b.asserts) {
		found = append(found, "assert changed or removed: "+pytext.Cut(x, 140))
	}
	for _, x := range missing(a.subtests, b.subtests) {
		found = append(found, "subtest removed: "+pytext.Cut(x, 120))
	}
	if b.cases < a.cases {
		found = append(found, fmt.Sprintf("fewer cases (%d -> %d)", a.cases, b.cases))
	}
	for _, x := range missing(b.skips, a.skips) {
		found = append(found, "skip or swallow added: "+pytext.Cut(x, 120))
	}
	for _, x := range missing(b.jumps, a.jumps) {
		found = append(found, "jump added (can leave before the asserts): "+pytext.Cut(x, 120))
	}
	for _, x := range missing(b.sets, a.sets) {
		found = append(found, "existing test now sets a field: "+pytext.Cut(x, 120))
	}
	for _, x := range missing(a.sets, b.sets) {
		found = append(found, "existing test no longer sets a field: "+pytext.Cut(x, 120))
	}
	told := map[string]bool{}
	o, w := old.lines(), now.lines()
	for _, op := range opcodes(o, w) {
		if op.tag != "replace" {
			continue
		}
		for i := range min(op.a2-op.a1, op.b2-op.b1) {
			was, is := o[op.a1+i], w[op.b1+i]
			if what := onlyValues(was, is); what != "" && !goTryRow().MatchString(was) {
				told[was] = true
				found = append(found, fmt.Sprintf("%s changed: %s  ->  %s", what, pytext.Cut(was, 90), pytext.Cut(is, 90)))
			}
		}
	}
	var names []string
	for n := range a.defs {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		if !a.uses[n] {
			continue
		}
		gone, came := missing(a.defs[n], b.defs[n]), missing(b.defs[n], a.defs[n])
		for i, x := range gone {
			if told[x] {
				continue
			}
			told[x] = true
			is := "(gone)"
			if i < len(came) {
				is = came[i]
			}
			found = append(found, fmt.Sprintf("value the asserts use changed: %s  ->  %s", pytext.Cut(x, 90), pytext.Cut(is, 90)))
		}
		for _, x := range came[min(len(gone), len(came)):] {
			if !told[x] {
				told[x] = true
				found = append(found, "value the asserts use changed: also "+pytext.Cut(x, 120))
			}
		}
	}
	return found
}

func goFindings(path, oldSrc, newSrc string, out map[string][]string) {
	g1, err := parseGo(oldSrc)
	if err != nil { // it never ran
		return
	}
	g2, err := parseGo(newSrc)
	if err != nil {
		out[path] = []string{"doesn't parse any more, so none of its tests run: " + pytext.Cut(err.Error(), 120)}
		return
	}
	var file []string
	if g1.build != g2.build {
		file = append(file, fmt.Sprintf("build tag changed (the file can stay out of the run): %q -> %q", g1.build, g2.build))
	}
	if g1.pkg != g2.pkg {
		file = append(file, "package changed: "+g1.pkg+" -> "+g2.pkg)
	}
	if m := missing(g1.links, g2.links); len(m) > 0 {
		file = append(file, "directive changed or removed: "+m[0])
	}
	for _, name := range slices.Sorted(maps.Keys(g1.imports)) {
		if was, is := g1.imports[name], g2.imports[name]; is != "" && is != was && name != "_" && name != "." {
			file = append(file, fmt.Sprintf("%s is another package now: %s -> %s", name, was, is))
		}
	}
	if file != nil {
		out[path] = file
	}
	// a converted test is a Test function and the method it runs
	stillThere := func(body string) bool {
		return slices.ContainsFunc(g1.bodies[body], func(t string) bool { return g2.members[t].fn != nil })
	}
	for name, o := range g1.members {
		n, still := g2.members[name]
		isBody := len(g1.bodies[name]) > 0
		switch {
		case !still && isBody && !stillThere(name): // its Test function went too and says so
		case !still && o.test:
			out[path+"::"+name] = []string{"test removed"}
		case !still:
			out[path+"::helper:"+name] = []string{"helper removed"}
		case isBody && !n.test && stillThere(name):
			out[path+"::"+name] = []string{"no test runs it any more"}
		case o.src == n.src, slices.Equal(o.lines(), n.lines()):
		case o.test && (n.fn == nil || !n.test && !isBody):
			out[path+"::"+name] = []string{"no longer a test (signature changed)"}
		case o.test:
			if f := goMethod(g1, g2, o, n); len(f) > 0 {
				out[path+"::"+name] = f
			}
		default:
			out[path+"::helper:"+name] = []string{fmt.Sprintf("helper changed (every test using it moves): %d -> %d lines", len(o.lines()), len(n.lines()))}
		}
	}
	for name, n := range g2.members {
		if _, was := g1.members[name]; !was && n.early {
			out[path+"::helper:"+name] = []string{addedEarly(name)}
		}
	}
}

func addedEarly(name string) string {
	base, _, _ := strings.Cut(name, "#")
	return base + " added (runs before every test of the package)"
}

// a new file next to tests that were there: only what runs before them counts
func goNewFile(path, src string, out map[string][]string) {
	g, err := parseGo(src)
	if err != nil {
		out[path] = []string{"new file doesn't parse, so no test of its folder runs: " + pytext.Cut(err.Error(), 120)}
		return
	}
	for name, m := range g.members {
		if m.early {
			out[path+"::helper:"+name] = []string{addedEarly(name)}
		}
	}
}
