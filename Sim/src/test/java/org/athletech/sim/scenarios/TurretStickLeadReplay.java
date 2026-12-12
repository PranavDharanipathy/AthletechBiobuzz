package org.athletech.sim.scenarios;

import org.athletech.sim.robot.CrServoTurret;
import org.athletech.sim.utility.Csv;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Systems.Turret.SpinPredictor;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretController;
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

import static org.junit.Assert.assertTrue;

//real driving (2028-06-12 00:47 BlueTeleOp, 699 s): the logged aim and the drive's turn command replayed through TurretController on the
//log-fitted turret. Stick lead (aim from where SpinPredictor says the robot will be in ~0.1 s) against the aim from where it is now,
//scored on the real aim at each loop
public class TurretStickLeadReplay {

    static final String RUN = "../logs/RobotLog/20280612-004738-BlueTeleOp";
    static final double H = 0.0005;

    static final class Log {
        double[] t, target, rate, omega, cmd, battery;
        int rows;
    }

    static Log read() throws Exception {

        File dir = new File(RUN);
        List<String> names = new ArrayList<>();
        for (String line : Files.readAllLines(new File(dir, "channels.tsv").toPath(), StandardCharsets.UTF_8)) {
            String[] p = line.split("\t");
            if (!p[0].equals("index")) names.add(p[1] + "." + p[2]);
        }
        int n = names.size();
        int[] idx = {names.indexOf("time.t"), names.indexOf("turret.target"), names.indexOf("turret.target_velocity"), names.indexOf("pose.omega"), names.indexOf("drive.cmd_turn"), names.indexOf("power.battery_v")};
        ByteBuffer data = ByteBuffer.wrap(Csv.readBytes(new File(dir, "frames.bin").toPath())).order(ByteOrder.LITTLE_ENDIAN);
        Log l = new Log();
        l.rows = data.capacity() / (8 * n);
        double[][] cols = new double[6][l.rows];
        for (int r = 0; r < l.rows; r++) {
            for (int c = 0; c < 6; c++) cols[c][r] = data.getDouble(r * n * 8 + 8 * idx[c]);
        }
        l.t = cols[0];
        l.target = cols[1];
        l.rate = cols[2];
        l.omega = cols[3];
        l.cmd = cols[4];
        l.battery = cols[5];
        return l;
    }

    //|error| deg against the real aim, at loops where the robot spins 10+ deg/s (index 0) and all aimed loops (1); battery > 10 V
    static boolean RATE_ONLY = false;
    static double PULSE_AIM_RATE = Double.NaN, ENTRY = Double.NaN;
    static double[] settle = new double[2];
    static double[] slow = new double[3];

    static double[] score(Log l, double lead, boolean controllerLead) {

        double tpd = ShooterConstants.TURRET_TICKS_PER_DEGREE, dir = ShooterConstants.TURRET_AIM_DIRECTION;
        CrServoTurret turret = new CrServoTurret(TurretMovingFit.params(0.08, 0.03, 2500, 2600), 3);
        TurretController c = new TurretController();
        c.applyConstants(tpd);
        if (!controllerLead) c.feedLead = 0;
        if (PULSE_AIM_RATE == PULSE_AIM_RATE) c.pulseAimRate = PULSE_AIM_RATE * tpd; //exact ok: NaN test
        if (ENTRY == ENTRY) c.pulseEntryZone = ENTRY * tpd; //exact ok: NaN test
        List<Double> slowErr = new ArrayList<>();
        List<Double> settles = new ArrayList<>();
        double movingUntil = Double.NaN, stopAt = Double.NaN, inSince = Double.NaN;
        double lastPos = Double.NaN, lastDir = 0, flips = 0, slowTime = 0;
        SpinPredictor spin = new SpinPredictor();
        int start = 0;
        while (start < l.rows && !(l.target[start] == l.target[start])) start++; //exact ok: NaN test
        turret.place(dir * l.target[start] * tpd);
        double t = l.t[start], last = t;
        List<Double> spinning = new ArrayList<>(), all = new ArrayList<>();
        for (int r = start; r < l.rows; r++) {
            while (t < l.t[r]) {
                turret.step(t, H);
                t += H;
            }
            double target = l.target[r] == l.target[r] ? l.target[r] : 0, rate = l.rate[r] == l.rate[r] ? l.rate[r] : 0; //exact ok: NaN test
            double omega = Math.toRadians(l.omega[r] == l.omega[r] ? l.omega[r] : 0); //exact ok: NaN test
            if (l.cmd[r] == l.cmd[r]) spin.record(l.t[r], l.cmd[r]); //exact ok: NaN test
            double aim = target, aimRate = rate;
            if (lead > 0 && spin.has(l.t[r], 0.2)) {
                spin.predict(l.t[r], omega, lead, Math.toRadians(TurretConstants.TURRET_STICK_FULL_SPIN_DEGREES_PER_SECOND), TurretConstants.TURRET_STICK_SPIN_TAU_SECONDS, TurretConstants.TURRET_STICK_SPIN_DELAY_SECONDS);
                //logged target and rate are in the turret's frame, which moves with the heading (d target / d heading +0.86, rate / spin +0.97 on
                //this run): there the lead adds. In Shooter's aim frame (angle - heading) it subtracts
                if (!RATE_ONLY) aim = target + Math.toDegrees(spin.headingChange);
                aimRate = rate + TurretConstants.TURRET_RATE_FEEDFORWARD_SCALE * Math.toDegrees(spin.futureOmega - omega);
            }
            double seen = turret.encoderPosition();
            double volts = c.update(l.t[r] - last, dir * aim * tpd, dir * aimRate * tpd, seen);
            last = l.t[r];
            turret.command(t, volts, volts);
            //aim stops: >= 60 deg/s, then < 5 deg/s; time until within 1 deg for 0.2 s
            double ar = Math.abs(l.rate[r]), e1 = Math.abs(l.target[r] - dir * turret.position() / tpd);
            if (ar >= 60) {
                movingUntil = l.t[r];
                stopAt = Double.NaN;
            }
            else if (ar < 5 && movingUntil == movingUntil && stopAt != stopAt && l.t[r] - movingUntil < 0.3) { //exact ok: NaN test
                stopAt = l.t[r];
                inSince = Double.NaN;
            }
            if (stopAt == stopAt) { //exact ok: NaN test
                if (ar >= 5) stopAt = Double.NaN;
                else if (e1 <= 1) {
                    if (inSince != inSince) inSince = l.t[r]; //exact ok: NaN test
                    if (l.t[r] - inSince >= 0.2) {
                        settles.add(inSince - stopAt);
                        stopAt = Double.NaN;
                        movingUntil = Double.NaN;
                    }
                }
                else inSince = Double.NaN;
                if (stopAt == stopAt && l.t[r] - stopAt > 2) { //exact ok: NaN test
                    settles.add(2.0);
                    stopAt = Double.NaN;
                    movingUntil = Double.NaN;
                }
            }
            if (l.battery[r] > 10 && l.target[r] == l.target[r]) { //exact ok: NaN test
                double err = Math.abs(l.target[r] - dir * turret.position() / tpd);
                if (err < 60) {
                    double rateNow = Math.abs(l.rate[r]);
                    if (rateNow >= 1 && rateNow < 15 && r > start) {
                        slowErr.add(err);
                        double pos = dir * turret.position() / tpd;
                        if (lastPos == lastPos && Math.abs(pos - lastPos) > 0.05) { //exact ok: NaN test
                            double d = Math.signum(pos - lastPos);
                            if (lastDir != 0 && d != lastDir) flips++;
                            lastDir = d;
                        }
                        lastPos = pos;
                        slowTime += l.t[r] - l.t[r - 1];
                    }
                    all.add(err);
                    if (Math.abs(l.omega[r]) >= 10) spinning.add(err);
                }
            }
        }
        slow = new double[] {median(slowErr), p90(slowErr), flips / Math.max(1e-9, slowTime)};
        settle = new double[] {median(settles), settles.size()};
        return new double[] {median(spinning), p90(spinning), median(all), p90(all)};
    }

    static double median(List<Double> v) {

        double[] a = v.stream().mapToDouble(Double::doubleValue).toArray();
        Arrays.sort(a);
        return a.length == 0 ? Double.NaN : a[a.length / 2];
    }

    static double p90(List<Double> v) {

        double[] a = v.stream().mapToDouble(Double::doubleValue).toArray();
        Arrays.sort(a);
        return a.length == 0 ? Double.NaN : a[(int) (0.9 * a.length)];
    }

    @Test
    public void stickLeadTracksRealDrivingBetter() throws Exception {

        Log l = read();
        double[] base = score(l, 0, true);
        System.out.printf(Locale.ROOT, "STICK now (no lead): spinning median %.2f p90 %.2f, all median %.2f p90 %.2f deg%n", base[0], base[1], base[2], base[3]);
        double[] best = null;
        for (boolean ro : new boolean[] {true}) {
            RATE_ONLY = ro;
            for (double lead : new double[] {0.1, 0.13, 0.16, 0.2, 0.25}) {
                for (boolean cl : new boolean[] {true, false}) {
                    double[] s = score(l, lead, cl);
                    System.out.printf(Locale.ROOT, "STICK %s lead %.2f s, controller lead %s: spinning median %.2f p90 %.2f, all median %.2f p90 %.2f deg%n", ro ? "rate-only" : "aim+rate", lead, cl, s[0], s[1], s[2], s[3]);
                }
            }
        }
        RATE_ONLY = true;
        double[] chosen = score(l, TurretConstants.TURRET_STICK_LEAD_SECONDS, TurretConstants.TURRET_STICK_LEAD_KEEPS_RATE_LEAD);
        System.out.printf(Locale.ROOT, "STICK chosen: spinning median %.2f p90 %.2f, all median %.2f p90 %.2f deg%n", chosen[0], chosen[1], chosen[2], chosen[3]);
        RATE_ONLY = true;
        for (double par : new double[] {15, 10, 6, 3}) {
            PULSE_AIM_RATE = par;
            double[] q = score(l, TurretConstants.TURRET_STICK_LEAD_SECONDS, false);
            System.out.printf(Locale.ROOT, "PULSE aim rate < %.0f: slow-aim median %.2f p90 %.2f deg, %.1f direction flips/s; spinning median %.2f, all p90 %.2f%n", par, slow[0], slow[1], slow[2], q[0], q[3]);
        }
        for (double en : new double[] {2.5, 4, 8}) {
            ENTRY = en;
            PULSE_AIM_RATE = 6;
            double[] q = score(l, TurretConstants.TURRET_STICK_LEAD_SECONDS, false);
            System.out.printf(Locale.ROOT, "ENTRY %.1f deg: settle after aim stops median %.2f s over %.0f stops; slow-aim p90 %.2f, all p90 %.2f%n", en, settle[0], settle[1], slow[1], q[3]);
        }
        ENTRY = Double.NaN;
        PULSE_AIM_RATE = Double.NaN;
        assertTrue("stick lead must track turning better than no lead", chosen[0] < base[0] && chosen[1] < base[1]);
        assertTrue("and hold no worse overall", chosen[2] <= base[2] * 1.05);
    }
}
