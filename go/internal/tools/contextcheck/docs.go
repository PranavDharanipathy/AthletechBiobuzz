package contextcheck

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"biobuzz/internal/tools/testguard/ngit"
	"biobuzz/internal/tools/testguard/pytext"
)

var newGuides = []string{"CONTEXT.md", "ARCHITECTURE.md", "FTC.md", "SIMS.md", reality, "EVOLUTION.md", "STRATEGY.md", "MATCH_REVIEW.md", "LOGS.md"}

const (
	indexStart = "<!-- DOC INDEX START (" + self + " index) -->"
	indexEnd   = "<!-- DOC INDEX END -->"

	knowledge       = "evolution"
	knowledgeBudget = 120
	rootBudget      = 150
	localBudget     = 60
)

var (
	indexSkip  = []string{"FtcRobotController/", "doc/", "logs/", ".claude/", "libs/"}
	legacyLong = []string{"Vision/README.md", "SYSTEM_EVOLUTION.md"}
	notFiles   = []string{"findings.md", "NAME.md"} // written by the robot / a template name
	noMdOK     = "Tuners/pedro"                     // vendor tuning procedures
)

type report struct{ errs, warns []string }

func (r *report) err(f string, a ...any)  { r.errs = append(r.errs, fmt.Sprintf(f, a...)) }
func (r *report) warn(f string, a ...any) { r.warns = append(r.warns, fmt.Sprintf(f, a...)) }

var (
	learnedRe = regexp.MustCompile(`(?m)^learned-through: (\d{4}-\d{2}-\d{2})`)
	sourcesRe = regexp.MustCompile(`(?m)^sources: (.+)$`)
	linkRe    = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	tickRe    = regexp.MustCompile("`([\\p{L}\\p{N}_./-]+\\.md)`")
)

func (t *tree) unlearned() (r report) {
	list, err := os.ReadDir(t.root + "/" + knowledge)
	if err != nil {
		r.err("missing %s/", knowledge)
		return r
	}
	routed, err := t.text("EVOLUTION.md")
	if err != nil {
		r.err("%v", err)
	}
	list = slices.DeleteFunc(list, func(e os.DirEntry) bool { return !strings.HasSuffix(e.Name(), ".md") })
	each := make([]report, len(list))
	ngit.Each(len(list), func(i int) { each[i] = t.lessons(list[i].Name(), routed) })
	for _, e := range each {
		r.errs, r.warns = append(r.errs, e.errs...), append(r.warns, e.warns...)
	}
	return r
}

func (t *tree) lessons(name, routed string) (r report) {
	rel := knowledge + "/" + name
	text, err := t.text(rel)
	if err != nil {
		r.err("%v", err)
		return r
	}
	if !strings.Contains(routed, name) {
		r.warn("%s not indexed in EVOLUTION.md", rel)
	}
	if n := strings.Count(text, "\n"); n > knowledgeBudget {
		r.warn("%s: %d lines > %d, merge or supersede old lessons", rel, n, knowledgeBudget)
	}
	when, sources := learnedRe.FindStringSubmatch(text), sourcesRe.FindStringSubmatch(text)
	if when == nil || sources == nil {
		r.err(`%s needs "learned-through: YYYY-MM-DD" and "sources: dir, dir" lines`, rel)
		return r
	}
	day, err := time.ParseInLocation("2006-01-02", when[1], time.Local)
	if err != nil {
		r.err("%s: learned-through %s is no date", rel, when[1])
		return r
	}
	since := day.Add(24 * time.Hour)
	for src := range strings.SplitSeq(sources[1], ",") {
		// "logs/RobotLog (through 20280611-213906)": runs up to that one are learned
		src, note, _ := strings.Cut(pytext.Strip(src), " (")
		through, _ := strings.CutPrefix(strings.TrimSuffix(note, ")"), "through ")
		if through == note {
			through = ""
		}
		dir := pytext.Join(t.root, src)
		var fresh []string
		for _, e := range t.folder(dir) {
			if e.at.After(since) && e.name > through {
				fresh = append(fresh, e.name)
			}
		}
		if len(fresh) > 0 {
			more := ""
			if len(fresh) > 3 {
				more = " ..."
			}
			r.warn("%s: %d unlearned in %s (%s%s): read them, update the lessons, bump learned-through", rel, len(fresh), src, strings.Join(fresh[:min(3, len(fresh))], ", "), more)
		}
	}
	return r
}

func (t *tree) docs() ([]string, error) {
	return t.git.Listed(t.disk(), func(p string) bool {
		if strings.HasPrefix(p, "go/") && (strings.HasSuffix(p, ".txt") || strings.Contains(p, "/testdata/")) {
			return false // embedded help and test data
		}
		return (strings.HasSuffix(p, ".md") || strings.HasSuffix(p, ".txt")) && !slices.ContainsFunc(indexSkip, func(s string) bool { return strings.HasPrefix(p, s) })
	})
}

func dirOf(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}

func indexText(docs []string) string {
	lines := []string{indexStart, ""}
	last := ""
	for _, n := range docs {
		d := dirOf(n)
		if d == "" {
			d = "(root)"
		}
		if d != last {
			lines = append(lines, "- **"+d+"**")
			last = d
		}
		lines = append(lines, fmt.Sprintf("  - [%s](./%s)", path.Base(n), linkTo.Replace(n)))
	}
	return strings.Join(append(lines, "", indexEnd), "\n")
}

// what would end a link early
var linkTo = strings.NewReplacer("%", "%25", " ", "%20", "(", "%28", ")", "%29", "#", "%23")

func (t *tree) currentIndex() (index, text string, ok bool, err error) {
	if text, err = t.text("AGENTS.md"); err != nil {
		return "", "", false, err
	}
	i, j := strings.Index(text, indexStart), strings.Index(text, indexEnd)
	if i < 0 || j < i {
		return "", text, false, nil
	}
	return text[i : j+len(indexEnd)], text, true, nil
}

func (t *tree) indexIsFresh() (r report) {
	old, _, ok, err := t.currentIndex()
	if err != nil { // the guides say it's missing
		return r
	}
	if !ok {
		r.err("AGENTS.md has no doc index markers")
		return r
	}
	docs, err := t.docs()
	if err != nil {
		r.err("doc index: %v", err)
	} else if old != indexText(docs) {
		r.warn("AGENTS.md doc index is stale (a md/txt was added, moved or deleted): %s index", self)
	}
	return r
}

func (t *tree) writeIndex(out io.Writer) error {
	old, text, ok, err := t.currentIndex()
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("AGENTS.md has no index markers")
	}
	docs, err := t.docs()
	if err != nil {
		return err
	}
	if err := os.WriteFile(t.root+"/AGENTS.md", []byte(strings.ReplaceAll(text, old, indexText(docs))), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(out, "AGENTS.md index: %d docs\n", len(docs))
	return nil
}

func (t *tree) guides() (r report) {
	all := append(slices.Clone(newGuides), "AGENTS.md", "AGENTOPS.md")
	mds := t.mds()
	each := make([]report, len(all))
	ngit.Each(len(all), func(i int) { each[i] = t.guide(all[i], i < len(newGuides), mds) })
	for _, e := range each {
		r.errs, r.warns = append(r.errs, e.errs...), append(r.warns, e.warns...)
	}
	return r
}

func (t *tree) guide(g string, short bool, mds []string) (r report) {
	text, err := t.text(g)
	if err != nil {
		r.err("missing guide %s", g)
		return r
	}
	for _, m := range append(linkRe.FindAllStringSubmatch(text, -1), tickRe.FindAllStringSubmatch(text, -1)...) {
		if !strings.Contains(m[1], "...") && !t.resolves(m[1], mds) {
			r.err("%s: broken doc link %s", g, m[1])
		}
	}
	if n := strings.Count(text, "\n"); short && n > rootBudget {
		r.warn("%s: %d lines > %d, split it", g, n, rootBudget)
	}
	return r
}

var linkBases = []string{"", "/" + tc, "/" + tc + "/Systems", "/" + tc + "/Tuners"}

func (t *tree) resolves(target string, mds []string) bool {
	target = pytext.Before(target, "#")
	if target == "" || strings.Contains(target, "://") || slices.Contains(notFiles, target) {
		return true
	}
	spelled := []string{target}
	if s, err := url.PathUnescape(target); err == nil && s != target {
		spelled = append(spelled, s)
	}
	for _, target := range spelled {
		for _, base := range linkBases {
			if !strings.HasPrefix(target, "/") && t.known()[strings.TrimPrefix(path.Join(base, target), "/")] {
				return true
			}
		}
		for _, base := range linkBases {
			if _, err := os.Stat(pytext.Join(t.root+base, target)); err == nil {
				return true
			}
		}
	}
	return !strings.Contains(target, "/") && slices.ContainsFunc(mds, func(m string) bool { return strings.HasSuffix(m, "/"+target) })
}

func (t *tree) localMds() (r report) {
	context, err1 := t.text("CONTEXT.md")
	agents, err2 := t.text("AGENTS.md")
	if err := errors.Join(err1, err2); err != nil {
		r.err("%v", err)
	}
	for _, md := range t.mds() {
		if !strings.HasPrefix(md, tc) {
			continue
		}
		text, err := t.text(md)
		if err != nil {
			r.err("%v", err)
			continue
		}
		if n := strings.Count(text, "\n"); n > localBudget && !slices.ContainsFunc(legacyLong, func(l string) bool { return strings.HasSuffix(md, l) }) {
			r.warn("%s: %d lines > %d", md, n, localBudget)
		}
		if b := path.Base(md); !strings.Contains(context, b) && !strings.Contains(agents, b) {
			r.warn("%s is not routed from CONTEXT.md or AGENTS.md", md)
		}
	}
	return r
}

func (t *tree) systemsHaveMds() (r report) {
	for _, sub := range []string{"Systems", "Tuners"} {
		top := tc + "/" + sub
		var order []string
		classes, hasMd := map[string]int{}, map[string]bool{}
		for _, f := range t.disk() {
			if d := dirOf(f.Path); strings.HasPrefix(d, top+"/") {
				if _, seen := classes[d]; !seen {
					classes[d] = 0
					order = append(order, d)
				}
				if isCode(f.Path) {
					classes[d]++
				}
				hasMd[d] = hasMd[d] || strings.HasSuffix(f.Path, ".md")
			}
		}
		for _, d := range order {
			if classes[d] >= 3 && !hasMd[d] && !strings.Contains(d, noMdOK) {
				r.warn("%s: %d classes, no system md", d, classes[d])
			}
		}
	}
	return r
}

var routeStop = []string{"teamcode", "main", "java", "firstinspires", "systems", "tuners", "constants", "testing"}

func (t *tree) route(out io.Writer, file string) error {
	abs, err := filepath.Abs(file)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(filepath.FromSlash(t.root), abs)
	if err != nil {
		return err
	}
	rel = filepath.ToSlash(rel)
	var hits []string
	for d := dirOf(rel); d != ""; d = dirOf(d) {
		list, _ := os.ReadDir(t.root + "/" + d)
		for _, e := range list {
			if strings.HasSuffix(e.Name(), ".md") {
				hits = append(hits, d+"/"+e.Name())
			}
		}
	}
	var words []string
	for _, w := range strings.FieldsFunc(rel, func(r rune) bool { return r == '/' || r == '.' || r == '_' }) {
		if w = strings.ToLower(w); len([]rune(w)) > 3 && !slices.Contains(routeStop, w) {
			words = append(words, w)
		}
	}
	context, err := t.text("CONTEXT.md")
	if err != nil {
		return err
	}
	for _, row := range pytext.SplitLines(context) {
		cols := strings.Split(row, "|")
		if strings.HasPrefix(row, "|") && len(cols) > 2 && slices.ContainsFunc(words, func(w string) bool { return strings.Contains(strings.ToLower(cols[1]), w) }) {
			hits = append(hits, "CONTEXT row: "+pytext.Strip(cols[1])+" -> "+pytext.Strip(cols[2]))
		}
	}
	if hits == nil {
		hits = []string{"no local md: ARCHITECTURE.md + AGENTS.md"}
	}
	fmt.Fprintln(out, strings.Join(hits, "\n"))
	return nil
}
