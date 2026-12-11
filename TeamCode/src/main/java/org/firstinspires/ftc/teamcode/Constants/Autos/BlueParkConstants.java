package org.firstinspires.ftc.teamcode.Constants.Autos;

import com.acmerobotics.dashboard.config.Config;

@Config
public final class BlueParkConstants {

    //back on the wall: the wall is 1.42 in inside 0 / 144 (field CAD 12-11) + 7.62 back
    public static double[] START = {134.96, 78, 180};
    public static double[] PARK = {129, 36, 180};

    public static double AUTO_LIMIT_SECONDS = 29.5;
    public static double PATH_TIMEOUT_SECONDS = 8;
    public static double MAX_LOOP_SECONDS = 0.15;
    public static double POSITION_ERROR_INCHES = 1;
    public static double HEADING_ERROR_DEGREES = 3;

    private BlueParkConstants() {}
}
