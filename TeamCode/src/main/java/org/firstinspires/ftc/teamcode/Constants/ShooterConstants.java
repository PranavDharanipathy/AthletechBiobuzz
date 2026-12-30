package org.firstinspires.ftc.teamcode.Constants;

import com.acmerobotics.dashboard.config.Config;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

@Config
public class ShooterConstants {

    public static double CELL_SWITCH_BAND_INCHES = 3;

    //where turret 0 (its INIT position) points, degrees CCW from the robot's front. Straight forward since 2026-12-10 (was 180, back),
    //with the cable chain re-centered on it (Pranav)
    public static double TURRET_HOME_HEADING_DEGREES = 0;
    //travel from home (straight forward), so +-200 is 20 deg past straight back each way
    //stalls at the negative end (cable chain): -177..-187 deg under ~2 V across 4 runs (home by eye moves it); +204 reached freely.
    //-175 left ~2 deg: 8 of 9 cutoffs in the 2028-06-11 TeleOps were it pushing into the chain at -176..-178. 365 deg still reaches every aim
    public static double MIN_TURRET_POSITION_IN_DEGREES = -165, MAX_TURRET_POSITION_IN_DEGREES = 200;
    public static double TURRET_SWING_MARGIN_DEGREES = 5;
    public static boolean TURRET_WAIT_FOR_POSE = true;
    //relocalize waits up to RELOCALIZE_WAIT_SECONDS for the robot to be this still (pressed into the corner), else it's ignored (long rumble)
    public static double RELOCALIZE_STILL_INCHES_PER_SECOND = 2, RELOCALIZE_STILL_DEGREES_PER_SECOND = 5, RELOCALIZE_WAIT_SECONDS = 1;

    //from the Turret Autotuner's CALIBRATE (build pull); 44.44 = 4000 CPR x 4 encoder turns / 360 until it has run
    public static double TURRET_TICKS_PER_DEGREE = geared(TunedConstants.TURRET_TICKS_PER_DEGREE);

    //the teeth are exact, the calibration is by eye: within 2% of the gears it is the gears (44.8 pointed 1.6 deg off at 200)
    private static double geared(double calibrated) {

        double gears = 4000 * 4 / 360.0;
        return Math.abs(calibrated / gears - 1) <= 0.02 ? gears : calibrated;
    }

    public static double GOAL_NUDGE_INCHES = 1;

    public static double TURRET_POSITIONAL_OFFSET = -0.33;

    public static double TURRET_AIM_DIRECTION = TunedConstants.TURRET_AIM_DIRECTION;

    public static boolean FLYWHEEL_DISTANCE_FIT = true;
    //the 59 deg hood's curve climbs steeply under 40 in: a cubic misses it by 49, this by 4 (docs/FLYWHEEL_TABLE.md)
    public static int FLYWHEEL_FIT_DEGREE = 6;
    public static double FLYWHEEL_FIT_EXTRAPOLATE_INCHES = 0.5;
    public static double FLYWHEEL_DEFAULT_SHOOT_VELOCITY = 1450;

    public static double TURRET_AIM_LEAD_TIME = 0;

    //wheel ticks/s, from Shot Tuner run 20280629-185540: 45.4 in 8 of 8 in, 66.3 in 4 of 4 in at 1469 (1582: 3 long), and 33.1 in at 1950 taken as
    //4 of 4 (Pranav: "would've also nailed every shot"). Fit: hood 59 deg, exit gain 0.50. The 54 in check wasn't shot
    public static List<Double> FLYWHEEL_DISTANCES = new ArrayList<>(Arrays.asList(33.0, 36.0, 39.0, 42.0, 45.0, 48.0, 51.0, 54.0, 57.0, 60.0, 63.0, 66.0, 69.0, 72.0));
    public static List<Double> FLYWHEEL_VELOCITIES = new ArrayList<>(Arrays.asList(1966.0, 1696.0, 1570.0, 1504.0, 1468.0, 1450.0, 1440.0, 1440.0, 1445.0, 1453.0, 1464.0, 1477.0, 1492.0, 1507.0));
    public static boolean SOTM_ENABLED = false;
    //from the same shots; rise = aim 60.09 - exit 11.63 (10.24 + 2.70 cos 59)
    public static double SHOT_LAUNCH_ANGLE_DEGREES = 59, SHOT_RISE_INCHES = 48.46;
    public static double SOTM_TIME_SCALE = 1;

    public static boolean SHOT_PHYSICS = true;
    public static double SHOT_BALL_DIAMETER_INCHES = 2.8, SHOT_BALL_MASS_GRAMS = 20;
    public static double SHOT_AIR_DENSITY = 1.2, SHOT_DRAG_COEFF = 0.5;
    public static double SHOT_LIFT_MAX = 0.35, SHOT_LIFT_SPIN_SCALE = 0.3, SHOT_SPIN_RATIO = 0.8, SHOT_SPIN_DECAY_SECONDS = 3;
    public static double FLYWHEEL_SOTM_LEAD_SECONDS = 0.15;
    public static double SOTM_ACTUAL_SPEED_BAND = 150;
    public static boolean SHOT_MISS_GATE = true;
    public static double SHOT_MISS_TOLERANCE_INCHES = 4;

}