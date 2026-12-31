package sim

import "biobuzz/jrt"

const (
	Physics_G             float64 = 9.80665
	Physics_AIR_DENSITY   float64 = 1.204
	Physics_EPSILON_0     float64 = 8.8541878128e-12
	Physics_PASCHEN_MIN_V float64 = 327
)

const (
	Physics_INCH        float64 = 0.0254
	Physics_KG_CM_TO_NM float64 = 0.0980665
	Physics_OZ_IN_TO_NM float64 = 0.00706155
)

func Physics_rpmToRadPerSec(rpm float64) float64 {
	return rpm * 2 * jrt.Math_PI / 60.0
}

func Physics_radPerSecToRpm(w float64) float64 {
	return w * 60.0 / (2 * jrt.Math_PI)
}

func Physics_deg(rad float64) float64 {
	return jrt.Math_toDegrees(rad)
}

func Physics_rad(deg float64) float64 {
	return jrt.Math_toRadians(deg)
}

func Physics_wrap(rad float64) float64 {
	a := jrt.Math_IEEEremainder(rad, 2*jrt.Math_PI)
	return either(a <= -jrt.Math_PI, a+2*jrt.Math_PI, a)
}
