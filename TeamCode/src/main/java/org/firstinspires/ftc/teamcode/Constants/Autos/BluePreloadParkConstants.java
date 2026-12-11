package org.firstinspires.ftc.teamcode.Constants.Autos;

import com.acmerobotics.dashboard.config.Config;

@Config
public final class BluePreloadParkConstants {

    public static boolean FIRST_CELL_SCORING_SIDE = true;

    //back on the wall: the wall is 1.42 in inside 0 / 144 (field CAD 12-11) + 7.62 back
    public static double[] START = {84.75, 134.96, -90};
    public static double[] PARK_CONTROLS = {130, 104, 114, 92};
    public static double[] PARK = {129, 36, 180};

    public static double AUTO_LIMIT_SECONDS = 29.5;
    public static double PATH_TIMEOUT_SECONDS = 8;
    public static double MAX_LOOP_SECONDS = 0.15;
    public static double POSITION_ERROR_INCHES = 1;
    public static double HEADING_ERROR_DEGREES = 3;
    public static double SHOT_TIMEOUT_SECONDS = 4;
    public static double SHOT_FEED_SECONDS = 4;
    public static double SHOT_SETTLE_SECONDS = 0.15;
    public static double FLYWHEEL_ERROR_TICKS_PER_SECOND = 50;

    private BluePreloadParkConstants() {}
}
