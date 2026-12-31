package gotest

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// reads -test.v=test2json output line by line as it comes: framed lines start with ^V, error text sits between ^O and ^N
type parser struct {
	done    func(*Result)
	real    func(string) string // line numbers of the files people see
	running string
	since   time.Time
	text    strings.Builder
	loose   strings.Builder // outside any test: a crash at start, @AfterClass
	partial []byte
	seen    map[string]bool
}

var (
	endLine  = regexp.MustCompile(`^--- (PASS|FAIL|SKIP): (\S+) \((\d+(?:\.\d+)?)s\)$`)
	unmark   = strings.NewReplacer("\x0f", "", "\x0e", "", "\x1b\x16", "\x16", "\x1b\x0f", "\x0f", "\x1b\x0e", "\x0e", "\x1b\x1b", "\x1b", "\r\n", "\n")
	logLine  = regexp.MustCompile(`^\s+(\w[\w.-]*\.go):(\d+): (.*)$`)
	atLine   = regexp.MustCompile(`^\s*at (\w+)\.(\S+)\(([\w.-]+\.go):(\d+)\)$`)
	goFrame  = regexp.MustCompile(`^\s+(?:.*/)?(go/(?:simtest|sim|gen/robot|jrt)/[^:]+\.go):(\d+)`)
	packages = map[string]string{"robot": "go/gen/robot/", "sim": "go/sim/", "simcode": "go/sim/simcode/", "simtest": "go/simtest/"}
)

func (p *parser) Write(b []byte) (int, error) {
	n := len(b)
	for {
		i := strings.IndexByte(string(b), '\n')
		if i < 0 {
			p.partial = append(p.partial, b...)
			return n, nil
		}
		p.line(string(append(p.partial, b[:i+1]...)))
		p.partial, b = p.partial[:0], b[i+1:]
	}
}

func (p *parser) line(l string) {
	//a test's own text without a newline can stand before the mark
	text, framed, ok := strings.Cut(l, "\x16")
	if ok && strings.HasSuffix(text, "\x1b") {
		ok = false
	}
	if !ok {
		p.keep(l)
		return
	}
	if text != "" {
		p.keep(text + "\n")
	}
	framed = strings.TrimRight(framed, "\r\n")
	if t, ok := strings.CutPrefix(framed, "=== RUN   "); ok {
		if !strings.Contains(t, "/") {
			p.running, p.since = t, time.Now()
			p.text.Reset()
		}
		return
	}
	if m := endLine.FindStringSubmatch(framed); m != nil && m[2] == p.running {
		s, _ := strconv.ParseFloat(m[3], 64)
		p.finish(m[1], max(s*1000, float64(time.Since(p.since).Microseconds())/1000))
	}
}

func (p *parser) keep(l string) {
	if p.running == "" {
		p.loose.WriteString(l)
		return
	}
	p.text.WriteString(l)
}

func (p *parser) finish(status string, ms float64) {
	r := &Result{Name: javaName(p.running), Status: status, Ms: ms, Output: p.real(unmark.Replace(p.text.String())), test: p.running}
	if status != Pass {
		r.explain()
	}
	p.seen[p.running] = true
	p.running = ""
	p.done(r)
}

// the process is gone: what was running died with it
func (p *parser) end(why string) {
	if len(p.partial) > 0 {
		p.keep(string(p.partial) + "\n")
		p.partial = nil
	}
	if p.running == "" {
		return
	}
	r := &Result{Name: javaName(p.running), Status: Fail, Ms: float64(time.Since(p.since).Microseconds()) / 1000, Output: p.real(unmark.Replace(p.text.String())), test: p.running}
	r.explain()
	if r.late {
		why, r.Message = "TIMEOUT", strings.TrimPrefix(r.Message, "test timed out ")
	}
	r.Message = strings.TrimSuffix(why+": "+r.Message, ": ")
	p.seen[p.running] = true
	p.running = ""
	p.done(r)
}

// message and place out of the output: the last "x_test.go:12: message", a crash's "panic: message", the first line of a trace that isn't jrt's
func (r *Result) explain() {
	file, at := "", 0
	lines := strings.Split(r.Output, "\n")
	for i, l := range lines {
		if m := logLine.FindStringSubmatch(l); m != nil {
			n, _ := strconv.Atoi(m[2])
			r.File, r.Line, r.Message = "go/simtest/"+m[1], n, m[3]
			//the rest of a long message is indented under it
			for _, more := range lines[i+1:] {
				if !strings.HasPrefix(more, "        ") || atLine.MatchString(more) {
					break
				}
				r.Message += "\n" + strings.TrimSpace(more)
			}
			continue
		}
		if x, ok := strings.CutPrefix(l, "panic: "); ok && !strings.Contains(l, "[recovered") || strings.HasPrefix(l, "fatal error: ") {
			r.late = r.late || strings.HasPrefix(l, "panic: test timed out")
			if r.Message == "" || r.late {
				r.Message = strings.TrimSpace(strings.TrimPrefix(x, "fatal error: "))
			}
			continue
		}
		if file != "" {
			continue
		}
		if m := atLine.FindStringSubmatch(l); m != nil && packages[m[1]] != "" {
			file = packages[m[1]] + m[3]
			at, _ = strconv.Atoi(m[4])
		} else if m := goFrame.FindStringSubmatch(l); m != nil && !strings.HasPrefix(m[1], "go/jrt/") {
			file = m[1]
			at, _ = strconv.Atoi(m[2])
		}
	}
	if file != "" {
		r.File, r.Line = file, at
	}
	if r.Message == "" {
		r.Message = lastLine(r.Output)
	}
}

func lastLine(s string) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(l[len(l)-1])
}

func (r *Result) String() string {
	s := fmt.Sprintf("%s %s  %s", r.Status, r.Name, seconds(r.Ms))
	if r.Bad() {
		if r.Known != "" {
			s += "  (known: " + r.Known + ")"
		} else if r.Before {
			s += "  (failed in the last run too)"
		}
		s += "\n    " + strings.TrimPrefix(r.Where()+": ", ": ") + strings.ReplaceAll(r.Message, "\n", "\n    ")
	}
	return s
}

func seconds(ms float64) string {
	if ms < 995 {
		return fmt.Sprintf("%.0f ms", ms)
	}
	return fmt.Sprintf("%.2f s", ms/1000)
}
