package simtest

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/internal/logdirs"
	"biobuzz/jrt"
)

// DONE has to mean right, and what the driver has to be told (evolution/flywheel.md F56-F59)

// MAIN in the corner with the robot really e off, the position before it said x more than the truth. Returns what it says too much after
func (h *cornerHand) press(e, twist float64) {
	h.c.Moved(20, 0)
	h.c.Press(h.off+e, 0, h.turned+twist, 0, 0, 0)
	h.off, h.turned = h.c.X-e, h.c.Heading-twist
}

type cornerHand struct {
	c           *robot.CornerCheck
	off, turned float64
}

func TestCornerCheckTest_twoThatAgreeAreAveragedAndABadOneShows(t *testing.T) {
	promise(t, "CornerCheckTest.twoThatAgreeAreAveragedAndABadOneShows", func() {
		h := &cornerHand{c: robot.NewCornerCheck(), off: 57}
		h.press(1, 0)
		must(!h.c.IsDone() && math.Abs(h.off+1) < 1e-9, "after one it says done %v, %.2f in off", h.c.IsDone(), h.off)
		h.press(-0.4, 0.02)
		must(h.c.IsDone() && h.c.IsAgreed() && math.Abs(h.off+0.3) < 1e-9 && math.Abs(h.turned+0.01) < 1e-9, "1 and -0.4 in off: %.2f in, %.3f rad", h.off, h.turned)
		//the next round says how far that was from it
		h.press(-0.3, 0)
		h.press(-0.3, 0)
		must(math.Abs(h.off-0.3) < 1e-9 && math.Abs(h.c.Jump-0.6) < 0.05, "%.2f in off, it jumped %.2f", h.off, h.c.Jump)
		//4 in off the first time (a ball in the corner)
		h = &cornerHand{c: robot.NewCornerCheck()}
		h.press(4, 0)
		h.press(0.2, 0)
		must(!h.c.IsDone() && strings.Contains(h.c.Note(), "3.8 in"), "4 and 0.2 in: %q", h.c.Note())
		h.press(-0.2, 0)
		must(h.c.IsDone() && math.Abs(h.off) < 1e-9, "the bad one still counts: %.2f in off", h.off)
		//turned
		h = &cornerHand{c: robot.NewCornerCheck()}
		h.press(0, 0.1)
		h.press(0, 0)
		must(!h.c.IsDone(), "6 deg apart is alike")
	})
}

func TestCornerCheckTest_itMustReallyLeaveTheCornerAndEnds(t *testing.T) {
	promise(t, "CornerCheckTest.itMustReallyLeaveTheCornerAndEnds", func() {
		c := robot.NewCornerCheck()
		must(c.Press(50, 50, 1, 9, 9, 0), "the first is refused")
		c.Moved(12, 9)
		must(!c.Press(9, 9, 0, 9, 9, 0) && !c.IsDone() && strings.Contains(c.Note(), "OUT"), "pressed twice on the spot: %q", c.Note())
		c.Moved(20, 9)
		must(c.Press(9, 9, 0, 9, 9, 0) && c.IsDone(), "out and in again isn't enough")
		h, n := &cornerHand{c: robot.NewCornerCheck()}, 0
		for ; !h.c.IsDone() || n == 0; n++ {
			must(n < 20, "it never ends")
			h.press(5*float64(n), 0)
		}
		must(!h.c.IsAgreed(), "no two were alike")
	})
}

// the position has to be new for the close shots, and what's shot without isn't counted
func TestShotTuneRightTest_closeShotsNeedAFreshPosition(t *testing.T) {
	promise(t, "ShotTuneRightTest.closeShotsNeedAFreshPosition", func() {
		hand, e := NewShotTuneEngineTest(), ShotTuneEngineTest_engine()
		e.Relocalizes = true
		asked := []string{}
		for range 60 {
			if e.Phase() == robot.ShotTuneEngine_Phase_DONE {
				break
			}
			if e.WantsRelocalize() {
				must(!e.MayShoot(), "it may shoot with an old position")
				n := e.Bursts().Size()
				hand.Shoot(e, e.Wanted(), e.Speed(e.Wanted()))
				must(!e.Submit(4, 0, 0, 0, 0) && e.Bursts().Size() == n, "a burst with an old position counts")
				must(strings.HasPrefix(e.Instruction(e.Wanted(), true, true, 1500, 1500, 20), "RELOCALIZE"), "the driver isn't told")
				asked = append(asked, fmt.Sprintf("%.0f", e.Wanted()))
				e.Relocalized(0, 100)
				continue
			}
			hand.Shoot(e, e.Wanted(), e.Speed(e.Wanted()))
			must(e.Submit(4, 0, 0, 0, 0), "refused: %s", e.Note())
		}
		must(e.Phase() == robot.ShotTuneEngine_Phase_DONE, "%v %s", e.Phase(), e.Failure())
		must(strings.Join(asked, " ") == "45 33 38", "asked before %v", asked)
		//and again after a lot of driving
		e = ShotTuneEngineTest_engine()
		e.Relocalizes = true
		e.Relocalized(0, 0)
		e.Driven(1000)
		must(!e.WantsRelocalize(), "at 45 in the way driven matters")
	})
}

// a table that misses close up isn't handed out with those distances, one that's right keeps them
func TestShotTuneRightTest_aTableThatMissesCloseUpBeginsFartherOut(t *testing.T) {
	promise(t, "ShotTuneRightTest.aTableThatMissesCloseUpBeginsFartherOut", func() {
		for _, misses := range []bool{true, false} {
			hand, e := NewShotTuneEngineTest(), ShotTuneEngineTest_engine()
			for range 60 {
				if e.Phase() == robot.ShotTuneEngine_Phase_DONE || e.Phase() == robot.ShotTuneEngine_Phase_FAILED {
					break
				}
				hand.Shoot(e, e.Wanted(), e.Speed(e.Wanted()))
				if misses && e.StationsDone() && e.Wanted() < 45 {
					must(e.Submit(0, 2, 2, 0, 0), "refused: %s", e.Note())
				} else {
					must(e.Submit(4, 0, 0, 0, 0), "refused: %s", e.Note())
				}
			}
			must(e.Phase() == robot.ShotTuneEngine_Phase_DONE, "%v %s", e.Phase(), e.Failure())
			from, says := e.TableDistances()[0], e.Instruction(50, true, true, 1500, 1500, 20)
			must((from > 38) == misses && strings.Contains(says, "missed from there") == misses, "misses %v: the table begins at %.0f in, it says %q", misses, from, says)
		}
	})
}

// slow for 6 s at 33 in (a belt that catches), then fine: the station comes back. Really slow: it stays away
func TestShotTuneRightTest_aSlowMomentDoesNotLoseAStation(t *testing.T) {
	promise(t, "ShotTuneRightTest.aSlowMomentDoesNotLoseAStation", func() {
		for _, recovers := range []bool{true, false} {
			//back before the first look, and only after two
			for _, shootsOn := range []bool{false, true} {
				slowFor := either(shootsOn, 6.0, 50)
				hand, e := NewShotTuneEngineTest(), ShotTuneEngineTest_engine()
				//20280629-185540's own bursts, and as fast as its wheel went that evening
				for _, b := range [][4]float64{{45.4, 1472, 4, 0}, {45.4, 1459, 4, 0}, {66.3, 1582, 1, 3}, {66.3, 1469, 4, 0}} {
					hand.Shoot(e, b[0], b[1])
					must(e.Submit(int32(b[2]), 0, int32(b[3]), 0, 0), "refused: %s", e.Note())
				}
				wanted, began, tries, wasUp := e.Speed(33), hand.Now, 0, false
				must(e.Wanted() == 33 && wanted > 1850, "%.0f in needs %.0f here, that shows nothing", e.Wanted(), wanted)
				most := 1760.0
				for hand.Now < began+200 {
					hand.Now += 0.03
					if recovers && hand.Now > began+slowFor {
						most = 2200
					}
					target := e.Speed(e.Wanted())
					e.Reaching(hand.Now, either(most < target, 1.0, 0.8), fmin(most, target), target)
					up := e.Speed(e.Wanted()) > most
					if up && !wasUp {
						tries++
					}
					wasUp = up
					if shootsOn && e.Wanted() != 33 && e.MayShoot() && hand.Now > began+12 && e.StationBursts() == 0 && e.Phase() == robot.ShotTuneEngine_Phase_STATION {
						hand.Shoot(e, e.Wanted(), e.Speed(e.Wanted()))
						must(e.Submit(4, 0, 0, 0, 0), "refused: %s", e.Note())
					}
				}
				at := fmt.Sprintf("recovers %v, shoots on %v", recovers, shootsOn)
				must((e.Wanted() == 33) == recovers && e.Phase() != robot.ShotTuneEngine_Phase_FAILED, "%s: it wants %.0f in, %v %s, %s", at, e.Wanted(), e.Phase(), e.Failure(), e.Note())
				must(tries <= 4, "%s: full power for nothing %d times", at, tries)
			}
		}
		//at 45 in it's the whole session
		e, now := ShotTuneEngineTest_engine(), 0.0
		wanted := e.Speed(45)
		for ; now < 8; now += 0.03 {
			e.Reaching(now, 1, wanted-400, wanted)
		}
		must(e.Phase() == robot.ShotTuneEngine_Phase_STATION, "8 s slow and the session is over: %s", e.Failure())
		for ; now < 30; now += 0.03 {
			e.Reaching(now, 1, wanted-400, wanted)
		}
		must(e.Phase() == robot.ShotTuneEngine_Phase_FAILED, "30 s slow at 45 in and it still waits")
	})
}

// 20280629: the Autotuner took the top of the table in the code. One cut at 45 in would have been tuned to 1470 and never got its close shots back
func TestShotTuneRightTest_theWheelIsTunedForTheWholeRangeAfterACutTable(t *testing.T) {
	promise(t, "ShotTuneRightTest.theWheelIsTunedForTheWholeRangeAfterACutTable", func() {
		d, v := robot.ShooterConstants_FLYWHEEL_DISTANCES, robot.ShooterConstants_FLYWHEEL_VELOCITIES
		whole := robot.ShotTuneEngine_wholeSpeeds(d, v)
		for k := range d.Size() {
			must(whole[k] == v.Get(k).Unbox(), "a whole table changes at %.0f in", d.Get(k).Unbox())
		}
		for _, from := range []int32{1, 2, 4} {
			cut, speeds := jrt.NewArrayList[jrt.Double](), jrt.NewArrayList[jrt.Double]()
			for k := from; k < d.Size()-1; k++ {
				cut.Add(d.Get(k))
				speeds.Add(v.Get(k))
			}
			again := robot.ShotTuneEngine_wholeSpeeds(cut, speeds)
			must(len(again) == len(whole), "%d speeds, not %d", len(again), len(whole))
			for k := range again {
				must(math.Abs(again[k]/whole[k]-1) < 0.06, "cut at %.0f in: %.0f in needs %.0f, not %.0f", cut.Get(0).Unbox(), d.Get(int32(k)).Unbox(), whole[k], again[k])
			}
		}
	})
}

// the motors as HardwareMonitor sees them, a sample each 0.2 s
func (m *WheelTuneEngineTest_Motor) GetObservedCurrentAmps() float64 {
	return m.Rig.Amps(m)
}

func (m *WheelTuneEngineTest_Motor) GetObservedCurrentNs() int64 {
	return int64(0.2e9 * math.Floor(m.Rig.Time/0.2))
}

// new belts: 40 of 40 tuned to DONE on one motor and nothing said so
func TestFlywheelPowerCheckTest_aMotorWithoutPowerIsSaidAndOnlyThen(t *testing.T) {
	promise(t, "FlywheelPowerCheckTest.aMotorWithoutPowerIsSaidAndOnlyThen", func() {
		for _, said := range atOnce(3*16, func(i int32) string {
			c := madeWheel([]string{"free", "medium", "draggy"}[i/16], int64(900+i))
			run := NewWheelTuneEngineTest_Run(c)
			defer run.Close()
			cut := i%4 != 3
			m, name := run.Rig.First, "'shooter'"
			if i%2 == 1 {
				m, name = run.Rig.Second, "'shooter2'"
			}
			f, saidAt := run.Flywheel, math.NaN()
			f.Reset()
			for run.Rig.Time < 60 {
				if cut && run.Rig.Time > 10 {
					m.PowerCut = true
				}
				if !run.Tick() {
					continue
				}
				f.SetVelocity(either(math.Mod(run.Rig.Time, 20) < 17, 1450.0, 0), false)
				f.Update()
				if f.GetPowerLine() != "" && saidAt != saidAt {
					saidAt = run.Rig.Time
				}
			}
			at := fmt.Sprintf("wheel %d, cut %v: ", i, cut)
			if !cut {
				return either(f.GetPowerLine() == "", "", at+f.GetPowerLine())
			}
			if !strings.Contains(f.GetPowerLine(), name) || !(saidAt > 10 && saidAt < 35) {
				return fmt.Sprintf("%ssays %q at %.0f s, %s was cut at 10", at, f.GetPowerLine(), saidAt, name)
			}
			return ""
		}) {
			must(said == "", "%s", said)
		}
	})
}

// every log with both motors: quiet
func TestFlywheelPowerCheckTest_theLogsWithBothMotorsAreQuiet(t *testing.T) {
	promise(t, "FlywheelPowerCheckTest.theLogsWithBothMotorsAreQuiet", func() {
		root := "../logs/HardwareMonitor/sessions"
		runs, err := os.ReadDir(root)
		jrt.Assume_assumeTrue_boolean(err == nil)
		judged := 0
		for _, r := range runs {
			if r.Name() < "20280629" {
				continue
			}
			line, n := flywheelPowerLine(filepath.Join(root, r.Name()), false)
			must(line == "", "%s says %q", r.Name(), line)
			judged += n
			if n > 1000 {
				line, _ = flywheelPowerLine(filepath.Join(root, r.Name()), true)
				must(strings.Contains(line, "'shooter2'"), "%s with shooter2 at 0.01 A says %q", r.Name(), line)
			}
		}
		must(judged > 3000, "only %d pairs of currents in the logs", judged)
	})
}

func flywheelPowerLine(session string, cut bool) (line string, pairs int) {
	rows, err := logdirs.Lines(filepath.Join(session, "motors.csv"))
	if err != nil {
		return "", 0
	}
	c := robot.NewFlywheelPowerCheck()
	amps, at, power := [2]float64{}, [2]float64{-1, -1}, [2]float64{}
	for _, row := range rows {
		f := strings.Split(strings.TrimSpace(row), ",")
		if len(f) < 4 || f[1] != "shooter" && f[1] != "shooter2" {
			continue
		}
		k := either(f[1] == "shooter", 0, 1)
		now, _ := strconv.ParseFloat(f[0], 64)
		power[k], _ = strconv.ParseFloat(f[2], 64)
		if a, err := strconv.ParseFloat(f[3], 64); err == nil {
			amps[k], at[k] = a, now
			if k == 1 {
				pairs++
				if cut {
					amps[k] = 0.01
				}
			}
		}
		//one motor alone is the Autotuner's check: open loop, not looked at on the robot
		c.Update_double_double_double_double_double_double(now, either(power[0] == power[1], power[0], 0), amps[0], at[0], amps[1], at[1])
		if c.Line() != "" && line == "" {
			line = c.Line()
		}
	}
	return line, pairs
}

// the gate's window against every speed tried, from the front and from the side. At 33 in it was -60 / +40 for +-26, at 34-36 lopsided
func TestShotWindowTest_theGateHasTheRoomTheShotHas(t *testing.T) {
	promise(t, "ShotWindowTest.theGateHasTheRoomTheShotHas", func() {
		scale, least := robot.FlywheelConstants_FEED_GATE_WINDOW_SCALE, robot.FlywheelConstants_FEED_GATE_MIN_BAND
		exit := robot.CellGeometry_aimZ() - robot.ShooterConstants_SHOT_RISE_INCHES
		for _, phi := range []float64{0, 20, 35, 50} {
			for d := 33.0; d <= 66; d += either(d < 40, 0.5, 5) {
				center, _, _ := speedsThatGoIn(d, 0)
				_, lo, hi := speedsThatGoIn(d, phi)
				a := jrt.Math_toRadians(phi)
				g := robot.NewCellGeometry()
				g.Update(0, 0, true, d*jrt.Math_sin(a), d*jrt.Math_cos(a), exit, robot.ShooterConstants_SHOT_LAUNCH_ANGLE_DEGREES)
				//under 1% wide is no shot: the wheel scatters more than that
				if hi-lo < 3 {
					must(!g.Open || hi > lo, "%.1f in, %.0f deg to the side: nothing goes in there, it says something does", d, phi)
					continue
				}
				must(g.Open, "%.1f in, %.0f deg to the side: %.1f to %.1f in/s go in, it says nothing", d, phi, lo, hi)
				target := robot.NewFlywheelVelocityModel().Velocity(robot.ShooterConstants_FLYWHEEL_DISTANCES, robot.ShooterConstants_FLYWHEEL_VELOCITIES, robot.ShooterConstants_FLYWHEEL_FIT_DEGREE, 0.5, d)
				below, above := fmax(least, scale*target*(1-lo/center)), fmax(least, scale*target*(hi/center-1))
				must(math.Abs(g.BandBelow(target)-below) < 6 && math.Abs(g.BandAbove(target)-above) < 6, "%.1f in, %.0f deg to the side: -%.0f / +%.0f, really -%.0f / +%.0f", d, phi, g.BandBelow(target), g.BandAbove(target), below, above)
			}
		}
	})
}

// middle, slowest, fastest launch speed
func speedsThatGoIn(d, phi float64) (middle, lo, hi float64) {
	f, a, tilt := robot.NewBallFlight(), jrt.Math_toRadians(phi), jrt.Math_toRadians(30)
	f.Configure_double_double(robot.CellGeometry_aimZ()-robot.ShooterConstants_SHOT_RISE_INCHES, robot.ShooterConstants_SHOT_LAUNCH_ANGLE_DEGREES)
	x, y, cos, sin := d*jrt.Math_sin(a), d*jrt.Math_cos(a), jrt.Math_cos(tilt), jrt.Math_sin(tilt)
	for v := 180.0; v < 480; v += 0.25 {
		if !f.ToPlane(v, jrt.Math_atan2(-y, -x), x, y, 0, 7.61*sin, 53.5, 0, cos, sin) {
			continue
		}
		h, into, up := cos*(f.Z-53.5)-sin*(f.Y-7.61*sin), -(cos*f.Vy + sin*f.Vz), cos*f.Vz-sin*f.Vy
		if f.Vz > 0 && h*into < 1.4*jrt.Math_hypot(into, up) || !robot.CellGeometry_inside(f.X, h, 1.4) {
			continue
		}
		if lo == 0 {
			lo = v
		}
		hi = v
	}
	return (lo + hi) / 2, lo, hi
}

func TestShotRangeTest_theDriverIsToldWhenAShotCannotGoIn(t *testing.T) {
	promise(t, "ShotRangeTest.theDriverIsToldWhenAShotCannotGoIn", func() {
		says := func(d float64, open bool) string { return robot.ShotRange_problem(d, 36, 72, 0.5, open) }
		must(strings.HasPrefix(says(33, true), "TOO CLOSE") && strings.HasSuffix(says(33, true), "back off 3 in"), "33 in, table from 36: %q", says(33, true))
		must(strings.HasPrefix(says(80, true), "TOO FAR"), "80 in: %q", says(80, true))
		must(says(35.6, true) == "" && says(72.4, true) == "" && says(50, true) == "", "in the table it says %q %q", says(35.6, true), says(72.4, true))
		must(strings.HasPrefix(says(37, false), "NO WAY IN"), "from the side: %q", says(37, false))
		must(says(math.NaN(), true) == "", "no distance, no claim: %q", says(math.NaN(), true))
	})
}

// a relocalization 3-5 in off was never noticed: 73 of 80 tables wrong. And a ball in the corner that makes two the same wrong ones
func TestTuningSessionTest_aBadPositionDoesNotMakeABadTable(t *testing.T) {
	for _, m := range []string{"relocalizes badly", "a ball lies in the corner"} {
		t.Run(strings.ReplaceAll(m, " ", "_"), func(t *testing.T) {
			promise(t, "TuningSessionTest.aBadPositionDoesNotMakeABadTable."+strings.ReplaceAll(m, " ", "_"), func() {
				checkSessions(t, 1201, 40, 3, 8, 0.85, func(int) string { return m })
			})
		})
	}
}

// new belts, and a lead comes off after the Autotuner: 40 of 40 were tuned to DONE on one motor and nobody was told
func TestTuningSessionTest_oneMotorIsSaidInTheShotTuner(t *testing.T) {
	promise(t, "TuningSessionTest.oneMotorIsSaidInTheShotTuner", func() {
		root := t.TempDir()
		for _, said := range atOnce(24, func(i int32) string {
			dir := filepath.Join(root, strconv.Itoa(int(i)))
			must(os.MkdirAll(dir, 0o755) == nil, "no folder")
			cut := i%3 != 2
			p := newTuningPlay(int64(1301+i), i%2 == 0, either(cut, "a lead comes off between the tuners", ""), dir)
			p.all()
			//worn belts: one motor alone doesn't even start it, and it's shut off before the currents say which
			named := strings.Contains(p.power, "'shooter'") || strings.Contains(p.power, "not turning. A motor's power cable off")
			if named != cut || !cut && p.power != "" {
				return fmt.Sprintf("robot %d, %s, lead off %v: it says %q\n%s", i, p.kind, cut, p.power, strings.Join(p.log, "\n"))
			}
			return ""
		}) {
			must(said == "", "%s", said)
		}
	})
}
