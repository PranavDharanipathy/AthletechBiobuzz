package org.firstinspires.ftc.teamcode.Constants;

import com.qualcomm.robotcore.hardware.DcMotorSimple;

import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelPIDVSCoefficients;

public class FlywheelConstants {

    public static DcMotorSimple.Direction FLYWHEEL_MOTOR_DIRECTION = DcMotorSimple.Direction.FORWARD;

    public static double FLYWHEEL_VOLTAGE_SAMPLE_PERIOD = 0.026;
    public static double FLYWHEEL_VOLTAGE_FILTER_TAU = 0.040;
    public static double FLYWHEEL_NOMINAL_VOLTS = 12.0;

    public static FlywheelPIDVSCoefficients FLYWHEEL_PIDVS_COEFFICIENTS = new FlywheelPIDVSCoefficients(
            0.151057,
            0.100795,
            0,
            0.002,
            0.00039,
            0.00449623,
            0.00154157,
            35,
            110,
            110,
            0.05,
            -2, 8,
            -0.3, 0.3,
            -0.4, 0.4
    );

    public static double FLYWHEEL_LOAD_OBSERVER_TIME = 2, FLYWHEEL_MAX_LOAD_VOLTS = 1.5;
    public static double FLYWHEEL_ACCEL_PER_VOLT = 90.6442;

    public static boolean FLYWHEEL_OBSERVER = true;
    public static double FLYWHEEL_COAST_VOLTS = 1.01384;
    public static double FLYWHEEL_OBSERVER_LAG = 0, FLYWHEEL_OBSERVER_GAIN = 0.35, FLYWHEEL_OBSERVER_LOAD_GAIN = 0.0005;
    public static double FLYWHEEL_CONTACT_DROP = 45, FLYWHEEL_CONTACT_AFTER_CLOSE = 0.6;
    //dead encoder (2028-06-10 23:45: 1500 -> 0 in one reading, then full power blind for 50 s): reading under STILL after over
    //DROP, or under STILL while pushed >= POWER for SECONDS; runs feedforward only until it reads within BACK of target for BACK_SECONDS
    public static boolean FLYWHEEL_ENCODER_CHECK = true;
    public static double FLYWHEEL_DEAD_DROP = 400, FLYWHEEL_DEAD_STILL = 15, FLYWHEEL_DEAD_POWER = 0.6, FLYWHEEL_DEAD_SECONDS = 0.5;
    public static double FLYWHEEL_DEAD_BACK = 0.25, FLYWHEEL_DEAD_BACK_SECONDS = 0.5;
    public static double FLYWHEEL_CONTACT_SECONDS = 0.04;
    //speed one ball takes, the observer's starting guess (it learns from there): 3 steel wheels, 2028-06-10 fit (2 wheels took ~150)
    public static double FLYWHEEL_BALL_DROP = 71;

    //on (2028-06-12, Pranav: "the last ball is too low"): at the full-speed feed balls 2-3 came 57-66 ticks/s slow; the gate holds a ball
    //at the blocker until the wheel is back in that shot's window (intake keeps spinning). Autos: up to FEED_GATE_AUTO_EXTRA_SECONDS more
    public static boolean FEED_GATE = true;
    public static double FEED_GATE_AUTO_EXTRA_SECONDS = 1.0;
    //the gate can be wrong (bad reading, tired battery): a ball it has held this long goes anyway
    public static double FEED_GATE_MAX_HOLD_SECONDS = 0.8;
    public static double FEED_GATE_COMMIT = 0.12, FEED_GATE_EARLY = 0.05;
    //on (2026-12-21, sim): with a ball still on its way in, the next one waits until that one's dip is seen. false = the old gate,
    //which the autos keep: slower shots there cost more FLOWER balls than they save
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
    public static double FLYWHEEL_FIRST_CONTACT_SECONDS = 0.34, FLYWHEEL_BALL_INTERVAL_SECONDS = 0.15;

    public static double FLYWHEEL_VELOCITY_MARGIN_OF_ERROR = 50;
    public static double FLYWHEEL_STABILITY_MARGIN_OF_ERROR = 20;

    public static double FLYWHEEL_TICKS_PER_REV = 28;

    public static boolean SHOT_GATE_ENABLED = true;

    public static double SHOT_GATE_ENTER_BAND_BELOW = TunedConstants.SHOT_GATE_ENTER_BAND, SHOT_GATE_ENTER_BAND_ABOVE = TunedConstants.SHOT_GATE_ENTER_BAND;
    public static double SHOT_GATE_HOLD_BAND_BELOW = TunedConstants.SHOT_GATE_HOLD_BAND, SHOT_GATE_HOLD_BAND_ABOVE = TunedConstants.SHOT_GATE_HOLD_BAND;
    public static double SHOT_GATE_DWELL = TunedConstants.SHOT_GATE_DWELL;
    public static double SHOT_GATE_MIN_OPEN = 0.05;
    public static double SHOT_GATE_PULSE = 0;

}
