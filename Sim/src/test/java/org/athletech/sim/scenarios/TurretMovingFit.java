package org.athletech.sim.scenarios;

import org.athletech.sim.robot.CrServoTurret;
import org.athletech.sim.utility.Csv;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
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

//TURRET_RINGING=1 gradlew :Sim:test --tests *TurretMovingFit*: the sudoxE turret's response WHILE MOVING (braking, reversing), which
//TurretPlants' still-start fit never saw. Windows of 0.3 s from every loop where the turret moved >= 60 deg/s: the plant starts at the
//logged position and speed, gets the logged volts at the logged times, and is scored on where it is at each later logged loop
public class TurretMovingFit {

    static final String[] RUNS = {"../logs/RobotLog/20280611-191533-BlueTeleOp", "../logs/RobotLog/20280611-181944-EasyBlueTeleOp"};
    static final double H = 0.0005, WINDOW = 0.3;
    static double MAX_SPIN = 1e9;
    static boolean CONSTANT_SPEED;

    static final class Run {
        double[] t, pos, vel, volts, omega;
        int rows;
    }

    static Run read(String path) throws Exception {

        File dir = new File(path);
        List<String> names = new ArrayList<>();
        for (String line : Files.readAllLines(new File(dir, "channels.tsv").toPath(), StandardCharsets.UTF_8)) {
            String[] p = line.split("\t");
            if (!p[0].equals("index")) names.add(p[1] + "." + p[2]);
        }
        int n = names.size(), ti = names.indexOf("time.t"), pi = names.indexOf("turret.position"), vi = names.indexOf("turret.raw_velocity"), ui = names.indexOf("turret.volts"), oi = names.indexOf("pose.omega");
        ByteBuffer d = ByteBuffer.wrap(Csv.readBytes(new File(dir, "frames.bin").toPath())).order(ByteOrder.LITTLE_ENDIAN);
        Run r = new Run();
        r.rows = d.capacity() / (8 * n);
        r.t = new double[r.rows];
        r.pos = new double[r.rows];
        r.vel = new double[r.rows];
        r.volts = new double[r.rows];
        r.omega = new double[r.rows];
        for (int k = 0; k < r.rows; k++) {
            int b = k * n * 8;
            r.t[k] = d.getDouble(b + 8 * ti);
            r.pos[k] = d.getDouble(b + 8 * pi);
            r.vel[k] = d.getDouble(b + 8 * vi);
            r.volts[k] = d.getDouble(b + 8 * ui);
            r.omega[k] = d.getDouble(b + 8 * oi);
        }
        return r;
    }

    //rms deg over every window (each window scored at every logged loop inside it)
    static double score(List<Run> runs, CrServoTurret.Params p) {

        double tpd = ShooterConstants.TURRET_TICKS_PER_DEGREE, dir = ShooterConstants.TURRET_AIM_DIRECTION, sq = 0;
        int n = 0;
        for (Run r : runs) {
            for (int a = 2; a < r.rows - 20; a += 2) {
                if (Math.abs(r.vel[a]) < 60 || Math.abs(r.omega[a]) > MAX_SPIN || !finite(r.pos[a]) || !finite(r.volts[a])) continue;
                CrServoTurret s = new CrServoTurret(p, 1);
                //the volts already on their way: the ones sent in the last dead time
                int back = a;
                while (back > 0 && r.t[a] - r.t[back - 1] < p.deadTime) back--;
                s.place(dir * r.pos[a] * tpd, dir * r.vel[a] * tpd, dir * r.volts[Math.max(0, back - 1)]);
                double t = r.t[back];
                for (int k = back; k < a; k++) s.command(r.t[k], dir * r.volts[k], dir * r.volts[k]);
                t = r.t[a];
                boolean bad = false;
                for (int k = a; k < r.rows - 1 && r.t[k] - r.t[a] <= WINDOW; k++) {
                    if (!finite(r.volts[k]) || r.t[k + 1] - r.t[k] > 0.1) {
                        bad = true;
                        break;
                    }
                    s.command(r.t[k], dir * r.volts[k], dir * r.volts[k]);
                    while (t < r.t[k + 1]) {
                        s.step(t, H);
                        t += H;
                    }
                    double e = (CONSTANT_SPEED ? r.pos[a] + r.vel[a] * (r.t[k + 1] - r.t[a]) : dir * s.position() / tpd) - r.pos[k + 1];
                    sq += e * e;
                    n++;
                }
                if (bad) continue;
            }
        }
        return Math.sqrt(sq / Math.max(1, n));
    }

    static CrServoTurret.Params params(double dead, double tc, double accel, double coast) {

        //fitted from logs at 44.4444 ticks/deg (TurretPlants.FIT_TICKS_PER_DEGREE): the plant in ticks doesn't move with a recalibration
        double tpd = TurretPlants.FIT_TICKS_PER_DEGREE;
        CrServoTurret.Params p = new CrServoTurret.Params(TurretPlants.GAIN, tc, dead, TurretPlants.KINETIC, TurretPlants.BREAKAWAY, 0, TurretPlants.MAX_SPEED, accel * tpd);
        p.startDelay = TurretPlants.START_DELAY;
        p.coastDecel = coast * tpd;
        p.neutralDecel = coast * tpd;
        return p;
    }

    static boolean finite(double v) {
        return !Double.isNaN(v) && !Double.isInfinite(v);
    }

    @Test
    public void fit() throws Exception {

        Assume.assumeTrue("set TURRET_RINGING=1", "1".equals(System.getenv("TURRET_RINGING")));
        List<Run> runs = new ArrayList<>();
        for (String r : RUNS) runs.add(read(r));
        MAX_SPIN = System.getenv("MAX_SPIN") != null ? Double.parseDouble(System.getenv("MAX_SPIN")) : 1e9;
        CONSTANT_SPEED = true;
        System.out.println(String.format(Locale.ROOT, "MOVING FIT: keeps its logged speed: rms %.2f deg (spin < %.0f deg/s)", score(runs, TurretPlants.params(1, 1)), MAX_SPIN));
        CONSTANT_SPEED = false;
        double now = score(runs, TurretPlants.params(1, 1));
        System.out.println(String.format(Locale.ROOT, "MOVING FIT: TurretPlants as is (dead %.3f, tc %.3f, accel 1785, coast 1763): rms %.2f deg", TurretPlants.DEAD_TIME, TurretPlants.TIME_CONSTANT, now));
        double best = Double.POSITIVE_INFINITY;
        double[] arg = null;
        for (double dead : new double[] {0.024, 0.045, 0.06, 0.075, 0.09, 0.105, 0.12}) {
            for (double tc : new double[] {0.03, 0.046, 0.07, 0.1}) {
                for (double accel : new double[] {1200, 1785, 2500}) {
                    for (double coast : new double[] {900, 1763, 2600}) {
                        double s = score(runs, params(dead, tc, accel, coast));
                        if (s < best) {
                            best = s;
                            arg = new double[] {dead, tc, accel, coast};
                        }
                    }
                }
            }
        }
        System.out.println(String.format(Locale.ROOT, "MOVING FIT: best dead %.3f tc %.3f accel %.0f coast %.0f: rms %.2f deg", arg[0], arg[1], arg[2], arg[3], best));
        for (double dead : new double[] {0.024, 0.045, 0.06, 0.075, 0.09, 0.105, 0.12}) System.out.println(String.format(Locale.ROOT, "MOVING FIT:   dead %.3f (rest best): rms %.2f", dead, score(runs, params(dead, arg[1], arg[2], arg[3]))));
    }
}
