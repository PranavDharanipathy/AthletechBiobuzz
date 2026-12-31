package swarm

import (
	"errors"
	"fmt"
	"go/parser"
	gotoken "go/token"
	"sort"
	"strconv"
	"strings"
)

func (t *terminal) plan(f *flags) error {
	if err := f.want(2, -1, "plan <job> <file>... [--agents N] [--again]"); err != nil {
		return err
	}
	if err := checkJob(f.pos[0]); err != nil {
		return err
	}
	n := 0
	if a := f.get("agents"); a != "" {
		var err error
		if n, err = strconv.Atoi(a); err != nil || n < 1 || n > 200 {
			return usageError{"--agents is a number from 1 to 200"}
		}
	}
	rels, err := filePaths(f.pos[1:])
	if err != nil {
		return err
	}
	j, err := plan(f.pos[0], rels, n, f.on("again"))
	if err != nil {
		return err
	}
	if f.on("json") {
		return t.json(j)
	}
	printPlan(t.out, j)
	return nil
}

func theJob(job string) (*jobState, error) {
	if err := checkJob(job); err != nil {
		return nil, err
	}
	j, there, err := loadJob(job)
	if err == nil && !there {
		names, _ := jobs()
		err = refuse("no plan for job %s (jobs: %s)", job, strings.Join(names, ", "))
	}
	return j, err
}

func (j *jobState) mustSlice(id string) (*slice, error) {
	s := j.slice(id)
	if s == nil {
		var ids []string
		for _, s := range j.Slices {
			ids = append(ids, s.ID)
		}
		return nil, refuse("job %s has no slice %s (%s)", j.Job, id, strings.Join(ids, ", "))
	}
	return s, nil
}

func (t *terminal) slice(f *flags) error {
	if err := f.want(2, 2, "slice <job> <slice>"); err != nil {
		return err
	}
	j, err := theJob(f.pos[0])
	if err != nil {
		return err
	}
	s, err := j.mustSlice(f.pos[1])
	if err != nil {
		return err
	}
	if f.on("json") {
		return t.json(s)
	}
	t.printMine(j, s)
	return nil
}

func (t *terminal) printMine(j *jobState, s *slice) {
	printSlice(t.out, j, s, 0)
	for _, x := range s.Files {
		if x.Lines == "new" {
			t.say("  part %s of %s, to write:\n    %s", s.ID, x.Path, strings.Join(x.Sigs, "\n    "))
			continue
		}
		if b, there, _ := readFile(absPath(x.Path)); there && hash(b) != x.Hash {
			t.say("  %s changed since the plan; bb swarm read %s <member> has the lines as they are now", x.Path, x.Path)
		}
	}
}

func (t *terminal) claim(f *flags) error {
	if err := f.want(2, 2, "claim <job> <slice> --by <name>"); err != nil {
		return err
	}
	by, err := f.by()
	if err != nil {
		return err
	}
	j, err := theJob(f.pos[0])
	if err != nil {
		return err
	}
	j, s, took, err := claimSlice(j.Job, f.pos[1], by, f.on("force"))
	if err != nil {
		return err
	}
	if took != "" {
		t.say("taken over from %s", took)
	}
	t.say("%s of job %s is %s's", s.ID, j.Job, by)
	t.printMine(j, s)
	return nil
}

func (t *terminal) release(f *flags) error {
	if err := f.want(2, 2, "release <job> <slice|all> --by <name> [--done]"); err != nil {
		return err
	}
	by, err := f.by()
	if err != nil {
		return err
	}
	j, err := theJob(f.pos[0])
	if err != nil {
		return err
	}
	ids, err := releaseSlice(j.Job, f.pos[1], by, f.on("done"), f.on("force"))
	if err != nil {
		return err
	}
	word := "released"
	if f.on("done") {
		word = "done"
	}
	t.say("%s: %s", word, strings.Join(ids, ", "))
	return nil
}

func (t *terminal) read(f *flags) error {
	if err := f.want(1, 2, "read <file> [member]"); err != nil {
		return err
	}
	rel, err := filePath(f.pos[0])
	if err != nil {
		return err
	}
	c, err := readCurrent(rel, "")
	if err != nil {
		return err
	}
	if !c.there {
		return refuse("%s doesn't exist", rel)
	}
	from, text := 1, string(c.b)
	if len(f.pos) > 1 {
		m, err := c.find(f.pos[1])
		if err != nil {
			return err
		}
		a, z := c.lines(m)
		from, text = a, c.text(m)
		t.say("%s  %s:%d-%d  --was %s%s", m.key, rel, a, z, hash([]byte(text))[:8], c.lastTouch(a, z))
		//whole lines: what's copied from here goes back in where it was
		if from := lineStart(c.b, m.start); blankLine(c.b[from:m.start]) {
			text = string(c.b[from:m.end])
		}
	}
	for i, l := range strings.Split(strings.TrimSuffix(lf(text), "\n"), "\n") {
		t.say("%6d\t%s", from+i, l)
	}
	return nil
}

func (t *terminal) options(f *flags, kind string) (rel string, o commitOpts, err error) {
	if o.by, err = f.by(); err != nil {
		return
	}
	if o.job = f.get("job"); o.job != "" {
		if err = checkJob(o.job); err != nil {
			return
		}
	}
	o.kind, o.dry, o.unbalanced = kind, f.on("dry"), f.on("unbalanced")
	rel, err = filePath(f.pos[0])
	return
}

func (t *terminal) edit(f *flags) error {
	if err := f.want(1, 1, "edit <file> --by <name> [--job J] < edits\n"+editHelp); err != nil {
		return err
	}
	rel, o, err := t.options(f, "edit")
	if err != nil {
		return err
	}
	in, err := t.text(f)
	if err != nil {
		return err
	}
	es, err := parseEdits(in)
	if err != nil {
		return usageError{err.Error()}
	}
	if len(es) == 0 {
		return usageError{"no edits\n" + editHelp}
	}
	cur, ch, hs, err := commit(rel, o, func(c *current) (change, error) { return c.apply(es) })
	if err != nil {
		return err
	}
	t.wrote(cur, ch, hs, o)
	return nil
}

func (t *terminal) replaceMember(f *flags) error {
	if err := f.want(2, 2, "replace-member <file> <member> --by <name> [--was id] < text"); err != nil {
		return err
	}
	rel, o, err := t.options(f, "replace "+f.pos[1])
	if err != nil {
		return err
	}
	in, err := t.text(f)
	if err != nil {
		return err
	}
	cur, ch, hs, err := commit(rel, o, func(c *current) (change, error) { return c.replaceMember(f.pos[1], f.get("was"), o.by, in) })
	if err != nil {
		return err
	}
	t.wrote(cur, ch, hs, o)
	return nil
}

func (t *terminal) wrote(cur *current, ch change, hs []hunk, o commitOpts) {
	if len(hs) == 0 {
		t.say("%s: already like that, nothing written", cur.rel)
		return
	}
	var at []string
	off := 0
	for _, h := range hs {
		n := strings.Count(h.New, "\n")
		if h.New != "" && !strings.HasSuffix(h.New, "\n") {
			n++
		}
		from := h.Line + off
		if n > 1 {
			at = append(at, fmt.Sprintf("%d-%d", from, from+n-1))
		} else {
			at = append(at, fmt.Sprint(from))
		}
		off += strings.Count(h.New, "\n") - strings.Count(h.Old, "\n")
	}
	word := "written"
	if o.dry {
		word = "would be written"
	}
	t.say("%s: %s, now lines %s%s", cur.rel, word, few(at, 12, ", "), ch.note)
	if cur.lang == golang && goError(cur.b) == "" {
		if e := goError(ch.b); e != "" {
			t.say("it doesn't parse now: %s", e)
		}
	}
	if stray := cur.stray(o.by, o.job, scan(ch.b, cur.lang)); len(stray) > 0 {
		t.say("not in your slice, but nobody holds it: %s", few(stray, 8, ", "))
	}
}

func goError(b []byte) string {
	_, err := parser.ParseFile(gotoken.NewFileSet(), "", b, parser.SkipObjectResolution)
	if err == nil {
		return ""
	}
	return firstLine(err.Error())
}

// planned members the edit changed that sit in a slice by hasn't claimed
func (c *current) stray(by, job string, after *scanned) []string {
	var out []string
	for _, j := range c.jobs {
		if job != "" && !strings.EqualFold(job, j.Job) {
			continue
		}
		whole, keys := j.owners(c.rel)
		for _, k := range c.touched(after) {
			id := keys[k]
			if id == "" {
				id = whole
			}
			s := j.slice(id)
			if s == nil || s.Head {
				continue
			}
			if cl := j.Claims[id]; cl == nil || cl.By != by {
				out = append(out, k+" ("+id+")")
			}
		}
	}
	return out
}

func (t *terminal) parts(f *flags) error {
	if err := f.want(2, 2, "parts <job> <file> [--contract] [--put <part> --by <name>]"); err != nil {
		return err
	}
	job := f.pos[0]
	if err := checkJob(job); err != nil {
		return err
	}
	rel, err := filePath(f.pos[1])
	if err != nil {
		return err
	}
	if f.on("contract") {
		in, err := t.text(f)
		if err != nil {
			return err
		}
		if _, err := setContract(job, rel, f.get("by"), in); err != nil {
			return err
		}
	}
	j, _, err := loadJob(job)
	if err != nil {
		return err
	}
	l, err := loadLayout(j, rel)
	if err != nil {
		return err
	}
	if id := f.get("put"); id != "" {
		by, err := f.by()
		if err != nil {
			return err
		}
		in, err := t.text(f)
		if err != nil {
			return err
		}
		var notes []string
		err = withJob(job, by, func() error {
			if j, _, err = loadJob(job); err != nil {
				return err
			}
			if notes, err = putPart(j, l, id, by, in); err != nil {
				return err
			}
			if s := j.slice(id); s != nil {
				if j.Claims[s.ID] == nil || j.Claims[s.ID].Done {
					j.Claims[s.ID] = &claim{By: by, At: now()}
				}
				j.Claims[s.ID].Last = now()
			}
			return j.save()
		})
		if err != nil {
			return err
		}
		t.say("part %s is in%s", id, noteList(notes))
		return nil
	}
	if f.on("json") {
		return t.json(j.Slices)
	}
	printParts(t.out, j, l)
	return nil
}

func noteList(ns []string) string {
	if len(ns) == 0 {
		return ""
	}
	return "\nnote: " + strings.Join(ns, "\nnote: ")
}

func (t *terminal) weave(f *flags) error {
	if err := f.want(2, 2, "weave <job> <file> --by <name> [--check] [--over]"); err != nil {
		return err
	}
	by, err := f.by()
	if err != nil {
		return err
	}
	if err := checkJob(f.pos[0]); err != nil {
		return err
	}
	rel, err := filePath(f.pos[1])
	if err != nil {
		return err
	}
	j, _, err := loadJob(f.pos[0])
	if err != nil {
		return err
	}
	l, err := loadLayout(j, rel)
	if err != nil {
		return err
	}
	w, err := weave(j, l)
	if err != nil {
		return err
	}
	if len(w.missing) > 0 {
		var who []string
		for _, id := range w.missing {
			if c := j.Claims[id]; c != nil {
				id += " (" + c.By + ", " + ago(max(c.At, c.Last)) + ")"
			}
			who = append(who, id)
		}
		w.problems = append([]string{"not in yet: " + strings.Join(who, ", ")}, w.problems...)
	}
	if len(w.problems) > 0 {
		return refuse("%s: not woven\n  %s", rel, strings.Join(w.problems, "\n  "))
	}
	if f.on("check") {
		t.say("%s: %d parts fit, %d lines%s", rel, len(l.parts()), strings.Count(string(w.b), "\n"), noteList(w.notes))
		return nil
	}
	hs, err := w.write(j, l, by, f.on("over"))
	if err != nil {
		return err
	}
	word := "written"
	if len(hs) == 0 {
		word = "already like that"
	}
	t.say("%s: %d parts woven, %d lines, %s%s", rel, len(l.parts()), strings.Count(string(w.b), "\n"), word, noteList(w.notes))
	return nil
}

func (t *terminal) log(f *flags) error {
	if err := f.want(1, 1, "log <job>"); err != nil {
		return err
	}
	if err := checkJob(f.pos[0]); err != nil {
		return err
	}
	es, err := readJournal(f.pos[0])
	if err != nil {
		return err
	}
	if f.on("json") {
		return t.json(es)
	}
	if len(es) == 0 {
		t.say("job %s has no journal", f.pos[0])
	}
	for _, e := range es {
		what := few(e.Keys, 6, ", ")
		if e.Kind == "refused" {
			what = e.Why
		}
		t.say("%-10s %-14s %-10s %s  %s", ago(e.At), e.By, e.Kind, e.File, what)
	}
	return nil
}

func (t *terminal) undo(f *flags) error {
	if err := f.want(1, 1, "undo <job> --by <name> [--agent <name>] [--partial]"); err != nil {
		return err
	}
	by, err := f.by()
	if err != nil {
		return err
	}
	job := f.pos[0]
	if err := checkJob(job); err != nil {
		return err
	}
	if es, err := readJournal(job); err != nil {
		return err
	} else if len(journalFiles(es)) == 0 {
		return refuse("job %s changed nothing", job)
	}
	var done, kept []undone
	if who := f.get("agent"); who != "" {
		done, kept, err = undoAgent(job, who, by)
	} else {
		done, kept, err = undo(job, by, f.on("partial"))
	}
	for _, u := range done {
		t.say("%s: %s", u.rel, u.what)
	}
	var left []string
	for _, u := range kept {
		left = append(left, u.rel+": "+u.what)
	}
	sort.Strings(left)
	if len(kept) > 0 {
		msg := "left alone:\n  " + strings.Join(left, "\n  ")
		if len(done) == 0 && f.get("agent") == "" {
			msg = "nothing was undone, someone else's work would go with it:\n  " + strings.Join(left, "\n  ") + "\n--partial undoes the rest"
		}
		err = errors.Join(err, refuse("%s", msg))
	}
	if err == nil && len(done) == 0 {
		t.say("every file already is as it was before job %s", job)
	}
	return err
}
