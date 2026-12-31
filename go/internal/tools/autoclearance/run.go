// Package autoclearance sweeps the 2 Tips autos' paths with sudoxE's outline (was tools/auto_clearance.py).
package autoclearance

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strings"
	"sync"

	"biobuzz/internal/cli"
	"biobuzz/internal/tools/fieldgeometry/py"
)

func init() {
	cli.Register("auto-clearance", "2 Tips autos: every path swept against walls, FLOWERS, HIVE legs, plus a time estimate", Run)
}

const help = `usage: bb auto-clearance [red|blue]     (default both)

2 Tips autos: every path swept with sudoxE's real outline against the walls, the FLOWERS and the HIVE leg, plus a time estimate.
`

// Run is `bb auto-clearance`. Exit 1 = something under 1 in from what it shouldn't touch
func Run(argv []string) int {
	if len(argv) == 1 && (argv[0] == "-h" || argv[0] == "--help") {
		fmt.Print(help)
		return 0
	}
	colors := argv
	if len(colors) == 0 {
		colors = []string{"red", "blue"}
	}
	outs := make([]bytes.Buffer, len(colors))
	bads := make([]int, len(colors))
	errs := make([]error, len(colors))
	var wg sync.WaitGroup
	for i, color := range colors {
		wg.Go(func() { bads[i], errs[i] = run(&outs[i], color) })
	}
	wg.Wait()
	total := 0
	for i := range colors {
		os.Stdout.Write(outs[i].Bytes())
		if errs[i] != nil {
			fmt.Fprintln(os.Stderr, errs[i])
			return 1
		}
		total += bads[i]
	}
	if total > 0 {
		return 1
	}
	return 0
}

type step struct {
	name string
	path *path
	wait float64
}

func run(w io.Writer, color string) (int, error) {
	color = strings.ToLower(color)
	if partners[color] == nil {
		return 0, fmt.Errorf("color is red or blue, not %s", py.Quote(color))
	}
	c, err := readConstants(color)
	if err != nil {
		return 0, err
	}
	fmt.Fprintf(w, "%s 2 Tips (tip 1 preload, tip 2 GARDEN + side FLOWER)\n", strings.ToUpper(color))
	feed := c.num("SHOT_FEED_SECONDS") + c.num("SHOT_SETTLE_SECONDS")
	ahead := func(k string, d float64, name string) {
		p := c.pose(k)
		x, y, h := p[0], p[1], p[2]
		c.set(name, pose{x + float64(d*py.Cos(py.Radians(h))), y + float64(d*py.Sin(py.Radians(h))), h})
	}
	// creeps (Drive.creep) as the moves they plan: stalls end them sooner. Into a FLOWER: the FIArm bar (on the floor) ends 0.5 in off the
	// wall behind it, meant: reported as a touch. Touch = front 1 in past the FLOWER tip (16.67 in from the stage)
	ahead("WALL_SHOT_STAGE", 3.0, "_WALL")
	g := c.pose("GARDEN_STAGE")
	c.set("_GFRONT", pose{g[0], c.pose("GARDEN_TOUCH")[1], g[2]})
	ws, st := c.pose("WALL_SHOT_STAGE"), c.pose("SIDE_FLOWER_STAGE")
	c.arrays["_BACKOFF"] = []float64{ws[0], ws[1] + float64(0.6*(st[1]-ws[1])), st[0] + float64(0.4*(ws[0]-st[0])), st[1]}
	ahead("SIDE_FLOWER_STAGE", c.num("SIDE_FLOWER_CREEP_INCHES"), "_TOUCH")
	ahead("ALLIANCE_FLOWER_STAGE", c.num("ALLIANCE_FLOWER_CREEP_INCHES"), "_ATOUCH")
	creep, out := c.num("FLOWER_CREEP_INCHES_PER_SECOND"), c.num("BACK_OUT_INCHES_PER_SECOND")
	garden := c.num("GARDEN_CREEP_INCHES_PER_SECOND")

	move := func(name, from, controls, to string, front float64, touch bool, cap, wait float64) step {
		return step{name, &path{from, controls, to, front, touch, cap}, wait}
	}
	pause := func(name string, wait float64) step { return step{name: name, wait: wait} }
	main := []step{
		move("back off the wall, dropdown down", "START", "", "PRELOAD_SHOT", frontUp, true, c.num("PRELOAD_BACK_INCHES_PER_SECOND"), c.num("DROPDOWN_SETTLE_SECONDS")),
		pause("shoot preload (tip 1)", c.num("SHOT_TIMEOUT_SECONDS")*0.5+feed),
		move("PRELOAD_SHOT -> GARDEN stage", "PRELOAD_SHOT", "GARDEN_CONTROLS", "GARDEN_STAGE", frontDown, false, 0, 0),
		move("GARDEN creep straight in", "GARDEN_STAGE", "", "_GFRONT", frontDown, true, garden, 0.25),
		move("GARDEN creep right to the side wall", "_GFRONT", "", "GARDEN_TOUCH", frontDown, true, c.num("GARDEN_SIDE_INCHES_PER_SECOND"), c.num("GARDEN_DWELL_SECONDS")+0.25),
		move("GARDEN -> lane start (no stop)", "GARDEN_TOUCH", "LANE_START_CONTROLS", "LANE_START", frontDown, false, 0, 0),
		move("first 90 deg along the straight", "LANE_START", "", "TURN_END", frontDown, false, 0, 0),
		move("sideways past the HIVE", "TURN_END", "", "LANE_END", frontDown, false, 0, 0),
		move("last 90 deg along the straight", "LANE_END", "", "STAGE_TURN_END", frontDown, false, 0, 0),
		move("onto the wall shot stage", "STAGE_TURN_END", "", "WALL_SHOT_STAGE", frontDown, false, 0, 0),
		move("creep to the wall", "WALL_SHOT_STAGE", "", "_WALL", frontDown, true, garden, 0.25),
		pause("shoot GARDEN 4 from the wall (tip 2)", feed+0.3),
		move("wall -> side FLOWER stage (curve)", "_WALL", "_BACKOFF", "SIDE_FLOWER_STAGE", frontDown, false, 0, c.num("FIARM_SETTLE_SECONDS")),
		move("creep into the FLOWER (by distance)", "SIDE_FLOWER_STAGE", "", "_TOUCH", fiarmDownReach, true, creep, c.num("FLOWER_DWELL_SECONDS")),
		move("back out, dropdown down (FIArm down)", "_TOUCH", "", "SIDE_FLOWER_STAGE", fiarmDownReach, true, out, c.num("INTAKE_FROM_FIARM_SECONDS")),
		pause("FIArm up at the stage", c.num("FIARM_SETTLE_SECONDS")),
		move("stage -> wall shot stage (FIArm up)", "SIDE_FLOWER_STAGE", "", "WALL_SHOT_STAGE", frontDown, false, 0, 0),
		move("creep to the wall (FIArm up)", "WALL_SHOT_STAGE", "", "_WALL", frontDown, true, garden, 0.25),
		pause("shoot the FLOWER 4 (tip 2 = 8)", feed+0.3),
	}
	park := []step{move("wall -> PARK", "WALL_SHOT_STAGE", "", "PARK", frontDown, false, 0, 0)}
	bonus := []step{
		move("wall -> alliance FLOWER stage", "WALL_SHOT_STAGE", "ALLIANCE_FLOWER_CONTROLS", "ALLIANCE_FLOWER_STAGE", frontDown, false, 0, c.num("FIARM_SETTLE_SECONDS")),
		move("creep into the alliance FLOWER (by distance)", "ALLIANCE_FLOWER_STAGE", "", "_ATOUCH", fiarmDownReach, true, creep, c.num("FLOWER_DWELL_SECONDS")),
		move("back out", "_ATOUCH", "", "ALLIANCE_FLOWER_STAGE", fiarmDownReach, true, out, 0),
		move("alliance stage -> PARK_LOW", "ALLIANCE_FLOWER_STAGE", "PARK_LOW_CONTROLS", "PARK_LOW", frontDown, false, 0, 0),
	}

	lanes := []string{"GARDEN_TOUCH", "LANE_START", "TURN_END", "LANE_END", "STAGE_TURN_END"}
	// a scalar the plan needs is missing: stop before any line of it
	if c.err != nil {
		return 0, c.err
	}
	walk := func(plan []step, total float64) (float64, int) {
		bad, carry := 0, 0.0
		for _, s := range plan {
			if c.err != nil {
				break
			}
			t := s.wait
			if p := s.path; p != nil {
				lane := slices.Contains(lanes, p.from)
				var ctrl *[2]point
				if p.controls != "" {
					v := c.controls(p.controls)
					ctrl = &v
				}
				var extra []obstacle
				if lane {
					extra = partners[color]
				}
				leaves := p.from == "START" || p.from == "PRELOAD_SHOT" || strings.HasSuffix(p.from, "TOUCH") || p.from == "_WALL" || p.from == "_GFRONT"
				from, to := c.pose(p.from), c.pose(p.to)
				if c.err != nil {
					break
				}
				length, dh, flag := check(w, s.name, from, ctrl, to, p.front, p.touch, leaves, p.front == fiarmDownReach, extra)
				if flag == "HIT" || flag == "TIGHT" {
					bad++
				}
				// the lane chain is one Pedro path: no stops between its parts
				if lane && p.to != "WALL_SHOT_STAGE" {
					carry += length
					continue
				}
				t += moveTime(carry+length, dh, p.cap)
				carry = 0
			} else {
				fmt.Fprintf(w, "  %-34s\n", s.name)
			}
			total += t
			fmt.Fprintf(w, "      %5.1f s (at %5.1f s)\n", t, total)
		}
		return total, bad
	}

	bad := 0
	count := func(ok bool) string {
		if ok {
			return "OK"
		}
		bad++
		return "HIT"
	}
	// M13: the FIArm lowers at the side and alliance stages; its sweep must clear the FLOWER's tip
	stageY := 20.47
	if color == "red" {
		stageY = 121.03
	}
	var tip float64 = flowerTipFromStage
	sideGap := tip + math.Abs(c.pose("SIDE_FLOWER_STAGE")[1]-stageY)
	for _, f := range []struct {
		where string
		gap   float64
	}{{"side FLOWER", sideGap}, {"alliance FLOWER", tip}} {
		fmt.Fprintf(w, "  FIArm lowers %.2f in from the %s tip: sweep %.2f, %s\n", f.gap, f.where, fiarmSweep, count(f.gap-fiarmSweep >= 1.0))
	}
	p := c.pose("PRELOAD_SHOT")
	reachX := p[0] + float64(dropdownSweep*py.Cos(py.Radians(p[2])))
	reachY := p[1] + float64(dropdownSweep*py.Sin(py.Radians(p[2])))
	gap := min(reachX-wall, 144-wall-reachX, reachY-wall, 144-wall-reachY)
	fmt.Fprintf(w, "  dropdown drops at PRELOAD_SHOT: sweep %.2f in off the wall, %s\n", gap, count(gap >= 1.0))
	if c.err != nil {
		return 0, c.err
	}
	tMain, b0 := walk(main, 0)
	tPark, b1 := walk(park, tMain)
	if c.err != nil {
		return 0, c.err
	}
	limit := c.num("AUTO_LIMIT_SECONDS")
	fmt.Fprintf(w, "  -- or, with >= %.1f s left after tip 2 (%.1f s left here):\n", c.num("ALLIANCE_FLOWER_NEEDS_SECONDS"), limit-tMain)
	tBonus, b2 := walk(bonus, tMain)
	bad += b0 + b1 + b2
	fmt.Fprintf(w, "  estimated: tip 2 done %.1f s, parked %.1f s; with the alliance FLOWER %.1f s (limit %.1f). %d path(s) under 1 in from something they shouldn't touch\n",
		tMain, tPark, tBonus, limit, bad)
	return bad, c.err
}
