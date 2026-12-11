package org.firstinspires.ftc.teamcode.Constants.Autos;

import com.acmerobotics.dashboard.config.Config;

@Config
public final class RedTwoTipGardenConstants {

    public static boolean FIRST_CELL_SCORING_SIDE = false;

    //back on the wall: the wall is 1.42 in inside 0 / 144 (field CAD 12-11) + 7.62 back
    public static double[] START = {59.25, 9.04, 90};
    public static double[] ALLIANCE_FLOWER_CONTROLS = {48, 24, 24, 40};
    public static double[] ALLIANCE_FLOWER_STAGE = {20.47, 48, 180};
    public static double[] ALLIANCE_FLOWER_TOUCH = {12.49, 48, 180};
    public static double[] SIDE_FLOWER_CONTROLS = {24, 116, 40, 108};
    public static double[] SIDE_FLOWER_STAGE = {48.75, 122.03, 90};
    public static double[] SIDE_FLOWER_SHOT = {48.75, 124.51, 90};
    public static double[] SIDE_FLOWER_TOUCH = {48.75, 131.01, 90};
    public static double[] PARK_CONTROLS = {16, 108, 32, 116};
    public static double[] PARK = {15, 108, 0};

    public static double FLOWER_SPEED_INCHES_PER_SECOND = 6, FLOWER_STILL_INCHES_PER_SECOND = 1, FLOWER_STALL_SECONDS = 0.2, FLOWER_TOUCH_SECONDS = 3;
    public static double FIARM_SETTLE_SECONDS = 0.4, FLOWER_DWELL_SECONDS = 1.2;
    public static double FLOWER_SHOOT_SECONDS = 4;

    public static double AUTO_LIMIT_SECONDS = 29.5;
    public static double PATH_TIMEOUT_SECONDS = 8;
    public static double MAX_LOOP_SECONDS = 0.15;
    public static double POSITION_ERROR_INCHES = 1;
    public static double HEADING_ERROR_DEGREES = 3;
    public static double SHOT_TIMEOUT_SECONDS = 4;
    public static double SHOT_FEED_SECONDS = 2;
    public static double SHOT_SETTLE_SECONDS = 0.15;
    public static double FLYWHEEL_ERROR_TICKS_PER_SECOND = 50;

    private RedTwoTipGardenConstants() {}
}
