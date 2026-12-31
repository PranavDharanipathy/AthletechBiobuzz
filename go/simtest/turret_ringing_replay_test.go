package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// 2028-06-11 19:15 BlueTeleOp: "gets there, shakes, then gets there" (Pranav). The logged aim (target + fed-forward rate, at the logged
// loop times) replayed through TurretController on the measured sudoxE turret; each turn-stop scored the same way on the log and the Sim
type TurretRingingReplay struct{}

func NewTurretRingingReplay() *TurretRingingReplay { return &TurretRingingReplay{} }

const (
	TurretRingingReplay_RUN         = "../logs/RobotLog/20280611-191533-BlueTeleOp"
	TurretRingingReplay_H   float64 = 0.0005
)

var (
	TurretRingingReplay_LATE float64 = 0
	// {kp far x, kd x, friction from velocity, predict s, kp close x}
	TurretRingingReplay_TWEAKS2 = [][]float64{{1, 1, 1, 0, 1}, {0.5, 1, 1, 0, 0.5}, {0.6, 1, 1, 0.03, 0.6}, {0.5, 1, 1, 0.03, 0.5}, {0.5, 1.3, 1, 0, 0.5}, {0.5, 1, 1, 0, 1}, {1, 1, 1, 0, 0.5}, {0.6, 1, 1, 0, 0.6}, {0.4, 1, 1, 0, 0.4}}
	TurretRingingReplay_TWEAKS  = [][]float64{{1, 1, 1, 0}, {0.7, 1, 1, 0}, {0.5, 1, 1, 0}, {0.7, 0.5, 1, 0}, {0.5, 0.5, 1, 0}, {1, 1, 0, 0}, {0.7, 1, 0, 0}, {0.7, 0.5, 0, 0}, {0.5, 0.5, 0, 0}, {1, 0.5, 1, 0}, {1, 0.25, 1, 0}, {1, 1, 1, 0.03}, {0.7, 1, 1, 0.03}}
)

type TurretRingingReplay_Log struct {
	T, Target, Rate, Position []float64
	Rows                      int32
}

func NewTurretRingingReplay_Log() *TurretRingingReplay_Log { return &TurretRingingReplay_Log{} }

type TurretRingingReplay_Tweak = func(c *robot.TurretController)

func TurretRingingReplay_read(run string) *TurretRingingReplay_Log {
	dir := jrt.NewFile_String(run)
	names := jrt.NewArrayList[string]()
	for line := range jrt.Files_readAllLines(jrt.NewFile_File_String(dir, "channels.tsv").ToPath(), jrt.StandardCharsets_UTF_8).All() {
		p := jrt.String_split_String(line, "\t")
		if !jrt.String_equals_String(p[0], "index") {
			names.Add(jrt.Str(p[1]) + "." + jrt.Str(p[2]))
		}
	}
	n := names.Size()
	ti := jrt.List_indexOf(names, "time.t")
	gi := jrt.List_indexOf(names, "turret.target")
	ri, pi := jrt.List_indexOf(names, "turret.target_velocity"), jrt.List_indexOf(names, "turret.position")
	log := replayColumns(dir, n, ti, gi, ri, pi)
	l := NewTurretRingingReplay_Log()
	l.Rows = int32(len(log[0]))
	l.T, l.Target, l.Rate, l.Position = log[0], log[1], log[2], log[3]
	return l
}

// simulated turret position (deg) at each logged loop, the controller fed the logged aim
func TurretRingingReplay_replay(l *TurretRingingReplay_Log, plant *sim.CrServoTurret_Params, tweak TurretRingingReplay_Tweak, seed int64) []float64 {
	tpd, dir := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE, robot.ShooterConstants_TURRET_AIM_DIRECTION
	turret := sim.NewCrServoTurret(plant, seed)
	c := robot.NewTurretController()
	c.ApplyConstants(tpd)
	if tweak != nil {
		tweak(c)
	}
	out := make([]float64, l.Rows)
	var start int32
	for start < l.Rows && !TurretRingingReplay_finite(l.Target[start]) {
		start++
	}
	if start >= l.Rows {
		return out
	}
	turret.Place_double(dir * l.Position[start] * tpd)
	t := l.T[start]
	last := t
	for r := start; r < l.Rows; r++ {
		seen := jrt.Double_NaN
		for t < l.T[r] {
			if seen != seen && t >= l.T[r]-TurretRingingReplay_LATE {
				seen = turret.EncoderPosition()
			}
			turret.Step(t, TurretRingingReplay_H)
			t += TurretRingingReplay_H
		}
		if seen != seen {
			seen = turret.EncoderPosition()
		}
		target := 0.0
		if TurretRingingReplay_finite(l.Target[r]) {
			target = l.Target[r]
		}
		rate := 0.0
		if TurretRingingReplay_finite(l.Rate[r]) {
			rate = l.Rate[r]
		}
		volts := c.Update(l.T[r]-last, dir*target*tpd, dir*rate*tpd, seen)
		last = l.T[r]
		turret.Command(turretSent(t), volts, volts)
		out[r] = dir * turret.Position() / tpd
	}
	return out
}

// turn-stops: the aim moved >= 15 deg at >= 60 deg/s, then sat within 5 deg/s for 1.2 s. {stop t, move deg, overshoot deg,
// reversals of the error past 2 deg, s to within 2 deg for good}
func TurretRingingReplay_settles(l *TurretRingingReplay_Log, position []float64) *jrt.List[[]float64] {
	out := jrt.NewArrayList[[]float64]()
	r := int32(1)
	for r < l.Rows-1 {
		a := r
		for a < l.Rows-1 && TurretRingingReplay_rateOf(l, a) < 60 {
			a++
		}
		b := a
		for b < l.Rows-1 && TurretRingingReplay_rateOf(l, b) >= 5 {
			b++
		}
		move := math.Abs(l.Target[b] - l.Target[a])
		e := b
		for e < l.Rows-1 && TurretRingingReplay_rateOf(l, e) < 5 && l.T[e]-l.T[b] < 1.5 {
			e++
		}
		if move >= 15 && l.T[e]-l.T[b] >= 1.2 {
			sgn, overshoot, settled := jrt.Math_signum(l.Target[b]-l.Target[a]), 0.0, jrt.Double_NaN
			var reversals int32
			lastSign := 0.0
			for q := b; q <= e; q++ {
				err := l.Target[q] - position[q]
				overshoot = fmax(overshoot, -sgn*err)
				if math.Abs(err) > 2 {
					if lastSign != 0 && jrt.Math_signum(err) != lastSign {
						reversals++
					}
					lastSign = jrt.Math_signum(err)
					settled = jrt.Double_NaN
				} else if settled != settled {
					settled = l.T[q] - l.T[b]
				}
			}
			out.Add([]float64{l.T[b] - l.T[0], move, overshoot, float64(reversals), settled})
		}
		r = max(e, b) + 1
	}
	return out
}

func TurretRingingReplay_rateOf(l *TurretRingingReplay_Log, r int32) float64 {
	return math.Abs(l.Target[r+1]-l.Target[r]) / fmax(1e-3, l.T[r+1]-l.T[r])
}

// {mean overshoot, worst, mean reversals, unsettled share, mean settle s, hold rms deg (aim still, robot still)}
func TurretRingingReplay_score(l *TurretRingingReplay_Log, position []float64) []float64 {
	s := TurretRingingReplay_settles(l, position)
	o, w, rev, set, uns := 0.0, 0.0, 0.0, 0.0, 0.0
	var ns int32
	for i := range s.Size() {
		k := s.Get(i)
		o += k[2]
		w = fmax(w, k[2])
		rev += k[3]
		if k[4] == k[4] {
			set += k[4]
			ns++
		} else {
			uns++
		}
	}
	sq := 0.0
	var n int32
	for r := int32(1); r < l.Rows-1; r++ {
		if TurretRingingReplay_rateOf(l, r) < 3 && TurretRingingReplay_finite(l.Target[r]) {
			e := l.Target[r] - position[r]
			sq += e * e
			n++
		}
	}
	tq := 0.0
	var tn int32
	for r := int32(1); r < l.Rows-1; r++ {
		if !TurretRingingReplay_finite(l.Target[r]) || !TurretRingingReplay_finite(position[r]) {
			continue
		}
		e := l.Target[r] - position[r]
		if math.Abs(e) > 60 {
			continue
		}
		tq += e * e
		tn++
	}
	k := max(1, s.Size())
	return []float64{o / float64(k), w, rev / float64(k), uns / float64(k), either(ns > 0, set/float64(ns), jrt.Double_NaN), math.Sqrt(tq / float64(max(1, tn))), float64(s.Size())}
}

func TurretRingingReplay_line(name string, s []float64) string {
	return jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "%-34s settles %2.0f  overshoot mean %5.1f worst %5.1f  reversals %.2f  never settled %3.0f%%  settle %.2f s  track rms %.2f", name, s[6], s[0], s[1], s[2], 100*s[3], s[4], s[5])
}

func TurretRingingReplay_finite(v float64) bool {
	return !(v != v) && !jrt.Double_isInfinite(v)
}

// TURRET_RINGING=1 ./bb test TurretRingingReplay.explore: the numbers, no pass/fail
func (trr *TurretRingingReplay) Explore() {
	jrt.Assume_assumeTrue_String_boolean("set TURRET_RINGING=1", "1" == jrt.System_getenv_String("TURRET_RINGING"))

	l := TurretRingingReplay_read(TurretRingingReplay_RUN)
	jrt.System_out.Println_String(TurretRingingReplay_line("LOGGED (robot)", TurretRingingReplay_score(l, l.Position)))
	jrt.System_out.Println_String(TurretRingingReplay_line("SIM, controller as is", TurretRingingReplay_score(l, TurretRingingReplay_replay(l, TurretPlants_params_double_double(1, 1), nil, 1))))
	for _, w := range TurretRingingReplay_TWEAKS2 {
		tw := func(c *robot.TurretController) {
			c.KpFar *= w[0]
			c.KpClose *= w[4]
			c.KdClose *= w[1]
			c.KdFar *= w[1]
			c.FrictionFromVelocity = w[2] > 0
			c.Predict = w[3]
		}
		sum := make([]float64, 7)
		extra := ""
		for _, dead := range []float64{0.06, 0.085, 0.1} {
			plant := TurretMovingFit_params(dead, 0.03, 2500, 2600)
			sc := TurretRingingReplay_score(l, TurretRingingReplay_replay(l, plant, tw, 1))
			for q := range 7 {
				sum[q] += sc[q] / 3
			}
			TurretTurnStopTest_plant = plant
			st := TurretTurnStopTest_stats(tw)
			extra += jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, " | d%.3f turnstop %.1f/%.1f hold %.2f flips %.1f", dead, st[0], st[1], st[2], st[3])
		}
		TurretTurnStopTest_plant = TurretPlants_params_double_double(1, 1)
		st := TurretTurnStopTest_stats(tw)
		jrt.System_out.Println_String(TurretRingingReplay_line(jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "kpF x%.2f kpC x%.2f kd x%.2f pr %.2f", w[0], w[4], w[1], w[3]), sum) + extra + jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, " | old plant turnstop %.1f/%.1f hold %.2f flips %.1f", st[0], st[1], st[2], st[3]))
	}
}

// the shipped controller (kp x0.6 + 0.03 s lead) against the one that rang (tuned kp, no lead) on the logged aim, for every turret
// delay that reproduces the log (0.075-0.085 s matched its 4.2 deg mean overshoot; 0.06 and 0.1 bracket it)
func (trr *TurretRingingReplay) ScaledKpAndLeadStopTheRinging() {
	l := TurretRingingReplay_read(TurretRingingReplay_RUN)
	scale := robot.TurretConstants_TURRET_KP_SCALE
	old := func(c *robot.TurretController) {
		c.KpFar /= scale
		c.KpClose /= scale
		c.Predict = 0
	}
	was := make([]float64, 7)
	now := make([]float64, 7)
	holdWas, holdNow, flipsNow, flipsWas := 0.0, 0.0, 0.0, 0.0
	for _, dead := range []float64{0.06, 0.085, 0.1} {
		plant := TurretMovingFit_params(dead, 0.03, 2500, 2600)
		a := TurretRingingReplay_score(l, TurretRingingReplay_replay(l, plant, old, 1))
		b := TurretRingingReplay_score(l, TurretRingingReplay_replay(l, plant, nil, 1))
		for q := range 7 {
			was[q] += a[q] / 3
			now[q] += b[q] / 3
		}
		TurretTurnStopTest_plant = plant
		ho := TurretTurnStopTest_hold(old)
		hn := TurretTurnStopTest_hold(nil)
		holdWas += ho[0] / 3
		holdNow += hn[0] / 3
		flipsWas += ho[1] / 3
		flipsNow += hn[1] / 3
	}
	TurretTurnStopTest_plant = TurretPlants_params_double_double(1, 1)
	jrt.System_out.Println_String(TurretRingingReplay_line("TURRET ringing replay, was", was) + jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, " | hold %.2f flips %.2f", holdWas, flipsWas))
	jrt.System_out.Println_String(TurretRingingReplay_line("TURRET ringing replay, now", now) + jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, " | hold %.2f flips %.2f", holdNow, flipsNow))
	jrt.Assert_assertTrue_String_boolean("the old controller must reproduce the log's overshoot (4.2 deg mean): "+jrt.Str_double(was[0]), was[0] >= 3)
	jrt.Assert_assertTrue_String_boolean("mean overshoot at most half: "+jrt.Str_double(now[0])+" vs "+jrt.Str_double(was[0]), now[0] <= 0.5*was[0])
	jrt.Assert_assertTrue_String_boolean("worst overshoot at most half: "+jrt.Str_double(now[1])+" vs "+jrt.Str_double(was[1]), now[1] <= 0.5*was[1])
	jrt.Assert_assertTrue_String_boolean("reversals at most a quarter: "+jrt.Str_double(now[2])+" vs "+jrt.Str_double(was[2]), now[2] <= 0.25*was[2])
	jrt.Assert_assertTrue_String_boolean("tracking no worse: "+jrt.Str_double(now[5])+" vs "+jrt.Str_double(was[5]), now[5] <= was[5]+0.1)
	jrt.Assert_assertTrue_String_boolean("holding no worse than +0.1 deg: "+jrt.Str_double(holdNow)+" vs "+jrt.Str_double(holdWas), holdNow <= holdWas+0.1)
	jrt.Assert_assertTrue_String_boolean("no more shaking while holding: "+jrt.Str_double(flipsNow)+" vs "+jrt.Str_double(flipsWas), flipsNow <= flipsWas+0.2)
}

func runTurretRingingReplay(t *testing.T, name string, test func(*TurretRingingReplay)) {
	t.Helper()
	jrt.RunTest(t, "TurretRingingReplay."+name, func(r *jrt.TestRun) {
		c := NewTurretRingingReplay()
		r.Test(func() { test(c) })
	})
}

func TestTurretRingingReplay_explore(t *testing.T) {
	runTurretRingingReplay(t, "explore", (*TurretRingingReplay).Explore)
}

func TestTurretRingingReplay_scaledKpAndLeadStopTheRinging(t *testing.T) {
	runTurretRingingReplay(t, "scaledKpAndLeadStopTheRinging", (*TurretRingingReplay).ScaledKpAndLeadStopTheRinging)
}
