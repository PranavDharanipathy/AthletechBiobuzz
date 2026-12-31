package sim

import (
	"math"

	"biobuzz/jrt"
)

type ShotPredictor_Errors struct {
	Rpm_           *Distribution
	HoodDeg_       *Distribution
	ExitSpeedFrac_ *Distribution
	ExitAngleDeg_  *Distribution
	AimDeg_        *Distribution
	PoseAxisM_     *Distribution
	HeadingDeg_    *Distribution
	LoopRpm_       *Distribution
}

func NewShotPredictor_Errors_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution(rpm, hoodDeg, exitSpeedFrac, exitAngleDeg, aimDeg, poseAxisM, headingDeg *Distribution) *ShotPredictor_Errors {
	return NewShotPredictor_Errors_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution(rpm, hoodDeg, exitSpeedFrac, exitAngleDeg, aimDeg, poseAxisM, headingDeg, Distribution_none("loop rpm", "rpm"))
}

func NewShotPredictor_Errors_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution_Distribution(rpm, hoodDeg, exitSpeedFrac, exitAngleDeg, aimDeg, poseAxisM, headingDeg, loopRpm *Distribution) *ShotPredictor_Errors {
	return &ShotPredictor_Errors{
		Rpm_:           rpm,
		HoodDeg_:       hoodDeg,
		ExitSpeedFrac_: exitSpeedFrac,
		ExitAngleDeg_:  exitAngleDeg,
		AimDeg_:        aimDeg,
		PoseAxisM_:     poseAxisM,
		HeadingDeg_:    headingDeg,
		LoopRpm_:       loopRpm,
	}
}

func (e *ShotPredictor_Errors) Rpm() *Distribution { return e.Rpm_ }

func (e *ShotPredictor_Errors) HoodDeg() *Distribution { return e.HoodDeg_ }

func (e *ShotPredictor_Errors) ExitSpeedFrac() *Distribution { return e.ExitSpeedFrac_ }

func (e *ShotPredictor_Errors) ExitAngleDeg() *Distribution { return e.ExitAngleDeg_ }

func (e *ShotPredictor_Errors) AimDeg() *Distribution { return e.AimDeg_ }

func (e *ShotPredictor_Errors) PoseAxisM() *Distribution { return e.PoseAxisM_ }

func (e *ShotPredictor_Errors) HeadingDeg() *Distribution { return e.HeadingDeg_ }

func (e *ShotPredictor_Errors) LoopRpm() *Distribution { return e.LoopRpm_ }

func (e *ShotPredictor_Errors) Equals(other any) bool {
	if e == other {
		return true
	}
	o, ok := other.(*ShotPredictor_Errors)
	if !ok {
		return false
	}
	return jrt.Objects_equals(e.Rpm_, o.Rpm_) && jrt.Objects_equals(e.HoodDeg_, o.HoodDeg_) && jrt.Objects_equals(e.ExitSpeedFrac_, o.ExitSpeedFrac_) && jrt.Objects_equals(e.ExitAngleDeg_, o.ExitAngleDeg_) && jrt.Objects_equals(e.AimDeg_, o.AimDeg_) && jrt.Objects_equals(e.PoseAxisM_, o.PoseAxisM_) && jrt.Objects_equals(e.HeadingDeg_, o.HeadingDeg_) && jrt.Objects_equals(e.LoopRpm_, o.LoopRpm_)
}

func (e *ShotPredictor_Errors) HashCode() int32 {
	return jrt.Objects_hash(e.Rpm_, e.HoodDeg_, e.ExitSpeedFrac_, e.ExitAngleDeg_, e.AimDeg_, e.PoseAxisM_, e.HeadingDeg_, e.LoopRpm_)
}

func (e *ShotPredictor_Errors) ToString() string {
	return "Errors[rpm=" + jrt.Str_Object(e.Rpm_) + ", hoodDeg=" + jrt.Str_Object(e.HoodDeg_) + ", exitSpeedFrac=" + jrt.Str_Object(e.ExitSpeedFrac_) + ", exitAngleDeg=" + jrt.Str_Object(e.ExitAngleDeg_) + ", aimDeg=" + jrt.Str_Object(e.AimDeg_) + ", poseAxisM=" + jrt.Str_Object(e.PoseAxisM_) + ", headingDeg=" + jrt.Str_Object(e.HeadingDeg_) + ", loopRpm=" + jrt.Str_Object(e.LoopRpm_) + "]"
}

func (e *ShotPredictor_Errors) AngleSigmaDeg() float64 {
	return jrt.Math_hypot(ShotPredictor_Errors_sd(e.HoodDeg_), ShotPredictor_Errors_sd(e.ExitAngleDeg_))
}

func (e *ShotPredictor_Errors) SpeedSigma(launcher *Launcher, ball string) func(float64) float64 {
	return func(v float64) float64 {
		rpm := launcher.RpmForExitSpeed(ball, v)
		rpmFrac := 0.0
		if rpm > 0 && jrt.Double_isFinite(rpm) {
			rpmFrac = jrt.Math_hypot(ShotPredictor_Errors_sd(e.Rpm_), ShotPredictor_Errors_sd(e.LoopRpm_)) / rpm
		}
		return v * jrt.Math_hypot(ShotPredictor_Errors_sd(e.ExitSpeedFrac_), rpmFrac)
	}
}

func ShotPredictor_Errors_sd(d *Distribution) float64 {
	switch d.Kind() {
	case Distribution_Kind_NONE, Distribution_Kind_CONSTANT:
		return 0
	case Distribution_Kind_UNIFORM:
		if jrt.Double_isFinite(d.Min()) && jrt.Double_isFinite(d.Max()) {
			return (d.Max() - d.Min()) / jrt.Math_sqrt(12)
		}
	case Distribution_Kind_TRIANGULAR:
		if jrt.Double_isFinite(d.Min()) && jrt.Double_isFinite(d.Max()) {
			a := d.Min()
			b := d.Max()
			var c float64
			if jrt.Double_isFinite(d.Mode()) {
				c = d.Mode()
			} else if jrt.Double_isFinite(d.Mean()) {
				c = d.Mean()
			} else {
				c = (a + b) / 2
			}
			return math.Sqrt(fmax(0, (a*a+b*b+c*c-a*b-a*c-b*c)/18))
		}
	case Distribution_Kind_EMPIRICAL:
		if len(d.Samples()) > 1 {
			return Stats_std(d.Samples())
		}
	default:
	}
	if jrt.Double_isFinite(d.Std()) {
		return math.Abs(d.Std())
	}
	return 0
}

type ShotPredictor_Prediction struct {
	Probability_ float64
	StdErr_      float64
	Low95_       float64
	High95_      float64
	Trials_      int32
	Outcomes_    *jrt.Map[*Projectile_Outcome, jrt.Integer]
}

func NewShotPredictor_Prediction(probability, stdErr, low95, high95 float64, trials int32, outcomes *jrt.Map[*Projectile_Outcome, jrt.Integer]) *ShotPredictor_Prediction {
	return &ShotPredictor_Prediction{Probability_: probability, StdErr_: stdErr, Low95_: low95, High95_: high95, Trials_: trials, Outcomes_: outcomes}
}

func (p *ShotPredictor_Prediction) Probability() float64 { return p.Probability_ }

func (p *ShotPredictor_Prediction) StdErr() float64 { return p.StdErr_ }

func (p *ShotPredictor_Prediction) Low95() float64 { return p.Low95_ }

func (p *ShotPredictor_Prediction) High95() float64 { return p.High95_ }

func (p *ShotPredictor_Prediction) Trials() int32 { return p.Trials_ }

func (p *ShotPredictor_Prediction) Outcomes() *jrt.Map[*Projectile_Outcome, jrt.Integer] {
	return p.Outcomes_
}

func (p *ShotPredictor_Prediction) Equals(other any) bool {
	if p == other {
		return true
	}
	o, ok := other.(*ShotPredictor_Prediction)
	if !ok {
		return false
	}
	return jrt.Double_compare(p.Probability_, o.Probability_) == 0 && jrt.Double_compare(p.StdErr_, o.StdErr_) == 0 && jrt.Double_compare(p.Low95_, o.Low95_) == 0 && jrt.Double_compare(p.High95_, o.High95_) == 0 && p.Trials_ == o.Trials_ && jrt.Objects_equals(p.Outcomes_, o.Outcomes_)
}

func (p *ShotPredictor_Prediction) HashCode() int32 {
	return jrt.Objects_hash(p.Probability_, p.StdErr_, p.Low95_, p.High95_, p.Trials_, p.Outcomes_)
}

func (p *ShotPredictor_Prediction) ToString() string {
	return "Prediction[probability=" + jrt.Str_double(p.Probability_) + ", stdErr=" + jrt.Str_double(p.StdErr_) + ", low95=" + jrt.Str_double(p.Low95_) + ", high95=" + jrt.Str_double(p.High95_) + ", trials=" + jrt.Str_int(p.Trials_) + ", outcomes=" + jrt.Str_Object(p.Outcomes_) + "]"
}

func ShotPredictor_predict(launcher *Launcher, ball string, target *Aperture, aim *AimSolver_Solution, bearingRad, rpmBeforeShot float64, e *ShotPredictor_Errors, trials int32, rng *Rng) *ShotPredictor_Prediction {
	outcomes := jrt.NewEnumMap[*Projectile_Outcome, jrt.Integer](Projectile_Outcome_javaClass)
	if !aim.Reachable() {
		outcomes.Put(Projectile_Outcome_SHORT, jrt.Integer_valueOf(trials))
		return NewShotPredictor_Prediction(0, 0, 0, Stats_wilson(0, int64(trials))[1], trials, outcomes)
	}
	lp := launcher.Params()
	b := lp.Ball(ball).Ball()
	believed := AimSolver_spot(lp, target, aim.DistanceM(), bearingRad)
	baseRpm := rpmBeforeShot
	if rpmBeforeShot != rpmBeforeShot {
		baseRpm = aim.Rpm()
	}
	var made int32
	for range trials {
		dx := e.PoseAxisM().Sample(rng)
		dy := e.PoseAxisM().Sample(rng)
		launch := believed.LaunchPoint().Plus(NewVec3(dx, dy, 0))
		rpm := baseRpm + e.Rpm().Sample(rng) + e.LoopRpm().Sample(rng)
		speed := launcher.ExitSpeed(ball, rpm) * (1 + e.ExitSpeedFrac().Sample(rng))
		hood := fmax(lp.HoodMinDeg(), fmin(lp.HoodMaxDeg(), aim.HoodDeg()+e.HoodDeg().Sample(rng)))
		elev := Physics_rad(hood + e.ExitAngleDeg().Sample(rng))
		yaw := believed.YawToTarget() + Physics_rad(e.AimDeg().Sample(rng)+e.HeadingDeg().Sample(rng))
		r := Projectile_fly_Ball_Vec3_Vec3_Aperture(b, launch, Launcher_launchVelocity(yaw, elev, speed, Vec2_ZERO), target)
		jrt.Map_merge(outcomes, r.Outcome(), jrt.Integer_valueOf(1), func(x jrt.Integer, y jrt.Integer) jrt.Integer {
			return jrt.Integer_valueOf(jrt.Integer_sum(x.Unbox(), y.Unbox()))
		})
		if r.Made() {
			made++
		}
	}
	ci := Stats_wilson(int64(made), int64(trials))
	return NewShotPredictor_Prediction(float64(made)/float64(trials), Stats_proportionStd(int64(made), int64(trials)), ci[0], ci[1], trials, outcomes)
}

var Projectile_Outcome_javaClass = jrt.NewClass("org.athletech.sim.physics.Projectile$Outcome", nil)
