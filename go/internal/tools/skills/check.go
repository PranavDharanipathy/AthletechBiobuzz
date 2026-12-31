package skills

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"biobuzz/internal/proc"
	"biobuzz/internal/tools/testguard/ngit"
	"biobuzz/internal/tools/testguard/pytext"
)

var banned = []struct{ text, pattern, what string }{
	{"dev.nextftc:ftc", `dev\.nextftc:ftc`, "NextFTC v1"},
	{"dev.nextftc.extensions:pedro", `dev\.nextftc\.extensions:pedro`, "NextFTC Pedro extension"},
	{"com.pedropathing:ftc", `com\.pedropathing:ftc`, "Pedro 2 artifact"},
	{"com.acmerobotics.dashboard:dashboard", `com\.acmerobotics\.dashboard:dashboard`, "stock FTC Dashboard"},
}

var (
	warned    = regexp.MustCompile(`(?i)never|not |don't|banned|absent|wrong|instead|only`)
	goodName  = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)
	links     = regexp.MustCompile(`\]\(([^)#]+)\)`)
	mentioned = regexp.MustCompile(`(?:scripts|references)/[\w./-]+\.(?:py|md)`)
	ourFiles  = regexp.MustCompile(`\.(?:md|py|java|kt|gradle)$`)
)

type result struct {
	errs, warns []string
	chars       int
}

func (t *tool) checkOne(base, d string) (r result) {
	bad := func(f string, a ...any) { r.errs = append(r.errs, fmt.Sprintf(f, a...)) }
	warn := func(f string, a ...any) { r.warns = append(r.warns, fmt.Sprintf(f, a...)) }
	path := base + "/" + d + "/SKILL.md"
	where := strings.TrimPrefix(path, t.root+"/")
	s, err := parse(path)
	if err != nil {
		bad("%s: %v", where, err)
		return r
	}
	if s.meta == nil {
		bad("%s: no frontmatter", where)
		return r
	}
	if name, ok := s.meta["name"]; ok && name != d {
		bad("%s: name %s != folder %s", where, quote(name), quote(d))
	}
	if !goodName.MatchString(d) {
		bad("%s: folder name must be lowercase letters, digits, hyphens", where)
	}
	if s.meta["description"] == "" {
		bad("%s: no description", where)
	}
	if n := s.listing(); n > descCap {
		bad("%s: description + when_to_use %d chars > %d (cut off in the listing)", where, n, descCap)
	}
	if n := s.tokens(); n > bodyTokens {
		warn("%s: body ~%d tokens > %d: move detail to references/", where, n, bodyTokens)
	}
	if s.meta["context"] == "fork" && !strings.Contains(s.body, "$ARGUMENTS") {
		warn("%s: forked skill without $ARGUMENTS gets no task", where)
	}
	for _, f := range pytext.Walk(t.root, strings.TrimPrefix(base, t.root+"/")+"/"+d) {
		if !ourFiles.MatchString(f) {
			continue
		}
		text, err := pytext.Read(t.root + "/" + f)
		if err != nil {
			bad("%s: %v", f, err)
			continue
		}
		if !slices.ContainsFunc(banned, func(b struct{ text, pattern, what string }) bool { return strings.Contains(text, b.text) }) {
			continue
		}
		lines := pytext.SplitLines(text)
		for i, l := range lines {
			for _, b := range banned {
				if strings.Contains(l, b.text) && !warned.MatchString(strings.Join(lines[max(0, i-1):min(len(lines), i+2)], " ")) {
					bad("%s:%d: %s (%s) recommended, banned in this repo (AGENTS.md)", f, i+1, b.what, b.pattern)
				}
			}
		}
	}
	for _, m := range links.FindAllStringSubmatch(s.body, -1) {
		if !strings.Contains(m[1], "://") && !exists(pytext.Join(base+"/"+d, m[1])) {
			bad("%s: broken link %s", where, m[1])
		}
	}
	for _, ref := range mentioned.FindAllString(s.body, -1) {
		if exists(base+"/"+d+"/"+ref) || exists(t.root+"/"+ref) {
			continue
		}
		if !slices.ContainsFunc(skillDirs(base), func(o string) bool { return exists(base + "/" + o + "/" + ref) }) {
			warn("%s: mentions %s, not found in the skill", where, ref)
		}
	}
	if s.listed() {
		r.chars = s.listing()
	}
	return r
}

// Python's %r
func quote(s string) string {
	q := "'"
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		q = `"`
	}
	s = strings.NewReplacer(`\`, `\\`, "\t", `\t`).Replace(s)
	if q == "'" {
		s = strings.ReplaceAll(s, "'", `\'`)
	}
	return q + s + q
}

func (t *tool) check() int {
	on, off := skillDirs(t.on), skillDirs(t.off)
	results := make([]result, len(on))
	ngit.Each(len(on), func(i int) { results[i] = t.checkOne(t.on, on[i]) })
	var errs, warns []string
	total := 0
	for _, r := range results {
		errs, warns = append(errs, r.errs...), append(warns, r.warns...)
		total += r.chars
	}
	if total > listingChars {
		warns = append(warns, fmt.Sprintf("listing %d chars > %d: trim descriptions or turn groups off", total, listingChars))
	}
	if len(off) > 0 {
		warns = append(warns, "off now ("+self+" all before committing): "+strings.Join(off, ", "))
	}
	for _, w := range warns {
		fmt.Fprintln(t.out, "WARN  "+w)
	}
	for _, e := range errs {
		fmt.Fprintln(t.out, "ERROR "+e)
	}
	fmt.Fprintf(t.out, "skills: %d on, %d off, listing %d chars, %d errors, %d warnings\n", len(on), len(off), total, len(errs), len(warns))
	if len(errs) > 0 {
		return 1
	}
	return 0
}

// the skills' own scripts are Python, so are their tests
func (t *tool) test() int {
	type job struct {
		skill, file, path string
		out               string
		failed            bool
	}
	var jobs []*job
	for _, base := range []string{t.on, t.off} {
		for _, d := range skillDirs(base) {
			dir := base + "/" + d + "/scripts"
			list, _ := os.ReadDir(dir)
			for _, e := range list {
				if strings.HasPrefix(e.Name(), "test_") && strings.HasSuffix(e.Name(), ".py") {
					jobs = append(jobs, &job{skill: d, file: e.Name(), path: dir + "/" + e.Name()})
				}
			}
		}
	}
	python := "python"
	if _, err := exec.LookPath(python); err != nil {
		python = "python3"
	}
	gate := make(chan struct{}, 3)
	ngit.Each(len(jobs), func(i int) {
		gate <- struct{}{}
		defer func() { <-gate }()
		var stdout, stderr strings.Builder
		c := proc.Command(python, "-I", jobs[i].path)
		c.Stdout, c.Stderr = &stdout, &stderr
		err := c.Run()
		jobs[i].failed = err != nil
		jobs[i].out = stderr.String()
		if jobs[i].out == "" {
			jobs[i].out = stdout.String()
		}
		if _, ran := err.(*exec.ExitError); err != nil && !ran {
			jobs[i].out = err.Error()
		}
	})
	failed := 0
	for _, j := range jobs {
		tail := pytext.SplitLines(pytext.Strip(pytext.Universal([]byte(j.out))))
		line, state := "", "ok"
		if i := slices.IndexFunc(tail, func(l string) bool { return strings.HasPrefix(l, "Ran ") }); i >= 0 {
			line = tail[i]
		}
		if j.failed {
			state = "FAIL"
			failed++
		}
		fmt.Fprintf(t.out, "%-4s %s/%s  %s\n", state, j.skill, j.file, line)
		if j.failed {
			fmt.Fprintln(t.out, strings.Join(tail[max(0, len(tail)-15):], "\n"))
		}
	}
	fmt.Fprintf(t.out, "%d test files, %d failed\n", len(jobs), failed)
	if failed > 0 {
		return 1
	}
	return 0
}
