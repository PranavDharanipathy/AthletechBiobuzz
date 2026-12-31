package sim

import (
	"math"

	"biobuzz/jrt"
)

const (
	MatchDriver_PHYSICS_DT float64 = 0.001
	MatchDriver_REC_DT     float64 = 0.01
)

type MatchDriver_Behaviour struct {
	AutoS, TransitionS, TeleopS                                                                float64
	FieldSizeM, LengthM, WidthM                                                                float64
	WallHitsPerMatch, WallPushS, RobotContactsPerMatch, IntakesPerMatch, MetalContactsPerMatch float64
	WallHitSpeed                                                                               *Distribution
	RobotContactSpeed                                                                          *Distribution
	ContactTimeMs, Restitution                                                                 float64
	BallsPerBurst                                                                              int32   // the most: 1 to this many
	ShotRpm                                                                                    float64 // 0 = the launcher's max
}

func NewMatchDriver_Behaviour() *MatchDriver_Behaviour {
	return &MatchDriver_Behaviour{
		AutoS:                 30,
		TransitionS:           8,
		TeleopS:               120,
		FieldSizeM:            3.6576,
		LengthM:               0.43,
		WidthM:                0.43,
		WallHitsPerMatch:      6,
		WallPushS:             0.6,
		RobotContactsPerMatch: 4,
		IntakesPerMatch:       20,
		MetalContactsPerMatch: 2,
		WallHitSpeed:          Distribution_normal("wall", 0.8, 0.3, "m/s"),
		RobotContactSpeed:     Distribution_normal("robot", 0.7, 0.3, "m/s"),
		ContactTimeMs:         12,
		Restitution:           0.2,
		BallsPerBurst:         3,
	}
}

func (b *MatchDriver_Behaviour) MatchS() float64 { return b.AutoS + b.TransitionS + b.TeleopS }

func (b *MatchDriver_Behaviour) Enabled(t float64) bool {
	return t < b.AutoS || t >= b.AutoS+b.TransitionS
}

type MatchDriver_Trace struct {
	Voc                    float64
	X, Y, H, Vf, Vl, W     []float64
	Slip                   []float64
	BusV, Current          []float32
	WallHits               *jrt.List[[]float64]
	RobotContacts          *jrt.List[[]float64]
	Intakes, MetalContacts *jrt.List[jrt.Double]
	DistanceM, SlipM       float64
	Shots                  [][4]float64 // t, x, y, speed
}

func NewMatchDriver_Trace(voc float64, x, y, h, vf, vl, w, slip []float64, busV, current []float32, wallHits, robotContacts *jrt.List[[]float64], intakes, metalContacts *jrt.List[jrt.Double], distanceM, slipM float64) *MatchDriver_Trace {
	return &MatchDriver_Trace{
		Voc:           voc,
		X:             x,
		Y:             y,
		H:             h,
		Vf:            vf,
		Vl:            vl,
		W:             w,
		Slip:          slip,
		BusV:          busV,
		Current:       current,
		WallHits:      wallHits,
		RobotContacts: robotContacts,
		Intakes:       intakes,
		MetalContacts: metalContacts,
		DistanceM:     distanceM,
		SlipM:         slipM,
	}
}

func (t *MatchDriver_Trace) CurrentAt(k int32) float64 {
	per := int32(jrt.Math_round(MatchDriver_REC_DT / MatchDriver_PHYSICS_DT))
	i0 := k * per
	s := 0.0
	var n int32
	for i := i0; i < min(int32(len(t.Current)), i0+per); i, n = i+1, n+1 {
		s += float64(t.Current[i])
	}
	return either(n == 0, 0, s/float64(n))
}

func (t *MatchDriver_Trace) MinBusV() float64 {
	m := jrt.Double_POSITIVE_INFINITY
	for _, v := range t.BusV {
		m = fmin(m, float64(v))
	}
	return m
}

func (t *MatchDriver_Trace) PeakCurrent() float64 {
	m := 0.0
	for _, c := range t.Current {
		m = fmax(m, float64(c))
	}
	return m
}

func (t *MatchDriver_Trace) PeakImpactG() float64 {
	m := 0.0
	for i := range t.WallHits.Size() {
		e := t.WallHits.Get(i)
		m = fmax(m, e[2])
	}
	for i := range t.RobotContacts.Size() {
		e := t.RobotContacts.Get(i)
		m = fmax(m, e[2])
	}
	return m
}

type MatchDriver_Mode struct {
	jrt.Enum
}

var (
	MatchDriver_Mode_GOTO  = &MatchDriver_Mode{jrt.NewEnum("GOTO", 0)}
	MatchDriver_Mode_PAUSE = &MatchDriver_Mode{jrt.NewEnum("PAUSE", 1)}
	MatchDriver_Mode_RAM   = &MatchDriver_Mode{jrt.NewEnum("RAM", 2)}
	MatchDriver_Mode_PUSH  = &MatchDriver_Mode{jrt.NewEnum("PUSH", 3)}
)

func MatchDriver_Mode_values() []*MatchDriver_Mode {
	return []*MatchDriver_Mode{MatchDriver_Mode_GOTO, MatchDriver_Mode_PAUSE, MatchDriver_Mode_RAM, MatchDriver_Mode_PUSH}
}

func MatchDriver_Mode_valueOf(name string) *MatchDriver_Mode {
	for _, e := range MatchDriver_Mode_values() {
		if e.Name() == name {
			return e
		}
	}
	panic(jrt.NewIllegalArgumentException("No enum constant org.athletech.sim.robot.MatchDriver.Mode." + name))
}

func MatchDriver_simulate(p *MecanumDrive_Params, battery *Battery, otherA float64, lp *Launcher_Params, b *MatchDriver_Behaviour, rng *Rng) *MatchDriver_Trace {
	matchS, half := b.MatchS(), b.FieldSizeM/2
	nRec, nPhys := jrt.D2I(math.Ceil(matchS/MatchDriver_REC_DT))+1, jrt.D2I(math.Ceil(matchS/MatchDriver_PHYSICS_DT))+1
	xs := make([]float64, nRec)
	ys := make([]float64, nRec)
	hs := make([]float64, nRec)
	vfs := make([]float64, nRec)
	vls := make([]float64, nRec)
	ws := make([]float64, nRec)
	slips := make([]float64, nRec)
	slipAcc, slipM := 0.0, 0.0
	var slipN int32
	bus := make([]float32, nPhys)
	cur := make([]float32, nPhys)
	wallHits, robotContacts := jrt.NewArrayList[[]float64](), jrt.NewArrayList[[]float64]()
	activeS := b.AutoS + b.TeleopS
	_ = activeS

	ramTimes := MatchDriver_poissonTimes(b.WallHitsPerMatch, b, rng)
	contactTimes := MatchDriver_poissonTimes(b.RobotContactsPerMatch, b, rng)
	intakes := MatchDriver_poissonTimes(b.IntakesPerMatch, b, rng)
	metal := MatchDriver_poissonTimes(b.MetalContactsPerMatch, b, rng)

	voc0 := battery.OpenCircuitVolts()
	d := NewMecanumDrive(p)
	margin := 0.5*jrt.Math_hypot(b.LengthM, b.WidthM) + 0.05
	d.Reset(rng.Uniform_double_double(-half+margin, half-margin), -half+margin, jrt.Math_PI/2)
	vTop := p.TheoreticalTopSpeed() * 0.92

	var fly *Flywheel
	if lp != nil {
		fly = NewFlywheel(lp.Flywheel())
	}
	var fit *Launcher_BallFit
	if lp != nil {
		fit = jrt.List_iterator(jrt.Map_values(lp.Balls())).Next()
	}
	flyCurrent := 0.0
	var shotsLeft int32
	var shots [][4]float64
	toShoot, nextBall, shotRpm := false, jrt.Double_NaN, 0.0
	if lp != nil {
		shotRpm = lp.MaxRpm()
		if b.ShotRpm > 0 {
			shotRpm = fmin(shotRpm, b.ShotRpm)
		}
	}

	mode := MatchDriver_Mode_GOTO
	tx := rng.Uniform_double_double(-half+margin, half-margin)
	ty := rng.Uniform_double_double(-half+margin, half-margin)
	th := rng.Uniform_double_double(-jrt.Math_PI, jrt.Math_PI)
	modeUntil, gotoStart := jrt.Double_POSITIVE_INFINITY, 0.0
	ramVx, ramVy := 0.0, 0.0
	var plane []float64
	ramIdx, contactIdx := int32(0), int32(0)
	dist := 0.0
	t := 0.0
	var k int32
	for i := int32(0); i < nPhys; func() { i++; t = float64(i) * MatchDriver_PHYSICS_DT }() {
		on := b.Enabled(t)
		if on && mode != MatchDriver_Mode_RAM && mode != MatchDriver_Mode_PUSH && ramIdx < ramTimes.Size() && t >= ramTimes.Get(ramIdx).Unbox() {
			ramIdx++
			v := fmax(0.1, fmin(vTop, b.WallHitSpeed.Sample(rng)))
			walls := [][]float64{{half - d.X(), 1, 0}, {d.X() + half, -1, 0}, {half - d.Y(), 0, 1}, {d.Y() + half, 0, -1}}
			wsel := walls[0]
			for _, wl := range walls {
				if wl[0] < wsel[0] {
					wsel = wl
				}
			}
			ramVx = wsel[1] * v
			ramVy = wsel[2] * v
			mode = MatchDriver_Mode_RAM
			modeUntil = t + 4
		}
		if on && mode != MatchDriver_Mode_PUSH && contactIdx < contactTimes.Size() && t >= contactTimes.Get(contactIdx).Unbox() {
			contactIdx++
			rel := fmax(0.05, b.RobotContactSpeed.Sample(rng))
			g := MatchDriver_impactG(rel*(1+b.Restitution)/2, b.ContactTimeMs)
			robotContacts.Add([]float64{t, rel, g})
			sp := d.Speed()
			var nx, ny float64
			if sp > 0.05 {
				nx = -d.Vx() / sp
				ny = -d.Vy() / sp
			} else {
				a := rng.Uniform_double_double(-jrt.Math_PI, jrt.Math_PI)
				nx = jrt.Math_cos(a)
				ny = jrt.Math_sin(a)
			}
			plane = []float64{d.X() - 0.01*nx, d.Y() - 0.01*ny, nx, ny}
			ramVx = -nx
			ramVy = -ny
			mode = MatchDriver_Mode_PUSH
			modeUntil = t + fmax(0.2, b.WallPushS)
		}

		fwd, left, turn := 0.0, 0.0, 0.0
		if on {
			c, s := jrt.Math_cos(d.Heading()), jrt.Math_sin(d.Heading())
			switch mode {
			case MatchDriver_Mode_GOTO:
				ex, ey, eh := tx-d.X(), ty-d.Y(), Physics_wrap(th-d.Heading())
				fwd = 3 * (c*ex + s*ey)
				left = 3 * (-s*ex + c*ey)
				turn = 2 * eh
				if jrt.Math_hypot(ex, ey) < 0.05 && math.Abs(eh) < 0.05 || t-gotoStart > 5 {
					mode = MatchDriver_Mode_PAUSE
					modeUntil = t + rng.Uniform_double_double(0.4, 2.5)
					if toShoot {
						shotsLeft = 1 + rng.NextInt(b.BallsPerBurst)
						nextBall = jrt.Double_NaN
					}
					toShoot = false
				}
			case MatchDriver_Mode_PAUSE:
				if shotsLeft > 0 && nextBall != nextBall && d.Speed() < MatchDriver_STOPPED {
					nextBall = t + MatchDriver_STOP_TO_BALL*jrt.Math_exp(MatchDriver_STOP_TO_BALL_SPREAD*rng.Gaussian())
				}
				if t >= modeUntil && shotsLeft == 0 {
					mode = MatchDriver_Mode_GOTO
					gotoStart = t
					tx = rng.Uniform_double_double(-half+margin, half-margin)
					ty = rng.Uniform_double_double(-half+margin, half-margin)
					th = rng.Uniform_double_double(-jrt.Math_PI, jrt.Math_PI)
					if fly != nil && t >= b.AutoS && rng.Uniform() < 0.35 {
						toShoot = true
						tx, ty = MatchDriver_shotSpot(half-margin, rng)
					}
				}
			case MatchDriver_Mode_RAM, MatchDriver_Mode_PUSH:
				scale := 1.0
				if mode == MatchDriver_Mode_RAM {
					scale = jrt.Math_hypot(ramVx, ramVy) / vTop
				}
				ux := ramVx / fmax(1e-9, jrt.Math_hypot(ramVx, ramVy))
				uy := ramVy / fmax(1e-9, jrt.Math_hypot(ramVx, ramVy))
				fwd = scale * (c*ux + s*uy)
				left = scale * (-s*ux + c*uy) / p.StrafeEfficiency()
				if t >= modeUntil {
					mode = MatchDriver_Mode_GOTO
					gotoStart = t
					plane = nil
					tx = rng.Uniform_double_double(-half+margin, half-margin)
					ty = rng.Uniform_double_double(-half+margin, half-margin)
					th = rng.Uniform_double_double(-jrt.Math_PI, jrt.Math_PI)
				}
			default:
			}
		}
		d.Drive(MatchDriver_clamp(fwd), MatchDriver_clamp(left), MatchDriver_clamp(turn))

		if fly != nil {
			spin := t >= b.AutoS+b.TransitionS
			var rpm float64
			if spin {
				rpm = shotRpm
			}
			fly.SetTargetRpm(rpm)
			if mode != MatchDriver_Mode_PAUSE {
				// rammed or pushed off the spot: that burst is over
				shotsLeft = 0
			}
			if shotsLeft > 0 && spin && t >= nextBall && math.Abs(fly.Rpm()-shotRpm) <= lp.ReadyToleranceRpm() {
				fly.Fire(fit.Ball().MassKg(), fit.ExitSpeedRatio(), fit.EnergyLossFactor())
				shots = append(shots, [4]float64{t, d.X(), d.Y(), d.Speed()})
				gap := fmax(0.02, lp.FeedIntervalS()+MatchDriver_GAP_SPREAD*rng.Gaussian())
				if rng.Uniform() < MatchDriver_DOUBLE_SHARE {
					gap = MatchDriver_DOUBLE_GAP
				}
				nextBall = t + gap
				shotsLeft--
			}
			if !spin {
				shotsLeft = 0
			}
		}

		x0, y0 := d.X(), d.Y()
		d.Step(MatchDriver_PHYSICS_DT, battery, otherA+flyCurrent)
		if fly != nil {
			fly.StepAt(MatchDriver_PHYSICS_DT, d.BusVolts())
			flyCurrent = fmax(0, fly.BatteryCurrent())
		}
		dist += jrt.Math_hypot(d.X()-x0, d.Y()-y0)
		slipAcc += d.SlipSpeedMean()
		slipN++
		slipM += d.SlipSpeedMean() * MatchDriver_PHYSICS_DT

		hh := d.Heading()
		ex := 0.5*b.LengthM*math.Abs(jrt.Math_cos(hh)) + 0.5*b.WidthM*math.Abs(jrt.Math_sin(hh))
		ey := 0.5*b.LengthM*math.Abs(jrt.Math_sin(hh)) + 0.5*b.WidthM*math.Abs(jrt.Math_cos(hh))
		dv := 0.0
		if d.X() > half-ex {
			d.MoveTo(half-ex, d.Y())
			dv = fmax(dv, MatchDriver_hit(d, -1, 0, b))
		} else if d.X() < -half+ex {
			d.MoveTo(-half+ex, d.Y())
			dv = fmax(dv, MatchDriver_hit(d, 1, 0, b))
		}
		if d.Y() > half-ey {
			d.MoveTo(d.X(), half-ey)
			dv = fmax(dv, MatchDriver_hit(d, 0, -1, b))
		} else if d.Y() < -half+ey {
			d.MoveTo(d.X(), -half+ey)
			dv = fmax(dv, MatchDriver_hit(d, 0, 1, b))
		}
		if dv > 0.1 {
			wallHits.Add([]float64{t, dv, MatchDriver_impactG(dv, b.ContactTimeMs)})
			if mode == MatchDriver_Mode_RAM {
				mode = MatchDriver_Mode_PUSH
				modeUntil = t + b.WallPushS
			}
		}
		if plane != nil {
			pen := (d.X()-plane[0])*plane[2] + (d.Y()-plane[1])*plane[3]
			if pen < 0 {
				d.MoveTo(d.X()-pen*plane[2], d.Y()-pen*plane[3])
				d.Collide(plane[2], plane[3], 0)
			}
		}

		bus[i] = float32(d.BusVolts())
		cur[i] = float32(d.BatteryCurrent())
		if t >= float64(k)*MatchDriver_REC_DT-1e-9 && k < nRec {
			xs[k] = d.X()
			ys[k] = d.Y()
			hs[k] = d.Heading()
			vfs[k] = d.ForwardSpeed()
			vls[k] = d.LeftSpeed()
			ws[k] = d.Omega()
			slips[k] = either(slipN == 0, 0, slipAcc/float64(slipN))
			slipAcc = 0
			slipN = 0
			k++
		}
	}
	for ; k < nRec; k++ {
		xs[k] = xs[k-1]
		ys[k] = ys[k-1]
		hs[k] = hs[k-1]
	}
	tr := NewMatchDriver_Trace(voc0, xs, ys, hs, vfs, vls, ws, slips, bus, cur, wallHits, robotContacts, intakes, metal, dist, slipM)
	tr.Shots = shots
	return tr
}

// how we really shoot, LM3 day TeleOps: stopped, ~1 s later, from 38-63 in and up to 44 deg off straight on (SIMS.md)
const (
	MatchDriver_STOPPED             float64 = 0.15 // m/s, 6 in/s
	MatchDriver_STOP_TO_BALL        float64 = 0.98 // s, median of 35
	MatchDriver_STOP_TO_BALL_SPREAD float64 = 0.36 // lognormal, quartiles 0.85-1.38
	MatchDriver_SHOT_DISTANCE       float64 = 1.232
	MatchDriver_SHOT_DISTANCE_SD    float64 = 0.193
	MatchDriver_SHOT_BEARING        float64 = 0.77 // rad
	MatchDriver_GOAL_X              float64 = 0.324
	MatchDriver_GOAL_Y              float64 = 0.393
)

var (
	MatchDriver_GAP_SPREAD   = MeasuredPlant_get("fly.intervalSpread")
	MatchDriver_DOUBLE_SHARE = MeasuredPlant_get("fly.doubleShare")
	MatchDriver_DOUBLE_GAP   = MeasuredPlant_get("fly.doubleGap")
)

// a spot in front of one of the red goal's two CELLS, from the field's center
func MatchDriver_shotSpot(lim float64, rng *Rng) (x, y float64) {
	side := 1.0
	if rng.Uniform() < 0.5 {
		side = -1
	}
	for range 50 {
		dist := rng.Gaussian_double_double(MatchDriver_SHOT_DISTANCE, MatchDriver_SHOT_DISTANCE_SD)
		off := rng.Uniform_double_double(-MatchDriver_SHOT_BEARING, MatchDriver_SHOT_BEARING)
		x, y = -MatchDriver_GOAL_X+dist*jrt.Math_sin(off), side*(MatchDriver_GOAL_Y+dist*jrt.Math_cos(off))
		if math.Abs(x) <= lim && math.Abs(y) <= lim && dist > 0.75 {
			break
		}
	}
	return fmax(-lim, fmin(lim, x)), fmax(-lim, fmin(lim, y))
}

func MatchDriver_hit(d *MecanumDrive, nx, ny float64, b *MatchDriver_Behaviour) float64 {
	vn := -(d.Vx()*nx + d.Vy()*ny)
	var restitution float64
	if vn > 0.15 {
		restitution = b.Restitution
	}
	return d.Collide(nx, ny, restitution)
}

func MatchDriver_impactG(dv, contactMs float64) float64 {
	return jrt.Math_PI / 2 * dv / fmax(1e-4, contactMs/1000) / Physics_G
}

func MatchDriver_clamp(v float64) float64 {
	return fmax(-1, fmin(1, v))
}

func MatchDriver_poissonTimes(perMatch float64, b *MatchDriver_Behaviour, rng *Rng) *jrt.List[jrt.Double] {
	out := jrt.NewArrayList[jrt.Double]()
	active := b.AutoS + b.TeleopS
	if !(perMatch > 0) || active <= 0 {
		return out
	}
	rate, s := perMatch/active, 0.0
	for {
		s += -jrt.Math_log(1-rng.Uniform()) / rate
		if s >= active {
			break
		}
		var v float64
		if s < b.AutoS {
			v = s
		} else {
			v = s + b.TransitionS
		}
		out.Add(jrt.Double_valueOf(v))
	}
	jrt.Collections_sort_List(out)
	return out
}
