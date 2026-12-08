package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelPIDVSCoefficients;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

public final class FlywheelAgentEngine {

    public interface Feeder {
        void feed(boolean open);
    }

    public enum Stage {
        IDENTIFY, TUNE, READY_WAIT, SPIN, FIRE, REVIEW_WAIT, DONE
    }

    public enum Review {
        NONE, TOO_HIGH, TOO_LOW, FIRST_BALL_TOO_HIGH, LAST_BALL_TOO_LOW, FIRST_HIGH_AND_LAST_LOW, EVERYTHING_INACCURATE, GOOD
    }

    public static final double[][] IDENTIFY_PLAN = {{0.35, 1.6}, {0, 1.4}, {0.6, 1.6}, {0, 1.4}, {0.85, 1.6}, {0.5, 1.2}, {0.7, 1.2}, {0, 1.8}};
    private static final double TRIAL_SECONDS = 5.5;
    private static final String[] KNOBS = {"kp_far", "kp_close", "kd", "max_p"};

    public double shotVelocity, band = 25, maxSpeed, stepUp = 250, stepDown = 100;
    public int ballsPerBurst = 3, tuneRounds = 3;
    public double fireSeconds = 2.5, spinTimeout = 3;
    public boolean skipIdentify, skipTune;

    public final FlywheelPlant plant;
    public final FlywheelIdentifier identifier = new FlywheelIdentifier();
    public final FlywheelPIDVSCoefficients gains;
    public double targetOffset, preKickVolts, burstFeedShare, burstLiftShare, firstBallTrim;

    public Stage stage = Stage.IDENTIFY;
    public String status = "";
    public final List<String> history = new ArrayList<>();
    public Review selfReview = Review.NONE, lastHumanReview = Review.NONE;
    public int bursts;
    public double[] ballErrors = new double[16], ballDrops = new double[16], ballAccels = new double[16];
    public int balls;
    public double trialCost = Double.NaN, bestCost = Double.NaN;

    private final Flywheel flywheel;
    private final Feeder feeder;
    private double stageStart = Double.NaN, lastStable = Double.NaN, lastContactTime;
    private int planIndex, contactsAtFire, knobIndex, candidate, round;
    private boolean ready, cut, upFirst;
    private Review pending = Review.NONE;
    private double[] trialStats = new double[6];
    private double factor = 1.35, baseValue;
    private String lastChange = "";
    private double lastChangeKnob = Double.NaN, offsetStep, trimStep;
    private int offsetDirection, trimDirection;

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
        firstBallTrim = flywheel.firstBallTrim;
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
        switch (stage) {
            case IDENTIFY:
                identify(now, t);
                break;
            case TUNE:
                tune(now, t);
                break;
            case READY_WAIT:
                hold(target(), false);
                status = String.format(Locale.US, "burst %d: load %d balls, then READY. Target %.0f (offset %+.0f)", bursts + 1, ballsPerBurst, target(), targetOffset);
                if (ready) begin(Stage.SPIN, now);
                break;
            case SPIN:
                hold(target(), false);
                if (Math.abs(flywheel.getBallSpeed() - target()) > band * 0.6) lastStable = now;
                if (now - lastStable >= 0.25 || t > spinTimeout) {
                    contactsAtFire = flywheel.getContacts();
                    balls = 0;
                    begin(Stage.FIRE, now);
                }
                status = "spinning to " + Math.round(target());
                break;
            case FIRE:
                fire(now, t);
                break;
            case REVIEW_WAIT:
                hold(target(), false);
                status = String.format(Locale.US, "burst %d done (%d balls). Self-review: %s. Pick REVIEW, then SUBMIT", bursts, balls, selfReview);
                if (pending != Review.NONE) {
                    adjust(pending);
                    pending = Review.NONE;
                    begin(Stage.READY_WAIT, now);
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
        flywheel.firstBallTrim = firstBallTrim;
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

    private double trialTarget(double t) {

        double top = target();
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
            status = String.format(Locale.US, "tuning round %d/%d, %s: %.0f -> %.0f", round + 1, tuneRounds, knobIndex < 0 ? "baseline" : KNOBS[knobIndex] + " = " + String.format(Locale.US, "%.4g", get(KNOBS[knobIndex])), flywheel.getCurrentVelocity(), target);
            return;
        }
        double rms = trialStats[4] > 0 ? Math.sqrt(trialStats[3] / trialStats[4]) : 0;
        double rise = Double.isNaN(trialStats[2]) ? 1.8 : trialStats[2];
        trialCost = trialStats[1] + 0.5 * trialStats[5] + 0.3 * rise + trialStats[0] / 60 + rms / 10;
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
            ballDrops[balls] = flywheel.observer.ballDrop;
            ballAccels[balls] = flywheel.lastContactAccel;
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
            begin(Stage.REVIEW_WAIT, now);
        }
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

    private void adjust(Review human) {

        double step = MathUtil.clamp(0.012 * shotVelocity, 10, 25);
        Review self = selfReview;
        double first = balls > 0 ? ballErrors[0] : 0, last = balls > 0 ? ballErrors[balls - 1] : 0;
        boolean opposite = (human == Review.TOO_HIGH && lastHumanReview == Review.TOO_LOW) || (human == Review.TOO_LOW && lastHumanReview == Review.TOO_HIGH);
        if (opposite && !lastChange.isEmpty() && !lastChange.equals("offset") && !lastChange.equals("trim")) {
            note("you said the opposite of last burst: the last change (" + lastChange + ") went too far, taking half of it back");
            undoHalf();
        }
        lastHumanReview = human;
        String why;
        switch (human) {
            case TOO_HIGH:
                if (self == Review.TOO_HIGH || self == Review.FIRST_BALL_TOO_HIGH) {
                    why = "balls hit the wheel fast (" + errorsText() + "): the controller ran over, softening kp_close";
                    change("kp_close", gains.kpClose * 0.85);
                }
                else {
                    why = "speeds were on target (" + errorsText() + ") yet the balls flew high: the target is too high";
                    changeOffset(-1, step);
                }
                break;
            case TOO_LOW:
                if (self == Review.TOO_LOW || self == Review.LAST_BALL_TOO_LOW) {
                    why = "balls hit the wheel slow (" + errorsText() + "): recovery is short, raising kp_far and the burst push";
                    change("kp_far", gains.kpFar * 1.15);
                    burstFeedShare = Math.min(1.2, burstFeedShare + 0.15);
                }
                else {
                    why = "speeds were on target yet the balls fell short: the target is too low";
                    changeOffset(1, step);
                }
                break;
            case FIRST_BALL_TOO_HIGH:
                if (first > band) {
                    why = String.format(Locale.US, "the first ball met the wheel %.0f fast: lowering the pre-kick and first-ball trim", first);
                    preKickVolts = Math.max(0, preKickVolts - 0.2);
                }
                else why = String.format(Locale.US, "the first ball met the wheel at %+.0f yet flew high: it flies hotter than the rest at the same speed", first);
                changeTrim(-1, step);
                break;
            case LAST_BALL_TOO_LOW:
                why = last < -band ? String.format(Locale.US, "the last ball met the wheel %.0f slow: more push through the burst", last) : "the last ball met the wheel on speed yet fell short: lifting the burst aim";
                if (last < -band) burstFeedShare = Math.min(1.2, burstFeedShare + 0.2);
                else burstLiftShare = Math.min(0.7, burstLiftShare + 0.1);
                break;
            case FIRST_HIGH_AND_LAST_LOW:
                why = String.format(Locale.US, "the burst sags from first (%+.0f) to last (%+.0f): trimming the first ball down and pushing harder through the burst", first, last);
                changeTrim(-1, step * 0.5);
                burstFeedShare = Math.min(1.2, burstFeedShare + 0.15);
                break;
            case EVERYTHING_INACCURATE:
                double spread = spread();
                if (spread > band) {
                    why = String.format(Locale.US, "the wheel itself scattered (%.0f ticks/s between balls): steadier holding, kd up", spread);
                    change("kd", Math.max(gains.kd, 1e-5) * 1.25);
                }
                else why = String.format(Locale.US, "the wheel was steady (%.0f ticks/s between balls): the scatter isn't the flywheel (balls, hood, aim), nothing changed", spread);
                break;
            case GOOD:
                why = "good burst: keeping everything";
                lastChange = "";
                break;
            default:
                why = "no review";
                break;
        }
        if (human != self && self != Review.NONE && human != Review.GOOD) note("note: you said " + human + ", the wheel's speeds say " + self);
        note("burst " + bursts + " review " + human + ": " + why + ". Now " + gainsText());
        apply();
    }

    private double spread() {

        double mean = 0, var = 0;
        for (int k = 0; k < balls; k++) mean += ballErrors[k] / Math.max(1, balls);
        for (int k = 0; k < balls; k++) var += (ballErrors[k] - mean) * (ballErrors[k] - mean) / Math.max(1, balls);
        return Math.sqrt(var);
    }

    private void change(String k, double v) {

        lastChange = k;
        lastChangeKnob = get(k);
        set(k, v);
    }

    private void changeOffset(int direction, double step) {

        offsetStep = nextStep(offsetStep, offsetDirection, direction, step);
        offsetDirection = direction;
        lastChange = "offset";
        lastChangeKnob = targetOffset;
        targetOffset += direction * offsetStep;
    }

    private void changeTrim(int direction, double step) {

        trimStep = nextStep(trimStep, trimDirection, direction, step);
        trimDirection = direction;
        lastChange = "trim";
        lastChangeKnob = firstBallTrim;
        firstBallTrim += direction * trimStep;
    }

    private static double nextStep(double current, int lastDirection, int direction, double step) {

        if (!(current > 0)) return step;
        if (lastDirection == -direction) return Math.max(3, current * 0.5);
        return Math.min(2 * step, current * 1.25);
    }

    private void undoHalf() {

        if (lastChange.equals("offset")) targetOffset = 0.5 * (targetOffset + lastChangeKnob);
        else if (lastChange.equals("trim")) firstBallTrim = 0.5 * (firstBallTrim + lastChangeKnob);
        else if (!lastChange.isEmpty()) set(lastChange, 0.5 * (get(lastChange) + lastChangeKnob));
        lastChange = "";
    }

    public String errorsText() {

        StringBuilder b = new StringBuilder();
        for (int k = 0; k < balls; k++) b.append(k > 0 ? " " : "").append(String.format(Locale.US, "%+.0f", ballErrors[k]));
        return b.length() > 0 ? b.toString() : "none";
    }

    public String gainsText() {
        return String.format(Locale.US, "kp_far %.4g, kp_close %.4g, kd %.4g, max_p %.3g, kv %.5f, ks %.3f, pre-kick %.2f V, burst push %.2f, burst lift %.2f, first-ball trim %+.0f, target offset %+.0f", gains.kpFar, gains.kpClose, gains.kd, gains.maxP, gains.kv, gains.ks, preKickVolts, burstFeedShare, burstLiftShare, firstBallTrim, targetOffset);
    }

    private void note(String s) {

        history.add(s);
        if (history.size() > 200) history.remove(0);
    }
}
