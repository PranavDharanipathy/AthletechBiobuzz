package simtest

import (
	"biobuzz/sim"
	"biobuzz/sim/simcode"
)

// sudoxE's turret, numbers in Sim/data/sudoxe_plant.properties. Gain, friction and first count from the newest full Turret Autotuner (2028-06-12 04:46): 6768 ticks/s per V
// (151.1 deg/s at its 44.8 ticks/deg; 06-10 20:58 measured 5587), kinetic 0.94 V, breakaway ramps 0.99/0.95/0.84/0.93 V, first count
// 0.094-0.133 s (median 0.113). Top speed, acceleration, coast and dead time fitted 2026-12-12 (TurretPlantFit, robot coupling -1)
// from 53 still-start windows of the 05:27 WIPTest on that turret: replay rms 8.94 -> 5.31 deg (the 06-10 fit, 339 / 1785 / 1763 /
// 0.024 s, was the slower turret). Not TurretConstants: the controller's belief can be wrong

var (
	TurretPlants_TIME_CONSTANT = sim.MeasuredPlant_get("turret.timeConstant")
	TurretPlants_DEAD_TIME     = sim.MeasuredPlant_get("turret.deadTime")
	TurretPlants_START_DELAY   = sim.MeasuredPlant_get("turret.startDelay")
)

// the servos ignore commands this long after an OpMode starts
const TurretPlants_SERVO_WAKE float64 = simcode.TurretScenario_SERVO_WAKE

var (
	// measured in encoder ticks, written in degrees at the ticks/deg of the time (44.4444): a later calibration (43.48, 2026-12-12)
	// changes what a degree is, not how many ticks/s a volt gives. Scaling by today's constant made the Sim turret 2% slower in ticks
	TurretPlants_FIT_TICKS_PER_DEGREE = sim.MeasuredPlant_get("turret.ticksPerDegree")
	TurretPlants_MAX_SPEED            = sim.MeasuredPlant_get("turret.maxSpeed") * TurretPlants_FIT_TICKS_PER_DEGREE
	TurretPlants_MAX_ACCELERATION     = sim.MeasuredPlant_get("turret.maxAccel") * TurretPlants_FIT_TICKS_PER_DEGREE
	TurretPlants_COAST_DECELERATION   = sim.MeasuredPlant_get("turret.coastDecel") * TurretPlants_FIT_TICKS_PER_DEGREE
	// in ticks as measured (Turret Autotuner 20280612-044637 `gain`)
	TurretPlants_GAIN      = sim.MeasuredPlant_get("turret.gain")
	TurretPlants_KINETIC   = sim.MeasuredPlant_get("turret.kinetic")
	TurretPlants_BREAKAWAY = sim.MeasuredPlant_get("turret.breakaway")
)

func TurretPlants_params_double_double(gainScale, frictionScale float64) *sim.CrServoTurret_Params {
	return TurretPlants_params_double_double_double(gainScale, frictionScale, frictionScale)
}

func TurretPlants_params_double_double_double(gainScale, kineticScale, breakawayScale float64) *sim.CrServoTurret_Params {
	p := sim.NewCrServoTurret_Params_double_double_double_double_double_double_double_double(TurretPlants_GAIN*gainScale, TurretPlants_TIME_CONSTANT, TurretPlants_DEAD_TIME, TurretPlants_KINETIC*kineticScale, TurretPlants_BREAKAWAY*breakawayScale, 0.44*TurretPlants_FIT_TICKS_PER_DEGREE, TurretPlants_MAX_SPEED, TurretPlants_MAX_ACCELERATION)
	p.StartDelay = TurretPlants_START_DELAY
	p.Bends()
	p.CoastDecel = TurretPlants_COAST_DECELERATION
	p.NeutralDecel = TurretPlants_COAST_DECELERATION
	return p
}

func TurretPlants_measured(seed int64) *sim.CrServoTurret {
	return sim.NewCrServoTurret(TurretPlants_params_double_double(1, 1), seed)
}
