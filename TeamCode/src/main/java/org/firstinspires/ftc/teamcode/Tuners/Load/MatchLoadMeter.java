package org.firstinspires.ftc.teamcode.Tuners.Load;

import org.firstinspires.ftc.teamcode.Tuners.FlywheelVoltageFilterFit;

import java.util.LinkedHashMap;
import java.util.Locale;
import java.util.Map;

public final class MatchLoadMeter {

    public static final double MOVING_DEG_PER_S = 5;
    public static final double RATE_WINDOW_SECONDS = 0.1;
    public static final double FEED_SETTLE_SECONDS = 0.6;
    public static final double MIN_PLAY_SECONDS = 60;
    public static final double MAX_GAP_SECONDS = 0.5;
    public static final double FLIP_VOLTS = 0.05;

    private static final double Z90 = 1.2815516;
    private static final int RATE_BINS = 300;
    private static final double RATE_LOG_MAX = Math.log(1000);
    private static final int LOOP_BINS = 500;
    private static final int RING = 64;

    public double t, loopMs = Double.NaN, batteryVolts = Double.NaN, currentAmps = Double.NaN;
    public double flywheelTarget, flywheelVelocity;
    public double hubVolts = Double.NaN, hubReadSeconds;
    public double turretTarget = Double.NaN, turretPosition, turretVelocity, turretVolts;
    public boolean turretActive = true, intakeOn, blockerOpen, fiArmDown;

    private final double flywheelMargin, turretTolerance, currentPeriod, currentTau;
    private final double[] times, volts;
    private int samples;
    private double readSum;

    private boolean begun;
    private double lastT, duration;

    private int loopCount;
    private double loopSum, loopWorst;
    private final int[] loopBins = new int[LOOP_BINS];

    private double batteryStart = Double.NaN, batteryMin = Double.POSITIVE_INFINITY, batterySum;
    private int batteryCount;
    private double currentSum, currentMax;
    private int currentCount;

    private double intakeTime, blockerTime, fiArmTime;
    private int intakeBouts, blockerOpens;
    private boolean lastIntake, lastBlocker;

    private double targetSum, targetTime;
    private double lastFlywheelTarget = Double.NaN, lastFeed = Double.NEGATIVE_INFINITY;
    private boolean settled;
    private double holdTime, errSum, errSquares, worstFast, worstSlow, fastTime;

    private final double[] ringT = new double[RING], ringTarget = new double[RING];
    private int ringHead, ringSize;
    private double aimRate;
    private boolean aimMoving, aimSeen;
    private double movingTime, stillTime;
    private int movingBouts, stillBouts;
    private final double[] rateBins = new double[RATE_BINS];

    private final double[] holdStats = new double[4], trackStats = new double[4];
    private double shakeSquares, lastVoltSign;
    private int flips;

    private Map<String, String> results;

    public MatchLoadMeter(int maxSamples, double flywheelMargin, double turretTolerance, double currentPeriod, double currentTau) {

        times = new double[maxSamples];
        volts = new double[maxSamples];
        this.flywheelMargin = flywheelMargin;
        this.turretTolerance = turretTolerance;
        this.currentPeriod = currentPeriod;
        this.currentTau = currentTau;
    }

    public void add() {

        if (results != null) return;
        double dt = begun ? t - lastT : 0;
        begun = true;
        lastT = t;
        if (!(dt > 0) || dt > MAX_GAP_SECONDS) dt = 0;
        duration += dt;

        if (isFinite(loopMs)) {
            loopCount++;
            loopSum += loopMs;
            loopWorst = Math.max(loopWorst, loopMs);
            loopBins[Math.min(LOOP_BINS - 1, Math.max(0, (int) loopMs))]++;
        }
        if (isFinite(batteryVolts) && batteryVolts > 0) {
            if (batteryStart != batteryStart) batteryStart = batteryVolts;
            batteryMin = Math.min(batteryMin, batteryVolts);
            batterySum += batteryVolts;
            batteryCount++;
        }
        if (isFinite(currentAmps)) {
            currentSum += currentAmps;
            currentMax = Math.max(currentMax, currentAmps);
            currentCount++;
        }

        if (intakeOn) intakeTime += dt;
        if (intakeOn && !lastIntake) intakeBouts++;
        lastIntake = intakeOn;
        if (blockerOpen) blockerTime += dt;
        if (blockerOpen && !lastBlocker) blockerOpens++;
        lastBlocker = blockerOpen;
        if (fiArmDown) fiArmTime += dt;

        flywheel(dt);
        if (turretActive && isFinite(turretTarget)) turret(dt);

        if (isFinite(hubVolts) && samples < times.length) {
            times[samples] = t;
            volts[samples] = hubVolts;
            readSum += hubReadSeconds;
            samples++;
        }
    }

    private void flywheel(double dt) {

        if (blockerOpen) lastFeed = t;
        if (!(flywheelTarget > 0)) {
            settled = false;
            lastFlywheelTarget = Double.NaN;
            return;
        }
        targetSum += flywheelTarget * dt;
        targetTime += dt;
        if (!(Math.abs(flywheelTarget - lastFlywheelTarget) <= flywheelMargin)) {
            settled = false;
            lastFlywheelTarget = flywheelTarget;
        }
        double error = flywheelVelocity - flywheelTarget;
        if (!settled && Math.abs(error) <= flywheelMargin) settled = true;
        if (!settled || t - lastFeed < FEED_SETTLE_SECONDS || !(dt > 0)) return;
        holdTime += dt;
        errSum += error * dt;
        errSquares += error * error * dt;
        worstFast = Math.max(worstFast, error);
        worstSlow = Math.min(worstSlow, error);
        if (error > flywheelMargin) fastTime += dt;
    }

    private void turret(double dt) {

        int head = (ringHead + ringSize) % RING;
        if (ringSize == RING) ringHead = (ringHead + 1) % RING;
        else ringSize++;
        ringT[head] = t;
        ringTarget[head] = turretTarget;
        int oldest = ringHead;
        for (int k = ringSize - 1; k >= 0; k--) {
            int i = (ringHead + k) % RING;
            if (t - ringT[i] >= RATE_WINDOW_SECONDS) {
                oldest = i;
                break;
            }
        }
        if (oldest == head || t - ringT[oldest] < RATE_WINDOW_SECONDS) return;
        aimRate = (turretTarget - ringTarget[oldest]) / (t - ringT[oldest]);
        boolean moving = Math.abs(aimRate) > MOVING_DEG_PER_S;
        if (!aimSeen || moving != aimMoving) {
            if (moving) movingBouts++;
            else stillBouts++;
        }
        aimSeen = true;
        aimMoving = moving;
        if (!(dt > 0)) return;

        double error = turretTarget - turretPosition;
        if (moving) {
            movingTime += dt;
            double r = Math.abs(aimRate);
            rateBins[Math.min(RATE_BINS - 1, Math.max(0, (int) (Math.log(Math.max(1, r)) / RATE_LOG_MAX * RATE_BINS)))] += dt;
            stat(trackStats, error, dt);
            return;
        }
        stillTime += dt;
        stat(holdStats, error, dt);
        shakeSquares += turretVelocity * turretVelocity * dt;
        if (Math.abs(turretVolts) > FLIP_VOLTS) {
            double sign = Math.signum(turretVolts);
            if (lastVoltSign != 0 && sign != lastVoltSign) flips++;
            lastVoltSign = sign;
        }
    }

    private void stat(double[] s, double error, double dt) {

        s[0] += dt;
        s[1] += error * error * dt;
        s[2] = Math.max(s[2], Math.abs(error));
        if (Math.abs(error) > turretTolerance) s[3] += dt;
    }

    public Map<String, String> finish() {

        if (results != null) return results;
        Map<String, String> r = new LinkedHashMap<>();
        r.put("seconds", f(duration, 1));
        r.put("valid", Boolean.toString(duration >= MIN_PLAY_SECONDS));
        r.put("loop.mean_ms", f(loopCount == 0 ? Double.NaN : loopSum / loopCount, 1));
        r.put("loop.p95_ms", f(loopQuantile(0.95), 0));
        r.put("loop.worst_ms", f(loopCount == 0 ? Double.NaN : loopWorst, 1));
        r.put("battery.start_v", f(batteryStart, 2));
        r.put("battery.min_v", f(batteryCount == 0 ? Double.NaN : batteryMin, 2));
        r.put("battery.mean_v", f(batteryCount == 0 ? Double.NaN : batterySum / batteryCount, 2));
        r.put("battery.sag_v", f(batteryCount == 0 ? Double.NaN : batteryStart - batteryMin, 2));
        r.put("current.mean_a", f(currentCount == 0 ? Double.NaN : currentSum / currentCount, 2));
        r.put("current.max_a", f(currentCount == 0 ? Double.NaN : currentMax, 2));

        r.put("duty.INTAKE_DUTY", f(duration > 0 ? intakeTime / duration : Double.NaN, 3));
        r.put("duty.INTAKE_CYCLE_SECONDS", f(intakeBouts > 0 ? duration / intakeBouts : Double.NaN, 2));
        r.put("duty.FLYWHEEL_VELOCITY", f(targetTime > 0 ? targetSum / targetTime : Double.NaN, 0));
        double move = movingBouts > 0 ? movingTime / movingBouts : Double.NaN;
        double still = stillBouts > 0 ? stillTime / stillBouts : Double.NaN;
        double p10 = rateQuantile(0.1), p50 = rateQuantile(0.5), p90 = rateQuantile(0.9);
        r.put("duty.turret_move_seconds", f(move, 3));
        r.put("duty.turret_still_seconds", f(still, 3));
        r.put("duty.turret_rate_median", f(p50, 1));
        r.put("duty.turret_rate_sigma", f(p10 > 0 && p90 > 0 ? Math.log(p90 / p10) / (2 * Z90) : Double.NaN, 2));
        r.put("duty.turret_moving_share", f(movingTime + stillTime > 0 ? movingTime / (movingTime + stillTime) : Double.NaN, 3));
        r.put("duty.blocker_open_share", f(duration > 0 ? blockerTime / duration : Double.NaN, 3));
        r.put("duty.blocker_opens_per_min", f(duration > 0 ? blockerOpens * 60 / duration : Double.NaN, 1));
        r.put("duty.fiarm_down_share", f(duration > 0 ? fiArmTime / duration : Double.NaN, 3));

        r.put("flywheel.hold_seconds", f(holdTime, 1));
        r.put("flywheel.mean_error", f(holdTime > 0 ? errSum / holdTime : Double.NaN, 1));
        r.put("flywheel.rms_error", f(holdTime > 0 ? Math.sqrt(errSquares / holdTime) : Double.NaN, 1));
        r.put("flywheel.worst_fast", f(holdTime > 0 ? worstFast : Double.NaN, 0));
        r.put("flywheel.worst_slow", f(holdTime > 0 ? worstSlow : Double.NaN, 0));
        r.put("flywheel.fast_pct", f(holdTime > 0 ? 100 * fastTime / holdTime : Double.NaN, 1));

        put(r, "turret.hold", holdStats);
        r.put("turret.hold_shake_deg_s", f(holdStats[0] > 0 ? Math.sqrt(shakeSquares / holdStats[0]) : Double.NaN, 2));
        r.put("turret.hold_flips_per_s", f(holdStats[0] > 0 ? flips / holdStats[0] : Double.NaN, 2));
        put(r, "turret.track", trackStats);

        FlywheelVoltageFilterFit.Result fit = samples > 0 ? FlywheelVoltageFilterFit.fit(times, volts, samples, readSum / samples, currentPeriod, currentTau) : null;
        r.put("fit.samples", Integer.toString(samples));
        r.put("fit.read_ms", f(samples > 0 ? readSum / samples * 1000 : Double.NaN, 2));
        r.put("fit.FLYWHEEL_VOLTAGE_SAMPLE_PERIOD", f(fit == null ? Double.NaN : fit.samplePeriod, 3));
        r.put("fit.FLYWHEEL_VOLTAGE_FILTER_TAU", f(fit == null ? Double.NaN : fit.filterTau, 3));
        r.put("fit.rms_v", f(fit == null ? Double.NaN : fit.rmsVolts, 4));
        r.put("fit.current_rms_v", f(fit == null ? Double.NaN : fit.currentRmsVolts, 4));
        r.put("fit.sag_v", f(fit == null ? Double.NaN : fit.sagVolts, 2));
        r.put("fit.trusted", Boolean.toString(fit != null && fit.isTrusted() && fit.rmsVolts < fit.currentRmsVolts));
        results = r;
        return r;
    }

    private void put(Map<String, String> r, String name, double[] s) {

        r.put(name + "_seconds", f(s[0], 1));
        r.put(name + "_rms_deg", f(s[0] > 0 ? Math.sqrt(s[1] / s[0]) : Double.NaN, 2));
        r.put(name + "_worst_deg", f(s[0] > 0 ? s[2] : Double.NaN, 1));
        r.put(name + "_off_pct", f(s[0] > 0 ? 100 * s[3] / s[0] : Double.NaN, 1));
    }

    public String report(String title) {

        Map<String, String> r = finish();
        StringBuilder b = new StringBuilder("# ").append(title).append("\n\n");
        if (!Boolean.parseBoolean(r.get("valid"))) b.append("Under ").append((int) MIN_PLAY_SECONDS).append(" s of play: duty not used by `tools/match_load.py apply`.\n\n");
        if (!Boolean.parseBoolean(r.get("fit.trusted"))) b.append("Voltage filter fit not trusted (too little sag or no better than now).\n\n");
        b.append("| key | value |\n|---|---|\n");
        for (Map.Entry<String, String> e : r.entrySet()) b.append("| ").append(e.getKey()).append(" | ").append(e.getValue()).append(" |\n");
        return b.toString();
    }

    public String status() {
        return String.format(Locale.US, "%.0f s played, intake %.0f%%, aim moving %.0f%%, flywheel hold %.0f s, %d volt samples", duration, duration > 0 ? 100 * intakeTime / duration : 0, movingTime + stillTime > 0 ? 100 * movingTime / (movingTime + stillTime) : 0, holdTime, samples);
    }

    public double getSeconds() {
        return duration;
    }

    private double loopQuantile(double q) {

        if (loopCount == 0) return Double.NaN;
        int want = (int) Math.ceil(q * loopCount), seen = 0;
        for (int k = 0; k < LOOP_BINS; k++) {
            seen += loopBins[k];
            if (seen >= want) return k + 1;
        }
        return LOOP_BINS;
    }

    private double rateQuantile(double q) {

        if (!(movingTime > 0)) return Double.NaN;
        double want = q * movingTime, seen = 0;
        for (int k = 0; k < RATE_BINS; k++) {
            seen += rateBins[k];
            if (seen >= want) return Math.exp((k + 0.5) / RATE_BINS * RATE_LOG_MAX);
        }
        return Math.exp(RATE_LOG_MAX);
    }

    private static boolean isFinite(double x) {
        return !Double.isNaN(x) && !Double.isInfinite(x);
    }

    private static String f(double x, int digits) {
        return isFinite(x) ? String.format(Locale.US, "%." + digits + "f", x) : "NaN";
    }
}
