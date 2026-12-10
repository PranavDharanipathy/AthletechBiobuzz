package org.firstinspires.ftc.teamcode.Constants;

import com.acmerobotics.dashboard.config.Config;

@Config
public class MatchLoadConstants {

    public static boolean ENABLED = true;
    public static double FLYWHEEL_VELOCITY = ShooterConstants.FLYWHEEL_DEFAULT_SHOOT_VELOCITY;
    public static double INTAKE_VELOCITY = IntakeConstants.INTAKE_VELOCITY;
    public static double INTAKE_DUTY = 0.5, INTAKE_CYCLE_SECONDS = 4; //intake (and dropdown) on this share of each cycle, like intaking in a match
    public static double TURRET_HOLD_DEGREES = 0;

}
