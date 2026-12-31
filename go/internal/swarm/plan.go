package swarm

import (
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
)

type atom struct {
	*member
	from, to int // lines
	head     bool
}

func (a atom) lines() int { return a.to - a.from + 1 }

type planFile struct {
	rel string
	*scanned
	hash  string
	lines int
	atoms []atom
	cuts  int
}

type piece struct {
	f     *planFile
	atoms []atom // nil: the whole file
	lines int
}

// the pieces members of at most limit lines give; bigger types are cut into their own members
func (f *planFile) cut(limit int) {
	f.atoms = nil
	var down func(ms []*member, top bool)
	down = func(ms []*member, top bool) {
		for _, m := range ms {
			a, z := f.scanned.lines(m)
			if len(m.kids) > 0 && z-a+1 > limit {
				down(m.kids, false)
				continue
			}
			f.atoms = append(f.atoms, atom{m, a, z, m.kind == "imports"})
		}
	}
	down(f.members, true)
	n, i := 0, 0
	for i < len(f.atoms) && f.atoms[i].head {
		i++
	}
	k := i
	for k < len(f.atoms) && f.atoms[k].kind == "field" {
		n += f.atoms[k].lines()
		k++
	}
	if f.lang != markdown && k < len(f.atoms) && n*100 <= f.lines*35 {
		for ; i < k; i++ {
			f.atoms[i].head = true
		}
	}
}

func (f *planFile) body() []atom {
	var out []atom
	for _, a := range f.atoms {
		if !a.head {
			out = append(out, a)
		}
	}
	return out
}

func weigh(as []atom) int {
	n := 0
	for _, a := range as {
		n += a.lines()
	}
	return n
}

// runs of neighbours, k at most, with the longest run as short as it can be
func runs(as []atom, k int) [][]atom {
	lo, hi := 0, weigh(as)
	for _, a := range as {
		lo = max(lo, a.lines())
	}
	split := func(room int) [][]atom {
		var out [][]atom
		n := room + 1
		for _, a := range as {
			if n+a.lines() > room {
				out = append(out, nil)
				n = 0
			}
			out[len(out)-1] = append(out[len(out)-1], a)
			n += a.lines()
		}
		return out
	}
	for lo < hi {
		mid := (lo + hi) / 2
		if len(split(mid)) <= k {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return split(lo)
}

func (f *planFile) pieces() []piece {
	if f.cuts <= 1 {
		return []piece{{f, nil, f.lines}}
	}
	f.cut(max(1, f.lines/f.cuts))
	var out []piece
	for _, r := range runs(f.body(), f.cuts) {
		out = append(out, piece{f, r, weigh(r)})
	}
	if len(out) <= 1 {
		f.cuts = 1
		return []piece{{f, nil, f.lines}}
	}
	return out
}

func makePlan(files []*planFile, n int) []slice {
	total := 0
	for _, f := range files {
		total += f.lines
	}
	target := max(1, (total+n-1)/n)
	var ps []piece
	collect := func() {
		ps = nil
		for _, f := range files {
			ps = append(ps, f.pieces()...)
		}
	}
	for _, f := range files {
		f.cuts = 1
		if f.lines*4 > target*5 {
			f.cuts = max(2, (f.lines+target/2)/target)
		}
	}
	collect()
	stuck := map[*planFile]bool{}
	for len(ps) < n {
		var big *planFile
		for _, f := range files {
			if !stuck[f] && f.lines > 1 && (big == nil || f.lines*max(1, big.cuts) > big.lines*max(1, f.cuts)) {
				big = f
			}
		}
		if big == nil {
			break
		}
		was, cuts := len(ps), big.cuts
		big.cuts = cuts + 1
		collect()
		if len(ps) <= was {
			big.cuts = cuts
			stuck[big] = true
			collect()
		}
	}
	bins := pack(ps, n)
	var out []slice
	var head slice
	head.ID, head.Head = "s0", true
	for _, f := range files {
		if f.cuts <= 1 {
			continue
		}
		var hs []atom
		for _, a := range f.atoms {
			if a.head {
				hs = append(hs, a)
			}
		}
		if len(hs) > 0 {
			head.Files = append(head.Files, f.region(hs))
			head.Lines += weigh(hs)
		}
	}
	if len(head.Files) > 0 {
		out = append(out, head)
	}
	for i, bin := range bins {
		s := slice{ID: fmt.Sprintf("s%d", i+1)}
		for _, p := range bin {
			s.Lines += p.lines
			if p.atoms == nil {
				s.Files = append(s.Files, sliceFile{Path: p.f.rel, Whole: true, Hash: p.f.hash, Lines: fmt.Sprintf("1-%d", p.f.lines)})
			} else {
				s.Files = append(s.Files, p.f.region(p.atoms))
			}
		}
		out = append(out, s)
	}
	needs(files, out)
	return out
}

func (f *planFile) region(as []atom) sliceFile {
	r := sliceFile{Path: f.rel, Hash: f.hash}
	for _, a := range as {
		r.Keys = append(r.Keys, a.key)
		r.Sigs = append(r.Sigs, a.sig)
	}
	r.Lines = ranges(as)
	return r
}

func ranges(as []atom) string {
	var out []string
	for i := 0; i < len(as); {
		k := i
		for k+1 < len(as) && as[k+1].from-as[k].to <= 3 {
			k++
		}
		out = append(out, fmt.Sprintf("%d-%d", as[i].from, as[k].to))
		i = k + 1
	}
	return strings.Join(out, ", ")
}

// biggest first into the emptiest slice; then in file order
func pack(ps []piece, n int) [][]piece {
	order := make([]int, len(ps))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return ps[order[a]].lines > ps[order[b]].lines })
	bins := make([][]int, min(n, len(ps)))
	load := make([]int, len(bins))
	for _, i := range order {
		best := 0
		for b := range bins {
			if load[b] < load[best] {
				best = b
			}
		}
		bins[best] = append(bins[best], i)
		load[best] += ps[i].lines
	}
	for _, b := range bins {
		sort.Ints(b)
	}
	sort.Slice(bins, func(a, b int) bool { return bins[a][0] < bins[b][0] })
	out := make([][]piece, len(bins))
	for i, b := range bins {
		for _, k := range b {
			out[i] = append(out[i], ps[k])
		}
	}
	return out
}

type def struct {
	id, name, sig, kind string
	outer               string
	private             bool
	f                   *planFile
}

func lastName(n string) string {
	return n[strings.LastIndexByte(n, '.')+1:]
}

func outerName(n string) string {
	return n[:max(0, strings.LastIndexByte(n, '.'))]
}

// what each slice uses of the others: the interface they have to agree on
func needs(files []*planFile, out []slice) {
	byRel := map[string]*planFile{}
	for _, f := range files {
		byRel[f.rel] = f
	}
	var defs []def
	owned := map[string]map[string]bool{}
	add := func(id string, f *planFile, m *member) {
		if m.kind == "imports" || m.kind == "init" || m.kind == "code" || m.kind == "section" {
			return
		}
		for _, n := range strings.Split(lastName(m.name), ",") {
			if len(n) > 1 {
				defs = append(defs, def{id, n, m.sig, m.kind, outerName(m.name), strings.HasPrefix(m.sig, "private "), f})
				owned[id][n] = true
			}
		}
	}
	for _, s := range out {
		owned[s.ID] = map[string]bool{}
		for _, sf := range s.Files {
			f := byRel[sf.Path]
			if sf.Whole {
				f.walk(func(m *member) { add(s.ID, f, m) })
				continue
			}
			all := f.byKey()
			for _, k := range sf.Keys {
				add(s.ID, f, all[k])
				for _, kid := range all[k].kids {
					add(s.ID, f, kid)
				}
			}
		}
	}
	for i := range out {
		s := &out[i]
		if s.Head {
			continue
		}
		words, calls, dotted := map[string]bool{}, map[string]bool{}, map[string]bool{}
		inside := map[string]bool{} // types whose members it sees by their bare name
		in := func(f *planFile, n string) {
			for n != "" {
				n = outerName(n)
				inside[f.rel+" "+n] = true
			}
		}
		same := map[*planFile]bool{}
		dirs := map[string]bool{}
		for _, sf := range s.Files {
			f := byRel[sf.Path]
			same[f] = true
			if f.lang == golang {
				dirs[path.Dir(f.rel)] = true
			}
			if sf.Whole {
				use(tokens(f.mask, 0, len(f.src)), words, calls, dotted)
				f.walk(func(m *member) { in(f, m.name) })
				continue
			}
			all := f.byKey()
			for _, k := range sf.Keys {
				use(tokens(f.mask, all[k].start, all[k].end), words, calls, dotted)
				in(f, all[k].name+".x")
			}
		}
		seen := map[string]bool{}
		for _, d := range defs {
			if d.id == s.ID || owned[s.ID][d.name] || d.kind == "method" && !calls[d.name] || !words[d.name] || seen[d.id+d.sig] {
				continue
			}
			if bare := d.outer == "" || inside[d.f.rel+" "+d.outer] && d.f.lang != golang; !bare && (d.private || !dotted[d.name]) {
				continue
			}
			base := strings.TrimSuffix(path.Base(d.f.rel), path.Ext(d.f.rel))
			if !same[d.f] && !words[base] && !(d.f.lang == golang && dirs[path.Dir(d.f.rel)]) {
				continue
			}
			seen[d.id+d.sig] = true
			s.Needs = append(s.Needs, need{d.id, d.name, d.sig, d.kind})
		}
	}
}

func use(ts []token, words, calls, dotted map[string]bool) {
	for i, t := range ts {
		if t.word() {
			words[t.s] = true
			if i > 0 && ts[i-1].s == "." {
				dotted[t.s] = true
			}
			if i+1 < len(ts) && ts[i+1].s == "(" {
				calls[t.s] = true
			}
		}
	}
}

func readPlanFile(rel string) (*planFile, error) {
	b, there, err := readFile(absPath(rel))
	if err == nil && !there {
		err = fmt.Errorf("%s doesn't exist (a new file: give its contract to `bb swarm parts`)", rel)
	}
	if err != nil {
		return nil, err
	}
	f := &planFile{rel: rel, scanned: scan(b, langOf(rel)), hash: hash(b)}
	f.lines = max(1, lineNo(b, max(0, len(b)-1)))
	return f, nil
}

func plan(job string, rels []string, n int, again bool) (*jobState, error) {
	var files []*planFile
	total := 0
	for _, r := range rels {
		f, err := readPlanFile(r)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
		total += f.lines
	}
	if n <= 0 {
		n = min(12, max(2, (total+149)/150))
	}
	fresh := &jobState{Job: job, Made: now(), Slices: makePlan(files, n), Claims: map[string]*claim{}, Added: map[string]map[string]string{}}
	err := withJob(job, "plan", func() error {
		_, there, err := loadJob(job)
		if err != nil {
			return err
		}
		if there && !again {
			return refuse("job %s already has a plan (bb swarm status %s); --again throws its claims away", job, job)
		}
		return fresh.save()
	})
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		l, err := lockFile(f.rel, "plan")
		if err != nil {
			return nil, err
		}
		st, err := loadFile(f.rel)
		if err == nil {
			// the plan has seen the file as it is: what changed before doesn't hold anyone up
			st.addJob(job)
			f.walk(func(m *member) {
				h := hash([]byte(f.text(m)))
				if t := st.Members[m.key]; t == nil || t.Hash != h {
					st.Members[m.key] = &touch{Hash: h}
				}
			})
			st.Hash = f.hash
			err = st.save()
		}
		l.unlock()
		if err != nil {
			return nil, err
		}
	}
	sweepTemp()
	return fresh, nil
}

func printPlan(w io.Writer, j *jobState) {
	fmt.Fprintf(w, "job %s: %d slices\n", j.Job, len(j.Slices))
	for i := range j.Slices {
		printSlice(w, j, &j.Slices[i], 12)
	}
	fmt.Fprintf(w, "\neach agent: bb swarm claim %s <slice> --by <name>, then bb swarm edit <file> --by <name> --job %s\n", j.Job, j.Job)
}

func printSlice(w io.Writer, j *jobState, s *slice, most int) {
	note := ""
	if s.Head {
		note = "  shared: imports and fields, anyone adds lines here with edit; claim it only to rework it"
	}
	fmt.Fprintf(w, "\n%s  %d lines%s\n", s.ID, s.Lines, note)
	for _, f := range s.Files {
		if f.Whole {
			fmt.Fprintf(w, "  %s  whole file (%s)\n", f.Path, f.Lines)
			continue
		}
		fmt.Fprintf(w, "  %s:%s\n    %s\n", f.Path, f.Lines, few(f.Keys, most, ", "))
	}
	by := map[string][]string{}
	var ids []string
	for _, n := range s.Needs {
		if by[n.From] == nil {
			ids = append(ids, n.From)
		}
		t := n.Sig
		if n.From == "s0" && n.Kind == "field" {
			t = n.Name
		}
		by[n.From] = append(by[n.From], t)
	}
	for _, id := range ids {
		sep := "\n           "
		if id == "s0" {
			sep = ", "
		}
		fmt.Fprintf(w, "    uses %s: %s\n", id, few(by[id], most, sep))
	}
}

func few(ss []string, most int, sep string) string {
	if most > 0 && len(ss) > most {
		return strings.Join(ss[:most], sep) + fmt.Sprintf("%s... %d more (--json)", sep, len(ss)-most)
	}
	return strings.Join(ss, sep)
}
