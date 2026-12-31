package simtest

import (
	"math"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/jrt"
	"biobuzz/sim"
)

// real driving (2028-06-12 00:47 BlueTeleOp, 699 s): the logged aim and the drive's turn command replayed through TurretController on the
// log-fitted turret. Stick lead (aim from where SpinPredictor says the robot will be in ~0.1 s) against the aim from where it is now,
// scored on the real aim at each loop
type TurretStickLeadReplay struct{}

func NewTurretStickLeadReplay() *TurretStickLeadReplay { return &TurretStickLeadReplay{} }

const (
	TurretStickLeadReplay_RUN         = "../logs/RobotLog/20280612-004738-BlueTeleOp"
	TurretStickLeadReplay_H   float64 = 0.0005
)

type TurretStickLeadReplay_Log struct {
	T, Target, Rate, Omega, Cmd, Battery []float64
	Rows                                 int32
}

func NewTurretStickLeadReplay_Log() *TurretStickLeadReplay_Log { return &TurretStickLeadReplay_Log{} }

func TurretStickLeadReplay_read() *TurretStickLeadReplay_Log {
	dir := jrt.NewFile_String(TurretStickLeadReplay_RUN)
	names := jrt.NewArrayList[string]()
	for line := range jrt.Files_readAllLines(jrt.NewFile_File_String(dir, "channels.tsv").ToPath(), jrt.StandardCharsets_UTF_8).All() {
		p := jrt.String_split_String(line, "\t")
		if !jrt.String_equals_String(p[0], "index") {
			names.Add(jrt.Str(p[1]) + "." + jrt.Str(p[2]))
		}
	}
	n := names.Size()
	idx := []int32{jrt.List_indexOf(names, "time.t"), jrt.List_indexOf(names, "turret.target"), jrt.List_indexOf(names, "turret.target_velocity"), jrt.List_indexOf(names, "pose.omega"), jrt.List_indexOf(names, "drive.cmd_turn"), jrt.List_indexOf(names, "power.battery_v")}
	cols := replayColumns(dir, n, idx...)
	l := NewTurretStickLeadReplay_Log()
	l.Rows = int32(len(cols[0]))
	l.T = cols[0]
	l.Target = cols[1]
	l.Rate = cols[2]
	l.Omega = cols[3]
	l.Cmd = cols[4]
	l.Battery = cols[5]
	return l
}

type TurretStickLeadReplay_Try struct {
	Lead                     float64
	ControllerLead, RateOnly bool
	// NaN: the constants'
	PulseAimRate, Entry float64
}

func NewTurretStickLeadReplay_Try(lead float64, controllerLead, rateOnly bool) TurretStickLeadReplay_Try {
	return TurretStickLeadReplay_Try{lead, controllerLead, rateOnly, jrt.Double_NaN, jrt.Double_NaN}
}

// All: |error| deg against the real aim, median and p90 at loops where the robot spins 10+ deg/s, then at all aimed loops; battery > 10 V
type TurretStickLeadReplay_Score struct{ All, Settle, Slow []float64 }

func TurretStickLeadReplay_scores(l *TurretStickLeadReplay_Log, tries ...TurretStickLeadReplay_Try) []TurretStickLeadReplay_Score {
	var s []TurretStickLeadReplay_Score
	for _, x := range atOnce(len(tries), func(i int32) TurretStickLeadReplay_Score { return TurretStickLeadReplay_score(l, tries[i]) }) {
		s = append(s, x)
	}
	return s
}

func TurretStickLeadReplay_score(l *TurretStickLeadReplay_Log, try TurretStickLeadReplay_Try) TurretStickLeadReplay_Score {
	lead := try.Lead
	tpd, dir := robot.ShooterConstants_TURRET_TICKS_PER_DEGREE, robot.ShooterConstants_TURRET_AIM_DIRECTION
	turret := sim.NewCrServoTurret(TurretMovingFit_params(0.08, 0.03, 2500, 2600), 3)
	c := robot.NewTurretController()
	c.ApplyConstants(tpd)
	if !try.ControllerLead {
		c.FeedLead = 0
	}
	if try.PulseAimRate == try.PulseAimRate {
		c.PulseAimRate = try.PulseAimRate * tpd // exact ok: NaN test
	}
	if try.Entry == try.Entry {
		c.PulseEntryZone = try.Entry * tpd // exact ok: NaN test
	}
	slowErr := jrt.NewArrayList[jrt.Double]()
	settles := jrt.NewArrayList[jrt.Double]()
	movingUntil, stopAt, inSince := jrt.Double_NaN, jrt.Double_NaN, jrt.Double_NaN
	lastPos, lastDir, flips, slowTime := jrt.Double_NaN, 0.0, 0.0, 0.0
	spin := robot.NewSpinPredictor()
	var start int32
	for start < l.Rows && !(l.Target[start] == l.Target[start]) {
		start++ // exact ok: NaN test
	}
	turret.Place_double(dir * l.Target[start] * tpd)
	t := l.T[start]
	last := t
	spinning, all := jrt.NewArrayList[jrt.Double](), jrt.NewArrayList[jrt.Double]()
	for r := start; r < l.Rows; r++ {
		for t < l.T[r] {
			turret.Step(t, TurretStickLeadReplay_H)
			t += TurretStickLeadReplay_H
		}
		target := 0.0
		if l.Target[r] == l.Target[r] {
			target = l.Target[r]
		}
		rate := 0.0
		if l.Rate[r] == l.Rate[r] {
			rate = l.Rate[r]
		} // exact ok: NaN test
		var v float64
		if l.Omega[r] == l.Omega[r] {
			v = l.Omega[r]
		}
		omega := jrt.Math_toRadians(v) // exact ok: NaN test
		if l.Cmd[r] == l.Cmd[r] {
			spin.Record(l.T[r], l.Cmd[r]) // exact ok: NaN test
		}
		aim, aimRate := target, rate
		if lead > 0 && spin.Has(l.T[r], 0.2) {
			spin.Predict(l.T[r], omega, lead, jrt.Math_toRadians(robot.TurretConstants_TURRET_STICK_FULL_SPIN_DEGREES_PER_SECOND), robot.TurretConstants_TURRET_STICK_SPIN_TAU_SECONDS, robot.TurretConstants_TURRET_STICK_SPIN_DELAY_SECONDS)
			// logged target and rate are in the turret's frame, which moves with the heading (d target / d heading +0.86, rate / spin +0.97 on
			// this run): there the lead adds. In Shooter's aim frame (angle - heading) it subtracts
			if !try.RateOnly {
				aim = target + jrt.Math_toDegrees(spin.HeadingChange)
			}
			aimRate = rate + robot.TurretConstants_TURRET_RATE_FEEDFORWARD_SCALE*jrt.Math_toDegrees(spin.FutureOmega-omega)
		}
		seen := turret.EncoderPosition()
		volts := c.Update(l.T[r]-last, dir*aim*tpd, dir*aimRate*tpd, seen)
		last = l.T[r]
		turret.Command(turretSent(t), volts, volts)
		// aim stops: >= 60 deg/s, then < 5 deg/s; time until within 1 deg for 0.2 s
		ar, e1 := math.Abs(l.Rate[r]), math.Abs(l.Target[r]-dir*turret.Position()/tpd)
		if ar >= 60 {
			movingUntil = l.T[r]
			stopAt = jrt.Double_NaN
		} else if ar < 5 && movingUntil == movingUntil && stopAt != stopAt && l.T[r]-movingUntil < 0.3 {
			// exact ok: NaN test
			stopAt = l.T[r]
			inSince = jrt.Double_NaN
		}
		if stopAt == stopAt {
			// exact ok: NaN test
			if ar >= 5 {
				stopAt = jrt.Double_NaN
			} else if e1 <= 1 {
				if inSince != inSince {
					inSince = l.T[r] // exact ok: NaN test
				}
				if l.T[r]-inSince >= 0.2 {
					settles.Add(jrt.Double_valueOf(inSince - stopAt))
					stopAt = jrt.Double_NaN
					movingUntil = jrt.Double_NaN
				}
			} else {
				inSince = jrt.Double_NaN
			}
			if stopAt == stopAt && l.T[r]-stopAt > 2 {
				// exact ok: NaN test
				settles.Add(jrt.Double_valueOf(2.0))
				stopAt = jrt.Double_NaN
				movingUntil = jrt.Double_NaN
			}
		}
		if l.Battery[r] > 10 && l.Target[r] == l.Target[r] {
			// exact ok: NaN test
			err := math.Abs(l.Target[r] - dir*turret.Position()/tpd)
			if err < 60 {
				rateNow := math.Abs(l.Rate[r])
				if rateNow >= 1 && rateNow < 15 && r > start {
					slowErr.Add(jrt.Double_valueOf(err))
					pos := dir * turret.Position() / tpd
					if lastPos == lastPos && math.Abs(pos-lastPos) > 0.05 {
						// exact ok: NaN test
						d := jrt.Math_signum(pos - lastPos)
						if lastDir != 0 && d != lastDir {
							flips++
						}
						lastDir = d
					}
					lastPos = pos
					slowTime += l.T[r] - l.T[r-1]
				}
				all.Add(jrt.Double_valueOf(err))
				if math.Abs(l.Omega[r]) >= 10 {
					spinning.Add(jrt.Double_valueOf(err))
				}
			}
		}
	}
	return TurretStickLeadReplay_Score{
		All:    []float64{TurretStickLeadReplay_median(spinning), TurretStickLeadReplay_p90(spinning), TurretStickLeadReplay_median(all), TurretStickLeadReplay_p90(all)},
		Settle: []float64{TurretStickLeadReplay_median(settles), float64(settles.Size())},
		Slow:   []float64{TurretStickLeadReplay_median(slowErr), TurretStickLeadReplay_p90(slowErr), flips / fmax(1e-9, slowTime)},
	}
}

func TurretStickLeadReplay_median(v *jrt.List[jrt.Double]) float64 {
	a := jrt.Stream_mapToDouble(jrt.List_stream(v), func(x jrt.Double) float64 { return x.Unbox() }).ToArray()
	jrt.Arrays_sort_doubleArray(a)
	if len(a) == 0 {
		return jrt.Double_NaN
	}
	return a[len(a)/2]
}

func TurretStickLeadReplay_p90(v *jrt.List[jrt.Double]) float64 {
	a := jrt.Stream_mapToDouble(jrt.List_stream(v), func(x jrt.Double) float64 { return x.Unbox() }).ToArray()
	jrt.Arrays_sort_doubleArray(a)
	if len(a) == 0 {
		return jrt.Double_NaN
	}
	return a[jrt.D2I(0.9*float64(len(a)))]
}

func (tslr *TurretStickLeadReplay) StickLeadTracksRealDrivingBetter() {
	l := TurretStickLeadReplay_read()
	leads, rates, entries := []float64{0.1, 0.13, 0.16, 0.2, 0.25}, []float64{15, 10, 6, 3}, []float64{2.5, 4, 8}
	tries := []TurretStickLeadReplay_Try{
		NewTurretStickLeadReplay_Try(0, true, false),
		NewTurretStickLeadReplay_Try(robot.TurretConstants_TURRET_STICK_LEAD_SECONDS, robot.TurretConstants_TURRET_STICK_LEAD_KEEPS_RATE_LEAD, true),
	}
	for _, lead := range leads {
		tries = append(tries, NewTurretStickLeadReplay_Try(lead, true, true), NewTurretStickLeadReplay_Try(lead, false, true))
	}
	for _, par := range rates {
		x := NewTurretStickLeadReplay_Try(robot.TurretConstants_TURRET_STICK_LEAD_SECONDS, false, true)
		x.PulseAimRate = par
		tries = append(tries, x)
	}
	for _, en := range entries {
		x := NewTurretStickLeadReplay_Try(robot.TurretConstants_TURRET_STICK_LEAD_SECONDS, false, true)
		x.PulseAimRate = 6
		x.Entry = en
		tries = append(tries, x)
	}
	scores := TurretStickLeadReplay_scores(l, tries...)
	base, chosen, rest := scores[0].All, scores[1].All, scores[2:]
	jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "STICK now (no lead): spinning median %.2f p90 %.2f, all median %.2f p90 %.2f deg%n", base[0], base[1], base[2], base[3])
	for k := range 2 * len(leads) {
		x, s := tries[k+2], rest[k].All
		jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "STICK %s lead %.2f s, controller lead %s: spinning median %.2f p90 %.2f, all median %.2f p90 %.2f deg%n", either[any](x.RateOnly, "rate-only", "aim+rate"), x.Lead, x.ControllerLead, s[0], s[1], s[2], s[3])
	}
	rest = rest[2*len(leads):]
	jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "STICK chosen: spinning median %.2f p90 %.2f, all median %.2f p90 %.2f deg%n", chosen[0], chosen[1], chosen[2], chosen[3])
	for k, par := range rates {
		q, slow := rest[k].All, rest[k].Slow
		jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "PULSE aim rate < %.0f: slow-aim median %.2f p90 %.2f deg, %.1f direction flips/s; spinning median %.2f, all p90 %.2f%n", par, slow[0], slow[1], slow[2], q[0], q[3])
	}
	rest = rest[len(rates):]
	for k, en := range entries {
		q, slow, settle := rest[k].All, rest[k].Slow, rest[k].Settle
		jrt.System_out.Printf_Locale_String_Array(jrt.Locale_ROOT, "ENTRY %.1f deg: settle after aim stops median %.2f s over %.0f stops; slow-aim p90 %.2f, all p90 %.2f%n", en, settle[0], settle[1], slow[1], q[3])
	}
	jrt.Assert_assertTrue_String_boolean("stick lead must track turning better than no lead", chosen[0] < base[0] && chosen[1] < base[1])
	jrt.Assert_assertTrue_String_boolean("and hold no worse overall", chosen[2] <= base[2]*1.05)
}

func runTurretStickLeadReplay(t *testing.T, name string, test func(*TurretStickLeadReplay)) {
	t.Helper()
	jrt.RunTest(t, "TurretStickLeadReplay."+name, func(r *jrt.TestRun) {
		c := NewTurretStickLeadReplay()
		r.Test(func() { test(c) })
	})
}

func TestTurretStickLeadReplay_stickLeadTracksRealDrivingBetter(t *testing.T) {
	runTurretStickLeadReplay(t, "stickLeadTracksRealDrivingBetter", (*TurretStickLeadReplay).StickLeadTracksRealDrivingBetter)
}
