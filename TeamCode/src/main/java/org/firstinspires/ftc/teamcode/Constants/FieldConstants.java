package org.firstinspires.ftc.teamcode.Constants;

import com.acmerobotics.dashboard.config.Config;
import com.pedropathing.math.Pose;

@Config
public class FieldConstants {

    public static Pose START_POSE = new Pose(0, 0, 0);

    public static double FIELD_SIZE = 144;

    public static double ROBOT_CENTER_TO_FRONT = 10.23;
    public static double ROBOT_CENTER_TO_SIDE = 8.07;

    public static double HIVE_CENTER_Y = 72;

    public static double RED_GOAL_SCORING_X = 59.25, RED_GOAL_SCORING_Y = 87.47;
    public static double RED_GOAL_AUDIENCE_X = 59.25, RED_GOAL_AUDIENCE_Y = 56.53;

    public static double BLUE_GOAL_SCORING_X = 84.75, BLUE_GOAL_SCORING_Y = 87.47;
    public static double BLUE_GOAL_AUDIENCE_X = 84.75, BLUE_GOAL_AUDIENCE_Y = 56.53;

}
