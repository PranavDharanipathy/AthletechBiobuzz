package review

import (
	"math"
	"strconv"
	"strings"
)

// more words that come in twos, for lines copied and half changed
var copyWords = append([][2]string{{"x", "y"}, {"X", "Y"}, {"1", "2"}, {"first", "second"}, {"First", "Second"}, {"close", "far"}, {"Close", "Far"}, {"CLOSE", "FAR"}, {"forward", "strafe"}, {"Forward", "Strafe"}, {"FORWARD", "STRAFE"}, {"kp", "kd"}, {"Kp", "Kd"}, {"KP", "KD"}}, pairWords...)

func swapWord(s string, p [2]string) (string, bool) {
	short := len(p[0]) == 1
	i := strings.Index(s, p[0])
	if i < 0 || strings.Count(s, p[0]) > 1 {
		return "", false
	}
	if short {
		//"x" alone, "poseX", "x1", "motor1": not the x in "max"
		end := i + 1
		if end < len(s) && s[end] >= 'a' && s[end] <= 'z' {
			return "", false
		}
		if i > 0 && s[i] >= 'a' && s[i] <= 'z' && s[i-1] != '_' {
			return "", false
		}
		if i > 0 && s[i] >= 'A' && s[i] <= 'Z' && s[i-1] >= 'A' && s[i-1] <= 'Z' {
			return "", false
		}
	}
	return s[:i] + p[1] + s[i+1*len(p[0]):], true
}

func (r *rules) pairs() {
	idents := map[string]bool{}
	for i := range r.f.toks {
		if r.f.toks[i].k == tIdent {
			idents[r.f.toks[i].s] = true
		}
	}
	pair := func(m *method, a, b *node) {
		if a == nil || b == nil || a.b-a.a != b.b-b.a || a.b-a.a < 4 || a.b-a.a > 400 {
			return
		}
		r.copied(m, a, b, idents)
	}
	for _, m := range r.p.methods {
		if m.class.file != r.f || m.body == nil || r.p.parent[m] != nil {
			continue
		}
		walk(m.body, func(n *node) bool {
			switch n.k {
			case kBlock, kCase:
				for i := 1; i < len(n.kids); i++ {
					pair(m, n.kids[i-1], n.kids[i])
				}
			case kIf:
				pair(m, n.kids[1], n.kids[2])
			case kBinary:
				if n.op == "&&" || n.op == "||" || n.op == "+" {
					pair(m, n.kids[0], n.kids[1])
				}
			}
			return true
		})
	}
	var in func(c *class)
	in = func(c *class) {
		for i := 1; i < len(c.methods); i++ {
			if c.methods[i-1].body != nil {
				pair(c.methods[i], c.methods[i-1].body, c.methods[i].body)
			}
		}
		for _, k := range c.inner {
			in(k)
		}
	}
	for _, c := range r.f.classes {
		in(c)
	}
}

func (r *rules) copied(m *method, a, b *node, idents map[string]bool) {
	ta, tb := r.f.toks[a.a:a.b], r.f.toks[b.a:b.b]
	diff := 0
	for i := range ta {
		if ta[i].s == tb[i].s {
			continue
		}
		if ta[i].k != tIdent || tb[i].k != tIdent {
			return
		}
		diff++
	}
	if diff == 0 {
		return
	}
	for _, w := range copyWords {
		for _, p := range [][2]string{w, {w[1], w[0]}} {
			swapped, kept, other := 0, []int{}, 0
			for i := range ta {
				if ta[i].k != tIdent {
					continue
				}
				s, ok := swapWord(ta[i].s, p)
				switch {
				case ok && s == tb[i].s:
					swapped++
				case ok && ta[i].s == tb[i].s && idents[s]:
					kept = append(kept, i)
				case ta[i].s != tb[i].s:
					other++
				}
			}
			if swapped == 0 || other > 0 || len(kept) != 1 || swapped < 2 && len(ta) > 25 {
				continue
			}
			i := kept[0]
			s, _ := swapWord(ta[i].s, p)
			//min(a, b) next to max(a, b): both belong in both
			both := false
			for k := range tb {
				both = both || tb[k].k == tIdent && tb[k].s == s
			}
			if both {
				continue
			}
			//both read the same shared thing twice: x(a) in both, once each, is only odd if its twin is used nowhere near
			r.hit("copy-paste", tb[i].line, m, 80, "copy of line "+itoa(int(ta[i].line))+" with "+p[0]+" changed to "+p[1]+" everywhere but in "+tb[i].s, "It uses "+tb[i].s+" where "+s+" exists: one side follows the other side's value.")
			return
		}
	}
}

func colorWord(s string) string {
	for _, p := range [][2]string{{"Red", "\x01"}, {"RED", "\x02"}, {"red", "\x03"}, {"Blue", "\x01"}, {"BLUE", "\x02"}, {"blue", "\x03"}} {
		s = strings.ReplaceAll(s, p[0], p[1])
	}
	return s
}

// RedX and BlueX: the same code but for the color, and poses turned 180 deg round the field's middle
func (r *rules) redBlue() {
	for _, a := range r.p.classes {
		if a.outer != nil || !strings.Contains(a.name, "Red") {
			continue
		}
		bs := r.p.simple[strings.Replace(a.name, "Red", "Blue", 1)]
		if len(bs) != 1 {
			continue
		}
		r.mirrorPoses(a, bs[0])
		r.mirrorCode(a, bs[0])
		r.otherColor(a)
		r.otherColor(bs[0])
	}
}

const fieldInches = 144

func (r *rules) mirrorPoses(a, b *class) {
	r.f = b.file
	for _, f := range a.fields {
		g := b.fieldIdx[f.name]
		if g == nil {
			if f.mods.static && f.mods.public {
				r.hit("red-blue", b.line, nil, 85, a.name+"."+f.name+" has no counterpart in "+b.name, "One alliance is missing a pose or setting the other one has.")
			}
			continue
		}
		pa, pb := numbers(f.init), numbers(g.init)
		if len(pa) != 3 || len(pb) != 3 {
			continue
		}
		why := ""
		if math.Abs(pa[0]+pb[0]-fieldInches) > 4 {
			why = "x " + num(pa[0]) + " and " + num(pb[0])
		} else if math.Abs(pa[1]+pb[1]-fieldInches) > 4 {
			why = "y " + num(pa[1]) + " and " + num(pb[1])
		} else if d := math.Abs(math.Remainder(pa[2]-pb[2]-180, 360)); d > 1 {
			why = "headings " + num(pa[2]) + " and " + num(pb[2])
		}
		if why != "" {
			r.hit("red-blue", g.line, nil, 85, g.name+" isn't "+a.name+"'s turned 180 deg round the field: "+why, "One alliance drives to a different place than the other, or the wrong way round.")
		}
	}
	for _, g := range b.fields {
		if a.fieldIdx[g.name] == nil && g.mods.static && g.mods.public {
			r.hit("red-blue", g.line, nil, 85, b.name+"."+g.name+" has no counterpart in "+a.name, "One alliance is missing a pose or setting the other one has.")
		}
	}
}

func num(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func numbers(n *node) (out []float64) {
	if n == nil || n.k != kArrayInit && n.k != kNewArray {
		return nil
	}
	for _, k := range n.kids {
		if k.k == kArrayInit {
			return numbers(k)
		}
		v, ok := litVal(k)
		if !ok {
			return nil
		}
		out = append(out, v)
	}
	return
}

type codeLine struct {
	line int32
	s    string
}

func bodyLines(f *file, c *class) (out []codeLine) {
	var sb strings.Builder
	last := int32(0)
	flush := func() {
		if sb.Len() > 0 {
			out = append(out, codeLine{last, sb.String()})
			sb.Reset()
		}
	}
	for i := range f.toks {
		t := &f.toks[i]
		if t.k == tEOF {
			break
		}
		if t.line != last {
			flush()
			last = t.line
		}
		switch t.k {
		case tString:
			sb.WriteString(`""`)
		case tInt, tDouble, tLong, tFloat:
			sb.WriteByte('0')
		case tIdent:
			sb.WriteString(colorWord(t.s))
			sb.WriteByte(' ')
		default:
			if t.s == "-" && i+1 < len(f.toks) && (f.toks[i+1].k == tInt || f.toks[i+1].k == tDouble) {
				continue
			}
			sb.WriteString(t.s)
		}
	}
	flush()
	return
}

func (r *rules) mirrorCode(a, b *class) {
	la, lb := bodyLines(a.file, a), bodyLines(b.file, b)
	sameA, sameB := lcs(la, lb)
	n := 0
	for _, s := range sameA {
		if s {
			n++
		}
	}
	//not a mirrored pair at all
	if n*10 < 7*max(len(la), len(lb)) {
		return
	}
	hits := 0
	for i := 0; i < len(lb); i++ {
		if sameB[i] {
			continue
		}
		t := lb[i].s
		if strings.HasPrefix(t, "import") || strings.Contains(t, "true") || strings.Contains(t, "false") {
			continue
		}
		if hits++; hits > 5 {
			return
		}
		r.f = b.file
		r.hit("red-blue", lb[i].line, nil, 85, "this line isn't in "+a.name+", which is otherwise the same code", "A fix or change went into one alliance only.")
	}
	for i := 0; i < len(la); i++ {
		t := la[i].s
		if sameA[i] || strings.HasPrefix(t, "import") || strings.Contains(t, "true") || strings.Contains(t, "false") {
			continue
		}
		if hits++; hits > 5 {
			return
		}
		r.f = a.file
		r.hit("red-blue", la[i].line, nil, 85, "this line isn't in "+b.name+", which is otherwise the same code", "A fix or change went into one alliance only.")
	}
}

func lcs(a, b []codeLine) (inA, inB []bool) {
	n, m := len(a), len(b)
	inA, inB = make([]bool, n), make([]bool, m)
	t := make([]int32, (n+1)*(m+1))
	w := m + 1
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i].s == b[j].s {
				t[i*w+j] = t[(i+1)*w+j+1] + 1
			} else {
				t[i*w+j] = max(t[(i+1)*w+j], t[i*w+j+1])
			}
		}
	}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case a[i].s == b[j].s:
			inA[i], inB[j] = true, true
			i++
			j++
		case t[(i+1)*w+j] >= t[i*w+j+1]:
			i++
		default:
			j++
		}
	}
	return
}
