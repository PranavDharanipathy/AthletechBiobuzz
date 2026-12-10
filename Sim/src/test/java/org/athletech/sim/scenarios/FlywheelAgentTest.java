package org.athletech.sim.scenarios;

import com.qualcomm.robotcore.hardware.HardwareMap;

import org.athletech.sim.robotcode.SimClock;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelPIDVSCoefficients;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelAgentEngine;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelAgentEngine.Review;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelPlant;
import org.junit.Test;

import java.util.Random;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

public class FlywheelAgentTest {

    static final class Truth {
        double aim = 1460, firstHot, window = 25, contact = 0.04, firstContact = 0.24, interval = 0.3;
        int balls = 3;
        boolean human = true;
        java.util.function.Consumer<FlywheelAgentEngine> setup;
    }

    static final class Run {
        FlywheelAgentEngine engine;
        int reviews;
        Review lastReview = Review.NONE;
        double baseline = Double.NaN, firstGoodOffset = Double.NaN;
    }

    static Run run(FlywheelPlant start, FlywheelPIDVSCoefficients gains, Truth truth, boolean identify, boolean tune, double seconds, int maxReviews) {
        return run(new FlywheelBursts.Config(), start, gains, truth, identify, tune, seconds, maxReviews);
    }

    static Run run(FlywheelBursts.Config c, FlywheelPlant start, FlywheelPIDVSCoefficients gains, Truth truth, boolean identify, boolean tune, double seconds, int maxReviews) {

        Random rnd = new Random(7);
        FlywheelBursts.Plant plant = new FlywheelBursts.Plant(c, rnd);
        plant.load = c.startLoad;
        Run r = new Run();
        final boolean[] open = {false};
        try (SimClock clock = new SimClock()) {
            HardwareMap map = new HardwareMap();
            map.simVoltageSensor = () -> plant.bus;
            Flywheel code = new Flywheel(plant);
            code.setVelocityPIDVSCoefficients(gains);
            code.initVoltageSensor(map);
            FlywheelAgentEngine e = new FlywheelAgentEngine(code, gains, start, o -> open[0] = o, 1460);
            e.skipIdentify = !identify;
            e.skipTune = !tune;
            e.ballsPerBurst = truth.balls;
            if (truth.setup != null) truth.setup.accept(e);
            r.engine = e;
            double nextLoop = 0, openedAt = Double.NaN, nextBall = Double.NaN, readyAt = Double.NaN;
            int left = 0;
            double[] felt = new double[8];
            double[] feltStart = new double[8];
            double[] feltSum = new double[8];
            int[] feltN = new int[8];
            int hit = 0;
            for (double t = 0; t < seconds && (maxReviews <= 0 || r.reviews < maxReviews) && e.stage != FlywheelAgentEngine.Stage.DONE; t += FlywheelBursts.H) {
                if (t >= nextLoop) {
                    nextLoop = t + 0.03;
                    clock.set(t);
                    plant.readTime = t;
                    if (e.stage == FlywheelAgentEngine.Stage.READY_WAIT) {
                        if (Double.isNaN(readyAt)) readyAt = t + 0.6;
                        if (t >= readyAt) {
                            e.ready();
                            readyAt = Double.NaN;
                            left = truth.balls;
                            hit = 0;
                        }
                    }
                    if (e.stage == FlywheelAgentEngine.Stage.REVIEW_WAIT && hit > 0 && truth.human) {
                        Review h = human(felt, hit, truth);
                        if (h == Review.GOOD && Double.isNaN(r.firstGoodOffset)) r.firstGoodOffset = e.targetOffset;
                        e.review(h);
                        r.lastReview = h;
                        r.reviews++;
                        hit = 0;
                    }
                    e.update(t);
                    if (Double.isNaN(r.baseline) && e.stage != FlywheelAgentEngine.Stage.TUNE && e.history.size() > 0) r.baseline = baselineCost(e);
                    plant.pendingAt = t + 0.01;
                }
                plant.step(t);
                if (open[0] && Double.isNaN(openedAt)) {
                    openedAt = t;
                    nextBall = t + truth.firstContact;
                }
                if (!open[0]) {
                    openedAt = Double.NaN;
                    nextBall = Double.NaN;
                }
                if (nextBall == nextBall && t >= nextBall && left > 0 && hit < felt.length) {
                    feltStart[hit] = t;
                    feltSum[hit] = 0;
                    feltN[hit] = 0;
                    plant.ball(c.ballDrop);
                    hit++;
                    left--;
                    nextBall = t + truth.interval;
                }
                for (int k = 0; k < hit; k++) {
                    if (t - feltStart[k] <= truth.contact && t >= feltStart[k]) {
                        double own = c.ballDrop * Math.min(1, (t - feltStart[k]) / c.ballSeconds);
                        feltSum[k] += plant.w + own;
                        feltN[k]++;
                        felt[k] = feltSum[k] / feltN[k] - truth.aim + (k == 0 ? truth.firstHot : 0);
                    }
                }
            }
        }
        return r;
    }

    static double baselineCost(FlywheelAgentEngine e) {

        for (String s : e.history) {
            int i = s.indexOf("-> cost ");
            if (s.startsWith("baseline") && i > 0) return Double.parseDouble(s.substring(i + 8).trim());
        }
        return Double.NaN;
    }

    static Review human(double[] out, int n, Truth truth) {

        double w = truth.window, mean = 0, var = 0;
        for (int k = 0; k < n; k++) mean += out[k] / n;
        for (int k = 0; k < n; k++) var += (out[k] - mean) * (out[k] - mean) / n;
        double low = out[0], high = out[0];
        for (int k = 1; k < n; k++) {
            low = Math.min(low, out[k]);
            high = Math.max(high, out[k]);
        }
        if (mean > w * 0.6 && low > 0) return Review.TOO_HIGH;
        if (mean < -w * 0.6 && high < 0) return Review.TOO_LOW;
        boolean firstHigh = out[0] > w, lastLow = n > 1 && out[n - 1] < -w;
        if (firstHigh && lastLow) return Review.FIRST_HIGH_AND_LAST_LOW;
        if (firstHigh) return Review.FIRST_BALL_TOO_HIGH;
        if (lastLow) return Review.LAST_BALL_TOO_LOW;
        if (mean > w * 0.6) return Review.TOO_HIGH;
        if (mean < -w * 0.6) return Review.TOO_LOW;
        if (Math.sqrt(var) > w) return Review.EVERYTHING_INACCURATE;
        return Review.GOOD;
    }

    static FlywheelPIDVSCoefficients copy() {
        return FlywheelBursts.copyCoefficients();
    }

    @Test
    public void identifiesTheWheel() {

        FlywheelPlant guess = FlywheelPlant.fromConstants();
        guess.accelPerVolt = 120;
        guess.kv = 0.004;
        guess.coastVolts = 1.2;
        Run r = run(guess, copy(), new Truth(), true, false, 16, 0);
        FlywheelPlant p = r.engine.plant;
        FlywheelBursts.Config c = new FlywheelBursts.Config();
        System.out.println("identified " + p.describe() + "; truth accel " + c.accel + ", kv " + c.kv + ", ks+load " + (c.ks + c.startLoad) + ", coast " + c.coast);
        assertEquals("identified", p.source);
        assertEquals(c.accel, p.accelPerVolt, 0.15 * c.accel);
        assertEquals(c.kv, p.kv, 0.15 * c.kv);
        assertEquals(c.coast, p.coastVolts, 0.4 * c.coast);
    }

    @Test
    public void plainTuningFixesBadGains() {

        FlywheelPIDVSCoefficients bad = copy();
        bad.kpClose *= 0.3;
        bad.kpFar *= 0.3;
        Run r = run(FlywheelPlant.fromConstants(), bad, new Truth(), false, true, 200, 1);
        for (String s : r.engine.history) System.out.println("  " + s);
        assertTrue(r.engine.stage.toString(), r.engine.stage != FlywheelAgentEngine.Stage.TUNE && r.engine.stage != FlywheelAgentEngine.Stage.IDENTIFY);
        assertTrue(r.engine.bestCost + " vs " + r.baseline, r.engine.bestCost < 0.8 * r.baseline);
    }

    @Test
    public void reviewsBringTheBurstsIn() {

        Truth truth = new Truth();
        truth.aim = 1500;
        Run r = run(FlywheelPlant.fromConstants(), copy(), truth, false, false, 200, 10);
        for (String s : r.engine.history) System.out.println("  " + s);
        assertTrue("never got a GOOD burst", !Double.isNaN(r.firstGoodOffset));
        assertEquals(40, r.firstGoodOffset, new Truth().window);
    }

    @Test
    public void autotunerTunesOnBurstsThenReviewsItselfAndFinishes() {

        FlywheelPIDVSCoefficients soft = copy();
        soft.kpClose *= 0.5;
        Truth truth = new Truth();
        truth.balls = 4;
        truth.human = false;
        truth.setup = e -> {
            e.burstTune = true;
            e.autoReview = true;
        };
        Run r = run(FlywheelPlant.fromConstants(), soft, truth, false, false, 900, 0);
        for (String line : r.engine.history) System.out.println("  " + line);
        assertTrue("burst tuning should finish", r.engine.burstTuneDone);
        assertTrue(r.engine.burstBest + " vs " + r.engine.burstBaseline, r.engine.burstBest <= r.engine.burstBaseline);
        assertEquals("it should finish on its own", FlywheelAgentEngine.Stage.DONE, r.engine.stage);
    }

    @Test
    public void reviewsAreDiagnosedAndFixedUntilFourGood() {

        FlywheelPIDVSCoefficients weak = copy();
        weak.kpClose *= 0.35;
        weak.kpFar *= 0.35;
        Truth truth = new Truth();
        truth.balls = 4;
        truth.interval = 0.22;
        truth.setup = e -> {
            e.goodToFinish = 4;
            e.maxReviewBursts = 0;
        };
        Run r = run(FlywheelPlant.fromConstants(), weak, truth, false, false, 2400, 0);
        int tried = 0;
        for (String line : r.engine.history) {
            System.out.println("  " + line);
            if (line.startsWith("trying ")) tried++;
        }
        assertEquals("4 GOOD in a row should finish it", FlywheelAgentEngine.Stage.DONE, r.engine.stage);
        assertTrue("it should have reasoned about causes", tried > 0);
        assertTrue("took " + r.engine.bursts + " bursts", r.engine.bursts <= 40);
    }

    @Test
    public void reviewBurstWaitsAsLongAsItTakes() {

        Truth truth = new Truth();
        truth.balls = 4;
        truth.human = false;
        Run r = run(FlywheelPlant.fromConstants(), copy(), truth, false, false, 120, 0);
        assertEquals("no review for 2 minutes: it must still be waiting, not shooting again", FlywheelAgentEngine.Stage.REVIEW_WAIT, r.engine.stage);
        assertEquals("exactly one burst fired", 1, r.engine.bursts);
    }

    @Test
    public void everyBurstWaitsForTheReview() {

        Truth truth = new Truth();
        truth.balls = 4;
        truth.human = false;
        truth.setup = e -> e.burstTune = true;
        Run r = run(FlywheelPlant.fromConstants(), copy(), truth, false, false, 60, 0);
        assertEquals("after the first tuning burst it must wait for the review", FlywheelAgentEngine.Stage.REVIEW_WAIT, r.engine.stage);
        assertEquals(1, r.engine.bursts);
    }

    @Test
    public void stepTuningCoversEveryTableSpeed() {

        Truth truth = new Truth();
        truth.setup = e -> e.tuneSpeeds = new double[] {1400, 1520};
        FlywheelPIDVSCoefficients bad = copy();
        bad.kpClose *= 0.3;
        bad.kpFar *= 0.3;
        Run r = run(FlywheelPlant.fromConstants(), bad, truth, false, true, 400, 1);
        for (String line : r.engine.history) System.out.println("  " + line);
        assertTrue(r.engine.bestCost + " vs " + r.baseline, r.engine.bestCost < 0.8 * r.baseline);
    }

    @Test
    public void twoMotorWheelGetsReidentifiedAndRetuned() {

        FlywheelBursts.Config c = new FlywheelBursts.Config();
        c.accel = 2 * c.accel;
        Run r = run(c, FlywheelPlant.fromConstants(), copy(), new Truth(), true, true, 240, 1);
        for (String line : r.engine.history) System.out.println("  " + line);
        assertEquals(c.accel, r.engine.plant.accelPerVolt, 0.2 * c.accel);
        assertTrue(r.engine.bestCost + " vs " + r.baseline, r.engine.bestCost <= r.baseline);
    }
}
