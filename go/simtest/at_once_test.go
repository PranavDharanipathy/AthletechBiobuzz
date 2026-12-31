package simtest

import (
	"bytes"
	"iter"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim/simcode"
)

// static state in the robot's code that goroutines may share: the clocks are one per lane (OwnClocks), CountStamps is only touched by
// tests that run alone, ShotTuneEngine.wheelTop gets one value only from the robot's classes, the rest are tables nobody writes. Any other static the robot's code writes: one at a time, as in Java
var safeStatics = []string{
	"Clock.source", "CountStamps.hubs", "CountStamps.size", "CountStamps.times",
	"Flywheel.NO_HITS", "ShotTuneEngine.STATIONS", "ShotTuneEngine.wheelTop", "TurretAutotuneEngine.COURSE", "TurretAutotuneEngine.MATCH_KNOBS", "WheelTuneEngine.PLAN",
}

func mayShare() bool {
	for _, name := range robot.Shared {
		if !slices.Contains(safeStatics, name) {
			return false
		}
	}
	return true
}

// f(0), f(1), ... f(n-1) on several goroutines, each with its own SimClock, but it reads as if they ran one after another: results and
// what they print come in order, and a failure comes where it would have. Only for work that shares nothing else it writes
func atOnce[T any](n int, f func(i int32) T) iter.Seq2[int32, T] {
	return func(yield func(int32, T) bool) {
		workers := min(n, runtime.GOMAXPROCS(0))
		if workers <= 1 || !mayShare() {
			for i := range int32(n) {
				if !yield(i, f(i)) {
					return
				}
			}
			return
		}
		type part struct {
			got    T
			out    bytes.Buffer
			failed *jrt.Throwable
			done   chan struct{}
		}
		parts := make([]part, n)
		for i := range parts {
			parts[i].done = make(chan struct{})
		}
		simcode.OwnClocks(workers, func(lane func(int, func())) {
			var next atomic.Int64
			var wg sync.WaitGroup
			for w := range workers {
				wg.Go(func() {
					for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
						p := &parts[i]
						jrt.CaptureOut(&p.out, func() {
							lane(w, func() {
								p.failed = jrt.Try(func() { p.got = f(int32(i)) })
							})
						})
						close(p.done)
					}
				})
			}
			defer func() {
				next.Store(int64(n)) //stopped early: the rest needn't start
				wg.Wait()
			}()
			for i := range parts {
				p := &parts[i]
				<-p.done
				if p.out.Len() > 0 {
					jrt.System_out.Print_String(p.out.String())
				}
				if p.failed != nil {
					panic(p.failed)
				}
				if !yield(int32(i), p.got) {
					return
				}
				p.got = *new(T)
			}
		})
	}
}
