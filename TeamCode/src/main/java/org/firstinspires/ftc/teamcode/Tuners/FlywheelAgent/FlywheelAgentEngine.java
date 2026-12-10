package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelPIDVSCoefficients;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;

import java.util.ArrayList;
import java.util.EnumMap;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;

public final class FlywheelAgentEngine {

    public interface Feeder {
        void feed(boolean open);
    }

    public enum Stage {
        IDENTIFY, TUNE, READY_WAIT, SPIN, FIRE, SETTLE, REVIEW_WAIT, DONE
    }

    public enum Review {
        NONE, TOO_HIGH, TOO_LOW, FIRST_BALL_TOO_HIGH, LAST_BALL_TOO_LOW, FIRST_HIGH_AND_LAST_LOW, EVERYTHING_INACCURATE, GOOD
    }

    public static final double[][] IDENTIFY_PLAN = {{0.35, 1.6}, {0, 1.4}, {0.6, 1.6}, {0, 1.4}, {0.85, 1.6}, {0.5, 1.2}, {0.7, 1.2}, {0, 1.8}};
    private static final double TRIAL_SECONDS = 5.5;
    private static final String[] KNOBS = {"kp_far", "kp_close", "kd", "max_p"};
    private static final String[] BURST_KNOBS = {"kp_close", "kd", "pre_kick", "burst_push"};
    private static final double SETTLE_SECONDS = 1.5;

    public double shotVelocity, band = 25, maxSpeed, stepUp = 250, stepDown = 100;
    public int ballsPerBurst = 4, tuneRounds = 3;
    public double fireSeconds = 2.5, spinTimeout = 3;
    public boolean skipIdentify, skipTune;
    //tuneSpeeds: step trials at each (null = the shot speed); burstTune: tune on real bursts like a person would; autoReview: review from the
    //wheel's own ball speeds when nobody submits one within reviewGrace s, finish after goodToFinish GOODs or maxReviewBursts
    public double[] tuneSpeeds;
    public boolean burstTune, autoReview;
    public int burstRepeats = 2, goodToFinish = 2, maxReviewBursts = 8;
    public double reviewGrace = 3;

    public final FlywheelPlant plant;
    public final FlywheelIdentifier identifier = new FlywheelIdentifier();
    public final FlywheelPIDVSCoefficients gains;
    public double targetOffset, preKickVolts, burstFeedShare, burstLiftShare;

    public Stage stage = Stage.IDENTIFY;
    public String status = "";
    public final List<String> history = new ArrayList<>();
    public Review selfReview = Review.NONE, lastHumanReview = Review.NONE;
    public int bursts;
    public double[] ballErrors = new double[16], ballDrops = new double[16];
    public int balls;
    public double trialCost = Double.NaN, bestCost = Double.NaN;
    public double burstCost = Double.NaN, burstBaseline = Double.NaN, burstBest = Double.NaN;
    public boolean burstTuneDone;
    public int reviewBursts, goodStreak;
    public final BurstEvidence evidence = new BurstEvidence();
    public String thinking = "";
    public double spinSettle = 0.25;
    private FlywheelDiagnosis.Hypothesis trial;
    private double[] trialOld;
    private Review trialReview = Review.NONE;
    private double trialSeverity, lastUpdate = Double.NaN;
    private int unclear;
    private String pushing = "";
    private final Map<Review, Set<String>> failed = new EnumMap<>(Review.class);

    private final Flywheel flywheel;
    private final Feeder feeder;
    private double stageStart = Double.NaN, lastStable = Double.NaN, lastContactTime;
    private int planIndex, contactsAtFire, knobIndex, candidate, round, trialSpeed;
    private double trialCostSum, settleOver, settleLast;
    private int bKnob = -1, bCandidate, bRep;
    private double bSum, bBase;
    private boolean bUp;
    private boolean ready, cut, upFirst;
    private Review pending = Review.NONE;
    private double[] trialStats = new double[6];
    private double factor = 1.35, baseValue;
    private String lastChange = "";
    private double lastChangeKnob = Double.NaN, offsetStep;
    private int offsetDirection;

    public FlywheelAgentEngine(Flywheel flywheel, FlywheelPIDVSCoefficients start, FlywheelPlant plant, Feeder feeder, double shotVelocity) {

        this.flywheel = flywheel;
        this.feeder = feeder;
        this.plant = plant;
        this.shotVelocity = shotVelocity;
        maxSpeed = 1.3 * shotVelocity;
        gains = new FlywheelPIDVSCoefficients(start.kpFar, start.kpClose, start.kiFar, start.kiClose, start.kd, start.kv, start.ks, start.ksSignWidth, start.iSwitch, start.pSwitch, start.kISmash, start.minP, start.maxP, start.minI, start.maxI, start.minD, start.maxD);
        preKickVolts = flywheel.preKickVolts;
        burstFeedShare = flywheel.burstFeedShare;
        burstLiftShare = flywheel.burstLiftShare;
    }

    public void ready() {
        ready = true;
    }

    public void review(Review r) {
        if (r != Review.NONE) pending = r;
    }

    public double target() {
        return shotVelocity + targetOffset;
    }

    public void update(double now) {

        if (Double.isNaN(stageStart)) begin(skipIdentify ? (skipTune ? Stage.READY_WAIT : Stage.TUNE) : Stage.IDENTIFY, now);
        double t = now - stageStart;
        double dt = Double.isNaN(lastUpdate) ? 0 : now - lastUpdate;
        lastUpdate = now;
        switch (stage) {
            case IDENTIFY:
                identify(now, t);
                break;
            case TUNE:
                tune(now, t);
                break;
            case READY_WAIT:
                hold(target(), false);
                status = String.format(Locale.US, "%s burst %d: load %d balls, then READY. Target %.0f (offset %+.0f)", tuningBursts() ? "tuning" : "review", bursts + 1, ballsPerBurst, target(), targetOffset);
                if (ready) begin(Stage.SPIN, now);
                break;
            case SPIN:
                hold(target(), false);
                double spinError = flywheel.getCurrentVelocity() - target();
                if (Math.abs(spinError) > band * 0.6) lastStable = now;
                evidence.spin(spinError, Math.abs(spinError) <= band * 0.6);
                if (now - lastStable >= spinSettle || t > spinTimeout) {
                    contactsAtFire = flywheel.getContacts();
                    balls = 0;
                    begin(Stage.FIRE, now);
                }
                status = "spinning to " + Math.round(target());
                break;
            case FIRE:
                fire(now, t);
                double[] terms = flywheel.getPIDVS();
                evidence.fire(flywheel.getCurrentVelocity() - target(), dt, terms[0], gains.maxP, terms[1], flywheel.getPower(), gains.pSwitch, flywheel.getFilteredVolts());
                break;
            case SETTLE:
                settle(now, t);
                break;
            case REVIEW_WAIT:
                hold(target(), false);
                status = String.format(Locale.US, "burst %d done (%d balls). Self-review: %s. %s", bursts, balls, selfReview, autoReview ? String.format(Locale.US, "Using it in %.0f s unless you SUBMIT a REVIEW", Math.max(0, reviewGrace - t)) : "Waiting for your review");
                Review use = pending != Review.NONE ? pending : autoReview && t >= reviewGrace ? (selfReview == Review.NONE ? Review.GOOD : selfReview) : Review.NONE;
                if (use != Review.NONE && tuningBursts()) {
                    double penalty = use == Review.GOOD ? 0 : use == Review.EVERYTHING_INACCURATE ? 1 : 0.5;
                    burstCost += penalty;
                    note(String.format(Locale.US, "tuning burst %d review %s: cost %+.1f -> %.3f", bursts, use, penalty, burstCost));
                    pending = Review.NONE;
                    burstStep();
                    begin(Stage.READY_WAIT, now);
                }
                else if (use != Review.NONE) {
                    if (pending == Review.NONE) note("auto review: " + use + " (from the ball speeds " + errorsText() + ")");
                    reviewed(use);
                    pending = Review.NONE;
                    reviewBursts++;
                    goodStreak = use == Review.GOOD ? goodStreak + 1 : 0;
                    if (goodStreak >= goodToFinish || (maxReviewBursts > 0 && reviewBursts >= maxReviewBursts)) {
                        note(String.format(Locale.US, "done: %d review bursts, %d GOOD in a row. Final: %s", reviewBursts, goodStreak, gainsText()));
                        begin(Stage.DONE, now);
                    }
                    else begin(Stage.READY_WAIT, now);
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
        if (s == Stage.SPIN) {
            evidence.reset();
            evidence.expected = ballsPerBurst;
        }
        lastStable = now;
        if (s == Stage.IDENTIFY) {
            planIndex = 0;
            identifier.clear();
            flywheel.runMotor(Flywheel.RunningMotor.DISABLE);
        }
        else flywheel.runMotor(Flywheel.RunningMotor.ENABLE);
        if (s == Stage.TUNE) {
            knobIndex = -1;
            candidate = 0;
            round = 0;
            factor = 1.35;
            bestCost = Double.NaN;
            trialStats = new double[] {0, 0, Double.NaN, 0, 0, 0};
        }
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
        flywheel.preKickVolts = preKickVolts;
        flywheel.burstFeedShare = burstFeedShare;
        flywheel.burstLiftShare = burstLiftShare;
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
            begin(skipTune ? Stage.READY_WAIT : Stage.TUNE, now);
            return;
        }
        if (flywheel.getRawVelocity() > maxSpeed) cut = true;
        double power = cut ? 0 : IDENTIFY_PLAN[k][0];
        flywheel.setPower(power);
        identifier.add(now, power * flywheel.getFilteredVolts(), flywheel.getRawVelocity(), false);
        status = String.format(Locale.US, "identifying %d/%d: power %.2f, %.0f ticks/s%s", k + 1, IDENTIFY_PLAN.length, power, flywheel.getRawVelocity(), cut ? " (cut: over max speed)" : "");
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

    private void tune(double now, double t) {

        if (t < TRIAL_SECONDS) {
            double target = trialTarget(t);
            hold(target, false);
            double e = flywheel.getCurrentVelocity() - target;
            if (t >= 1.2 && t < 3.0) {
                trialStats[0] = Math.max(trialStats[0], e);
                if (Math.abs(e) > 15) trialStats[1] = t - 1.2;
                if (Double.isNaN(trialStats[2]) && e > -15) trialStats[2] = t - 1.2;
                if (t > 2.2) {
                    trialStats[3] += e * e;
                    trialStats[4]++;
                }
            }
            if (t >= 4.0 && Math.abs(e) > 15) trialStats[5] = t - 4.0;
            status = String.format(Locale.US, "tuning round %d/%d at %.0f, %s: %.0f -> %.0f", round + 1, tuneRounds, trialSpeed(), knobIndex < 0 ? "baseline" : KNOBS[knobIndex] + " = " + String.format(Locale.US, "%.4g", get(KNOBS[knobIndex])), flywheel.getCurrentVelocity(), target);
            return;
        }
        double rms = trialStats[4] > 0 ? Math.sqrt(trialStats[3] / trialStats[4]) : 0;
        double rise = Double.isNaN(trialStats[2]) ? 1.8 : trialStats[2];
        trialCostSum += trialStats[1] + 0.5 * trialStats[5] + 0.3 * rise + trialStats[0] / 60 + rms / 10;
        if (++trialSpeed < speedCount()) {
            resetTrial(now);
            return;
        }
        trialCost = trialCostSum / speedCount();
        trialCostSum = 0;
        trialSpeed = 0;
        if (knobIndex < 0) {
            bestCost = trialCost;
            note(String.format(Locale.US, "baseline: settle %.2f s, overshoot %.0f, rise %.2f s, hold %.1f rms -> cost %.3f", trialStats[1], trialStats[0], rise, rms, trialCost));
            knobIndex = 0;
            startKnob(trialStats[0], rise, rms);
        }
        else if (trialCost < 0.97 * bestCost) {
            note(String.format(Locale.US, "%s %.4g: cost %.3f vs %.3f KEPT", KNOBS[knobIndex], get(KNOBS[knobIndex]), trialCost, bestCost));
            bestCost = trialCost;
            nextKnob(trialStats[0], rise, rms);
        }
        else {
            note(String.format(Locale.US, "%s %.4g: cost %.3f vs %.3f no", KNOBS[knobIndex], get(KNOBS[knobIndex]), trialCost, bestCost));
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
            begin(Stage.READY_WAIT, now);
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
        boolean down = (k.equals("kp_close") && (overshoot > 25 || rms > 8)) || (k.equals("kd") && rms > 8 && overshoot < 25) || (k.equals("max_p") && overshoot > 40);
        boolean up = (k.equals("kp_far") && rise > 0.5) || (k.equals("kd") && overshoot > 25) || (k.equals("max_p") && rise > 0.6);
        upFirst = up || !down;
        if (up || down) note(String.format(Locale.US, "%s: trying %s first (overshoot %.0f, rise %.2f s, hold %.1f rms)", k, upFirst ? "up" : "down", overshoot, rise, rms));
        set(k, baseValue * (upFirst ? factor : 1 / factor));
    }

    private void resetTrial(double now) {

        stageStart = now;
        trialStats = new double[] {0, 0, Double.NaN, 0, 0, 0};
        apply();
    }

    private double get(String k) {

        if (k.equals("kv")) return gains.kv;
        if (k.equals("ki_close")) return gains.kiClose;
        if (k.equals("p_switch")) return gains.pSwitch;
        if (k.equals("i_switch")) return gains.iSwitch;
        if (k.equals("ki_smash")) return gains.kISmash;
        if (k.equals("burst_lift")) return burstLiftShare;
        if (k.equals("spin_settle")) return spinSettle;
        if (k.equals("offset")) return targetOffset;
        if (k.equals("pre_kick")) return preKickVolts;
        if (k.equals("burst_push")) return burstFeedShare;
        if (k.equals("kp_far")) return gains.kpFar;
        if (k.equals("kp_close")) return gains.kpClose;
        if (k.equals("kd")) return gains.kd;
        if (k.equals("max_p")) return gains.maxP;
        return Double.NaN;
    }

    private void set(String k, double v) {

        if (k.equals("kv")) gains.kv = v;
        else if (k.equals("ki_close")) gains.kiClose = MathUtil.clamp(v, 0, 0.05);
        else if (k.equals("p_switch")) gains.pSwitch = MathUtil.clamp(v, 20, 400);
        else if (k.equals("i_switch")) gains.iSwitch = MathUtil.clamp(v, 20, 400);
        else if (k.equals("ki_smash")) gains.kISmash = MathUtil.clamp(v, 0, 1);
        else if (k.equals("burst_lift")) burstLiftShare = MathUtil.clamp(v, 0, 0.7);
        else if (k.equals("spin_settle")) spinSettle = MathUtil.clamp(v, 0.1, 1);
        else if (k.equals("offset")) targetOffset = v;
        else if (k.equals("pre_kick")) preKickVolts = MathUtil.clamp(v, 0, 1.5);
        else if (k.equals("burst_push")) burstFeedShare = MathUtil.clamp(v, 0, 1.2);
        else if (k.equals("kp_far")) gains.kpFar = v;
        else if (k.equals("kp_close")) gains.kpClose = v;
        else if (k.equals("kd")) gains.kd = Math.max(v, 1e-5);
        else if (k.equals("max_p")) gains.maxP = MathUtil.clamp(v, 2, 12);
        apply();
    }

    private void fire(double now, double t) {

        hold(target(), true);
        if (flywheel.getContacts() != contactsAtFire + balls && balls < ballErrors.length) {
            ballErrors[balls] = flywheel.lastContactSpeed - target();
            evidence.ball(balls, ballErrors[balls]);
            ballDrops[balls] = flywheel.observer.ballDrop;
            balls = flywheel.getContacts() - contactsAtFire;
            lastContactTime = now;
        }
        boolean allIn = balls >= ballsPerBurst && now - lastContactTime > 0.3;
        status = String.format(Locale.US, "firing: %d/%d balls", balls, ballsPerBurst);
        if (allIn || t > fireSeconds) {
            hold(target(), false);
            bursts++;
            plant.ballDrop = flywheel.observer.ballDrop;
            plant.ballInterval = flywheel.ballIntervalSeconds;
            plant.firstContact = flywheel.firstContactSeconds;
            selfReview = selfReview();
            note(String.format(Locale.US, "burst %d: %d balls, errors %s; self-review %s", bursts, balls, errorsText(), selfReview));
            settleOver = 0;
            settleLast = 0;
            begin(Stage.SETTLE, now);
        }
    }

    public boolean tuningBursts() {
        return burstTune && !burstTuneDone;
    }

    private void settle(double now, double t) {

        hold(target(), false);
        double e = flywheel.getCurrentVelocity() - target();
        evidence.settle(e, flywheel.getPIDVS()[1]);
        settleOver = Math.max(settleOver, e);
        if (Math.abs(e) > 15) settleLast = t;
        status = String.format(Locale.US, "after the burst: %+.0f", e);
        if (t < SETTLE_SECONDS) return;
        double sq = 0;
        for (int k = 0; k < balls; k++) sq += ballErrors[k] * ballErrors[k];
        burstCost = (balls > 0 ? Math.sqrt(sq / balls) / band : 2) + Math.max(0, settleOver) / 60 + settleLast;
        note(String.format(Locale.US, "burst %d cost %.3f (ball rms %.0f, overshoot after %.0f, settled %.2f s)", bursts, burstCost, balls > 0 ? Math.sqrt(sq / balls) : Double.NaN, settleOver, settleLast));
        begin(Stage.REVIEW_WAIT, now);
    }

    private void burstStep() {

        bSum += burstCost;
        if (++bRep < burstRepeats) return;
        double avg = bSum / bRep;
        bSum = 0;
        bRep = 0;
        if (bKnob < 0) {
            burstBaseline = burstBest = avg;
            note(String.format(Locale.US, "burst tuning baseline: cost %.3f over %d bursts", avg, burstRepeats));
            bKnob = 0;
            startBurstKnob();
            return;
        }
        String k = BURST_KNOBS[bKnob];
        if (avg < 0.9 * burstBest) {
            note(String.format(Locale.US, "%s %.4g on bursts: cost %.3f vs %.3f KEPT", k, get(k), avg, burstBest));
            burstBest = avg;
            nextBurstKnob();
        }
        else {
            note(String.format(Locale.US, "%s %.4g on bursts: cost %.3f vs %.3f no", k, get(k), avg, burstBest));
            if (bCandidate == 0 && burstCandidate(k, !bUp) != bBase) {
                bCandidate = 1;
                set(k, burstCandidate(k, !bUp));
            }
            else {
                set(k, bBase);
                nextBurstKnob();
            }
        }
    }

    private void nextBurstKnob() {

        bKnob++;
        if (bKnob >= BURST_KNOBS.length) {
            burstTuneDone = true;
            note(String.format(Locale.US, "burst tuning done: cost %.3f -> %.3f. Now %s", burstBaseline, burstBest, gainsText()));
            return;
        }
        startBurstKnob();
    }

    private void startBurstKnob() {

        String k = BURST_KNOBS[bKnob];
        bBase = get(k);
        bCandidate = 0;
        double first = balls > 0 ? ballErrors[0] : 0, last = balls > 0 ? ballErrors[balls - 1] : 0;
        boolean hot = first > band / 2, sag = balls > 1 && last < -band / 2, shaky = spread() > band;
        if (k.equals("kp_close")) bUp = !hot;
        else if (k.equals("kd")) bUp = shaky || !hot;
        else if (k.equals("pre_kick")) bUp = !hot && sag;
        else bUp = sag || !hot;
        if (burstCandidate(k, bUp) == bBase) bUp = !bUp;
        if (burstCandidate(k, bUp) == bBase) {
            nextBurstKnob();
            return;
        }
        note(String.format(Locale.US, "%s: trying %s first on bursts (first %+.0f, last %+.0f, spread %.0f)", k, bUp ? "up" : "down", first, last, spread()));
        set(k, burstCandidate(k, bUp));
    }

    private double burstCandidate(String k, boolean up) {

        double v = bBase;
        if (k.equals("kp_close")) return v * (up ? 1.25 : 0.8);
        if (k.equals("kd")) return Math.max(v, 1e-5) * (up ? 1.4 : 1 / 1.4);
        if (k.equals("pre_kick")) return MathUtil.clamp(v + (up ? 0.3 : -0.3), 0, 1.5);
        return MathUtil.clamp(v + (up ? 0.25 : -0.25), 0, 1.2);
    }

    public Review selfReview() {

        if (balls == 0) return Review.NONE;
        double first = ballErrors[0], last = ballErrors[balls - 1], mean = 0;
        for (int k = 0; k < balls; k++) mean += ballErrors[k] / balls;
        double var = 0;
        for (int k = 0; k < balls; k++) var += (ballErrors[k] - mean) * (ballErrors[k] - mean) / balls;
        double low = ballErrors[0], high = ballErrors[0];
        for (int k = 1; k < balls; k++) {
            low = Math.min(low, ballErrors[k]);
            high = Math.max(high, ballErrors[k]);
        }
        if (mean > band && low > 0) return Review.TOO_HIGH;
        if (mean < -band && high < 0) return Review.TOO_LOW;
        boolean firstHigh = first > band, lastLow = balls > 1 && last < -band;
        if (firstHigh && lastLow) return Review.FIRST_HIGH_AND_LAST_LOW;
        if (firstHigh) return Review.FIRST_BALL_TOO_HIGH;
        if (lastLow) return Review.LAST_BALL_TOO_LOW;
        if (mean > band) return Review.TOO_HIGH;
        if (mean < -band) return Review.TOO_LOW;
        if (Math.sqrt(var) > band) return Review.EVERYTHING_INACCURATE;
        return Review.GOOD;
    }

    private static boolean sag(Review r) {
        return r == Review.TOO_LOW || r == Review.LAST_BALL_TOO_LOW || r == Review.FIRST_HIGH_AND_LAST_LOW;
    }

    private double severity(Review r) {

        BurstEvidence e = evidence;
        if (sag(r) && e.sagDepth < -15) return Math.max(1, e.dipArea);
        switch (r) {
            case TOO_HIGH:
                return Math.max(1, e.mean());
            case TOO_LOW:
                return Math.max(1, -e.mean());
            case FIRST_BALL_TOO_HIGH:
                return Math.max(1, e.first());
            case LAST_BALL_TOO_LOW:
                return Math.max(1, -e.last());
            case FIRST_HIGH_AND_LAST_LOW:
                return Math.max(1, e.first() - e.last());
            case EVERYTHING_INACCURATE:
                return Math.max(1, e.spread());
            default:
                return 0;
        }
    }

    private Set<String> failed(Review r) {

        Set<String> s = failed.get(r);
        if (s == null) {
            s = new HashSet<>();
            failed.put(r, s);
        }
        return s;
    }

    private boolean movesOffset(FlywheelDiagnosis.Hypothesis h) {

        for (String k : h.knobs) if (k.equals("offset")) return true;
        return false;
    }

    private void putBack(double share) {
        for (int k = 0; k < trial.knobs.length; k++) set(trial.knobs[k], trialOld[k] + (1 - share) * (get(trial.knobs[k]) - trialOld[k]));
    }

    private void reviewed(Review r) {

        lastHumanReview = r;
        double sev = severity(r);
        if (trial != null) {
            boolean opposite = (r == Review.TOO_HIGH && trialReview == Review.TOO_LOW) || (r == Review.TOO_LOW && trialReview == Review.TOO_HIGH);
            if (sag(r) && sag(trialReview) && r != trialReview) {
                note(String.format(Locale.US, "%s -> %s is the same sag: judging %s on the dip area (%.0f -> %.0f)", trialReview, r, trial.id, trialSeverity, sev));
                trialReview = r;
            }
            if (r == Review.GOOD) note("FIXED: " + trial.id + " (" + trial.change() + ") turned " + trialReview + " into GOOD: keeping it");
            else if (opposite) {
                putBack(0.5);
                note(trial.id + " went too far (" + trialReview + " -> " + r + "): taking half of it back");
            }
            else if (r == trialReview && movesOffset(trial)) note("still " + r + " with the target moved: moving it further");
            else if (r == trialReview && sev < 0.85 * trialSeverity) {
                unclear = 0;
                pushing = trial.id;
                note(String.format(Locale.US, "%s helped (%s %.0f -> %.0f): keeping it and pushing it further", trial.id, r, trialSeverity, sev));
            }
            else if (r == trialReview && sev > 1.15 * trialSeverity) {
                putBack(1);
                failed(r).add(trial.id);
                pushing = "";
                unclear = 0;
                note(String.format(Locale.US, "%s made it worse (%s %.0f -> %.0f): undone, trying the next cause", trial.id, r, trialSeverity, sev));
            }
            else if (r == trialReview && ++unclear < 3) {
                pushing = trial.id;
                note(String.format(Locale.US, "%s: no clear change yet (%s %.0f -> %.0f, one burst is noisy): keeping it and going one step further", trial.id, r, trialSeverity, sev));
            }
            else if (r == trialReview) {
                failed(r).add(trial.id);
                pushing = "";
                unclear = 0;
                note(String.format(Locale.US, "%s: 3 steps with no clear change: keeping where it is, trying the next cause", trial.id));
            }
            else note(trial.id + " turned " + trialReview + " into " + r + ": keeping it, now working on " + r);
            trial = null;
        }
        if (r == Review.GOOD) {
            failed.clear();
            pushing = "";
            unclear = 0;
            thinking = "GOOD: keeping everything";
            note("burst " + bursts + " GOOD. " + gainsText());
            return;
        }
        List<FlywheelDiagnosis.Hypothesis> causes = FlywheelDiagnosis.diagnose(r, evidence, band, this::get);
        StringBuilder considered = new StringBuilder();
        FlywheelDiagnosis.Hypothesis pick = null, info = null;
        for (FlywheelDiagnosis.Hypothesis h : causes) {
            considered.append(considered.length() > 0 ? ", " : "").append(String.format(Locale.US, "%s %.1f", h.id, h.strength));
            if (!h.actionable()) {
                if (info == null) info = h;
            }
            else if (h.id.equals(pushing) && !failed(r).contains(h.id)) pick = h;
            else if (pick == null && !failed(r).contains(h.id)) pick = h;
        }
        if (pick == null && !failed(r).isEmpty()) {
            failed(r).clear();
            note("tried every cause of " + r + " that fits: starting over from the strongest");
            for (FlywheelDiagnosis.Hypothesis h : causes) if (h.actionable()) {
                pick = h;
                break;
            }
        }
        note("burst " + bursts + " " + r + ". Wheel: " + evidence.describe() + ". Balls " + errorsText() + ". Causes: " + considered);
        if (info != null) note("note: " + info.why);
        if (pick == null) {
            thinking = r + ": " + (info != null ? info.why : "nothing in the wheel explains it; nothing changed");
            return;
        }
        trialOld = new double[pick.knobs.length];
        for (int k = 0; k < pick.knobs.length; k++) trialOld[k] = get(pick.knobs[k]);
        for (int k = 0; k < pick.knobs.length; k++) {
            if (pick.knobs[k].equals("offset")) changeOffset((int) Math.signum(pick.values[k]), MathUtil.clamp(0.012 * shotVelocity, 10, 25));
            else set(pick.knobs[k], pick.values[k]);
        }
        trial = pick;
        trialReview = r;
        trialSeverity = sev;
        thinking = r + ": " + pick.why + " -> trying " + pick.change();
        note("trying " + pick.id + ": " + pick.why + " -> " + pick.change());
        apply();
    }

    private double spread() {

        double mean = 0, var = 0;
        for (int k = 0; k < balls; k++) mean += ballErrors[k] / Math.max(1, balls);
        for (int k = 0; k < balls; k++) var += (ballErrors[k] - mean) * (ballErrors[k] - mean) / Math.max(1, balls);
        return Math.sqrt(var);
    }

    private void changeOffset(int direction, double step) {

        offsetStep = nextStep(offsetStep, offsetDirection, direction, step);
        offsetDirection = direction;
        lastChange = "offset";
        lastChangeKnob = targetOffset;
        targetOffset += direction * offsetStep;
    }

    private static double nextStep(double current, int lastDirection, int direction, double step) {

        if (!(current > 0)) return step;
        if (lastDirection == -direction) return Math.max(3, current * 0.5);
        return Math.min(2 * step, current * 1.25);
    }

    public String errorsText() {

        StringBuilder b = new StringBuilder();
        for (int k = 0; k < balls; k++) b.append(k > 0 ? " " : "").append(String.format(Locale.US, "%+.0f", ballErrors[k]));
        return b.length() > 0 ? b.toString() : "none";
    }

    public String gainsText() {
        return String.format(Locale.US, "kp_far %.4g, kp_close %.4g, kd %.4g, max_p %.3g, kv %.5f, ks %.3f, pre-kick %.2f V, burst push %.2f, burst lift %.2f, target offset %+.0f", gains.kpFar, gains.kpClose, gains.kd, gains.maxP, gains.kv, gains.ks, preKickVolts, burstFeedShare, burstLiftShare, targetOffset);
    }

    private void note(String s) {

        history.add(s);
        if (history.size() > 200) history.remove(0);
    }
}
