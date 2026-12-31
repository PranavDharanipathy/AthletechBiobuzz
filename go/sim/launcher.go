package sim

import "biobuzz/jrt"

type Launcher struct {
	P *Launcher_Params
}

func NewLauncher(p *Launcher_Params) *Launcher { return &Launcher{P: p} }

type Launcher_BallFit struct {
	Ball_             *Projectile_Ball
	ExitSpeedRatio_   float64
	EnergyLossFactor_ float64
}

func NewLauncher_BallFit(ball *Projectile_Ball, exitSpeedRatio, energyLossFactor float64) *Launcher_BallFit {
	return &Launcher_BallFit{Ball_: ball, ExitSpeedRatio_: exitSpeedRatio, EnergyLossFactor_: energyLossFactor}
}

func (b *Launcher_BallFit) Ball() *Projectile_Ball { return b.Ball_ }

func (b *Launcher_BallFit) ExitSpeedRatio() float64 { return b.ExitSpeedRatio_ }

func (b *Launcher_BallFit) EnergyLossFactor() float64 { return b.EnergyLossFactor_ }

func (b *Launcher_BallFit) Equals(other any) bool {
	if b == other {
		return true
	}
	o, ok := other.(*Launcher_BallFit)
	if !ok {
		return false
	}
	return jrt.Objects_equals(b.Ball_, o.Ball_) && jrt.Double_compare(b.ExitSpeedRatio_, o.ExitSpeedRatio_) == 0 && jrt.Double_compare(b.EnergyLossFactor_, o.EnergyLossFactor_) == 0
}

func (b *Launcher_BallFit) HashCode() int32 {
	return jrt.Objects_hash(b.Ball_, b.ExitSpeedRatio_, b.EnergyLossFactor_)
}

func (b *Launcher_BallFit) ToString() string {
	return "BallFit[ball=" + jrt.Str_Object(b.Ball_) + ", exitSpeedRatio=" + jrt.Str_double(b.ExitSpeedRatio_) + ", energyLossFactor=" + jrt.Str_double(b.EnergyLossFactor_) + "]"
}

type Launcher_Params struct {
	Flywheel_          *Flywheel_Params
	ExitHeightM_       float64
	OffsetForwardM_    float64
	OffsetLeftM_       float64
	HoodMinDeg_        float64
	HoodMaxDeg_        float64
	MaxRpm_            float64
	ReadyToleranceRpm_ float64
	FeedIntervalS_     float64
	WaitForReady_      bool
	HasTurret_         bool
	Balls_             *jrt.Map[string, *Launcher_BallFit]
}

func NewLauncher_Params(flywheel *Flywheel_Params, exitHeightM, offsetForwardM, offsetLeftM, hoodMinDeg, hoodMaxDeg, maxRpm, readyToleranceRpm, feedIntervalS float64, waitForReady, hasTurret bool, balls *jrt.Map[string, *Launcher_BallFit]) *Launcher_Params {
	return &Launcher_Params{
		Flywheel_:          flywheel,
		ExitHeightM_:       exitHeightM,
		OffsetForwardM_:    offsetForwardM,
		OffsetLeftM_:       offsetLeftM,
		HoodMinDeg_:        hoodMinDeg,
		HoodMaxDeg_:        hoodMaxDeg,
		MaxRpm_:            maxRpm,
		ReadyToleranceRpm_: readyToleranceRpm,
		FeedIntervalS_:     feedIntervalS,
		WaitForReady_:      waitForReady,
		HasTurret_:         hasTurret,
		Balls_:             balls,
	}
}

func (p *Launcher_Params) Flywheel() *Flywheel_Params { return p.Flywheel_ }

func (p *Launcher_Params) ExitHeightM() float64 { return p.ExitHeightM_ }

func (p *Launcher_Params) OffsetForwardM() float64 { return p.OffsetForwardM_ }

func (p *Launcher_Params) OffsetLeftM() float64 { return p.OffsetLeftM_ }

func (p *Launcher_Params) HoodMinDeg() float64 { return p.HoodMinDeg_ }

func (p *Launcher_Params) HoodMaxDeg() float64 { return p.HoodMaxDeg_ }

func (p *Launcher_Params) MaxRpm() float64 { return p.MaxRpm_ }

func (p *Launcher_Params) ReadyToleranceRpm() float64 { return p.ReadyToleranceRpm_ }

func (p *Launcher_Params) FeedIntervalS() float64 { return p.FeedIntervalS_ }

func (p *Launcher_Params) WaitForReady() bool { return p.WaitForReady_ }

func (p *Launcher_Params) HasTurret() bool { return p.HasTurret_ }

func (p *Launcher_Params) Balls() *jrt.Map[string, *Launcher_BallFit] { return p.Balls_ }

func (p *Launcher_Params) Equals(other any) bool {
	if p == other {
		return true
	}
	o, ok := other.(*Launcher_Params)
	if !ok {
		return false
	}
	return jrt.Objects_equals(p.Flywheel_, o.Flywheel_) && jrt.Double_compare(p.ExitHeightM_, o.ExitHeightM_) == 0 && jrt.Double_compare(p.OffsetForwardM_, o.OffsetForwardM_) == 0 && jrt.Double_compare(p.OffsetLeftM_, o.OffsetLeftM_) == 0 && jrt.Double_compare(p.HoodMinDeg_, o.HoodMinDeg_) == 0 && jrt.Double_compare(p.HoodMaxDeg_, o.HoodMaxDeg_) == 0 && jrt.Double_compare(p.MaxRpm_, o.MaxRpm_) == 0 && jrt.Double_compare(p.ReadyToleranceRpm_, o.ReadyToleranceRpm_) == 0 && jrt.Double_compare(p.FeedIntervalS_, o.FeedIntervalS_) == 0 && p.WaitForReady_ == o.WaitForReady_ && p.HasTurret_ == o.HasTurret_ && jrt.Objects_equals(p.Balls_, o.Balls_)
}

func (p *Launcher_Params) HashCode() int32 {
	return jrt.Objects_hash(p.Flywheel_, p.ExitHeightM_, p.OffsetForwardM_, p.OffsetLeftM_, p.HoodMinDeg_, p.HoodMaxDeg_, p.MaxRpm_, p.ReadyToleranceRpm_, p.FeedIntervalS_, p.WaitForReady_, p.HasTurret_, p.Balls_)
}

func (p *Launcher_Params) ToString() string {
	return "Params[flywheel=" + jrt.Str_Object(p.Flywheel_) + ", exitHeightM=" + jrt.Str_double(p.ExitHeightM_) + ", offsetForwardM=" + jrt.Str_double(p.OffsetForwardM_) + ", offsetLeftM=" + jrt.Str_double(p.OffsetLeftM_) + ", hoodMinDeg=" + jrt.Str_double(p.HoodMinDeg_) + ", hoodMaxDeg=" + jrt.Str_double(p.HoodMaxDeg_) + ", maxRpm=" + jrt.Str_double(p.MaxRpm_) + ", readyToleranceRpm=" + jrt.Str_double(p.ReadyToleranceRpm_) + ", feedIntervalS=" + jrt.Str_double(p.FeedIntervalS_) + ", waitForReady=" + jrt.Str_boolean(p.WaitForReady_) + ", hasTurret=" + jrt.Str_boolean(p.HasTurret_) + ", balls=" + jrt.Str_Object(p.Balls_) + "]"
}

func (p *Launcher_Params) Ball(name string) *Launcher_BallFit {
	b := p.Balls_.Get(name)
	if b == nil {
		panic(jrt.NewIllegalArgumentException("no launcher data for ball type '" + jrt.Str(name) + "'"))
	}
	return b
}

func (l *Launcher) Params() *Launcher_Params { return l.P }

func (l *Launcher) NewFlywheel() *Flywheel {
	return NewFlywheel(l.P.Flywheel())
}

func (l *Launcher) ExitSpeed(ball string, rpm float64) float64 {
	b := l.P.Ball(ball)
	return Flywheel_shotFrom(Physics_rpmToRadPerSec(rpm), l.P.Flywheel().RadiusM(), l.P.Flywheel().MoiKgm2(), b.Ball().MassKg(), b.ExitSpeedRatio(), b.EnergyLossFactor()).ExitSpeed()
}

func (l *Launcher) RpmForExitSpeed(ball string, v float64) float64 {
	hi := fmax(l.P.MaxRpm(), 1)
	if l.ExitSpeed(ball, hi) < v {
		return jrt.Double_NaN
	}
	lo := 0.0
	for range 60 {
		mid := 0.5 * (lo + hi)
		if l.ExitSpeed(ball, mid) < v {
			lo = mid
		} else {
			hi = mid
		}
	}
	return 0.5 * (lo + hi)
}

func (l *Launcher) MaxExitSpeed(ball string) float64 {
	return l.ExitSpeed(ball, l.P.MaxRpm())
}

func (l *Launcher) LaunchPoint(x, y, headingRad float64) *Vec3 {
	off := NewVec2(l.P.OffsetForwardM(), l.P.OffsetLeftM()).Rotate(headingRad)
	return NewVec3(x+off.X(), y+off.Y(), l.P.ExitHeightM())
}

func Launcher_launchVelocity(yawRad, elevationRad, speed float64, robotVelocity *Vec2) *Vec3 {
	horiz := speed * jrt.Math_cos(elevationRad)
	return NewVec3(horiz*jrt.Math_cos(yawRad)+robotVelocity.X(), horiz*jrt.Math_sin(yawRad)+robotVelocity.Y(), speed*jrt.Math_sin(elevationRad))
}
