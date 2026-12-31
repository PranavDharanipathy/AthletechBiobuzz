package robotlogcmd

import (
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
	"strings"

	"biobuzz/internal/logdirs/pycompat"
	"biobuzz/internal/robotlog"
)

var deg2rad = float64(math.Pi) / 180

func powerCheck(w io.Writer, run *robotlog.Run) {
	if !has(run, "power.battery_v", "time.t") {
		return
	}
	t, v := run.Col("time.t"), run.Col("power.battery_v")
	var d7, d9 []float64
	for i := 1; i < run.Rows; i++ {
		if finite(v[i]) && 0 < v[i] {
			if v[i] < 7 {
				d7 = append(d7, t[i]-t[i-1])
			}
			if v[i] < 9 {
				d9 = append(d9, t[i]-t[i-1])
			}
		}
	}
	under7, under9 := pycompat.Sum(d7), pycompat.Sum(d9)
	var resets []string
	if has(run, "turret.position", "flywheel.raw_velocity") {
		p := run.Col("turret.position")
		for i := 1; i < run.Rows; i++ {
			if t[i]-t[i-1] > 0.15 && finite(p[i]) && math.Abs(p[i]) < 0.1 && math.Abs(p[i-1]) > 2 {
				resets = append(resets, fmt.Sprintf("%.1f s", f(t[i])))
			}
		}
	}
	if under7 > 1 || len(resets) > 0 {
		reset := ""
		if len(resets) > 0 {
			reset = "; hub reset (counts zeroed after a stall) at " + strings.Join(resets, ", ")
		}
		fmt.Fprintf(w, "POWER: battery under 9 V for %.0f s, under 7 V for %.0f s%s. Brownouts reset the hubs: charge/replace the battery, check the "+
			"main connector and switch\n", f(under9), f(under7), reset)
	}
}

// the pose was 4-5 in off all through LM3 and nothing said so (MISTAKES M17)
func poseCheck(w io.Writer, run *robotlog.Run, events []robotlog.Event) {
	//the python crashed on a run with no rows
	if !has(run, "pose.x", "pose.y", "time.t") || run.Rows == 0 {
		return
	}
	t, x, y := run.Col("time.t"), run.Col("pose.x"), run.Col("pose.y")
	//the center can't be nearer a wall than half the robot: 1.4 in of field edge + 7.6
	low, high, worst := 9.0, 144-9.0, 0.0
	var zeros []string
	for i := 1; i < run.Rows; i++ {
		if !(finite(x[i]) && finite(y[i]) && finite(x[i-1]) && finite(y[i-1])) {
			continue
		}
		if (x[i] == 0 && math.Abs(x[i-1]) > 2) || (y[i] == 0 && math.Abs(y[i-1]) > 2) {
			zeros = append(zeros, fmt.Sprintf("%.1f s", f(t[i])))
		} else if x[i] != 0 && y[i] != 0 {
			worst = max(worst, low-x[i], x[i]-high, low-y[i], y[i]-high)
		}
	}
	fixes := 0
	for _, e := range events {
		for _, s := range []string{e.Source, e.What, e.Value} {
			s = strings.ToLower(s)
			if strings.Contains(s, "relocaliz") || strings.Contains(s, "wall snap: moved") {
				fixes++
				break
			}
		}
	}
	drift, past, zero := "", "", ""
	if end := t[run.Rows-1]; fixes == 0 && !(end < 60) {
		drift = fmt.Sprintf(" in %.0f s: it drifts ~4.6 in, so aim is off by degrees", f(end))
	}
	if worst > 1 {
		past = fmt.Sprintf("; center got %.1f in past where a wall allows", f(worst))
	}
	if len(zeros) > 0 {
		zero = "; ZERO reads at " + strings.Join(zeros[:min(6, len(zeros))], ", ")
	}
	fmt.Fprintf(w, "POSE: %d relocalizations / wall snaps%s%s%s\n", fixes, drift, past, zero)
}

func odometryCheck(w io.Writer, run *robotlog.Run) {
	need := []string{"pose.vx", "pose.vy", "pose.omega", "pose.heading", "gamepad1.left_x", "gamepad1.left_y"}
	if !has(run, need...) {
		return
	}
	vx, vy, om := run.Col(need[0]), run.Col(need[1]), run.Col(need[2])
	hd, lx, ly := run.Col(need[3]), run.Col(need[4]), run.Col(need[5])
	var fwd, left []float64
	for i := 0; i < run.Rows; i++ {
		if finite(vx[i]) && finite(vy[i]) && finite(om[i]) && finite(hd[i]) && finite(lx[i]) && finite(ly[i]) &&
			math.Abs(om[i]) > 60 && math.Abs(lx[i]) < 0.1 && math.Abs(ly[i]) < 0.1 {
			h, r := float64(hd[i]*deg2rad), float64(om[i]*deg2rad)
			fwd = append(fwd, (float64(vx[i]*math.Cos(h))+float64(vy[i]*math.Sin(h)))/r)
			left = append(left, (float64(-vx[i]*math.Sin(h))+float64(vy[i]*math.Cos(h)))/r)
		}
	}
	if len(fwd) < 20 {
		return
	}
	a, b := pct(fwd, .5), pct(left, .5)
	bad := ""
	if max(math.Abs(a), math.Abs(b)) >= 2 {
		bad = ". WRONG: about 2x a pod offset = that pod direction is reversed, else the offset is off by that much (MISTAKES M12)"
	}
	fmt.Fprintf(w, "odometry: turning in place reads %+.1f in/rad forward, %+.1f sideways (median of %d rows; 0 = right)%s\n", f(a), f(b), len(fwd), bad)
}

type turn struct {
	t0, turn, wanted, moved, past, settle float64
	still                                 bool // the aim stood for the second after
}

func turretTurns(w io.Writer, run *robotlog.Run, meta *robotlog.Meta) error {
	need := []string{"time.t", "pose.heading", "pose.omega", "turret.position", "turret.target"}
	if !has(run, need...) {
		return nil
	}
	t, h, om := run.Col(need[0]), run.Col(need[1]), run.Col(need[2])
	pos, tgt := run.Col(need[3]), run.Col(need[4])
	aim := 1.0
	if s := meta.Get("ShooterConstants.TURRET_AIM_DIRECTION", "1"); s != "" {
		v, err := pycompat.Float(s)
		if err != nil {
			return fmt.Errorf("meta TURRET_AIM_DIRECTION: %w", err)
		}
		aim = v
	}
	var lines []turn
	rows := run.Rows
	//a full swing or the next turn within that second isn't overshoot: they made the median 8.4 deg where 1.1 is right (805 turns, LM3 and 06-16)
	swings, usable := run.Col("shooter.swings"), run.Col("shooter.aim_usable")
	moved := func(from, k int) bool {
		return math.Abs(tgt[k]-tgt[from]) > 4 || swings != nil && swings[k] != swings[from] || usable != nil && usable[k] == 0
	}
	leftOut := 0
	for i := 0; i < rows; i++ {
		if !(finite(om[i]) && math.Abs(om[i]) > 60) {
			continue
		}
		i0 := i
		for i0 > 0 && finite(om[i0-1]) && math.Abs(om[i0-1]) > 10 {
			i0--
		}
		i1 := i
		for i1 < rows-1 && finite(om[i1]) && math.Abs(om[i1]) > 10 {
			i1++
		}
		d := h[i1] - h[i0]
		if math.Abs(d) >= 20 && finite(pos[i0]) && finite(pos[i1]) && finite(tgt[i0]) && finite(tgt[i1]) {
			sgn := -1.0
			if d > 0 {
				sgn = 1
			}
			j := i1
			past := 0.0
			//still on its way round from a swing during the turn: not ringing either
			still := swings == nil || swings[i1] == swings[i0]
			for j < rows && t[j]-t[i1] <= 1.0 {
				if finite(tgt[j]) && moved(i1, j) {
					still = false
					break
				}
				if finite(pos[j]) && finite(tgt[j]) {
					if v := float64(sgn*aim) * (pos[j] - tgt[j]); v < past {
						past = v
					}
				}
				j++
			}
			end := max(i1, j-1)
			x := turn{t[i0], d, aim * (tgt[i1] - tgt[i0]), aim * (pos[i1] - pos[i0]), past, aim * (pos[end] - tgt[end]), still && t[end]-t[i1] > 0.9}
			if !x.still && math.Abs(x.wanted) > 5 {
				leftOut++
			}
			lines = append(lines, x)
		}
		i = i1
	}
	if len(lines) == 0 {
		return nil
	}
	fmt.Fprintln(w, "turret on robot turns (code frame; turret deg per robot deg: -1.00 = holds the goal; field drift = robot + turret):")
	var aiming []turn
	for _, x := range lines {
		if math.Abs(x.wanted) > 5 {
			aiming = append(aiming, x)
		}
	}
	for _, x := range aiming[:min(12, len(aiming))] {
		after := fmt.Sprintf("overshoot after stop %5.1f deg  off at +1 s %+5.1f", f(-x.past), f(x.settle))
		if !x.still {
			after = "the aim moved on within 1 s"
		}
		fmt.Fprintf(w, "  %6.1f s  robot %+6.0f deg  turret asked %+6.0f, did %+6.0f (%+.2f/deg)  %s\n",
			f(x.t0), f(x.turn), f(x.wanted), f(x.moved), f(x.moved/x.turn), after)
	}
	if leftOut > 0 {
		fmt.Fprintf(w, "  %d of %d left out of the overshoot: the aim moved on or swung round within 1 s\n", leftOut, len(aiming))
	}
	if len(aiming) > leftOut {
		var o []float64
		for _, x := range aiming {
			if x.still {
				o = append(o, -x.past)
			}
		}
		slices.SortStableFunc(o, func(a, b float64) int {
			if a < b {
				return -1
			}
			if b < a {
				return 1
			}
			return 0
		})
		fmt.Fprintf(w, "  overshoot after the robot stops (aiming turns): median %.1f deg, p90 %.1f, worst %.1f over %d turns\n",
			f(o[len(o)/2]), f(o[int(float64(len(o))*.9)]), f(o[len(o)-1]), len(o))
	}
	use := aiming
	if len(use) == 0 {
		use = lines
	}
	r := make([]float64, len(use))
	for k, x := range use {
		r[k] = x.moved / x.turn
	}
	sort.Float64s(r)
	fmt.Fprintf(w, "  median %+.2f turret deg per robot deg over %d turns. Only the code frame: a wrong aim sign, ticks/deg or Pinpoint heading scale\n", f(r[len(r)/2]), len(lines))
	fmt.Fprintln(w, "  looks right here; check those against the robot (MISTAKES M11)")
	return nil
}
