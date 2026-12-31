package review

import "strings"

func (p *parser) args() []*node {
	p.want("(")
	var out []*node
	for !p.at(")") {
		out = append(out, p.expr())
		if !p.eat(",") {
			break
		}
	}
	p.want(")")
	return out
}

func (p *parser) arrayInit() *node {
	n := p.node(kArrayInit, p.p)
	p.want("{")
	for !p.at("}") {
		n.kids = append(n.kids, p.varInit())
		if !p.eat(",") {
			break
		}
	}
	p.want("}")
	return p.done(n)
}

func isAssignOp(s string) bool {
	switch s {
	case "=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "<<=":
		return true
	}
	return false
}

func (p *parser) isLambda() bool {
	c := p.cur()
	if c.k == tIdent {
		return p.atN(1, "->")
	}
	if !p.at("(") {
		return false
	}
	n := &p.t[p.p+1]
	if n.k != tIdent && !(n.k == tOp && (n.s == ")" || n.s == "@")) && n.k != tKey {
		return false
	}
	depth := 0
	for i := p.p; i < len(p.t); i++ {
		t := &p.t[i]
		if t.k == tEOF {
			return false
		}
		if t.k != tOp {
			continue
		}
		switch t.s {
		case "(":
			depth++
		case ")":
			depth--
			if depth == 0 {
				return p.t[i+1].k == tOp && p.t[i+1].s == "->"
			}
		case "{", ";", "}":
			return false
		}
	}
	return false
}

func (p *parser) lambda() *node {
	n := p.node(kLambda, p.p)
	bare := func() {
		v := p.node(kVar, p.p)
		v.s = p.ident()
		v.op = "param"
		n.kids = append(n.kids, p.done(v, nil))
	}
	if p.cur().k == tIdent {
		bare()
	} else if p.t[p.p+1].k == tIdent && (p.atN(2, ",") || p.atN(2, ")")) {
		p.p++
		for {
			bare()
			if !p.eat(",") {
				break
			}
		}
		p.want(")")
	} else {
		ps, _ := p.params()
		n.kids = append(n.kids, ps...)
	}
	p.want("->")
	if p.at("{") {
		return p.done(n, p.block())
	}
	return p.done(n, p.expr())
}

func (p *parser) expr() *node {
	if p.isLambda() {
		return p.lambda()
	}
	from := p.p
	l := p.ternary()
	c := p.cur()
	if c.k != tOp {
		return l
	}
	op := ""
	if isAssignOp(c.s) {
		op = c.s
		p.p++
	} else if c.s == ">" {
		i := 1
		for p.adj(i-1, ">") {
			i++
		}
		if i > 1 && p.adj(i-1, "=") {
			op = strings.Repeat(">", i) + "="
			p.p += i + 1
		}
	}
	if op == "" {
		return l
	}
	r := p.expr()
	n := p.node(kAssign, from)
	n.op = op
	return p.done(n, l, r)
}

// token p+i is directly followed by s, no space
func (p *parser) adj(i int, s string) bool {
	if p.p+i+1 >= len(p.t) {
		return false
	}
	a, b := &p.t[p.p+i], &p.t[p.p+i+1]
	return b.k == tOp && b.s == s && int(a.off)+len(a.s) == int(b.off)
}

func (p *parser) ternary() *node {
	from := p.p
	c := p.binary(0)
	if !p.eat("?") {
		return c
	}
	arm := func() *node {
		if p.isLambda() {
			return p.lambda()
		}
		return p.ternary()
	}
	a := p.expr()
	p.want(":")
	b := arm()
	return p.done(p.node(kCond, from), c, a, b)
}

func prec(op string) int {
	switch op {
	case "||":
		return 1
	case "&&":
		return 2
	case "|":
		return 3
	case "^":
		return 4
	case "&":
		return 5
	case "==", "!=":
		return 6
	case "<", ">", "<=", ">=":
		return 7
	case "<<", ">>", ">>>":
		return 8
	case "+", "-":
		return 9
	case "*", "/", "%":
		return 10
	}
	return 0
}

func (p *parser) binOp() (string, int) {
	c := p.cur()
	if c.k != tOp {
		return "", 0
	}
	if c.s != ">" {
		return c.s, 1
	}
	i := 1
	for i < 3 && p.adj(i-1, ">") {
		i++
	}
	if p.adj(i-1, "=") {
		if i == 1 {
			return ">=", 2
		}
		return "", 0
	}
	return ">>>"[:i], i
}

func (p *parser) binary(min int) *node {
	from := p.p
	l := p.unary()
	for {
		if p.at("instanceof") {
			if min > 7 {
				return l
			}
			p.p++
			line := p.cur().line
			p.eat("final")
			t := p.typ()
			n := p.node(kInstanceOf, from)
			n.t = t
			if p.cur().k == tIdent {
				n.s = p.ident()
				p.j9(line, "instanceof pattern")
			}
			l = p.done(n, l)
			continue
		}
		op, width := p.binOp()
		pr := prec(op)
		if pr == 0 || pr <= min {
			return l
		}
		p.p += width
		r := p.binary(pr)
		n := p.node(kBinary, from)
		n.op = op
		l = p.done(n, l, r)
	}
}

func (p *parser) unary() *node {
	from := p.p
	c := p.cur()
	if c.k == tOp {
		switch c.s {
		case "+", "-", "!", "~", "++", "--":
			p.p++
			x := p.unary()
			n := p.node(kUnary, from)
			n.op = c.s
			return p.done(n, x)
		case "(":
			if t := p.castType(); t != nil {
				var x *node
				if p.isLambda() {
					x = p.lambda()
				} else {
					x = p.unary()
				}
				n := p.node(kCast, from)
				n.t = t
				return p.done(n, x)
			}
		}
	}
	return p.postfix(p.primary(), from)
}

func (p *parser) castType() *typ {
	start := p.p
	c := &p.t[p.p+1]
	prim := c.k == tKey && prims[c.s]
	if !prim && c.k != tIdent {
		return nil
	}
	//(a + b), (x.y()), ...: not a type, skip the panicking path
	if !prim {
		n := &p.t[p.p+2]
		if n.k != tOp || !(n.s == ")" || n.s == "." || n.s == "<" || n.s == "[" || n.s == "&") {
			return nil
		}
	}
	p.p++
	t := p.tryType(func() bool {
		for p.eat("&") {
			p.typ()
		}
		if !p.eat(")") {
			return false
		}
		if prim {
			return true
		}
		c := p.cur()
		switch c.k {
		case tOp:
			return c.s == "(" || c.s == "!" || c.s == "~"
		case tKey:
			return c.s != "instanceof"
		case tEOF:
			return false
		}
		return true
	})
	if t == nil {
		p.p = start
	}
	return t
}

func (p *parser) primary() *node {
	from := p.p
	c := p.cur()
	lit := func(op string) *node {
		p.p++
		n := p.node(kLit, from)
		n.op, n.s = op, c.s
		return n
	}
	switch c.k {
	case tInt:
		return lit("int")
	case tLong:
		return lit("long")
	case tFloat:
		return lit("float")
	case tDouble:
		return lit("double")
	case tChar:
		return lit("char")
	case tString:
		return lit("string")
	case tText:
		p.j9(c.line, "text block")
		return lit("string")
	case tIdent:
		//Type[]::new, Type<..>::new, Type[].class
		if p.atN(1, "<") && p.t[p.p+2].k != tInt && p.t[p.p+2].k != tDouble || p.atN(1, "[") && p.atN(2, "]") || p.atN(1, ".") && p.dottedArray() {
			t := p.tryType(func() bool { return p.at("::") || p.at(".") && p.atN(1, "class") })
			if t != nil {
				n := p.node(kName, from)
				n.s, n.t = t.name, t
				return n
			}
		}
		p.p++
		if p.at("(") {
			n := p.node(kCall, from)
			n.s = c.s
			n.kids = append([]*node{nil}, p.args()...)
			return p.done(n)
		}
		n := p.node(kName, from)
		n.s = c.s
		return n
	case tOp:
		if c.s == "(" {
			p.p++
			e := p.expr()
			p.want(")")
			e.parens = true
			return e
		}
	case tKey:
		return p.keyExpr(c, from, lit)
	}
	p.fail("expected an expression")
	return nil
}

// Map.Entry[].class
func (p *parser) dottedArray() bool {
	i := p.p
	for p.t[i].k == tIdent && p.t[i+1].k == tOp && p.t[i+1].s == "." {
		i += 2
	}
	return p.t[i].k == tIdent && p.t[i+1].k == tOp && p.t[i+1].s == "[" && p.t[i+2].k == tOp && p.t[i+2].s == "]"
}

func (p *parser) keyExpr(c *tok, from int, lit func(string) *node) *node {
	switch c.s {
	case "true", "false":
		return lit("bool")
	case "null":
		return lit("null")
	case "this", "super":
		p.p++
		if p.at("(") {
			n := p.node(kCall, from)
			n.s = c.s
			n.kids = append([]*node{nil}, p.args()...)
			return p.done(n)
		}
		if c.s == "super" {
			return p.node(kSuper, from)
		}
		return p.node(kThis, from)
	case "new":
		return p.newExpr()
	case "switch":
		p.j9(c.line, "switch expression")
		return p.switchRest()
	}
	if prims[c.s] || c.s == "void" {
		t := &typ{name: "void"}
		if c.s == "void" {
			p.p++
		} else {
			t = p.typ()
		}
		n := p.node(kName, from)
		n.s, n.t = t.name, t
		return n
	}
	p.fail("expected an expression")
	return nil
}

func (p *parser) newExpr() *node {
	from := p.p
	p.want("new")
	t := &typ{}
	c := p.cur()
	if c.k == tKey && prims[c.s] {
		p.p++
		t.name, t.full = c.s, c.s
	} else {
		p.named(t)
	}
	if p.at("[") {
		n := p.node(kNewArray, from)
		for p.eat("[") {
			t.dims++
			if !p.at("]") {
				n.kids = append(n.kids, p.expr())
			}
			p.want("]")
		}
		n.t = t
		if p.at("{") {
			n.kids = append(n.kids, p.arrayInit())
		}
		return p.done(n)
	}
	n := p.node(kNew, from)
	n.t = t
	n.kids = p.args()
	if p.at("{") {
		if t.args != nil && len(t.args) == 0 {
			p.j9(n.line, "<> on an anonymous class")
		}
		ac := &class{kind: "class", outer: p.cls, extends: t, file: p.f, line: n.line, anon: true}
		p.classBody(ac)
		n.class = ac
		p.cls.inner = append(p.cls.inner, ac)
	}
	return p.done(n)
}

func (p *parser) postfix(n *node, from int) *node {
	wrap := func(k kind, s string, line int32, kids ...*node) {
		x := p.node(k, from)
		x.s = s
		x.line = line
		x.kids = kids
		n = x
	}
	for {
		c := p.cur()
		if c.k != tOp {
			return n
		}
		switch c.s {
		case ".":
			p.p++
			if p.at("<") {
				p.typeArgs()
			}
			line := p.cur().line
			switch {
			case p.eat("class"):
				wrap(kClassLit, "", line, n)
			case p.at("new"):
				n = p.newExpr()
			case p.eat("this"):
				wrap(kThis, n.s, line)
			case p.at("super") && p.atN(1, "("):
				//outer.super(...)
				p.p++
				wrap(kCall, "super", line, append([]*node{nil}, p.args()...)...)
				n.b = int32(p.p)
			case p.eat("super"):
				wrap(kSuper, n.s, line)
			default:
				s := p.ident()
				if p.at("(") {
					wrap(kCall, s, line, append([]*node{n}, p.args()...)...)
					n.b = int32(p.p)
				} else {
					wrap(kField, s, line, n)
				}
			}
		case "[":
			p.p++
			i := p.expr()
			p.want("]")
			wrap(kIndex, "", c.line, n, i)
		case "++", "--":
			p.p++
			wrap(kPostfix, "", c.line, n)
			n.op = c.s
		case "::":
			p.p++
			s := "new"
			if !p.eat("new") {
				s = p.ident()
			}
			wrap(kMethodRef, s, c.line, n)
		default:
			return n
		}
	}
}
