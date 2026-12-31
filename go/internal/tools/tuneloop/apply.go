package tuneloop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/tools/flywheelfit/np"
	. "biobuzz/internal/tools/matchreview/pyfmt"
)

type change struct {
	kind, key string
	from, to  []float64
}

func numbers(v any) []float64 {
	list, ok := v.([]any)
	if !ok {
		list = []any{v}
	}
	var out []float64
	for _, x := range list {
		n, ok := Num(x)
		if !ok || !np.Finite(n) {
			return nil
		}
		out = append(out, n)
	}
	return out
}

// the plan's ready items of these kinds
func readPlan(name string, kinds []string) (session string, out []change, err error) {
	path := loopPath(name, "plan.json")
	if !logdirs.IsFile(path) {
		return "", nil, errors.New("run analyze first")
	}
	p, err := readJSON(path)
	if err != nil {
		return "", nil, err
	}
	items, _ := p.Get("items").([]any)
	for _, i := range items {
		o, _ := i.(*Obj)
		c := change{kind: Str(o.Get("kind")), key: Str(o.Get("key"))}
		if !Truthy(o.Get("ready")) || !slices.Contains(kinds, c.kind) {
			continue
		}
		if c.kind != "table" {
			want := 1
			if c.kind == "pods" {
				want = 2
			}
			if c.from, c.to = numbers(o.Get("from")), numbers(o.Get("to")); len(c.from) != want || len(c.to) != want {
				return "", nil, fmt.Errorf("%s: %s has no usable from / to", path, c.key)
			}
		}
		out = append(out, c)
	}
	session, _ = p.Get("sht").(string)
	if session == "" {
		return "", nil, fmt.Errorf("%s names no SHT session", path)
	}
	return session, out, nil
}

func apply(a Values) error {
	name := a.Str("name")
	l, err := loadLoop(name)
	if err != nil {
		return err
	}
	kinds := []string{"table", "flywheel", "turret"}
	if only := a.Str("only"); only != "" {
		kinds = strings.Split(only, ",")
	}
	//hardware: never without --pods, whatever --only says
	kinds = slices.DeleteFunc(kinds, func(k string) bool { return k == "pods" })
	if a.Bool("pods") {
		kinds = append(kinds, "pods")
	}
	session, items, err := readPlan(name, kinds)
	if err != nil {
		return err
	}
	c, err := loadCode()
	if err != nil {
		return err
	}
	if was, err := logdirs.ReadText(loopPath(name, basisFile)); err == nil && strings.TrimSpace(was) != strings.TrimSpace(c.basis()) {
		return fmt.Errorf("the code changed since analyze %s (a tuner's run or another table went in): analyze again", name)
	}
	stale := c.stale(session)
	for _, i := range items {
		if why := stale[i.kind]; why != "" {
			return fmt.Errorf("%s not written: %s. Analyze again", i.key, why)
		}
	}
	drive, err := logdirs.ReadText(Constants("DrivetrainConstants.java"))
	if err != nil {
		return err
	}

	//everything is worked out before anything is written
	var done []string
	of := func(kind string) (out []change) {
		for _, i := range items {
			if i.kind == kind {
				out = append(out, i)
			}
		}
		return out
	}
	flywheel, pods := of("flywheel"), of("pods")
	for _, i := range flywheel {
		if err := c.setFlywheel(i.key, i.to[0]); err != nil {
			return err
		}
		done = append(done, fmt.Sprintf("%s %s -> %s", i.key, Fmt(i.from[0]), Fmt(i.to[0])))
	}
	for _, i := range of("turret") {
		key := strings.ToUpper(i.key)
		if err := c.setTuned(key, Fmt(i.to[0]/c.scale(i.key))); err != nil {
			return err
		}
		done = append(done, fmt.Sprintf("%s %s -> %s", key, Fmt(i.from[0]), Fmt(i.to[0])))
	}
	if err := c.setTuned("TUNE_LOOP_SHT", `"`+session+`"`); err != nil {
		return err
	}
	accepted := "loop," + name + "\nsht_session," + session + "\n"
	if run := c.marker("TURRET_AUTOTUNE"); run != "" {
		accepted += "from_turret," + run + "\n"
	}
	for _, k := range turretKnobs {
		v := c.turretTuned(k)
		if !np.Finite(v) {
			return errors.New("TunedConstants has no number for " + strings.ToUpper(k))
		}
		accepted += strings.ToUpper(k) + "," + Fmt(v) + "\n"
	}
	if len(pods) > 0 {
		for i, axis := range []string{"x", "y"} {
			if drive, err = writePod(drive, axis, pods[0].to[i]); err != nil {
				return err
			}
		}
		done = append(done, fmt.Sprintf("pods xPodOffset %s -> %s, yPodOffset %s -> %s", Fmt(pods[0].from[0]), Fmt(pods[0].to[0]), Fmt(pods[0].from[1]), Fmt(pods[0].to[1])))
	}

	if len(of("table")) > 0 {
		fmt.Print(toolLine("shot-video", "fit", "--apply"))
		text, ok, err := capture("shot-video", "fit", "--apply")
		if err != nil {
			return err
		}
		fmt.Println(text)
		if !ok {
			return errors.New("the table fit failed: nothing written")
		}
		if m := proposed.FindString(text); m != "" && !strings.Contains(text, "no change:") {
			done = append([]string{strings.TrimSpace(m)}, done...)
		}
	}
	type file struct{ path, text string }
	files := []file{{Constants("TunedConstants.java"), c.tuned}, {filepath.Join(loops(), "accepted.csv"), accepted}}
	if len(flywheel) > 0 {
		files = append(files, file{Constants("FlywheelConstants.java"), c.flywheel})
	}
	if len(pods) > 0 {
		files = append(files, file{Constants("DrivetrainConstants.java"), drive})
	}
	for _, f := range files {
		if err := writeJava(f.path, f.text); err != nil {
			return err
		}
	}

	what := "no changes; the SHT now starts from the code"
	if len(done) > 0 {
		what = strings.Join(done, "; ")
	}
	line := fmt.Sprintf("- %s, tune loop %s (SHT %s, reviews %s): %s", time.Now().Format("2006-01-02"), name, session, strings.Join(l.reviews(), ", "), what)
	if err := AppendText(filepath.Join(loops(), "CHANGES.md"), line+"\n"); err != nil {
		return err
	}
	applied := []any{}
	for _, d := range done {
		applied = append(applied, d)
	}
	l.Set("status", "applied")
	l.Set("applied", applied)
	if err := l.save(); err != nil {
		return err
	}
	fmt.Println(line)
	fmt.Println("Build and test on the robot. Next round: another SHT session + video, bb tune-loop start NAME2 ...")
	return nil
}

// AppendText adds to a file like Python's text mode.
func AppendText(path, s string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(strings.ReplaceAll(s, "\n", np.Newline)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
