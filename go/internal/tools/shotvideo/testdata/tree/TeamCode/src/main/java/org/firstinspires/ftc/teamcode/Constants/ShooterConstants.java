public class ShooterConstants {
    public static double CELL_SWITCH_BAND_INCHES = 3;
    public static double GOAL_NUDGE_INCHES = 1;
    public static double TURRET_AIM_DIRECTION = TunedConstants.TURRET_AIM_DIRECTION;
    public static boolean FLYWHEEL_DISTANCE_FIT = true;
    public static int FLYWHEEL_FIT_DEGREE = 6;
    public static double FLYWHEEL_FIT_EXTRAPOLATE_INCHES = 0.5;
    public static double TURRET_AIM_LEAD_TIME = 0;
    public static List<Double> FLYWHEEL_DISTANCES = new ArrayList<>(Arrays.asList(33.0, 36.0, 39.0, 42.0, 45.0, 48.0, 51.0, 54.0, 57.0, 60.0, 63.0, 66.0, 69.0, 72.0));
    public static List<Double> FLYWHEEL_VELOCITIES = new ArrayList<>(Arrays.asList(1966.0, 1696.0, 1570.0, 1504.0, 1468.0, 1450.0, 1440.0, 1440.0, 1445.0, 1453.0, 1464.0, 1477.0, 1492.0, 1507.0));
    public static double SHOT_LAUNCH_ANGLE_DEGREES = 59, SHOT_RISE_INCHES = 48.46;
    public static boolean SHOT_PHYSICS = true;
    public static double SHOT_BALL_DIAMETER_INCHES = 2.8, SHOT_BALL_MASS_GRAMS = 20;
    public static double SHOT_AIR_DENSITY = 1.2, SHOT_DRAG_COEFF = 0.5;
    public static double SHOT_LIFT_MAX = 0.35, SHOT_LIFT_SPIN_SCALE = 0.3, SHOT_SPIN_RATIO = 0.8, SHOT_SPIN_DECAY_SECONDS = 3;
    public static boolean SHOT_MISS_GATE = true;
    public static double SHOT_MISS_TOLERANCE_INCHES = 4;
}
