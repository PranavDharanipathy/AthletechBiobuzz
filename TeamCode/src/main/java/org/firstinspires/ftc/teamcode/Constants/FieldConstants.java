package org.firstinspires.ftc.teamcode.Constants;

import com.acmerobotics.dashboard.config.Config;
import com.pedropathing.math.Pose;

@Config
public class FieldConstants {

    public static Pose START_POSE = new Pose(0, 0, 0);

    public static double FIELD_SIZE = 144;
    //field CAD (am-5850, 12-11): tiles +-70.58 in from the center = 141.17 wall to wall, so the walls sit 1.42 in inside 0 / 144
    public static double FIELD_WALL_INSET = 1.42;

    //relocalization (Garden): drive center to the GARDEN wall with the dropdown DOWN (Pranav relocalizes that way). sudoxE CAD 12-11
    //(its pose is the dropdown's down dead point, 12-06 linkage read): the Intake Dropdown plates, 8.11 in ahead. Was 10.23
    public static double ROBOT_CENTER_TO_FRONT = 8.11;
    //outer drivetrain plate, the widest point (CAD 12-11; wheels 7.53); was 8.07
    public static double ROBOT_CENTER_TO_SIDE = 7.65;

    //frame to the back plate, CAD 12-06
    public static double ROBOT_CENTER_TO_BACK = 7.62;
    //the robot can't be through a wall: more than WALL_FIX_TOLERANCE past one moves the pose back (LM3: 4-5 in outside during matches)
    public static boolean WALL_FIX_ENABLED = true;
    public static double WALL_FIX_TOLERANCE_INCHES = 0.5, WALL_SNAP_MAX_TILT_DEGREES = 15, WALL_SNAP_MAX_GAP_INCHES = 9;
    //autos, after a creep that ended on a wall (Drive.fixAtWall)
    public static double AUTO_WALL_SNAP_MAX_TILT_DEGREES = 6, AUTO_WALL_SNAP_MAX_GAP_INCHES = 5;

    public static double HIVE_CENTER_Y = 72;

    public static double RED_GOAL_SCORING_X = 59.25, RED_GOAL_SCORING_Y = 87.47;
    public static double RED_GOAL_AUDIENCE_X = 59.25, RED_GOAL_AUDIENCE_Y = 56.53;

    public static double BLUE_GOAL_SCORING_X = 84.75, BLUE_GOAL_SCORING_Y = 87.47;
    public static double BLUE_GOAL_AUDIENCE_X = 84.75, BLUE_GOAL_AUDIENCE_Y = 56.53;

}
