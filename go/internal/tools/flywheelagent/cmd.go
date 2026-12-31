// Package flywheelagent is bb flywheel-agent: Flywheel Autotuner (kind=wheel) and Shot Tuner (kind=shots) results -> the code.
package flywheelagent

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"biobuzz/internal/cli"
	"biobuzz/internal/logdirs"
	. "biobuzz/internal/tools/matchreview/pyfmt"
	"biobuzz/internal/tools/tuneloop"
	"biobuzz/internal/tools/tuningpull"
)

//go:embed help/*.help
var helpFiles embed.FS

func init() {
	cli.Register("flywheel-agent", "Flywheel Autotuner / Shot Tuner results into the code: list, show, apply", run)
}

func parser() *Parser {
	help := func(name string) string {
		b, err := helpFiles.ReadFile("help/" + name + ".help")
		if err != nil {
			panic(err)
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	sub := func(name string, args ...Arg) *Parser {
		return &Parser{Name: name, Prog: "bb flywheel-agent " + name, Help: help(name), Args: args}
	}
	session := Arg{Name: "session", Kind: 's', Nargs: '?'}
	return &Parser{Name: "flywheel_agent", Prog: "bb flywheel-agent", Help: help("root"), Subs: []*Parser{
		sub("list"), sub("show", session), sub("apply", session, Arg{Name: "--apply", Kind: 'b'}),
	}}
}

func run(argv []string) int {
	cmd, a, code := parser().Parse(argv, os.Stdout, os.Stderr)
	if code >= 0 {
		return code
	}
	b, err := load()
	if err == nil {
		switch cmd {
		case "list":
			b.list()
		case "show":
			err = b.show(a.Str("session"))
		case "apply":
			err = b.apply(a.Str("session"), a.Bool("apply"))
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// the sessions here and the constants they go into
type bench struct {
	sessions []session // oldest first
	tuned    string
}

func load() (*bench, error) {
	s, err := readSessions()
	if err != nil {
		return nil, err
	}
	tuned, err := logdirs.ReadText(tuneloop.Constants("TunedConstants.java"))
	return &bench{s, tuned}, err
}

func (b *bench) marker(kind string) (string, bool) {
	text, _, _, ok := tuneloop.JavaField(b.tuned, markers[kind])
	return strings.Trim(text, `"`), ok
}

func (b *bench) list() {
	for _, s := range b.sessions {
		why := s.problem()
		what := "ok"
		if _, known := markers[s.r["kind"]]; known {
			if m, ok := b.marker(s.r["kind"]); ok && m == s.name {
				what = "applied"
			}
		}
		if what == "ok" && why != "" {
			what = "refused: " + why
		}
		fmt.Printf("%s %-6s %s\n", s.name, s.get("kind", "?"), what)
	}
}

func (b *bench) pick(name string) (session, error) {
	for i := len(b.sessions) - 1; i >= 0; i-- {
		if strings.Contains(b.sessions[i].name, name) {
			return b.sessions[i], nil
		}
	}
	like := ""
	if name != "" {
		like = " like " + ReprString(name)
	}
	return session{}, fmt.Errorf("no session%s in %s: run the Flywheel Autotuner or Shot Tuner, then bb logs move", like, logdirs.FlywheelAgent())
}

// newest usable session of this kind, "" if none
func (b *bench) newest(kind string) string {
	for i := len(b.sessions) - 1; i >= 0; i-- {
		if s := b.sessions[i]; s.r["kind"] == kind && s.problem() == "" {
			return s.name
		}
	}
	return ""
}

func (b *bench) folder(name string) string {
	for _, s := range b.sessions {
		if s.name == name {
			return s.folder
		}
	}
	return ""
}

func (b *bench) nextBuild() {
	for _, k := range [][2]string{{"wheel", "TunedConstants FLYWHEEL_*"}, {"shots", "the ShooterConstants shot table"}} {
		kind, what := k[0], k[1]
		now, ok := b.marker(kind)
		switch newest := b.newest(kind); {
		case newest == "":
			fmt.Printf("next build, %s: no valid %s result here, %s stays as it is\n", kind, kind, what)
		case now >= newest && !tuningpull.Rewritten(b.folder(now)):
			fmt.Printf("next build, %s: %s already holds %s\n", kind, what, now)
		default:
			if !ok || now == "" {
				now = "none"
			}
			fmt.Printf("next build, %s: puts %s into %s on its own (now: %s)\n", kind, newest, what, now)
		}
	}
}

func (b *bench) show(name string) error {
	s, err := b.pick(name)
	if err != nil {
		return err
	}
	fmt.Println("session", s.folder)
	pairs := make([]string, len(s.keys))
	for i, k := range s.keys {
		pairs[i] = k + " " + s.r[k]
	}
	if len(pairs) == 0 {
		pairs = []string{"no result.properties"}
	}
	fmt.Println(strings.Join(pairs, ", "))
	if why := s.problem(); why != "" {
		fmt.Println("REFUSED: " + why)
	} else {
		fmt.Println("usable")
	}
	if path := filepath.Join(s.folder, "decisions.txt"); logdirs.IsFile(path) {
		text, err := logdirs.ReadText(path)
		if err != nil {
			return err
		}
		fmt.Println(strings.TrimSpace("x" + text)[1:])
	}
	b.nextBuild()
	return nil
}

func replaceList(src, name string, values []float64) (string, error) {
	m := regexp.MustCompile(`\b` + name + `\s*=\s*new ArrayList<>\(Arrays\.asList\(([^)]*)\)\)`).FindStringSubmatchIndex(src)
	if m == nil {
		return src, errors.New("ShooterConstants has no " + name + " list")
	}
	repr, java := make([]string, len(values)), make([]string, len(values))
	for i, v := range values {
		repr[i], java[i] = Float(v), F("%.1f", v)
	}
	fmt.Printf("%s [%s] -> [%s]\n", name, src[m[2]:m[3]], strings.Join(repr, ", "))
	return src[:m[2]] + strings.Join(java, ", ") + src[m[3]:], nil
}

func (b *bench) apply(name string, write bool) error {
	s, err := b.pick(name)
	if err != nil {
		return err
	}
	fmt.Println("session", s.folder)
	if why := s.problem(); why != "" {
		return fmt.Errorf("REFUSED %s: %s", s.name, why)
	}
	kind := s.r["kind"]
	if m, ok := b.marker(kind); ok && m == s.name && !tuningpull.Rewritten(s.folder) {
		return fmt.Errorf("REFUSED %s: already applied (TunedConstants.%s)", s.name, markers[kind])
	}
	needed := []string{markers[kind]}
	if kind == "wheel" {
		for _, k := range tuningpull.WheelKeys {
			needed = append(needed, constant(k.Key))
		}
	}
	var missing []string
	for _, k := range needed {
		if _, _, _, ok := tuneloop.JavaField(b.tuned, k); !ok {
			missing = append(missing, k)
		}
	}
	if missing != nil {
		return fmt.Errorf("TunedConstants has no %s: build once so it is generated with them", strings.Join(missing, ", "))
	}
	set := func(src, key, text string) (string, error) {
		src, ok := tuneloop.SetConstant(src, key, text)
		if !ok {
			return src, fmt.Errorf("TunedConstants' %s isn't a `public static ... = ...;` line: nothing written", key)
		}
		return src, nil
	}
	tuned, shooter := b.tuned, ""
	var done []string
	if kind == "wheel" {
		for _, k := range tuningpull.WheelKeys {
			v, _ := number(s.r[k.Key])
			old, _, _, _ := tuneloop.JavaField(tuned, constant(k.Key))
			if tuned, err = set(tuned, constant(k.Key), tuneloop.Fmt(v)); err != nil {
				return err
			}
			done = append(done, fmt.Sprintf("%s %s -> %s", constant(k.Key), old, tuneloop.Fmt(v)))
		}
		fmt.Println(strings.Join(done, "\n"))
	} else {
		d, _ := numbers(s.r["distances"])
		v, _ := numbers(s.r["velocities"])
		if shooter, err = logdirs.ReadText(tuneloop.Constants("ShooterConstants.java")); err != nil {
			return err
		}
		if shooter, err = replaceList(shooter, "FLYWHEEL_DISTANCES", d); err != nil {
			return err
		}
		if shooter, err = replaceList(shooter, "FLYWHEEL_VELOCITIES", v); err != nil {
			return err
		}
		done = append(done, fmt.Sprintf("shot table %d points (angle %s, exit gain %s)", len(d), s.get("angle", "?"), s.get("exit_gain", "?")))
	}
	if tuned, err = set(tuned, markers[kind], `"`+s.name+`"`); err != nil {
		return err
	}
	b.nextBuild()
	if n := b.newest(kind); n > s.name {
		fmt.Printf("WARNING: %s is newer and valid: the next build replaces what you apply here with it\n", n)
	}
	if !write {
		fmt.Println("(dry run: add --apply to write)")
		return nil
	}
	if err := os.WriteFile(tuneloop.Constants("TunedConstants.java"), []byte(tuned), 0o644); err != nil {
		return err
	}
	if shooter != "" {
		if err := os.WriteFile(tuneloop.Constants("ShooterConstants.java"), []byte(shooter), 0o644); err != nil {
			return err
		}
	}
	if err := tuningpull.MarkApplied(s.folder); err != nil {
		return err
	}
	line := fmt.Sprintf("- %s, %s: %s\n", time.Now().Format("2006-01-02"), s.name, strings.Join(done, "; "))
	if err := tuneloop.AppendText(filepath.Join(logdirs.FlywheelAgent(), "CHANGES.md"), line); err != nil {
		return err
	}
	fmt.Println("written. Build and test on the robot.")
	return nil
}
