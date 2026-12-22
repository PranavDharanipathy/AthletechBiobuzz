package org.athletech.sim.scenarios;

import org.athletech.sim.config.MeasuredPlant;
import org.athletech.sim.robot.CrServoTurret;

//sudoxE's turret, numbers in Sim/data/sudoxe_plant.properties. Gain, friction and first count from the newest full Turret Autotuner (2028-06-12 04:46): 6768 ticks/s per V
//(151.1 deg/s at its 44.8 ticks/deg; 06-10 20:58 measured 5587), kinetic 0.94 V, breakaway ramps 0.99/0.95/0.84/0.93 V, first count
//0.094-0.133 s (median 0.113). Top speed, acceleration, coast and dead time fitted 2026-12-12 (TurretPlantFit, robot coupling -1)
//from 53 still-start windows of the 05:27 WIPTest on that turret: replay rms 8.94 -> 5.31 deg (the 06-10 fit, 339 / 1785 / 1763 /
//0.024 s, was the slower turret). Not TurretConstants: the controller's belief can be wrong
final class TurretPlants {

    private TurretPlants() {}

    static final double TIME_CONSTANT = MeasuredPlant.get("turret.timeConstant"), DEAD_TIME = MeasuredPlant.get("turret.deadTime"), START_DELAY = MeasuredPlant.get("turret.startDelay");
    //the servos ignore commands this long after an OpMode starts
    static final double SERVO_WAKE = TurretScenario.SERVO_WAKE;
    //measured in encoder ticks, written in degrees at the ticks/deg of the time (44.4444): a later calibration (43.48, 2026-12-12)
    //changes what a degree is, not how many ticks/s a volt gives. Scaling by today's constant made the Sim turret 2% slower in ticks
    static final double FIT_TICKS_PER_DEGREE = MeasuredPlant.get("turret.ticksPerDegree");
    static final double MAX_SPEED = MeasuredPlant.get("turret.maxSpeed") * FIT_TICKS_PER_DEGREE, MAX_ACCELERATION = MeasuredPlant.get("turret.maxAccel") * FIT_TICKS_PER_DEGREE, COAST_DECELERATION = MeasuredPlant.get("turret.coastDecel") * FIT_TICKS_PER_DEGREE;
    //in ticks as measured (Turret Autotuner 20280612-044637 `gain`)
    static final double GAIN = MeasuredPlant.get("turret.gain"), KINETIC = MeasuredPlant.get("turret.kinetic"), BREAKAWAY = MeasuredPlant.get("turret.breakaway");

    static CrServoTurret.Params params(double gainScale, double frictionScale) {
        return params(gainScale, frictionScale, frictionScale);
    }

    static CrServoTurret.Params params(double gainScale, double kineticScale, double breakawayScale) {

        CrServoTurret.Params p = new CrServoTurret.Params(GAIN * gainScale, TIME_CONSTANT, DEAD_TIME, KINETIC * kineticScale, BREAKAWAY * breakawayScale, 0.44 * FIT_TICKS_PER_DEGREE, MAX_SPEED, MAX_ACCELERATION);
        p.startDelay = START_DELAY;
        p.coastDecel = COAST_DECELERATION;
        p.neutralDecel = COAST_DECELERATION;
        return p;
    }

    static CrServoTurret measured(long seed) {
        return new CrServoTurret(params(1, 1), seed);
    }
}
