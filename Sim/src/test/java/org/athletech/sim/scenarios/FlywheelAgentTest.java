package org.athletech.sim.scenarios;

import org.athletech.sim.config.MeasuredPlant;
import com.qualcomm.robotcore.hardware.HardwareMap;

import org.athletech.sim.robotcode.SimClock;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelPIDVSCoefficients;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelAgentEngine;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelAgentEngine.Counts;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelPlant;
import org.junit.Test;

import java.util.Random;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertTrue;

public class FlywheelAgentTest {

    static final class Truth {
        //aim: the wheel speed that lands a ball dead center; window: how far off still goes in
        double aim = 1460, window = 25, contact = 0.04, firstContact = MeasuredPlant.get("fly.firstContact"), interval = MeasuredPlant.get("fly.interval");
        //> 0: interval is at this intake speed and grows as the feed slows (balls pushed in a line)
        double feedFull;
        //a person miscounts this share of balls (any category); this share of balls goes wide whatever the speed
        double miscount, wide;
        int balls = 3;
        boolean human = true;
        java.util.function.Consumer<FlywheelAgentEngine> setup;
    }

    static final class Run {
        FlywheelAgentEngine engine;
        int reviews;
    }

    static Run run(FlywheelPlant start, FlywheelPIDVSCoefficients gains, Truth truth, boolean identify, boolean tune, double seconds, int maxReviews) {
        return run(new FlywheelBursts.Config(), start, gains, truth, identify, tune, seconds, maxReviews);
    }

    static Run run(FlywheelBursts.Config c, FlywheelPlant start, FlywheelPIDVSCoefficients gains, Truth truth, boolean identify, boolean tune, double seconds, int maxReviews) {

        Random rnd = new Random(7), person = new Random(11);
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
            double nextLoop = 0, nextBall = Double.NaN, readyAt = Double.NaN;
            boolean wasOpen = false;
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
                    if (e.waitsForCounts() && hit > 0 && truth.human) {
                        e.review(count(felt, hit, truth, person));
                        r.reviews++;
                        hit = 0;
                    }
                    e.update(t);
                    plant.pendingAt = t + 0.01;
                }
                plant.step(t);
                if (open[0] && !wasOpen) nextBall = t + truth.firstContact;
                if (!open[0]) nextBall = Double.NaN;
                wasOpen = open[0];
                if (nextBall == nextBall && t >= nextBall && left > 0 && hit < felt.length) {
                    feltStart[hit] = t;
                    feltSum[hit] = 0;
                    feltN[hit] = 0;
                    plant.ball(c.ballDrop);
                    hit++;
                    left--;
                    nextBall = t + (truth.feedFull > 0 ? truth.interval * truth.feedFull / e.feedVelocity : truth.interval);
                }
                for (int k = 0; k < hit; k++) {
                    if (t - feltStart[k] <= truth.contact && t >= feltStart[k]) {
                        double own = c.ballDrop * Math.min(1, (t - feltStart[k]) / c.ballSeconds);
                        feltSum[k] += plant.w + own;
                        feltN[k]++;
                        felt[k] = feltSum[k] / feltN[k] - truth.aim;
                    }
                }
            }
        }
        return r;
    }

    //what a person standing there counts: where each ball landed, no order, sometimes wrong
    static Counts count(double[] felt, int n, Truth truth, Random person) {

        Counts c = new Counts(0, 0, 0, 0);
        for (int k = 0; k < n; k++) {
            int where = person.nextDouble() < truth.wide ? 3 : felt[k] < -truth.window ? 1 : felt[k] > truth.window ? 2 : 0;
            if (person.nextDouble() < truth.miscount) where = person.nextInt(4);
            if (where == 0) c.in++;
            else if (where == 1) c.shortBalls++;
            else if (where == 2) c.longBalls++;
            else c.wide++;
        }
        return c;
    }

    static FlywheelPIDVSCoefficients copy() {
        return FlywheelBursts.copyCoefficients();
    }

    static Truth spaced(double aim) {

        Truth truth = new Truth();
        truth.balls = 4;
        truth.aim = aim;
        truth.interval = 0.5;
        return truth;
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

    //the real wheel ran with ks 0.61 from IDENTIFY: ~0.75 V too much, the observer carried it as load (TeleOps 2028-06-12)
    @Test
    public void holdsFitTheFeedforward() {

        FlywheelPIDVSCoefficients wrong = copy();
        FlywheelBursts.Config c = new FlywheelBursts.Config();
        wrong.ks = c.ks + c.startLoad + 0.75;
        wrong.kv = 1.08 * c.kv;
        Truth truth = new Truth();
        truth.setup = e -> e.tuneSpeeds = new double[] {1400, 1520};
        Run r = run(FlywheelPlant.fromConstants(), wrong, truth, false, true, 20, 0);
        for (String line : r.engine.history) System.out.println("  " + line);
        System.out.println("truth kv " + c.kv + ", ks+load " + (c.ks + c.startLoad) + "; fitted kv " + r.engine.holdKv + ", ks " + r.engine.holdKs + ", rms " + r.engine.holdFitRms);
        assertTrue("holds finished: " + r.engine.stage, r.engine.stage == FlywheelAgentEngine.Stage.TUNE);
        assertEquals(c.kv, r.engine.gains.kv, 0.05 * c.kv);
        assertEquals(c.ks + c.startLoad, r.engine.gains.ks, 0.15);
    }

    @Test
    public void wheelOnlyEndsAfterTuningWithoutBalls() {

        Truth truth = new Truth();
        truth.setup = e -> {
            e.wheelOnly = true;
            e.tuneRounds = 1;
        };
        Run r = run(FlywheelPlant.fromConstants(), copy(), truth, true, true, 400, 0);
        for (String line : r.engine.history) System.out.println("  " + line);
        assertEquals(FlywheelAgentEngine.Stage.DONE, r.engine.stage);
        assertEquals(0, r.engine.bursts);
        assertEquals(0, r.reviews);
        assertTrue(r.engine.voltJitter == r.engine.voltJitter);
    }

    @Test
    public void plainTuningFixesBadGains() {

        FlywheelPIDVSCoefficients bad = copy();
        bad.kpClose *= 0.3;
        bad.kpFar *= 0.3;
        Truth truth = new Truth();
        //TUNE alone on the code's feedforward, as before HOLDS existed (holdsFitTheFeedforward tests HOLDS)
        truth.setup = e -> e.skipHolds = true;
        Run r = run(FlywheelPlant.fromConstants(), bad, truth, false, true, 250, 1);
        for (String s : r.engine.history) System.out.println("  " + s);
        assertTrue(r.engine.stage.toString(), r.engine.stage != FlywheelAgentEngine.Stage.TUNE && r.engine.stage != FlywheelAgentEngine.Stage.IDENTIFY);
        assertTrue(r.engine.bestCost + " vs " + r.engine.baselineCost, r.engine.bestCost < 0.8 * r.engine.baselineCost);
        assertTrue("the baseline is run twice to know the noise", r.engine.trialNoise == r.engine.trialNoise);
    }

    @Test
    public void stepTuningCoversEveryTableSpeed() {

        Truth truth = new Truth();
        //TUNE alone on the code's feedforward, as before HOLDS existed (holdsFitTheFeedforward tests HOLDS)
        truth.setup = e -> {
            e.tuneSpeeds = new double[] {1400, 1520};
            e.skipHolds = true;
        };
        FlywheelPIDVSCoefficients bad = copy();
        bad.kpClose *= 0.3;
        bad.kpFar *= 0.3;
        Run r = run(FlywheelPlant.fromConstants(), bad, truth, false, true, 500, 1);
        for (String line : r.engine.history) System.out.println("  " + line);
        assertTrue(r.engine.bestCost + " vs " + r.engine.baselineCost, r.engine.bestCost < 0.8 * r.engine.baselineCost);
    }

    @Test
    public void twoMotorWheelGetsReidentifiedAndRetuned() {

        FlywheelBursts.Config c = new FlywheelBursts.Config();
        c.accel = 2 * c.accel;
        Run r = run(c, FlywheelPlant.fromConstants(), copy(), new Truth(), true, true, 300, 1);
        for (String line : r.engine.history) System.out.println("  " + line);
        assertEquals(c.accel, r.engine.plant.accelPerVolt, 0.2 * c.accel);
        assertTrue(r.engine.bestCost + " vs " + r.engine.baselineCost, r.engine.bestCost <= r.engine.baselineCost);
    }

    static Truth bunched(double intervalAtFull, double aim) {

        Truth truth = new Truth();
        truth.balls = 4;
        truth.aim = aim;
        truth.interval = intervalAtFull;
        truth.feedFull = 2300;
        truth.setup = e -> {
            e.feedTune = true;
            e.feedVelocity = 2300;
        };
        return truth;
    }

    @Test
    public void feedTuningSpacesBunchedBalls() {

        Truth truth = bunched(0.05, 1460);
        Run r = run(FlywheelPlant.fromConstants(), copy(), truth, false, false, 900, 0);
        for (String line : r.engine.history) System.out.println("  " + line);
        FlywheelAgentEngine e = r.engine;
        assertTrue("feed tuning should finish", e.feedTuneDone);
        assertTrue("balls 0.05 s apart can't all be on speed: it must slow the feed, got " + e.feedVelocity, e.feedVelocity < 2300);
        assertEquals("it keeps a feed that passed", e.feedPass, e.feedVelocity, 0.5);
        assertTrue("the fastest passing feed, not just any: " + e.feedVelocity + " vs failed " + e.feedFail, e.feedFail <= 1.1 * e.feedPass);
        boolean levelled = false;
        for (String line : e.history) levelled |= line.contains("(LEVEL,");
        assertTrue("then it goes on to the counted LEVEL bursts", levelled);
    }

    //2028-06-11: FEED from full speed takes 2 counted bursts a step down 2300 -> 1725 -> 1294 -> 971 ... Pranav stopped it at 971.
    //From a guess it searches both ways: same answer as from full, in fewer bursts, and it goes faster when the guess is slow
    @Test
    public void feedFromAGuessFindsTheSameFeedInFewerBursts() {

        Truth full = bunched(0.05, 1460);
        Run fromFull = run(FlywheelPlant.fromConstants(), copy(), full, false, false, 900, 0);
        Truth guess = bunched(0.05, 1460);
        guess.setup = e -> {
            e.feedTune = true;
            e.feedVelocity = 1000;
        };
        Run fromGuess = run(FlywheelPlant.fromConstants(), copy(), guess, false, false, 900, 0);
        for (String line : fromGuess.engine.history) if (line.contains("feed")) System.out.println("  " + line);
        FlywheelAgentEngine a = fromFull.engine, g = fromGuess.engine;
        assertTrue("both finish FEED", a.feedTuneDone && g.feedTuneDone);
        System.out.printf("FEED from 2300: %.0f in %d bursts to finish FEED; from 1000: %.0f in %d%n", a.feedVelocity, feedBursts(a), g.feedVelocity, feedBursts(g));
        assertTrue("from the guess it still keeps the fastest passing feed: " + g.feedVelocity + " vs failed " + g.feedFail, g.feedFail <= 1.1 * g.feedPass);
        assertEquals("same feed either way (within a split)", a.feedVelocity, g.feedVelocity, 0.12 * a.feedVelocity);
        assertTrue("fewer counted bursts from the guess: " + feedBursts(g) + " vs " + feedBursts(a), feedBursts(g) < feedBursts(a));
    }

    static int feedBursts(FlywheelAgentEngine e) {

        int n = 0;
        for (String line : e.history) if (line.contains("(FEED,")) n++;
        return n;
    }

    @Test
    public void spacedFeedIsKept() {

        Truth truth = bunched(0.6, 1460);
        Run r = run(FlywheelPlant.fromConstants(), copy(), truth, false, false, 300, 0);
        for (String line : r.engine.history) System.out.println("  " + line);
        assertTrue(r.engine.feedTuneDone);
        assertEquals(2300, r.engine.feedVelocity, 0.5);
    }

    @Test
    public void levelFindsTheTargetFromCounts() {

        Run r = run(FlywheelPlant.fromConstants(), copy(), spaced(1500), false, false, 1500, 0);
        for (String line : r.engine.history) System.out.println("  " + line);
        FlywheelAgentEngine e = r.engine;
        assertNull("it should finish", e.phase);
        assertEquals("the table is 40 low: the offset should land inside the window of +40", 40, e.targetOffset, new Truth().window);
        assertTrue(e.result, e.verifyIn >= 0.75 * e.verifyBalls);
    }

    @Test
    public void centeredTargetStaysPutThroughMiscounts() {

        Truth truth = spaced(1460);
        truth.miscount = 0.25;
        Run r = run(FlywheelPlant.fromConstants(), copy(), truth, false, false, 1500, 0);
        for (String line : r.engine.history) System.out.println("  " + line);
        assertNull(r.engine.phase);
        assertTrue("a quarter of the counts wrong must not walk the target off: " + r.engine.targetOffset, Math.abs(r.engine.targetOffset) <= truth.window);
        assertTrue("moved " + r.engine.levelMoves + " times", r.engine.levelMoves <= 2);
    }

    @Test
    public void wideMissesNeverMoveTheSpeed() {

        Truth truth = spaced(1460);
        truth.wide = 0.4;
        Run r = run(FlywheelPlant.fromConstants(), copy(), truth, false, false, 1500, 0);
        for (String line : r.engine.history) System.out.println("  " + line);
        assertNull(r.engine.phase);
        assertEquals(0, r.engine.targetOffset, 0.5);
        assertTrue(r.engine.result, r.engine.result.contains("aim"));
    }

    @Test
    public void june10RunIsFixed() {

        Run r = run(FlywheelPlant.fromConstants(), copy(), bunched(0.05, 1500), false, false, 2400, 0);
        for (String line : r.engine.history) System.out.println("  " + line);
        FlywheelAgentEngine e = r.engine;
        assertNull("feed, level and verify should all finish", e.phase);
        assertTrue("feed slowed: " + e.feedVelocity, e.feedVelocity < 2300);
        assertEquals(40, e.targetOffset, new Truth().window);
        assertTrue(e.result, e.verifyIn >= 0.75 * e.verifyBalls);
        assertTrue("bursts " + e.bursts, e.bursts <= 30);
    }

    @Test
    public void countsWaitAsLongAsItTakes() {

        Truth truth = spaced(1460);
        truth.human = false;
        Run r = run(FlywheelPlant.fromConstants(), copy(), truth, false, false, 120, 0);
        assertTrue("no counts for 2 minutes: it must still be waiting, not shooting again", r.engine.waitsForCounts());
        assertEquals("exactly one burst fired", 1, r.engine.bursts);
    }

    //2028-06-10 22:01: the wheel saw 3 of 4 balls every burst while all 4 went in. FEED goes by the count, so it must pass
    @Test
    public void feedPassesOnTheCountWhenTheWheelMissesBalls() {

        double before = org.firstinspires.ftc.teamcode.Constants.FlywheelConstants.FLYWHEEL_CONTACT_DROP;
        org.firstinspires.ftc.teamcode.Constants.FlywheelConstants.FLYWHEEL_CONTACT_DROP = 1e9;
        try {
            Run r = run(FlywheelPlant.fromConstants(), copy(), bunched(0.6, 1460), false, false, 300, 0);
            for (String line : r.engine.history) System.out.println("  " + line);
            assertEquals("the wheel saw no ball at all", 0, r.engine.balls);
            assertTrue(r.engine.feedTuneDone);
            assertEquals("all in by the count: full feed kept", 2300, r.engine.feedVelocity, 0.5);
        }
        finally {
            org.firstinspires.ftc.teamcode.Constants.FlywheelConstants.FLYWHEEL_CONTACT_DROP = before;
        }
    }
}
