package turretfit

import (
	"errors"
	"math"
	"os"
	"slices"
	"strings"

	"biobuzz/internal/logdirs"
	"biobuzz/internal/tools/flywheelfit/np"
)

var (
	base      = vec{11374.8, 0.046, 0.0361, 1.011, 1.163, 0.0828, 118456, 26233, 0, 1.0}
	baseCoast = vec{11374.8, 0.046, 0.0361, 1.011, 1.163, 0.0828, 118456, 26233, 71702, 1.0}
	starts    = [2]struct {
		label    string
		x, scale vec
	}{
		{"linear", base, vec{2000, 0.02, 0.015, 0.25, 0.25, 0.03, 40000, 6000, 0, 0.3}},
		{"coast", baseCoast, vec{2000, 0.02, 0.015, 0.25, 0.25, 0.03, 40000, 6000, 20000, 0.3}},
	}
)

func say(format string, args ...any) { os.Stdout.WriteString(np.Sprintf(format, args...)) }

func summary(r record) {
	low, high := math.Inf(1), math.Inf(-1)
	loud := 0
	for _, t := range r.t {
		if !math.IsNaN(t) {
			low, high = min(low, t), max(high, t)
		}
	}
	for _, u := range r.u {
		if math.Abs(nan0(u)) > 0.3 {
			loud++
		}
	}
	say("%-36s %6d samples, %5.0f s, |u|>0.3 V %4.0f%%\n", r.name, len(r.t), high-low, 100*(float64(loud)/float64(len(r.u))))
}

func fit(args []string) error {
	rs, err := runs()
	if err != nil {
		return err
	}
	for _, r := range rs {
		summary(r)
	}
	w := windows(rs)
	shuffle(newPCG(1), w)
	var train, test []window
	for i, x := range w {
		if i%2 == 0 {
			train = append(train, x)
		} else {
			test = append(test, x)
		}
	}
	say("windows %d\n", len(w))
	if len(test) == 0 {
		return errors.New("not enough turret data to fit")
	}
	dtr, dte := pack(train), pack(test)
	for _, s := range starts {
		say("%-28s train %.3f test %.3f deg^2\n", "autotuner model, "+s.label, cost(s.x, dtr), cost(s.x, dte))
	}
	iters, err := iterations(args)
	if err != nil {
		return err
	}
	var found [2]struct {
		p     vec
		v, te float64
	}
	done := [2]chan bool{make(chan bool), make(chan bool)}
	for i, s := range starts {
		go func() {
			p, v := nelder(func(q vec) float64 { return cost(q, dtr) }, s.x, s.scale, iters)
			found[i].p, found[i].v, found[i].te = p, v, cost(p, dte)
			close(done[i])
		}()
	}
	best := -1
	for i, s := range starts {
		<-done[i]
		f := found[i]
		var parts []string
		for k, n := range names {
			parts = append(parts, np.Sprintf("%s=%.4g", n, f.p[k]))
		}
		say("fit %-6s train %.3f test %.3f :: %s\n", s.label, f.v, f.te, strings.Join(parts, ", "))
		if best < 0 || f.te < found[best].te {
			best = i
		}
	}
	p, label := found[best].p, starts[best].label
	by := map[string][]window{}
	var order []string
	for _, x := range test {
		if by[x.run] == nil {
			order = append(order, x.run)
		}
		by[x.run] = append(by[x.run], x)
	}
	slices.Sort(order)
	for _, run := range order {
		d := pack(by[run])
		say("  %-36s %4d windows: autotuner %.3f, fit %.3f deg^2\n", run, len(by[run]), cost(starts[best].x, d), cost(p, d))
	}
	var j strings.Builder
	j.WriteString("{\n")
	for k, n := range names {
		j.WriteString(" \"" + n + "\": " + np.Repr(p[k]) + ",\n")
	}
	j.WriteString(" \"model\": \"" + label + "\"\n}")
	return os.WriteFile(logdirs.Root()+"/Sim/out/turret_fit.json", []byte(strings.ReplaceAll(j.String(), "\n", np.Newline)), 0o644)
}
