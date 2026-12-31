package org.firstinspires.ftc.teamcode.Constants;

import com.acmerobotics.dashboard.config.Config;

@Config
public class MatchLoadConstants {

    public static boolean ENABLED = true;
    public static double FLYWHEEL_VELOCITY = ShooterConstants.FLYWHEEL_DEFAULT_SHOOT_VELOCITY;
    public static double INTAKE_VELOCITY = IntakeConstants.INTAKE_VELOCITY;
    public static double INTAKE_DUTY = 0.73;
    public static double INTAKE_CYCLE_SECONDS = 6.5;
    public static boolean TURRET_MOVES = true;
    public static double TURRET_HOLD_DEGREES = 0;
    //both ways, so well inside the short side of the travel (165 to the left, where the cable chain ends). 155 until 2026-12-30: with the servos' real delay
    //it coasted to 171 there, 189 in the tuners with 85-100 ms loops (Sim, TurretChainTest)
    public static double TURRET_SPAN_DEGREES = 120;
    public static double TURRET_MOVE_SECONDS = 0.32;
    public static double TURRET_STILL_SECONDS = 0.32;
    public static double TURRET_RATE_MEDIAN = 72;
    public static double TURRET_RATE_SIGMA = 1.2;
    public static double TURRET_MAX_RATE = 360;

}
