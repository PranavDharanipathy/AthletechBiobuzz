final class FlywheelConstants {
    public static FlywheelPIDVSCoefficients FLYWHEEL_PIDVS_COEFFICIENTS = new FlywheelPIDVSCoefficients(
            TunedConstants.FLYWHEEL_KP_FAR,
            TunedConstants.FLYWHEEL_KP_CLOSE,
            0,
            0.002,
            TunedConstants.FLYWHEEL_KD,
            TunedConstants.FLYWHEEL_KV,
            TunedConstants.FLYWHEEL_KS,
            35,
            110,
            110,
            0.05,
            -2, 8,
            -0.3, 0.3,
            -0.4, 0.4
    );
    public static double FLYWHEEL_ACCEL_PER_VOLT = TunedConstants.FLYWHEEL_ACCEL_PER_VOLT;
    public static double FLYWHEEL_FRICTION_F0 = TunedConstants.FLYWHEEL_FRICTION_F0, FLYWHEEL_FRICTION_F1 = TunedConstants.FLYWHEEL_FRICTION_F1, FLYWHEEL_FRICTION_F2 = TunedConstants.FLYWHEEL_FRICTION_F2;
    public static double FLYWHEEL_SOFTNESS = TunedConstants.FLYWHEEL_SOFTNESS;
}
