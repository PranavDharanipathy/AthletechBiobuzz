package sim

import (
	"math"

	"biobuzz/jrt"
)

type OdometryErrorModel struct {
	P                                                    *OdometryErrorModel_Params
	Rng                                                  *Rng
	ScaleF, ScaleL, BiasRadPerS, GyroScale, LeakF, LeakL float64
	EstX_, EstY_, EstH                                   float64
	SinceFix                                             float64
}

func NewOdometryErrorModel(p *OdometryErrorModel_Params, rng *Rng, x, y, heading float64) *OdometryErrorModel {
	oem := &OdometryErrorModel{P: p, Rng: rng}
	oem.ScaleF = rng.Gaussian_double_double(0, OdometryErrorModel_nz(p.ScaleStd()))
	oem.ScaleL = rng.Gaussian_double_double(0, OdometryErrorModel_nz(p.ScaleStd()))
	oem.BiasRadPerS = jrt.Math_toRadians(rng.Gaussian_double_double(0, OdometryErrorModel_nz(p.GyroBiasStdDps())))
	oem.GyroScale = rng.Gaussian_double_double(0, OdometryErrorModel_nz(p.GyroScaleStd()))
	// a pod a little off square reads some of the other direction
	if p.PodLeakStd() > 0 {
		oem.LeakF = rng.Gaussian_double_double(0, p.PodLeakStd())
	} else {
		oem.LeakF = 0
	}
	if p.PodLeakStd() > 0 {
		oem.LeakL = rng.Gaussian_double_double(0, p.PodLeakStd())
	} else {
		oem.LeakL = 0
	}
	oem.EstX_ = x
	oem.EstY_ = y
	oem.EstH = heading
	return oem
}

type OdometryErrorModel_Params struct {
	ScaleStd_             float64
	SlipStdPerSqrtM_      float64
	GyroBiasStdDps_       float64
	GyroNoiseDegPerSqrtS_ float64
	GyroScaleStd_         float64
	VisionStdM_           float64
	VisionIntervalS_      float64
	PodLeakStd_           float64
}

func NewOdometryErrorModel_Params_double_double_double_double_double_double_double(scaleStd, slipStdPerSqrtM, gyroBiasStdDps, gyroNoiseDegPerSqrtS, gyroScaleStd, visionStdM, visionIntervalS float64) *OdometryErrorModel_Params {
	return NewOdometryErrorModel_Params_double_double_double_double_double_double_double_double(scaleStd, slipStdPerSqrtM, gyroBiasStdDps, gyroNoiseDegPerSqrtS, gyroScaleStd, visionStdM, visionIntervalS, 0)
}

func NewOdometryErrorModel_Params_double_double_double_double_double_double_double_double(scaleStd, slipStdPerSqrtM, gyroBiasStdDps, gyroNoiseDegPerSqrtS, gyroScaleStd, visionStdM, visionIntervalS, podLeakStd float64) *OdometryErrorModel_Params {
	return &OdometryErrorModel_Params{
		ScaleStd_:             scaleStd,
		SlipStdPerSqrtM_:      slipStdPerSqrtM,
		GyroBiasStdDps_:       gyroBiasStdDps,
		GyroNoiseDegPerSqrtS_: gyroNoiseDegPerSqrtS,
		GyroScaleStd_:         gyroScaleStd,
		VisionStdM_:           visionStdM,
		VisionIntervalS_:      visionIntervalS,
		PodLeakStd_:           podLeakStd,
	}
}

func (p *OdometryErrorModel_Params) ScaleStd() float64 { return p.ScaleStd_ }

func (p *OdometryErrorModel_Params) SlipStdPerSqrtM() float64 { return p.SlipStdPerSqrtM_ }

func (p *OdometryErrorModel_Params) GyroBiasStdDps() float64 { return p.GyroBiasStdDps_ }

func (p *OdometryErrorModel_Params) GyroNoiseDegPerSqrtS() float64 { return p.GyroNoiseDegPerSqrtS_ }

func (p *OdometryErrorModel_Params) GyroScaleStd() float64 { return p.GyroScaleStd_ }

func (p *OdometryErrorModel_Params) VisionStdM() float64 { return p.VisionStdM_ }

func (p *OdometryErrorModel_Params) VisionIntervalS() float64 { return p.VisionIntervalS_ }

func (p *OdometryErrorModel_Params) PodLeakStd() float64 { return p.PodLeakStd_ }

func (p *OdometryErrorModel_Params) Equals(other any) bool {
	if p == other {
		return true
	}
	o, ok := other.(*OdometryErrorModel_Params)
	if !ok {
		return false
	}
	return jrt.Double_compare(p.ScaleStd_, o.ScaleStd_) == 0 && jrt.Double_compare(p.SlipStdPerSqrtM_, o.SlipStdPerSqrtM_) == 0 && jrt.Double_compare(p.GyroBiasStdDps_, o.GyroBiasStdDps_) == 0 && jrt.Double_compare(p.GyroNoiseDegPerSqrtS_, o.GyroNoiseDegPerSqrtS_) == 0 && jrt.Double_compare(p.GyroScaleStd_, o.GyroScaleStd_) == 0 && jrt.Double_compare(p.VisionStdM_, o.VisionStdM_) == 0 && jrt.Double_compare(p.VisionIntervalS_, o.VisionIntervalS_) == 0 && jrt.Double_compare(p.PodLeakStd_, o.PodLeakStd_) == 0
}

func (p *OdometryErrorModel_Params) HashCode() int32 {
	return jrt.Objects_hash(p.ScaleStd_, p.SlipStdPerSqrtM_, p.GyroBiasStdDps_, p.GyroNoiseDegPerSqrtS_, p.GyroScaleStd_, p.VisionStdM_, p.VisionIntervalS_, p.PodLeakStd_)
}

func (p *OdometryErrorModel_Params) ToString() string {
	return "Params[scaleStd=" + jrt.Str_double(p.ScaleStd_) + ", slipStdPerSqrtM=" + jrt.Str_double(p.SlipStdPerSqrtM_) + ", gyroBiasStdDps=" + jrt.Str_double(p.GyroBiasStdDps_) + ", gyroNoiseDegPerSqrtS=" + jrt.Str_double(p.GyroNoiseDegPerSqrtS_) + ", gyroScaleStd=" + jrt.Str_double(p.GyroScaleStd_) + ", visionStdM=" + jrt.Str_double(p.VisionStdM_) + ", visionIntervalS=" + jrt.Str_double(p.VisionIntervalS_) + ", podLeakStd=" + jrt.Str_double(p.PodLeakStd_) + "]"
}

func OdometryErrorModel_nz(v float64) float64 {
	return either(v != v, 0, v)
}

func (oem *OdometryErrorModel) Step(dForward, dLeft, dYaw, dt, trueX, trueY, trueH float64) {
	yaw := dYaw*(1+oem.GyroScale) + oem.BiasRadPerS*dt + jrt.Math_toRadians(OdometryErrorModel_nz(oem.P.GyroNoiseDegPerSqrtS()))*math.Sqrt(dt)*oem.Rng.Gaussian()
	f := dForward*(1+oem.ScaleF) + OdometryErrorModel_nz(oem.P.SlipStdPerSqrtM())*math.Sqrt(math.Abs(dForward))*oem.Rng.Gaussian() + oem.LeakL*dLeft
	l := dLeft*(1+oem.ScaleL) + OdometryErrorModel_nz(oem.P.SlipStdPerSqrtM())*math.Sqrt(math.Abs(dLeft))*oem.Rng.Gaussian() + oem.LeakF*dForward
	mid := oem.EstH + yaw/2
	oem.EstX_ += f*jrt.Math_cos(mid) - l*jrt.Math_sin(mid)
	oem.EstY_ += f*jrt.Math_sin(mid) + l*jrt.Math_cos(mid)
	oem.EstH += yaw
	oem.SinceFix += dt
	if oem.P.VisionIntervalS() > 0 && !jrt.Double_isNaN(oem.P.VisionStdM()) && oem.SinceFix >= oem.P.VisionIntervalS() {
		oem.EstX_ = trueX + oem.Rng.Gaussian_double_double(0, oem.P.VisionStdM())
		oem.EstY_ = trueY + oem.Rng.Gaussian_double_double(0, oem.P.VisionStdM())
		oem.EstH = trueH
		oem.SinceFix = 0
	}
}

func (oem *OdometryErrorModel) EstX() float64 { return oem.EstX_ }

func (oem *OdometryErrorModel) EstY() float64 { return oem.EstY_ }

func (oem *OdometryErrorModel) EstHeading() float64 { return oem.EstH }
