package simtest

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"biobuzz/gen/robot"
	"biobuzz/internal/repo"
	"biobuzz/internal/tools/tuningpull"
	"biobuzz/jrt"
)

// The whole tuning as it's done on the field: Autotuner, build pull, Shot Tuner, build pull, TeleOp bursts. One made robot all the way:
// the wheel of WheelTuneEngineTest_Rig (not the code's model), the ball of OtherRobot (not the code's flight), the feed as measured

type tuningPlay struct {
	seed                  int64
	kind, mistake         string
	rnd                   *jrt.Random
	ball                  *ShotTuneEngineTest_OtherRobot
	run                   *WheelTuneEngineTest_Run
	off, drift            float64 // measured distance - true, in; what it gets worse by, in per 1000 in driven
	dir, tuned, shooter   string
	runs                  int
	wheelResult           *jrt.Map[string, string]
	log                   []string
	wheelTries, shotTries int
	left                  int // balls in the robot
	index                 int
	next, held, pass      float64
	open                  bool
	drop, rate            float64
	on                    []*flying
	bursts                int

	stuck, last, power      string
	cellDown                bool
	model                   *robot.FlywheelModel
	gains                   *robot.FlywheelPIDVSCoefficients
	distances, speeds       *jrt.List[jrt.Double]
	secondsShot, waitedMost float64
	interval                float64
}

type flying struct {
	t, drop, sum float64
	n            int
}

func (p *tuningPlay) say(f string, a ...any) { p.log = append(p.log, fmt.Sprintf(f, a...)) }

func (p *tuningPlay) u(a, b float64) float64 { return a + (b-a)*p.rnd.NextDouble() }

func (p *tuningPlay) wheel(c *WheelTuneEngineTest_Config) {
	if p.run != nil {
		p.run.Close()
	}
	p.run = NewWheelTuneEngineTest_Run(c)
	p.next, p.held, p.pass = math.NaN(), math.Inf(-1), math.Inf(-1)
	p.on, p.drop, p.open = nil, 0, false
}

// a new OpMode on the same wheel
func (p *tuningPlay) opMode() *robot.Flywheel {
	map_, r := robot.NewHardwareMap(), p.run
	map_.SimVoltageSensor = func() float64 { return r.Rig.Bus + 0.02*r.Rig.Noise.NextGaussian() }
	r.Rig.First.SetPower(0)
	r.Rig.Second.SetPower(0)
	for end := r.Rig.Time + 1; r.Rig.Time < end; {
		r.Tick()
	}
	r.Flywheel = robot.NewFlywheel(r.Rig.First, r.Rig.Second)
	r.Flywheel.InitVoltageSensor(map_)
	r.Flywheel.SetVelocityPIDVSCoefficients(FlywheelBursts_copyCoefficients())
	return r.Flywheel
}

// 1 ms. A ball reaches the wheel as in FlywheelBursts; gone gets the wheel speed it left with
func (p *tuningPlay) tick(open bool, gone func(felt float64)) bool {
	rig := p.run.Rig
	t := rig.Time
	if open && !p.open {
		if p.index == 0 {
			p.held = t + fmax(0.15, 0.29+0.06*p.rnd.NextGaussian())
		} else {
			p.held = t + fmax(0.11, 0.2+0.05*p.rnd.NextGaussian())
		}
		if p.left > 0 && p.next != p.next {
			p.next = p.held
		}
	}
	if !open && p.open {
		p.pass = t + fmax(0.03, 0.11+0.05*p.rnd.NextGaussian())
		if p.next > p.pass {
			p.next = math.NaN()
		}
	}
	p.open = open
	if p.left > 0 && t >= p.next {
		f := &flying{t: t, drop: fmax(10, 58+8*p.rnd.NextGaussian())}
		p.on = append(p.on, f)
		p.drop += f.drop
		p.rate = f.drop / 0.025
		p.left--
		p.index++
		p.next = t + fmax(0.03, p.interval+0.03*p.rnd.NextGaussian())
		if p.rnd.NextDouble() < 0.14 {
			p.next = t + 0.04
		}
		if open && p.next > p.pass {
			p.next = fmax(p.next, p.held)
		}
		if p.left == 0 || !open && p.next > p.pass {
			p.next = math.NaN()
		}
	}
	loop := p.run.Tick()
	if p.drop > 0 {
		take := fmin(p.drop, p.rate*0.001)
		rig.W -= take
		p.drop -= take
	}
	for k := 0; k < len(p.on); k++ {
		f := p.on[k]
		f.sum += rig.W + f.drop*fmin(1, (rig.Time-f.t)/0.025)
		f.n++
		if rig.Time-f.t >= 0.04 {
			p.on = append(p.on[:k], p.on[k+1:]...)
			k--
			gone(f.sum / float64(f.n))
		}
	}
	return loop
}

func (p *tuningPlay) build(name, what string, result *jrt.Map[string, string]) {
	if result != nil {
		var b strings.Builder
		for k := range jrt.Map_keySet(result).All() {
			fmt.Fprintf(&b, "%s=%s\n", k, result.Get(k))
		}
		d := filepath.Join(p.dir, "agent", name)
		if err := os.MkdirAll(d, 0o755); err != nil {
			panic(err)
		}
		if err := os.WriteFile(filepath.Join(d, "result.properties"), []byte(b.String()), 0o644); err != nil {
			panic(err)
		}
	}
	none := filepath.Join(p.dir, "none")
	lines, err := tuningpull.Analyze(tuningpull.Paths{Sessions: none, Constants: p.tuned, Report: filepath.Join(p.dir, "REPORT.md"), Turret: none, Drive: none, Accepted: none, Flywheel: p.dir, Shooter: p.shooter})
	if err != nil {
		panic(err)
	}
	for _, l := range lines {
		if strings.Contains(l, "flywheel") || strings.Contains(l, "shot table") {
			p.say("build %s: %s", what, l)
		}
	}
	p.read()
}

// what the app has after that build
func (p *tuningPlay) read() {
	src, err := os.ReadFile(p.tuned)
	if err != nil {
		panic(err)
	}
	v := func(key string) float64 {
		m := regexp.MustCompile(`\bFLYWHEEL_` + key + ` = ([-0-9.eE]+);`).FindSubmatch(src)
		x, err := strconv.ParseFloat(string(m[1]), 64)
		if err != nil {
			panic(err)
		}
		return x
	}
	m := robot.NewFlywheelModel()
	m.AccelPerVolt, m.Kv, m.Ks, m.F0, m.F1, m.F2, m.Softness = v("ACCEL_PER_VOLT"), v("KV"), v("KS"), v("FRICTION_F0"), v("FRICTION_F1"), v("FRICTION_F2"), v("SOFTNESS")
	g := FlywheelBursts_copyCoefficients()
	g.KpFar, g.KpClose, g.Kd, g.Kv, g.Ks = v("KP_FAR"), v("KP_CLOSE"), v("KD"), m.Kv, m.Ks
	p.model, p.gains = m, g
	src, err = os.ReadFile(p.shooter)
	if err != nil {
		panic(err)
	}
	list := func(key string) *jrt.List[jrt.Double] {
		m := regexp.MustCompile(key + ` = new ArrayList<>\(Arrays\.asList\(([^)]*)\)\)`).FindSubmatch(src)
		l := jrt.NewArrayList[jrt.Double]()
		for _, s := range strings.Split(string(m[1]), ",") {
			x, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
			if err != nil {
				panic(err)
			}
			l.Add(jrt.Double_valueOf(x))
		}
		return l
	}
	p.distances, p.speeds = list("FLYWHEEL_DISTANCES"), list("FLYWHEEL_VELOCITIES")
}

func (p *tuningPlay) runName() string {
	p.runs++
	return fmt.Sprintf("20280801-12%02d00", p.runs)
}

// true = PASS
func (p *tuningPlay) autotune() bool {
	p.wheelTries++
	p.opMode()
	speeds := robot.ShotTuneEngine_wholeSpeeds(p.distances, p.speeds)
	e := robot.NewWheelTuneEngine(p.run.Flywheel, robot.FlywheelModel_fromConstants(), speeds)
	p.run.Engine = e
	rig := p.run.Rig
	e.Amps1 = func() float64 { return rig.Amps(rig.First) }
	e.Amps2 = func() float64 { return rig.Amps(rig.Second) }
	began := rig.Time
	stop := math.Inf(1)
	if p.mistake == "stops the Autotuner early" && p.wheelTries == 1 {
		stop = p.u(10, 60)
	}
	for !p.run.Ended() && rig.Time-began < min(stop, 600) {
		if p.run.Tick() {
			e.Update(rig.Time)
		}
	}
	if !p.run.Ended() && math.IsInf(stop, 1) {
		p.stuck = "Autotuner never ends: " + e.Status
	}
	r := e.Result()
	if !p.run.Ended() {
		r.Put("failure", "stopped by you")
	}
	ok := e.Stage == robot.WheelTuneEngine_Stage_DONE && e.Valid
	name := p.runName()
	r.Put("run", name)
	top := []string{}
	for h := range e.History.All() {
		if strings.Contains(h, "drag won't") || strings.Contains(h, "catches") {
			top = append(top, h)
		}
	}
	p.say("top_speed %s reach %.0f %v", r.Get("top_speed"), e.Reach(), top)
	p.say("autotuner %.0f s: %s %s", rig.Time-began, either(ok, "PASS", "FAILED"), either(ok, e.ShortOf(p.distances, p.speeds), e.Failure))
	if ok {
		p.wheelResult = r
	}
	p.build(name, "after the Autotuner", r)
	return ok
}

func (p *tuningPlay) number(key string) float64 {
	x, err := strconv.ParseFloat(p.wheelResult.Get(key), 64)
	if err != nil {
		return math.NaN()
	}
	return x
}

// FlywheelInterpolationTuner's loop, the driver and the person who counts. true = DONE
func (p *tuningPlay) shotTune() bool {
	p.shotTries++
	first := p.shotTries == 1
	f, rig := p.opMode(), p.run.Rig
	e := robot.NewShotTuneEngine(robot.NewShotTableFit(), robot.ShotTuneEngine_wholeTable(p.distances))
	m := robot.NewFlywheelModel()
	m.AccelPerVolt, m.Kv, m.Ks, m.F0, m.F1, m.F2, m.Softness = p.number("accel_per_volt"), p.number("kv"), p.number("ks"), p.number("friction_f0"), p.number("friction_f1"), p.number("friction_f2"), p.number("softness")
	g := FlywheelBursts_copyCoefficients()
	g.KpFar, g.KpClose, g.Kd, g.Kv, g.Ks, g.MaxP = p.number("kp_far"), p.number("kp_close"), p.number("kd"), m.Kv, m.Ks, p.number("max_p")
	f.SetVelocityPIDVSCoefficients(g)
	f.SetModel(m)
	top := p.number("top_speed")
	gate, cell := robot.NewFeedGate(), robot.NewCellGeometry()
	seen := f.GetContacts()
	f.Reset()
	f.RunMotor(robot.Flywheel_RunningMotor_ENABLE)

	p.off = 0.8 * p.rnd.NextGaussian()
	if first && p.mistake == "relocalizes badly" {
		p.off = p.u(3, 5) * float64(1-2*(p.seed/16%2))
	}
	began, distance, spot := rig.Time, math.NaN(), 0.0
	step := "drive"
	at, spotFor := rig.Time+p.u(10, 20), 0.0
	trigger, blocker := false, false
	counts := [5]int32{} //short in long wide stayed
	fired, waitSince := 0, rig.Time
	quit, lastNote := math.Inf(1), ""
	if first && p.mistake == "stops before the check" {
		quit = 1
	}
	result := func(why string) bool {
		ok := e.Phase() == robot.ShotTuneEngine_Phase_DONE
		p.secondsShot += rig.Time - began
		name := p.runName()
		for b := range e.Bursts().All() {
			p.say("  %.1f in at %.0f: in %d short %d long %d wide %d stayed %d", b.Distance, b.Wheel, b.In, b.ShortBalls, b.LongBalls, b.Wide, b.Stayed)
		}
		p.say("shot tuner %.0f s, %d bursts: %s %s%s (hood %.1f, really %.1f)", rig.Time-began, e.Bursts().Size(), e.Phase().Name(), e.Failure(), why, robotAngle(e), p.ball.Angle)

		p.build(name, "after the Shot Tuner", e.Result("x"))
		return ok
	}
	gone := func(felt float64) {
		fired++
		where := p.ball.Fly(felt*(1+0.01*p.rnd.NextGaussian()), spot)
		if p.cellDown {
			where = -1
		}
		if p.rnd.NextDouble() < 0.03 {
			counts[3]++
			return
		}
		counts[where+1]++
	}
	e.Relocalizes = true
	corner, presses, across, driven, ballThere := robot.NewCornerCheck(), 0, 0.0, 0.0, 0.0
	//MAIN in the corner (at 0, 0). The robot is never quite where it should be there: 0.8 in each way, x is along the shot
	press := func() {
		x, y := 0.8*p.rnd.NextGaussian(), 0.8*p.rnd.NextGaussian()
		presses++
		if first && presses == 1 && p.mistake == "relocalizes badly" {
			x = p.off
		}
		if first && p.mistake == "a ball lies in the corner" {
			if presses == 1 {
				ballThere = p.u(3, 5) * float64(1-2*(p.seed/16%2))
			}
			if presses <= 2 {
				x += ballThere
			}
		}
		if presses > 1 {
			corner.Moved(20, 0)
		}
		//what the position says while the robot really is at -x: later x more than that is what's measured too far
		corner.Press(p.off-x, across-y, 0, 0, 0, 0)
		p.off, across = corner.X+x, corner.Y+y
	}
	for {
		now := rig.Time
		if e.WantsRelocalize() && step != "corner" && step != "count" {
			step, at = "corner", now+p.u(8, 15)
			trigger = false
		}
		if now-began > 2400 {
			p.stuck = "Shot Tuner over 40 min"
			return result(" gave up")
		}
		if !p.tick(blocker, gone) {
			continue
		}
		now = rig.Time
		still := step != "drive" && step != "corner"
		target := e.Speed(distance)
		if target != target {
			target = 1450
		}
		target = fmax(0, fmin(target, fmin(either(top > 0, top, math.Inf(1)), robot.ShotTuneEngine_maxSpeed())))
		ready := e.Phase() == robot.ShotTuneEngine_Phase_DONE || e.Step() != robot.ShotTuneEngine_Step_WAIT || !f.IsEncoderDead() && math.Abs(f.GetCurrentVelocity()-target) <= 60
		if ready {
			f.SetFeeding(blocker)
			blocker = p.gate(gate, f, trigger)
		} else {
			blocker = false
			f.SetFeeding(false)
		}
		ready = ready && e.MayShoot()
		distance = math.NaN()
		if spot > 0 && still {
			distance = spot + p.off + 0.1*p.rnd.NextGaussian()
		} else {
			distance = e.Wanted() + 12
		}
		p.window(cell, f, distance, target)
		f.SetVelocity(target, false)
		f.Update()
		if line := f.GetPowerLine() + f.GetWheelFault(); line != "" {
			p.power = line
		} else if !f.IsEncoderDead() {
			e.Reaching(now, f.GetPower(), f.GetCurrentVelocity(), target)
		}
		e.Trigger(now, ready && trigger, distance, target, still)
		if c := f.GetContacts(); c != seen {
			e.Contact(f.LastContactSpeed)
			seen = c
		}
		if e.Note() != lastNote {
			lastNote = e.Note()
			if strings.Contains(lastNote, "can't") {
				p.say("  NOTE %s (power %.2f, wheel %.0f, bus %.1f)", lastNote, f.GetPower(), rig.W, rig.Bus)
			}
		}
		if e.Phase() == robot.ShotTuneEngine_Phase_FAILED || e.Phase() == robot.ShotTuneEngine_Phase_DONE {
			p.last = e.Instruction(distance, true, true, target, target, 20)
			return result("")
		}
		if quit == 1 && e.StationsDone() {
			return result(" STOPPED before the check")
		}

		switch step {
		case "corner":
			if now < at {
				break
			}
			press()
			if !corner.IsDone() {
				at = now + p.u(6, 12)
				break
			}
			e.Relocalized(corner.Jump, driven)
			driven = 0
			step, at = "drive", now+p.u(6, 15)
		case "drive":
			if now < at {
				break
			}
			//the screen's distance is what the driver goes by
			spotFor = e.Wanted()
			//off for the tests: LM3's Pinpoint lost ~3 in every 1000 in driven, before configurePinpoint's pod skew was taken out
			path := 60 + 100*p.rnd.NextDouble()
			driven += path
			p.off += p.drift * path / 1000
			e.Driven(driven)
			spot = spotFor + p.u(-2.5, 2.5) - p.off
			step, waitSince = "ready", now
		case "ready":
			if spotFor != e.Wanted() {
				step, at = "drive", now+p.u(6, 15)
				break
			}
			says := e.Instruction(distance, true, true, f.GetCurrentVelocity(), target, 20)
			p.waitedMost = fmax(p.waitedMost, now-waitSince)
			if now-waitSince > 60 {
				p.stuck = "Shot Tuner says " + says
				return result(" gave up after a minute")
			}
			if strings.HasPrefix(says, "DRIVE") {
				step, at = "drive", now+2
				break
			}
			if strings.HasPrefix(says, "LOAD") {
				step, at = "load", now+p.u(4, 9)
			}
		case "load":
			if now < at {
				break
			}
			if p.left < 4 {
				p.left = 4
				if first && p.mistake == "loads 3 balls" && p.rnd.NextDouble() < 0.4 {
					p.left = 3
				}
			}
			counts, fired, p.index = [5]int32{}, 0, 0
			p.bursts++
			//8 POLLEN tip the CELL; one time nobody sees it
			p.cellDown = first && p.mistake == "shoots at a tipped CELL" && p.bursts == 3+int(p.seed/16)%6
			trigger, step, at = true, "shoot", math.NaN()
			waitSince = now
			if first && p.mistake == "lets go too early" && p.rnd.NextDouble() < 0.4 {
				at = now + p.u(0.3, 1.2)
			}
		case "shoot":
			if at != at && p.left == 0 && len(p.on) == 0 {
				at = now + p.u(0.3, 1)
			}
			if now-waitSince > 15 {
				at = now
			}
			if now >= at {
				trigger, step, at = false, "count", now+p.u(1.5, 3)
			}
		case "count":
			if now < at {
				break
			}
			if e.Step() == robot.ShotTuneEngine_Step_WAIT && fired > 0 && strings.HasPrefix(e.Note(), "short press") {
				e.CountNow(distance, target, true)
			}
			if e.Step() == robot.ShotTuneEngine_Step_COUNT {
				c := p.counted(counts, first)
				if fired == 0 {
					e.Discard()
				} else if !e.Submit(c[1], c[0], c[2], c[3], c[4]) {
					p.say("counts refused %v", c)
				}
			}
			step, waitSince = "ready", now
			if p.rnd.NextDouble() < 0.5 || e.Wanted() != spotFor {
				step, at = "drive", now+p.u(6, 15)
			}
		}
	}
}

func robotAngle(e *robot.ShotTuneEngine) float64 {
	x, _ := strconv.ParseFloat(e.Result("").Get("angle"), 64)
	return x
}

// what's typed in: only the misses, the rest is IN
func (p *tuningPlay) counted(c [5]int32, first bool) [5]int32 {
	for range c[0] + c[1] + c[2] {
		if p.rnd.NextDouble() < 0.03 { //one ball seen wrong
			if c[1] > 0 && p.rnd.NextDouble() < 0.5 {
				c[1]--
				c[2*int(2*p.rnd.NextDouble())]++
			} else if k := 2 * int(2*p.rnd.NextDouble()); c[k] > 0 {
				c[k]--
				c[1]++
			}
		}
	}
	c[4] = int32(p.left)
	if first && p.rnd.NextDouble() < 0.3 {
		switch p.mistake {
		case "mixes up SHORT and LONG":
			c[0], c[2] = c[2], c[0]
		case "just presses Y":
			c = [5]int32{}
		}
	}
	c[1] = 4 - c[0] - c[2] - c[3] - c[4]
	return c
}

func (p *tuningPlay) gate(gate *robot.FeedGate, f *robot.Flywheel, trigger bool) bool {
	if f.IsEncoderDead() {
		return trigger
	}
	gate.MaxHold = robot.FlywheelConstants_FEED_GATE_MAX_HOLD_SECONDS
	gate.Configure(f.GetContacts())
	return gate.Update(p.run.Rig.Time, trigger, f.GetTargetVelocity(), f.PredictVelocity, f.ExpectedContact, f.FirstContactSeconds, f.BallIntervalSeconds, f.WindowBelow, f.WindowAbove)
}

// Shooter.shotWindow
func (p *tuningPlay) window(cell *robot.CellGeometry, f *robot.Flywheel, distance, target float64) {
	cell.Update(0, 0, true, 0, distance, robot.CellGeometry_aimZ()-robot.ShooterConstants_SHOT_RISE_INCHES, robot.ShooterConstants_SHOT_LAUNCH_ANGLE_DEGREES)
	f.WindowBelow, f.WindowAbove = cell.BandBelow(target), cell.BandAbove(target)
}

type matchScore struct {
	in, out, stayed int
	seconds         float64
	bursts          int
}

// 14 bursts of 4 from 36-66 in, driving 2-4 s in between
func (p *tuningPlay) match() matchScore {
	c := *p.run.Rig.C
	c.OpenVolts = 12.7
	c.Seed = p.seed + 5000
	p.wheel(&c)
	f, rig := p.opMode(), p.run.Rig
	f.SetVelocityPIDVSCoefficients(p.gains)
	f.SetModel(p.model)
	f.Reset()
	f.RunMotor(robot.Flywheel_RunningMotor_ENABLE)
	p.rnd = jrt.NewRandom(p.seed*77 + 1)
	p.rnd.NextDouble()
	off := 0.8 * p.rnd.NextGaussian()
	gate, cell := robot.NewFeedGate(), robot.NewCellGeometry()
	var s matchScore
	spot := 48.0
	blocker := false
	gone := func(felt float64) {
		s.out++
		if p.ball.Fly(felt*(1+0.01*p.rnd.NextGaussian()), spot) == 0 {
			s.in++
		}
	}
	for ; s.bursts < 14; s.bursts++ {
		spot = 36 + 30*p.rnd.NextDouble()
		press := rig.Time + p.u(2, 4)
		if s.bursts == 0 {
			press += 5
		}
		p.left, p.index = 4, 0
		for rig.Time < press+4 && (p.left > 0 || len(p.on) > 0) {
			if !p.tick(blocker, gone) {
				continue
			}
			trigger := rig.Time > press
			f.SetFeeding(blocker)
			blocker = p.gate(gate, f, trigger)
			d := spot + off
			target := p.tableSpeed(d)
			p.window(cell, f, d, target)
			f.SetVelocity(target, false)
			f.Update()
		}
		s.seconds += rig.Time - press
		s.stayed += p.left
		p.left, p.next = 0, math.NaN()
	}
	return s
}

func (p *tuningPlay) tableSpeed(d float64) float64 {
	return robot.NewFlywheelVelocityModel().Velocity(p.distances, p.speeds, robot.ShooterConstants_FLYWHEEL_FIT_DEGREE, robot.ShooterConstants_FLYWHEEL_FIT_EXTRAPOLATE_INCHES, d)
}

// worst share of the best possible chance over 36-66 in, and where
func (p *tuningPlay) judge() (worst, where float64) {
	worst = 1
	for d := 36.0; d <= 66; d += 3 {
		if d < p.distances.Get(0).Unbox() {
			continue
		}
		s := p.ball.Chance(p.tableSpeed(d), d)
		if s >= worst {
			continue
		}
		if best := p.ball.best(d); best > 0.3 && s/best < worst {
			worst, where = s/best, d
		}
	}
	return worst, where
}

var tuningMistakes = []string{
	"", "", "", "tired battery", "stops the Autotuner early", "a power lead is off", "an encoder cable is off", "stops before the check",
	"mixes up SHORT and LONG", "just presses Y", "loads 3 balls", "lets go too early", "shoots at a tipped CELL", "relocalizes badly", "new belts after the Autotuner", "a lead comes off between the tuners",
}

func newTuningPlay(seed int64, draggy bool, mistake, dir string) *tuningPlay {
	p := &tuningPlay{seed: seed, mistake: mistake, dir: dir, interval: 0.115}
	p.rnd = jrt.NewRandom(seed * (-7046029254386353131))
	p.rnd.NextDouble()
	p.kind = either(draggy, either(seed%3 == 0, "catching", "draggy"), "free")
	p.ball = robotLikeOurs(seed*13+7, 58, 63)
	p.ball.Offset = 0
	p.drift = studyDrift * jrt.NewRandom(seed*31+5).NextGaussian()
	p.tuned, p.shooter = filepath.Join(dir, "TunedConstants.java"), filepath.Join(dir, "ShooterConstants.java")
	for name, to := range map[string]string{"TunedConstants": p.tuned, "ShooterConstants": p.shooter} {
		b, err := os.ReadFile(repo.Path(repo.TeamCode + "/Constants/" + name + ".java"))
		if err != nil {
			panic(err)
		}
		if err := os.WriteFile(to, b, 0o644); err != nil {
			panic(err)
		}
	}
	p.read()
	return p
}

func (p *tuningPlay) config() *WheelTuneEngineTest_Config {
	c := madeWheel(p.kind, p.seed+300)
	c.VoltsPerSecond = p.u(0.0005, 0.0015)
	return c
}

const noTable = "no table, old one stays"

type tuningEnd struct {
	class, text  string
	ours         matchScore
	worst, where float64
	play         *tuningPlay
}

func (p *tuningPlay) all() tuningEnd {
	c := p.config()
	if p.mistake == "tired battery" {
		c.OpenVolts = p.u(11.6, 12.3)
	}
	p.wheel(c)
	defer func() { p.run.Close() }()
	m := either(p.seed%2 == 0, p.run.Rig.First, p.run.Rig.Second)
	m.PowerCut = p.mistake == "a power lead is off"
	m.EncoderOff = p.mistake == "an encoder cable is off"
	for !p.autotune() {
		if p.stuck != "" || p.wheelTries >= 3 {
			break
		}
		//what the driver does about it: reads the line, plugs in, charged battery
		c = p.config()
		c.Seed += 100
		c.OpenVolts = p.u(12.5, 13.2)
		p.wheel(c)
	}
	if p.wheelResult == nil {
		return tuningEnd{class: "no wheel result", play: p}
	}
	if p.mistake == "new belts after the Autotuner" && p.kind != "free" {
		p.kind = "free"
	}
	c = p.config()
	c.OpenVolts = p.u(12.3, 13.1)
	p.wheel(c)
	if p.mistake == "a lead comes off between the tuners" {
		p.run.Rig.First.PowerCut = true
	}
	for !p.shotTune() {
		if p.shotTries >= 3 || p.mistake == "stops before the check" {
			break
		}
		p.stuck = ""
		if p.mistake == "a lead comes off between the tuners" {
			break
		}
		c = p.config()
		c.OpenVolts = p.u(12.5, 13.2)
		p.left = 0
		p.wheel(c)
	}
	applied := false
	for _, l := range p.log {
		applied = applied || strings.Contains(l, "shot table from")
	}
	end := tuningEnd{play: p}
	end.worst, end.where = p.judge()
	p.run.Rig.First.PowerCut = false
	end.ours = p.match()
	switch {
	case applied && end.worst >= 0.7 && p.distances.Get(0).Unbox() > 36:
		end.class = fmt.Sprintf("good table, but only from %.0f in", p.distances.Get(0).Unbox())
	case applied && end.worst >= 0.7:
		end.class = "good table"
	case applied && end.where < 42:
		end.class = "bad at 36-39 in, said DONE"
	case applied:
		end.class = "BAD TABLE, said DONE"
	default:
		end.class = noTable
	}
	return end
}

func playTuning(t *testing.T, from, n int, mistake func(i int) string) []tuningEnd {
	ends := make([]tuningEnd, 0, n)
	root := t.TempDir()
	for _, e := range atOnce(n, func(i int32) tuningEnd {
		k := from + int(i)
		dir := filepath.Join(root, strconv.Itoa(k))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			panic(err)
		}
		return newTuningPlay(int64(k), i%2 == 0, mistake(int(i)), dir).all()
	}) {
		ends = append(ends, e)
	}
	return ends
}

// robots like ours, but no physics is the code's
func TestTuningSessionTest_carefulSessionsEndWithATableThatScores(t *testing.T) {
	promise(t, "TuningSessionTest.carefulSessionsEndWithATableThatScores", func() {
		checkSessions(t, 1, 40, 1, 6, 0.88, func(int) string { return "" })
	})
}

// what a hurried person does, one thing a session (tuningMistakes)
func TestTuningSessionTest_hurriedSessionsAreNotSilentlyWrong(t *testing.T) {
	promise(t, "TuningSessionTest.hurriedSessionsAreNotSilentlyWrong", func() {
		checkSessions(t, 501, 52, 3, 14, 0.80, func(i int) string { return tuningMistakes[3+(i/2)%(len(tuningMistakes)-3)] })
	})
}

// far: how many tables may be bad at 42-66 in, near: at 36-39 in, where an inch of distance is 100 ticks/s
func checkSessions(t *testing.T, from, n, far, near int, in float64, mistake func(i int) string) {
	badFar, badNear, scored, out, text := 0, 0, 0, 0, ""
	for _, e := range playTuning(t, from, n, mistake) {
		p := e.play
		who := fmt.Sprintf("#%d %s, %q", p.seed, p.kind, p.mistake)
		must(p.wheelResult != nil, "%s: no wheel result\n%s", who, strings.Join(p.log, "\n"))
		must(p.stuck == "" || p.mistake == "a lead comes off between the tuners", "%s: stuck, %s", who, p.stuck)
		none := e.class == noTable
		if p.mistake == "stops before the check" {
			must(none, "%s: a table nobody checked went into the code", who)
			continue
		}
		if p.mistake == "a lead comes off between the tuners" && none {
			continue
		}
		must(!none, "%s: %s\n%s", who, e.class, strings.Join(p.log, "\n"))
		scored, out = scored+e.ours.in, out+e.ours.out
		if e.worst < 0.7 {
			text += fmt.Sprintf("%s: %.2f of the best at %.0f in\n", who, e.worst, e.where)
			if e.where < 42 {
				badNear++
			} else {
				badFar++
			}
		}
	}
	jrt.System_out.Println_String(fmt.Sprintf("TUNING SESSIONS: %d of %d with a bad speed at 42-66 in, %d at 36-39 in, %.0f%% of the match balls in", badFar, n, badNear, 100*float64(scored)/float64(out)))
	must(badFar <= far && badNear <= near && float64(scored) >= in*float64(out), "%d bad at 42-66 in, %d at 36-39 in, %d of %d match balls in:\n%s", badFar, badNear, scored, out, text)
}

// worn belts cut the table where the wheel was too slow. The next tune took that table's distances: with new belts 33 or 36 in never came back
func TestFixedBugTest_aTableCutByWornBeltsGrowsBack(t *testing.T) {
	promise(t, "FixedBugTest.aTableCutByWornBeltsGrowsBack", func() {
		cut := 0
		root := t.TempDir()
		for k := int64(1); k <= 60 && cut < 3; k += 2 {
			dir := filepath.Join(root, strconv.FormatInt(k, 10))
			must(os.MkdirAll(dir, 0o755) == nil, "no folder")
			p := newTuningPlay(k, true, "", dir)
			p.wheel(p.config())
			if p.autotune() && p.shotTune() && p.distances.Get(0).Unbox() > 36 {
				cut++
				from := p.distances.Get(0).Unbox()
				must(strings.Contains(p.last, fmt.Sprintf("Not closer than %.0f in", from)), "the table begins at %.0f in, the screen says %q", from, p.last)
				p.kind, p.left = "free", 0
				p.wheel(p.config())
				must(p.autotune() && p.shotTune(), "no tune on new belts:\n%s", strings.Join(p.log, "\n"))
				must(p.distances.Get(0).Unbox() < from, "robot %d: cut at %.0f in on worn belts, with new ones still at %.0f", k, from, p.distances.Get(0).Unbox())
			}
			p.run.Close()
		}
		must(cut == 3, "only %d tables were cut, that shows little", cut)
	})
}
