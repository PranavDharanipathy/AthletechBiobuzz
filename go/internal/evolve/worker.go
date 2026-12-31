package evolve

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"biobuzz/internal/evolve/scorers"
)

func IsWorker() bool { return os.Getenv(workerEnv) != "" }

// takes jobs on stdin until it closes, answers on stdout, then ends the process. vars is robot.Vars
func WorkerMain(vars any) {
	out := os.Stdout
	if null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0); err == nil {
		os.Stdout = null
	}
	debug.SetMaxStack(64 << 20)
	if err := serve(os.Stdin, out, vars); err != nil {
		fmt.Fprintln(os.Stderr, "evolve worker:", err)
		os.Exit(3)
	}
	os.Exit(0)
}

func serve(in io.Reader, out io.Writer, vars any) error {
	knobs, err := KnobsOf(vars)
	if err != nil {
		return err
	}
	start := knobs.Snapshot()
	if b, err := frame(reply{Up: true}); err != nil {
		return err
	} else if _, err := out.Write(b); err != nil {
		return err
	}
	requests := make(chan request, 16)
	go func() {
		r := bufio.NewReader(in)
		for {
			line, err := r.ReadBytes('\n')
			if err != nil {
				//nobody is listening any more, even mid-job
				os.Exit(0)
			}
			var q request
			if err := json.Unmarshal(line, &q); err != nil {
				fmt.Fprintln(os.Stderr, "evolve worker: bad request:", err)
				os.Exit(3)
			}
			requests <- q
		}
	}()
	for q := range requests {
		var a reply
		if q.Info {
			a = reply{ID: q.ID, Scorers: scorers.Infos(), Vars: map[string]VarInfo{}}
			for n, v := range start {
				a.Vars[n] = VarInfo{knobs[n].Kind, formatValue(v)}
			}
		} else {
			a = work(knobs, start, q)
		}
		b, err := frame(a)
		if err != nil {
			return err
		}
		if _, err := out.Write(b); err != nil {
			return err
		}
		if a.Last {
			return nil
		}
	}
	return nil
}

func work(knobs Knobs, start map[string]any, q request) (a reply) {
	a.ID = q.ID
	began := time.Now()
	defer func() {
		if r := recover(); r != nil {
			a = reply{ID: q.ID, Err: "panic: " + describe(r), Last: true}
		}
		a.Seconds = time.Since(began).Seconds()
	}()
	fail := func(err error) reply { return reply{ID: q.ID, Err: err.Error()} }
	s, err := scorers.Get(q.Scorer)
	if err != nil {
		return fail(err)
	}
	if err := knobs.Restore(start); err != nil {
		a = fail(err)
		a.Last = true
		return a
	}
	if err := knobs.Apply(q.Set); err != nil {
		return fail(err)
	}
	res, err := s.Run(q.World, q.Seed)
	if err != nil {
		return fail(err)
	}
	if math.IsNaN(res.Cost) || math.IsInf(res.Cost, 0) {
		return fail(errors.New("the cost is " + formatValue(res.Cost)))
	}
	a.Cost = number(res.Cost)
	a.Metrics = make(map[string]number, len(res.Metrics))
	for n, v := range res.Metrics {
		a.Metrics[n] = number(v)
	}
	return a
}

func describe(r any) string {
	text := fmt.Sprint(r)
	for line := range strings.Lines(string(debug.Stack())) {
		line = strings.TrimSpace(line)
		//the first line of ours under the panic
		if strings.Contains(line, ".go:") && !strings.Contains(line, "/runtime/") && !strings.Contains(line, "/debug/") && !strings.Contains(line, "/evolve/worker.go") {
			at, _, _ := strings.Cut(line, " +0x")
			return text + " at " + at
		}
	}
	return text
}
