package org.athletech.sim.scenarios;

import org.athletech.sim.utility.Csv;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelObserver;
import org.junit.Test;

import java.io.File;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Locale;
import java.util.Random;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

//FlywheelObserver.updateCounts: the real wheel's log, and counts that lie
public class FlywheelCountObserverTest {

    private static final double POWER = 0.75, VOLTS = 12;

    interface Lie {
        //counts of both encoders at t, changed in place
        void change(double t, double[] counts);
    }

    static FlywheelObserver observer(double accel, double kv, double ks, double f0, double f1, double f2) {

        FlywheelObserver o = new FlywheelObserver();
        o.model.accelPerVolt = accel;
        o.model.kv = kv;
        o.model.ks = ks;
        o.model.f0 = f0;
        o.model.f1 = f1;
        o.model.f2 = f2;
        o.lag = FlywheelConstants.FLYWHEEL_OBSERVER_LAG;
        o.gain = FlywheelConstants.FLYWHEEL_OBSERVER_GAIN;
        o.loadGain = FlywheelConstants.FLYWHEEL_OBSERVER_LOAD_GAIN;
        o.contactDrop = FlywheelConstants.FLYWHEEL_CONTACT_DROP;
        return o;
    }

    //worst error from `from` on, on a wheel with its own friction wander, 1 ms wrong dates and jittery loops
    private static double[] play(Lie lie, double from, double seconds, FlywheelObserver o) {

        Random rnd = new Random(5);
        double w = 0, x = 0, wander = 0, nextLoop = 0, worst = 0, squares = 0, h = 0.001;
        int n = 0;
        double[] counts = new double[2];
        for (double t = 0; t < seconds; t += h) {
            wander += -wander * h / 1.5 + 0.25 * Math.sqrt(2 * h / 1.5) * rnd.nextGaussian();
            w = Math.max(0, w + h * (o.model.acceleration(w, POWER, VOLTS, 0) - (w > 100 ? o.model.accelPerVolt * wander : 0)));
            x += w * h;
            if (t < nextLoop) continue;
            nextLoop = t + 0.022 + 0.015 * rnd.nextDouble();
            double date = t + 0.0007 * rnd.nextGaussian();
            counts[0] = 2 * Math.floor(x / 2);
            counts[1] = 2 * Math.floor(x / 2 + 0.4) + 14;
            lie.change(t, counts);
            double v = o.updateCounts(t + 0.004, date, counts[0], counts[1], w, false);
            o.setDrive(POWER, VOLTS);
            if (t < from) continue;
            worst = Math.max(worst, Math.abs(v - w));
            squares += (v - w) * (v - w);
            n++;
        }
        return new double[] {worst, Math.sqrt(squares / n)};
    }

    private static FlywheelObserver real() {
        return observer(126, 0.0022, 0.3, 1.6, 3.2, 0.5);
    }

    private static void survives(String what, double limit, Lie lie) {

        double[] e = play(lie, 1.5, 6, real());
        System.out.println(String.format(Locale.ROOT, "COUNTS %-34s worst %.1f, rms %.1f ticks/s", what, e[0], e[1]));
        assertTrue(what + ": " + e[0], e[0] < limit);
    }

    @Test
    public void lyingCountsNeverReachTheSpeed() {

        survives("honest", 25, (t, c) -> {});
        survives("encoder 1 jumps once", 25, (t, c) -> c[0] += t > 3 ? 500 : 0);
        survives("encoder 2 jumps by 40", 25, (t, c) -> c[1] -= t > 3 ? 40 : 0);
        survives("encoder 1 dies", 25, new Dead(0, 3, 99));
        survives("encoder 2 dies, comes back", 25, new Dead(1, 3, 4));
        survives("encoder 1 never counted", 25, (t, c) -> c[0] = 0);
        survives("encoder 1 loses a fifth", 25, (t, c) -> c[0] *= 0.8);
        survives("encoder 2 not a number", 25, (t, c) -> c[1] = t > 3 ? Double.NaN : c[1]);
        survives("encoder 1 garbage every 7th read", 25, new Lie() {

            private int n;

            @Override
            public void change(double t, double[] c) {
                if (++n % 7 == 0) c[0] = -c[0] * n;
            }
        });
        survives("one read of zeros (lost command)", 40, new Lie() {

            private boolean done;

            @Override
            public void change(double t, double[] c) {

                if (t < 3 || done) return;
                done = true;
                Arrays.fill(c, 0);
            }
        });
        final double[] at = {Double.NaN, 0};
        survives("hub reset: both start from 0", 60, (t, c) -> {

            if (t < 3) return;
            if (at[0] != at[0]) { //exact ok: NaN test
                at[0] = c[0];
                at[1] = c[1];
            }
            c[0] -= at[0];
            c[1] -= at[1];
        });
    }

    private static final class Dead implements Lie {

        private final int which;
        private final double from, to;
        private double stuck = Double.NaN;

        Dead(int which, double from, double to) {

            this.which = which;
            this.from = from;
            this.to = to;
        }

        @Override
        public void change(double t, double[] c) {

            if (t < from) return;
            if (stuck != stuck) stuck = c[which]; //exact ok: NaN test
            //what it missed stays missed
            c[which] = t < to ? stuck : c[which] - 1300;
        }
    }

    //something really stops the wheel: both counts say so, and it has to believe them
    @Test
    public void aRealStopIsBelieved() {

        FlywheelObserver o = real();
        double x = 0, t = 0;
        o.setDrive(POWER, VOLTS);
        for (; t < 1; t += 0.03) {
            x += 1400 * 0.03;
            o.updateCounts(t, t, x, x, 1400, false);
            o.setDrive(POWER, VOLTS);
        }
        for (double end = t + 0.25; t < end; t += 0.03) {
            o.updateCounts(t, t, x, x, 0, false);
            o.setDrive(POWER, VOLTS);
        }
        assertTrue("still " + o.velocity, Math.abs(o.velocity) < 60);
    }

    @Test
    public void standsStillUnderASmallPush() {

        FlywheelObserver o = real();
        for (double t = 0; t < 2; t += 0.03) {
            o.updateCounts(t, t, 10, 12, 0, false);
            o.setDrive(0.2, VOLTS);
        }
        assertEquals(0, o.velocity, 40);
    }

    //speed from a parabola through the counts +-0.18 s around, only where the power didn't change
    @Test
    public void closerThanTheHubSpeedOnTheRealWheel() throws Exception {

        File dir = new File("../logs/RobotLog/20280629-175318-FlywheelAutotuner");
        List<String> names = new ArrayList<>();
        for (String line : Files.readAllLines(new File(dir, "channels.tsv").toPath(), StandardCharsets.UTF_8)) {
            String[] p = line.split("\t");
            if (!p[0].equals("index")) names.add(p[1] + "." + p[2]);
        }
        ByteBuffer data = ByteBuffer.wrap(Csv.readBytes(new File(dir, "frames.bin").toPath())).order(ByteOrder.LITTLE_ENDIAN);
        int width = names.size(), rows = data.capacity() / 8 / width;
        String[] wanted = {"flywheel.count_time", "flywheel.count1", "flywheel.count2", "flywheel.raw_velocity", "flywheel.power", "flywheel.volts"};
        double[][] c = new double[wanted.length][rows];
        for (int k = 0; k < wanted.length; k++) for (int r = 0; r < rows; r++) c[k][r] = data.getDouble(8 * (r * width + names.indexOf(wanted[k])));

        //first with the wheel's own numbers, then with the guess the code had that day
        FlywheelObserver[] all = {real(), real(), observer(105, 0.0019, 0.6, 0.4, 0, 0.5), observer(105, 0.0019, 0.6, 0.4, 0, 0.5)};
        double[] squares = new double[all.length], worst = new double[all.length];
        int n = 0;
        for (int r = 2; r < rows; r++) {
            double t = c[0][r];
            if (!(t > c[0][r - 1])) continue;
            double truth = truth(c, r);
            if (truth > 200) n++;
            for (int k = 0; k < all.length; k++) {
                double v = k % 2 == 0 ? all[k].update(t, c[3][r], false) : all[k].updateCounts(t, t, c[1][r], c[2][r], c[3][r], false);
                all[k].setDrive(c[4][r], c[5][r]);
                if (!(truth > 200)) continue;
                squares[k] += (v - truth) * (v - truth);
                worst[k] = Math.max(worst[k], Math.abs(v - truth));
            }
        }
        for (int k = 0; k < all.length; k++) squares[k] = Math.sqrt(squares[k] / n);
        System.out.println(String.format(Locale.ROOT, "COUNTS on the 06-29 log, rms / worst: right numbers %.1f / %.1f -> %.1f / %.1f, that day's %.1f / %.1f -> %.1f / %.1f (%d samples)", squares[0], worst[0], squares[1], worst[1], squares[2], worst[2], squares[3], worst[3], n));
        assertTrue(n > 500);
        assertTrue("rms " + squares[1], squares[1] < 5 && squares[1] < 0.75 * squares[0]);
        assertTrue("wrong model rms " + squares[3], squares[3] < 12 && squares[3] < 0.35 * squares[2]);
    }

    private static double truth(double[][] c, int r) {

        double t = c[0][r];
        double[] s = new double[5], y = new double[3];
        for (int k = r - 1; k >= 0 && t - c[0][k] <= 0.25; k--) if (Math.abs(c[4][k] - c[4][r]) > 0.05) return Double.NaN;
        for (int k = r; k < c[0].length && c[0][k] - t <= 0.18; k++) if (Math.abs(c[4][k] - c[4][r]) > 0.05) return Double.NaN;
        for (int k = Math.max(0, r - 20); k < Math.min(c[0].length, r + 20); k++) {
            double u = (c[0][k] - t) / 0.18, x = 0.5 * (c[1][k] + c[2][k] - c[1][r] - c[2][r]);
            if (Math.abs(u) > 1) continue;
            for (int p = 0; p < 5; p++) s[p] += Math.pow(u, p);
            for (int p = 0; p < 3; p++) y[p] += x * Math.pow(u, p);
        }
        double d = det(s[0], s[1], s[2], s[1], s[2], s[3], s[2], s[3], s[4]);
        return det(s[0], y[0], s[2], s[1], y[1], s[3], s[2], y[2], s[4]) / d / 0.18;
    }

    private static double det(double a, double b, double c, double d, double e, double f, double g, double h, double i) {
        return a * (e * i - f * h) - b * (d * i - f * g) + c * (d * h - e * g);
    }
}
