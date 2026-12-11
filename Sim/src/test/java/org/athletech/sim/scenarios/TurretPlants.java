package org.athletech.sim.scenarios;

import org.athletech.sim.robot.CrServoTurret;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;

//sudoxE's turret, from its first full Turret Autotuner (2028-06-10 20:58): 125.7 deg/s per V, kinetic 0.89 V, breakaway ramps
//1.12/0.87/0.90/0.88 V, first count 0.099 s after a push. Top speed, acceleration, coast and dead time fitted 2026-12-11
//(TurretPlantFit) from 174 still-start windows of sudoxE WIPTests 23:00/23:25/23:45: replay rms 7.54 -> 5.48 deg. Before that
//they were the old robot's (384 deg/s, 1735, coast 1050, 0.036 s). Not TurretConstants: the controller's belief can be wrong
final class TurretPlants {

    private TurretPlants() {}

    static final double TIME_CONSTANT = 0.046, DEAD_TIME = 0.024, START_DELAY = 0.099;
    //the servos ignore commands this long after an OpMode starts
    static final double SERVO_WAKE = TurretScenario.SERVO_WAKE;
    static final double MAX_SPEED = 339 * ShooterConstants.TURRET_TICKS_PER_DEGREE, MAX_ACCELERATION = 1785 * ShooterConstants.TURRET_TICKS_PER_DEGREE, COAST_DECELERATION = 1763 * ShooterConstants.TURRET_TICKS_PER_DEGREE;
    static final double GAIN = 125.7 * ShooterConstants.TURRET_TICKS_PER_DEGREE, KINETIC = 0.89, BREAKAWAY = 0.89;

    static CrServoTurret.Params params(double gainScale, double frictionScale) {
        return params(gainScale, frictionScale, frictionScale);
    }

    static CrServoTurret.Params params(double gainScale, double kineticScale, double breakawayScale) {

        double tpd = ShooterConstants.TURRET_TICKS_PER_DEGREE;
        CrServoTurret.Params p = new CrServoTurret.Params(GAIN * gainScale, TIME_CONSTANT, DEAD_TIME, KINETIC * kineticScale, BREAKAWAY * breakawayScale, 0.44 * tpd, MAX_SPEED, MAX_ACCELERATION);
        p.startDelay = START_DELAY;
        p.coastDecel = COAST_DECELERATION;
        p.neutralDecel = COAST_DECELERATION;
        return p;
    }

    static CrServoTurret measured(long seed) {
        return new CrServoTurret(params(1, 1), seed);
    }
}
