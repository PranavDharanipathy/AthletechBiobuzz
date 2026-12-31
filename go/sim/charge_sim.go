package sim

import (
	"math"

	"biobuzz/jrt"
)

const (
	ChargeSim_DT   float64 = 0.01
	ChargeSim_GRID int32   = 24
)

const (
	ChargeSim_K_PERIMETER int32 = 0
	ChargeSim_K_ROBOT     int32 = 1
	ChargeSim_K_METAL     int32 = 2
	ChargeSim_K_INTERNAL  int32 = 3
)

var ChargeSim_KIND_NAMES = []string{"frame to perimeter metal", "frame to another robot", "frame to metal structure", "electronics to frame (inside)"}

type ChargeSim_Params struct {
	Rh                                                                              float64
	CFrame, CElec, CCouple                                                          float64
	Strap                                                                           bool
	StrapOhm, IsoOhm40, WheelOhm40, LeakDecades                                     float64
	GenCPerM40, SlideFactor, SlipFactor, GenScalePct, Antistatic                    float64
	OtherSlipMps                                                                    float64
	TileRhoS40, TileCArea                                                           float64
	IntakeC, WallHitC, CoronaV, CoronaBleedS                                        float64
	CPerim, PerimOhm40, TileDecay40, MetalFraction                                  float64
	CMetal, MetalOhm40                                                              float64
	InternalBreakdownV, Coupling, SparkOhm                                          float64
	OtherSpread, OtherStrapFrac                                                     float64
	FieldSize, Length, Width, Track, Base, InducedFrac                              float64
	WallHitsPerMatch, RobotContactsPerMatch, IntakesPerMatch, MetalContactsPerMatch float64
	WallHitSpeed                                                                    *Distribution
	OtherMaxSpeed                                                                   float64
	FieldGrounded                                                                   bool
	AutoS, TransitionS, TeleopS                                                     float64
}

func NewChargeSim_Params() *ChargeSim_Params {
	return &ChargeSim_Params{
		Rh:                    30,
		CFrame:                70e-12,
		CElec:                 30e-12,
		CCouple:               300e-12,
		Strap:                 true,
		StrapOhm:              470,
		IsoOhm40:              1e12,
		WheelOhm40:            1e11,
		LeakDecades:           1,
		GenCPerM40:            8e-9,
		SlideFactor:           2,
		SlipFactor:            3,
		GenScalePct:           15,
		Antistatic:            1,
		OtherSlipMps:          0.02,
		TileRhoS40:            jrt.Double_NaN,
		TileCArea:             7.7e-10,
		IntakeC:               2e-9,
		WallHitC:              5e-9,
		CoronaV:               15e3,
		CoronaBleedS:          0.1,
		CPerim:                400e-12,
		PerimOhm40:            2e10,
		TileDecay40:           300,
		MetalFraction:         0.3,
		CMetal:                jrt.Double_NaN,
		MetalOhm40:            1e11,
		InternalBreakdownV:    1500,
		Coupling:              0.02,
		SparkOhm:              100,
		OtherSpread:           0.5,
		OtherStrapFrac:        0.5,
		FieldSize:             3.6576,
		Length:                0.43,
		Width:                 0.43,
		Track:                 0.36,
		Base:                  0.30,
		InducedFrac:           0.15,
		WallHitsPerMatch:      6,
		RobotContactsPerMatch: 4,
		IntakesPerMatch:       20,
		MetalContactsPerMatch: 2,
		WallHitSpeed:          Distribution_normal("wall", 0.8, 0.3, "m/s"),
		OtherMaxSpeed:         1.6,
		AutoS:                 30,
		TransitionS:           8,
		TeleopS:               120,
	}
}

func (params *ChargeSim_Params) Copy() *ChargeSim_Params {
	var result *ChargeSim_Params
	if e := jrt.Try(func() { result = clone(params) }); e != nil {
		if !e.Is(jrt.CloneNotSupportedException_class) {
			panic(e)
		}
		panic(jrt.NewIllegalStateException_Throwable(e))
	}
	return result
}

func (params *ChargeSim_Params) WithRh(v float64) *ChargeSim_Params {
	p := params.Copy()
	p.Rh = v
	return p
}

func (params *ChargeSim_Params) WithStrap(v bool) *ChargeSim_Params {
	p := params.Copy()
	p.Strap = v
	return p
}

func (params *ChargeSim_Params) MatchS() float64 {
	return params.AutoS + params.TransitionS + params.TeleopS
}

func (params *ChargeSim_Params) Enabled(t float64) bool {
	return t < params.AutoS || t >= params.AutoS+params.TransitionS
}

func (params *ChargeSim_Params) GenPerM() float64 {
	return params.GenCPerM40 * Electrostatics_generationFactor(params.Rh, params.GenScalePct) * params.Antistatic
}

func (params *ChargeSim_Params) ResFactor() float64 {
	return Electrostatics_resistanceFactor(params.Rh, params.LeakDecades)
}

func (params *ChargeSim_Params) GWheel() float64 { return 1 / (params.WheelOhm40 * params.ResFactor()) }

func (params *ChargeSim_Params) GIso() float64 { return 1 / (params.IsoOhm40 * params.ResFactor()) }

func (params *ChargeSim_Params) GPerimeter() float64 {
	if params.FieldGrounded {
		return 1e-6
	}
	return 1 / (params.PerimOhm40 * params.ResFactor())
}

func (params *ChargeSim_Params) GMetal() float64 { return 1 / (params.MetalOhm40 * params.ResFactor()) }

func (params *ChargeSim_Params) TileTau() float64 {
	return params.TileDecay40 * params.ResFactor() * params.Antistatic
}

func (params *ChargeSim_Params) TileDiffusion() float64 {
	if !(params.TileRhoS40 > 0) || !(params.TileCArea > 0) {
		return 0
	}
	return 1 / (params.TileRhoS40 * params.ResFactor() * params.Antistatic * params.TileCArea)
}

type ChargeSim_Field struct {
	QPerimeter, QMetal float64
	Tiles              *TileChargeGrid
}

func NewChargeSim_Field(fieldSizeM float64) *ChargeSim_Field {
	f := &ChargeSim_Field{}
	f.Tiles = NewTileChargeGrid(fieldSizeM, ChargeSim_GRID)
	return f
}

func (f *ChargeSim_Field) Idle(seconds float64, p *ChargeSim_Params) {
	f.QPerimeter *= jrt.Math_exp(-seconds * p.GPerimeter() / p.CPerim)
	if p.CMetal > 0 {
		f.QMetal *= jrt.Math_exp(-seconds * p.GMetal() / p.CMetal)
	}
	f.Tiles.Decay(jrt.Math_exp(-seconds / p.TileTau()))
	f.Tiles.Diffuse(p.TileDiffusion(), seconds, 20000)
}

func (f *ChargeSim_Field) Total() float64 { return f.QPerimeter + f.QMetal + f.Tiles.Total() }

func (f *ChargeSim_Field) PerimeterV(p *ChargeSim_Params) float64 { return f.QPerimeter / p.CPerim }

type ChargeSim_Event struct {
	T, Dv, EnergyJ, CoupledJ, PeakA float64
	Kind                            int32
}

func NewChargeSim_Event(t float64, kind int32, dv, energyJ, coupledJ, peakA float64) *ChargeSim_Event {
	return &ChargeSim_Event{T: t, Kind: kind, Dv: dv, EnergyJ: energyJ, CoupledJ: coupledJ, PeakA: peakA}
}

type ChargeSim_Ledger struct {
	C            []float64
	QStart, QEnd float64
}

func NewChargeSim_Ledger() *ChargeSim_Ledger {
	return &ChargeSim_Ledger{C: make([]float64, len(ChargeSim_Ledger_NAMES))}
}

var ChargeSim_Ledger_NAMES = []string{"rolling over the tiles", "sliding (strafe, turn)", "wheel slip (pushing, hard starts)",
	"intaking game elements", "hitting plastic walls", "perimeter metal", "other robots", "metal structures",
	"leak to the floor (wheels)", "leak into the air (corona)",
}

const (
	ChargeSim_Ledger_ROLL      int32 = 0
	ChargeSim_Ledger_SLIDE     int32 = 1
	ChargeSim_Ledger_SLIP      int32 = 2
	ChargeSim_Ledger_INTAKE    int32 = 3
	ChargeSim_Ledger_WALL      int32 = 4
	ChargeSim_Ledger_PERIMETER int32 = 5
	ChargeSim_Ledger_ROBOTS    int32 = 6
	ChargeSim_Ledger_METAL     int32 = 7
	ChargeSim_Ledger_FLOOR     int32 = 8
	ChargeSim_Ledger_AIR       int32 = 9
)

func (l *ChargeSim_Ledger) Generated() float64 {
	return l.C[ChargeSim_Ledger_ROLL] + l.C[ChargeSim_Ledger_SLIDE] + l.C[ChargeSim_Ledger_SLIP] + l.C[ChargeSim_Ledger_INTAKE] + l.C[ChargeSim_Ledger_WALL]
}

func (l *ChargeSim_Ledger) Residual() float64 {
	sum := 0.0
	for _, v := range l.C {
		sum += v
	}
	return l.QEnd - l.QStart - sum
}

type ChargeSim_MatchResult struct {
	Events                              *jrt.List[*ChargeSim_Event]
	Series                              *jrt.List[[]float64]
	MaxAbsKv, PerimeterKvEnd, TileUcEnd float64
	InternalArcs                        int32
	Ledger                              *ChargeSim_Ledger
	GlobalResidualC                     float64
	GlobalTurnoverC                     float64
}

func NewChargeSim_MatchResult() *ChargeSim_MatchResult {
	return &ChargeSim_MatchResult{Events: jrt.NewArrayList[*ChargeSim_Event](), Series: jrt.NewArrayList[[]float64](), Ledger: NewChargeSim_Ledger()}
}

type ChargeSim_Bot struct {
	Charge                         *RobotCharge
	GenMult                        float64
	Strap                          bool
	X, Y, H, Vf, Vl, W, Slip       float64
	Speed, Tx, Ty, Th, Pause, Vmax float64
}

func NewChargeSim_Bot(p *ChargeSim_Params, genMult float64, strap bool) *ChargeSim_Bot {
	b := &ChargeSim_Bot{}
	b.Charge = NewRobotCharge(p.CFrame, p.CElec, p.CCouple)
	b.GenMult = genMult
	b.Strap = strap
	return b
}

func (b *ChargeSim_Bot) Target(rng *Rng, lim float64) {
	b.Tx = rng.Uniform_double_double(-lim, lim)
	b.Ty = rng.Uniform_double_double(-lim, lim)
	b.Th = rng.Uniform_double_double(-jrt.Math_PI, jrt.Math_PI)
}

func (b *ChargeSim_Bot) Drive(dt float64, rng *Rng, lim float64, on bool) {
	b.Vf, b.Vl, b.W = 0, 0, 0
	if !on {
		b.Speed = 0
		return
	}
	if b.Pause > 0 {
		b.Pause -= dt
		b.Speed = 0
		return
	}
	dx := b.Tx - b.X
	dy := b.Ty - b.Y
	dist := jrt.Math_hypot(dx, dy)
	if dist < 0.05 {
		b.Pause = rng.Uniform_double_double(0.4, 2.5)
		b.Target(rng, lim)
		return
	}
	accel := 3.0
	vt := fmin(b.Vmax, math.Sqrt(2*accel*dist))
	if b.Speed < vt {
		b.Speed = fmin(vt, b.Speed+accel*dt)
	} else {
		b.Speed = vt
	}
	dir := jrt.Math_atan2(dy, dx)
	b.X += jrt.Math_cos(dir) * b.Speed * dt
	b.Y += jrt.Math_sin(dir) * b.Speed * dt
	dh := jrt.Math_IEEEremainder(b.Th-b.H, 2*jrt.Math_PI)
	b.W = fmax(-3, fmin(3, dh/dt))
	b.H += b.W * dt
	b.Vf = b.Speed * jrt.Math_cos(dir-b.H)
	b.Vl = b.Speed * jrt.Math_sin(dir-b.H)
}

func ChargeSim_runMatch(p *ChargeSim_Params, ours *MatchDriver_Trace, field *ChargeSim_Field, rng *Rng, recordSeries bool) *ChargeSim_MatchResult {
	res := NewChargeSim_MatchResult()
	nBots := int32(4)
	bots := make([]*ChargeSim_Bot, nBots)
	lim := p.FieldSize/2 - 0.3
	for i := range nBots {
		isOurs := i == 0 && ours != nil
		var mult float64
		if isOurs {
			mult = 1
		} else {
			mult = jrt.Math_exp(p.OtherSpread*rng.Gaussian() - p.OtherSpread*p.OtherSpread/2)
		}
		var strap bool
		if isOurs {
			strap = p.Strap
		} else {
			strap = rng.Uniform() < p.OtherStrapFrac
		}
		bots[i] = NewChargeSim_Bot(p, mult, strap)
		bots[i].X = rng.Uniform_double_double(-lim, lim)
		bots[i].Y = rng.Uniform_double_double(-lim, lim)
		bots[i].Vmax = p.OtherMaxSpeed * rng.Uniform_double_double(0.7, 1.1)
		bots[i].Target(rng, lim)
	}
	matchS := p.MatchS()
	active := p.AutoS + p.TeleopS
	genPerM, genFactor := p.GenPerM(), Electrostatics_generationFactor(p.Rh, p.GenScalePct)
	gW, gIso := p.GWheel(), p.GIso()
	k := (p.Track + p.Base) / 2
	tileFactor := jrt.Math_exp(-10 * ChargeSim_DT / p.TileTau())
	tileD := p.TileDiffusion()
	perimFactor := jrt.Math_exp(-ChargeSim_DT * p.GPerimeter() / p.CPerim)
	metalFactor := 1.0
	if p.CMetal > 0 {
		metalFactor = jrt.Math_exp(-ChargeSim_DT * p.GMetal() / p.CMetal)
	}
	pWall, pIntake := p.WallHitsPerMatch/active*ChargeSim_DT, p.IntakesPerMatch/active*ChargeSim_DT
	pContact, pMetal := p.RobotContactsPerMatch/active*ChargeSim_DT, p.MetalContactsPerMatch/active*ChargeSim_DT
	wi, ci, ii, mi := int32(0), int32(0), int32(0), int32(0)
	steps := int32(jrt.Math_round(matchS / ChargeSim_DT))
	qInd := make([]float64, nBots)
	nextSeries := 0.0
	led := res.Ledger
	globalStart, external, drained, turnover := field.Total(), 0.0, 0.0, 0.0
	for s := range steps {
		t := float64(s) * ChargeSim_DT
		on := p.Enabled(t)
		for i := range nBots {
			b := bots[i]
			if i == 0 && ours != nil {
				r := min(int32(len(ours.X)-1), int32(jrt.Math_round(t/MatchDriver_REC_DT)))
				b.X = ours.X[r]
				b.Y = ours.Y[r]
				b.H = ours.H[r]
				b.Vf = ours.Vf[r]
				b.Vl = ours.Vl[r]
				b.W = ours.W[r]
				b.Slip = ours.Slip[r]
			} else {
				b.Drive(ChargeSim_DT, rng, lim, on)
			}
		}
		for i := range nBots {
			b := bots[i]
			isOurs := i == 0 && ours != nil
			roll, slide := math.Abs(b.Vf), p.SlideFactor*(math.Abs(b.Vl)+math.Abs(b.W)*k)
			var v2 float64
			if isOurs {
				v2 = b.Slip
			} else if on {
				v2 = p.OtherSlipMps
			}
			slip := p.SlipFactor * v2
			rate := roll + slide + slip
			if rate <= 0 {
				continue
			}
			dq := genPerM * b.GenMult * rate * ChargeSim_DT
			b.Charge.AddFrame(dq)
			turnover += math.Abs(dq)
			if isOurs {
				led.C[ChargeSim_Ledger_ROLL] += dq * roll / rate
				led.C[ChargeSim_Ledger_SLIDE] += dq * slide / rate
				led.C[ChargeSim_Ledger_SLIP] += dq * slip / rate
			}
			c, sn := jrt.Math_cos(b.H), jrt.Math_sin(b.H)
			for wx := int32(-1); wx <= 1; wx += 2 {
				for wy := int32(-1); wy <= 1; wy += 2 {
					ox, oy := float64(wx)*p.Base/2, float64(wy)*p.Track/2
					field.Tiles.Deposit(b.X+c*ox-sn*oy, b.Y+sn*ox+c*oy, -dq/4)
				}
			}
		}
		for i := range nBots {
			b := bots[i]
			qInd[i] = p.InducedFrac * field.Tiles.UnderFootprint(b.X, b.Y, b.H, p.Length, p.Width)
		}
		if ours != nil {
			for wi < ours.WallHits.Size() && ours.WallHits.Get(wi)[0] < t+ChargeSim_DT {
				e := ours.WallHits.Get(wi)
				wi++
				if rng.Uniform() < p.MetalFraction {
					x := ChargeSim_toPerimeter(bots[0], qInd[0], field, p)
					led.C[ChargeSim_Ledger_PERIMETER] -= x[2]
					turnover += math.Abs(x[2])
					ChargeSim_record(res, t, ChargeSim_K_PERIMETER, x, p, bots[0], qInd[0])
				} else {
					dq := p.WallHitC * genFactor * fmin(3, e[1])
					bots[0].Charge.AddFrame(dq)
					led.C[ChargeSim_Ledger_WALL] += dq
					external += dq
					turnover += math.Abs(dq)
				}
			}
			for ci < ours.RobotContacts.Size() && ours.RobotContacts.Get(ci)[0] < t+ChargeSim_DT {
				ci++
				j := 1 + jrt.D2I(rng.Uniform()*float64(nBots-1))
				x := ChargeSim_between(bots[0], qInd[0], bots[j], qInd[j])
				led.C[ChargeSim_Ledger_ROBOTS] -= x[2]
				turnover += math.Abs(x[2])
				ChargeSim_record(res, t, ChargeSim_K_ROBOT, x, p, bots[0], qInd[0])
				ChargeSim_internal(bots[j], qInd[j], p)
			}
			for ii < ours.Intakes.Size() && ours.Intakes.Get(ii).Unbox() < t+ChargeSim_DT {
				ii++
				dq := p.IntakeC * genFactor
				bots[0].Charge.AddFrame(dq)
				led.C[ChargeSim_Ledger_INTAKE] += dq
				external += dq
				turnover += math.Abs(dq)
			}
			for mi < ours.MetalContacts.Size() && ours.MetalContacts.Get(mi).Unbox() < t+ChargeSim_DT {
				mi++
				if p.CMetal > 0 {
					x := ChargeSim_toMetal(bots[0], qInd[0], field, p)
					led.C[ChargeSim_Ledger_METAL] -= x[2]
					turnover += math.Abs(x[2])
					ChargeSim_record(res, t, ChargeSim_K_METAL, x, p, bots[0], qInd[0])
				}
			}
		}
		if on {
			for i := either[int32](ours != nil, 1, 0); i < nBots; i++ {
				b := bots[i]
				if rng.Uniform() < pWall {
					if rng.Uniform() < p.MetalFraction {
						turnover += math.Abs(ChargeSim_toPerimeter(b, qInd[i], field, p)[2])
					} else {
						dq := p.WallHitC * genFactor * fmin(3, fmax(0.1, p.WallHitSpeed.Sample(rng)))
						b.Charge.AddFrame(dq)
						external += dq
						turnover += math.Abs(dq)
					}
					ChargeSim_internal(b, qInd[i], p)
				}
				if rng.Uniform() < pIntake {
					dq := p.IntakeC * genFactor
					b.Charge.AddFrame(dq)
					external += dq
					turnover += math.Abs(dq)
				}
				if p.CMetal > 0 && rng.Uniform() < pMetal {
					turnover += math.Abs(ChargeSim_toMetal(b, qInd[i], field, p)[2])
					ChargeSim_internal(b, qInd[i], p)
				}
				if rng.Uniform() < pContact {
					j := i
					for j == i || ours != nil && j == 0 {
						j = jrt.D2I(rng.Uniform() * float64(nBots))
					}
					turnover += math.Abs(ChargeSim_between(b, qInd[i], bots[j], qInd[j])[2])
					ChargeSim_internal(b, qInd[i], p)
					ChargeSim_internal(bots[j], qInd[j], p)
				}
			}
		}
		for i := range nBots {
			b := bots[i]
			v := b.Charge.VFrame(qInd[i])
			gC := 0.0
			if math.Abs(v) > p.CoronaV {
				gC = p.CFrame / p.CoronaBleedS * (math.Abs(v) - p.CoronaV) / math.Abs(v)
			}
			before := b.Charge.QFrame() + b.Charge.QElec()
			var gFE float64
			if b.Strap {
				gFE = 1 / p.StrapOhm
			} else {
				gFE = gIso
			}
			b.Charge.Step(ChargeSim_DT, qInd[i], gW+gC, gFE)
			lost := before - (b.Charge.QFrame() + b.Charge.QElec())
			drained += lost
			turnover += math.Abs(lost)
			if i == 0 && ours != nil {
				led.C[ChargeSim_Ledger_FLOOR] -= lost * gW / (gW + gC)
				led.C[ChargeSim_Ledger_AIR] -= lost * gC / (gW + gC)
			}
			if i == 0 && ours != nil {
				e := ChargeSim_internal(b, qInd[i], p)
				if e > 0 {
					res.InternalArcs++
					res.Events.Add(NewChargeSim_Event(t, ChargeSim_K_INTERNAL, p.InternalBreakdownV, e, e, p.InternalBreakdownV/p.SparkOhm))
				}
			} else {
				ChargeSim_internal(b, qInd[i], p)
			}
		}
		drained += field.QPerimeter*(1-perimFactor) + field.QMetal*(1-metalFactor)
		field.QPerimeter *= perimFactor
		field.QMetal *= metalFactor
		if s%10 == 9 {
			tb := field.Tiles.Total()
			field.Tiles.Decay(tileFactor)
			drained += tb - field.Tiles.Total()
			field.Tiles.Diffuse(tileD, 10*ChargeSim_DT, 2000)
		}
		o := bots[0]
		vf := o.Charge.VFrame(qInd[0])
		res.MaxAbsKv = fmax(res.MaxAbsKv, math.Abs(vf)/1000)
		if recordSeries && t >= nextSeries {
			res.Series.Add([]float64{t, vf / 1000, (o.Charge.VElec(qInd[0]) - vf) / 1000})
			nextSeries += 0.5
		}
	}
	res.PerimeterKvEnd = field.PerimeterV(p) / 1000
	res.TileUcEnd = field.Tiles.Total() * 1e6
	if ours != nil {
		led.QEnd = bots[0].Charge.QFrame() + bots[0].Charge.QElec()
	}
	robotsEnd := 0.0
	for _, b := range bots {
		robotsEnd += b.Charge.QFrame() + b.Charge.QElec()
	}
	res.GlobalResidualC = robotsEnd + field.Total() - globalStart - (external - drained)
	res.GlobalTurnoverC = turnover
	return res
}

func ChargeSim_toPerimeter(b *ChargeSim_Bot, qInd float64, f *ChargeSim_Field, p *ChargeSim_Params) []float64 {
	vf, vp := b.Charge.VFrame(qInd), f.QPerimeter/p.CPerim
	d := (vf - vp) / (b.Charge.FrameElastance() + 1/p.CPerim)
	b.Charge.AddFrame(-d)
	f.QPerimeter += d
	return []float64{vf - vp, 0.5 * d * (vf - vp), d}
}

func ChargeSim_toMetal(b *ChargeSim_Bot, qInd float64, f *ChargeSim_Field, p *ChargeSim_Params) []float64 {
	vf, vm := b.Charge.VFrame(qInd), f.QMetal/p.CMetal
	d := (vf - vm) / (b.Charge.FrameElastance() + 1/p.CMetal)
	b.Charge.AddFrame(-d)
	f.QMetal += d
	return []float64{vf - vm, 0.5 * d * (vf - vm), d}
}

func ChargeSim_between(a *ChargeSim_Bot, qa float64, b *ChargeSim_Bot, qb float64) []float64 {
	va, vb := a.Charge.VFrame(qa), b.Charge.VFrame(qb)
	d := (va - vb) / (a.Charge.FrameElastance() + b.Charge.FrameElastance())
	a.Charge.AddFrame(-d)
	b.Charge.AddFrame(d)
	return []float64{va - vb, 0.5 * d * (va - vb), d}
}

func ChargeSim_internal(b *ChargeSim_Bot, qInd float64, p *ChargeSim_Params) float64 {
	diff := b.Charge.VElec(qInd) - b.Charge.VFrame(qInd)
	if math.Abs(diff) <= p.InternalBreakdownV {
		return 0
	}
	return b.Charge.EqualizeInternal(qInd)
}

func ChargeSim_record(res *ChargeSim_MatchResult, t float64, kind int32, dvE []float64, p *ChargeSim_Params, b *ChargeSim_Bot, qInd float64) {
	e := math.Abs(dvE[1])
	if e > 1e-9 {
		res.Events.Add(NewChargeSim_Event(t, kind, dvE[0], e, p.Coupling*e, math.Abs(dvE[0])/p.SparkOhm))
	}
	ei := ChargeSim_internal(b, qInd, p)
	if ei > 0 {
		res.InternalArcs++
		res.Events.Add(NewChargeSim_Event(t, ChargeSim_K_INTERNAL, p.InternalBreakdownV, ei, ei, p.InternalBreakdownV/p.SparkOhm))
	}
}
