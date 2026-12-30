package org.firstinspires.ftc.teamcode.Constants;

import com.qualcomm.robotcore.hardware.DcMotorSimple;

import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelPIDVSCoefficients;

public class FlywheelConstants {

    public static DcMotorSimple.Direction FLYWHEEL_MOTOR_DIRECTION = DcMotorSimple.Direction.FORWARD;
    public static DcMotorSimple.Direction FLYWHEEL_MOTOR_2_DIRECTION = DcMotorSimple.Direction.FORWARD;
    //turning the wheel makes the two motors' encoders count opposite ways while both directions are the same (by hand: +94 / -92, 2028-06-29 17:29)
    public static boolean FLYWHEEL_ENCODERS_MIRRORED = true;
    //motor turns per wheel turn; every speed here is wheel ticks/s (28 a wheel turn)
    public static double FLYWHEEL_MOTOR_TO_WHEEL = 0.5;
    //power is cut above this, ~5100 rpm
    public static double FLYWHEEL_MAX_SPEED = 2400;

    public static double FLYWHEEL_VOLTAGE_SAMPLE_PERIOD = 0.026;
    public static double FLYWHEEL_VOLTAGE_FILTER_TAU = 0.040;
    public static double FLYWHEEL_NOMINAL_VOLTS = 12.0;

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

    public static double FLYWHEEL_LOAD_OBSERVER_TIME = 2, FLYWHEEL_MAX_LOAD_VOLTS = 3;
    //FlywheelModel's numbers (with kv and ks above)
    public static double FLYWHEEL_ACCEL_PER_VOLT = TunedConstants.FLYWHEEL_ACCEL_PER_VOLT;
    public static double FLYWHEEL_FRICTION_F0 = TunedConstants.FLYWHEEL_FRICTION_F0, FLYWHEEL_FRICTION_F1 = TunedConstants.FLYWHEEL_FRICTION_F1, FLYWHEEL_FRICTION_F2 = TunedConstants.FLYWHEEL_FRICTION_F2;
    public static double FLYWHEEL_SOFTNESS = TunedConstants.FLYWHEEL_SOFTNESS;

    public static boolean FLYWHEEL_OBSERVER = true;
    public static double FLYWHEEL_OBSERVER_LAG = 0.035, FLYWHEEL_OBSERVER_GAIN = 0.20, FLYWHEEL_OBSERVER_LOAD_GAIN = 0.0005;
    public static double FLYWHEEL_CONTACT_DROP = 38, FLYWHEEL_CONTACT_AFTER_CLOSE = 0.6;
    //one encoder reads twice as coarse
    public static double FLYWHEEL_CONTACT_DROP_ONE_ENCODER = 52;
    //on purpose braking (a small negative power) once this far over the target, until it's back within UNTIL
    public static boolean FLYWHEEL_BRAKE = false;
    public static double FLYWHEEL_BRAKE_POWER = 0.02, FLYWHEEL_BRAKE_ABOVE = 60, FLYWHEEL_BRAKE_UNTIL = 20;
    //dead encoder (2028-06-10 23:45: 1500 -> 0 in one reading, then full power blind for 50 s): reading under STILL after over
    //DROP, or under STILL while pushed >= POWER for SECONDS; runs feedforward only until it reads within BACK of target for BACK_SECONDS
    public static boolean FLYWHEEL_ENCODER_CHECK = true;
    public static double FLYWHEEL_DEAD_DROP = 400, FLYWHEEL_DEAD_STILL = 15, FLYWHEEL_DEAD_POWER = 0.6, FLYWHEEL_DEAD_SECONDS = 0.5;
    public static double FLYWHEEL_DEAD_BACK = 0.25, FLYWHEEL_DEAD_BACK_SECONDS = 0.5;
    public static double FLYWHEEL_CONTACT_SECONDS = 0.04;
    //speed one ball takes, the observer's starting guess (it learns from there)
    public static double FLYWHEEL_BALL_DROP = 58;

    //on (2028-06-12, Pranav: "the last ball is too low"): at the full-speed feed balls 2-3 came 57-66 ticks/s slow; the gate holds a ball
    //at the blocker until the wheel is back in that shot's window (intake keeps spinning). Autos: up to FEED_GATE_AUTO_EXTRA_SECONDS more
    public static boolean FEED_GATE = true;
    public static double FEED_GATE_AUTO_EXTRA_SECONDS = 1.5;
    //the gate can be wrong (bad reading, tired battery): a ball it has held this long goes anyway
    public static double FEED_GATE_MAX_HOLD_SECONDS = 0.8;
    public static double FEED_GATE_COMMIT = 0.12, FEED_GATE_EARLY = 0.05;
    //on (2026-12-21, sim): with a ball still on its way in, the next one waits until that one's dip is seen. false = the old gate.
    //Autos too since 12-29: on worn belts the old gate leaves balls in (3.3 of 4 out against 3.8, sim), +0.2-0.3 s a shot
    public static boolean FEED_GATE_WAIT_FOR_DIP = true;
    public static double FEED_GATE_UNSEEN_MARGIN = 34;
    //reopened mid-burst to the next ball hitting: logs 0.17-0.28
    public static double FEED_GATE_REOPEN_CONTACT_SECONDS = 0.24;
    //how much longer than expected an opening lasts, so its first ball is surely through
    public static double FEED_GATE_FIRST_GUARD = 0.02;
    public static double FEED_GATE_WINDOW_SCALE = 0.6, FEED_GATE_MIN_BAND = 25, FEED_GATE_MAX_BAND = 80;
    public static double FEED_GATE_DEFAULT_BELOW = 60, FEED_GATE_DEFAULT_ABOVE = 40;

    public static double FLYWHEEL_FEED_BOOST_VOLTS = 0, FLYWHEEL_SHOT_KICK_VOLTS = 0, FLYWHEEL_SHOT_KICK_TIME = 0.08, FLYWHEEL_SHOT_DETECT_DROP = 25;
    public static double FLYWHEEL_BURST_LIFT_SHARE = 0;
    public static double FLYWHEEL_BURST_FEED_SHARE = 0, FLYWHEEL_BURST_FEED_LEAD = 0.02;
    public static double FLYWHEEL_PRE_KICK_VOLTS = 0, FLYWHEEL_PRE_KICK_LEAD = 0.04, FLYWHEEL_PRE_KICK_HOLD = 0.08;
    public static double FLYWHEEL_FIRST_CONTACT_SECONDS = 0.29, FLYWHEEL_BALL_INTERVAL_SECONDS = 0.115;

    public static double FLYWHEEL_VELOCITY_MARGIN_OF_ERROR = 50;
    public static double FLYWHEEL_STABILITY_MARGIN_OF_ERROR = 20;

    public static double FLYWHEEL_TICKS_PER_REV = 28;

    public static boolean SHOT_GATE_ENABLED = true;

    public static double SHOT_GATE_ENTER_BAND_BELOW = TunedConstants.SHOT_GATE_ENTER_BAND, SHOT_GATE_ENTER_BAND_ABOVE = TunedConstants.SHOT_GATE_ENTER_BAND;
    public static double SHOT_GATE_HOLD_BAND_BELOW = TunedConstants.SHOT_GATE_HOLD_BAND, SHOT_GATE_HOLD_BAND_ABOVE = TunedConstants.SHOT_GATE_HOLD_BAND;
    public static double SHOT_GATE_DWELL = TunedConstants.SHOT_GATE_DWELL;
    public static double SHOT_GATE_MIN_OPEN = 0.05;
    public static double SHOT_GATE_PULSE = 0;

    //the observer runs on both encoders' counts and when they were read. false: on the hub's 50 ms speed, as before 2028-06-29
    public static boolean FLYWHEEL_COUNT_OBSERVER = true;

}
