package main

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/robotlog"
	"biobuzz/jrt"
	"biobuzz/sim"
)

const help = `usage: bb sim-vs-log [run ...|comp|all] [options]

The commands of recorded runs (logs/RobotLog) through the Sim's own models (Sim/data/sudoxe_plant.properties), from the robot's own
state, and how far the Sim ends from what the log shows. Medians; the 95 % range draws whole runs again.

  run             part of a run's name (20280612-131859), "last", "comp" (LM3 day on, the default) or "all" (sudoxE's TeleOps, 06-11 on)
  --hold, --fit   only the third of the runs kept for checking / only the other two thirds (by name, never by result)
  --split         both, one after the other
  --set key=value a plant value tried for this run only, any key of the properties file or db.<profile key>; again for more
  --search a,b,c  tries scales of those keys on the --fit runs and prints what lowers the drive or turret error (writes nothing)
  --each text     every run's own medians of the lines with this text
  --worst n       the n worst seconds, to look at with --show
  --show turret:131859:12.5   (or drive:...) the second from there, robot and Sim side by side
  --show speeds:141229:0      every steady speed of the turret in a run
  --runs          which run is in which part
`

func main() {
	var names []string
	part, list, search, showing, each, worst := "", false, "", "", "", 0.0
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		value := func() string {
			i++
			if i >= len(args) {
				fail("%s needs a value", args[i-1])
			}
			return args[i]
		}
		switch a := args[i]; a {
		case "-h", "--help", "help":
			fmt.Print(help)
			return
		case "--hold", "--fit", "--split":
			part = a[2:]
		case "--runs":
			list = true
		case "--each":
			each = value()
		case "--show":
			showing = value()
		case "--worst":
			worst, _ = strconv.ParseFloat(value(), 64)
		case "--search":
			search = value()
		case "--set":
			k, v, _ := strings.Cut(value(), "=")
			x, err := strconv.ParseFloat(v, 64)
			if err != nil {
				fail("--set key=value: %v", err)
			}
			set(k, x)
		default:
			if strings.HasPrefix(a, "-") {
				fail("no option %s (--help)", a)
			}
			names = append(names, a)
		}
	}
	runs, err := pick(names)
	if err != nil {
		fail("%v", err)
	}
	if list {
		for _, n := range runs {
			fmt.Println(map[bool]string{true: "check", false: "fit  "}[held(n)], n)
		}
		return
	}
	recs := make([]*rec, len(runs))
	errs := make([]error, len(runs))
	atOnce(len(runs), func(i int) { recs[i], errs[i] = load(runs[i]) })
	var good []*rec
	for i, e := range errs {
		if e != nil {
			fmt.Fprintln(os.Stderr, "skipped", runs[i]+":", e)
		} else if recs[i].rows > 60 && recs[i].has("time.t") {
			good = append(good, recs[i])
		}
	}
	if showing != "" {
		show(good, showing)
		return
	}
	if search != "" {
		doSearch(good, strings.Split(search, ","))
		return
	}
	t, note := compare(good)
	if each != "" {
		t.each(each)
		return
	}
	print := func(title string, which func(string) bool) {
		fmt.Printf("== %s\n", title)
		t.print(which)
		fmt.Println()
	}
	switch part {
	case "hold":
		print("runs kept for checking", held)
	case "fit":
		print("the other runs", func(n string) bool { return !held(n) })
	case "split":
		print("the runs numbers may come from", func(n string) bool { return !held(n) })
		print("runs kept for checking", held)
	default:
		print(fmt.Sprintf("%d runs", len(good)), nil)
	}
	fmt.Println(note)
	sort.Slice(t.worst, func(i, j int) bool { return t.worst[i].off > t.worst[j].off })
	for i, b := range t.worst {
		if float64(i) >= worst {
			break
		}
		fmt.Printf("  %6.1f off, %-34s %s at %.2f s\n", b.off, b.what, b.run, b.at)
	}
}

func fail(f string, a ...any) {
	fmt.Fprintf(os.Stderr, "sim-vs-log: "+f+"\n", a...)
	os.Exit(2)
}

func set(k string, x float64) {
	sim.MeasuredPlant_static()
	if !sim.MeasuredPlant_VALUES.Get(k).Ok && !strings.HasPrefix(k, "db.") {
		fail("the plant has no %s", k)
	}
	sim.MeasuredPlant_VALUES.Put(k, jrt.Double_valueOf(x))
	sim.MeasuredPlant_FROM.Put(k, "--set")
	// read once at the start, so the plant alone doesn't change them
	switch k {
	case "loop.follows":
		sim.CodeLoop_FOLLOWS = x
	case "loop.spread":
		sim.CodeLoop_SPREAD = x
	}
}

func pick(names []string) ([]string, error) {
	all := robotlog.Names(logdirs.Runs())
	from := func(first string) (out []string) {
		for _, n := range all {
			if n >= first {
				out = append(out, n)
			}
		}
		return
	}
	if len(names) == 0 {
		return from(firstComp), nil
	}
	var out []string
	for _, n := range names {
		switch n {
		case "comp":
			out = append(out, from(firstComp)...)
		case "all":
			out = append(out, from("20280611-174526")...)
		case "last":
			out = append(out, all[len(all)-1])
		default:
			found := false
			for _, a := range all {
				if strings.Contains(a, n) {
					out = append(out, a)
					found = true
				}
			}
			if !found {
				return nil, fmt.Errorf("no run like %q in %s", n, logdirs.Runs())
			}
		}
	}
	return out, nil
}

func atOnce(n int, f func(i int)) {
	var wg sync.WaitGroup
	gate := make(chan struct{}, 6)
	for i := range n {
		wg.Add(1)
		gate <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-gate }()
			f(i)
		}()
	}
	wg.Wait()
}

// the profile a fresh Sim would have: the plant file, then the Catalog's examples for the rest
func params() *sim.RobotParams {
	dir := jrt.Files_createTempDirectory("sim-vs-log")
	db := sim.ProfileDb_open(dir.Resolve_String("p.db"))
	sim.MeasuredPlant_writeTo(db, false)
	db.FillExamples()
	return sim.NewRobotParams(db)
}

func compare(recs []*rec) (*table, string) {
	rp := params()
	drive, odo := rp.Drive(), rp.Odometry()
	battery := rp.Battery(math.NaN())
	delay := sim.MeasuredPlant_get("drive.commandDelay")
	tp := plantTurret()
	tables := make([]*table, len(recs))
	blocked, total := make([]int, len(recs)), make([]int, len(recs))
	atOnce(len(recs), func(i int) {
		r, t := recs[i], &table{}
		tables[i] = t
		driving := !strings.Contains(r.name, "Tuner") && !strings.Contains(r.name, "Autotuner")
		if d := driveOf(r); d != nil && driving {
			blocked[i], total[i] = t.drive(d, drive, delay)
			t.moves(d, drive, delay)
		}
		if l := turretOf(r); l != nil && strings.Contains(r.name, "TurretAutotuner") {
			t.steadySpeed(l, tp, nil)
		} else if l != nil && driving {
			t.turret(l, tp)
			t.turnStops(l, tp)
			t.steadySpeed(l, tp, nil)
		}
		old := !twoMotors(r.name)
		if !strings.Contains(r.name, "WIPTest") {
			// the observer counts two balls close together as one
			t.wheel(r, plantWheel(old), sim.MeasuredPlant_get("fly.ballDrop")/(1-sim.MeasuredPlant_get("fly.doubleShare")))
		}
		if driving {
			t.battery(r, battery)
			t.supply(r, drive, delay, battery)
			t.loops(r)
			t.drift(r, odo, 0.018, 0.027)
			t.turning(r)
		}
	})
	all := &table{}
	for _, t := range tables {
		all.merge(t)
	}
	b, n := 0, 0
	for i := range recs {
		b += blocked[i]
		n += total[i]
	}
	note := fmt.Sprintf("Left out: %d of %d driving seconds where the robot hardly moved though the Sim did (against a wall, robot or POLLEN).", b, n)
	var o, w, f []float64
	for _, r := range recs {
		if a, b, c, ok := batteryFit(r); ok && !strings.Contains(r.name, "Tuner") && !held(r.name) {
			o, w, f = append(o, a), append(w, b), append(f, c)
		}
	}
	if len(o) > 2 {
		note += fmt.Sprintf("\nBattery of each run over 60 s, V = open - ohm x A - fall x Ah, %d runs not kept for checking: open %.2f V (%.2f..%.2f), %.3f ohm (%.3f..%.3f), %.2f V/Ah (%.2f..%.2f), quartiles.",
			len(o), median(o), pct(o, .25), pct(o, .75), median(w), pct(w, .25), pct(w, .75), median(f), pct(f, .25), pct(f, .75))
	}
	for _, k := range all.order {
		l := all.lines[k]
		if len(l.sim.byRun) == 0 && len(l.robot.byRun) > 0 {
			v := l.robot.all(nil)
			plant := map[string]string{"blocker open to the first ball": "fly.firstContact", "gap to the next ball": "fly.interval"}[l.what]
			if plant == "" {
				continue
			}
			note += fmt.Sprintf("\n%s, %s: robot %.3f s median (quartiles %.3f..%.3f, %d in %d runs), Sim %s %.3f", l.system, l.what, median(v), pct(v, .25), pct(v, .75), len(v), len(l.robot.byRun), plant, sim.MeasuredPlant_get(plant))
		}
	}
	return all, note
}

func (t *table) merge(o *table) {
	t.worst = append(t.worst, o.worst...)
	for _, k := range o.order {
		a := o.lines[k]
		l := t.at(a.system, a.what, a.unit)
		for run, v := range a.err.byRun {
			for _, x := range v {
				l.err.add(run, x)
			}
		}
		for run, v := range a.robot.byRun {
			for _, x := range v {
				l.robot.add(run, x)
			}
		}
		for run, v := range a.sim.byRun {
			for _, x := range v {
				l.sim.add(run, x)
			}
		}
	}
}

// one number to lower: how far off the drive's place, or the turret's angle, is
func doSearch(recs []*rec, keys []string) {
	var fit, check []*rec
	for _, r := range recs {
		if held(r.name) {
			check = append(check, r)
		} else {
			fit = append(fit, r)
		}
	}
	turret := strings.HasPrefix(keys[0], "turret.")
	cost := func(rs []*rec) float64 {
		drive, delay, tp := (*sim.MecanumDrive_Params)(nil), sim.MeasuredPlant_get("drive.commandDelay"), plantTurret()
		if !turret {
			drive = params().Drive()
		}
		got := make([][]float64, len(rs))
		atOnce(len(rs), func(i int) {
			t := &table{}
			if strings.Contains(rs[i].name, "Tuner") {
				return
			}
			if turret {
				if l := turretOf(rs[i]); l != nil {
					t.turret(l, tp)
				}
			} else if d := driveOf(rs[i]); d != nil {
				t.drive(d, drive, delay)
			}
			for _, k := range t.order {
				l := t.lines[k]
				if strings.HasSuffix(l.what, ": place") && !strings.HasPrefix(l.what, "slow") || strings.HasSuffix(l.what, "off after 0.6 s") && !strings.Contains(l.what, "chain") && !strings.Contains(l.what, "FIArm") {
					got[i] = append(got[i], l.err.all(nil)...)
				}
				if strings.HasSuffix(l.what, "turning: turned") {
					for _, e := range l.err.all(nil) {
						got[i] = append(got[i], 0.15*e)
					}
				}
			}
		})
		s, n := 0.0, 0.0
		for _, g := range got {
			for _, e := range g {
				s += min(absf(e), 15)
				n++
			}
		}
		return s / n
	}
	at := make([]float64, len(keys))
	for i, k := range keys {
		at[i] = sim.MeasuredPlant_get(k)
	}
	was := append([]float64{}, at...)
	best := cost(fit)
	before := cost(check)
	fmt.Printf("now: %.3f on %d fit runs, %.3f on %d check runs (mean off, capped at 15)\n", best, len(fit), before, len(check))
	for step := 1.25; step > 1.02; step = 1 + (step-1)*0.6 {
		for i, k := range keys {
			for _, s := range []float64{step, 1 / step} {
				for {
					set(k, at[i]*s)
					c := cost(fit)
					if c >= best-1e-4 {
						set(k, at[i])
						break
					}
					best, at[i] = c, at[i]*s
				}
			}
		}
		fmt.Printf("  step %.3f: %.3f", step, best)
		for i, k := range keys {
			fmt.Printf("  %s %.4g", k, at[i])
		}
		fmt.Println()
	}
	fmt.Printf("after: %.3f on the fit runs, %.3f on the check runs (was %.3f)\n", best, cost(check), before)
	for i, k := range keys {
		fmt.Printf("  %s %.4g -> %.4g\n", k, was[i], at[i])
	}
}

func absf(v float64) float64 { return max(v, -v) }
