package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
)

// B takes back the last burst, and only that: everything is as if it had never been shot
func TestShotTunePromiseTest_undoTakesBackTheLastBurst(t *testing.T) {
	promise(t, "ShotTunePromiseTest.undoTakesBackTheLastBurst", func() {
		shots := [][4]int32{{1, 3, 0, 44}, {2, 0, 2, 46}, {3, 1, 0, 45}}
		play := func(n int) *robot.ShotTuneEngine {
			hand := NewShotTuneEngineTest()
			e := ShotTuneEngineTest_engine()
			for _, s := range shots[:n] {
				hand.Shoot(e, float64(s[3]), e.Speed(float64(s[3])))
				must(e.Submit(s[0], s[1], s[2], 0, 0), "burst %v was refused: %s", s, e.Note())
			}
			return e
		}
		for n := len(shots); n >= 1; n-- {
			e, want := play(n), play(n-1)
			must(e.Undo(), "nothing to undo after %d bursts", n)
			must(int(e.Bursts().Size()) == n-1, "%d bursts, one undone: %d left", n, e.Bursts().Size())
			for k := range e.Bursts().Size() {
				must(e.Bursts().Get(k).Distance == float64(shots[k][3]) && e.Bursts().Get(k).In == shots[k][0], "burst %d isn't the one shot then", k+1)
			}
			must(e.StationBursts() == want.StationBursts() && e.Wanted() == want.Wanted(), "it's at burst %d of %.0f in, without the burst it was at %d of %.0f in", e.StationBursts(), e.Wanted(), want.StationBursts(), want.Wanted())
			must(e.Speed(45) == want.Speed(45), "next speed %.1f, without the burst it was %.1f", e.Speed(45), want.Speed(45))
		}
		must(!ShotTuneEngineTest_engine().Undo(), "nothing was shot, so nothing can be undone")
	})
}

// each station has its own count of bursts: a new one never starts half used up
func TestShotTunePromiseTest_everyStationStartsAtZero(t *testing.T) {
	promise(t, "ShotTunePromiseTest.everyStationStartsAtZero", func() {
		hand, e := NewShotTuneEngineTest(), ShotTuneEngineTest_engine()
		stations, last := 0, e.Wanted()
		for range 30 {
			if e.StationsDone() {
				break
			}
			hand.Shoot(e, e.Wanted(), e.Speed(e.Wanted()))
			must(e.Submit(4, 0, 0, 0, 0), "refused: %s", e.Note())
			if e.StationsDone() || math.Abs(e.Wanted()-last) < 5 {
				continue
			}
			stations++
			last = e.Wanted()
			must(e.StationBursts() == 0, "the station at %.0f in starts with %d bursts", last, e.StationBursts())
		}
		must(stations == len(robot.ShotTuneEngine_STATIONS)-1, "it went to %d more stations", stations)
	})
}

// the speed is for where the robot stands: half an inch counts, the table is steep up close
func TestShotTunePromiseTest_theSpeedIsForThisDistance(t *testing.T) {
	promise(t, "ShotTunePromiseTest.theSpeedIsForThisDistance", func() {
		for d := 42.0; d <= 48; d += 0.5 {
			want, got := robot.NewShotTableFit().Next(d), ShotTuneEngineTest_engine().Speed(d)
			must(got == want, "at %.1f in it runs %.1f, the fit says %.1f", d, got, want)
		}
	})
}
