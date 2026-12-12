package org.athletech.sim.scenarios;

import org.athletech.sim.robot.CrServoTurret;
import org.athletech.sim.utility.Csv;
import org.junit.Assume;
import org.junit.Test;

import java.io.File;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

//fits sudoxE's turret top speed, acceleration, coast, time constant and dead time (never measured: TurretPlants carried the old
//robot's) by replaying logged volts through CrServoTurret from still starts and matching the logged encoder. TURRET_PLANT_FIT=1
public class TurretPlantFit {

    //today's turret only (06-12 04:46 Autotuner: 151 deg/s per V; the 06-10 WIPTests 23:00/23:25/23:45 were the 126 deg/s turret),
    //each with the ticks/deg its degrees were logged at
    static final String[] RUNS = {"20280612-052712-WIPTest"};
    static final double[] RUN_TICKS_PER_DEGREE = {44.8};
    static final double H = 0.001, WINDOW = 1.0;

    //rows: t, position deg, volts, robot omega deg/s
    static List<double[][]> windows() throws Exception {

        List<double[][]> out = new ArrayList<>();
        for (int run = 0; run < RUNS.length; run++) {
            String name = RUNS[run];
            double runTpd = RUN_TICKS_PER_DEGREE[run];
            File dir = new File("../logs/RobotLog/" + name);
            List<String> names = new ArrayList<>();
            for (String line : Files.readAllLines(new File(dir, "channels.tsv").toPath(), StandardCharsets.UTF_8)) {
                String[] p = line.split("\t");
                if (!p[0].equals("index") && p.length > 2) names.add(p[1] + "." + p[2]);
            }
            int n = names.size();
            int[] col = {names.indexOf("time.t"), names.indexOf("turret.position"), names.indexOf("turret.volts"), names.indexOf("pose.omega"), names.indexOf("turret.raw_velocity"), names.indexOf("turret.encoder_frozen")};
            ByteBuffer data = ByteBuffer.wrap(Csv.readBytes(new File(dir, "frames.bin").toPath())).order(ByteOrder.LITTLE_ENDIAN);
            int rows = data.capacity() / (8 * n);
            double[][] all = new double[rows][6];
            for (int r = 0; r < rows; r++) for (int k = 0; k < 6; k++) all[r][k] = col[k] < 0 ? 0 : data.getDouble(r * n * 8 + 8 * col[k]);
            int r = 0;
            while (r < rows) {
                boolean still = Math.abs(all[r][4]) < 3 && Math.abs(all[r][2]) < 0.05 && all[r][5] == 0; //exact ok: 0/1 flag
                if (!still) {
                    r++;
                    continue;
                }
                int e = r;
                double peak = 0;
                boolean ok = true;
                while (e < rows && all[e][0] - all[r][0] < WINDOW) {
                    ok &= Double.isFinite(all[e][1]) && Double.isFinite(all[e][2]) && all[e][5] == 0; //exact ok: 0/1 flag
                    peak = Math.max(peak, Math.abs(all[e][4]));
                    e++;
                }
                if (ok && peak > 60 && e < rows) {
                    double[][] w = new double[e - r][];
                    for (int k = r; k < e; k++) w[k - r] = new double[] {all[k][0] - all[r][0], all[k][1], all[k][2], all[k][3], runTpd};
                    out.add(w);
                    r = e;
                }
                else r++;
            }
        }
        return out;
    }

    //{maxSpeed deg/s, maxAccel deg/s^2, coast deg/s^2, tau s, dead s, robot coupling -1/0/1}
    static double cost(double[] q, List<double[][]> ws) {

        //plant numbers in degrees at TurretPlants.FIT_TICKS_PER_DEGREE; logged degrees at their run's ticks/deg
        double tpd = TurretPlants.FIT_TICKS_PER_DEGREE, sum = 0;
        int count = 0;
        for (double[][] w : ws) {
            CrServoTurret.Params p = new CrServoTurret.Params(TurretPlants.GAIN, q[3], q[4], TurretPlants.KINETIC, TurretPlants.BREAKAWAY, 0, q[0] * tpd, q[1] * tpd);
            p.startDelay = Math.max(q[4], TurretPlants.START_DELAY);
            p.coastDecel = q[2] * tpd;
            p.neutralDecel = q[2] * tpd;
            CrServoTurret t = new CrServoTurret(p, 1);
            double logTpd = w[0][4];
            t.place(w[0][1] * logTpd);
            double now = 0;
            for (int k = 0; k < w.length; k++) {
                t.command(w[k][0], w[k][2], w[k][2]);
                double alpha = k > 0 && w[k][0] > w[k - 1][0] ? (w[k][3] - w[k - 1][3]) / (w[k][0] - w[k - 1][0]) : 0;
                t.setRobotAcceleration(q[5] * alpha * tpd);
                double until = k + 1 < w.length ? w[k + 1][0] : w[k][0] + 0.04;
                while (now < until) {
                    t.step(now, H);
                    now += H;
                }
                if (k + 1 < w.length) {
                    double e = t.position() / logTpd - w[k + 1][1];
                    sum += e * e;
                    count++;
                }
            }
        }
        return Math.sqrt(sum / count);
    }

    @Test
    public void fit() throws Exception {

        Assume.assumeTrue("set TURRET_PLANT_FIT=1", "1".equals(System.getenv("TURRET_PLANT_FIT")));
        List<double[][]> ws = windows();
        double tpdOld = TurretPlants.MAX_SPEED / 44.4444;
        double[] q = {TurretPlants.MAX_SPEED / 44.4444, TurretPlants.MAX_ACCELERATION / 44.4444, TurretPlants.COAST_DECELERATION / 44.4444, TurretPlants.TIME_CONSTANT, TurretPlants.DEAD_TIME, 0};
        System.out.printf(Locale.ROOT, "PLANTFIT %d windows; TurretPlants now: speed %.0f accel %.0f coast %.0f tau %.3f dead %.3f -> rms %.2f deg%n", ws.size(), q[0], q[1], q[2], q[3], q[4], cost(q, ws));
        for (double c : new double[] {-1, 1}) {
            double[] r = q.clone();
            r[5] = c;
            System.out.printf(Locale.ROOT, "PLANTFIT robot coupling %+.0f: rms %.2f deg%n", c, cost(r, ws));
        }
        double[][] steps = {{60, 20}, {400, 100}, {300, 80}, {0.02, 0.005}, {0.02, 0.005}};
        double best = cost(q, ws);
        for (double coupling : new double[] {0, -1, 1}) {
            double[] r = q.clone();
            r[5] = coupling;
            double b = cost(r, ws);
            for (int round = 0; round < 4; round++) {
                for (int k = 0; k < 5; k++) {
                    double step = steps[k][0] / (1 << round);
                    boolean moved = true;
                    while (moved) {
                        moved = false;
                        for (double dir : new double[] {1, -1}) {
                            double[] s = r.clone();
                            s[k] = Math.max(k >= 3 ? 0.001 : 10, s[k] + dir * step);
                            double c = cost(s, ws);
                            if (c < b - 1e-4) {
                                b = c;
                                r = s;
                                moved = true;
                            }
                        }
                    }
                }
            }
            System.out.printf(Locale.ROOT, "PLANTFIT coupling %+.0f fitted: speed %.0f deg/s, accel %.0f deg/s^2, coast %.0f deg/s^2, tau %.3f s, dead %.3f s -> rms %.2f deg (was %.2f)%n", coupling, r[0], r[1], r[2], r[3], r[4], b, best);
        }
    }
}
