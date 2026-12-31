package swarm

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

const idle = 15 * time.Minute

func (s *slice) sortedFiles() []string {
	seen := map[string]string{}
	for _, f := range s.Files {
		seen[slug(f.Path)] = f.Path
	}
	var ks []string
	for k := range seen {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for i, k := range ks {
		ks[i] = seen[k]
	}
	return ks
}

func claimSlice(job, id, by string, force bool) (j *jobState, s *slice, took string, err error) {
	if j, err = theJob(job); err != nil {
		return
	}
	if s, err = j.mustSlice(id); err != nil {
		return
	}
	// the same order as an edit: files, then the job. Two jobs can't both take one member
	for _, rel := range s.sortedFiles() {
		l, e := lockFile(rel, by)
		if e != nil {
			return j, s, "", e
		}
		defer l.unlock()
	}
	err = withJob(j.Job, by, func() error {
		if j, err = theJob(job); err != nil {
			return err
		}
		if s, err = j.mustSlice(id); err != nil {
			return err
		}
		if other := j.heldBy(s.ID, by); other != "" {
			c := j.Claims[s.ID]
			last := max(c.At, c.Last)
			if !force {
				hint := ""
				if now()-last > idle.Microseconds() {
					hint = "; idle that long, --force takes it over"
				}
				return refuse("%s of job %s is %s's (claimed %s, last active %s)%s", s.ID, j.Job, other, ago(c.At), ago(last), hint)
			}
			took = other
		}
		if clash, err := j.clash(s, by); err != nil {
			return err
		} else if clash != "" && !force {
			return refuse("%s", clash)
		}
		j.Claims[s.ID] = &claim{By: by, At: now(), Last: now()}
		return j.save()
	})
	return
}

// another job's agent already holds part of the same text
func (j *jobState) clash(s *slice, by string) (string, error) {
	for _, f := range s.Files {
		st, err := loadFile(f.Path)
		if err != nil {
			return "", err
		}
		for _, n := range st.Jobs {
			if strings.EqualFold(n, j.Job) {
				continue
			}
			o, there, err := loadJob(n)
			if err != nil {
				return "", err
			}
			if !there || !o.plans(f.Path) {
				continue
			}
			whole, keys := o.owners(f.Path)
			mine := map[string]bool{}
			for _, k := range f.Keys {
				mine[k] = true
			}
			ids := []string{whole}
			for k, id := range keys {
				if f.Whole || mine[k] {
					ids = append(ids, id)
				}
			}
			for _, id := range ids {
				if other := o.heldBy(id, by); other != "" {
					return fmt.Sprintf("%s: %s holds slice %s of job %s, which has some of the same text", f.Path, other, id, o.Job), nil
				}
			}
		}
	}
	return "", nil
}

func releaseSlice(job, id, by string, done, force bool) (ids []string, err error) {
	err = withJob(job, by, func() error {
		j, err := theJob(job)
		if err != nil {
			return err
		}
		if strings.EqualFold(id, "all") {
			for _, s := range j.Slices {
				if c := j.Claims[s.ID]; c != nil && !c.Done && (c.By == by || force) {
					ids = append(ids, s.ID)
				}
			}
			if len(ids) == 0 {
				return refuse("%s holds nothing in job %s", by, job)
			}
		} else {
			s, err := j.mustSlice(id)
			if err != nil {
				return err
			}
			c := j.Claims[s.ID]
			if c == nil {
				return refuse("nobody holds %s", s.ID)
			}
			if c.By != by && !force {
				return refuse("%s is %s's, not yours", s.ID, c.By)
			}
			ids = append(ids, s.ID)
		}
		for _, id := range ids {
			if done {
				j.Claims[id].Done, j.Claims[id].Last = true, now()
			} else {
				delete(j.Claims, id)
			}
		}
		return j.save()
	})
	return
}

type statusFile struct {
	Path     string   `json:"path"`
	Problems []string `json:"problems,omitempty"`
	Edits    int      `json:"edits"`
	By       []string `json:"by,omitempty"`
}

type jobStatus struct {
	*jobState
	Files   []statusFile `json:"files"`
	Refused []entry      `json:"refused,omitempty"`
	Last    int64        `json:"last"`
}

func (j *jobState) state() (*jobStatus, error) {
	st := &jobStatus{jobState: j, Last: j.Made}
	es, err := readJournal(j.Job)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, s := range j.Slices {
		for _, f := range s.Files {
			names[slug(f.Path)] = f.Path
		}
		if c := j.Claims[s.ID]; c != nil {
			st.Last = max(st.Last, c.At, c.Last)
		}
	}
	edits, by := map[string]int{}, map[string]map[string]bool{}
	for _, e := range es {
		st.Last = max(st.Last, e.At)
		if e.Kind == "refused" {
			st.Refused = append(st.Refused, e)
			continue
		}
		k := slug(e.File)
		names[k] = e.File
		edits[k]++
		if by[k] == nil {
			by[k] = map[string]bool{}
		}
		by[k][e.By] = true
	}
	for k, rel := range names {
		f := statusFile{Path: rel, Edits: edits[k]}
		for b := range by[k] {
			f.By = append(f.By, b)
		}
		sort.Strings(f.By)
		if f.Problems, err = j.problems(rel); err != nil {
			return nil, err
		}
		st.Files = append(st.Files, f)
	}
	sort.Slice(st.Files, func(a, b int) bool { return st.Files[a].Path < st.Files[b].Path })
	return st, nil
}

func (j *jobState) problems(rel string) ([]string, error) {
	c, err := readCurrent(rel, "")
	if err != nil {
		return nil, err
	}
	planned := false
	whole, keys := j.owners(rel)
	for _, s := range j.Slices {
		for _, f := range s.Files {
			planned = planned || samePath(f.Path, rel) && f.Lines != "new"
		}
	}
	if !c.there {
		if planned {
			return []string{"it's gone"}, nil
		}
		return nil, nil
	}
	var out []string
	has := c.byKey()
	var outside []string
	for k, m := range has {
		if t := c.st.Members[k]; t != nil && len(m.kids) == 0 && t.Hash != hash([]byte(c.text(m))) {
			outside = append(outside, k)
		}
	}
	sort.Strings(outside)
	if len(outside) > 0 {
		out = append(out, "changed outside bb swarm: "+few(outside, 8, ", "))
	}
	if planned {
		var gone []string
		for k, id := range keys {
			if has[k] == nil {
				gone = append(gone, k+" ("+id+")")
			}
		}
		sort.Strings(gone)
		if len(gone) > 0 {
			out = append(out, "planned members that are gone or renamed: "+few(gone, 8, ", "))
		}
	}
	for _, o := range c.jobs {
		if o.Job == j.Job {
			continue
		}
		ow, ok := o.owners(rel)
		seen := map[string]bool{}
		add := func(mine, theirs string) {
			a, b := j.Claims[mine], o.Claims[theirs]
			if a == nil || b == nil || a.Done || b.Done || a.By == b.By || seen[mine+"/"+theirs] {
				return
			}
			seen[mine+"/"+theirs] = true
			out = append(out, fmt.Sprintf("%s's %s and %s's %s of job %s hold the same text", a.By, mine, b.By, theirs, o.Job))
		}
		add(whole, ow)
		for k, id := range keys {
			add(id, ow)
			add(id, ok[k])
		}
		for _, id := range ok {
			add(whole, id)
		}
	}
	if u := unbalanced(c.b, c.lang); u != "" {
		out = append(out, "brackets: "+u)
	}
	return out, nil
}

func (t *terminal) status(f *flags) error {
	if err := f.want(0, 1, "status [job]"); err != nil {
		return err
	}
	if len(f.pos) == 0 {
		names, err := jobs()
		if err != nil {
			return err
		}
		if len(names) == 0 {
			t.say("no jobs")
		}
		for _, n := range names {
			j, there, err := loadJob(n)
			if err != nil {
				return err
			}
			st, err := j.state()
			if err != nil {
				return err
			}
			held, done, edits, bad := 0, 0, 0, 0
			for _, c := range j.Claims {
				if c.Done {
					done++
				} else {
					held++
				}
			}
			for _, f := range st.Files {
				edits += f.Edits
				bad += len(f.Problems)
			}
			line := fmt.Sprintf("%-20s %d edits, last activity %s", n, edits, ago(st.Last))
			if there {
				line = fmt.Sprintf("%-20s %d slices: %d done, %d held, %d free; %d edits, last activity %s", n, len(j.Slices), done, held, len(j.Slices)-done-held, edits, ago(st.Last))
			}
			if bad > 0 {
				line += fmt.Sprintf("; %d CONFLICTS", bad)
			}
			t.say("%s", line)
		}
		return nil
	}
	if err := checkJob(f.pos[0]); err != nil {
		return err
	}
	j, there, err := loadJob(f.pos[0])
	if err != nil {
		return err
	}
	st, err := j.state()
	if err != nil {
		return err
	}
	if !there && len(st.Files) == 0 {
		_, err := theJob(f.pos[0])
		return err
	}
	if f.on("json") {
		return t.json(st)
	}
	t.say("job %s, last activity %s", j.Job, ago(st.Last))
	for _, s := range j.Slices {
		who := "free"
		if s.Head {
			who = "shared"
		}
		if c := j.Claims[s.ID]; c != nil {
			last := max(c.At, c.Last)
			who = fmt.Sprintf("%s, %s", c.By, ago(last))
			if c.Done {
				who = "done by " + who
			} else if now()-last > idle.Microseconds() {
				who += " IDLE"
			}
		}
		var fs []string
		for _, f := range s.Files {
			x := f.Path
			if !f.Whole {
				x += ":" + f.Lines
			}
			if f.Lines == "new" {
				x = "part of " + f.Path
				if _, there, _ := readFile(partPath(j.Job, f.Path, s.ID)); there {
					x += " (in)"
				}
			}
			fs = append(fs, x)
		}
		t.say("  %-8s %-28s %s", s.ID, who, few(fs, 6, ", "))
	}
	for _, f := range st.Files {
		if f.Edits > 0 {
			t.say("  %s: %d edits by %s", f.Path, f.Edits, strings.Join(f.By, ", "))
		}
		for _, p := range f.Problems {
			t.say("  CONFLICT %s: %s", f.Path, p)
		}
	}
	if n := len(st.Refused); n > 0 {
		t.say("  %d refused edits, the last:", n)
		for _, e := range st.Refused[max(0, n-5):] {
			t.say("    %s, %s: %s", e.By, ago(e.At), e.Why)
		}
	}
	return nil
}
