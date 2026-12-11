package org.firstinspires.ftc.teamcode.Constants.Autos;

import com.acmerobotics.dashboard.config.Config;

@Config
public final class BlueTwoTipGardenConstants {

    public static boolean FIRST_CELL_SCORING_SIDE = true;

    //back on the wall: the wall is 1.42 in inside 0 / 144 (field CAD 12-11) + 7.62 back
    public static double[] START = {84.75, 134.96, -90};
    public static double[] ALLIANCE_FLOWER_CONTROLS = {100, 120, 108, 112};
    public static double[] ALLIANCE_FLOWER_STAGE = {121.03, 93.75, 0};
    public static double[] ALLIANCE_FLOWER_TOUCH = {129.01, 93.75, 0};
    public static double[] SIDE_FLOWER_CONTROLS = {116, 16, 108, 48};
    public static double[] SIDE_FLOWER_STAGE = {92.475, 19.47, -90};
    public static double[] SIDE_FLOWER_SHOT = {92.475, 16.99, -90};
    public static double[] SIDE_FLOWER_TOUCH = {92.475, 10.49, -90};
    public static double[] PARK_CONTROLS = {112, 26, 104, 26};
    public static double[] PARK = {129, 36, 180};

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

    private BlueTwoTipGardenConstants() {}
}
