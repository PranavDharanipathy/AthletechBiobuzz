package review

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"biobuzz/internal/cli"
	"biobuzz/internal/proc"
	"biobuzz/internal/repo"
)

const baselineFile = "go/internal/review/baseline.json"

func init() {
	cli.Register("review", "instant code review of TeamCode (--base ref, --files ..., --json, --all, --pack dir)", run)
}

const usage = `bb review [--base <ref>] [--files <file>...] [--json] [--all] [--rule <name>] [--min <confidence>]
bb review --pack <dir> [--base <ref>] [--files <file>...] [--lines <per pack>]
bb review --accept "<why>" [--rule <name>] [--files <file>...]   put today's hits in the baseline; start with "bug:" if it is one
bb review --rules              what it looks for

Reviews all of TeamCode and prints what isn't in the baseline. --base compares with another commit's hits too.
"//review ok: why" on a line silences it. Exit 1 = something important, 2 = couldn't run.
`

type options struct {
	base, pack, accept, rule string
	files                    []string
	json, all, list          bool
	min, lines               int
}

func parseArgs(args []string) (o options, err error) {
	o.base = "HEAD"
	for i := 0; i < len(args); i++ {
		a, val, eq := strings.Cut(args[i], "=")
		need := func() string {
			if eq {
				return val
			}
			i++
			if i >= len(args) {
				err = fmt.Errorf("%s needs a value", a)
				return ""
			}
			return args[i]
		}
		number := func() (n int) {
			if _, e := fmt.Sscan(need(), &n); e != nil && err == nil {
				err = fmt.Errorf("%s needs a number", a)
			}
			return
		}
		switch a {
		case "--base":
			o.base = need()
		case "--pack":
			o.pack = need()
		case "--accept":
			if o.accept = need(); len(strings.TrimSpace(o.accept)) < 10 && err == nil {
				err = fmt.Errorf("--accept needs a real reason")
			}
		case "--rule":
			if o.rule = need(); err == nil && ruleList[o.rule].what == "" {
				err = fmt.Errorf("no rule %q (bb review --rules)", o.rule)
			}
		case "--min":
			o.min = number()
		case "--lines":
			o.lines = number()
		case "--files":
			if eq {
				o.files = append(o.files, strings.Split(val, ",")...)
			}
			for i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				i++
				o.files = append(o.files, args[i])
			}
			if len(o.files) == 0 {
				err = fmt.Errorf("--files needs a file")
			}
		case "--json":
			o.json = true
		case "--all":
			o.all = true
		case "--rules":
			o.list = true
		default:
			err = fmt.Errorf("don't know %s", args[i])
		}
		if err != nil {
			return
		}
	}
	return
}

func run(args []string) int {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			fmt.Print(usage)
			return 0
		}
	}
	o, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n%s", err, usage)
		return 2
	}
	if o.list {
		printRules()
		return 0
	}
	code, err := review(o, os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "review:", err)
		return 2
	}
	return code
}

func printRules() {
	names := make([]string, 0, len(ruleList))
	for n := range ruleList {
		names = append(names, n)
	}
	sort.Slice(names, func(a, b int) bool {
		x, y := ruleList[names[a]], ruleList[names[b]]
		if x.severity != y.severity {
			return x.severity < y.severity
		}
		return names[a] < names[b]
	})
	for _, n := range names {
		fmt.Printf("  %-10s %-18s %s\n", ruleList[n].severity, n, ruleList[n].what)
	}
}

type accepted struct {
	Key string `json:"key"`
	Why string `json:"why"`
}

func readBaseline() (map[string]string, error) {
	b, err := os.ReadFile(repo.Path(baselineFile))
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var list []accepted
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, fmt.Errorf("%s: %w", baselineFile, err)
	}
	m := map[string]string{}
	for _, a := range list {
		m[a.Key] = a.Why
	}
	return m, nil
}

func writeBaseline(fs []Finding, old map[string]string, why string) (int, error) {
	list, n := []accepted{}, 0
	for _, f := range fs {
		w := old[f.key]
		if w == "" {
			w = why
			n++
		}
		list = append(list, accepted{f.key, w})
	}
	sort.Slice(list, func(a, b int) bool { return list[a].Key < list[b].Key })
	var buf bytes.Buffer
	buf.WriteString("[\n")
	for i, a := range list {
		var line bytes.Buffer
		e := json.NewEncoder(&line)
		e.SetEscapeHTML(false)
		if err := e.Encode(a); err != nil {
			return 0, err
		}
		buf.WriteString("  " + strings.TrimSpace(line.String()))
		if i < len(list)-1 {
			buf.WriteByte(',')
		}
		buf.WriteByte('\n')
	}
	buf.WriteString("]\n")
	return n, os.WriteFile(repo.Path(baselineFile), buf.Bytes(), 0o644)
}

// a commit's Java, without touching the working tree
func treeAt(ref string, dirs ...string) (tree, error) {
	c := proc.Command("git", append([]string{"archive", "--format=tar", ref, "--"}, dirs...)...)
	c.Dir = repo.Root()
	out, err := c.Output()
	if err != nil {
		return nil, fmt.Errorf("git archive %s: %w", ref, err)
	}
	t := tree{}
	for r := tar.NewReader(bytes.NewReader(out)); ; {
		h, err := r.Next()
		if err == io.EOF {
			return t, nil
		}
		if err != nil {
			return nil, err
		}
		if !wantFile(h.Name) {
			continue
		}
		b, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}
		t[h.Name] = string(b)
	}
}

func review(o options, out io.Writer) (int, error) {
	//one short run: collecting garbage was a third of it
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(400 << 20))
	if o.pack != "" {
		return 0, pack(o, out)
	}
	start := time.Now()
	var (
		p    *program
		fs   []Finding
		d    *diffSet
		old  map[string]bool
		errs [3]error
	)
	each(3, func(i int) {
		switch i {
		case 0:
			var t tree
			if t, errs[0] = readTree(javaDirs...); errs[0] == nil {
				p = load(t)
				fs = check(p)
			}
		case 1:
			d, errs[1] = readDiff(o.base, []string{srcRoot, "*.md"})
		case 2:
			if o.base == "HEAD" {
				return
			}
			var t tree
			if t, errs[2] = treeAt(o.base, javaDirs...); errs[2] == nil {
				old = map[string]bool{}
				for _, f := range check(load(t)) {
					old[f.key] = true
				}
			}
		}
	})
	for _, e := range errs {
		if e != nil {
			return 2, e
		}
	}
	fs = append(fs, diffRules(p, d)...)
	finish(fs)
	base, err := readBaseline()
	if err != nil {
		return 2, err
	}
	only := map[string]bool{}
	for _, f := range o.files {
		path, err := p.resolveFile(f)
		if err != nil {
			return 2, err
		}
		only[path] = true
	}
	picked := func(f Finding) bool {
		return (len(only) == 0 || only[f.File]) && (o.rule == "" || f.Rule == o.rule) && f.Confidence >= o.min
	}
	if o.accept != "" {
		var stay []Finding
		for _, f := range fs {
			if base[f.key] != "" || !diffOnly[f.Rule] && picked(f) {
				stay = append(stay, f)
			}
		}
		n, err := writeBaseline(stay, base, o.accept)
		if err != nil {
			return 2, err
		}
		fmt.Fprintf(out, "%d hits in %s, %d new\n", len(stay), baselineFile, n)
		return 0, nil
	}
	shown, hidden, bugs := []Finding{}, 0, 0
	for _, f := range fs {
		if !picked(f) {
			continue
		}
		if !o.all && (old[f.key] || base[f.key] != "") {
			hidden++
			if strings.HasPrefix(base[f.key], "bug:") {
				bugs++
			}
			continue
		}
		f.Why = base[f.key]
		fd := d.files[f.File]
		f.OnDiff = fd != nil && fd.touches(f.Line, f.Line)
		shown = append(shown, f)
	}
	rank(shown)
	if o.json {
		e := json.NewEncoder(out)
		e.SetEscapeHTML(false)
		e.SetIndent("", " ")
		if err := e.Encode(map[string]any{"base": o.base, "findings": shown, "hidden": hidden, "hidden_bugs": bugs}); err != nil {
			return 2, err
		}
	} else {
		show(out, shown)
		fmt.Fprintf(out, "%d findings, %d old ones hidden, %d of them real bugs still to fix (--all), %d files in %d ms\n", len(shown), hidden, bugs, len(p.files), time.Since(start).Milliseconds())
	}
	for _, f := range shown {
		if f.Severity == "important" {
			return 1, nil
		}
	}
	return 0, nil
}

func rank(fs []Finding) {
	score := func(f Finding) int {
		s := f.Confidence
		if f.Severity == "important" {
			s += 1000
		}
		if f.OnDiff {
			s += 100
		}
		return s
	}
	sort.SliceStable(fs, func(a, b int) bool { return score(fs[a]) > score(fs[b]) })
}

func show(out io.Writer, fs []Finding) {
	for _, f := range fs {
		mark := ""
		if f.OnDiff {
			mark = ", changed line"
		}
		fmt.Fprintf(out, "%s:%d  %s (%s, %d%%%s)\n    %s\n    %s\n", f.File, f.Line, f.Rule, f.Severity, f.Confidence, mark, f.Claim, f.Scenario)
		if f.Why != "" {
			fmt.Fprintf(out, "    accepted: %s\n", f.Why)
		}
	}
}
