package swarm

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"
)

const solo = "solo" // journal of edits outside any job

type current struct {
	rel   string
	b     []byte
	there bool
	*scanned
	st   *fileState
	jobs []*jobState
}

type change struct {
	b    []byte
	note string
}

type commitOpts struct {
	by, job, kind string
	whole         bool // replaces the file: nobody else may hold any of it
	ownJobOK      bool // weave: the job's own claims don't count
	unbalanced    bool
	dry           bool
}

type refusal struct{ msg string }

func (r refusal) Error() string { return r.msg }

func refuse(f string, a ...any) error { return refusal{fmt.Sprintf(f, a...)} }

// reads the file under its lock, lets do change it, checks who owns what, journals and swaps it in
func commit(rel string, o commitOpts, do func(*current) (change, error)) (*current, change, []hunk, error) {
	l, err := lockFile(rel, o.by)
	if err != nil {
		return nil, change{}, nil, err
	}
	defer l.unlock()
	return commitLocked(rel, o, do)
}

func commitLocked(rel string, o commitOpts, do func(*current) (change, error)) (*current, change, []hunk, error) {
	for try := 0; ; try++ {
		cur, ch, hs, err := commitOnce(rel, o, do)
		// someone wrote it outside the tool in between: start again from what's there now
		if errors.Is(err, errMoved) && try < 50 {
			nap(try)
			continue
		}
		return cur, ch, hs, err
	}
}

func readCurrent(rel, job string) (*current, error) {
	b, there, err := readFile(absPath(rel))
	if err != nil {
		return nil, err
	}
	if bytes.IndexByte(b, 0) >= 0 {
		return nil, refuse("%s is binary", rel)
	}
	c := &current{rel: rel, b: b, there: there, scanned: scan(b, langOf(rel))}
	if c.st, err = loadFile(rel); err != nil {
		return nil, err
	}
	names := append([]string(nil), c.st.Jobs...)
	if job != "" && c.st.addJob(job) {
		names = append(names, job)
	}
	for _, n := range names {
		j, there, err := loadJob(n)
		if err != nil {
			return nil, err
		}
		if there && j.plans(rel) {
			c.jobs = append(c.jobs, j)
		}
	}
	return c, nil
}

func commitOnce(rel string, o commitOpts, do func(*current) (change, error)) (*current, change, []hunk, error) {
	cur, err := readCurrent(rel, o.job)
	if err != nil {
		return nil, change{}, nil, err
	}
	ch, err := do(cur)
	if err != nil {
		return cur, ch, nil, err
	}
	if cur.there && ch.b != nil && bytes.Equal(ch.b, cur.b) {
		return cur, ch, nil, nil
	}
	hs := diff(cur.b, ch.b)
	job := o.job
	if job == "" {
		job = cur.jobOf(o.by)
	}
	after := scan(ch.b, cur.lang)
	if err := cur.allowed(o, hs, after, ch.b); err != nil {
		if !o.dry {
			note := entry{At: now(), By: o.by, Kind: "refused", File: rel, Why: firstLine(err.Error())}
			if e := withJob(job, o.by, func() error { return appendJournal(job, note) }); e != nil {
				err = errors.Join(err, e)
			}
		}
		return cur, ch, hs, err
	}
	if o.dry {
		return cur, ch, hs, nil
	}
	return cur, ch, hs, cur.write(o, job, ch, hs, after)
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}

func (c *current) jobOf(by string) string {
	for _, j := range c.jobs {
		for id, cl := range j.Claims {
			if cl.By != by || cl.Done {
				continue
			}
			sl := j.slice(id)
			if sl == nil {
				continue
			}
			for _, f := range sl.Files {
				if samePath(f.Path, c.rel) {
					return j.Job
				}
			}
		}
	}
	return solo
}

func (c *current) allowed(o commitOpts, hs []hunk, after *scanned, b []byte) error {
	if o.whole {
		for _, j := range c.jobs {
			if o.ownJobOK && strings.EqualFold(j.Job, o.job) {
				continue
			}
			whole, keys := j.owners(c.rel)
			ids := map[string]bool{whole: true}
			for _, id := range keys {
				ids[id] = true
			}
			for id := range ids {
				if other := j.heldBy(id, o.by); other != "" {
					return refuse("%s: slice %s of job %s is %s's; release it before the whole file is replaced", c.rel, id, j.Job, other)
				}
			}
		}
	} else {
		for _, h := range hs {
			if err := c.mayTouch(o.by, h); err != nil {
				return err
			}
		}
	}
	if was, is := unbalanced(c.b, c.lang), unbalanced(b, c.lang); was == "" && is != "" && !o.unbalanced {
		return refuse("%s: this edit breaks the brackets: %s. Everyone else edits this file too, so nothing was written (put the whole construct in one call, or --unbalanced)", c.rel, is)
	}
	if o.whole {
		return nil
	}
	had := c.byKey()
	for k, m := range after.byKey() {
		if i := strings.LastIndexByte(k, '#'); i > 0 && had[k] == nil && had[k[:i]] != nil && after.onlyOnce(m) {
			old := had[k[:i]]
			who := ""
			if t := c.st.Members[k[:i]]; t != nil {
				who = fmt.Sprintf(" (%s, %s)", t.By, ago(t.At))
			}
			a, _ := c.lines(old)
			return refuse("%s: %s is already there at line %d%s; use or change that one", c.rel, k[:i], a, who)
		}
	}
	return nil
}

// two of the same would be a mistake
func (s *scanned) onlyOnce(m *member) bool {
	switch s.lang {
	case golang:
		return lastName(m.name) != "init" && lastName(m.name) != "_" && m.kind != "code"
	case python:
		return (m.kind == "method" || m.kind == "type") && s.src[skipSpace(s.src, m.decl, m.end)] != '@'
	case java, kotlin:
		return m.kind == "method" || m.kind == "field" || m.kind == "type"
	}
	return false
}

// a pure insertion or deletion can often be placed several ways ("}\n\nfoo {" + "}"): fine if one of them is outside everyone's members
func (c *current) mayTouch(by string, h hunk) error {
	from := lineOffset(c.b, h.Line)
	p, s := common(h.Old, h.New)
	old, add := h.Old[p:len(h.Old)-s], h.New[p:len(h.New)-s]
	from += p
	err := c.ownedByOther(by, from, from+len(old))
	if err == nil || old != "" && add != "" {
		return err
	}
	t := old + add
	n := len(old)
	try := func(at int) bool { return c.ownedByOther(by, at, at+n) == nil }
	at, x := from, []byte(t)
	for k := 0; k < 4096 && at > 0 && c.b[at-1] == x[len(x)-1]; k++ {
		at--
		x = append([]byte{x[len(x)-1]}, x[:len(x)-1]...)
		if try(at) {
			return nil
		}
	}
	at, x = from, []byte(t)
	for k := 0; k < 4096 && at+n < len(c.b) && c.b[at+n] == x[0]; k++ {
		at++
		x = append(x[1:len(x):len(x)], x[0])
		if try(at) {
			return nil
		}
	}
	return err
}

func (c *current) ownedByOther(by string, from, to int) error {
	for _, j := range c.jobs {
		whole, keys := j.owners(c.rel)
		if other := j.heldBy(whole, by); whole != "" && other != "" {
			return c.taken(j, whole, other, "the file")
		}
		var hit error
		var down func(ms []*member)
		down = func(ms []*member) {
			for _, m := range ms {
				inside := m.start < to && m.end > from
				if from == to {
					inside = m.start < from && from < m.end
				}
				if !inside || hit != nil {
					continue
				}
				if id, ok := keys[m.key]; ok {
					if other := j.heldBy(id, by); other != "" {
						hit = c.taken(j, id, other, m.key)
					}
					continue
				}
				down(m.kids)
			}
		}
		down(c.members)
		if hit != nil {
			return hit
		}
	}
	return nil
}

func (c *current) taken(j *jobState, id, other, what string) error {
	cl := j.Claims[id]
	return refuse("%s: %s is in slice %s of job %s, claimed by %s (%s, last edit %s). Ask %s or the lead; nothing was written", c.rel, what, id, j.Job, other, ago(cl.At), ago(cl.Last), other)
}

func (c *current) write(o commitOpts, job string, ch change, hs []hunk, after *scanned) error {
	p := absPath(c.rel)
	if h := c.st.Hash; h != "" && h != hash(c.b) && c.there {
		c.st.Hash = "" // someone edited outside the tool; the members say where
	}
	touched := c.touched(after)
	e := entry{At: now(), By: o.by, Kind: o.kind, File: c.rel, Keys: touched, Hunks: hs}
	var err error
	if e.Before, err = keepBlob(job, c.b, c.there); err != nil {
		return err
	}
	if e.After, err = keepBlob(job, ch.b, ch.b != nil); err != nil {
		return err
	}
	// first the journal, then the file: a crash in between leaves an entry undo can tell never happened
	err = withJob(job, o.by, func() error {
		j, there, err := loadJob(job)
		if err != nil {
			return err
		}
		if there {
			j.credit(c.rel, o.by, c.byKey(), after)
			if err := j.save(); err != nil {
				return err
			}
		}
		return appendJournal(job, e)
	})
	if err != nil {
		return err
	}
	if ch.b == nil {
		err = removeExact(p, c.b)
	} else {
		err = writeOver(p, c.b, c.there, ch.b)
	}
	if err != nil {
		return err
	}
	had := c.byKey()
	is := after.byKey()
	for _, k := range touched {
		if m := is[k]; m != nil {
			c.st.Members[k] = &touch{hash([]byte(after.text(m))), o.by, job, e.At}
		} else {
			delete(c.st.Members, k)
		}
	}
	for k, m := range had {
		if c.st.Members[k] == nil && is[k] != nil {
			c.st.Members[k] = &touch{Hash: hash([]byte(c.text(m)))}
		}
	}
	c.st.Hash = e.After
	c.st.addJob(job)
	return c.st.save()
}

// leaf members added, changed or gone
func (c *current) touched(after *scanned) []string {
	had, is := c.byKey(), after.byKey()
	var out []string
	for k, m := range is {
		if h := had[k]; len(m.kids) == 0 && (h == nil || c.text(h) != after.text(m)) {
			out = append(out, k)
		}
	}
	for k, m := range had {
		if is[k] == nil && len(m.kids) == 0 {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// new members belong to the slice of the agent that made them
func (j *jobState) credit(rel, by string, had map[string]*member, after *scanned) {
	id := ""
	for _, s := range j.Slices {
		cl := j.Claims[s.ID]
		if cl == nil || cl.By != by || cl.Done {
			continue
		}
		cl.Last = now()
		for _, f := range s.Files {
			if samePath(f.Path, rel) && !f.Whole && !s.Head {
				id = s.ID
			}
		}
	}
	if id == "" {
		return
	}
	_, keys := j.owners(rel)
	for k, m := range after.byKey() {
		if had[k] == nil && keys[k] == "" && len(m.kids) == 0 {
			f := slug(rel)
			if j.Added[f] == nil {
				j.Added[f] = map[string]string{}
			}
			j.Added[f][k] = id
		}
	}
}

func lineOffset(b []byte, line int) int {
	i := 0
	for ; line > 1 && i < len(b); line-- {
		i = lineEnd(b, i)
	}
	return i
}

func common(a, b string) (prefix, suffix int) {
	n := min(len(a), len(b))
	for prefix < n && a[prefix] == b[prefix] {
		prefix++
	}
	for suffix < n-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	return
}

func splitLines(b []byte) []string {
	return strings.SplitAfter(string(b), "\n")
}

// changed runs of lines, smallest set (longest common subsequence)
func diff(a, b []byte) []hunk {
	x, y := splitLines(a), splitLines(b)
	p := 0
	for p < len(x) && p < len(y) && x[p] == y[p] {
		p++
	}
	s := 0
	for s < len(x)-p && s < len(y)-p && x[len(x)-1-s] == y[len(y)-1-s] {
		s++
	}
	mx, my := x[p:len(x)-s], y[p:len(y)-s]
	var out []hunk
	add := func(i, i2, k, k2 int) {
		if i == i2 && k == k2 {
			return
		}
		h := hunk{Line: p + i + 1, Old: strings.Join(mx[i:i2], ""), New: strings.Join(my[k:k2], "")}
		h.Before = strings.Join(y[max(0, p+k-3):p+k], "")
		h.After = strings.Join(y[min(p+k2, len(y)):min(p+k2+3, len(y))], "")
		out = append(out, h)
	}
	n, m := len(mx), len(my)
	if n == 0 || m == 0 || n*m > 16_000_000 {
		add(0, n, 0, m)
		return out
	}
	id := map[string]int32{}
	num := func(ss []string) []int32 {
		r := make([]int32, len(ss))
		for i, s := range ss {
			if _, ok := id[s]; !ok {
				id[s] = int32(len(id))
			}
			r[i] = id[s]
		}
		return r
	}
	nx, ny := num(mx), num(my)
	w := m + 1
	lcs := make([]int32, (n+1)*w)
	for i := n - 1; i >= 0; i-- {
		for k := m - 1; k >= 0; k-- {
			if nx[i] == ny[k] {
				lcs[i*w+k] = lcs[(i+1)*w+k+1] + 1
			} else {
				lcs[i*w+k] = max(lcs[(i+1)*w+k], lcs[i*w+k+1])
			}
		}
	}
	i, k, fi, fk := 0, 0, 0, 0
	for i < n && k < m {
		switch {
		case nx[i] == ny[k]:
			add(fi, i, fk, k)
			i++
			k++
			fi, fk = i, k
		case lcs[(i+1)*w+k] >= lcs[i*w+k+1]:
			i++
		default:
			k++
		}
	}
	add(fi, n, fk, m)
	return out
}
