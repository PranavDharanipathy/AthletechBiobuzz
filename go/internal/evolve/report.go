package evolve

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Report struct {
	Dir     string
	Command string
	Scorer  string
	Help    string
	//which build and data the numbers come from
	Build  string
	Seed   int64
	Seeds  Seeds
	Used   int
	Notes  []string
	Ranks  []Rank
	Params []Param
	//a search chose them
	Picked bool
	//set in the "now" too: what --base or the first --set asked for, and with what follows from it
	Asked Set
	Now   Set
	Java  *javaCode
	Vars  map[string]VarInfo
	//verdicts of the ones that went to the held-out seeds
	Verdicts []Verdict
	Jobs     int
	Cached   int
	Busy     float64
	Took     time.Duration
	Workers  int
	Checked  int
	Earlier  int
}

func num(x float64) string {
	a := math.Abs(x)
	switch {
	case math.IsNaN(x):
		return "-"
	case a >= 1000:
		return fmt.Sprintf("%.0f", x)
	case a >= 100:
		return fmt.Sprintf("%.1f", x)
	case a >= 1:
		return fmt.Sprintf("%.2f", x)
	case a == 0:
		return "0"
	}
	return fmt.Sprintf("%.3g", x)
}

func seedList(s []int64) string {
	parts := make([]string, len(s))
	for i, x := range s {
		parts[i] = fmt.Sprint(x)
	}
	return strings.Join(parts, " ")
}

func (r *Report) change(v Verdict) []string {
	var out []string
	for _, s := range v.Change {
		was := "?"
		if i, ok := r.Vars[s.Name]; ok {
			was = i.Value
		}
		if x, ok := r.Now.Get(s.Name); ok {
			was = x
		}
		line := fmt.Sprintf("%s: %s -> %s", s.Name, was, s.Value)
		if r.Java != nil {
			if d := r.Java.find(s.Name); d != nil {
				line += fmt.Sprintf("  (%s:%d)", d.File, d.Line)
				if d.Class == "TunedConstants" {
					line += ", which the build's pull rewrites from a newer robot run"
				}
			}
		}
		out = append(out, line)
		for _, p := range r.Params {
			if p.Name == s.Name && p.atEdge(s.Value) {
				out = append(out, "  at the edge of what was searched: the best may lie past it")
			}
		}
	}
	if v.Files != nil {
		out = append(out, v.Name+": changes "+strings.Join(v.Files, ", "))
	}
	if len(out) == 0 {
		out = append(out, v.Name)
	}
	var follows []string
	for _, s := range v.Set {
		_, asked := v.Change.Get(s.Name)
		if was, _ := r.Now.Get(s.Name); !asked && was != s.Value {
			follows = append(follows, s.Name+"="+s.Value)
		}
	}
	if len(follows) > 0 {
		out = append(out, "  followed by "+strings.Join(follows, ", "))
	}
	return out
}

func (r *Report) worlds(b *strings.Builder, list []WorldVerdict, alpha float64) {
	fmt.Fprintf(b, "| world | seeds | cost now | new | difference | %.4g%% interval | p | |\n|---|---|---|---|---|---|---|---|\n", 100*(1-2*alpha))
	for _, w := range list {
		word := "within the noise"
		if w.Better {
			word = "better"
		}
		if w.Worse {
			word = "WORSE"
		}
		if w.Same {
			word = "no change at all"
		}
		pct := ""
		if w.Now != 0 {
			pct = fmt.Sprintf(" (%+.1f%%)", 100*w.Diff.Mean/math.Abs(w.Now))
		}
		p := fmt.Sprintf("%.2g", w.Diff.P())
		if w.Diff.P() < 1e-4 {
			p = "<0.0001"
		}
		fmt.Fprintf(b, "| %s | %d | %s | %s | %s%s | %s .. %s | %s | %s |\n", w.World, w.Diff.N, num(w.Now), num(w.New), num(w.Diff.Mean), pct, num(w.Diff.Lo), num(w.Diff.Hi), p, word)
	}
}

func (r *Report) metrics(b *strings.Builder, list []WorldVerdict) {
	if len(list) == 0 || len(list[0].Metrics) == 0 {
		return
	}
	b.WriteString("\n| world |")
	for _, m := range list[0].Metrics {
		name := m.Name
		if m.Unit != "" {
			name += " (" + m.Unit + ")"
		}
		if m.Guard {
			name += " [guard]"
		}
		b.WriteString(" " + name + " |")
	}
	b.WriteString("\n|---|" + strings.Repeat("---|", len(list[0].Metrics)) + "\n")
	for _, w := range list {
		fmt.Fprintf(b, "| %s |", w.World)
		for _, m := range w.Metrics {
			fmt.Fprintf(b, " %s -> %s", num(m.Now), num(m.New))
			if m.Broken {
				b.WriteString(" BROKEN")
			}
			b.WriteString(" |")
		}
		b.WriteString("\n")
	}
}

func (r *Report) String() string {
	return fmt.Sprintf("# bb evolve: %s\n\n    bb evolve %s\n\n%s: %s. Lower cost is better.\n\n", r.Scorer, r.Command, r.Scorer, r.Help) + r.verdicts() + r.candidates() + r.run()
}

func (r *Report) verdicts() string {
	b := &strings.Builder{}
	if len(r.Verdicts) == 0 {
		b.WriteString("**NOTHING BETTER**: nothing beat the code as it is on the training seeds, so the held-out seeds stayed unused.\n\n")
	}
	for _, v := range r.Verdicts {
		fmt.Fprintf(b, "## %s\n\n", v.Word)
		for _, w := range v.Why {
			fmt.Fprintf(b, "- %s\n", w)
		}
		if len(v.Why) > 0 {
			b.WriteString("\n")
		}
		for _, line := range r.change(v) {
			fmt.Fprintf(b, "    %s\n", line)
		}
		if v.Better {
			b.WriteString("\n**Ask before deploying: this changes what the hardware does.** It's a sim result; nothing was written to TeamCode. Change the Java by hand, then check it on the robot.\n")
		} else {
			b.WriteString("\nKeep the code as it is. Nothing was written to TeamCode.\n")
		}
		if v.Worlds != nil {
			b.WriteString("\nHeld-out seeds (the search never saw them; this decides):\n\n")
			r.worlds(b, v.Worlds, v.Alpha)
			r.metrics(b, v.Worlds)
		}
		if v.Train != nil {
			if r.Picked {
				b.WriteString("\nTraining seeds (it was picked on these, so they flatter it):\n\n")
			} else {
				b.WriteString("\nTraining seeds (they only set how many held-out ones it takes):\n\n")
			}
			r.worlds(b, v.Train, v.Alpha)
		}
		if v.Tests != nil {
			t := v.Tests
			fmt.Fprintf(b, "\nTests with the change: %d pass, %d fail, %d skipped (without it: %d, %d, %d).\n", t.New.Passed, len(t.New.Failed), t.New.Skipped, t.Now.Passed, len(t.Now.Failed), t.Now.Skipped)
			for _, n := range t.Broke {
				fmt.Fprintf(b, "- fails with it, not without it: %s %s\n", n, firstLine(t.New.Failed[n]))
			}
			for _, n := range t.Both {
				fmt.Fprintf(b, "- fails with and without it: %s %s\n", n, firstLine(t.New.Failed[n]))
			}
			for _, n := range t.Fixed {
				fmt.Fprintf(b, "- passes with it, fails without it: %s\n", n)
			}
		} else if v.Better {
			b.WriteString("\nThe tests were NOT run with the change.\n")
		}
		b.WriteString("\n")
	}
	if len(r.Notes) > 0 {
		b.WriteString("## Notes\n\n")
		for _, n := range r.Notes {
			fmt.Fprintf(b, "- %s\n", n)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (r *Report) candidates() string {
	b := &strings.Builder{}
	if len(r.Ranks) > 0 {
		b.WriteString("## Candidates on the training seeds\n\n| change | seeds | cost, average world | worst world | |\n|---|---|---|---|---|\n")
		for i, k := range r.Ranks {
			if i == 60 {
				fmt.Fprintf(b, "| ... %d more in verdict.json | | | | |\n", len(r.Ranks)-i)
				break
			}
			name := k.Name
			if name == "" {
				name = "(as it is)"
			}
			if k.Score.Err != "" {
				fmt.Fprintf(b, "| %s | %d | | | out: %s |\n", name, k.Seeds, strings.ReplaceAll(firstLine(k.Score.Err), "|", "/"))
				continue
			}
			mean, worst := 0.0, math.Inf(-1)
			for _, w := range k.Score.Rel {
				p := 0.0
				for _, x := range w {
					p += x / float64(len(w))
				}
				mean += p / float64(len(k.Score.Rel))
				worst = math.Max(worst, p)
			}
			fmt.Fprintf(b, "| %s | %d | %+.2f%% | %+.2f%% | |\n", name, k.Seeds, 100*mean, 100*worst)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (r *Report) run() string {
	b := &strings.Builder{}
	fmt.Fprintf(b, "## Seeds\n\nseed %d. Training: %s\n\n", r.Seed, seedList(r.Seeds.Train))
	fmt.Fprintf(b, "Held out (%d of %d used): %s\n\n", r.Used, len(r.Seeds.Held), seedList(r.Seeds.Held))
	fmt.Fprintf(b, "## Run\n\nbuild and data %s, %d workers, %d jobs run, %d answered from earlier runs, %.1f s of sim in %.1f s", r.Build, r.Workers, r.Jobs, r.Cached, r.Busy, r.Took.Seconds())
	if r.Checked > 0 {
		fmt.Fprintf(b, ", %d jobs run again alone in a fresh process: same bits", r.Checked)
	}
	b.WriteString(".\n")
	if len(r.Asked) > 0 {
		fmt.Fprintf(b, "\n\"Now\" here isn't the code as it is: it has %s set.\n", r.Asked)
	}
	if r.Earlier > 0 {
		fmt.Fprintf(b, "\n%d earlier runs judged something with %s. Each can call a useless change better about %.1f%% of the time, so the more searches, the more a lone \"better\" needs the robot's word.\n", r.Earlier, r.Scorer, 100*alphaBetter)
	}
	return b.String()
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if len(s) > 220 {
		s = s[:220] + "..."
	}
	return s
}

type savedVerdict struct {
	Word   string            `json:"word"`
	Why    []string          `json:"why,omitempty"`
	Change map[string]string `json:"change"`
	Worlds []savedWorld      `json:"held_out"`
	Broke  []string          `json:"tests_broken,omitempty"`
}

type savedWorld struct {
	World string `json:"world"`
	Seeds int    `json:"seeds"`
	Now   number `json:"now"`
	New   number `json:"new"`
	Diff  number `json:"diff"`
	Lo    number `json:"lo"`
	Hi    number `json:"hi"`
	P     number `json:"p"`
}

type savedRank struct {
	Set   string `json:"set"`
	Seeds int    `json:"seeds"`
	Score number `json:"score"`
	Err   string `json:"err,omitempty"`
}

func (r *Report) Save() error {
	if err := os.WriteFile(filepath.Join(r.Dir, "report.md"), []byte(r.String()), 0o644); err != nil {
		return err
	}
	var out struct {
		Command  string         `json:"command"`
		Scorer   string         `json:"scorer"`
		Build    string         `json:"build"`
		Train    []int64        `json:"train"`
		Held     []int64        `json:"held"`
		Verdicts []savedVerdict `json:"verdicts"`
		Ranks    []savedRank    `json:"candidates"`
	}
	out.Command, out.Scorer, out.Build, out.Train, out.Held = r.Command, r.Scorer, r.Build, r.Seeds.Train, r.Seeds.Held[:r.Used]
	for _, v := range r.Verdicts {
		s := savedVerdict{Word: v.Word, Why: v.Why, Change: map[string]string{}}
		for _, x := range v.Change {
			s.Change[x.Name] = x.Value
		}
		for _, w := range v.Worlds {
			s.Worlds = append(s.Worlds, savedWorld{w.World, w.Diff.N, number(w.Now), number(w.New), number(w.Diff.Mean), number(w.Diff.Lo), number(w.Diff.Hi), number(w.Diff.P())})
		}
		if v.Tests != nil {
			s.Broke = v.Tests.Broke
		}
		out.Verdicts = append(out.Verdicts, s)
	}
	for _, k := range r.Ranks {
		out.Ranks = append(out.Ranks, savedRank{k.Set.String(), k.Seeds, number(k.Score.J), k.Score.Err})
	}
	b, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(r.Dir, "verdict.json"), b, 0o644)
}
