package org.firstinspires.ftc.teamcode.Systems.Turret;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;

public class TurretController {

    public double kpFar, kpClose, pSwitch;
    public double kiFar, kiClose, iCloseZone, iZone, kISmash, minI, maxI;
    public double kdFar, kdClose, dSwitch, dMin, dMax, kDFilter;
    public double kVelocityFilter;
    public double kHold, holdDecay;
    public double gain;
    public double kStatic, kCoulomb, stribeckVelocity, frictionDeadband, frictionRelease, frictionRamp;
    public boolean pulseEnabled;
    public double pulseNoise, pulseScale, pulseEntryZone, pulseZone, pulseAimRate, pulseOverBreakaway, pulseSeconds, pulseMin, pulseMax, pulseWait, pulseStillVelocity, pulseEnterVelocity;
    public boolean frictionFromVelocity, stribeckFromMeasured;
    public double travelMin = Double.NEGATIVE_INFINITY, travelMax = Double.POSITIVE_INFINITY, endDecel, endLag, endLongLoop, endMargin, endBrake;
    public double feedLead, feedLeadFilter, feedLeadMinRate, predict;

    public double p, i, d, f, v, s, positionalVelocity;
    public boolean pulsing;
    public double pulseLength = Double.NaN;
    public double frictionTrim, frictionTrimStep, frictionTrimMax;
    public int pulsesWithoutCounts;
    private double blindPushes;

    private double integral, prevError, filteredDerivative, lastPosition, measuredVelocity, lastTravel = Double.NaN, travelAccel;
    private boolean first = true, held, pulseOn, pulsed;
    //a working one moves ~0.15 s after the push
    private static final double SLOWED_STILL_SECONDS = 0.2;
    private double slowedStill;
    private double clock, pulseUntil, waitUntil, pulseFrom, pulseSign, pulseError, tpd = 1;

    public void applyConstants(double tpd) {

        this.tpd = tpd;
        kpFar = TurretConstants.TURRET_KP_FAR;
        kpClose = TurretConstants.TURRET_KP_CLOSE;
        pSwitch = TurretConstants.TURRET_P_SWITCH_DEGREES * tpd;
        kiFar = TurretConstants.TURRET_KI_FAR;
        kiClose = TurretConstants.TURRET_KI_CLOSE;
        iCloseZone = TurretConstants.TURRET_I_CLOSE_DEGREES * tpd;
        iZone = TurretConstants.TURRET_I_ZONE_DEGREES * tpd;
        kISmash = TurretConstants.TURRET_KI_SMASH;
        minI = -TurretConstants.TURRET_MAX_I;
        maxI = TurretConstants.TURRET_MAX_I;
        kdFar = TurretConstants.TURRET_KD_FAR;
        kdClose = TurretConstants.TURRET_KD_CLOSE;
        dSwitch = TurretConstants.TURRET_D_SWITCH_DEGREES * tpd;
        dMin = TurretConstants.TURRET_D_MIN_DEGREES * tpd;
        dMax = TurretConstants.TURRET_D_MAX_DEGREES * tpd;
        kDFilter = TurretConstants.TURRET_D_FILTER;
        kVelocityFilter = TurretConstants.TURRET_VELOCITY_FILTER;
        kHold = TurretConstants.TURRET_K_HOLD_VOLTS;
        holdDecay = TurretConstants.TURRET_HOLD_DECAY_DEGREES * tpd;
        gain = TurretConstants.TURRET_GAIN;
        kStatic = TurretConstants.TURRET_BREAKAWAY_FRICTION;
        kCoulomb = TurretConstants.TURRET_KINETIC_FRICTION;
        stribeckVelocity = TurretConstants.TURRET_STRIBECK_DEGREES_PER_SECOND * tpd;
        frictionDeadband = TurretConstants.TURRET_FRICTION_DEADBAND_DEGREES * tpd;
        frictionRelease = TurretConstants.TURRET_FRICTION_RELEASE_DEGREES * tpd;
        frictionRamp = TurretConstants.TURRET_FRICTION_RAMP_DEGREES_PER_SECOND * tpd;
        pulseEnabled = TurretConstants.TURRET_PULSE_ENABLED;
        pulseZone = TurretConstants.TURRET_PULSE_ZONE_DEGREES * tpd;
        pulseNoise = TurretConstants.TURRET_PULSE_NOISE_DEGREES * tpd;
        pulseScale = TurretConstants.TURRET_PULSE_SCALE_DEGREES * tpd;
        pulseEntryZone = TurretConstants.TURRET_PULSE_ENTRY_DEGREES * tpd;
        pulseAimRate = TurretConstants.TURRET_PULSE_AIM_RATE_DEGREES_PER_SECOND * tpd;
        pulseOverBreakaway = TurretConstants.TURRET_PULSE_OVER_BREAKAWAY_VOLTS;
        frictionTrimStep = TurretConstants.TURRET_FRICTION_LEARN_STEP_VOLTS;
        frictionTrimMax = TurretConstants.TURRET_FRICTION_LEARN_MAX_VOLTS;
        pulseSeconds = TurretConstants.TURRET_PULSE_SECONDS;
        pulseMin = TurretConstants.TURRET_PULSE_MIN_SECONDS;
        pulseMax = TurretConstants.TURRET_PULSE_MAX_SECONDS;
        if (pulseLength != pulseLength) pulseLength = pulseSeconds;
        pulseWait = TurretConstants.TURRET_PULSE_WAIT_SECONDS;
        pulseStillVelocity = TurretConstants.TURRET_PULSE_STILL_DEGREES_PER_SECOND * tpd;
        pulseEnterVelocity = TurretConstants.TURRET_PULSE_ENTER_DEGREES_PER_SECOND * tpd;
        frictionFromVelocity = TurretConstants.TURRET_FRICTION_FROM_VELOCITY;
        stribeckFromMeasured = TurretConstants.TURRET_STRIBECK_FROM_MEASURED;
        double a = ShooterConstants.TURRET_AIM_DIRECTION * ShooterConstants.MIN_TURRET_POSITION_IN_DEGREES * tpd, b = ShooterConstants.TURRET_AIM_DIRECTION * ShooterConstants.MAX_TURRET_POSITION_IN_DEGREES * tpd;
        travelMin = Math.min(a, b);
        travelMax = Math.max(a, b);
        endDecel = TurretConstants.TURRET_END_DECEL_DEGREES_PER_S2 * tpd;
        endLag = TurretConstants.TURRET_END_LAG_SECONDS;
        endLongLoop = TurretConstants.TURRET_END_LONG_LOOP_SECONDS;
        endMargin = TurretConstants.TURRET_END_PAST_DEGREES * tpd;
        endBrake = TurretConstants.TURRET_END_BRAKE;
        feedLead = TurretConstants.TURRET_FEED_LEAD_SECONDS;
        feedLeadFilter = TurretConstants.TURRET_FEED_LEAD_FILTER;
        feedLeadMinRate = TurretConstants.TURRET_FEED_LEAD_MIN_DEGREES_PER_SECOND * tpd;
        predict = TurretConstants.TURRET_PREDICT_SECONDS;
    }

    public void reset() {

        integral = 0;
        filteredDerivative = 0;
        positionalVelocity = 0;
        measuredVelocity = 0;
        lastTravel = Double.NaN;
        travelAccel = 0;
        slowedStill = 0;
        held = false;
        endPulses();
        first = true;
    }

    public double update(double dt, double target, double travelVelocity, double position) {

        if (!first && dt > 0) measuredVelocity = (position - lastPosition) / dt;
        //it moves ~0.08 s after a command (19:15 replay): judge the error where it will be by then, so braking starts that much sooner
        double error = target - (position + predict * measuredVelocity);
        lastPosition = position;
        double magnitude = Math.abs(error);
        if (dt > 0) clock += dt;

        //a big move hands over only close in or once it has really stopped: entering at 8 deg / 30 deg/s left it 4-6 deg short to pulses (autos 2028-06-11)
        boolean pulseEntry = magnitude <= pulseEntryZone ? Math.abs(measuredVelocity) < pulseEnterVelocity : Math.abs(measuredVelocity) < pulseStillVelocity;
        if (pulseEnabled && !first && magnitude <= pulseZone && Math.abs(travelVelocity) < pulseAimRate && (pulsing || pulseEntry)) return pulse(error, magnitude, position);
        //a push that threw it out of the pulse zone was never judged, so it was never shortened: the same 10 deg throw every time it settled
        //(auto 2028-06-12 02:24 after the park, TurretTrimRecoveryTest). Judge it as it leaves: shortest push, trim one step down (Sim: also cut
        //the slippery-turret lurches 12 -> 6-8 deg in TurretBatteryTest; halving instead recovered better but left those at 12)
        //only a real throw: past the target, on the far side, out of the zone (a hop of the aim also ends pulsing and isn't an overshoot)
        if (pulsing && pulsed && magnitude > pulseZone && Math.signum(error) == -pulseSign) {
            pulseLength = pulseMin;
            frictionTrim = Math.max(-frictionTrimMax, frictionTrim - frictionTrimStep);
        }
        endPulses();

        p = (magnitude < pSwitch ? kpClose : kpFar) * error;

        double ki = magnitude > iZone ? 0 : magnitude < iCloseZone ? kiClose : kiFar;
        if (!first && dt > 0) integral += 0.5 * (prevError + error) * dt;
        if (Math.signum(error) != Math.signum(prevError)) integral *= kISmash;
        if (ki > 0) integral = clamp(integral, minI / ki, maxI / ki);
        i = ki * integral;

        double kd = magnitude < dSwitch ? kdClose : kdFar;
        double rawDerivative = !first && dt > 0 ? (error - prevError) / dt : 0;
        filteredDerivative = (1 - kDFilter) * filteredDerivative + kDFilter * rawDerivative;
        d = dt > 0 && magnitude >= dMin && magnitude <= dMax ? kd * filteredDerivative : 0;

        f = kHold * Math.signum(error) * (1 - Math.exp(-magnitude / holdDecay));

        positionalVelocity = (1 - kVelocityFilter) * positionalVelocity + kVelocityFilter * (p + i + d);
        if (dt > 0 && lastTravel == lastTravel) travelAccel += feedLeadFilter * ((travelVelocity - lastTravel) / dt - travelAccel); //exact ok: NaN test
        lastTravel = travelVelocity;
        //the robot's spin reaches the turret ~0.1 s late: lead the fed-forward rate by how fast it is changing, never past zero
        double led = travelVelocity;
        if (feedLead > 0) {
            //only on real turns: on a slow, noisy aim rate (holding) the lead only amplified the noise into volt flips (TurretTurnStopTest);
            //fades in from feedLeadMinRate to twice that
            double fade = feedLeadMinRate > 0 ? clamp(Math.abs(travelVelocity) / feedLeadMinRate - 1, 0, 1) : 1;
            led = travelVelocity + fade * feedLead * travelAccel;
            if (led * travelVelocity < 0) led = 0;
        }
        double targetVelocity = positionalVelocity + led;
        if (endDecel > 0 && targetVelocity != 0) {
            double left = targetVelocity > 0 ? travelMax - position : position - travelMin;
            double room = left - Math.abs(measuredVelocity) * endLag;
            double cap = Math.sqrt(2 * endDecel * Math.max(0, room));
            //one loop of ~0.3 s (9 in 293000, logs) keeps these volts going: never faster than leaves room for that
            if (endLongLoop > 0) {
                double slow = Math.max(0, left + endMargin) / endLongLoop;
                //pushed like that and it hasn't moved: 10-22 deg before an end that's too weak to start a stiff turret, and for the cutoff to see a
                //dead encoder, so it pushed on into the chain for good (evolution T44)
                boolean stuck = Math.abs(measuredVelocity) < pulseStillVelocity && Math.abs(targetVelocity) > slow;
                slowedStill = stuck && dt > 0 ? slowedStill + dt : 0;
                if (slowedStill > SLOWED_STILL_SECONDS) slow = Math.max(slow, (TurretConstants.TURRET_FROZEN_ENCODER_OVER_BREAKAWAY_VOLTS + 0.05) * gain);
                cap = Math.min(cap, slow);
            }
            double way = Math.signum(targetVelocity);
            if (Math.abs(targetVelocity) > cap) targetVelocity = way * (cap - endBrake * Math.max(0, way * measuredVelocity - cap));
        }
        v = gain > 0 ? targetVelocity / gain : 0;

        boolean still = Math.abs(travelVelocity) < stribeckVelocity;
        held = still && (magnitude <= frictionDeadband || held && magnitude <= Math.max(frictionDeadband, frictionRelease));
        double sign = held ? 0 : Math.signum(frictionFromVelocity ? targetVelocity : error);
        double slip = stribeckFromMeasured ? measuredVelocity : targetVelocity;
        double stribeck = stribeckVelocity > 0 ? Math.exp(-(slip / stribeckVelocity) * (slip / stribeckVelocity)) : 0;
        double moving = frictionRamp > 0 ? Math.min(1, Math.abs(targetVelocity) / frictionRamp) : 1;
        double ks = kStatic + frictionTrim, kc = kStatic > 0 ? kCoulomb * ks / kStatic : kCoulomb;
        s = kc * sign * moving + (ks - kc * moving) * sign * stribeck;

        prevError = error;
        first = false;
        return v + s + f;
    }

    private double pulse(double error, double magnitude, double position) {

        if (!pulsing) waitUntil = clock + pulseWait;
        //a push that has already covered its share of the error is cut: a 0.42 s push learned at the sticky chain end threw it 36 deg at the
        //free end (auto 2028-06-12 03:23, 20.0 s); it keeps moving ~0.1 s after the cut anyway
        if (pulseOn && TurretConstants.TURRET_PULSE_CUT_SHARE > 0 && pulseSign * (position - pulseFrom) >= TurretConstants.TURRET_PULSE_CUT_SHARE * pulseError) pulseUntil = clock;
        if (pulseOn && clock >= pulseUntil) {
            pulseOn = false;
            waitUntil = clock + pulseWait;
        }
        boolean still = Math.abs(measuredVelocity) < pulseStillVelocity;
        if (!pulseOn && clock >= waitUntil && still) {
            if (pulsed) {
                double moved = pulseSign * (position - pulseFrom);
                if (position == pulseFrom) blindPushes += clamp(pulseError / pulseScale, 1, TurretConstants.TURRET_PULSE_MAX_SCALE) * pulseLength / pulseMax; //exact ok: "no count at all" is what a dead encoder is; a creeping live one must not count
                else blindPushes = 0;
                pulsesWithoutCounts = (int) blindPushes;
                //a full-length push that only creeps is too weak as well: "didn't move at all" alone never fired on a sticky turret
                //(Sim, measured sudoxE turret, friction x1.15: trim stayed 0 with the turret 6 deg off)
                if (moved < 0.25 * pulseError && pulseLength >= pulseMax) frictionTrim = Math.min(frictionTrimMax, frictionTrim + frictionTrimStep);
                boolean overshot = moved > pulseError + frictionDeadband;
                if (overshot && pulseLength <= pulseMin) frictionTrim = Math.max(-frictionTrimMax, frictionTrim - frictionTrimStep);
                //encoder jitter (+-0.2 deg) read as "moved a little": lengths crept up 1.1x and the trim never learned, 2-4 deg short for 2 s (autos 2028-06-11)
                //then toward the length that would have covered it (sqrt: it accelerates, so distance grows ~ length^2): 1.1x took 2+ s for 4 deg
                if (moved <= pulseNoise) pulseLength *= 1.25;
                else if (overshot) pulseLength *= 0.75;
                else if (moved < 0.5 * pulseError) pulseLength *= clamp(Math.sqrt(pulseError / moved), 1.1, 2);
                pulseLength = clamp(pulseLength, pulseMin, longest(pulseError));
                pulsed = false;
            }
            if (magnitude > frictionDeadband) {
                pulseOn = pulsed = true;
                pulseFrom = position;
                pulseSign = Math.signum(error);
                pulseError = magnitude;
                boolean outwardNearEnd = pulseSign > 0 ? travelMax - position < pulseZone : position - travelMin < pulseZone;
                pulseUntil = clock + Math.min(pulseLength, outwardNearEnd ? Math.max(pulseMin, TurretConstants.TURRET_PULSE_NEAR_END_SECONDS) : longest(magnitude));
            }
        }
        pulsing = true;
        slowedStill = 0;
        integral = 0;
        positionalVelocity = 0;
        filteredDerivative = 0;
        p = i = d = f = v = 0;
        //harder for a bigger miss: 4 deg short got 0.4-0.9 deg a push and took 2+ s (autos 2028-06-11, TurretStuckShortTest); holds (<= 1 deg) unchanged
        double over = pulseOverBreakaway * clamp(pulseError / pulseScale, 1, TurretConstants.TURRET_PULSE_MAX_SCALE);
        s = pulseOn ? pulseSign * (kStatic + frictionTrim + over) : 0;
        prevError = error;
        first = false;
        return s;
    }

    //a push hard enough for the dead-encoder cutoff to count must end before it trips: 0.6 s ones on a sticky turret were cut as jams
    private double longest(double error) {

        double scale = clamp(error / pulseScale, 1, TurretConstants.TURRET_PULSE_MAX_SCALE), length = pulseMax * scale;
        if (pulseOverBreakaway * scale < TurretConstants.TURRET_FROZEN_ENCODER_OVER_BREAKAWAY_VOLTS) return length;
        return Math.min(length, Math.max(pulseMax, TurretConstants.TURRET_PULSE_LONGEST_SECONDS));
    }

    private void endPulses() {

        pulsing = pulseOn = pulsed = false;
        blindPushes = pulsesWithoutCounts = 0;
        waitUntil = 0;
    }

    private static double clamp(double x, double lo, double hi) {
        return Math.max(lo, Math.min(hi, x));
    }
}
