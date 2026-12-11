package org.athletech.sim.scenarios;

import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelPIDVSCoefficients;
import org.firstinspires.ftc.teamcode.Tuners.ShooterHyperTuning.HyperTune;
import org.firstinspires.ftc.teamcode.Tuners.ShooterHyperTuning.OnlineTuner;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.junit.Assume;
import org.junit.Test;

import java.io.File;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.List;

import java.util.Random;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

public class HyperTuningTest {

    @Test
    public void onlineTunerFindsTheBottomThroughNoise() {

        Random rnd = new Random(1);
        OnlineTuner t = new OnlineTuner("bowl", 3, new OnlineTuner.Knob("a", 0, -5, 5, 1, 0.05), new OnlineTuner.Knob("b", 0, -5, 5, 1, 0.05));
        for (int k = 0; k < 600; k++) {
            double a = t.value("a"), b = t.value("b");
            double cost = 1 + (a - 3) * (a - 3) + 2 * (b + 1) * (b + 1);
            t.submit(cost * (1 + 0.05 * rnd.nextGaussian()));
            assertTrue(a >= -5 && a <= 5 && b >= -5 && b <= 5);
        }
        assertEquals(3, t.value("a"), 0.6);
        assertEquals(-1, t.value("b"), 0.5);
        assertTrue(t.baseline < 0.5 * t.firstBaseline);
    }

    @Test
    public void onlineTunerDoesNotChaseNoise() {

        Random rnd = new Random(2);
        OnlineTuner t = new OnlineTuner("flat", 3, new OnlineTuner.Knob("a", 1, 0, 2, 0.2, 0.01));
        for (int k = 0; k < 300; k++) t.submit(10 * (1 + 0.01 * rnd.nextGaussian()));
        assertEquals(1, t.value("a"), 0.25);
    }

    @Test
    public void flywheelTunerScoresBurstsAndSteadyWindows() {

        double small = burstCost(50), big = burstCost(120);
        assertTrue("small dip " + small + " big dip " + big, big > small && small > 0);
    }

    static HyperTune.FlywheelTune tuner() {

        FlywheelPIDVSCoefficients c = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS;
        FlywheelPIDVSCoefficients copy = new FlywheelPIDVSCoefficients(c.kpFar, c.kpClose, c.kiFar, c.kiClose, c.kd, c.kv, c.ks, c.ksSignWidth, c.iSwitch, c.pSwitch, c.kISmash, c.minP, c.maxP, c.minI, c.maxI, c.minD, c.maxD);
        return new HyperTune.FlywheelTune(copy, 0.35, 0.035, 165, 0.0005);
    }

    static double burstCost(double dip) {

        HyperTune.FlywheelTune h = run(new double[] {10.2, 10.5, 10.8, 11.1}, new double[] {dip, dip, dip, dip}, 10, 11.2, 0, 3);
        assertTrue("steady windows scored", !Double.isNaN(h.lastSteadyCost));
        assertEquals(1, h.bursts);
        assertEquals(4, h.balls);
        return h.lastShotCost;
    }

    //balls hit at ballTimes and pull the wheel down over `spread` loops; after the feed the wheel can overshoot by `overshoot`
    static HyperTune.FlywheelTune run(double[] ballTimes, double[] dips, double feedFrom, double feedTo, double overshoot, int spread) {

        HyperTune.FlywheelTune h = tuner();
        Random rnd = new Random(4);
        double v = 1450, t = 0, pull = 0;
        int left = 0;
        for (int k = 0; k < 1000; k++, t += 0.02) {
            boolean feeding = t > feedFrom && t < feedTo;
            for (int b = 0; b < ballTimes.length; b++) {
                if (Math.abs(t - ballTimes[b]) < 0.01) {
                    pull = dips[b] / spread;
                    left = spread;
                }
            }
            if (left > 0) {
                v -= pull;
                left--;
            }
            else {
                double aim = 1450 + (t > feedTo + 0.4 && t < feedTo + 0.7 ? overshoot : 0);
                v += (aim - v) * 0.15;
            }
            h.update(t, 1450, v + 2 * rnd.nextGaussian(), feeding);
        }
        return h;
    }

    @Test
    public void flywheelTunerCountsEachBallOnceEvenLateOrSlow() {

        //a slow dip over 4 loops is one ball, and one landing 0.5 s after the blocker closed still counts
        HyperTune.FlywheelTune h = run(new double[] {10.2, 11.7}, new double[] {90, 90}, 10, 11.2, 0, 4);
        assertEquals(2, h.balls);
        assertEquals(1, h.bursts);
    }

    @Test
    public void flywheelTunerIgnoresOvershootAndScoresIt() {

        //settling down from an overshoot is not a ball, but the overshoot just after the burst costs
        HyperTune.FlywheelTune calm = run(new double[] {10.2}, new double[] {90}, 10, 10.4, 0, 2);
        HyperTune.FlywheelTune over = run(new double[] {10.2}, new double[] {90}, 10, 10.4, 60, 2);
        assertEquals(1, over.balls);
        assertTrue("overshoot " + over.lastShotCost + " vs calm " + calm.lastShotCost, over.lastShotCost > calm.lastShotCost + 10);
        assertTrue("overshoot " + over.lastOvershoot, over.lastOvershoot > 30);
    }

    @Test
    public void flywheelTunerWeighsLaterBallsMore() {

        //the same slow-to-recover ball costs more as the third of a burst than as the first
        HyperTune.FlywheelTune first = run(new double[] {10.2, 10.6, 11.0}, new double[] {160, 60, 60}, 10, 11.2, 0, 2);
        HyperTune.FlywheelTune third = run(new double[] {10.2, 10.6, 11.0}, new double[] {60, 60, 160}, 10, 11.2, 0, 2);
        assertEquals(3, first.balls);
        assertEquals(3, third.balls);
        assertTrue("third " + third.lastShotCost + " vs first " + first.lastShotCost, third.lastShotCost > first.lastShotCost);
    }

    //a knob that does nothing: noise alone used to get ~37% of trials kept at 15% noise (each keep also took the lucky low cost as the
    //new baseline); now it measures longer when noisy and keeps under 15%
    @Test
    public void onlineTunerSamplesMoreWhenNoisyAndRarelyKeepsNoise() {

        int[] clean = flat(0.002), noisy = flat(0.15);
        double cleanSamples = (double) clean[0] / clean[1], noisySamples = (double) noisy[0] / noisy[1];
        assertTrue("samples clean " + cleanSamples + " noisy " + noisySamples, noisySamples > cleanSamples + 1);
        assertTrue("kept " + noisy[2] + " of " + noisy[1], noisy[2] < 0.15 * noisy[1]);
    }

    //{submits, trials, keeps} on a cost no knob changes
    static int[] flat(double noise) {

        Random rnd = new Random(5);
        OnlineTuner t = new OnlineTuner("flat", 2, new OnlineTuner.Knob("a", 1, 0, 2, 0.2, 0.01));
        int submits = 0;
        while (t.trials < 400) {
            t.submit(10 * (1 + noise * rnd.nextGaussian()));
            submits++;
        }
        return new int[] {submits, t.trials, t.keeps};
    }

    //the real 2028-05-13 TeleOp, when its log is pulled: the tuner finds the balls tools/shot_video.py finds (64)
    @Test
    public void flywheelTunerFindsTheBallsInARealMatchLog() throws Exception {

        File run = new File("../logs/RobotLog/20280513-230945-RedTeleOp");
        Assume.assumeTrue(new File(run, "frames.bin").isFile() || new File(run, "frames.bin.gz").isFile());
        List<String> names = new ArrayList<>();
        List<String> lines = Files.readAllLines(new File(run, "channels.tsv").toPath(), StandardCharsets.UTF_8);
        for (String line : lines.subList(1, lines.size())) {
            String[] p = line.split("	");
            names.add(p[1] + "." + p[2]);
        }
        int n = names.size(), time = names.indexOf("time.t"), target = names.indexOf("flywheel.target"), velocity = names.indexOf("flywheel.velocity"), clear = names.indexOf("blocker.clear");
        ByteBuffer data = ByteBuffer.wrap(org.athletech.sim.utility.Csv.readBytes(new File(run, "frames.bin").toPath())).order(ByteOrder.LITTLE_ENDIAN);
        HyperTune.FlywheelTune h = tuner();
        for (int row = 0; (row + 1) * n * 8 <= data.capacity(); row++) {
            int at = row * n * 8;
            h.update(data.getDouble(at + 8 * time), data.getDouble(at + 8 * target), data.getDouble(at + 8 * velocity), data.getDouble(at + 8 * clear) == 1);
        }
        assertTrue("balls " + h.balls + " bursts " + h.bursts, Math.abs(h.balls - 64) <= 6 && h.bursts > 25);
    }

    //the battery running down makes every later sample cheaper (or dearer): judged against an old baseline that drift looks like a
    //better knob; paired trials see the same drift on both halves
    @Test
    public void pairedTrialsDoNotKeepDrift() {

        int paired = driftKeeps(true), plain = driftKeeps(false);
        assertTrue("paired kept " + paired + ", plain " + plain, paired <= 2 && plain > paired + 3);
    }

    static int driftKeeps(boolean paired) {

        Random rnd = new Random(7);
        OnlineTuner t = new OnlineTuner("drift", 2, new OnlineTuner.Knob("a", 1, 0, 2, 0.2, 0.01), new OnlineTuner.Knob("b", 1, 0, 2, 0.2, 0.01));
        t.paired = paired;
        for (int k = 0; k < 400; k++) t.submit(20 - 0.03 * k + 0.3 * rnd.nextGaussian());
        return t.keeps;
    }

    //balls the observer saw: one at the edge of its window costs far more than a centered one, and one past it is counted
    @Test
    public void flywheelTunerScoresContactsAgainstTheirWindows() {

        double centered = contactCost(5), edge = contactCost(-55);
        assertTrue("centered " + centered + " edge " + edge, edge > 5 * centered);
        HyperTune.FlywheelTune h = tuner();
        contactBurst(h, -80);
        assertEquals(1, h.outside);
    }

    static double contactCost(double error) {

        HyperTune.FlywheelTune h = tuner();
        contactBurst(h, error);
        assertEquals(1, h.bursts);
        return h.lastShotCost;
    }

    static void contactBurst(HyperTune.FlywheelTune h, double error) {

        for (double t = 0; t < 4; t += 0.02) {
            boolean feeding = t > 1 && t < 1.4;
            h.update(t, 1450, 1450, feeding);
            if (Math.abs(t - 1.3) < 0.01) h.contact(error, 60, 40);
        }
    }

    @Test
    public void findingsCallOutAPinnedKnob() {

        FlywheelPIDVSCoefficients c = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS;
        HyperTune.FlywheelTune f = new HyperTune.FlywheelTune(c, 0.35, 0.035, 165, 0.0005);
        OnlineTuner.Knob lag = f.shots.knob("observer_lag");
        lag.value = lag.max;
        lag.kept = 3;
        lag.atBound = 2;
        String md = HyperTune.markdown("test", 60, f, new HyperTune.TurretTune(), null);
        assertTrue(md, md.contains("observer_lag wants past its top"));
        assertTrue(md, md.contains("loop order"));
    }

    //a shaky hold costs more than a still one, shaking while a shot is fed costs more again, and moving aims are scored apart
    @Test
    public void turretTunerScoresHoldAndTrack() {

        double still = holdCost(0, false), shaky = holdCost(3, false), shakyFeeding = holdCost(3, true);
        assertTrue("still " + still + " shaky " + shaky, shaky > 2 * still);
        assertTrue("feeding counts more: " + shakyFeeding + " vs " + shaky, shakyFeeding > shaky);
        HyperTune.TurretTune h = new HyperTune.TurretTune();
        for (int k = 0; k < 200; k++) h.update(k * 0.02, 0.02, 20 * k * 0.02, 20 * k * 0.02 - 1.5, 20, 1, false);
        assertEquals(1.5, h.lastTrackCost, 1e-6);
    }

    static double holdCost(double shake, boolean feeding) {

        HyperTune.TurretTune h = new HyperTune.TurretTune();
        for (int k = 0; k < 300; k++) {
            double t = k * 0.02, pos = 0.4 + shake * Math.sin(2 * Math.PI * 4 * t);
            h.update(t, 0.02, 0, pos, 0, Math.cos(2 * Math.PI * 4 * t), feeding && t > 1);
        }
        return h.lastHoldCost;
    }

    @Test
    public void ledgerTracksEveryBallAndBurst() {

        HyperTune.Ledger l = new HyperTune.Ledger();
        l.target = 1450;
        l.raw = 1450;
        l.windowBelow = 50;
        l.windowAbove = 30;
        l.distance = 50;
        int balls = 0, bursts = 0;
        double[] contacts = {1.20, 1.45, 1.70};
        double lastBurstBalls = -1, lastDip = Double.NaN, lastRecovery = Double.NaN;
        int next = 0;
        for (double t = 0; t < 4; t += 0.02) {
            l.now = t;
            l.shootTrigger = t >= 1 && t < 2 ? 1 : 0;
            l.feeding = t >= 1.05 && t < 1.9;
            if (next < contacts.length && t >= contacts[next]) {
                l.contacts++;
                l.contactError = next == 0 ? -10 : -70;
                l.turretErrorDeg = next == 2 ? 20 : 1;
                next++;
            }
            double since = next > 0 ? t - contacts[next - 1] : 99;
            l.raw = since < 0.08 ? 1450 - 90 * since / 0.08 : since < 0.2 ? 1360 + 90 * (since - 0.08) / 0.12 : 1450;
            int ready = l.update();
            if ((ready & 1) != 0) {
                balls++;
                lastDip = l.doneBallRow[9];
                lastRecovery = l.doneBallRow[10];
            }
            if ((ready & 2) != 0) {
                bursts++;
                lastBurstBalls = l.burstRow[4];
            }
        }
        assertEquals(3, balls);
        assertEquals(1, bursts);
        assertEquals(3, lastBurstBalls, 0);
        assertEquals(1, l.predictedIn);
        assertEquals(1, l.aimLimited);
        assertEquals(2, l.speedLimited);
        assertTrue("dip " + lastDip, lastDip > 60 && lastDip < 100);
        assertTrue("recovery " + lastRecovery, lastRecovery > 0.1 && lastRecovery < 0.4);
    }
}
