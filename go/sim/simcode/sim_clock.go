package simcode

import (
	"sync/atomic"
	"unsafe"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
)

type SimClock struct {
	Seconds float64
	lane    *clockLane
}

func NewSimClock() *SimClock {
	s := &SimClock{lane: ownLane()}
	if s.lane != nil {
		s.lane.clock = s
		return s
	}
	robot.Clock_useSource(func() float64 { return s.Seconds })
	return s
}

func (s *SimClock) Set(seconds float64) {
	s.Seconds = seconds
}

func (s *SimClock) Get() float64 {
	return s.Seconds
}

func (s *SimClock) Close() {
	if s.lane != nil {
		s.lane.clock = nil
		return
	}
	robot.Clock_useSource(nil)
}

// the robot has one Clock. While sims run at once, each goroutine that works for one has its own: a lane, found by its profiler labels
// (goroutines it starts inherit them)
type clockLane struct {
	key   atomic.Uintptr
	clock *SimClock
}

var clockLanes atomic.Pointer[[]clockLane]

//go:linkname profLabel runtime/pprof.runtime_getProfLabel
func profLabel() unsafe.Pointer

func ownLane() *clockLane {
	l := clockLanes.Load()
	if l == nil {
		return nil
	}
	k := uintptr(profLabel())
	for i := range *l {
		if x := &(*l)[i]; k != 0 && x.key.Load() == k {
			return x
		}
	}
	return nil
}

// OwnClocks runs f, in which up to n goroutines can each take a clock of their own with lane(i, ...). Not nested
func OwnClocks(n int, f func(lane func(i int, f func()))) {
	l := make([]clockLane, n)
	if !clockLanes.CompareAndSwap(nil, &l) {
		panic("OwnClocks inside OwnClocks")
	}
	before := robot.Clock_source
	robot.Clock_useSource(func() float64 {
		if x := ownLane(); x != nil && x.clock != nil {
			return x.clock.Seconds
		}
		if before != nil {
			return before()
		}
		return float64(jrt.System_nanoTime()) * 1e-9
	})
	defer func() {
		robot.Clock_useSource(before)
		clockLanes.Store(nil)
	}()
	f(func(i int, f func()) {
		l[i].key.Store(uintptr(profLabel()))
		defer func() {
			l[i].key.Store(0)
			l[i].clock = nil
		}()
		f()
	})
}
