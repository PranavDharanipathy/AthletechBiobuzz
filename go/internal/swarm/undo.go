package swarm

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

// only while it still is what we think it is
func removeExact(p string, was []byte) error {
	b, there, err := readFile(p)
	if err != nil || !there {
		return err
	}
	if !bytes.Equal(b, was) {
		return errMoved
	}
	return patiently(func() error { return os.Remove(p) })
}

// text of the file before the job, and the hash the job left it with; foreign: someone else's change sits in between
func chain(es []entry, rel, cur string) (origin, left, foreign string, any bool) {
	var mine []entry
	for _, e := range es {
		if e.Kind == "refused" || !samePath(e.File, rel) {
			continue
		}
		if e.Kind == "undo" {
			mine = nil
			continue
		}
		mine = append(mine, e)
	}
	if len(mine) == 0 {
		return "", "", "", false
	}
	origin, left = mine[0].Before, mine[0].Before
	for i, e := range mine {
		next := cur
		if i+1 < len(mine) {
			next = mine[i+1].Before
		}
		switch {
		case e.Before != left:
			foreign = fmt.Sprintf("changed outside the job before %s's edit %s", e.By, ago(e.At))
		case next != e.After && next == e.Before:
			continue // journaled, but the process died before it wrote
		}
		left = e.After
	}
	if cur != left && foreign == "" {
		last := mine[len(mine)-1]
		foreign = fmt.Sprintf("changed since the job's last edit (%s, %s)", last.By, ago(last.At))
	}
	return origin, left, foreign, true
}

func whoLeft(rel, cur, not string) string {
	names, err := jobs()
	if err != nil {
		return ""
	}
	for _, n := range names {
		if n == not {
			continue
		}
		es, err := readJournal(n)
		if err != nil {
			continue
		}
		for _, e := range es {
			if e.After == cur && samePath(e.File, rel) {
				return fmt.Sprintf(" by %s in job %s", e.By, n)
			}
		}
	}
	return ""
}

func journalFiles(es []entry) []string {
	seen := map[string]string{}
	for _, e := range es {
		if e.Kind != "refused" {
			seen[slug(e.File)] = e.File
		}
	}
	var out []string
	for _, f := range seen {
		out = append(out, f)
	}
	sort.Slice(out, func(i, k int) bool { return slug(out[i]) < slug(out[k]) })
	return out
}

type undone struct {
	rel, what string
}

// puts every file back as it was before the job; all of them or none, unless partial
func undo(job, by string, partial bool) (done []undone, kept []undone, err error) {
	es, err := readJournal(job)
	if err != nil {
		return nil, nil, err
	}
	files := journalFiles(es)
	for _, rel := range files {
		l, err := lockFile(rel, by)
		if err != nil {
			return nil, nil, err
		}
		defer l.unlock()
	}
	// nobody can add to these files' history now
	if es, err = readJournal(job); err != nil {
		return nil, nil, err
	}
	type back struct {
		cur    *current
		origin string
		b      []byte
	}
	var backs []back
	for _, rel := range files {
		c, err := readCurrent(rel, "")
		if err != nil {
			return nil, nil, err
		}
		h := absent
		if c.there {
			h = hash(c.b)
		}
		origin, _, foreign, any := chain(es, rel, h)
		if !any || origin == h {
			continue
		}
		if foreign != "" {
			kept = append(kept, undone{rel, foreign + whoLeft(rel, h, job)})
			continue
		}
		b, _, err := blob(job, origin)
		if err != nil {
			return nil, nil, err
		}
		backs = append(backs, back{c, origin, b})
	}
	if len(kept) > 0 && !partial {
		return nil, kept, nil
	}
	for _, x := range backs {
		ch := change{b: x.b}
		if x.origin == absent {
			ch.b = nil
		} else if ch.b == nil {
			ch.b = []byte{}
		}
		e := x.cur.write(commitOpts{by: by, kind: "undo"}, job, ch, nil, scan(ch.b, x.cur.lang))
		if errors.Is(e, errMoved) {
			kept = append(kept, undone{x.cur.rel, "changed outside bb swarm just now"})
			continue
		}
		if e != nil {
			return done, kept, e
		}
		what := "restored"
		if ch.b == nil {
			what = "removed (the job made it)"
		}
		done = append(done, undone{x.cur.rel, what})
	}
	return done, kept, nil
}

// a file's edits without the ones that were journaled when the process died before it wrote
func happened(es []entry, rel, cur string) (out []entry) {
	for _, e := range es {
		if e.Kind != "refused" && samePath(e.File, rel) {
			out = append(out, e)
		}
	}
	all := out
	out = nil
	for i, e := range all {
		next := cur
		if i+1 < len(all) {
			next = all[i+1].Before
		}
		if next != e.After && next == e.Before {
			continue
		}
		out = append(out, e)
	}
	return
}

// takes one agent's edits back out and leaves everyone else's
func undoAgent(job, who, by string) (done []undone, kept []undone, err error) {
	es, err := readJournal(job)
	if err != nil {
		return nil, nil, err
	}
	for _, rel := range journalFiles(es) {
		n := 0
		// ownership doesn't stop it: by acts for who
		o := commitOpts{by: who, job: job, kind: "undo of " + who + " by " + by}
		_, _, _, err := commit(rel, o, func(c *current) (change, error) {
			n = 0
			es, err := readJournal(job)
			if err != nil {
				return change{}, err
			}
			var mine []entry
			for _, e := range happened(es, rel, hash(c.b)) {
				if e.Kind == "undo" {
					mine = nil
				} else if strings.HasPrefix(e.Kind, "undo of "+who+" ") {
					mine = nil
				} else if e.By == who && e.Before != e.After {
					mine = append(mine, e)
				}
			}
			b := string(c.b)
			for i := len(mine) - 1; i >= 0; i-- {
				if mine[i].Before == absent {
					return change{}, refuse("%s made this file; undo the whole job or delete it yourself", who)
				}
				hs := mine[i].Hunks
				for k := len(hs) - 1; k >= 0; k-- {
					at := place(b, hs[k])
					if at < 0 {
						return change{}, refuse("their change at line %d (%s) has been edited over since", hs[k].Line, ago(mine[i].At))
					}
					b = b[:at] + hs[k].Old + b[at+len(hs[k].New):]
				}
				n++
			}
			return change{b: []byte(b)}, nil
		})
		var r refusal
		switch {
		case errors.As(err, &r):
			kept = append(kept, undone{rel, r.msg})
		case err != nil:
			return done, kept, err
		case n > 0:
			done = append(done, undone{rel, fmt.Sprintf("took %d edits of %s out", n, who)})
		}
	}
	return done, kept, nil
}

// where a hunk's new text is now: with its neighbours, else alone if there's only one such text
func place(b string, h hunk) int {
	for _, t := range [][2]string{{h.Before, h.After}, {h.Before, ""}, {"", h.After}, {"", ""}} {
		full := t[0] + h.New + t[1]
		if strings.TrimSpace(full) == "" || h.New == "" && (t[0] == "" || t[1] == "") {
			continue
		}
		if at := allOf(b, full); len(at) == 1 {
			return at[0] + len(t[0])
		}
	}
	return -1
}
