package evolve

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"biobuzz/internal/cli"
	"biobuzz/internal/evolve/scorers"
)

func init() {
	cli.Register("evolve", "try many changes to the robot's constants or code in the sims at once: which is really better", Main)
}

func Main(args []string) int {
	o, err := parseArgs(args)
	if err == nil {
		err = o.check()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bb evolve:", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	switch o.command {
	case "", "help":
		fmt.Println(usage)
		return 0
	case "worker":
		if IsWorker() {
			WorkerMain(scorers.UseFake().Vars())
		}
		err = errors.New("worker is what bb evolve starts by itself")
	case "scorers", "knobs":
		err = list(ctx, o, os.Stdout)
	case "show":
		err = show(o.dirs, os.Stdout)
	case "resume":
		err = resume(ctx, o.dirs, os.Stdout)
	default:
		err = begin(ctx, args, o, os.Stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bb evolve:", err)
		return 1
	}
	return 0
}

func (o options) check() error {
	need := func(ok bool, say string) error {
		if ok {
			return nil
		}
		return errors.New(o.command + " " + say)
	}
	extra := func() error {
		if len(o.dirs) > 0 && o.command != "code" {
			return fmt.Errorf("%q isn't NAME=values", o.dirs[0])
		}
		if len(o.sets) > 0 && o.command != "compare" {
			return errors.New("--set goes with compare (--base sets something for the whole run)")
		}
		return need(o.score != "", "needs --score (bb evolve scorers lists them)")
	}
	switch o.command {
	case "", "help", "worker", "scorers", "knobs", "show", "resume":
		return nil
	case "-h", "--help":
		return errors.New("try: bb evolve help")
	case "sweep", "search":
		return errors.Join(need(len(o.params) > 0, "needs NAME=a..b"), extra())
	case "compare":
		return errors.Join(need(len(o.sets) > 0, "needs --set"), need(len(o.params) == 0, "takes --set, not NAME=values"), need(o.base == "", "starts from the first --set, not --base"), extra())
	case "code":
		return errors.Join(need(len(o.dirs) > 0, "needs folders of changed Java files"), need(o.base == "", "takes no --base"), extra())
	}
	return fmt.Errorf("no command %q (bb evolve help)", o.command)
}

type saved struct {
	Args  []string `json:"args"`
	Build string   `json:"build"`
}

func (s saved) write(dir string) error {
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "run.json"), b, 0o644)
}

func readSaved(dir string) (s saved, err error) {
	b, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(b, &s)
}

// newest first
func runs() []string {
	files, _ := filepath.Glob(filepath.Join(home(), "*", "run.json"))
	var out []string
	for _, f := range files {
		out = append(out, filepath.Base(filepath.Dir(f)))
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out
}

func has(run, file string) bool {
	_, err := os.Stat(filepath.Join(home(), run, file))
	return err == nil
}

func pickRun(named []string, ok func(string) bool, none string) (string, error) {
	if len(named) > 0 {
		if !has(named[0], "run.json") {
			return "", fmt.Errorf("no run %s in %s", named[0], home())
		}
		return named[0], nil
	}
	for _, r := range runs() {
		if ok(r) {
			return r, nil
		}
	}
	return "", errors.New(none)
}

func show(named []string, out io.Writer) error {
	r, err := pickRun(named, func(r string) bool { return has(r, "report.md") }, "no finished run")
	if err != nil {
		return err
	}
	b, err := os.ReadFile(filepath.Join(home(), r, "report.md"))
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s didn't finish: bb evolve resume %s", r, r)
	}
	fmt.Fprintf(out, "%s\n\n%s", filepath.ToSlash(filepath.Join(home(), r)), b)
	return err
}

func resume(ctx context.Context, named []string, out io.Writer) error {
	r, err := pickRun(named, func(r string) bool { return !has(r, "verdict.json") }, "no stopped run")
	if err != nil {
		return err
	}
	if has(r, "verdict.json") {
		return fmt.Errorf("%s finished: bb evolve show %s", r, r)
	}
	s, err := readSaved(filepath.Join(home(), r))
	if err != nil {
		return err
	}
	o, err := parseArgs(s.Args)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%s: bb evolve %s\n", r, strings.Join(s.Args, " "))
	return execute(ctx, filepath.Join(home(), r), s, o, out)
}

func begin(ctx context.Context, args []string, o options, out io.Writer) error {
	if err := os.MkdirAll(home(), 0o755); err != nil {
		return err
	}
	//the folder may be used from another place on resume
	args = append([]string(nil), args...)
	for i, a := range args {
		for _, d := range o.dirs {
			if abs, err := filepath.Abs(d); i > 0 && a == d && err == nil {
				args[i] = abs
			}
		}
	}
	now := time.Now().Format("20060102-150405")
	for k := 1; k < 100; k++ {
		dir := filepath.Join(home(), now)
		if k > 1 {
			dir = fmt.Sprintf("%s-%d", dir, k)
		}
		err := os.Mkdir(dir, 0o755)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		s := saved{Args: args}
		if err := s.write(dir); err != nil {
			return err
		}
		return execute(ctx, dir, s, o, out)
	}
	return errors.New("no free name for this run")
}

func execute(ctx context.Context, dir string, s saved, o options, screen io.Writer) error {
	file, err := os.OpenFile(filepath.Join(dir, "log.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()
	log := io.MultiWriter(screen, file)
	err = func() error {
		r, err := open(ctx, o, log)
		if err != nil {
			return err
		}
		defer r.close()
		r.dir, r.args = dir, s.Args
		if s.Build != "" && s.Build != r.lab.Base.Bin.ID {
			r.note("the robot's code, the sims or their data changed since this run was started, so everything was measured again")
		}
		if err := (saved{s.Args, r.lab.Base.Bin.ID}).write(dir); err != nil {
			return err
		}
		return r.do(ctx)
	}()
	//done is done, also when Ctrl-C came at the last moment
	if err == nil {
		return nil
	}
	name := filepath.Base(dir)
	if ctx.Err() != nil {
		return fmt.Errorf("stopped. What was measured is kept: bb evolve resume %s", name)
	}
	fmt.Fprintln(file, err)
	return fmt.Errorf("%w\n(%s; bb evolve resume %s goes on from here)", err, filepath.ToSlash(dir), name)
}

func list(ctx context.Context, o options, out io.Writer) error {
	print := func(infos []scorers.Info) {
		for _, i := range infos {
			fmt.Fprintf(out, "%-20s %s\n%20s worlds: %s\n", i.Name, i.Help, "", strings.Join(i.Worlds, ", "))
			for _, m := range i.Metrics {
				guard := ""
				if m.Guard {
					guard = fmt.Sprintf(" (guard: a change may not make it worse by more than %g)", m.Slack)
				}
				fmt.Fprintf(out, "%20s - %s%s\n", "", strings.TrimSpace(m.Name+" "+m.Unit), guard)
			}
		}
	}
	r, err := open(ctx, o, io.Discard)
	if err != nil {
		if o.command == "scorers" {
			print(fakeInfos())
		}
		return err
	}
	defer r.close()
	if o.command == "scorers" {
		print(r.has.Scorers)
		if !r.fake {
			fmt.Fprintln(out, "\nTo try the machinery on a made-up robot:")
			print(fakeInfos())
		}
		return nil
	}
	want := strings.ToLower(strings.Join(o.dirs, " "))
	var names []string
	for n := range r.has.Vars {
		if strings.Contains(strings.ToLower(n), want) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		line := fmt.Sprintf("%-62s %-8s %s", n, r.has.Vars[n].Kind, r.has.Vars[n].Value)
		if d := r.decl(n); d != nil {
			line += fmt.Sprintf("  %s:%d", d.File, d.Line)
		}
		if safety.MatchString(n) {
			line += "  [safety]"
		}
		fmt.Fprintln(out, line)
	}
	if len(names) == 0 {
		return fmt.Errorf("no constant with %q", want)
	}
	return nil
}

func fakeInfos() []scorers.Info {
	var out []scorers.Info
	for _, s := range scorers.NewFake().Scorers() {
		out = append(out, s.Info)
	}
	return out
}
