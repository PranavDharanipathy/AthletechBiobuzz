package sim

import "biobuzz/jrt"

func Electrostatics_generationFactor(rh, scalePct float64) float64 {
	return jrt.Math_exp(-(rh - 40) / fmax(1e-6, scalePct))
}

func Electrostatics_resistanceFactor(rh, decadesPer10Rh float64) float64 {
	return jrt.Math_pow(10, -(rh-40)/10.0*decadesPer10Rh)
}

func Electrostatics_robotCapacitance(lengthM, widthM, clearanceM, areaFraction, tileThicknessM, tilePermittivity float64) float64 {
	area := lengthM * widthM * areaFraction
	gap := clearanceM + tileThicknessM/tilePermittivity
	plate := Physics_EPSILON_0 * area / gap
	self := 0.6607 * 4 * jrt.Math_PI * Physics_EPSILON_0 * fmax(lengthM, widthM)
	return plate + self
}

func Electrostatics_inducedFraction(clearanceM, tileThicknessM, tilePermittivity float64) float64 {
	down := tileThicknessM / tilePermittivity
	return down / (down + clearanceM)
}

func Electrostatics_contactEnergy(c1, c2, dv float64) float64 {
	return 0.5 * c1 * c2 / (c1 + c2) * dv * dv
}
