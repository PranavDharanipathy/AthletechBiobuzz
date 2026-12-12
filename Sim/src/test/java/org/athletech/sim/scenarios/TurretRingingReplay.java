package org.athletech.sim.scenarios;

import org.athletech.sim.robot.CrServoTurret;
import org.athletech.sim.utility.Csv;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretController;

import java.io.File;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

//2028-06-11 19:15 BlueTeleOp: "gets there, shakes, then gets there" (Pranav). The logged aim (target + fed-forward rate, at the logged
//loop times) replayed through TurretController on the measured sudoxE turret; each turn-stop scored the same way on the log and the Sim
public class TurretRingingReplay {

    static final String RUN = "../logs/RobotLog/20280611-191533-BlueTeleOp";
    static final double H = 0.0005;
    static double LATE = 0;
    //{kp far x, kd x, friction from velocity, predict s, kp close x}
    static double[][] TWEAKS2 = {{1, 1, 1, 0, 1}, {0.5, 1, 1, 0, 0.5}, {0.6, 1, 1, 0.03, 0.6}, {0.5, 1, 1, 0.03, 0.5}, {0.5, 1.3, 1, 0, 0.5}, {0.5, 1, 1, 0, 1}, {1, 1, 1, 0, 0.5}, {0.6, 1, 1, 0, 0.6}, {0.4, 1, 1, 0, 0.4}};
    static double[][] TWEAKS = {{1, 1, 1, 0}, {0.7, 1, 1, 0}, {0.5, 1, 1, 0}, {0.7, 0.5, 1, 0}, {0.5, 0.5, 1, 0}, {1, 1, 0, 0}, {0.7, 1, 0, 0}, {0.7, 0.5, 0, 0}, {0.5, 0.5, 0, 0}, {1, 0.5, 1, 0}, {1, 0.25, 1, 0}, {1, 1, 1, 0.03}, {0.7, 1, 1, 0.03}};

    static final class Log {
        double[] t, target, rate, position;
        int rows;
    }

    interface Tweak {
        void apply(TurretController c);
    }

    static Log read(String run) throws Exception {

        File dir = new File(run);
        List<String> names = new ArrayList<>();
        for (String line : Files.readAllLines(new File(dir, "channels.tsv").toPath(), StandardCharsets.UTF_8)) {
            String[] p = line.split("\t");
            if (!p[0].equals("index")) names.add(p[1] + "." + p[2]);
        }
        int n = names.size(), ti = names.indexOf("time.t"), gi = names.indexOf("turret.target"), ri = names.indexOf("turret.target_velocity"), pi = names.indexOf("turret.position");
        ByteBuffer data = ByteBuffer.wrap(Csv.readBytes(new File(dir, "frames.bin").toPath())).order(ByteOrder.LITTLE_ENDIAN);
        Log l = new Log();
        l.rows = data.capacity() / (8 * n);
        l.t = new double[l.rows];
        l.target = new double[l.rows];
        l.rate = new double[l.rows];
        l.position = new double[l.rows];
        for (int r = 0; r < l.rows; r++) {
            int base = r * n * 8;
            l.t[r] = data.getDouble(base + 8 * ti);
            l.target[r] = data.getDouble(base + 8 * gi);
            l.rate[r] = data.getDouble(base + 8 * ri);
            l.position[r] = data.getDouble(base + 8 * pi);
        }
        return l;
    }

    //simulated turret position (deg) at each logged loop, the controller fed the logged aim
    static double[] replay(Log l, CrServoTurret.Params plant, Tweak tweak, long seed) {

        double tpd = ShooterConstants.TURRET_TICKS_PER_DEGREE, dir = ShooterConstants.TURRET_AIM_DIRECTION;
        CrServoTurret turret = new CrServoTurret(plant, seed);
        TurretController c = new TurretController();
        c.applyConstants(tpd);
        if (tweak != null) tweak.apply(c);
        double[] out = new double[l.rows];
        int start = 0;
        while (start < l.rows && !finite(l.target[start])) start++;
        if (start >= l.rows) return out;
        turret.place(dir * l.position[start] * tpd);
        double t = l.t[start], last = t;
        for (int r = start; r < l.rows; r++) {
            double seen = Double.NaN;
            while (t < l.t[r]) {
                if (seen != seen && t >= l.t[r] - LATE) seen = turret.encoderPosition();
                turret.step(t, H);
                t += H;
            }
            if (seen != seen) seen = turret.encoderPosition();
            double target = finite(l.target[r]) ? l.target[r] : 0, rate = finite(l.rate[r]) ? l.rate[r] : 0;
            double volts = c.update(l.t[r] - last, dir * target * tpd, dir * rate * tpd, seen);
            last = l.t[r];
            turret.command(t, volts, volts);
            out[r] = dir * turret.position() / tpd;
        }
        return out;
    }

    //turn-stops: the aim moved >= 15 deg at >= 60 deg/s, then sat within 5 deg/s for 1.2 s. {stop t, move deg, overshoot deg,
    //reversals of the error past 2 deg, s to within 2 deg for good}
    static List<double[]> settles(Log l, double[] position) {

        List<double[]> out = new ArrayList<>();
        int r = 1;
        while (r < l.rows - 1) {
            int a = r;
            while (a < l.rows - 1 && rateOf(l, a) < 60) a++;
            int b = a;
            while (b < l.rows - 1 && rateOf(l, b) >= 5) b++;
            double move = Math.abs(l.target[b] - l.target[a]);
            int e = b;
            while (e < l.rows - 1 && rateOf(l, e) < 5 && l.t[e] - l.t[b] < 1.5) e++;
            if (move >= 15 && l.t[e] - l.t[b] >= 1.2) {
                double sgn = Math.signum(l.target[b] - l.target[a]), overshoot = 0, settled = Double.NaN;
                int reversals = 0;
                double lastSign = 0;
                for (int q = b; q <= e; q++) {
                    double err = l.target[q] - position[q];
                    overshoot = Math.max(overshoot, -sgn * err);
                    if (Math.abs(err) > 2) {
                        if (lastSign != 0 && Math.signum(err) != lastSign) reversals++;
                        lastSign = Math.signum(err);
                        settled = Double.NaN;
                    }
                    else if (settled != settled) settled = l.t[q] - l.t[b];
                }
                out.add(new double[] {l.t[b] - l.t[0], move, overshoot, reversals, settled});
            }
            r = Math.max(e, b) + 1;
        }
        return out;
    }

    static double rateOf(Log l, int r) {
        return Math.abs(l.target[r + 1] - l.target[r]) / Math.max(1e-3, l.t[r + 1] - l.t[r]);
    }

    //{mean overshoot, worst, mean reversals, unsettled share, mean settle s, hold rms deg (aim still, robot still)}
    static double[] score(Log l, double[] position) {

        List<double[]> s = settles(l, position);
        double o = 0, w = 0, rev = 0, set = 0, uns = 0;
        int ns = 0;
        for (double[] k : s) {
            o += k[2];
            w = Math.max(w, k[2]);
            rev += k[3];
            if (k[4] == k[4]) {
                set += k[4];
                ns++;
            }
            else uns++;
        }
        double sq = 0;
        int n = 0;
        for (int r = 1; r < l.rows - 1; r++) {
            if (rateOf(l, r) < 3 && finite(l.target[r])) {
                double e = l.target[r] - position[r];
                sq += e * e;
                n++;
            }
        }
        double tq = 0;
        int tn = 0;
        for (int r = 1; r < l.rows - 1; r++) {
            if (!finite(l.target[r]) || !finite(position[r])) continue;
            double e = l.target[r] - position[r];
            if (Math.abs(e) > 60) continue;
            tq += e * e;
            tn++;
        }
        int k = Math.max(1, s.size());
        return new double[] {o / k, w, rev / k, uns / k, ns > 0 ? set / ns : Double.NaN, Math.sqrt(tq / Math.max(1, tn)), s.size()};
    }

    static String line(String name, double[] s) {
        return String.format(Locale.ROOT, "%-34s settles %2.0f  overshoot mean %5.1f worst %5.1f  reversals %.2f  never settled %3.0f%%  settle %.2f s  track rms %.2f", name, s[6], s[0], s[1], s[2], 100 * s[3], s[4], s[5]);
    }

    static boolean finite(double v) {
        return !Double.isNaN(v) && !Double.isInfinite(v);
    }

    //TURRET_RINGING=1 gradlew :Sim:test --tests *TurretRingingReplay.explore: the numbers, no pass/fail
    @org.junit.Test
    public void explore() throws Exception {

        org.junit.Assume.assumeTrue("set TURRET_RINGING=1", "1".equals(System.getenv("TURRET_RINGING")));

        Log l = read(RUN);
        System.out.println(line("LOGGED (robot)", score(l, l.position)));
        System.out.println(line("SIM, controller as is", score(l, replay(l, TurretPlants.params(1, 1), null, 1))));
        for (final double[] w : TWEAKS2) {
            TurretTurnStopTest.Tweak tw = c -> {
                c.kpFar *= w[0];
                c.kpClose *= w[4];
                c.kdClose *= w[1];
                c.kdFar *= w[1];
                c.frictionFromVelocity = w[2] > 0;
                c.predict = w[3];
            };
            double[] sum = new double[7];
            String extra = "";
            for (double dead : new double[] {0.06, 0.085, 0.1}) {
                CrServoTurret.Params plant = TurretMovingFit.params(dead, 0.03, 2500, 2600);
                double[] sc = score(l, replay(l, plant, tw::apply, 1));
                for (int q = 0; q < 7; q++) sum[q] += sc[q] / 3;
                TurretTurnStopTest.plant = plant;
                double[] st = TurretTurnStopTest.stats(tw);
                extra += String.format(Locale.ROOT, " | d%.3f turnstop %.1f/%.1f hold %.2f flips %.1f", dead, st[0], st[1], st[2], st[3]);
            }
            TurretTurnStopTest.plant = TurretPlants.params(1, 1);
            double[] st = TurretTurnStopTest.stats(tw);
            System.out.println(line(String.format(Locale.ROOT, "kpF x%.2f kpC x%.2f kd x%.2f pr %.2f", w[0], w[4], w[1], w[3]), sum) + extra + String.format(Locale.ROOT, " | old plant turnstop %.1f/%.1f hold %.2f flips %.1f", st[0], st[1], st[2], st[3]));
        }
    }

    //the shipped controller (kp x0.6 + 0.03 s lead) against the one that rang (tuned kp, no lead) on the logged aim, for every turret
    //delay that reproduces the log (0.075-0.085 s matched its 4.2 deg mean overshoot; 0.06 and 0.1 bracket it)
    @org.junit.Test
    public void scaledKpAndLeadStopTheRinging() throws Exception {

        Log l = read(RUN);
        final double scale = org.firstinspires.ftc.teamcode.Constants.TurretConstants.TURRET_KP_SCALE;
        TurretTurnStopTest.Tweak old = c -> {
            c.kpFar /= scale;
            c.kpClose /= scale;
            c.predict = 0;
        };
        double[] was = new double[7], now = new double[7];
        double holdWas = 0, holdNow = 0, flipsNow = 0, flipsWas = 0;
        for (double dead : new double[] {0.06, 0.085, 0.1}) {
            CrServoTurret.Params plant = TurretMovingFit.params(dead, 0.03, 2500, 2600);
            double[] a = score(l, replay(l, plant, old::apply, 1)), b = score(l, replay(l, plant, null, 1));
            for (int q = 0; q < 7; q++) {
                was[q] += a[q] / 3;
                now[q] += b[q] / 3;
            }
            TurretTurnStopTest.plant = plant;
            double[] ho = TurretTurnStopTest.hold(old), hn = TurretTurnStopTest.hold(null);
            holdWas += ho[0] / 3;
            holdNow += hn[0] / 3;
            flipsWas += ho[1] / 3;
            flipsNow += hn[1] / 3;
        }
        TurretTurnStopTest.plant = TurretPlants.params(1, 1);
        System.out.println(line("TURRET ringing replay, was", was) + String.format(Locale.ROOT, " | hold %.2f flips %.2f", holdWas, flipsWas));
        System.out.println(line("TURRET ringing replay, now", now) + String.format(Locale.ROOT, " | hold %.2f flips %.2f", holdNow, flipsNow));
        org.junit.Assert.assertTrue("the old controller must reproduce the log's overshoot (4.2 deg mean): " + was[0], was[0] >= 3);
        org.junit.Assert.assertTrue("mean overshoot at most half: " + now[0] + " vs " + was[0], now[0] <= 0.5 * was[0]);
        org.junit.Assert.assertTrue("worst overshoot at most half: " + now[1] + " vs " + was[1], now[1] <= 0.5 * was[1]);
        org.junit.Assert.assertTrue("reversals at most a quarter: " + now[2] + " vs " + was[2], now[2] <= 0.25 * was[2]);
        org.junit.Assert.assertTrue("tracking no worse: " + now[5] + " vs " + was[5], now[5] <= was[5] + 0.1);
        org.junit.Assert.assertTrue("holding no worse than +0.1 deg: " + holdNow + " vs " + holdWas, holdNow <= holdWas + 0.1);
        org.junit.Assert.assertTrue("no more shaking while holding: " + flipsNow + " vs " + flipsWas, flipsNow <= flipsWas + 0.2);
    }
}
