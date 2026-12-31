package review

import (
	"regexp"
	"strings"
)

// only make sense against a diff, so never in the baseline
var diffOnly = map[string]bool{"constant-undoc": true, "not-recorded": true}

var copies = regexp.MustCompile(`^(set|copy|from|like|use|load|reset|clear|apply|configure|<init>)`)

func diffRules(p *program, d *diffSet) []Finding {
	r := &rules{p: p, assigned: map[any]bool{}, conds: map[*method]map[any]bool{}, par: map[*node]*node{}}
	docs := ""
	for path, f := range d.files {
		if !strings.HasSuffix(path, ".md") {
			continue
		}
		for _, h := range f.hunks {
			docs += strings.Join(h.new, "\n") + "\n"
		}
	}
	rec := ""
	for _, f := range p.files {
		if f.inDir("Utility/Recording/RobotRecording") {
			rec = f.src
		}
	}
	for _, f := range p.files {
		fd := d.files[f.path]
		if fd == nil || !strings.HasPrefix(f.path, srcRoot) {
			continue
		}
		r.f = f
		if f.inDir("Constants/") && !strings.Contains(f.path, "TunedConstants") && !f.inDir("Constants/Autos") && !fd.added {
			r.undocumented(fd, docs)
		}
		if f.inDir("Systems/") {
			r.notRecorded(fd, rec)
		}
	}
	return r.out
}

func (r *rules) undocumented(fd *fileDiff, docs string) {
	was := map[string]string{}
	for _, h := range fd.hunks {
		for _, l := range h.old {
			if !strings.Contains(l, "=") {
				continue
			}
			f := parseFile("old", "class Old {\n"+l+"\n}")
			for _, c := range f.classes {
				for _, x := range c.fields {
					was[x.name] = strings.Join(strings.Fields(f.text(x.init)), "")
				}
			}
		}
	}
	var said []string
	line := int32(0)
	for _, c := range r.f.classes {
		for _, f := range c.fields {
			//a whole table is told apart by its md, not by name
			if !f.mods.static || !f.mods.public || f.init == nil || was[f.name] == "" || len(f.init.kids) > 1 && f.init.k != kBinary || f.init.k == kNew || !fd.touches(int(f.line), int(f.line)) {
				continue
			}
			now := r.text(f.init)
			if strings.Join(strings.Fields(now), "") == was[f.name] || hasWord(docs, f.name) || r.saidHere(fd, int(f.line)) || !strings.ContainsAny(now+was[f.name], "0123456789") {
				continue
			}
			if line == 0 {
				line = f.line
			}
			said = append(said, f.name+" "+short(was[f.name])+" -> "+short(now))
		}
	}
	if len(said) > 0 {
		r.hit("constant-undoc", line, nil, 70, "changed and named in no md of this diff: "+strings.Join(said, ", "), "The next agent can't tell a measured value from a guess and tunes over it. One line in REALITY.md, DEV_NOTES.md or evolution/ says where it came from.")
	}
}

// a comment written with the change, on the line or right above it, says why too
func (r *rules) saidHere(fd *fileDiff, line int) bool {
	for l := line; l >= max(1, line-3); l-- {
		if r.f.comments[int32(l)] != "" && fd.touches(l, l) {
			return true
		}
		if l < line && !strings.HasPrefix(strings.TrimSpace(r.f.lines[l-1]), "//") {
			return false
		}
	}
	return false
}

// a setting read from Constants every loop: the Constants are in the log's meta already
func (r *rules) onlyCopies(f *field) bool {
	for _, v := range f.values {
		if _, lit := litVal(v); lit || v.k == kLit || isNaNLit(v) {
			continue
		}
		if g := v.field(); g == nil || !isConst(g) {
			return false
		}
	}
	return true
}

// new numbers the control code keeps that no log will show
func (r *rules) notRecorded(fd *fileDiff, rec string) {
	for _, c := range r.f.classes {
		if !hasWord(rec, c.name) {
			continue
		}
		var said []string
		line := int32(0)
		for _, f := range c.fields {
			if f.mods.static || f.mods.final || f.mods.private || f.t == nil || f.t.dims > 0 || !prims[f.t.name] || !fd.touches(int(f.line), int(f.line)) || strings.Contains(rec, "."+f.name) {
				continue
			}
			moved := false
			for _, h := range fd.hunks {
				for _, l := range h.old {
					moved = moved || hasWord(l, f.name)
				}
			}
			//a getter the recorder calls
			for _, m := range f.readers {
				moved = moved || strings.Contains(rec, "."+m.name+"(") && len(m.params) == 0
			}
			every := false
			for _, w := range f.writers {
				every = every || w.every && !copies.MatchString(w.name)
			}
			if every && !moved && !r.onlyCopies(f) {
				if line == 0 {
					line = f.line
				}
				said = append(said, f.name)
			}
		}
		if len(said) > 0 {
			r.hit("not-recorded", line, nil, 65, c.name+" changes these every loop and RobotRecording has no channel for them: "+strings.Join(said, ", "), "When one of them misbehaves in a match no log shows it.")
		}
	}
}
