package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
)

// a filter that has sat at this pose for 2 s
func filterAt(x, y, heading float64) (*robot.PoseFilter, float64) {
	f := robot.NewPoseFilter(0, 0)
	now := 0.0
	for ; now < 2; now += 0.03 {
		f.Update(x, y, heading, 0, 0, 0, now)
	}
	return f, now
}

// each axis is read on its own, so one can fail alone, and near 0 the jump is too small to notice
func TestPoseFilterPromiseTest_oneAxisReadingZeroIsHeld(t *testing.T) {
	promise(t, "PoseFilterPromiseTest.oneAxisReadingZeroIsHeld", func() {
		x, y, h := 2.0, -1.5, 0.1
		for axis, name := range []string{"x", "y", "heading"} {
			f, now := filterAt(x, y, h)
			read := []float64{x, y, h}
			read[axis] = 0
			f.Update(read[0], read[1], read[2], 0, 0, 0, now)
			must(f.IsBad(), "%s read exactly 0 and was believed", name)
			must(f.X() == x && f.Y() == y && f.Heading() == h, "%s read 0: the pose went to (%.2f, %.2f, %.2f)", name, f.X(), f.Y(), f.Heading())
			f.Update(x, y, h, 0, 0, 0, now+0.03)
			must(!f.IsBad() && f.X() == x && f.Y() == y && f.Heading() == h, "after the zero on %s it must carry on where it was", name)
		}
	})
}

// a restarted Pinpoint gives one steady new pose for a while. A few quick reads, a few slow ones or reads all over the place aren't that
func TestPoseFilterPromiseTest_onlyASteadyNewPoseIsARestart(t *testing.T) {
	promise(t, "PoseFilterPromiseTest.onlyASteadyNewPoseIsARestart", func() {
		for _, glitch := range []struct {
			name    string
			reads   int
			spacing float64
			scatter float64
		}{{"8 wrong reads within 0.1 s", 8, 0.012, 0}, {"2 wrong reads 0.3 s apart", 2, 0.3, 0}, {"0.5 s of reads all over the place", 25, 0.02, 40}} {
			f, now := filterAt(40, 50, 1)
			for k := range glitch.reads {
				now += glitch.spacing
				f.Update(90+glitch.scatter*float64(k%2), 10, 1, 0, 0, 0, now)
				must(f.X() == 40 && f.Y() == 50, "%s: the pose went to (%.1f, %.1f)", glitch.name, f.X(), f.Y())
			}
			must(!f.IsLost() && f.Rebases() == 0, "%s was taken for a restart", glitch.name)
			f.Update(40, 50, 1, 0, 0, 0, now+0.03)
			must(!f.IsBad() && f.X() == 40 && f.Y() == 50, "%s: it must carry on where it was", glitch.name)
		}
	})
}

// true forward = read forward + forwardPerLeft x read left, whichever way it faces, in the pose and in the speed
func TestPoseFilterPromiseTest_drivingSidewaysTheSkewIsTakenOutToo(t *testing.T) {
	promise(t, "PoseFilterPromiseTest.drivingSidewaysTheSkewIsTakenOutToo", func() {
		const skew = 0.027
		for h := -3.0; h <= 3; h += 0.5 {
			f := robot.NewPoseFilter(0.018, skew)
			raw, now := []float64{20, 30, h}, []float64{0}
			f.Update(20, 30, h, 0, 0, 0, 0)
			PoseFilterTest_drive(f, raw, now, 0, 50, 0, 1.98)
			dx, dy := f.X()-20, f.Y()-30
			forward, left := math.Cos(h)*dx+math.Sin(h)*dy, -math.Sin(h)*dx+math.Cos(h)*dy
			must(math.Abs(left-99) < 1e-6 && math.Abs(forward-99*skew) < 1e-6, "heading %.1f: 99 in left came out as %.2f left and %.2f forward, want %.2f forward", h, left, forward, 99*skew)
			speed := math.Cos(h)*f.Vx() + math.Sin(h)*f.Vy()
			must(math.Abs(speed-50*skew) < 1e-6, "heading %.1f: forward speed %.2f, want %.2f", h, speed, 50*skew)
		}
	})
}

// the shooter leads with this speed, so an old one can't stay while nothing is read
func TestPoseFilterPromiseTest_withoutReadsTheSpeedSoonIsZero(t *testing.T) {
	promise(t, "PoseFilterPromiseTest.withoutReadsTheSpeedSoonIsZero", func() {
		f := robot.NewPoseFilter(0, 0)
		raw, now := []float64{10, 10, 0}, []float64{0}
		f.Update(10, 10, 0, 0, 0, 0, 0)
		PoseFilterTest_drive(f, raw, now, 60, 0, 1, 2)
		f.Update(0, 0, 0, 0, 0, 0, now[0]+0.03)
		must(math.Hypot(f.Vx(), f.Vy()) > 50, "one lost read isn't a stop: %.0f in/s", math.Hypot(f.Vx(), f.Vy()))
		for k := range 13 {
			f.Update(0, 0, 0, 0, 0, 0, now[0]+0.03*float64(k+2))
		}
		must(f.Vx() == 0 && f.Vy() == 0 && f.Omega() == 0, "0.4 s without a read it still says %.0f, %.0f in/s, %.1f rad/s", f.Vx(), f.Vy(), f.Omega())
	})
}

// right after INIT the Pinpoint's reset lands: a new pose then is no restart, and nobody has to relocalize
func TestPoseFilterPromiseTest_theResetAtTheStartIsNotLost(t *testing.T) {
	promise(t, "PoseFilterPromiseTest.theResetAtTheStartIsNotLost", func() {
		f := robot.NewPoseFilter(0, 0)
		now := 0.0
		for ; now < 0.1; now += 0.03 {
			f.Update(70, 20, 1.5, 0, 0, 0, now)
		}
		for ; now < 0.7; now += 0.03 {
			f.Update(0, 0, 0, 0, 0, 0, now)
		}
		must(!f.IsBad(), "the reset must be taken")
		must(!f.IsLost() && f.Rebases() == 0, "the reset at the start counts as a lost pose")
	})
}
