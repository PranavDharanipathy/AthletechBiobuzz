package org.firstinspires.ftc.teamcode.Autonomous.PathLab;

import com.acmerobotics.dashboard.config.Config;

//the Path Lab Runner's own numbers; the path itself lives in Stored/ (made by Huxstr Path Lab). Copied from the 2 Tip autos' tuned
//values (RedTwoTipGardenConstants), so a stored copy of an auto behaves like the auto; tuning these never moves the 6 match autos
@Config
public final class PathLabConstants {

    //the path INIT starts on (its id, the file name in docs/autos/paths); dpad up / down in INIT picks another
    public static String PATH = "red_park";

    public static double PATH_TIMEOUT_SECONDS = 8;
    public static double MAX_LOOP_SECONDS = 0.15;
    public static double POSITION_ERROR_INCHES = 1;
    public static double HEADING_ERROR_DEGREES = 3;
    //a touch leg (touch=<FLOWER>): the drive stops when it stalls on the FLOWER (Drive.approach)
    public static double FLOWER_STILL_INCHES_PER_SECOND = 1, FLOWER_STALL_SECONDS = 0.2, FLOWER_TOUCH_SECONDS = 3;
    public static double SHOT_TIMEOUT_SECONDS = 4, SHOT_FEED_SECONDS = 2, SHOT_SETTLE_SECONDS = 0.15, FLYWHEEL_ERROR_TICKS_PER_SECOND = 50;
    //shootHere with no seconds of its own
    public static double SHOOT_HERE_SECONDS = 4;

    private PathLabConstants() {}
}
