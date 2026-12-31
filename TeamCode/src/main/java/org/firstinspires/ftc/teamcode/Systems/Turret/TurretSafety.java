package org.firstinspires.ftc.teamcode.Systems.Turret;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;

//what TurretBase does to the controller's volts before the servos: hard limit past the travel, dead-encoder cutoff (latches),
//capped push until the encoder has counted once. Pure Java: the Sim runs this exact code (no copies)
public final class TurretSafety {

    private static final double PAUSED_SECONDS = 1;

    public boolean frozen, counted, justWoke;
    //told on the Driver Station when it turns slowly; an encoder counting backwards runs it away from the aim, so that latches off
    public final TurretSpeedCheck speed = new TurretSpeedCheck();
    //NaN = ShooterConstants.TURRET_TICKS_PER_DEGREE (a Sim scenario can run another turret)
    public double tpd = Double.NaN;
    //what the controller learned over TURRET_BREAKAWAY_FRICTION: a stickier turret needs more push before "not moving" means jammed
    public double learnedFriction;
    private boolean wasAwake;
    private double frozenSince = Double.NaN, fastSince = Double.NaN, lastTime = Double.NaN, pushSign, lastVolts, lastPosition = Double.NaN, firstPosition = Double.NaN, firstTime = Double.NaN, stillFrom = Double.NaN;

    //the driver saw the turret is free (a snag cleared) and asks for it back: the cutoff can't tell a jam from an unplugged encoder,
    //so it latches by itself and only a person re-arms it (2028-06-10: one snag at +27 deg left the turret dead for 6.5 min)
    //false = it won't: the encoder counts backwards, off until the OpMode starts again. After a cutoff it is one short push first, and on
    //again only if that counts: at full volts a dead encoder let it go 30-80 deg a press, into the chain in the end
    public boolean rearm() {

        if (speed.backwards) return false;
        rearms++;
        if (frozen) {
            //first away from where it was pushing (off the jam, or back the way a dead encoder let it go), the next press the other way
            if (!kicked) kickSign = pushSign > 0 ? -1 : 1;
            kicking = true;
            kickSince = Double.NaN;
        }
        frozen = false;
        speed.reset();
        frozenSince = fastSince = Double.NaN;
        stillFrom = Double.NaN;
        jamPosition = Double.NaN;
        return true;
    }

    //testing with a short push; tested since the cutoff and nothing counted
    public boolean kicking, kicked;
    private double kickFrom, kickSign, kickSince = Double.NaN, kickLength, kickLast = Double.NaN, kickedSeconds;
    private int kickNet;

    private double kick(double now, double position, double tpd, double breakaway) {

        if (Double.isNaN(kickSince)) {
            if (!mayKick(position / tpd)) kickSign = -kickSign;
            if (!mayKick(position / tpd)) return noCount();
            kickSince = now;
            kickFrom = position;
            kickNet += (int) kickSign;
            //back again for as long as the last one really was: a loop more here and there took a dead one 60 deg away in 15 presses
            double most = TurretConstants.TURRET_KICK_SECONDS;
            kickLength = kickedSeconds * kickSign < 0 ? MathUtil.clamp(Math.abs(kickedSeconds), 0.75 * most, 1.25 * most) : most;
            kickLast = Double.NaN;
        }
        if (kickLast == kickLast) kickedSeconds += kickSign * (now - kickLast); //exact ok: NaN test
        kickLast = Double.NaN;
        if (Math.abs(position - kickFrom) >= TurretConstants.TURRET_KICK_COUNT_DEGREES * tpd) {
            kicking = kicked = false;
            kickNet = 0;
            kickedSeconds = 0;
            return 0;
        }
        double t = now - kickSince;
        if (t < kickLength) {
            kickLast = now;
            return kickSign * (breakaway + TurretConstants.TURRET_KICK_OVER_BREAKAWAY_VOLTS);
        }
        return t < kickLength + TurretConstants.TURRET_KICK_LOOK_SECONDS ? 0 : noCount();
    }

    private double noCount() {

        kicking = false;
        frozen = kicked = true;
        kickSign = -kickSign;
        return 0;
    }

    //not outward near an end, and never many more one way than the other: with a dead encoder nobody knows where it really is
    private boolean mayKick(double degrees) {

        double deg = ShooterConstants.TURRET_AIM_DIRECTION * degrees, out = ShooterConstants.TURRET_AIM_DIRECTION * kickSign;
        boolean nearEnd = out > 0 ? deg > ShooterConstants.MAX_TURRET_POSITION_IN_DEGREES - TurretConstants.TURRET_KICK_END_DEGREES : deg < ShooterConstants.MIN_TURRET_POSITION_IN_DEGREES + TurretConstants.TURRET_KICK_END_DEGREES;
        return !nearEnd && Math.abs(kickNet + kickSign) <= TurretConstants.TURRET_KICKS_ONE_WAY;
    }

    public int rearms, autoRearms;
    private double jamPosition = Double.NaN, jamSign;

    //a new count origin (TeleOp continuing an auto's turret)
    public void rebase() {

        firstPosition = Double.NaN;
        lastPosition = Double.NaN;
        stillFrom = Double.NaN;
        speed.reset();
    }

    public double apply(double now, double volts, double position, int pulsesWithoutCounts) {

        double tpd = this.tpd == this.tpd ? this.tpd : ShooterConstants.TURRET_TICKS_PER_DEGREE, margin = TurretConstants.TURRET_HARD_LIMIT_MARGIN_DEGREES;
        //nobody drove it for a while (the match load paused): the push before that is long over
        if (now - lastTime > PAUSED_SECONDS) {
            lastVolts = 0;
            stillFrom = Double.NaN;
        }
        lastTime = now;
        speed.update(now, lastVolts, position / tpd);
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
        if (push > 0) pushSign = Math.signum(lastVolts);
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
        if (kicking) {
            //its own push is not the controller's: no cutoff while it is out
            frozen = false;
            frozenSince = fastSince = Double.NaN;
            volts = speed.backwards ? 0 : kick(now, position, tpd, breakaway);
        }
        if (frozen && jamPosition != jamPosition) { //exact ok: NaN test
            jamPosition = position;
            if (!kicked) jamSign = Math.signum(lastVolts);
        }
        //moved by the robot or a hand while nothing pushed it: the encoder is alive, so it was a jam (2028-06-11: a stall at -179.4 deg
        //latched the turret off for 90 s while it kept counting). Back on, but not into the jam until it has moved well clear
        if (frozen && Math.abs(position - jamPosition) >= TurretConstants.TURRET_AUTO_REARM_DEGREES * tpd) {
            frozen = kicked = false;
            kickNet = 0;
            kickedSeconds = 0;
            frozenSince = fastSince = Double.NaN;
            stillFrom = Double.NaN;
            autoRearms++;
        }
        if (!frozen && jamPosition == jamPosition) { //exact ok: NaN test
            double into = jamSign * (position - jamPosition);
            if (into < -TurretConstants.TURRET_JAM_CLEAR_DEGREES * tpd) jamPosition = Double.NaN;
            else if (into > -TurretConstants.TURRET_JAM_FENCE_DEGREES * tpd && Math.signum(volts) == jamSign) volts = 0;
        }
        if (frozen || speed.backwards) volts = 0;
        lastVolts = volts;
        lastPosition = position;
        return volts;
    }

    public double getLastVolts() {
        return lastVolts;
    }
}
