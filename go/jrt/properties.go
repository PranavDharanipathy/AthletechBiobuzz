package jrt

import "slices"

// java.util.Properties sits on a ConcurrentHashMap: its bins fill, split and turn round differently from HashMap's, and stringPropertyNames shows that order
type Properties struct {
	defaults *Properties
	tab      []propBin
	n, limit int
}

type propBin struct {
	e    []prop
	tree bool // only the order matters: a tree bin gets new entries at the front
}

type prop struct {
	hash int32
	k, v string
}

func NewProperties() *Properties { return &Properties{} }

func NewProperties_Properties(d *Properties) *Properties { return &Properties{defaults: d} }

func propHash(k string) int32 {
	nn(k)
	h := String_hashCode(k)
	return (h ^ int32(uint32(h)>>16)) & 0x7fffffff
}

func (p *Properties) find(k string) *prop {
	x := propHash(k)
	if len(p.tab) == 0 {
		return nil
	}
	b := p.tab[int(x)&(len(p.tab)-1)].e
	for i := range b {
		if b[i].hash == x && b[i].k == k {
			return &b[i]
		}
	}
	return nil
}

func (p *Properties) Put(k, v string) string {
	nn(v)
	if e := p.find(k); e != nil {
		old := e.v
		e.v = v
		// Java treeifies on an update deep in the bin too
		i := int(e.hash) & (len(p.tab) - 1)
		if b := &p.tab[i]; !b.tree && slices.IndexFunc(b.e, func(x prop) bool { return x.k == k }) >= treeifyThreshold-1 {
			p.treeify(i)
		}
		return old
	}
	if p.tab == nil {
		p.tab, p.limit = make([]propBin, 16), 12
	}
	x := prop{propHash(k), k, v}
	b := &p.tab[int(x.hash)&(len(p.tab)-1)]
	if b.tree {
		b.e = append([]prop{x}, b.e...)
	} else {
		b.e = append(b.e, x)
		if len(b.e) > treeifyThreshold {
			p.treeify(int(x.hash) & (len(p.tab) - 1))
		}
	}
	p.n++
	for p.n >= p.limit {
		p.grow()
	}
	return NullString
}

func (p *Properties) treeify(i int) {
	n := len(p.tab)
	if n >= minTreeTable {
		p.tab[i].tree = true
		return
	}
	for want := 4 * n; want > p.limit; {
		p.grow()
	}
}

func (p *Properties) grow() {
	n := len(p.tab)
	next := make([]propBin, 2*n)
	for i, b := range p.tab {
		var half [2][]prop
		side := func(e prop) int {
			if e.hash&int32(n) != 0 {
				return 1
			}
			return 0
		}
		if b.tree {
			for _, e := range b.e {
				half[side(e)] = append(half[side(e)], e)
			}
		} else if len(b.e) > 0 {
			// the tail that stays together moves as it is, the ones before it go to the front one by one
			last := len(b.e) - 1
			for last > 0 && side(b.e[last-1]) == side(b.e[last]) {
				last--
			}
			half[side(b.e[last])] = append([]prop{}, b.e[last:]...)
			for _, e := range b.e[:last] {
				half[side(e)] = append([]prop{e}, half[side(e)]...)
			}
		}
		for s, h := range half {
			next[i+s*n] = propBin{h, b.tree && len(h) > untreeify}
		}
	}
	p.tab, p.limit = next, 2*n-n/2
}

func (p *Properties) each(yield func(prop) bool) {
	for _, b := range p.tab {
		for _, e := range b.e {
			if !yield(e) {
				return
			}
		}
	}
}

func (p *Properties) SetProperty(k, v string) any { return Obj(p.Put(k, v)) }

func (p *Properties) GetProperty_String(k string) string {
	if e := p.find(k); e != nil {
		return e.v
	}
	if p.defaults != nil {
		return p.defaults.GetProperty_String(k)
	}
	return NullString
}

func (p *Properties) GetProperty(k string) string { return p.GetProperty_String(k) }

func (p *Properties) GetProperty_String_String(k, other string) string {
	if v := p.GetProperty_String(k); v != NullString {
		return v
	}
	return other
}

func (p *Properties) Get(k any) any {
	if s, ok := Obj(k).(string); ok {
		if e := p.find(s); e != nil {
			return e.v
		}
	}
	return nil
}

func (p *Properties) Remove(k any) any {
	s, ok := Obj(k).(string)
	if !ok {
		return nil
	}
	e := p.find(s)
	if e == nil {
		return nil
	}
	old := e.v
	b := &p.tab[int(e.hash)&(len(p.tab)-1)]
	for i := range b.e {
		if b.e[i].k == s {
			b.e = append(b.e[:i:i], b.e[i+1:]...)
			break
		}
	}
	p.n--
	return old
}

func (p *Properties) ContainsKey(k any) bool { return p.Get(k) != nil }
func (p *Properties) Size() int32            { return int32(p.n) }
func (p *Properties) IsEmpty() bool          { return p.n == 0 }
func (p *Properties) Clear()                 { p.tab, p.n, p.limit = nil, 0, 0 }

func (p *Properties) names(m *Map[string, string]) {
	if p.defaults != nil {
		p.defaults.names(m)
	}
	for e := range p.each {
		m.Put(e.k, e.v)
	}
}

func (p *Properties) StringPropertyNames() *Set[string] {
	m := NewHashMap[string, string]()
	p.names(m)
	return Collections_unmodifiableSet(Map_keySet(m))
}

// a copy, in the live one's order
func (p *Properties) entries() *Map[any, any] {
	m := NewLinkedHashMap[any, any]()
	for e := range p.each {
		m.Put(e.k, e.v)
	}
	m.ro = true
	return m
}

func (p *Properties) EntrySet() *Set[*Entry[any, any]] { return Map_entrySet(p.entries()) }
func (p *Properties) KeySet() *Set[any]                { return Map_keySet(p.entries()) }
func (p *Properties) Values() *List[any]               { return Map_values(p.entries()) }
func (p *Properties) ForEach(f BiConsumer[any, any])   { Map_forEach(p.entries(), f) }
func (p *Properties) ToString() string                 { return Map_toString(p.entries()) }
func (p *Properties) HashCode() int32                  { return Map_hashCode(p.entries()) }
func (p *Properties) JavaClass() string                { return "java.util.Properties" }
func (p *Properties) Equals(o any) bool {
	q, ok := o.(*Properties)
	return ok && q != nil && Map_equals(p.entries(), q.entries())
}
