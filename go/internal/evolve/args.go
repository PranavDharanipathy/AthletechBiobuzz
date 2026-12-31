package evolve

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type options struct {
	command string
	params  []string
	sets    []string
	dirs    []string

	score  string
	base   string
	algo   string
	worlds []string
	seed   int64
	train  int
	held   int
	evals  int
	final  int
	most   int
	jobs   int
	wait   time.Duration

	noTests, noPrune, fresh, allowSafety bool
}

const usage = `bb evolve: tries changes to the robot's constants and code in the sims, many at once, and says whether one is really better

  bb evolve sweep NAME=a..b:steps [NAME=...] --score S    every combination (successive halving)
  bb evolve search NAME=a..b [NAME=...] --score S         coordinate search, then CMA-ES
  bb evolve compare --set "A=1;B=2" --set "A=3" --score S the first against the others ("" or now: the code as it is)
  bb evolve code <folder...> --score S                    each folder: changed Java files, built and run beside the code as it is
  bb evolve scorers | knobs [text] | show [run] | resume [run]

  NAME=0.1..0.3:5   NAME=x0.5..x2   NAME=1..100:log   NAME=1,2,5   NAME=true,false
  --base "A=1;B=2"  start from these values instead of the code's      --worlds a,b    only these worlds (default all)
  --train N         training seeds a world (8)                         --held N        most held-out seeds a world (64)
  --seed N          another search (1)                                 --evals N       candidates a search may try (60 a knob, 240+)
  --algo both|coordinate|cma                                           --finalists N   how many go to the held-out seeds (1)
  --max N           most combinations of a sweep (5000)                -j N            processes (cores - 2)
  --no-tests        don't run the tests with a better change           --no-prune      keep knobs that buy nothing
  --allow-safety    let it move limits, directions and cutoffs         --timeout 120s  a job that takes longer is dead
  --fresh           a new process for every job

It never writes to TeamCode. Runs are in go/.bb/evolve/<time>/ (report.md, verdict.json, log.txt); a stopped one goes on with resume.`

func parseArgs(args []string) (options, error) {
	o := options{algo: "both", seed: 1, train: 8, held: 64, final: 1, most: 5000, wait: 120 * time.Second}
	if len(args) == 0 {
		return o, nil
	}
	o.command = args[0]
	rest := args[1:]
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		if !strings.HasPrefix(a, "-") {
			if strings.Contains(a, "=") && o.command != "code" {
				o.params = append(o.params, a)
			} else {
				o.dirs = append(o.dirs, a)
			}
			continue
		}
		name, value, joined := strings.Cut(a, "=")
		flags := map[string]*bool{"--no-tests": &o.noTests, "--no-prune": &o.noPrune, "--fresh": &o.fresh, "--allow-safety": &o.allowSafety}
		if f := flags[name]; f != nil && !joined {
			*f = true
			continue
		}
		if !joined {
			if i+1 >= len(rest) {
				return o, fmt.Errorf("%s needs a value", name)
			}
			i++
			value = rest[i]
		}
		whole := func(to *int, least int) error {
			n, err := strconv.Atoi(value)
			if err != nil || n < least {
				return fmt.Errorf("%s is a whole number from %d", name, least)
			}
			*to = n
			return nil
		}
		var err error
		switch name {
		case "--score":
			o.score = value
		case "--set":
			o.sets = append(o.sets, value)
		case "--base":
			o.base = value
		case "--algo":
			o.algo = value
			if value != "both" && value != "coordinate" && value != "cma" {
				err = fmt.Errorf("--algo is both, coordinate or cma")
			}
		case "--worlds":
			for w := range strings.SplitSeq(value, ",") {
				o.worlds = append(o.worlds, strings.TrimSpace(w))
			}
		case "--seed":
			o.seed, err = strconv.ParseInt(value, 10, 64)
		case "--train":
			err = whole(&o.train, 2)
		case "--held":
			err = whole(&o.held, leastHeld)
		case "--evals":
			err = whole(&o.evals, 1)
		case "--finalists":
			err = whole(&o.final, 1)
		case "--max":
			err = whole(&o.most, 1)
		case "-j", "--jobs":
			err = whole(&o.jobs, 1)
		case "--timeout":
			o.wait, err = time.ParseDuration(value)
			if err == nil && o.wait <= 0 {
				err = fmt.Errorf("--timeout must be over 0")
			}
		default:
			err = fmt.Errorf("no option %s", name)
		}
		if err != nil {
			return o, err
		}
	}
	return o, nil
}
