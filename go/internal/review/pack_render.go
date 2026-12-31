package review

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"biobuzz/internal/repo"
)

const facts = `Facts for judging it: robot code is Java 8 on an Android 7 hub (4 slow cores), one loop at ~33 Hz (29-31 ms, spikes to 150 ms). Encoder and
velocity reads come from one bulk read per loop; battery, current and I2C reads cost 2-7 ms each. Turret command to motion ~120 ms, drive ~170 ms.
Brownouts reset the hub: outputs off, encoders 0, Pinpoint pose (0, 0, 0). The Sim (go/sim, tests in go/simtest) runs the robot's own classes,
translated from the Java on every build: robot.FlywheelModel there is Systems/Flywheel/FlywheelModel.java, method update is .Update.
`

type page struct {
	strings.Builder
	seen map[string]bool //shown once in a pack
}

func (p *page) line(format string, a ...any) {
	if len(a) == 0 {
		p.WriteString(format)
	} else {
		fmt.Fprintf(p, format, a...)
	}
	p.WriteByte('\n')
}

func (p *page) once(k string) bool {
	if p.seen[k] {
		return false
	}
	p.seen[k] = true
	return true
}

func (k *packer) render(id, n int, us []*chunk) string {
	p := &page{seen: map[string]bool{}}
	changed := 0
	for _, u := range us {
		changed += u.cost
		p.seen["u"+u.title()] = true
	}
	p.line("# Pack %d of %d: %d changed lines against %s", id, n, changed, k.d.base)
	p.line("")
	p.line("Everything needed to review these changes is in this file. `+ 12 |` is a new or changed line and its number in the file now, `-` a line that was taken")
	p.line("away, no mark = unchanged. Report findings on the `+` lines (or on what a `-` line's absence breaks), as file:line of the file now.")
	p.line("")
	p.line(facts)
	p.line("## What changed")
	for _, u := range us {
		p.line("- %s (%d)", u.title(), u.cost)
	}
	k.instant(p, us)
	for _, u := range us {
		k.body(p, u)
	}
	k.values(p, us)
	k.callers(p, us)
	k.readers(p, us)
	k.callees(p, us)
	k.names2(p, us)
	k.tests(p, us)
	k.written(p, us)
	return p.String()
}

func (k *packer) instant(p *page, us []*chunk) {
	files := map[string]bool{}
	for _, u := range us {
		files[u.file] = true
	}
	head := false
	for _, f := range k.stat {
		if !files[f.File] {
			continue
		}
		if !head {
			p.line("")
			p.line("## Already found by the instant reviewer (don't report again; say so if one is wrong)")
			head = true
		}
		p.line("- %s:%d %s: %s", f.File, f.Line, f.Rule, f.Claim)
	}
}

func fence(file string) string {
	switch {
	case strings.HasSuffix(file, ".java"):
		return "```java"
	case strings.HasSuffix(file, ".go"):
		return "```go"
	case strings.HasSuffix(file, ".py"):
		return "```python"
	}
	return "```text"
}

func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xc0 == 0x80 {
		n--
	}
	return s[:n] + " ..."
}

const longLine = 500

func (k *packer) body(p *page, u *chunk) {
	p.line("")
	p.line("## %s", u.title())
	p.line("%s", fence(u.file))
	d := k.d.files[u.file]
	defer p.line("```")
	if u.a == 0 {
		shown := 0
		for _, h := range d.hunks {
			for _, l := range h.old {
				if shown++; shown > 150 {
					p.line("... (%d more deleted lines)", d.size()-150)
					return
				}
				p.line("-      | %s", cut(l, longLine))
			}
		}
		return
	}
	lines := k.text[u.file]
	mark := make([]bool, u.b-u.a+2)
	gone := map[int][]string{} //shown before this line
	for _, h := range d.hunks {
		at := h.a
		if h.n == 0 {
			at++
		}
		if len(h.old) > 0 && at >= u.a && at <= u.b+1 {
			gone[at] = append(gone[at], h.old...)
		}
		for l := max(h.a, u.a); l < h.a+h.n && l <= u.b; l++ {
			mark[l-u.a] = true
		}
	}
	//a long method: only what's near a change
	around, whole := 15, u.b-u.a < 260
	if u.name == "(fields and the rest)" {
		around, whole = 2, false
	}
	near := func(l int) bool {
		if whole {
			return true
		}
		for x := max(u.a, l-around); x <= min(u.b, l+around); x++ {
			if (mark[x-u.a] || len(gone[x]) > 0) && !k.inOther(u, x) {
				return true
			}
		}
		return false
	}
	skipped := false
	for l := u.a; l <= u.b+1; l++ {
		old := gone[l]
		if !near(min(l, u.b)) && len(old) == 0 || k.inOther(u, l) {
			skipped = true
			continue
		}
		if skipped {
			p.line("  ...")
			skipped = false
		}
		for _, o := range old {
			p.line("-      | %s", cut(o, longLine))
		}
		if l > u.b || l > len(lines) {
			break
		}
		m := " "
		if mark[l-u.a] {
			m = "+"
		}
		p.line("%s%5d | %s", m, l, cut(lines[l-1], longLine))
	}
}

// the rest of a file leaves out the methods that are units of their own
func (k *packer) inOther(u *chunk, l int) bool {
	if u.name != "(fields and the rest)" {
		return false
	}
	for _, o := range k.units {
		if o != u && o.file == u.file && l >= o.a && l <= o.b {
			return true
		}
	}
	return false
}

func (k *packer) at(f *file, l int32) string {
	if int(l) < 1 || int(l) > len(f.lines) {
		return ""
	}
	return strings.TrimRight(f.lines[l-1], " ")
}

// constants and fields the changed methods use, with what they are now
func (k *packer) values(p *page, us []*chunk) {
	head, n := false, 0
	for _, u := range us {
		if u.m == nil {
			continue
		}
		walk(u.m.body, func(x *node) bool {
			f := x.field()
			if f == nil || f.class.file == nil || !p.once("f"+f.class.full()+"."+f.name) {
				return true
			}
			if n++; n > 60 {
				return false
			}
			if !head {
				p.line("")
				p.line("## Fields and constants they use (as they are now)")
				p.line("```java")
				head = true
			}
			p.line("%s:%d | %s", shortPath(f.class.file.path), f.line, cut(strings.TrimSpace(k.at(f.class.file, f.line)), 260))
			return true
		})
	}
	if head {
		if n > 60 {
			p.line("... (%d more)", n-60)
		}
		p.line("```")
	}
}

func shortPath(s string) string {
	if i := strings.Index(s, "/teamcode/"); i > 0 {
		return s[i+10:]
	}
	return s
}

func (k *packer) callers(p *page, us []*chunk) {
	want := map[*method]bool{}
	for _, u := range us {
		if u.m != nil {
			want[u.m] = true
		}
		if u.name == "(new file)" && u.c != nil {
			for _, m := range u.c.methods {
				want[m] = true
			}
		}
	}
	if len(want) == 0 {
		return
	}
	n, more := 0, 0
	per := map[*method]int{}
	for _, m := range k.p.methods {
		f := m.class.file
		for _, s := range m.calls {
			if !want[s.to] || p.seen["u"+f.path+" "+m.id()] || !p.once("c"+f.path+itoa(int(s.n.line))) {
				continue
			}
			if per[s.to]++; per[s.to] > 6 || n > 140 {
				more++
				continue
			}
			if n == 0 {
				p.line("")
				p.line("## Where they're called from")
			}
			p.line("%s %s calls %s%s", shortPath(f.path), m.id(), s.to.id(), where(m))
			p.line("```java")
			for l := max(s.n.line-3, m.line); l <= min(s.n.line+2, m.end); l++ {
				p.line("%5d | %s", l, cut(k.at(f, l), 300))
				n++
			}
			p.line("```")
		}
	}
	if more > 0 {
		p.line("(%d more calls not shown)", more)
	}
}

func where(m *method) string {
	switch {
	case m.off:
		return " (on a thread)"
	case m.match:
		return " (every loop of a match)"
	case m.hot:
		return " (every loop)"
	}
	return ""
}

// who reads a constant that changed
func (k *packer) readers(p *page, us []*chunk) {
	n := 0
	for _, u := range us {
		for _, f := range u.flds {
			shown := 0
			for _, m := range append(append([]*method{}, f.readers...), f.writers...) {
				if p.seen["u"+m.class.file.path+" "+m.id()] {
					continue
				}
				walk(m.body, func(x *node) bool {
					if x.ref != any(f) || !p.once("r"+f.name+m.class.file.path+itoa(int(x.line))) {
						return true
					}
					if shown++; shown > 8 || n > 90 {
						return false
					}
					if n == 0 {
						p.line("")
						p.line("## Who uses the changed fields")
						p.line("```java")
					}
					n++
					p.line("%s: %s:%d %s | %s", f.name, shortPath(m.class.file.path), x.line, m.id(), cut(strings.TrimSpace(k.at(m.class.file, x.line)), 260))
					return true
				})
			}
			if shown > 8 {
				p.line("%s: and %d more uses", f.name, shown-8)
			}
		}
	}
	if n > 0 {
		p.line("```")
	}
}

func (k *packer) callees(p *page, us []*chunk) {
	n, more := 0, 0
	for _, u := range us {
		if u.m == nil {
			continue
		}
		for _, s := range u.m.calls {
			f := s.to.class.file
			if s.to.body == nil || p.seen["u"+f.path+" "+s.to.id()] || !p.once("m"+f.path+itoa(int(s.to.line))) {
				continue
			}
			if n > 220 {
				more++
				continue
			}
			if n == 0 {
				p.line("")
				p.line("## What they call")
				p.line("```java")
			}
			p.line("//%s", shortPath(f.path))
			last := s.to.end
			if last-s.to.line > 22 {
				last = s.to.line + 14
			}
			for l := s.to.line; l <= last; l++ {
				p.line("%5d | %s", l, cut(k.at(f, l), 300))
				n++
			}
			if last < s.to.end {
				p.line("      | ... to line %d", s.to.end)
			}
		}
	}
	if n > 0 {
		if more > 0 {
			p.line("//%d more not shown", more)
		}
		p.line("```")
	}
}

// Go, Python and JS: what the names used here are, and who else in the folder uses what changed
func (k *packer) names2(p *page, us []*chunk) {
	n := 0
	head := func(s string) {
		if n == 0 {
			p.line("")
			p.line("## Around it in the same folder")
			p.line("```text")
		}
		n++
		p.line("%s", cut(s, 260))
	}
	for _, u := range us {
		x := k.dir(u.file)
		if x == nil {
			continue
		}
		for _, w := range sorted(u.uses) {
			if s := x.defs[w]; s != "" && n < 80 && p.once("d"+s) && !strings.HasPrefix(s, u.file+":") {
				head("uses     " + s)
			}
		}
	}
	for _, u := range us {
		x := k.dir(u.file)
		if x == nil {
			continue
		}
		files := make([]string, 0, len(x.lines))
		for f := range x.lines {
			files = append(files, f)
		}
		sort.Strings(files)
		for _, d := range sorted(u.defs) {
			shown := 0
			for _, f := range files {
				for i, l := range x.lines[f] {
					if n >= 140 || shown >= 5 || f == u.file && i+1 >= u.a && i+1 <= u.b || !hasWord(l, d) {
						continue
					}
					shown++
					head("used by  " + f + ":" + itoa(i+1) + "  " + strings.TrimSpace(l))
				}
			}
		}
	}
	if n > 0 {
		p.line("```")
	}
}

func hasWord(l, w string) bool {
	for from := 0; ; {
		i := strings.Index(l[from:], w)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(w)
		if (i == 0 || !isIdStart(l[i-1]) && !isDigit(l[i-1])) && (end == len(l) || !isIdStart(l[end]) && !isDigit(l[end])) {
			return true
		}
		from = end
	}
}

type testHit struct {
	file  string
	at    section
	score int
}

const simTests = "go/simtest"

// the Go tests that run the robot's translated classes: Flywheel is Flywheel_x, NewFlywheel and .Update() there
func (k *packer) tests(p *page, us []*chunk) {
	classes, names := map[string]bool{}, map[string]bool{}
	for _, u := range us {
		if u.kind != "robot" && u.kind != "sim" || u.c == nil {
			continue
		}
		classes[u.c.top().name] = true
		for d := range u.defs {
			if d != "" && d != "<init>" {
				names[strings.ToUpper(d[:1])+d[1:]] = true
			}
		}
	}
	if len(classes) == 0 {
		return
	}
	var found []testHit
	for _, f := range k.simtest {
		about, own := 0, false
		parts := sections(f.path, f.lines)
		score := make([]int, len(parts))
		for i, x := range parts {
			for _, l := range f.lines[x.a-1 : x.b] {
				for _, w := range word.FindAllString(l, -1) {
					head, tail, _ := strings.Cut(w, "_")
					switch {
					case classes[w], classes[head], strings.HasPrefix(w, "New") && classes[w[3:]]:
						score[i]++
						about++
						if names[tail] {
							score[i] += 4
						}
					case names[w] && strings.Contains(l, "."+w):
						score[i] += 4
					}
				}
			}
			own = own || strings.HasSuffix(x.name, "Test") && classes[strings.TrimSuffix(x.name, "Test")]
		}
		if about == 0 {
			continue
		}
		for i, x := range parts {
			//the tests themselves are methods: func (t *WallFixTest) Name()
			if !strings.HasPrefix(testHead(f.lines, x), "func (") {
				continue
			}
			if own {
				score[i] += 3
			}
			if score[i] > 0 && !p.seen["u"+f.path+" "+x.name] {
				found = append(found, testHit{f.path, x, score[i]})
			}
		}
	}
	p.line("")
	p.line("## Tests that run this code")
	if len(found) == 0 {
		p.line("None found for %s: a behaviour change here is untested.", strings.Join(sorted(classes), ", "))
		return
	}
	sort.SliceStable(found, func(a, b int) bool { return found[a].score > found[b].score })
	n := 0
	for i, t := range found {
		size := t.at.b - t.at.a
		if i >= 25 {
			p.line("(%d more)", len(found)-i)
			break
		}
		if n+size > 110 || i > 5 {
			p.line("- %s:%d %s", t.file, t.at.a, t.at.name)
			continue
		}
		p.line("%s", t.file)
		p.line("```go")
		for _, f := range k.simtest {
			if f.path != t.file {
				continue
			}
			for l := t.at.a; l <= t.at.b; l++ {
				p.line("%5d | %s", l, cut(f.lines[l-1], 260))
				n++
			}
		}
		p.line("```")
	}
}

func testHead(lines []string, x section) string {
	for l := x.a; l <= x.b; l++ {
		if strings.HasPrefix(lines[l-1], "func") {
			return lines[l-1]
		}
	}
	return ""
}

func readTests() []docFile {
	list, err := os.ReadDir(repo.Path(simTests))
	if err != nil {
		return nil
	}
	out := make([]docFile, len(list))
	each(len(list), func(i int) {
		n := list[i].Name()
		if !strings.HasSuffix(n, "_test.go") {
			return
		}
		if b, err := os.ReadFile(repo.Path(simTests, n)); err == nil {
			out[i] = docFile{simTests + "/" + n, splitLines(string(b))}
		}
	})
	return out
}

// what the mds say about it
func (k *packer) written(p *page, us []*chunk) {
	var mds, rows []string
	names, topics := map[string]bool{}, map[string]bool{}
	for _, u := range us {
		a, b := k.route(u.file)
		mds, rows = append(mds, a...), append(rows, b...)
		for d := range u.defs {
			if len(d) > 7 && !common[d] {
				names[d] = true
			}
		}
		if s := stem(u.file); len(s) > 6 && !common[s] {
			names[s] = true
		}
		for _, w := range routeWords(u.file) {
			if len(w) > 5 && !common[w] {
				topics[w] = true
			}
		}
	}
	n := 0
	head := func() {
		if n == 0 {
			p.line("")
			p.line("## What the docs say (check the change against it, and that the doc still holds)")
		}
		n++
	}
	for _, m := range mds {
		if p.once("doc" + m) {
			head()
			p.line("- %s", m)
		}
	}
	for _, r := range rows {
		if p.once("row"+r) && n < 12 {
			head()
			p.line("- %s", cut(r, 240))
		}
	}
	quoted := 0
	for _, f := range k.docs {
		if f.path == "MISTAKES.md" || f.path == "CONTEXT.md" {
			continue
		}
		for i, l := range f.lines {
			if quoted >= 24 {
				break
			}
			for _, w := range sorted(names) {
				if hasWord(l, w) {
					head()
					quoted++
					p.line("- %s:%d: %s", f.path, i+1, cut(strings.TrimSpace(l), 420))
					break
				}
			}
		}
	}
	n = 0
	for _, f := range k.docs {
		if f.path != "MISTAKES.md" {
			continue
		}
		for _, l := range f.lines {
			if !strings.HasPrefix(l, "| M") || n >= 5 {
				continue
			}
			low := strings.ToLower(l)
			for _, w := range append(sorted(names), sorted(topics)...) {
				if strings.Contains(low, strings.ToLower(w)) {
					if n == 0 {
						p.line("")
						p.line("## Mistakes made here before (MISTAKES.md)")
					}
					n++
					p.line("- %s", cut(strings.Trim(l, "| "), 700))
					break
				}
			}
		}
	}
}

var common = map[string]bool{"getPower": true, "setPower": true, "position": true, "velocity": true, "periodic": true, "getVelocity": true, "getPosition": true, "init_loop": true, "internal": true, "autonomous": true, "utility": true, "command": true, "describe": true, "toString": true}
