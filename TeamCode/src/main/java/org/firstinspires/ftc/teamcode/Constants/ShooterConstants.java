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
    //stalls at the negative end (cable chain): -177..-187 deg under ~2 V across 4 runs (home by eye moves it); +204 reached freely
    public static double MIN_TURRET_POSITION_IN_DEGREES = -175, MAX_TURRET_POSITION_IN_DEGREES = 200;
    public static double TURRET_SWING_MARGIN_DEGREES = 5;
    public static boolean TURRET_WAIT_FOR_POSE = true;

    //from the Turret Autotuner's CALIBRATE (build pull); 44.44 = 4000 CPR x 4 encoder turns / 360 until it has run
    public static double TURRET_TICKS_PER_DEGREE = TunedConstants.TURRET_TICKS_PER_DEGREE;

    public static double GOAL_NUDGE_INCHES = 1;

    public static double TURRET_POSITIONAL_OFFSET = -0.33;

    public static double TURRET_AIM_DIRECTION = TunedConstants.TURRET_AIM_DIRECTION;

    public static boolean FLYWHEEL_DISTANCE_FIT = true;
    public static int FLYWHEEL_FIT_DEGREE = 1;
    public static double FLYWHEEL_FIT_EXTRAPOLATE_INCHES = 2.5;
    public static double FLYWHEEL_DEFAULT_SHOOT_VELOCITY = 1450;

    public static double TURRET_AIM_LEAD_TIME = 0;

    public static List<Double> FLYWHEEL_DISTANCES = new ArrayList<>(Arrays.asList(36.0, 42.0, 51.0, 53.0, 58.8));
    //-30 (2026-12-11): the +39 single-spot LEVEL was counted on bunched balls (a fast first, slow later ones); spaced, every ball leaves
    //near the first ball's speed, which Pranav saw land high. Old robot's distances: the Interpolation Tuner replaces this table
    public static List<Double> FLYWHEEL_VELOCITIES = new ArrayList<>(Arrays.asList(1459.0, 1459.0, 1469.0, 1494.0, 1529.0));
    public static boolean SOTM_ENABLED = false;
    public static double SHOT_LAUNCH_ANGLE_DEGREES = 72, SHOT_RISE_INCHES = 48.58;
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