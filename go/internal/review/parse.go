package review

import "strings"

type parser struct {
	f   *file
	t   []tok
	p   int
	cls *class
}

type syntaxError struct {
	line int32
	msg  string
}

func parseFile(path, src string) *file {
	f := &file{path: path, src: src, imports: map[string]string{}, impLine: map[string]int32{}, statics: map[string]string{}}
	f.lines = strings.Split(src, "\n")
	toks, comments, bad, line := lex(src)
	f.toks, f.comments = toks, comments
	if bad != "" {
		f.errs = append(f.errs, parseErr{line, bad})
		return f
	}
	p := &parser{f: f, t: toks}
	p.guard(p.unit, func() { p.p = len(p.t) - 1 })
	return f
}

func (p *parser) guard(run func(), after func()) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(syntaxError)
			if !ok {
				panic(r)
			}
			p.f.errs = append(p.f.errs, parseErr(e))
			after()
		}
	}()
	run()
}

func (p *parser) fail(msg string) {
	t := p.t[p.p]
	at := t.s
	if t.k == tEOF {
		at = "end of file"
	}
	panic(syntaxError{t.line, msg + ", found " + at})
}

func (p *parser) cur() *tok { return &p.t[p.p] }

func (p *parser) at(s string) bool { return p.atN(0, s) }

func (p *parser) atN(i int, s string) bool {
	if p.p+i >= len(p.t) {
		return false
	}
	t := &p.t[p.p+i]
	return t.s == s && (t.k == tOp || t.k == tKey)
}

func (p *parser) next() *tok {
	t := &p.t[p.p]
	if t.k != tEOF {
		p.p++
	}
	return t
}

func (p *parser) eat(s string) bool {
	if p.at(s) {
		p.p++
		return true
	}
	return false
}

func (p *parser) want(s string) {
	if !p.eat(s) {
		p.fail("expected " + s)
	}
}

func (p *parser) ident() string {
	t := p.cur()
	if t.k != tIdent {
		p.fail("expected a name")
	}
	p.p++
	return t.s
}

func (p *parser) word(s string) bool { t := p.cur(); return t.k == tIdent && t.s == s }

func (p *parser) j9(line int32, msg string) { p.f.java9 = append(p.f.java9, parseErr{line, msg}) }

func (p *parser) node(k kind, from int) *node {
	return &node{k: k, line: p.t[from].line, a: int32(from), b: int32(p.p)}
}

func (p *parser) done(n *node, kids ...*node) *node {
	n.kids = append(n.kids, kids...)
	n.b = int32(p.p)
	return n
}

func (p *parser) dotted() string {
	s := p.ident()
	for p.at(".") && p.t[p.p+1].k == tIdent {
		p.p++
		s += "." + p.ident()
	}
	return s
}

func lastDot(s string) string { return s[strings.LastIndexByte(s, '.')+1:] }

func (p *parser) unit() {
	f := p.f
	start := p.p
	p.modifiers()
	if p.eat("package") {
		f.pkg = p.dotted()
		p.want(";")
	} else {
		p.p = start
	}
	for p.at("import") {
		line := p.cur().line
		p.p++
		static := p.eat("static")
		name := p.dotted()
		star := false
		if p.eat(".") {
			p.want("*")
			star = true
		}
		p.want(";")
		last := lastDot(name)
		switch {
		case static && star:
			f.starStat = append(f.starStat, name)
		case static:
			f.statics[last] = name[:len(name)-len(last)-1]
			f.impLine[last] = line
		case star:
			f.starImp = append(f.starImp, name)
		default:
			f.imports[last] = name
			f.impLine[last] = line
		}
	}
	for p.cur().k != tEOF {
		if p.eat(";") {
			continue
		}
		m, a := p.modifiers()
		c := p.typeDecl(m, a)
		if c == nil {
			p.fail("expected a class")
		}
		f.classes = append(f.classes, c)
	}
}

func (p *parser) modifiers() (m mods, as []anno) {
	for {
		t := p.cur()
		if t.k == tOp && t.s == "@" && !p.atN(1, "interface") {
			p.p++
			from := p.p
			a := anno{name: lastDot(p.dotted())}
			if p.eat("(") {
				for !p.at(")") {
					a.args = append(a.args, p.annoArg())
					if !p.eat(",") {
						break
					}
				}
				p.want(")")
			}
			a.text = p.f.span(int32(from), int32(p.p))
			as = append(as, a)
			continue
		}
		if t.k == tIdent && t.s == "sealed" && p.t[p.p+1].k == tKey {
			p.j9(t.line, "sealed class")
			p.p++
			continue
		}
		if t.k == tIdent && t.s == "non" && p.atN(1, "-") && p.t[p.p+2].s == "sealed" {
			p.j9(t.line, "sealed class")
			p.p += 3
			continue
		}
		if t.k != tKey {
			return
		}
		switch t.s {
		case "static":
			m.static = true
		case "final":
			m.final = true
		case "public":
			m.public = true
		case "private":
			m.private = true
		case "protected":
			m.protected = true
		case "abstract":
			m.abstract = true
		case "volatile":
			m.volatile = true
		case "synchronized":
			if p.atN(1, "(") {
				return
			}
			m.sync = true
		case "native":
			m.native = true
		case "default":
			if p.atN(1, ":") || p.atN(1, "->") {
				return
			}
			m.def = true
		case "transient", "strictfp":
		default:
			return
		}
		p.p++
	}
}

// a value, {values}, name = value or name = {values}
func (p *parser) annoArg() *node {
	from := p.p
	if p.cur().k != tIdent || !p.atN(1, "=") {
		if p.at("@") {
			p.modifiers()
			return p.done(p.node(kEmpty, from))
		}
		return p.annoValue()
	}
	n := p.node(kName, from)
	n.s = p.ident()
	n.b = int32(p.p)
	p.p++
	v := p.annoValue()
	a := p.node(kAssign, from)
	a.op = "="
	return p.done(a, n, v)
}

func (p *parser) annoValue() *node {
	from := p.p
	if p.at("@") {
		p.modifiers()
		return p.done(p.node(kEmpty, from))
	}
	if !p.eat("{") {
		return p.ternary()
	}
	n := p.node(kArrayInit, from)
	for !p.at("}") {
		n.kids = append(n.kids, p.annoValue())
		if !p.eat(",") {
			break
		}
	}
	p.want("}")
	return p.done(n)
}

func (p *parser) typeParams() (out []string) {
	if !p.eat("<") {
		return nil
	}
	for {
		p.modifiers()
		out = append(out, p.ident())
		if p.eat("extends") {
			p.typ()
			for p.eat("&") {
				p.typ()
			}
		}
		if !p.eat(",") {
			break
		}
	}
	p.want(">")
	return
}

func (p *parser) typeDecl(m mods, a []anno) *class {
	c := &class{mods: m, annos: a, outer: p.cls, file: p.f, line: p.cur().line}
	switch {
	case p.eat("class"):
		c.kind = "class"
	case p.eat("interface"):
		c.kind = "interface"
	case p.eat("enum"):
		c.kind = "enum"
	case p.at("@") && p.atN(1, "interface"):
		p.p += 2
		c.kind = "annotation"
	case p.word("record") && p.t[p.p+1].k == tIdent && (p.atN(2, "(") || p.atN(2, "<")):
		p.j9(p.cur().line, "record")
		p.p++
		c.kind = "record"
	default:
		return nil
	}
	c.name = p.ident()
	c.typeParams = p.typeParams()
	if c.kind == "record" {
		p.want("(")
		for !p.at(")") {
			p.modifiers()
			t := p.typ()
			line := p.cur().line
			c.fields = append(c.fields, &field{name: p.ident(), t: t, class: c, line: line, mods: mods{final: true}})
			if !p.eat(",") {
				break
			}
		}
		p.want(")")
	}
	if p.eat("extends") {
		c.extends = p.typ()
		for p.eat(",") {
			c.impl = append(c.impl, p.typ())
		}
	}
	if p.eat("implements") {
		for {
			c.impl = append(c.impl, p.typ())
			if !p.eat(",") {
				break
			}
		}
	}
	if p.word("permits") {
		p.j9(p.cur().line, "sealed class")
		p.p++
		p.typ()
		for p.eat(",") {
			p.typ()
		}
	}
	p.classBody(c)
	return c
}

func (p *parser) classBody(c *class) {
	old := p.cls
	p.cls = c
	defer func() { p.cls = old }()
	p.want("{")
	if c.kind == "enum" {
		p.enumConsts(c)
	}
	for !p.at("}") {
		if p.cur().k == tEOF {
			p.fail("expected }")
		}
		if p.eat(";") {
			continue
		}
		start := p.p
		p.guard(func() { p.member(c) }, func() { p.cls = c; p.skipMember(start) })
	}
	p.want("}")
}

func (p *parser) enumConsts(c *class) {
	for !p.at(";") && !p.at("}") {
		_, a := p.modifiers()
		from := p.p
		line := p.cur().line
		name := p.ident()
		c.consts = append(c.consts, name)
		n := p.node(kNew, from)
		n.t = &typ{name: c.name, class: c}
		if p.at("(") {
			n.kids = p.args()
		}
		if p.at("{") {
			ac := &class{name: name, kind: "class", outer: c, extends: &typ{name: c.name}, file: p.f, line: line, anon: true}
			p.classBody(ac)
			n.class = ac
			c.inner = append(c.inner, ac)
		}
		p.done(n)
		c.fields = append(c.fields, &field{name: name, t: &typ{name: c.name}, init: n, mods: mods{static: true, final: true, public: true}, line: line, class: c, annos: a})
		if !p.eat(",") {
			break
		}
	}
	p.eat(";")
}

func (p *parser) skipMember(start int) {
	p.p = start
	depth := 0
	for p.cur().k != tEOF {
		t := p.next()
		if t.k != tOp {
			continue
		}
		switch t.s {
		case "{":
			depth++
		case "}":
			depth--
			if depth < 0 {
				p.p--
				return
			}
			if depth == 0 {
				return
			}
		case ";":
			if depth == 0 {
				return
			}
		}
	}
}

func (p *parser) member(c *class) {
	m, a := p.modifiers()
	if ic := p.typeDecl(m, a); ic != nil {
		c.inner = append(c.inner, ic)
		return
	}
	line := p.cur().line
	if p.at("{") {
		b := p.block()
		c.inits = append(c.inits, &method{name: "{}", mods: m, body: b, line: line, end: p.t[p.p-1].line, class: c})
		return
	}
	mt := &method{mods: m, annos: a, class: c, typeParams: p.typeParams(), line: p.cur().line}
	if p.word(c.name) && (p.atN(1, "(") || c.kind == "record" && p.atN(1, "{")) {
		p.p++
		mt.name = "<init>"
	} else {
		if p.eat("void") {
			mt.ret = &typ{name: "void"}
		} else {
			mt.ret = p.typ()
		}
		line = p.cur().line
		name := p.ident()
		if !p.at("(") {
			p.fields(c, m, a, mt.ret, name, line)
			return
		}
		mt.name = name
		mt.line = line
	}
	if p.at("(") {
		mt.params, mt.varargs = p.params()
	}
	if mt.ret != nil {
		mt.ret = p.dims(mt.ret)
	}
	if p.eat("throws") {
		for {
			mt.throws = append(mt.throws, p.typ().name)
			if !p.eat(",") {
				break
			}
		}
	}
	if p.eat("default") {
		p.annoValue()
	}
	c.methods = append(c.methods, mt)
	if c.kind == "interface" {
		mt.mods.public = true
	}
	if p.at("{") {
		if c.kind == "interface" && m.private {
			p.j9(line, "private interface method")
		}
		mt.body = p.block()
	} else {
		p.want(";")
	}
	mt.end = p.t[p.p-1].line
}

func (p *parser) fields(c *class, m mods, a []anno, t *typ, name string, line int32) {
	if c.kind == "interface" {
		m.static, m.final, m.public = true, true, true
	}
	for {
		f := &field{name: name, t: p.dims(t), mods: m, line: line, class: c, annos: a}
		if p.eat("=") {
			f.init = p.varInit()
		}
		c.fields = append(c.fields, f)
		if !p.eat(",") {
			break
		}
		line = p.cur().line
		name = p.ident()
	}
	p.want(";")
}

func (p *parser) dims(t *typ) *typ {
	n := 0
	for p.at("[") && p.atN(1, "]") {
		p.p += 2
		n++
	}
	if n == 0 {
		return t
	}
	c := *t
	c.dims += n
	return &c
}

func (p *parser) varInit() *node {
	if p.at("{") {
		return p.arrayInit()
	}
	return p.expr()
}

func (p *parser) params() (out []*node, varargs bool) {
	p.want("(")
	for !p.at(")") {
		p.modifiers()
		from := p.p
		t := p.typ()
		if p.eat("...") {
			varargs = true
			c := *t
			c.dims++
			t = &c
		}
		n := p.node(kVar, from)
		n.s = p.ident()
		n.t = p.dims(t)
		n.op = "param"
		out = append(out, p.done(n, nil))
		if !p.eat(",") {
			break
		}
	}
	p.want(")")
	return
}

var prims = map[string]bool{"int": true, "long": true, "short": true, "byte": true, "char": true, "float": true, "double": true, "boolean": true}

func (p *parser) typ() *typ {
	for p.at("@") {
		p.modifiers()
	}
	t := &typ{}
	c := p.cur()
	switch {
	case c.k == tKey && prims[c.s]:
		p.p++
		t.name, t.full = c.s, c.s
	case c.k == tOp && c.s == "?":
		p.p++
		t.name = "?"
		if p.eat("extends") || p.eat("super") {
			return p.typ()
		}
		return t
	case c.k == tIdent:
		p.named(t)
	default:
		p.fail("expected a type")
	}
	return p.dims(t)
}

func (p *parser) named(t *typ) {
	for {
		s := p.ident()
		t.name = s
		if t.full != "" {
			t.full += "."
		}
		t.full += s
		if p.at("<") {
			t.args = p.typeArgs()
		}
		if p.at(".") && (p.t[p.p+1].k == tIdent || p.atN(1, "@")) {
			p.p++
			p.modifiers()
			continue
		}
		return
	}
}

func (p *parser) typeArgs() (out []*typ) {
	p.want("<")
	out = []*typ{}
	for !p.at(">") {
		out = append(out, p.typ())
		if !p.eat(",") {
			break
		}
	}
	p.want(">")
	return
}

// a type followed by something ok() likes, else rewind
func (p *parser) tryType(ok func() bool) (t *typ) {
	start, nerr := p.p, len(p.f.java9)
	defer func() {
		if r := recover(); r != nil {
			if _, is := r.(syntaxError); !is {
				panic(r)
			}
			p.p = start
			p.f.java9 = p.f.java9[:nerr]
			t = nil
		}
	}()
	t = p.typ()
	if !ok() {
		p.p = start
		return nil
	}
	return t
}

func (p *parser) block() *node {
	from := p.p
	p.want("{")
	var kids []*node
	for !p.at("}") {
		if p.cur().k == tEOF {
			p.fail("expected }")
		}
		kids = append(kids, p.stmt())
	}
	p.want("}")
	return p.done(p.node(kBlock, from), kids...)
}

// quick look before the panicking tryType: "name name", "name<", "name[", "name.name"
func (p *parser) isLocalDecl() *typ {
	c := p.cur()
	if c.k == tIdent {
		n := &p.t[p.p+1]
		if n.k != tIdent && !(n.k == tOp && (n.s == "<" || n.s == "." || n.s == "[" && p.atN(2, "]"))) {
			return nil
		}
		if n.s == "." && n.k == tOp && !p.dottedDecl() {
			return nil
		}
	} else if !(c.k == tKey && prims[c.s]) {
		return nil
	}
	return p.tryType(func() bool {
		return p.cur().k == tIdent && (p.atN(1, "=") || p.atN(1, ";") || p.atN(1, ",") || p.atN(1, ":") || p.atN(1, "[") || p.atN(1, ")"))
	})
}

func (p *parser) dottedDecl() bool {
	i := p.p
	for p.t[i].k == tIdent && p.t[i+1].k == tOp && p.t[i+1].s == "." {
		i += 2
	}
	n := &p.t[i+1]
	return p.t[i].k == tIdent && (n.k == tIdent || n.k == tOp && (n.s == "<" || n.s == "["))
}

func (p *parser) localRest(from int, t *typ) *node {
	n := p.node(kLocal, from)
	if t.name == "var" && t.dims == 0 {
		p.j9(p.t[from].line, "var")
	}
	for {
		v := p.node(kVar, p.p)
		v.s = p.ident()
		v.t = p.dims(t)
		var init *node
		if p.eat("=") {
			init = p.varInit()
		}
		n.kids = append(n.kids, p.done(v, init))
		if !p.eat(",") {
			break
		}
	}
	return p.done(n)
}

func (p *parser) parenExpr() *node {
	p.want("(")
	e := p.expr()
	p.want(")")
	return e
}

func (p *parser) localClass(n *node, m mods, a []anno) *node {
	lc := p.typeDecl(m, a)
	if lc == nil {
		return nil
	}
	lc.local = true
	n.k = kLocalClass
	n.class = lc
	p.cls.inner = append(p.cls.inner, lc)
	return p.done(n)
}

func (p *parser) stmt() *node {
	from := p.p
	c := p.cur()
	n := p.node(kEmpty, from)
	if c.k == tOp {
		switch c.s {
		case "{":
			return p.block()
		case ";":
			p.p++
			return p.done(n)
		}
	}
	if c.k == tKey {
		if s := p.keyStmt(n, c, from); s != nil {
			return s
		}
	}
	if c.k == tOp && c.s == "@" {
		m, a := p.modifiers()
		if lc := p.localClass(n, m, a); lc != nil {
			return lc
		}
		l := p.localRest(from, p.typ())
		p.want(";")
		return p.done(l)
	}
	if c.k == tIdent {
		if p.atN(1, ":") {
			p.p += 2
			n.k = kLabeled
			n.s = c.s
			return p.done(n, p.stmt())
		}
		if c.s == "yield" && p.t[p.p+1].k != tOp {
			p.j9(c.line, "yield")
			p.p++
			n.k = kReturn
			n.op = "yield"
			e := p.expr()
			p.want(";")
			return p.done(n, e)
		}
		if c.s == "record" && p.t[p.p+1].k == tIdent && p.atN(2, "(") {
			return p.localClass(n, mods{}, nil)
		}
	}
	if t := p.isLocalDecl(); t != nil {
		l := p.localRest(from, t)
		p.want(";")
		return p.done(l)
	}
	n.k = kExpr
	e := p.expr()
	p.want(";")
	return p.done(n, e)
}

func (p *parser) keyStmt(n *node, c *tok, from int) *node {
	switch c.s {
	case "if":
		p.p++
		n.k = kIf
		cond := p.parenExpr()
		th := p.stmt()
		var el *node
		if p.eat("else") {
			el = p.stmt()
		}
		return p.done(n, cond, th, el)
	case "while":
		p.p++
		n.k = kWhile
		cond := p.parenExpr()
		return p.done(n, cond, p.stmt())
	case "do":
		p.p++
		n.k = kDo
		b := p.stmt()
		p.want("while")
		cond := p.parenExpr()
		p.want(";")
		return p.done(n, cond, b)
	case "for":
		return p.forStmt(n)
	case "return":
		p.p++
		n.k = kReturn
		var e *node
		if !p.at(";") {
			e = p.expr()
		}
		p.want(";")
		return p.done(n, e)
	case "throw":
		p.p++
		n.k = kThrow
		e := p.expr()
		p.want(";")
		return p.done(n, e)
	case "break", "continue":
		p.p++
		n.k = kBreak
		if c.s == "continue" {
			n.k = kContinue
		}
		if p.cur().k == tIdent {
			n.s = p.ident()
		}
		p.want(";")
		return p.done(n)
	case "assert":
		p.p++
		n.k = kAssert
		e := p.expr()
		var m *node
		if p.eat(":") {
			m = p.expr()
		}
		p.want(";")
		return p.done(n, e, m)
	case "try":
		return p.tryStmt(n)
	case "switch":
		s := p.switchRest()
		p.eat(";")
		return s
	case "synchronized":
		p.p++
		n.k = kSync
		e := p.parenExpr()
		return p.done(n, e, p.block())
	case "final", "abstract", "class", "static", "enum", "interface":
		m, a := p.modifiers()
		if lc := p.localClass(n, m, a); lc != nil {
			return lc
		}
		l := p.localRest(from, p.typ())
		p.want(";")
		return p.done(l)
	}
	return nil
}

func (p *parser) forStmt(n *node) *node {
	p.p++
	p.want("(")
	n.k = kFor
	var init *node
	if !p.at(";") {
		from := p.p
		p.modifiers()
		if t := p.isLocalDecl(); t != nil {
			if p.atN(1, ":") {
				if t.name == "var" {
					p.j9(p.t[from].line, "var")
				}
				v := p.node(kVar, from)
				v.s = p.ident()
				v.t = t
				v.op = "each"
				p.done(v, nil)
				p.want(":")
				e := p.expr()
				p.want(")")
				n.k = kForEach
				return p.done(n, v, e, p.stmt())
			}
			init = p.localRest(from, t)
		} else {
			init = p.exprList(";")
		}
	}
	p.want(";")
	var cond, upd *node
	if !p.at(";") {
		cond = p.expr()
	}
	p.want(";")
	if !p.at(")") {
		upd = p.exprList(")")
	}
	p.want(")")
	return p.done(n, init, cond, upd, p.stmt())
}

func (p *parser) exprList(end string) *node {
	n := p.node(kList, p.p)
	for !p.at(end) {
		n.kids = append(n.kids, p.expr())
		if !p.eat(",") {
			break
		}
	}
	return p.done(n)
}

func (p *parser) tryStmt(n *node) *node {
	p.p++
	n.k = kTry
	res := p.node(kList, p.p)
	if p.eat("(") {
		for !p.at(")") {
			from := p.p
			p.modifiers()
			if t := p.isLocalDecl(); t != nil {
				res.kids = append(res.kids, p.localRest(from, t))
			} else {
				p.j9(p.cur().line, "try on an existing variable")
				res.kids = append(res.kids, p.expr())
			}
			if !p.eat(";") {
				break
			}
		}
		p.want(")")
	}
	p.done(res)
	p.done(n, res, p.block())
	for p.at("catch") {
		c := p.node(kCatch, p.p)
		p.p++
		p.want("(")
		p.modifiers()
		v := p.node(kVar, p.p)
		v.t = p.typ()
		v.op = "catch"
		for p.eat("|") {
			o := p.typ()
			v.op += "|" + o.name
		}
		v.s = p.ident()
		p.done(v, nil)
		p.want(")")
		p.done(c, v, p.block())
		p.done(n, c)
	}
	if p.eat("finally") {
		b := p.block()
		b.op = "finally"
		p.done(n, b)
	}
	return n
}

func (p *parser) switchRest() *node {
	n := p.node(kSwitch, p.p)
	p.want("switch")
	n.kids = []*node{p.parenExpr()}
	p.want("{")
	for !p.at("}") {
		c := p.node(kCase, p.p)
		labels := p.node(kList, p.p)
		if p.eat("default") {
			c.op = "default"
		} else {
			p.want("case")
			for {
				labels.kids = append(labels.kids, p.ternary())
				if !p.eat(",") {
					break
				}
				p.j9(c.line, "several labels in one case")
			}
		}
		c.kids = []*node{p.done(labels)}
		if p.at("->") {
			p.j9(c.line, "switch arrow")
			p.p++
			if p.at("{") || p.at("throw") {
				c.kids = append(c.kids, p.stmt())
			} else {
				e := p.node(kExpr, p.p)
				x := p.expr()
				p.want(";")
				c.kids = append(c.kids, p.done(e, x))
			}
		} else {
			p.want(":")
			for !p.at("case") && !p.at("default") && !p.at("}") {
				if p.cur().k == tEOF {
					p.fail("expected }")
				}
				c.kids = append(c.kids, p.stmt())
			}
		}
		n.kids = append(n.kids, p.done(c))
	}
	p.want("}")
	return p.done(n)
}
