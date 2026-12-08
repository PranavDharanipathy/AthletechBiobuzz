package org.firstinspires.ftc.teamcode.Constants;

import com.acmerobotics.dashboard.config.Config;
import com.qualcomm.robotcore.hardware.DcMotorSimple;

import org.firstinspires.ftc.teamcode.Utility.Encoder;

@Config
public class TurretConstants {

    public static boolean TURRET_ENABLED = true;

    public static DcMotorSimple.Direction[] TURRET_BASE_DIRECTIONS = {
            DcMotorSimple.Direction.FORWARD,
            DcMotorSimple.Direction.FORWARD
    };

    public static Encoder.Direction TURRET_ENCODER_DIRECTION = Encoder.Direction.FORWARD;

    public static boolean TURRET_VOLTAGE_COMPENSATION = false;

    public static double TURRET_VOLTAGE_SAMPLE_PERIOD = TunedConstants.TURRET_VOLTAGE_SAMPLE_PERIOD;
    public static double TURRET_VOLTAGE_FILTER_TAU = TunedConstants.TURRET_VOLTAGE_FILTER_TAU;
    public static double TURRET_NOMINAL_VOLTS = 12.0;

    public static double TURRET_GAIN = TunedConstants.TURRET_GAIN, TURRET_KINETIC_FRICTION = TunedConstants.TURRET_KINETIC_FRICTION, TURRET_BREAKAWAY_FRICTION = TunedConstants.TURRET_BREAKAWAY_FRICTION;

    public static double TURRET_KP_FAR = TunedConstants.TURRET_KP_FAR, TURRET_KP_CLOSE = TunedConstants.TURRET_KP_CLOSE, TURRET_P_SWITCH_DEGREES = 18.25;
    public static double TURRET_KI_FAR = TunedConstants.TURRET_KI_FAR, TURRET_KI_CLOSE = TunedConstants.TURRET_KI_CLOSE, TURRET_I_CLOSE_DEGREES = 0.76, TURRET_I_ZONE_DEGREES = 18.25;
    public static double TURRET_KI_SMASH = 0.85, TURRET_MAX_I = TunedConstants.TURRET_MAX_I;
    public static double TURRET_KD_FAR = TunedConstants.TURRET_KD_FAR, TURRET_KD_CLOSE = TunedConstants.TURRET_KD_CLOSE, TURRET_D_SWITCH_DEGREES = 15.2;
    public static double TURRET_D_MIN_DEGREES = 0.076, TURRET_D_MAX_DEGREES = 48.7, TURRET_D_FILTER = 1;
    public static double TURRET_VELOCITY_FILTER = 1;
    public static double TURRET_K_HOLD_VOLTS = TunedConstants.TURRET_K_HOLD_VOLTS, TURRET_HOLD_DECAY_DEGREES = 350;
    public static double TURRET_STRIBECK_DEGREES_PER_SECOND = TunedConstants.TURRET_STRIBECK_DEGREES_PER_SECOND, TURRET_FRICTION_DEADBAND_DEGREES = TunedConstants.TURRET_FRICTION_DEADBAND_DEGREES;
    public static double TURRET_FRICTION_RELEASE_DEGREES = 2, TURRET_FRICTION_RAMP_DEGREES_PER_SECOND = TunedConstants.TURRET_FRICTION_RAMP_DEGREES_PER_SECOND;
    public static boolean TURRET_PULSE_ENABLED = true;
    public static double TURRET_PULSE_ZONE_DEGREES = TunedConstants.TURRET_PULSE_ZONE_DEGREES, TURRET_PULSE_AIM_RATE_DEGREES_PER_SECOND = 15, TURRET_PULSE_STILL_DEGREES_PER_SECOND = 4, TURRET_PULSE_ENTER_DEGREES_PER_SECOND = 30;
    public static double TURRET_PULSE_OVER_BREAKAWAY_VOLTS = TunedConstants.TURRET_PULSE_OVER_BREAKAWAY_VOLTS, TURRET_PULSE_SECONDS = 0.07, TURRET_PULSE_MIN_SECONDS = 0.03, TURRET_PULSE_MAX_SECONDS = 0.15;
    public static double TURRET_PULSE_WAIT_SECONDS = TunedConstants.TURRET_PULSE_WAIT_SECONDS;
    public static int TURRET_PULSE_DEAD_ENCODER_PUSHES = 8;
    public static double TURRET_FRICTION_LEARN_STEP_VOLTS = 0.03, TURRET_FRICTION_LEARN_MAX_VOLTS = 0.6;
    public static boolean TURRET_FRICTION_FROM_VELOCITY = true;
    public static boolean TURRET_STRIBECK_FROM_MEASURED = true;

    public static double TURRET_RATE_FEEDFORWARD_SCALE = TunedConstants.TURRET_RATE_FEEDFORWARD_SCALE;

    public static boolean TURRET_AIM_GATE_ENABLED = true;
    public static double TURRET_AIM_GATE_ENTER_DEGREES = 1.0, TURRET_AIM_GATE_HOLD_DEGREES = 2.0;
    public static double TURRET_AIM_GATE_DWELL = 0.06;
    public static double TURRET_AIM_GATE_SMOOTHING = 0.05;

    public static double TURRET_ENCODER_TICKS_PER_REV = 4000;
    public static double TURRET_ANALOG_MIN_VOLTS = 0, TURRET_ANALOG_MAX_VOLTS = 3.3, TURRET_ANALOG_DEADBAND_TICKS = 5;
    //volts with the turret straight back: 0 when the encoder's notch is on its white mark there
    public static double TURRET_ANALOG_HOME_VOLTS = 0;

    public static double TURRET_HARD_LIMIT_MARGIN_DEGREES = 5;
    public static double TURRET_END_DECEL_DEGREES_PER_S2 = 900, TURRET_END_LAG_SECONDS = 0.12;

    public static double TURRET_FROZEN_ENCODER_OVER_BREAKAWAY_VOLTS = 0.5, TURRET_FROZEN_ENCODER_SECONDS = 0.3;
    //the servos ignore commands for ~1.1 s after an OpMode starts (every log since 2028-05-07): no dead-encoder check until then
    public static double TURRET_SERVO_WAKE_SECONDS = 1.3;
    public static double TURRET_UNCOUNTED_OVER_BREAKAWAY_VOLTS = 1.0;
}
