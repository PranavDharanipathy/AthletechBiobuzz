package org.firstinspires.ftc.teamcode.Systems.Turret;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;

//what TurretBase does to the controller's volts before the servos: hard limit past the travel, dead-encoder cutoff (latches),
//capped push until the encoder has counted once. Pure Java: the Sim runs this exact code (no copies)
public final class TurretSafety {

    public boolean frozen, counted, justWoke;
    //NaN = ShooterConstants.TURRET_TICKS_PER_DEGREE (a Sim scenario can run another turret)
    public double tpd = Double.NaN;
    //what the controller learned over TURRET_BREAKAWAY_FRICTION: a stickier turret needs more push before "not moving" means jammed
    public double learnedFriction;
    private boolean wasAwake;
    private double frozenSince = Double.NaN, fastSince = Double.NaN, lastVolts, lastPosition = Double.NaN, firstPosition = Double.NaN, firstTime = Double.NaN, stillFrom = Double.NaN;

    //the driver saw the turret is free (a snag cleared) and asks for it back: the cutoff can't tell a jam from an unplugged encoder,
    //so it latches by itself and only a person re-arms it (2028-06-10: one snag at +27 deg left the turret dead for 6.5 min)
    public void rearm() {

        frozen = false;
        frozenSince = fastSince = Double.NaN;
        stillFrom = Double.NaN;
        jamPosition = Double.NaN;
        rearms++;
    }

    public int rearms, autoRearms;
    private double jamPosition = Double.NaN, jamSign;

    //a new count origin (TeleOp continuing an auto's turret)
    public void rebase() {

        firstPosition = Double.NaN;
        lastPosition = Double.NaN;
        stillFrom = Double.NaN;
    }

    public double apply(double now, double volts, double position, int pulsesWithoutCounts) {

        double tpd = this.tpd == this.tpd ? this.tpd : ShooterConstants.TURRET_TICKS_PER_DEGREE, margin = TurretConstants.TURRET_HARD_LIMIT_MARGIN_DEGREES;
        double deg = ShooterConstants.TURRET_AIM_DIRECTION * position / tpd, outward = ShooterConstants.TURRET_AIM_DIRECTION * volts;
        if ((deg > ShooterConstants.MAX_TURRET_POSITION_IN_DEGREES + margin && outward > 0) || (deg < ShooterConstants.MIN_TURRET_POSITION_IN_DEGREES - margin && outward < 0)) volts = 0;
        if (Double.isNaN(firstPosition)) firstPosition = position;
        if (Double.isNaN(firstTime)) firstTime = now;
        if (Math.abs(position - firstPosition) >= 3) counted = true;
        boolean awake = now - firstTime >= TurretConstants.TURRET_SERVO_WAKE_SECONDS;
        justWoke = awake && !wasAwake;
        wasAwake = awake;
        //"not moving" = within STILL of where it last moved from: an exact-equality test was defeated by the encoder's +-1 tick flicker
        //(2028-06-10 WIPTest: jammed at -7.5 deg, pushed -5.7 V for 3+ s, never cut)
        boolean still = stillFrom == stillFrom && Math.abs(position - stillFrom) <= TurretConstants.TURRET_FROZEN_ENCODER_STILL_DEGREES * tpd;
        if (!still) stillFrom = position;
        double push = Math.abs(lastVolts);
        double breakaway = TurretConstants.TURRET_BREAKAWAY_FRICTION + MathUtil.clamp(learnedFriction, 0, TurretConstants.TURRET_FRICTION_LEARN_MAX_VOLTS);
        if (!awake || !still || push < breakaway + TurretConstants.TURRET_FROZEN_ENCODER_OVER_BREAKAWAY_VOLTS) frozenSince = Double.NaN;
        else if (Double.isNaN(frozenSince)) frozenSince = now;
        else if (now - frozenSince >= TurretConstants.TURRET_FROZEN_ENCODER_SECONDS) frozen = true;
        //a strong push always counts within ~0.15 s of rest (logs: 110-130 ms): a dead encoder mid-move is cut before full speed
        if (!awake || !still || push < breakaway + TurretConstants.TURRET_FROZEN_ENCODER_FAST_OVER_BREAKAWAY_VOLTS) fastSince = Double.NaN;
        else if (Double.isNaN(fastSince)) fastSince = now;
        else if (now - fastSince >= TurretConstants.TURRET_FROZEN_ENCODER_FAST_SECONDS) frozen = true;
        if (awake && pulsesWithoutCounts >= TurretConstants.TURRET_PULSE_DEAD_ENCODER_PUSHES) frozen = true;
        double cap = breakaway + TurretConstants.TURRET_UNCOUNTED_OVER_BREAKAWAY_VOLTS;
        if (!counted) volts = MathUtil.clamp(volts, -cap, cap);
        if (frozen && jamPosition != jamPosition) { //exact ok: NaN test
            jamPosition = position;
            jamSign = Math.signum(lastVolts);
        }
        //moved by the robot or a hand while nothing pushed it: the encoder is alive, so it was a jam (2028-06-11: a stall at -179.4 deg
        //latched the turret off for 90 s while it kept counting). Back on, but not into the jam until it has moved well clear
        if (frozen && Math.abs(position - jamPosition) >= TurretConstants.TURRET_AUTO_REARM_DEGREES * tpd) {
            frozen = false;
            frozenSince = fastSince = Double.NaN;
            stillFrom = Double.NaN;
            autoRearms++;
        }
        if (!frozen && jamPosition == jamPosition) { //exact ok: NaN test
            double into = jamSign * (position - jamPosition);
            if (into < -TurretConstants.TURRET_JAM_CLEAR_DEGREES * tpd) jamPosition = Double.NaN;
            else if (into > -TurretConstants.TURRET_JAM_FENCE_DEGREES * tpd && Math.signum(volts) == jamSign) volts = 0;
        }
        if (frozen) volts = 0;
        lastVolts = volts;
        lastPosition = position;
        return volts;
    }

    public double getLastVolts() {
        return lastVolts;
    }
}
