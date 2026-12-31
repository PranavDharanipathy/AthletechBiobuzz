package jrt

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// a class literal: the translator lists the fields of the few classes the code looks into
type Class struct {
	name   string
	fields func() []*Field
}

func NewClass(name string, fields func() []*Field) *Class {
	if fields != nil {
		fields = sync.OnceValue(fields)
	}
	return &Class{name, fields}
}

func (c *Class) GetName() string { return c.name }
func (c *Class) GetSimpleName() string {
	return c.name[strings.LastIndexAny(c.name, ".$")+1:]
}
func (c *Class) ToString() string { return "class " + c.name }

func (c *Class) list() []*Field {
	if c.fields == nil {
		panic(NewError_String("jrt.Class " + c.name + " was made without its fields"))
	}
	return c.fields()
}

func (c *Class) GetFields() []*Field {
	var out []*Field
	for _, f := range c.list() {
		if !f.private {
			out = append(out, f)
		}
	}
	return out
}

func (c *Class) GetDeclaredFields() []*Field { return append([]*Field{}, c.list()...) }

func (c *Class) GetDeclaredField(name string) *Field {
	nn(name)
	for _, f := range c.list() {
		if f.name == name {
			return f.in(c)
		}
	}
	panic(NewNoSuchFieldException_String(name))
}

type Field struct {
	name, typ string
	get       func(o any) any
	set       func(o, v any) //nil: final
	private   bool
	class     *Class
}

func NewField(name, typ string, get func(o any) any, set func(o, v any)) *Field {
	return &Field{name: name, typ: typ, get: get, set: set}
}

func NewPrivateField(name, typ string, get func(o any) any, set func(o, v any)) *Field {
	return &Field{name: name, typ: typ, get: get, set: set, private: true}
}

func (f *Field) in(c *Class) *Field {
	g := *f
	g.class = c
	return &g
}

func (f *Field) GetName() string { return f.name }
func (f *Field) GetType() string { return f.typ }

func (f *Field) Get(o any) any { return Obj(f.get(o)) }

func (f *Field) GetDouble(o any) float64 { return Number_doubleValue(f.get(o)) }

func (f *Field) label() string {
	if f.class == nil {
		return f.name
	}
	return f.class.name + "." + f.name
}

func (f *Field) Set(o, v any) {
	if f.set == nil {
		panic(NewIllegalAccessException_String("Can not set final " + f.typ + " field " + f.label() + " to " + ClassName(Obj(v))))
	}
	f.set(o, Obj(v))
}

func (f *Field) SetDouble(o any, v float64) {
	if f.typ != "double" && f.typ != "Double" {
		panic(NewIllegalArgumentException_String("Can not set " + f.typ + " field " + f.label() + " to (double)" + Double_toString(v)))
	}
	f.Set(o, v)
}

type URL struct{ path string }

func (u *URL) ToString() string {
	p := filepath.ToSlash(u.path)
	if onWindows {
		p = "/" + p
	}
	return "file:" + p
}

func (u *URL) GetPath() string { return u.path }

// where resources live, under the Sim folder. The current folder may be Sim, the repo root or anything inside
var ResourceFolders = []string{"../go/simtest/testdata"}

func (c *Class) GetResource(name string) *URL {
	nn(name)
	if !strings.HasPrefix(name, "/") {
		if i := strings.LastIndexByte(c.name, '.'); i >= 0 {
			name = "/" + strings.ReplaceAll(c.name[:i], ".", "/") + "/" + name
		}
	}
	sim := simFolder()
	if sim == "" {
		return nil
	}
	for _, r := range ResourceFolders {
		p := filepath.Join(sim, filepath.FromSlash(r), filepath.FromSlash(name))
		if _, err := os.Stat(p); err == nil {
			return &URL{p}
		}
	}
	return nil
}

func (c *Class) GetResourceAsStream(name string) InputStream {
	u := c.GetResource(name)
	if u == nil {
		return nil
	}
	return NewFileInputStream(NewFile_String(u.path))
}
