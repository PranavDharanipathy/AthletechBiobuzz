package review

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"biobuzz/internal/repo"
)

// one piece of the diff that is read as a whole: a method, a file's fields, a function, a section
type chunk struct {
	file string
	name string
	a, b int //lines in the file now
	cost int //changed lines
	kind string
	m    *method
	c    *class
	flds []*field
	defs map[string]bool
	uses map[string]bool
}

func (u *chunk) title() string { return u.file + " " + u.name }

type packed struct {
	ID      int      `json:"id"`
	Path    string   `json:"path"`
	Lines   int      `json:"lines"`
	Changed int      `json:"changed"`
	Kinds   []string `json:"kinds"`
	Files   []string `json:"files"`
	Units   []string `json:"units"`
}

type packIndex struct {
	Base     string    `json:"base"`
	Changed  int       `json:"changed"`
	Packs    []packed  `json:"packs"`
	Findings []Finding `json:"findings"`
	Skipped  []string  `json:"skipped"`
}

type packer struct {
	p       *program
	d       *diffSet
	stat    []Finding
	text    map[string][]string //files as they are now
	dirs    map[string]*dirIndex
	docs    []docFile
	simtest []docFile
	units   []*chunk
	skip    []string
}

func pack(o options, out io.Writer) error {
	start := time.Now()
	k := &packer{text: map[string][]string{}, dirs: map[string]*dirIndex{}}
	var errs [3]error
	each(3, func(i int) {
		switch i {
		case 0:
			var t tree
			if t, errs[0] = readTree(javaDirs...); errs[0] == nil {
				k.p = load(t)
				k.stat = check(k.p)
			}
		case 1:
			k.d, errs[1] = readDiff(o.base, []string{".", ":(exclude)logs", ":(exclude)doc", ":(exclude)FtcRobotController", ":(exclude)go/gen"})
		case 2:
			k.docs, errs[2] = readDocs()
			k.simtest = readTests()
		}
	})
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	accepted, err := readBaseline()
	if err != nil {
		return err
	}
	k.stat = append(k.stat, diffRules(k.p, k.d)...)
	finish(k.stat)
	fresh := []Finding{}
	for _, f := range k.stat {
		if accepted[f.key] == "" {
			fresh = append(fresh, f)
		}
	}
	k.stat = fresh
	if len(o.files) > 0 {
		if err := k.only(o.files); err != nil {
			return err
		}
	}
	k.skip = []string{"logs/, doc/, FtcRobotController/, go/gen/ (never packed)"}
	k.split()
	groups, total := k.group(o.lines)
	dir, err := filepath.Abs(o.pack)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	idx := packIndex{Base: o.base, Changed: total, Packs: make([]packed, len(groups)), Findings: k.stat, Skipped: k.skip}
	k.prepare()
	fails := make([]error, len(groups))
	each(len(groups), func(i int) {
		text := k.render(i+1, len(groups), groups[i])
		at := filepath.ToSlash(filepath.Join(dir, fmt.Sprintf("pack-%02d.md", i+1)))
		fails[i] = os.WriteFile(at, []byte(text), 0o644)
		pk := packed{ID: i + 1, Path: at, Lines: strings.Count(text, "\n")}
		files, kinds := map[string]bool{}, map[string]bool{}
		for _, u := range groups[i] {
			pk.Changed += u.cost
			files[u.file] = true
			kinds[u.kind] = true
			pk.Units = append(pk.Units, u.title())
		}
		pk.Files, pk.Kinds = sorted(files), sorted(kinds)
		idx.Packs[i] = pk
	})
	for _, e := range fails {
		if e != nil {
			return e
		}
	}
	b, err := json.MarshalIndent(idx, "", " ")
	if err != nil {
		return err
	}
	at := filepath.ToSlash(filepath.Join(dir, "index.json"))
	if err := os.WriteFile(at, append(b, '\n'), 0o644); err != nil {
		return err
	}
	for _, pk := range idx.Packs {
		fmt.Fprintf(out, "pack %d: %d changed, %d lines to read, %s\n", pk.ID, pk.Changed, pk.Lines, someOf(pk.Files, 6))
	}
	for i, s := range k.skip {
		if i == 8 {
			fmt.Fprintf(out, "not packed: %d more, see index.json\n", len(k.skip)-i)
			break
		}
		fmt.Fprintf(out, "not packed: %s\n", s)
	}
	fmt.Fprintf(out, "%d changed lines in %d packs, %d new instant findings, %s, %d ms\n", total, len(groups), len(k.stat), at, time.Since(start).Milliseconds())
	return nil
}

func someOf(ss []string, most int) string {
	if len(ss) > most {
		return strings.Join(ss[:most], ", ") + fmt.Sprintf(", %d more", len(ss)-most)
	}
	return strings.Join(ss, ", ")
}

func sorted(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for s := range m {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func (k *packer) only(files []string) error {
	keep := map[string]*fileDiff{}
	for _, f := range files {
		f = strings.TrimPrefix(strings.TrimPrefix(filepath.ToSlash(f), repo.Root()+"/"), "./")
		n := 0
		for p, d := range k.d.files {
			if p == f || strings.HasSuffix(p, "/"+f) || strings.HasSuffix(p, "/"+f+".java") || strings.HasPrefix(p, strings.TrimSuffix(f, "/")+"/") {
				keep[p] = d
				n++
			}
		}
		if n == 0 {
			return fmt.Errorf("%s isn't in the diff against %s", f, k.d.base)
		}
	}
	k.d.files = keep
	return nil
}

// data and generated files nobody reviews line by line
func skipPath(p string) string {
	switch {
	case strings.HasPrefix(p, "tuning-data/") && !strings.HasSuffix(p, ".md"):
		return "robot data"
	case strings.Contains(p, "/Tuners/pedro/"):
		return "vendor"
	case strings.HasSuffix(p, "baseline.json"), strings.Contains(p, "/testdata/"), strings.HasSuffix(p, ".help"), strings.HasSuffix(p, ".csv"), strings.HasSuffix(p, ".tsv"), strings.HasSuffix(p, ".pp"):
		return "data"
	}
	return ""
}

func (k *packer) split() {
	byPath := map[string]*file{}
	for _, f := range k.p.files {
		byPath[f.path] = f
	}
	for _, p := range k.d.paths() {
		d := k.d.files[p]
		why := skipPath(p)
		if d.binary && why == "" {
			why = "binary or too big"
		}
		if why != "" {
			k.skip = append(k.skip, fmt.Sprintf("%s (%s, %d lines)", p, why, d.size()))
			continue
		}
		if d.size() == 0 {
			if d.from != "" {
				k.skip = append(k.skip, fmt.Sprintf("%s (only renamed from %s)", p, d.from))
			}
			continue
		}
		if d.deleted {
			k.units = append(k.units, &chunk{file: p, name: "(deleted)", kind: kindOf(p), cost: min(d.size(), 40), defs: map[string]bool{stem(p): true}, uses: map[string]bool{}})
			continue
		}
		b, err := os.ReadFile(repo.Path(p))
		if err != nil {
			k.skip = append(k.skip, fmt.Sprintf("%s (%v)", p, err))
			continue
		}
		k.text[p] = splitLines(string(b))
		if f := byPath[p]; f != nil && len(f.errs) == 0 {
			k.java(f, d)
		} else {
			k.plain(p, d)
		}
	}
}

func stem(p string) string {
	b := path.Base(p)
	return strings.TrimSuffix(b, path.Ext(b))
}

func kindOf(p string) string {
	switch {
	case strings.HasPrefix(p, "Sim/src/test"), strings.HasSuffix(p, "_test.go"), strings.HasPrefix(p, "go/simtest/"):
		return "test"
	case strings.HasPrefix(p, "Sim/"), strings.HasPrefix(p, "go/sim/"):
		return "sim"
	case strings.HasPrefix(p, "TeamCode/"):
		if strings.HasSuffix(p, ".md") {
			return "docs"
		}
		return "robot"
	case strings.HasSuffix(p, ".md"), strings.HasSuffix(p, ".txt"):
		return "docs"
	}
	return "tool"
}

func changedIn(d *fileDiff, a, b int) int {
	n := 0
	for _, h := range d.hunks {
		if h.n == 0 {
			if h.a >= a && h.a < b {
				n += len(h.old)
			}
			continue
		}
		in := 0
		for i := range h.new {
			if l := h.a + i; l >= a && l <= b {
				in++
			}
		}
		if in > 0 {
			n += in
		}
		if h.a >= a && h.a <= b {
			n += len(h.old)
		}
	}
	return n
}

func (k *packer) java(f *file, d *fileDiff) {
	kind := kindOf(f.path)
	if d.added && len(f.lines) <= 160 {
		u := &chunk{file: f.path, name: "(new file)", kind: kind, a: 1, b: len(k.text[f.path]), cost: d.size()}
		if len(f.classes) > 0 {
			u.c = f.classes[0]
		}
		k.units = append(k.units, k.names(u, f))
		return
	}
	covered := make([]bool, len(k.text[f.path])+2)
	var in func(c *class)
	in = func(c *class) {
		for _, m := range append(append([]*method{}, c.methods...), c.inits...) {
			if m.body == nil {
				continue
			}
			a, b := int(m.line), int(m.end)
			if m.body.b > 0 {
				b = int(f.toks[m.body.b-1].line)
			}
			//its comment above, its annotations
			for a > 1 {
				t := strings.TrimSpace(k.text[f.path][a-2])
				if !strings.HasPrefix(t, "//") && !strings.HasPrefix(t, "@") {
					break
				}
				a--
			}
			if n := changedIn(d, a, b); n > 0 {
				k.units = append(k.units, k.names(&chunk{file: f.path, name: m.id(), kind: kind, a: a, b: b, cost: n, m: m, c: c}, f))
				for l := a; l <= b && l < len(covered); l++ {
					covered[l] = true
				}
			}
		}
		for _, i := range c.inner {
			if !i.anon && !i.local { //those are inside a method already
				in(i)
			}
		}
	}
	for _, c := range f.classes {
		in(c)
	}
	//fields, constants, imports: one unit a file
	rest := &chunk{file: f.path, name: "(fields and the rest)", kind: kind}
	for _, h := range d.hunks {
		if h.n == 0 {
			if h.a < len(covered) && !(covered[h.a] && covered[min(h.a+1, len(covered)-1)]) {
				rest.cost += len(h.old)
			}
			continue
		}
		out := 0
		for i := 0; i < h.n; i++ {
			if l := h.a + i; l < len(covered) && !covered[l] {
				out++
				if rest.a == 0 || l < rest.a {
					rest.a = l
				}
				rest.b = max(rest.b, l)
			}
		}
		if out > 0 {
			rest.cost += out
			if !covered[min(h.a, len(covered)-1)] {
				rest.cost += len(h.old)
			}
		}
	}
	if rest.cost == 0 {
		return
	}
	var fields func(c *class)
	fields = func(c *class) {
		for _, x := range c.fields {
			if d.touches(int(x.line), int(x.line)) {
				rest.flds = append(rest.flds, x)
			}
		}
		for _, i := range c.inner {
			fields(i)
		}
	}
	for _, c := range f.classes {
		fields(c)
		rest.c = c
	}
	k.units = append(k.units, k.names(rest, f))
}

func (k *packer) names(u *chunk, f *file) *chunk {
	u.defs, u.uses = map[string]bool{}, map[string]bool{}
	if u.m != nil {
		u.defs[u.m.name] = true
	} else if u.name == "(new file)" {
		u.defs[stem(u.file)] = true
	}
	for _, x := range u.flds {
		u.defs[x.name] = true
	}
	for i := range f.toks {
		if t := &f.toks[i]; t.k == tIdent && int(t.line) >= u.a && int(t.line) <= u.b && !u.defs[t.s] {
			u.uses[t.s] = true
		}
	}
	return u
}

// how much one belongs with the other
func (k *packer) pull(a, b *chunk) int {
	w := 0
	if a.file == b.file {
		w += 3
		if a.c != nil && a.c == b.c {
			w++
		}
	} else if twin(a.file) != "" && twin(a.file) == b.file {
		w += 6
	} else if stem(a.file)+"Test" == stem(b.file) || stem(b.file)+"Test" == stem(a.file) || stem(a.file)+"_test" == stem(b.file) || stem(b.file)+"_test" == stem(a.file) {
		w += 5
	} else if path.Dir(a.file) == path.Dir(b.file) {
		w++
	}
	named := func(x, y *chunk) int {
		n := 0
		for d := range x.defs {
			if len(d) > 3 && y.uses[d] {
				n++
			}
		}
		if n == 0 {
			return 0
		}
		return 2 + min(n, 3)
	}
	w += named(a, b) + named(b, a)
	if a.m != nil && b.m != nil && (calls(a.m, b.m) || calls(b.m, a.m)) {
		w += 4
	}
	//the same constants
	if a.m != nil && b.m != nil {
		n := 0
		for s := range a.uses {
			if len(s) > 6 && strings.ToUpper(s) == s && b.uses[s] {
				n++
			}
		}
		w += min(n, 2)
	}
	return w
}

func twin(p string) string {
	switch b := path.Base(p); {
	case strings.Contains(b, "Red"):
		return path.Dir(p) + "/" + strings.Replace(b, "Red", "Blue", 1)
	case strings.Contains(b, "Blue"):
		return path.Dir(p) + "/" + strings.Replace(b, "Blue", "Red", 1)
	}
	return ""
}

func calls(a, b *method) bool {
	for _, s := range a.calls {
		if s.to == b {
			return true
		}
	}
	return false
}

const packLines, mostPacks = 400, 80

func (k *packer) group(lines int) ([][]*chunk, int) {
	total := 0
	for _, u := range k.units {
		total += u.cost
	}
	room := max(packLines, (total+mostPacks-1)/mostPacks)
	if lines > 0 {
		room = lines
	}
	type edge struct{ w, a, b int }
	rows := make([][]edge, len(k.units))
	each(len(k.units), func(i int) {
		for j := i + 1; j < len(k.units); j++ {
			if w := k.pull(k.units[i], k.units[j]); w > 1 {
				rows[i] = append(rows[i], edge{w, i, j})
			}
		}
	})
	var edges []edge
	for _, r := range rows {
		edges = append(edges, r...)
	}
	sort.SliceStable(edges, func(x, y int) bool { return edges[x].w > edges[y].w })
	up := make([]int, len(k.units))
	cost := make([]int, len(k.units))
	for i, u := range k.units {
		up[i], cost[i] = i, u.cost
	}
	var root func(i int) int
	root = func(i int) int {
		if up[i] != i {
			up[i] = root(up[i])
		}
		return up[i]
	}
	for _, e := range edges {
		a, b := root(e.a), root(e.b)
		if a != b && cost[a]+cost[b] <= room {
			up[b] = a
			cost[a] += cost[b]
		}
	}
	at := map[int]int{}
	var groups [][]*chunk
	var size []int
	for i, u := range k.units {
		r := root(i)
		g, ok := at[r]
		if !ok {
			g = len(groups)
			at[r] = g
			groups = append(groups, nil)
			size = append(size, 0)
		}
		groups[g] = append(groups[g], u)
		size[g] += u.cost
	}
	//small leftovers together, neighbours first
	order := make([]int, len(groups))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return size[order[a]] > size[order[b]] })
	var bins [][]*chunk
	var full []int
	near := func(a, b []*chunk) int {
		best := 0
		for _, x := range a {
			for _, y := range b {
				n := 0
				p, q := strings.Split(x.file, "/"), strings.Split(y.file, "/")
				for n < len(p) && n < len(q) && p[n] == q[n] {
					n++
				}
				if x.kind == y.kind {
					n += 2
				}
				best = max(best, n)
			}
		}
		return best
	}
	for _, g := range order {
		best, score := -1, -1
		for b := range bins {
			if full[b]+size[g] > room {
				continue
			}
			if s := near(bins[b], groups[g]); s > score {
				best, score = b, s
			}
		}
		if best < 0 {
			bins = append(bins, groups[g])
			full = append(full, size[g])
			continue
		}
		bins[best] = append(bins[best], groups[g]...)
		full[best] += size[g]
	}
	for _, b := range bins {
		sort.SliceStable(b, func(i, j int) bool {
			if b[i].file != b[j].file {
				return b[i].file < b[j].file
			}
			return b[i].a < b[j].a
		})
	}
	return bins, total
}
