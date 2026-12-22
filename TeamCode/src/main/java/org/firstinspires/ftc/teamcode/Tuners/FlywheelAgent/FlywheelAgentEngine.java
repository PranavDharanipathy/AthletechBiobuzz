package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelPIDVSCoefficients;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

//IDENTIFY -> HOLDS (feedforward from steady holds) -> TUNE (steps) -> [wheel only: DONE] -> FEED (spacing, from the wheel) -> LEVEL (target, from the person's counts) -> VERIFY -> DONE.
//Why it is built like this (2028-06-10 run): FLYWHEEL_AGENT.md "Grounding"
public final class FlywheelAgentEngine {

    public interface Feeder {
        void feed(boolean open);
    }

    public enum Stage {
        IDENTIFY, HOLDS, TUNE, READY_WAIT, SPIN, FIRE, SETTLE, REVIEW_WAIT, DONE
    }

    public enum Phase {
        FEED, LEVEL, VERIFY
    }

    public static final class Counts {

        public int in, shortBalls, longBalls, wide;

        public Counts(int in, int shortBalls, int longBalls, int wide) {

            this.in = in;
            this.shortBalls = shortBalls;
            this.longBalls = longBalls;
            this.wide = wide;
        }

        public int total() {
            return in + shortBalls + longBalls + wide;
        }

        public String text() {
            return String.format(Locale.US, "%d in, %d short, %d long, %d wide", in, shortBalls, longBalls, wide);
        }
    }

    public static final double[][] IDENTIFY_PLAN = {{0.35, 1.6}, {0, 1.4}, {0.6, 1.6}, {0, 1.4}, {0.85, 1.6}, {0.5, 1.2}, {0.7, 1.2}, {0, 1.8}};
    private static final double TRIAL_SECONDS = 5.5;
    private static final String[] KNOBS = {"kp_far", "kp_close", "kd", "max_p"};
    private static final double SETTLE_SECONDS = 1.5, QUIET_SECONDS = 1.0;
    //each hold: settle, then average the volts it really takes (power x filtered battery) and the speed
    //each hold: wait until it has sat within HOLD_BAND for HOLD_SETTLED_SECONDS (it can't brake: after IDENTIFY it coasts down for
    //seconds), then average HOLD_AVERAGE_SECONDS; not settled by HOLD_TIMEOUT_SECONDS = not used
    private static final double HOLD_BAND = 25, HOLD_SETTLED_SECONDS = 0.4, HOLD_AVERAGE_SECONDS = 1.2, HOLD_TIMEOUT_SECONDS = 6;

    public double shotVelocity, band = 25, maxSpeed, stepUp = 250, stepDown = 100;
    public int ballsPerBurst = 4, tuneRounds = 3;
    public double fireSeconds = 2.5, spinTimeout = 3;
    public boolean skipIdentify, skipTune;
    //wheel only: IDENTIFY, HOLDS, TUNE, then DONE (no balls, no counting)
    public boolean wheelOnly, skipHolds;
    //feedforward from steady holds (kv, ks): IDENTIFY's open-loop fit left ks 0.61 V, ~0.75 V too much; the observer carried
    //-0.75 V of "load" every match after (TeleOps 2028-06-12). Runs with TUNE (skipTune skips it too)
    public double[] holdSpeeds;
    public double holdKv = Double.NaN, holdKs = Double.NaN, holdFitRms = Double.NaN, voltJitter = Double.NaN;
    public double[] tuneSpeeds;

    //feed spacing: bunched balls all hit a wheel that can't recover in between, and the observer merges contacts closer than
    //sameBall, so per-ball speeds are only real once balls are spaced. Fastest feed whose every ball is seen and within band
    public boolean feedTune, feedTuneDone;
    public double feedVelocity, feedMin = 500, feedMax = 2300, feedSlowdown = 0.75, feedFireSeconds = 5;
    public int feedRepeats = 2, feedSplits = 2;
    public double feedPass = Double.NaN, feedFail = Double.NaN, burstSeconds = Double.NaN;

    //level: the target moves only when the misses lean clearly one way over levelBursts bursts; wide misses never move it
    public boolean levelTune = true;
    public int levelBursts = 2, maxLevelBlocks = 8, verifyBursts = 3;
    public double levelLean = 0.75, levelMinStep = 4;
    public int levelMoves, levelBlocks;

    public final FlywheelPlant plant;
    public final FlywheelIdentifier identifier = new FlywheelIdentifier();
    public final FlywheelPIDVSCoefficients gains;
    public double targetOffset;

    public Stage stage = Stage.IDENTIFY;
    public Phase phase = Phase.FEED;
    public String status = "";
    public final List<String> history = new ArrayList<>();
    public int bursts;
    public double[] ballErrors = new double[16];
    public int balls;
    public double trialCost = Double.NaN, bestCost = Double.NaN, trialNoise = Double.NaN, baselineCost = Double.NaN;
    public int verifyIn, verifyBalls, verifyShort, verifyLong, verifyWide;
    public String thinking = "", result = "";
    public double spinSettle = 0.25;

    private final Flywheel flywheel;
    private final Feeder feeder;
    private double stageStart = Double.NaN, lastStable = Double.NaN, lastContactTime, fireStart;
    private int planIndex, contactsAtFire, knobIndex, candidate, round, trialSpeed, baselineRuns;
    private double trialCostSum, firstBaseline = Double.NaN;
    private boolean ready, cut, upFirst;
    private Counts pending;
    private double[] trialStats = new double[8];
    private double factor = 1.35, baseValue;
    private int fRep;
    private int holdIndex;
    private double holdSumV, holdSumW, holdN, holdInBandSince = Double.NaN, holdAverageFrom = Double.NaN;
    private final double[] holdV = new double[8], holdW = new double[8];
    private boolean[] holdSaturated = new boolean[8];
    private boolean fAllPass = true;
    private double fCostSum, fSpan, fBestCost = Double.POSITIVE_INFINITY, fBestVelocity = Double.NaN;
    private int lRep, lIn, lShort, lLong, lWide, lastDirection, vRep;
    private double levelStep;

    public FlywheelAgentEngine(Flywheel flywheel, FlywheelPIDVSCoefficients start, FlywheelPlant plant, Feeder feeder, double shotVelocity) {

        this.flywheel = flywheel;
        this.feeder = feeder;
        this.plant = plant;
        this.shotVelocity = shotVelocity;
        maxSpeed = 1.3 * shotVelocity;
        gains = new FlywheelPIDVSCoefficients(start.kpFar, start.kpClose, start.kiFar, start.kiClose, start.kd, start.kv, start.ks, start.ksSignWidth, start.iSwitch, start.pSwitch, start.kISmash, start.minP, start.maxP, start.minI, start.maxI, start.minD, start.maxD);
        levelStep = MathUtil.clamp(0.012 * shotVelocity, 10, 25);
    }

    public void ready() {
        ready = true;
    }

    public void review(Counts c) {
        if (c != null && c.total() > 0) pending = c;
    }

    public boolean waitsForCounts() {
        return stage == Stage.REVIEW_WAIT;
    }

    public double target() {
        return shotVelocity + targetOffset;
    }

    public void update(double now) {

        if (Double.isNaN(stageStart)) {

            phase = feedTune && !feedTuneDone ? Phase.FEED : levelTune ? Phase.LEVEL : Phase.VERIFY;
            begin(skipIdentify ? afterIdentify() : Stage.IDENTIFY, now);
        }
        double t = now - stageStart;
        switch (stage) {
            case IDENTIFY:
                identify(now, t);
                break;
            case HOLDS:
                holds(now, t);
                break;
            case TUNE:
                tune(now, t);
                break;
            case READY_WAIT:
                hold(target(), false);
                status = String.format(Locale.US, "%s burst %d: load %d balls, then READY. Target %.0f (offset %+.0f), feed %.0f", phase, bursts + 1, ballsPerBurst, target(), targetOffset, feedVelocity);
                if (ready) begin(Stage.SPIN, now);
                break;
            case SPIN:
                hold(target(), false);
                double spinError = flywheel.getCurrentVelocity() - target();
                if (Math.abs(spinError) > band * 0.6) lastStable = now;
                if (now - lastStable >= spinSettle || t > spinTimeout) {
                    contactsAtFire = flywheel.getContacts();
                    balls = 0;
                    fireStart = now;
                    lastContactTime = now;
                    begin(Stage.FIRE, now);
                }
                status = "spinning to " + Math.round(target());
                break;
            case FIRE:
                fire(now, t);
                break;
            case SETTLE:
                hold(target(), false);
                status = String.format(Locale.US, "after the burst: %+.0f", flywheel.getCurrentVelocity() - target());
                if (t >= SETTLE_SECONDS) begin(Stage.REVIEW_WAIT, now);
                break;
            case REVIEW_WAIT:
                hold(target(), false);
                status = String.format(Locale.US, "burst %d done. Count where the %d balls went: IN / SHORT / LONG / WIDE", bursts, ballsPerBurst);
                if (pending != null) {
                    Counts c = pending;
                    pending = null;
                    note(String.format(Locale.US, "burst %d (%s, target %.0f, feed %.0f): %s; wheel saw %d balls, %s", bursts, phase, target(), feedVelocity, c.text(), balls, errorsText()));
                    if (phase == Phase.FEED) feedStep(c);
                    else if (phase == Phase.LEVEL) levelStep(c);
                    else verifyStep(c);
                    begin(phase == null ? Stage.DONE : Stage.READY_WAIT, now);
                }
                break;
            default:
                hold(0, false);
                break;
        }
        ready = false;
    }

    private void begin(Stage s, double now) {

        stage = s;
        stageStart = now;
        lastStable = now;
        if (s == Stage.IDENTIFY) {
            planIndex = 0;
            identifier.clear();
            flywheel.runMotor(Flywheel.RunningMotor.DISABLE);
        }
        else flywheel.runMotor(Flywheel.RunningMotor.ENABLE);
        if (s == Stage.HOLDS) {
            holdIndex = 0;
            holdSumV = holdSumW = holdN = 0;
            holdInBandSince = holdAverageFrom = Double.NaN;
            holdSaturated = new boolean[holdV.length];
        }
        if (s == Stage.TUNE) {
            knobIndex = -1;
            candidate = 0;
            round = 0;
            baselineRuns = 0;
            factor = 1.35;
            bestCost = Double.NaN;
            trialStats = new double[] {0, 0, Double.NaN, 0, 0, 0, 0, 0};
        }
        if (s == Stage.DONE) phase = null;
        apply();
    }

    private void hold(double velocity, boolean feeding) {

        feeder.feed(feeding);
        flywheel.setFeeding(feeding);
        flywheel.setVelocity(velocity, false);
        flywheel.update();
    }

    private void apply() {

        flywheel.setVelocityPIDVSCoefficients(gains);
        plant.applyTo(flywheel);
    }

    private void identify(double now, double t) {

        double elapsed = 0;
        int k = 0;
        while (k < IDENTIFY_PLAN.length && t >= elapsed + IDENTIFY_PLAN[k][1]) {
            elapsed += IDENTIFY_PLAN[k][1];
            k++;
        }
        if (k != planIndex) cut = false;
        planIndex = k;
        feeder.feed(false);
        flywheel.setFeeding(false);
        flywheel.update();
        if (k >= IDENTIFY_PLAN.length) {
            flywheel.setPower(0);
            if (identifier.fit(plant)) {
                gains.kv = plant.kv;
                gains.ks = plant.ks;
                note("identified: " + plant.describe() + "; feedforward kv/ks set from it");
            }
            else note("identification failed (" + identifier.status + "): kept " + plant.describe());
            begin(afterIdentify(), now);
            return;
        }
        if (flywheel.getRawVelocity() > maxSpeed) cut = true;
        double power = cut ? 0 : IDENTIFY_PLAN[k][0];
        flywheel.setPower(power);
        identifier.add(now, power * flywheel.getFilteredVolts(), flywheel.getRawVelocity(), false);
        status = String.format(Locale.US, "identifying %d/%d: power %.2f, %.0f ticks/s%s", k + 1, IDENTIFY_PLAN.length, power, flywheel.getRawVelocity(), cut ? " (cut: over max speed)" : "");
    }

    private Stage afterIdentify() {
        return skipTune ? afterTune() : skipHolds ? Stage.TUNE : Stage.HOLDS;
    }

    private Stage afterTune() {
        return wheelOnly ? Stage.DONE : Stage.READY_WAIT;
    }

    public double[] holdSpeeds() {

        if (holdSpeeds != null && holdSpeeds.length > 1) return holdSpeeds;
        double low = target(), high = target();
        if (tuneSpeeds != null) {
            for (double v : tuneSpeeds) {
                low = Math.min(low, v);
                high = Math.max(high, v);
            }
        }
        double top = Math.min(high + 100, 0.95 * maxSpeed);
        double bottom = Math.max(0.5 * low, low - 300);
        return new double[] {bottom, bottom + (top - bottom) / 3, bottom + 2 * (top - bottom) / 3, top};
    }

    private void holds(double now, double t) {

        double[] speeds = holdSpeeds();
        int k = Math.min(holdIndex, speeds.length - 1);
        hold(speeds[k], false);
        double power = flywheel.getMotorPower(), speed = flywheel.getRawVelocity();
        if (Math.abs(speed - speeds[k]) > HOLD_BAND) holdInBandSince = Double.NaN;
        else if (holdInBandSince != holdInBandSince) holdInBandSince = now; //exact ok: NaN test
        if (holdAverageFrom != holdAverageFrom && holdInBandSince == holdInBandSince && now - holdInBandSince >= HOLD_SETTLED_SECONDS) holdAverageFrom = now; //exact ok: NaN test
        boolean averaging = holdAverageFrom == holdAverageFrom; //exact ok: NaN test
        if (averaging) {
            holdSumV += power * flywheel.getFilteredVolts();
            holdSumW += speed;
            holdN++;
            if (Math.abs(power) > 0.97) holdSaturated[k] = true;
        }
        status = String.format(Locale.US, "feedforward hold %d/%d at %.0f: %.0f ticks/s, %.2f V%s", k + 1, speeds.length, speeds[k], speed, power * flywheel.getFilteredVolts(), averaging ? "" : " (settling)");
        boolean timedOut = !averaging && t >= HOLD_TIMEOUT_SECONDS;
        if (!timedOut && !(averaging && now - holdAverageFrom >= HOLD_AVERAGE_SECONDS)) return;
        if (timedOut) holdSaturated[k] = true;
        holdV[k] = holdN > 0 ? holdSumV / holdN : Double.NaN;
        holdW[k] = holdN > 0 ? holdSumW / holdN : Double.NaN;
        note(timedOut ? String.format(Locale.US, "hold %.0f: never settled in %.0f s (not used)", speeds[k], HOLD_TIMEOUT_SECONDS) : String.format(Locale.US, "hold %.0f: %.0f ticks/s takes %.2f V%s", speeds[k], holdW[k], holdV[k], holdSaturated[k] ? " (full power: not used)" : ""));
        holdSumV = holdSumW = holdN = 0;
        holdInBandSince = holdAverageFrom = Double.NaN;
        holdIndex++;
        stageStart = now;
        if (holdIndex < speeds.length) return;
        fitHolds(speeds.length);
        begin(Stage.TUNE, now);
    }

    //V = ks + kv w through the holds (least squares); kept only if it is a clean line
    private void fitHolds(int n) {

        double sw = 0, sv = 0, m = 0;
        for (int k = 0; k < n; k++) {
            if (holdSaturated[k] || holdV[k] != holdV[k] || holdW[k] != holdW[k]) continue; //exact ok: NaN test
            sw += holdW[k];
            sv += holdV[k];
            m++;
        }
        if (m < 3) {
            note("feedforward holds: fewer than 3 usable holds, kept kv " + String.format(Locale.US, "%.5f, ks %.2f", gains.kv, gains.ks));
            return;
        }
        double mw = sw / m, mv = sv / m, cov = 0, var = 0;
        for (int k = 0; k < n; k++) {
            if (holdSaturated[k] || holdV[k] != holdV[k] || holdW[k] != holdW[k]) continue; //exact ok: NaN test
            cov += (holdW[k] - mw) * (holdV[k] - mv);
            var += (holdW[k] - mw) * (holdW[k] - mw);
        }
        double kv = var > 0 ? cov / var : Double.NaN, ks = mv - kv * mw, ss = 0;
        for (int k = 0; k < n; k++) {
            if (holdSaturated[k] || holdV[k] != holdV[k] || holdW[k] != holdW[k]) continue; //exact ok: NaN test
            double r = holdV[k] - (ks + kv * holdW[k]);
            ss += r * r;
        }
        double rms = Math.sqrt(ss / m);
        holdKv = kv;
        holdKs = ks;
        holdFitRms = rms;
        if (kv > 0 && ks > -0.5 && ks < 2 && rms < 0.3) {
            note(String.format(Locale.US, "feedforward from holds: kv %.5f (was %.5f), ks %.2f V (was %.2f), fit %.2f V rms", kv, gains.kv, ks, gains.ks, rms));
            gains.kv = plant.kv = kv;
            gains.ks = plant.ks = ks;
            apply();
        }
        else note(String.format(Locale.US, "feedforward holds didn't make a clean line (kv %.5f, ks %.2f, %.2f V rms): kept kv %.5f, ks %.2f", kv, ks, rms, gains.kv, gains.ks));
    }

    private double trialSpeed() {
        return tuneSpeeds == null || tuneSpeeds.length == 0 ? target() : tuneSpeeds[Math.min(trialSpeed, tuneSpeeds.length - 1)];
    }

    private int speedCount() {
        return tuneSpeeds == null || tuneSpeeds.length == 0 ? 1 : tuneSpeeds.length;
    }

    private double trialTarget(double t) {

        double top = trialSpeed();
        if (t < 1.2) return top - stepUp;
        if (t < 3.0) return top;
        if (t < 4.0) return top + stepDown;
        return top;
    }

    //a change is kept only if it beats the baseline by more than the trial-to-trial noise (baseline run twice)
    private double keepBelow() {
        return bestCost - Math.max(0.03 * bestCost, 1.5 * (trialNoise == trialNoise ? trialNoise : 0));
    }

    private double tuneSpeed = Double.NaN, tuneSpeedAt;

    private double tuneError(double now, double speed, double target) {

        double dt = now - tuneSpeedAt;
        tuneSpeedAt = now;
        if (!(dt > 0 && dt < 0.5) || Double.isNaN(tuneSpeed)) tuneSpeed = speed;
        else tuneSpeed += (speed - tuneSpeed) * dt / (0.08 + dt);
        return tuneSpeed - target;
    }

    private void tune(double now, double t) {

        if (t < TRIAL_SECONDS) {
            double target = trialTarget(t);
            hold(target, false);
            //the hub reads in 20 ticks/s steps: one late step used to add ~1 s of "settle", so no gain change ever beat the noise
            double e = tuneError(now, flywheel.getCurrentVelocity(), target);
            if (t >= 1.2 && t < 3.0) {
                trialStats[0] = Math.max(trialStats[0], e);
                if (Math.abs(e) > 15) trialStats[1] = t - 1.2;
                if (Double.isNaN(trialStats[2]) && e > -15) trialStats[2] = t - 1.2;
                if (t > 2.2) {
                    double volts = flywheel.getMotorPower() * flywheel.getFilteredVolts();
                    trialStats[3] += e * e;
                    trialStats[4]++;
                    trialStats[6] += volts;
                    trialStats[7] += volts * volts;
                }
            }
            if (t >= 4.0 && Math.abs(e) > 15) trialStats[5] = t - 4.0;
            status = String.format(Locale.US, "tuning round %d/%d at %.0f, %s: %.0f -> %.0f", round + 1, tuneRounds, trialSpeed(), knobIndex < 0 ? "baseline" : KNOBS[knobIndex] + " = " + String.format(Locale.US, "%.4g", get(KNOBS[knobIndex])), flywheel.getCurrentVelocity(), target);
            return;
        }
        double rms = trialStats[4] > 0 ? Math.sqrt(trialStats[3] / trialStats[4]) : 0;
        double rise = Double.isNaN(trialStats[2]) ? 1.8 : trialStats[2];
        //holding shake in the volts sent: P chasing the hub's 20 ticks/s steps swung power 0.54-0.84 at a steady 1510 (TeleOp 2028-06-12)
        double meanVolts = trialStats[4] > 0 ? trialStats[6] / trialStats[4] : 0;
        voltJitter = trialStats[4] > 0 ? Math.sqrt(Math.max(0, trialStats[7] / trialStats[4] - meanVolts * meanVolts)) : 0;
        trialCostSum += trialStats[1] + 0.5 * trialStats[5] + 0.3 * rise + trialStats[0] / 60 + rms / 10 + 0.5 * voltJitter;
        if (++trialSpeed < speedCount()) {
            resetTrial(now);
            return;
        }
        trialCost = trialCostSum / speedCount();
        trialCostSum = 0;
        trialSpeed = 0;
        if (knobIndex < 0) {
            //trial 1 starts from rest (a full spin-up, ~2x the cost): warm-up only, then the baseline twice for its noise
            if (++baselineRuns == 1) {
                note(String.format(Locale.US, "warm-up trial from rest: cost %.3f (not used)", trialCost));
                resetTrial(now);
                return;
            }
            if (baselineRuns == 2) {
                firstBaseline = trialCost;
                resetTrial(now);
                return;
            }
            bestCost = baselineCost = 0.5 * (firstBaseline + trialCost);
            trialNoise = Math.abs(firstBaseline - trialCost);
            note(String.format(Locale.US, "baseline twice: %.3f and %.3f (noise %.3f): settle %.2f s, overshoot %.0f, rise %.2f s, hold %.1f rms, volts shake %.2f V. A change must beat %.3f", firstBaseline, trialCost, trialNoise, trialStats[1], trialStats[0], rise, rms, voltJitter, keepBelow()));
            knobIndex = 0;
            startKnob(trialStats[0], rise, rms);
        }
        else if (trialCost < keepBelow()) {
            note(String.format(Locale.US, "%s %.4g: cost %.3f vs %.3f KEPT", KNOBS[knobIndex], get(KNOBS[knobIndex]), trialCost, bestCost));
            bestCost = trialCost;
            nextKnob(trialStats[0], rise, rms);
        }
        else {
            note(String.format(Locale.US, "%s %.4g: cost %.3f vs %.3f no (needs < %.3f)", KNOBS[knobIndex], get(KNOBS[knobIndex]), trialCost, bestCost, keepBelow()));
            if (candidate == 0) {
                candidate = 1;
                set(KNOBS[knobIndex], baseValue * (upFirst ? 1 / factor : factor));
            }
            else {
                set(KNOBS[knobIndex], baseValue);
                nextKnob(trialStats[0], rise, rms);
            }
        }
        if (round >= tuneRounds) {
            note(String.format(Locale.US, "plain tuning done, cost %.3f: ", bestCost) + gainsText());
            if (wheelOnly) {
                result = "wheel tuned (wheel only: no balls, target and feed unchanged). " + gainsText();
                note(result);
            }
            begin(afterTune(), now);
            return;
        }
        resetTrial(now);
    }

    private void nextKnob(double overshoot, double rise, double rms) {

        knobIndex++;
        if (knobIndex >= KNOBS.length) {
            knobIndex = 0;
            round++;
            factor = 1 + (factor - 1) * 0.5;
        }
        if (round < tuneRounds) startKnob(overshoot, rise, rms);
    }

    private void startKnob(double overshoot, double rise, double rms) {

        String k = KNOBS[knobIndex];
        baseValue = get(k);
        candidate = 0;
        boolean shaky = voltJitter == voltJitter && voltJitter > 0.6; //exact ok: NaN test
        boolean down = (k.equals("kp_close") && (overshoot > 25 || rms > 8 || shaky)) || (k.equals("kd") && (rms > 8 || shaky) && overshoot < 25) || (k.equals("max_p") && overshoot > 40);
        boolean up = (k.equals("kp_far") && rise > 0.5) || (k.equals("kd") && overshoot > 25) || (k.equals("max_p") && rise > 0.6);
        upFirst = up || !down;
        if (up || down) note(String.format(Locale.US, "%s: trying %s first (overshoot %.0f, rise %.2f s, hold %.1f rms)", k, upFirst ? "up" : "down", overshoot, rise, rms));
        set(k, baseValue * (upFirst ? factor : 1 / factor));
    }

    private void resetTrial(double now) {

        stageStart = now;
        trialStats = new double[] {0, 0, Double.NaN, 0, 0, 0, 0, 0};
        apply();
    }

    private double get(String k) {

        if (k.equals("kp_far")) return gains.kpFar;
        if (k.equals("kp_close")) return gains.kpClose;
        if (k.equals("kd")) return gains.kd;
        if (k.equals("max_p")) return gains.maxP;
        return Double.NaN;
    }

    private void set(String k, double v) {

        if (k.equals("kp_far")) gains.kpFar = v;
        else if (k.equals("kp_close")) gains.kpClose = v;
        else if (k.equals("kd")) gains.kd = Math.max(v, 1e-5);
        else if (k.equals("max_p")) gains.maxP = MathUtil.clamp(v, 2, 12);
        apply();
    }

    private void fire(double now, double t) {

        hold(target(), true);
        if (flywheel.getContacts() != contactsAtFire + balls && balls < ballErrors.length) {
            ballErrors[balls] = flywheel.lastContactSpeed - target();
            balls = flywheel.getContacts() - contactsAtFire;
            lastContactTime = now;
        }
        //the wheel can't count every ball (a 3-wheel ball's dip is 3-4 hub steps, split over two readings: 2028-06-10 saw 3 of 4), so
        //a burst also ends once the wheel has been quiet a while after its last dip
        boolean allIn = balls >= ballsPerBurst && now - lastContactTime > 0.3 || balls > 0 && now - lastContactTime > QUIET_SECONDS;
        status = String.format(Locale.US, "firing: %d/%d balls", balls, ballsPerBurst);
        if (allIn || t > (phase == Phase.FEED ? feedFireSeconds : fireSeconds)) {
            hold(target(), false);
            bursts++;
            plant.ballDrop = flywheel.observer.ballDrop;
            plant.ballInterval = flywheel.ballIntervalSeconds;
            plant.firstContact = flywheel.firstContactSeconds;
            burstSeconds = balls > 0 ? lastContactTime - fireStart : Double.NaN;
            note(String.format(Locale.US, "burst %d: %d wheel dips for %d balls in %.2f s (feed %.0f), dip errors %s (the wheel can't separate every ball: the count decides)", bursts, balls, ballsPerBurst, burstSeconds, feedVelocity, errorsText()));
            begin(Stage.SETTLE, now);
        }
    }

    public boolean tuningFeed() {
        return phase == Phase.FEED;
    }

    private double worstError() {

        double w = 0;
        for (int k = 0; k < balls; k++) w = Math.max(w, Math.abs(ballErrors[k]));
        return w;
    }

    //a feed passes when every ball goes IN (WIDE is aim, not feed): the person's count, not the wheel's, which can't separate balls
    private void feedStep(Counts c) {

        int misses = c.shortBalls + c.longBalls, missing = Math.max(0, ballsPerBurst - c.total());
        boolean pass = misses == 0 && missing == 0;
        double cost = misses + missing + worstError() / 1000;
        fRep++;
        fAllPass &= pass;
        fCostSum += cost;
        if (burstSeconds == burstSeconds) fSpan = Math.max(fSpan, burstSeconds);
        note(String.format(Locale.US, "feed %.0f, burst %d/%d: %s (wheel: %d dips, worst %.0f): %s", feedVelocity, fRep, feedRepeats, c.text(), balls, worstError(), pass ? "all in" : misses > 0 ? "short/long misses: feed too fast for the wheel" : "balls not all counted"));
        if (pass && fRep < feedRepeats) return;
        double avg = fCostSum / fRep;
        if (avg < fBestCost) {
            fBestCost = avg;
            fBestVelocity = feedVelocity;
        }
        boolean ok = fAllPass && fRep >= feedRepeats;
        double span = fSpan;
        fRep = 0;
        fAllPass = true;
        fCostSum = 0;
        fSpan = 0;
        if (ok) {
            if (!(feedPass >= feedVelocity)) {
                feedPass = feedVelocity;
                burstSeconds = span;
            }
        }
        else if (!(feedFail <= feedVelocity)) feedFail = feedVelocity;
        double next;
        //starts from a guess (2028-06-10/11: 1294 still bunched, so ~700-1000), not from full: passes go faster, misses slower
        if (Double.isNaN(feedPass)) {
            next = feedVelocity * feedSlowdown;
            if (next < feedMin) {
                finishFeed(fBestVelocity, String.format(Locale.US, "no feed down to %.0f keeps every ball in band: the wheel is out of power even with spaced balls (more motor/inertia, or a wider band). Keeping the best, %.0f (worst ball %.0f)", feedMin, fBestVelocity, fBestCost));
                return;
            }
        }
        else if (Double.isNaN(feedFail)) {
            if (feedPass >= feedMax - 0.5) {
                finishFeed(feedPass, String.format(Locale.US, "full feed %.0f already keeps every ball in band: kept", feedPass));
                return;
            }
            next = Math.min(feedMax, feedPass / feedSlowdown);
        }
        else if (feedSplits > 0 && feedFail > 1.08 * feedPass) {
            feedSplits--;
            next = Math.sqrt(feedPass * feedFail);
        }
        else {
            finishFeed(feedPass, String.format(Locale.US, "fastest feed with every ball in band: %.0f (%.0f was too fast); a burst takes %.2f s", feedPass, feedFail, burstSeconds));
            return;
        }
        feedVelocity = Math.round(next);
        thinking = String.format(Locale.US, "feed: %s -> trying intake %.0f", ok ? "in" : "out", feedVelocity);
        note(thinking);
    }

    private void finishFeed(double velocity, String why) {

        feedTuneDone = true;
        if (velocity == velocity) feedVelocity = velocity;
        phase = levelTune ? Phase.LEVEL : Phase.VERIFY;
        thinking = "feed done: " + why;
        note(thinking);
    }

    //sign test on the misses: with the target right, a miss is as likely short as long
    private void levelStep(Counts c) {

        lRep++;
        lIn += c.in;
        lShort += c.shortBalls;
        lLong += c.longBalls;
        lWide += c.wide;
        if (lRep < levelBursts) {
            thinking = String.format(Locale.US, "level: %d/%d bursts at %+.0f so far (%d short, %d long)", lRep, levelBursts, targetOffset, lShort, lLong);
            return;
        }
        levelBlocks++;
        int misses = lShort + lLong;
        int direction = misses >= 2 && lShort >= levelLean * misses ? 1 : misses >= 2 && lLong >= levelLean * misses ? -1 : 0;
        String seen = String.format(Locale.US, "%d in, %d short, %d long, %d wide over %d bursts at offset %+.0f", lIn, lShort, lLong, lWide, levelBursts, targetOffset);
        lRep = lIn = lShort = lLong = lWide = 0;
        if (direction == 0) {
            finishLevel("misses don't lean either way (" + seen + "): the target is centered");
            return;
        }
        if (lastDirection == -direction) levelStep = Math.max(levelMinStep, levelStep * 0.5);
        lastDirection = direction;
        targetOffset += direction * levelStep;
        levelMoves++;
        thinking = String.format(Locale.US, "level: %s -> target %s %.0f to offset %+.0f", seen, direction > 0 ? "up" : "down", levelStep, targetOffset);
        note(thinking);
        if (levelBlocks >= maxLevelBlocks) finishLevel(String.format(Locale.US, "%d blocks without centering: stopping at offset %+.0f (the misses may not be speed: check aim, balls)", levelBlocks, targetOffset));
    }

    private void finishLevel(String why) {

        phase = Phase.VERIFY;
        vRep = 0;
        thinking = "level done: " + why;
        note(thinking);
    }

    private void verifyStep(Counts c) {

        vRep++;
        verifyIn += c.in;
        verifyShort += c.shortBalls;
        verifyLong += c.longBalls;
        verifyWide += c.wide;
        verifyBalls += c.total();
        if (vRep < verifyBursts) {
            thinking = String.format(Locale.US, "verify %d/%d: %d of %d in so far", vRep, verifyBursts, verifyIn, verifyBalls);
            return;
        }
        double[] ci = wilson(verifyIn, verifyBalls);
        result = String.format(Locale.US, "%d of %d in (%.0f%%, likely %.0f-%.0f%%); misses %d short, %d long, %d wide. Target offset %+.0f, feed %.0f (%.2f s a burst)", verifyIn, verifyBalls, 100.0 * verifyIn / Math.max(1, verifyBalls), 100 * ci[0], 100 * ci[1], verifyShort, verifyLong, verifyWide, targetOffset, feedVelocity, burstSeconds);
        if (verifyWide * 4 >= Math.max(1, verifyBalls)) result += ". A quarter or more go WIDE: that is aim (turret, hood, ball), not flywheel speed";
        thinking = "done: " + result;
        note(thinking);
        phase = null;
    }

    //80% Wilson interval for a rate
    static double[] wilson(int k, int n) {

        if (n <= 0) return new double[] {0, 1};
        double z = 1.2816, p = (double) k / n, d = 1 + z * z / n;
        double mid = (p + z * z / (2 * n)) / d, half = z * Math.sqrt(p * (1 - p) / n + z * z / (4.0 * n * n)) / d;
        return new double[] {Math.max(0, mid - half), Math.min(1, mid + half)};
    }

    public String errorsText() {

        StringBuilder b = new StringBuilder();
        for (int k = 0; k < balls; k++) b.append(k > 0 ? " " : "").append(String.format(Locale.US, "%+.0f", ballErrors[k]));
        return b.length() > 0 ? b.toString() : "none";
    }

    public String gainsText() {
        return String.format(Locale.US, "kp_far %.4g, kp_close %.4g, kd %.4g, max_p %.3g, kv %.5f, ks %.3f, target offset %+.0f, feed %.0f", gains.kpFar, gains.kpClose, gains.kd, gains.maxP, gains.kv, gains.ks, targetOffset, feedVelocity);
    }

    private void note(String s) {

        history.add(s);
        if (history.size() > 200) history.remove(0);
    }
}
