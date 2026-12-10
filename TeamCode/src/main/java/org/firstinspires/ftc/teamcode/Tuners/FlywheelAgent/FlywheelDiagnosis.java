package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelAgentEngine.Review;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Locale;
import java.util.function.ToDoubleFunction;

public final class FlywheelDiagnosis {

    public static final class Hypothesis {

        public final String id, why;
        public final double strength;
        public final String[] knobs;
        public final double[] values;

        Hypothesis(String id, double strength, String why, String[] knobs, double[] values) {

            this.id = id;
            this.strength = strength;
            this.why = why;
            this.knobs = knobs;
            this.values = values;
        }

        public boolean actionable() {
            return knobs.length > 0;
        }

        public String change() {

            StringBuilder b = new StringBuilder();
            for (int k = 0; k < knobs.length; k++) {
                b.append(k > 0 ? ", " : "").append(knobs[k]);
                b.append(knobs[k].equals("offset") ? (values[k] > 0 ? " up" : " down") : String.format(Locale.US, " -> %.4g", values[k]));
            }
            return b.length() > 0 ? b.toString() : "nothing to change";
        }
    }

    private final List<Hypothesis> out = new ArrayList<>();
    private final ToDoubleFunction<String> get;
    private final BurstEvidence e;
    private final double band;

    private FlywheelDiagnosis(BurstEvidence e, double band, ToDoubleFunction<String> get) {

        this.e = e;
        this.band = band;
        this.get = get;
    }

    //every cause that fits what you saw and what the wheel did, strongest first; info-only ones (nothing to change) included
    public static List<Hypothesis> diagnose(Review review, BurstEvidence e, double band, ToDoubleFunction<String> get) {

        FlywheelDiagnosis d = new FlywheelDiagnosis(e, band, get);
        switch (review) {
            case TOO_HIGH:
                d.tooHigh();
                break;
            case TOO_LOW:
                d.tooLow();
                break;
            case FIRST_BALL_TOO_HIGH:
                d.firstHigh();
                break;
            case LAST_BALL_TOO_LOW:
                d.lastLow();
                break;
            case FIRST_HIGH_AND_LAST_LOW:
                d.firstHigh();
                d.lastLow();
                d.burstSags();
                break;
            case EVERYTHING_INACCURATE:
                d.scattered();
                break;
            default:
                break;
        }
        Collections.sort(d.out, (a, b) -> Double.compare(b.strength, a.strength));
        return d.out;
    }

    private double v(String k) {
        return get.applyAsDouble(k);
    }

    private static String[] knobs(String... k) {
        return k;
    }

    private static double[] vals(double... x) {
        return x;
    }

    private void add(String id, double strength, String why, String[] knobs, double[] values) {
        if (strength > 0) out.add(new Hypothesis(id, strength, why, knobs, values));
    }

    private boolean fast(double x) {
        return x > 0.4 * band;
    }

    private boolean slow(double x) {
        return x < -0.4 * band;
    }

    private void outOfPower() {

        double sat = e.share(e.saturatedSeconds);
        if (sat > 0.4) add("target_up_for_sag", 2.5 * sat, String.format(Locale.US, "the motor is maxed %.0f%% of the dip, so the sag (%.0f) can't shrink: start faster so the sagged balls still arrive fast enough", 100 * sat, -e.sagDepth), knobs("offset"), vals(1));
        if (sat > 0.4) add("out_of_power", 3 * sat, String.format(Locale.US, "the motor was at full power %.0f%% of the burst (%.1f V): no gain can push harder. Slower feeding, a fresh battery, a second motor or a lower table speed", 100 * sat, e.volts), knobs(), vals());
    }

    private void tooHigh() {

        double mean = e.mean();
        if (!fast(mean) && (e.allSeen() || e.sagDepth > -band)) {
            add("target_high", 2, String.format(Locale.US, "the balls met the wheel on speed (mean %+.0f) yet flew high: the speed for this distance is too high", mean), knobs("offset"), vals(-1));
            return;
        }
        if (e.preBias > 8) add("kv_high", 1 + e.preBias / band, String.format(Locale.US, "the wheel already sat %+.0f above target before firing: feedforward too strong", e.preBias), knobs("kv"), vals(v("kv") * (1 - Math.min(0.05, e.preBias / 1500))));
        if (e.preBias > 8 && e.iOpen > 0.1) add("integral_high", 1 + e.iOpen, String.format(Locale.US, "the integral was holding +%.2f V when it fired: it pushes the wheel over", e.iOpen), knobs("ki_close"), vals(v("ki_close") * 0.7));
        if (fast(e.openError)) add("spin_overshoot", 1 + e.openError / band, String.format(Locale.US, "it fired while still %+.0f over from spinning up: spin-up overshoots", e.openError), knobs("kp_far", "kd"), vals(v("kp_far") * 0.85, Math.max(v("kd"), 1e-5) * 1.3));
        if (v("burst_push") > 0 && e.laterMean() > e.first()) add("push_high", 1 + e.laterMean() / band, String.format(Locale.US, "later balls hotter (%+.0f) than the first (%+.0f): the burst push overcorrects", e.laterMean(), e.first()), knobs("burst_push"), vals(Math.max(0, v("burst_push") - 0.15)));
        if (v("burst_lift") > 0) add("lift_high", 0.8, "the burst lift raises every ball's speed", knobs("burst_lift"), vals(Math.max(0, v("burst_lift") - 0.1)));
        if (v("pre_kick") > 0 && e.first() > e.laterMean()) add("kick_high", 0.9, "the first ball is the hottest and the pre-kick adds to it", knobs("pre_kick"), vals(Math.max(0, v("pre_kick") - 0.2)));
        add("kp_close_hot", 0.5 + Math.max(0, e.settleOver) / 60, String.format(Locale.US, "recoveries overshoot (+%.0f after the burst): kp_close too strong", e.settleOver), knobs("kp_close"), vals(v("kp_close") * 0.85));
    }

    private void tooLow() {

        double mean = e.mean();
        if (!e.allSeen() && e.sagDepth < -band) mean = Math.min(mean, e.sagDepth / 2);
        if (!slow(mean)) {
            add("target_low", 2, String.format(Locale.US, "the balls met the wheel on speed (mean %+.0f) yet fell short: the speed for this distance is too low", mean), knobs("offset"), vals(1));
            return;
        }
        outOfPower();
        if (e.preBias < -8) add("kv_low", 1 - e.preBias / band, String.format(Locale.US, "the wheel already sat %+.0f under target before firing: feedforward too weak", e.preBias), knobs("kv"), vals(v("kv") * (1 + Math.min(0.05, -e.preBias / 1500))));
        if (e.preBias < -8 && e.iPeak < 0.1) add("integral_weak", 1.2, String.format(Locale.US, "it held %+.0f under and the integral only reached %.2f V: ki_close too weak to remove the bias", e.preBias, e.iPeak), knobs("ki_close"), vals(Math.max(v("ki_close"), 5e-4) * 1.5));
        sagFixes(mean);
    }

    private void sagFixes(double symptom) {

        double far = e.share(e.farSeconds), clamp = e.share(e.clampSeconds), sag = -e.sagDepth;
        double step = 1 + Math.max(0.1, Math.min(0.5, 0.12 * Math.abs(symptom) / band));
        if (far > 0.1 && v("kp_far") < 1.05 * v("kp_close")) {
            add("weak_far_gain", 1 + far + sag / (4 * band), String.format(Locale.US, "the sag reached %.0f, past p_switch %.0f, for %.0f%% of the burst, where the weaker kp_far (%.4g < kp_close %.4g) takes over", sag, v("p_switch"), 100 * far, v("kp_far"), v("kp_close")), knobs("kp_far"), vals(v("kp_far") * step));
            add("p_switch_low", 0.9 + far, String.format(Locale.US, "move p_switch past the %.0f sag so kp_close keeps recovering it", sag), knobs("p_switch"), vals(sag + 20));
        }
        if (clamp > 0.15 && e.share(e.saturatedSeconds) < 0.3) add("p_clamped", 1 + 2 * clamp, String.format(Locale.US, "the P push sat at max_p %.0f%% of the burst with power to spare: max_p is the limit", 100 * clamp), knobs("max_p"), vals(Math.min(12, v("max_p") * 1.3)));
        add("kp_close_weak", 0.7 - 0.25 * symptom / band, String.format(Locale.US, "the wheel recovers too slowly between balls (sag %.0f): kp_close too weak", sag), knobs("kp_close"), vals(v("kp_close") * step));
        add("push_low", 0.6 + 0.3 * Math.max(0, e.first() - e.last()) / band, String.format(Locale.US, "each ball takes speed faster than feedback returns it (%+.0f -> %+.0f): push ahead through the burst", e.first(), e.last()), knobs("burst_push"), vals(Math.min(1.2, v("burst_push") + 0.1 + 0.1 * (step - 1) / 0.5)));
        if (e.iPeak < 0.1 && e.fireSeconds > 0.4) add("integral_absent", 0.5, "the integral barely moved during the burst: a little more ki_close can carry a long burst", knobs("ki_close"), vals(Math.max(v("ki_close"), 5e-4) * 1.4));
    }

    private void firstHigh() {

        double first = e.first();
        if (!fast(first) && e.allSeen()) {
            if (e.laterMean() > 0.2 * band) add("first_on_speed_room", 1.5, String.format(Locale.US, "the first ball met the wheel on speed (%+.0f) yet flew high; later balls have room (%+.0f): lowering the target a little", first, e.laterMean()), knobs("offset"), vals(-1));
            else add("first_on_speed", 0.5, String.format(Locale.US, "the first ball met the wheel on speed (%+.0f) yet flew high and later balls have no room: it flies hotter at the same speed, and the v1 flywheel can't aim the first ball alone", first), knobs(), vals());
            return;
        }
        if (fast(e.openError) || e.spinOver > band) add("spin_overshoot", 1.5 + e.openError / band, String.format(Locale.US, "it opened %+.0f over the target (spin-up overshoot %.0f): the first ball got the overshoot", e.openError, e.spinOver), knobs("kp_far", "kd"), vals(v("kp_far") * 0.85, Math.max(v("kd"), 1e-5) * 1.3));
        if (fast(e.openError)) add("fire_too_soon", 1.1, "it fired before the overshoot settled: wait longer on speed before opening", knobs("spin_settle"), vals(Math.min(1, v("spin_settle") + 0.15)));
        if (v("pre_kick") > 0) add("kick_high", 1 + v("pre_kick"), String.format(Locale.US, "the pre-kick (%.2f V) speeds the wheel up right before the first ball", v("pre_kick")), knobs("pre_kick"), vals(Math.max(0, v("pre_kick") - 0.2)));
        if (e.iOpen > 0.1) add("integral_wound", 1 + e.iOpen, String.format(Locale.US, "the integral held +%.2f V at the open (wound up during spin-up)", e.iOpen), knobs("i_switch"), vals(Math.max(20, v("i_switch") * 0.7)));
    }

    private void lastLow() {

        double last = e.allSeen() ? e.last() : Math.min(e.last(), e.sagDepth / 2);
        if (!slow(last)) {
            add("last_on_speed", 1, String.format(Locale.US, "the last ball met the wheel on speed (%+.0f) yet fell short: lifting the burst's aim", last), knobs("burst_lift"), vals(Math.min(0.7, v("burst_lift") + 0.1)));
            return;
        }
        outOfPower();
        sagFixes(last);
    }

    private void burstSags() {
        add("burst_sags", 1.2 + (e.first() - e.last()) / (2 * band), String.format(Locale.US, "the wheel falls from %+.0f at the first ball to %+.0f at the last: less kick at the start, more push through the burst", e.first(), e.last()), knobs("pre_kick", "burst_push"), vals(Math.max(0, v("pre_kick") - 0.1), Math.min(1.2, v("burst_push") + 0.15)));
    }

    private void scattered() {

        double spread = e.spread();
        if (spread <= 0.6 * band) {
            add("not_flywheel", 1, String.format(Locale.US, "the wheel was steady between balls (spread %.0f): the scatter is the balls, the feed or the aim, not the flywheel", spread), knobs(), vals());
            return;
        }
        if (e.settleFlips >= 2) add("hunting", 1 + 0.3 * e.settleFlips, String.format(Locale.US, "after the burst the wheel swung across the target %d times: it hunts, so more damping and a softer kp_close", e.settleFlips), knobs("kd", "kp_close"), vals(Math.max(v("kd"), 1e-5) * 1.3, v("kp_close") * 0.9));
        if (e.settleOver > 20 && e.iEnd - (Double.isNaN(e.iOpen) ? 0 : e.iOpen) > 0.1) add("windup", 1.2, String.format(Locale.US, "the integral grew %.2f V through the burst and threw the wheel %+.0f over after: windup", e.iEnd - e.iOpen, e.settleOver), knobs("ki_smash", "i_switch"), vals(v("ki_smash") * 0.5, Math.max(20, v("i_switch") * 0.7)));
        if (e.settleOver > 25) add("kp_close_hot", 0.9, String.format(Locale.US, "recoveries overshoot (+%.0f): kp_close too strong", e.settleOver), knobs("kp_close"), vals(v("kp_close") * 0.85));
        if (-e.sagDepth > 2 * band) add("kp_close_weak", 0.8, String.format(Locale.US, "deep sags (%.0f) make every ball different: kp_close too weak", -e.sagDepth), knobs("kp_close"), vals(v("kp_close") * 1.15));
    }
}
