package review

import "strings"

type kind uint8

const (
	kNone kind = iota
	//expressions
	kName
	kField //kids[0].s
	kCall  //kids[0] receiver or nil, kids[1:] args
	kNew   //args; class = anonymous body
	kNewArray
	kArrayInit
	kIndex
	kUnary
	kPostfix
	kBinary
	kAssign
	kCond
	kCast
	kInstanceOf
	kLambda //params (kVar), then the body
	kMethodRef
	kLit
	kThis
	kSuper
	kClassLit
	//statements
	kBlock
	kLocal //kids = kVar
	kVar   //s name, t type, kids[0] init or nil
	kExpr
	kIf //cond, then, else
	kFor
	kForEach
	kWhile
	kDo //cond, body
	kReturn
	kThrow
	kBreak
	kContinue
	kTry   //resources, body, catches..., finally (op "finally")
	kCatch //kVar, block
	kSwitch
	kCase
	kSync
	kLocalClass
	kLabeled
	kEmpty
	kAssert
	kList
)

type node struct {
	k      kind
	parens bool
	line   int32
	a, b   int32 //tokens [a, b)
	op, s  string
	t      *typ
	kids   []*node
	class  *class
	typ    *typ //what the expression is (types.go)
	ref    any  //*node (kVar), *field, *method, *class
}

type typ struct {
	name  string //simple name
	full  string
	args  []*typ
	dims  int
	class *class
}

func (t *typ) String() string {
	if t == nil {
		return "?"
	}
	return t.name + strings.Repeat("[]", t.dims)
}

type class struct {
	name, kind string
	outer      *class
	extends    *typ
	impl       []*typ
	mods       mods
	annos      []anno
	fields     []*field
	methods    []*method
	inits      []*method //initializer blocks
	inner      []*class
	consts     []string
	file       *file
	line       int32
	anon       bool
	local      bool
	typeParams []string

	super    *class
	fieldIdx map[string]*field
	methIdx  map[string][]*method
}

type mods struct {
	static, final, public, private, protected, abstract, volatile, sync, def, native bool
}

type anno struct {
	name string
	text string
	args []*node
}

type field struct {
	name  string
	t     *typ
	init  *node
	mods  mods
	line  int32
	class *class
	annos []anno

	reads, writes int32
	compound      int32
	steps         int32 //++ and --
	writers       []*method
	readers       []*method
	values        []*node //everything stored in it
	nullable      bool    //a boxed field set to null somewhere
	nan           bool    //starts as, or is set to, NaN
}

type method struct {
	name       string
	params     []*node
	varargs    bool
	ret        *typ
	mods       mods
	annos      []anno
	body       *node
	line, end  int32
	class      *class
	throws     []string
	typeParams []string

	lambda    *node  //the lambda this body came from
	root      string //why it starts a loop or a thread
	calls     []callSite
	uses      int32
	hot       bool   //runs every loop
	hotFrom   string //the root it's reached from
	every     bool   //on every one, no condition in between
	match     bool   //in a match OpMode's loop
	matchFrom string
	off       bool //runs on another thread
	offFrom   string
}

type callSite struct {
	n    *node
	to   *method
	once bool //behind a condition that turns itself off, or an event
	cond bool //behind any condition
}

type file struct {
	path     string //repo relative
	src      string
	lines    []string
	toks     []tok
	comments map[int32]string
	pkg      string
	imports  map[string]string //simple -> full
	impLine  map[string]int32
	statics  map[string]string //member -> class full
	starImp  []string
	starStat []string
	classes  []*class
	errs     []parseErr
	java9    []parseErr
}

type parseErr struct {
	line int32
	msg  string
}

func (c *class) has(name string) bool {
	for _, a := range c.annos {
		if a.name == name {
			return true
		}
	}
	return false
}

func (c *class) top() *class {
	for c.outer != nil {
		c = c.outer
	}
	return c
}

func (c *class) full() string {
	n := c.name
	if n == "" {
		n = "(anonymous)"
	}
	if c.outer != nil {
		return c.outer.full() + "." + n
	}
	return n
}

func (m *method) id() string {
	if m == nil {
		return ""
	}
	return m.class.full() + "." + m.name
}

func (n *node) kid(i int) *node {
	if n == nil || i >= len(n.kids) {
		return nil
	}
	return n.kids[i]
}

func walk(n *node, f func(*node) bool) {
	if n == nil || !f(n) {
		return
	}
	for _, k := range n.kids {
		walk(k, f)
	}
}

func (f *file) text(n *node) string {
	if n == nil {
		return ""
	}
	return f.span(n.a, n.b)
}

func (f *file) span(a, b int32) string {
	if a >= b || int(b) > len(f.toks) {
		return ""
	}
	var sb strings.Builder
	for i := a; i < b; i++ {
		t := f.toks[i]
		if i > a {
			p := f.toks[i-1]
			if int(p.off)+len(p.s) < int(t.off) {
				sb.WriteByte(' ')
			}
		}
		sb.WriteString(t.s)
	}
	return sb.String()
}
