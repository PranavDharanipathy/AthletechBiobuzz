public class FlywheelConstants {
    //FLYWHEEL numbers, café
    public static double FLYWHEEL_ACCEL_PER_VOLT = TunedConstants.FLYWHEEL_ACCEL_PER_VOLT, FLYWHEEL_OBSERVER_LAG = 0.035,
            FLYWHEEL_OBSERVER_GAIN = 0.4;
    public static FlywheelPIDVSCoefficients FLYWHEEL_PIDVS_COEFFICIENTS = new FlywheelPIDVSCoefficients(
            TunedConstants.FLYWHEEL_KP_FAR, TunedConstants.FLYWHEEL_KP_CLOSE, //kpFar, kpClose
            0, 0,
            0.0003 , 0, 0, 0, 0, 0, 0, 0, 8.5);
}
