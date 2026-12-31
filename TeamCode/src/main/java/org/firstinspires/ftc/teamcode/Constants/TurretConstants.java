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

    public static Encoder.Direction TURRET_ENCODER_DIRECTION = TunedConstants.TURRET_ENCODER_SIGN < 0 ? Encoder.Direction.REVERSE : Encoder.Direction.FORWARD;

    public static boolean TURRET_VOLTAGE_COMPENSATION = false;

    public static double TURRET_VOLTAGE_SAMPLE_PERIOD = TunedConstants.TURRET_VOLTAGE_SAMPLE_PERIOD;
    public static double TURRET_VOLTAGE_FILTER_TAU = TunedConstants.TURRET_VOLTAGE_FILTER_TAU;
    public static double TURRET_NOMINAL_VOLTS = 12.0;

    public static double TURRET_GAIN = TunedConstants.TURRET_GAIN, TURRET_KINETIC_FRICTION = TunedConstants.TURRET_KINETIC_FRICTION, TURRET_BREAKAWAY_FRICTION = TunedConstants.TURRET_BREAKAWAY_FRICTION;

    //x0.6 (2026-12-11): the tuned kp rang +-10 deg at ~3 Hz after turn-stops (19:15 log); the turret moves ~0.08 s late (TURRET.md)
    public static double TURRET_KP_SCALE = 0.7;
    public static double TURRET_KP_FAR = TURRET_KP_SCALE * TunedConstants.TURRET_KP_FAR, TURRET_KP_CLOSE = TURRET_KP_SCALE * TunedConstants.TURRET_KP_CLOSE, TURRET_P_SWITCH_DEGREES = 18.25;
    public static double TURRET_KI_FAR = TunedConstants.TURRET_KI_FAR, TURRET_KI_CLOSE = TunedConstants.TURRET_KI_CLOSE, TURRET_I_CLOSE_DEGREES = 0.76, TURRET_I_ZONE_DEGREES = 18.25;
    public static double TURRET_KI_SMASH = 0.85, TURRET_MAX_I = TunedConstants.TURRET_MAX_I;
    public static double TURRET_KD_FAR = TunedConstants.TURRET_KD_FAR, TURRET_KD_CLOSE = TunedConstants.TURRET_KD_CLOSE, TURRET_D_SWITCH_DEGREES = 15.2;
    public static double TURRET_D_MIN_DEGREES = 0.076, TURRET_D_MAX_DEGREES = 48.7, TURRET_D_FILTER = 1;
    public static double TURRET_VELOCITY_FILTER = 1;
    public static double TURRET_K_HOLD_VOLTS = TunedConstants.TURRET_K_HOLD_VOLTS, TURRET_HOLD_DECAY_DEGREES = 350;
    public static double TURRET_STRIBECK_DEGREES_PER_SECOND = TunedConstants.TURRET_STRIBECK_DEGREES_PER_SECOND, TURRET_FRICTION_DEADBAND_DEGREES = TunedConstants.TURRET_FRICTION_DEADBAND_DEGREES;
    public static double TURRET_FRICTION_RELEASE_DEGREES = 2, TURRET_FRICTION_RAMP_DEGREES_PER_SECOND = TunedConstants.TURRET_FRICTION_RAMP_DEGREES_PER_SECOND;
    //00:47 replay (TurretStickLeadReplay): pulses only under 6 deg/s of aim (was 15: slow aims followed in steps, p90 3.81 -> 3.31 deg, fewer
    //flips); hand-over stays 2.5 deg (8 settled 0.05 s faster but lurched 12-16 deg on a 15% slippier turret, TurretBatteryTest)
    public static boolean TURRET_PULSE_ENABLED = true;
    public static double TURRET_PULSE_ZONE_DEGREES = TunedConstants.TURRET_PULSE_ZONE_DEGREES, TURRET_PULSE_AIM_RATE_DEGREES_PER_SECOND = 6, TURRET_PULSE_STILL_DEGREES_PER_SECOND = 4, TURRET_PULSE_ENTER_DEGREES_PER_SECOND = 30;
    public static double TURRET_PULSE_OVER_BREAKAWAY_VOLTS = TunedConstants.TURRET_PULSE_OVER_BREAKAWAY_VOLTS, TURRET_PULSE_SECONDS = 0.07, TURRET_PULSE_MIN_SECONDS = 0.03, TURRET_PULSE_MAX_SECONDS = 0.15, TURRET_PULSE_LONGEST_SECONDS = 0.24, TURRET_PULSE_NEAR_END_SECONDS = 0.08;
    public static double TURRET_PULSE_WAIT_SECONDS = TunedConstants.TURRET_PULSE_WAIT_SECONDS;
    //in full-length pushes at 1 deg off; harder ones count up to x4, shorter ones less (TURRET.md)
    public static int TURRET_PULSE_DEAD_ENCODER_PUSHES = 12;
    //step 0.03 -> 0.06: a pulse hold 2-4 deg short near -150 never learned enough in an auto shot's 2.5 s (2028-06-11)
    public static double TURRET_FRICTION_LEARN_STEP_VOLTS = 0.06, TURRET_FRICTION_LEARN_MAX_VOLTS = 0.6, TURRET_PULSE_NOISE_DEGREES = 0.3;
    public static double TURRET_PULSE_SCALE_DEGREES = 1, TURRET_PULSE_MAX_SCALE = 4, TURRET_PULSE_ENTRY_DEGREES = 2.5;
    //a push ends once the encoder has covered this share of the error (0 = off)
    public static double TURRET_PULSE_CUT_SHARE = 0.5;
    public static boolean TURRET_FRICTION_FROM_VELOCITY = true;
    public static boolean TURRET_STRIBECK_FROM_MEASURED = true;

    public static double TURRET_RATE_FEEDFORWARD_SCALE = TunedConstants.TURRET_RATE_FEEDFORWARD_SCALE;

    //stick lead (Systems/Turret/SpinPredictor): the aim-rate feedforward uses the spin the drive's turn command says comes TURRET_STICK_LEAD_SECONDS ahead
    //(the turret's command-to-motion delay). Robot spin = full * turn command after DELAY, lag TAU (fitted, 3 TeleOps 2028-06-11/12)
    //replay of 00:47 on the log-fitted turret: turning median 6.35 -> 5.23 deg, p90 27.2 -> 21.7, all p90 16.5 -> 12.6 (rate only, 0.1 s, own lead off)
    public static boolean TURRET_STICK_LEAD = true, TURRET_STICK_LEAD_KEEPS_RATE_LEAD = false;
    public static double TURRET_STICK_LEAD_SECONDS = 0.1, TURRET_STICK_FULL_SPIN_DEGREES_PER_SECOND = 340, TURRET_STICK_SPIN_TAU_SECONDS = 0.13, TURRET_STICK_SPIN_DELAY_SECONDS = 0.06;
    public static boolean TURRET_AIM_GATE_ENABLED = true;
    public static double TURRET_AIM_GATE_ENTER_DEGREES = 1.5, TURRET_AIM_GATE_HOLD_DEGREES = 2.0;
    public static double TURRET_AIM_GATE_DWELL = 0.06;
    public static double TURRET_AIM_GATE_SMOOTHING = 0.05;
    //TeleOp: the longest a trigger press waits for the turret before feeding anyway
    public static double TURRET_AIM_GATE_MAX_WAIT_SECONDS = 0.4, TURRET_AIM_GATE_MAX_ERROR_DEGREES = 4, TURRET_AIM_GATE_GIVE_UP_SECONDS = 1.2;

    //ELC Encoder V2 quadrature on a motor port, on the 18T shaft (4 turns a turret turn)
    public static double TURRET_ENCODER_TICKS_PER_REV = 4000;

    public static double TURRET_HARD_LIMIT_MARGIN_DEGREES = 5;
    public static double TURRET_END_DECEL_DEGREES_PER_S2 = 900, TURRET_END_LAG_SECONDS = 0.12;
    //toward an end never faster than leaves (degrees left + PAST) for this long: the last volts go on through a loop of up to 0.34 s (TURRET.md). 0 = off
    public static double TURRET_END_LONG_LOOP_SECONDS = 0.37, TURRET_END_PAST_DEGREES = 6;
    //faster than that toward an end: this share of the excess comes off the speed it asks for, so it brakes instead of only coasting down to it
    public static double TURRET_END_BRAKE = 0.5;
    //after a cutoff: re-arms by itself once it has moved this far with no push (encoder alive = it was a jam); won't push back into
    //the jam within FENCE of it until it has moved CLEAR away
    //the ELC Encoder V2's "A" (analog, absolute) output on a hub analog port, RC config name; averaged at INIT
    public static String TURRET_ABSOLUTE_DEVICE_NAME = "turretAbsolute";
    public static int TURRET_ABSOLUTE_SAMPLES = 25;
    //a loop this long with the hub's count back at ~0 = the hub reset (brownout)
    public static double TURRET_HUB_RESET_GAP_MS = 150;
    public static double TURRET_AUTO_REARM_DEGREES = 2, TURRET_JAM_FENCE_DEGREES = 3, TURRET_JAM_CLEAR_DEGREES = 10;
    //Y after a cutoff: one short push, on again only if it counts; the next press pushes the other way (TURRET.md)
    public static double TURRET_KICK_OVER_BREAKAWAY_VOLTS = 2, TURRET_KICK_SECONDS = 0.2, TURRET_KICK_LOOK_SECONDS = 0.2, TURRET_KICK_COUNT_DEGREES = 1, TURRET_KICK_END_DEGREES = 35;
    public static int TURRET_KICKS_ONE_WAY = 3;
    //turn-stop overshoot (evolution T16): lead the aim-rate feedforward by its change over the ~0.12 s delay. 0 = off.
    //Sim on the fitted turret: overshoot 10.8 -> 4.6 deg mean (worst 15.8 -> 8.9), holding unchanged (TurretTurnStopTest)
    //filter 0.6 -> 1 (unfiltered) on the 06-12 turret: Sim turn-stop overshoot mean 2.4 -> 1.0, worst 5.0 -> 3.5 deg, within 2 deg 0.65 -> 0.12 s
    public static double TURRET_FEED_LEAD_SECONDS = 0.12, TURRET_FEED_LEAD_FILTER = 1.0;
    //the lead is off under this aim rate and full from twice it (holding noise is up to ~9 deg/s, turn-stops start at 100-340)
    public static double TURRET_FEED_LEAD_MIN_DEGREES_PER_SECOND = 12;
    //0 = off; judge the error at position + speed x this (TURRET.md)
    public static double TURRET_PREDICT_SECONDS = 0.033;

    public static double TURRET_FROZEN_ENCODER_OVER_BREAKAWAY_VOLTS = 0.5, TURRET_FROZEN_ENCODER_SECONDS = 0.3;
    public static double TURRET_FROZEN_ENCODER_FAST_OVER_BREAKAWAY_VOLTS = 1.0, TURRET_FROZEN_ENCODER_FAST_SECONDS = 0.22, TURRET_FROZEN_ENCODER_STILL_DEGREES = 0.3;
    //the servos ignore commands for ~1.1 s after an OpMode starts (every log since 2028-05-07): no dead-encoder check until then
    public static double TURRET_SERVO_WAKE_SECONDS = 1.3;
    public static double TURRET_UNCOUNTED_OVER_BREAKAWAY_VOLTS = 1.0;
}
