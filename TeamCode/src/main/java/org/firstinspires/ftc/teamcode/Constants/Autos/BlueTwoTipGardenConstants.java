package org.firstinspires.ftc.teamcode.Constants.Autos;

import com.acmerobotics.dashboard.config.Config;

@Config
public final class BlueTwoTipGardenConstants {

    //tip 1: the preload alone tips the HIVE (Pranav). Tip 2: GARDEN + side FLOWER into the other CELL, shot from its half
    public static boolean FIRST_CELL_SCORING_SIDE = true;

    //inside 18 in (FIArm + dropdown up, front 7.88) on the wall mid-tile next to the GARDEN's
    public static double[] START = {107.29, 134.7, 90};
    //strafes most of the way in the path, arrives driving straight forward 2 in off the side wall (mid-strafe it slid into the wall)
    public static double[] GARDEN_CONTROLS = {111, 120, 132.93, 114};
    public static double[] GARDEN_STAGE = {132.93, 124, 90};
    //creeps straight in to the end wall, then right until the side touches the side wall (sweeps all 4, Pranav); the lane starts here
    public static double[] GARDEN_TOUCH = {134.93, 134.47, 90};
    //up the outside lane, no stop; turns round on the way to the wall-shot spot (no V)
    public static double[] LANE_CONTROLS = {122, 112, 121, 44};
    public static double[] LANE_END = {118, 32, 91};
    //centered on the FLOWER (FIArm bar centered, CAD), 20.67 in off its tip: 6.2 in clear of the FIArm's 14.51 in swing (16.67 hit it, Pranav 12-12)
    public static double[] SIDE_FLOWER_STAGE = {94.475, 24.47, -90};
    //both tip 2 shots: front right against the wall beside the side FLOWER, on its side away from the goal (Pranav 12-12); drives to 3 in off, creeps
    public static double[] WALL_SHOT_STAGE = {108.45, 12.53, -90};
    //just inside the LOADING ZONE
    public static double[] PARK = {126.85, 23, -90};
    //only with ALLIANCE_FLOWER_NEEDS_SECONDS left after tip 2: carries its 4 into TELEOP
    public static double[] ALLIANCE_FLOWER_CONTROLS = {120, 34, 122, 74};
    public static double[] ALLIANCE_FLOWER_STAGE = {121.03, 94.75, 0};
    public static double[] PARK_LOW_CONTROLS = {120, 78, 128, 58};
    public static double[] PARK_LOW = {126.85, 50.4, -90};

    public static double GARDEN_CREEP_INCHES_PER_SECOND = 12, GARDEN_CREEP_MAX_INCHES = 12.5, GARDEN_DWELL_SECONDS = 0.2;
    public static double GARDEN_SIDE_INCHES_PER_SECOND = 8, GARDEN_SIDE_MAX_INCHES = 3;
    public static double FLOWER_BACK_INCHES = 10, WALL_CREEP_MAX_INCHES = 4.5;
    //creeps into the FLOWER by distance from the stage; stops on the stall if the FIArm bar meets the wall behind it
    public static double SIDE_FLOWER_CREEP_INCHES = 11, ALLIANCE_FLOWER_CREEP_INCHES = 7.5;
    public static double FLOWER_CREEP_INCHES_PER_SECOND = 8, BACK_OUT_INCHES_PER_SECOND = 18, CREEP_MAX_SECONDS = 3;
    //the dropdown drops this far into the first path (it starts up, inside 18 in)
    public static double DROPDOWN_DROP_DELAY_SECONDS = 0.6;
    //the FIArm needs ~0.3 s more than it used to before moving (Pranav)
    public static double FIARM_SETTLE_SECONDS = 0.4, FLOWER_DWELL_SECONDS = 1;
    public static double DROPDOWN_DROP_BACK_DELAY_SECONDS = 0.3, INTAKE_FROM_FIARM_SECONDS = 1;
    public static double FLOWER_SHOOT_SECONDS = 3, PARK_RESERVE_SECONDS = 3;
    public static double ALLIANCE_FLOWER_NEEDS_SECONDS = 10.5;

    public static double AUTO_LIMIT_SECONDS = 29.5;
    public static double PATH_TIMEOUT_SECONDS = 6;
    public static double MAX_LOOP_SECONDS = 0.15;
    public static double POSITION_ERROR_INCHES = 1;
    public static double HEADING_ERROR_DEGREES = 3;
    public static double SHOT_TIMEOUT_SECONDS = 2.5;
    public static double SHOT_FEED_SECONDS = 1.5;
    public static double SHOT_SETTLE_SECONDS = 0.15;
    public static double FLYWHEEL_ERROR_TICKS_PER_SECOND = 50;

    private BlueTwoTipGardenConstants() {}
}
