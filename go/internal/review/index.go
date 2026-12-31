package review

import "strings"

type index struct {
	files   []*file
	simple  map[string][]*class
	classes []*class
	methods []*method //every body, lambdas included, in file order
	parent  map[*method]*method
	kidsOf  map[*method][]*method
	broken  bool //some file didn't parse: no claims about what's missing
}

var (
	tInt32   = &typ{name: "int"}
	tInt64   = &typ{name: "long"}
	tFloat32 = &typ{name: "float"}
	tFloat64 = &typ{name: "double"}
	tBool    = &typ{name: "boolean"}
	tCharT   = &typ{name: "char"}
	tStr     = &typ{name: "String"}
	tNull    = &typ{name: "null"}
)

func buildIndex(files []*file) *index {
	x := &index{files: files, simple: map[string][]*class{}, parent: map[*method]*method{}}
	var add func(c *class)
	add = func(c *class) {
		x.classes = append(x.classes, c)
		if c.name != "" && !(c.anon) {
			x.simple[c.name] = append(x.simple[c.name], c)
		}
		c.fieldIdx = make(map[string]*field, len(c.fields))
		for _, f := range c.fields {
			c.fieldIdx[f.name] = f
		}
		c.methIdx = make(map[string][]*method, len(c.methods))
		for _, m := range c.methods {
			c.methIdx[m.name] = append(c.methIdx[m.name], m)
		}
		for _, i := range c.inner {
			add(i)
		}
	}
	for _, f := range files {
		if len(f.errs) > 0 {
			x.broken = true
		}
		for _, c := range f.classes {
			add(c)
		}
	}
	for _, c := range x.classes {
		if c.extends != nil && c.kind != "interface" {
			from := c
			if c.outer != nil {
				from = c.outer
			}
			c.super = x.lookupClass(c.extends, from, c.file)
			if c.super == c {
				c.super = nil
			}
		}
	}
	return x
}

func (x *index) lookupClass(t *typ, in *class, f *file) *class {
	if t == nil || t.name == "" || prims[t.name] {
		return nil
	}
	if t.class != nil {
		return t.class
	}
	seen := 0
	if strings.Contains(t.full, ".") {
		in = nil //written out: what's in scope doesn't matter
	}
	for c := in; c != nil && seen < 50; c = c.outer {
		for s := c; s != nil && seen < 50; s = s.super {
			seen++
			if s == c && s.name == t.name && !s.anon { //a super class's own name isn't inherited
				return s
			}
			for _, i := range s.inner {
				if i.name == t.name && !i.anon {
					return i
				}
			}
		}
	}
	cands := x.simple[t.name]
	if len(cands) == 0 {
		return nil
	}
	//Outer.Inner written out
	if i := strings.LastIndexByte(t.full, '.'); i > 0 {
		outer := lastDot(t.full[:i])
		for _, c := range cands {
			if c.outer != nil && c.outer.name == outer {
				return c
			}
			if c.outer == nil && c.file.pkg == t.full[:i] {
				return c
			}
		}
		return nil
	}
	if full, ok := f.imports[t.name]; ok {
		for _, c := range cands {
			if c.outer == nil && full == c.file.pkg+"."+c.name || c.outer != nil && strings.HasSuffix(full, "."+c.outer.name+"."+c.name) {
				return c
			}
		}
		return nil //somebody else's class with our name
	}
	for _, c := range cands {
		if c.outer == nil && c.file.pkg == f.pkg {
			return c
		}
	}
	for _, s := range f.starImp {
		for _, c := range cands {
			if c.outer == nil && c.file.pkg == s {
				return c
			}
		}
	}
	return nil
}

func (x *index) classOf(t *typ, c *class) *class {
	if t == nil || t.dims > 0 {
		return nil
	}
	if t.class == nil {
		k := x.lookupClass(t, c, c.file)
		return k
	}
	return t.class
}

func (x *index) ifaces(c *class) (out []*class) {
	from := c
	if c.outer != nil {
		from = c.outer
	}
	for _, t := range c.impl {
		if k := x.lookupClass(t, from, c.file); k != nil && k != c {
			out = append(out, k)
		}
	}
	if c.kind == "interface" && c.extends != nil {
		if k := x.lookupClass(c.extends, from, c.file); k != nil && k != c {
			out = append(out, k)
		}
	}
	return
}

func (x *index) findField(c *class, name string) *field {
	for n := 0; c != nil && n < 20; n++ {
		if f := c.fieldIdx[name]; f != nil {
			return f
		}
		for _, i := range x.ifaces(c) {
			if f := x.findField(i, name); f != nil {
				return f
			}
		}
		c = c.super
	}
	return nil
}

func (x *index) findMethods(c *class, name string) (out []*method) {
	for n := 0; c != nil && n < 20; n++ {
		out = append(out, c.methIdx[name]...)
		for _, i := range x.ifaces(c) {
			out = append(out, x.findMethods(i, name)...)
		}
		c = c.super
	}
	return
}

// everything it extends is ours, so a missing member is really missing
func (x *index) known(c *class) bool {
	for n := 0; c != nil && n < 20; n++ {
		if c.anon || c.kind == "enum" || c.kind == "annotation" || c.kind == "record" || len(c.typeParams) > 0 {
			return false
		}
		if c.extends != nil && c.super == nil {
			return false
		}
		if len(x.ifaces(c)) < len(c.impl) {
			return false
		}
		c = c.super
	}
	return true
}

func (x *index) isA(c *class, name string) bool {
	for n := 0; c != nil && n < 20; n++ {
		if c.name == name || c.extends != nil && c.extends.name == name {
			return true
		}
		for _, t := range c.impl {
			if t.name == name {
				return true
			}
		}
		c = c.super
	}
	return false
}

func (x *index) isOpMode(c *class) bool {
	return x.isA(c, "OpMode") || x.isA(c, "LinearOpMode") || x.isA(c, "NextOpMode") || x.isA(c, "TuningOpMode")
}
