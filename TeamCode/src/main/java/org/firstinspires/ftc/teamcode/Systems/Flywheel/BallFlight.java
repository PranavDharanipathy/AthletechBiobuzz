package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;

public final class BallFlight {

    public static final double G = 386.09;
    private static final double DT = 0.01, MAX_T = 3;
    private static final double TABLE_TOP = 700, TABLE_STEP = 3;
    private static final int TABLE = 240;

    public boolean physics;
    public double angleDegrees, exitZ, aimZ, radius, dragK, liftK, liftSpinScale, spinRatio, spinDecay;

    public double x, y, z, vx, vy, vz, t;
    public int builds;

    private final double[] s = new double[6], k1 = new double[6], k2 = new double[6], k3 = new double[6], k4 = new double[6], w = new double[6];
    private double spinX, spinY, omega0;
    private final double[] tableSpeed = new double[TABLE], tableDistance = new double[TABLE], tableTime = new double[TABLE];
    private int last = -1;
    public double slowestSpeed = Double.NaN;
    private final double[] key = new double[11], next = new double[11];

    public BallFlight() {
        configure(Double.NaN, Double.NaN);
    }

    public boolean configure(double exitHeight) {
        return configure(exitHeight, Double.NaN);
    }

    public boolean configure(double exitHeight, double launchDegrees) {

        double ball = ShooterConstants.SHOT_BALL_DIAMETER_INCHES, mass = ShooterConstants.SHOT_BALL_MASS_GRAMS / 1000;
        double area = Math.PI * (ball * 0.0254 / 2) * (ball * 0.0254 / 2);
        double perInch = mass > 0 ? 0.5 * ShooterConstants.SHOT_AIR_DENSITY * area / mass * 0.0254 : 0;
        boolean on = ShooterConstants.SHOT_PHYSICS;
        double aim = CellGeometry.aimZ();
        next[0] = on ? 1 : 0;
        next[1] = launchDegrees == launchDegrees ? launchDegrees : ShooterConstants.SHOT_LAUNCH_ANGLE_DEGREES;
        next[2] = exitHeight == exitHeight ? exitHeight : aim - ShooterConstants.SHOT_RISE_INCHES;
        next[3] = aim;
        next[4] = ball;
        next[5] = on ? perInch * ShooterConstants.SHOT_DRAG_COEFF : 0;
        next[6] = on ? perInch * ShooterConstants.SHOT_LIFT_MAX : 0;
        next[7] = ShooterConstants.SHOT_LIFT_SPIN_SCALE;
        next[8] = ShooterConstants.SHOT_SPIN_RATIO;
        next[9] = ShooterConstants.SHOT_SPIN_DECAY_SECONDS;
        next[10] = mass;
        boolean same = builds > 0;
        for (int k = 0; k < key.length && same; k++) same = Double.doubleToLongBits(key[k]) == Double.doubleToLongBits(next[k]);
        if (same) return false;
        System.arraycopy(next, 0, key, 0, key.length);
        physics = on;
        angleDegrees = next[1];
        exitZ = next[2];
        aimZ = next[3];
        radius = ball / 2;
        dragK = next[5];
        liftK = next[6];
        liftSpinScale = Math.max(1e-6, next[7]);
        spinRatio = next[8];
        spinDecay = next[9] > 0 ? next[9] : Double.POSITIVE_INFINITY;
        buildTable();
        builds++;
        return true;
    }

    public boolean toHeight(double speed, double psi, double robotVx, double robotVy, double height) {

        launch(speed, psi, robotVx, robotVy, 0, 0);
        boolean down = false;
        while (t < MAX_T) {
            double px = s[0], py = s[1], pz = s[2], pt = t;
            step();
            down |= s[5] < 0;
            if (down && pz >= height && s[2] < height) {
                finish(px, py, pz, pt, (pz - height) / (pz - s[2]));
                return true;
            }
            if (down && s[2] < height) return false;
        }
        return false;
    }

    public boolean toPlane(double speed, double psi, double ox, double oy, double px, double py, double pz, double nx, double ny, double nz) {

        launch(speed, psi, 0, 0, ox, oy);
        double before = nx * (s[0] - px) + ny * (s[1] - py) + nz * (s[2] - pz);
        while (t < MAX_T && s[2] > 0) {
            double qx = s[0], qy = s[1], qz = s[2], qt = t;
            step();
            double after = nx * (s[0] - px) + ny * (s[1] - py) + nz * (s[2] - pz);
            if (before > 0 && after <= 0) {
                finish(qx, qy, qz, qt, before / (before - after));
                return true;
            }
            before = after;
        }
        return false;
    }

    public double stillSpeed(double distance) {
        return lookUp(distance, true);
    }

    public double stillTime(double distance) {
        return lookUp(distance, false);
    }

    public double stillDistance(double speed) {

        if (last < 1 || !(speed >= tableSpeed[0]) || !(speed <= tableSpeed[last])) return Double.NaN;
        int lo = 0, hi = last;
        while (hi - lo > 1) {
            int mid = (lo + hi) >>> 1;
            if (tableSpeed[mid] <= speed) lo = mid;
            else hi = mid;
        }
        double u = (speed - tableSpeed[lo]) / Math.max(1e-9, tableSpeed[hi] - tableSpeed[lo]);
        return tableDistance[lo] + u * (tableDistance[hi] - tableDistance[lo]);
    }

    public double minDistance() {
        return last >= 0 ? tableDistance[0] : Double.NaN;
    }

    public double maxDistance() {
        return last >= 0 ? tableDistance[last] : Double.NaN;
    }

    private double lookUp(double distance, boolean speed) {

        if (last < 1 || !(distance >= tableDistance[0]) || !(distance <= tableDistance[last])) return Double.NaN;
        int lo = 0, hi = last;
        while (hi - lo > 1) {
            int mid = (lo + hi) >>> 1;
            if (tableDistance[mid] <= distance) lo = mid;
            else hi = mid;
        }
        double u = (distance - tableDistance[lo]) / Math.max(1e-9, tableDistance[hi] - tableDistance[lo]);
        if (speed) return tableSpeed[lo] + u * (tableSpeed[hi] - tableSpeed[lo]);
        return tableTime[lo] + u * (tableTime[hi] - tableTime[lo]);
    }

    private void buildTable() {

        last = -1;
        slowestSpeed = Double.NaN;
        double hi = 20;
        while (hi <= TABLE_TOP && !toHeight(hi, 0, 0, 0, aimZ)) hi += 20;
        if (hi > TABLE_TOP) return;
        double lo = hi - 20;
        for (int k = 0; k < 30; k++) {
            double mid = 0.5 * (lo + hi);
            if (toHeight(mid, 0, 0, 0, aimZ)) hi = mid;
            else lo = mid;
        }
        slowestSpeed = hi + 1e-6;
        double speed = slowestSpeed;
        for (int i = 0; i < TABLE && speed <= TABLE_TOP; i++) {
            if (!toHeight(speed, 0, 0, 0, aimZ) || (last >= 0 && x <= tableDistance[last])) break;
            tableSpeed[i] = speed;
            tableDistance[i] = x;
            tableTime[i] = t;
            last = i;
            speed += Math.min(TABLE_STEP, 0.02 + 0.1 * i * i);
        }
    }

    private void launch(double speed, double psi, double robotVx, double robotVy, double ox, double oy) {

        double a = Math.toRadians(angleDegrees), c = Math.cos(psi), sn = Math.sin(psi);
        s[0] = ox;
        s[1] = oy;
        s[2] = exitZ;
        s[3] = speed * Math.cos(a) * c + robotVx;
        s[4] = speed * Math.cos(a) * sn + robotVy;
        s[5] = speed * Math.sin(a);
        spinX = sn;
        spinY = -c;
        omega0 = spinRatio * speed / Math.max(1e-6, radius);
        t = 0;
    }

    private void finish(double px, double py, double pz, double pt, double f) {

        x = px + f * (s[0] - px);
        y = py + f * (s[1] - py);
        z = pz + f * (s[2] - pz);
        t = pt + f * DT;
        vx = s[3];
        vy = s[4];
        vz = s[5];
    }

    private void step() {

        double h = DT, tm = t;
        derivative(s, tm, k1);
        for (int i = 0; i < 6; i++) w[i] = s[i] + 0.5 * h * k1[i];
        derivative(w, tm + 0.5 * h, k2);
        for (int i = 0; i < 6; i++) w[i] = s[i] + 0.5 * h * k2[i];
        derivative(w, tm + 0.5 * h, k3);
        for (int i = 0; i < 6; i++) w[i] = s[i] + h * k3[i];
        derivative(w, tm + h, k4);
        for (int i = 0; i < 6; i++) s[i] += h / 6 * (k1[i] + 2 * k2[i] + 2 * k3[i] + k4[i]);
        t += h;
    }

    private void derivative(double[] q, double time, double[] out) {

        double ux = q[3], uy = q[4], uz = q[5];
        double v = Math.sqrt(ux * ux + uy * uy + uz * uz);
        double ax = 0, ay = 0, az = -G;
        if (dragK > 0) {
            ax -= dragK * v * ux;
            ay -= dragK * v * uy;
            az -= dragK * v * uz;
        }
        if (liftK > 0 && v > 1e-6) {
            double omega = omega0 * Math.exp(-time / spinDecay);
            double cl = 1 - Math.exp(-radius * omega / v / liftSpinScale);
            double f = liftK * cl * v;
            ax += f * spinY * uz;
            ay -= f * spinX * uz;
            az += f * (spinX * uy - spinY * ux);
        }
        out[0] = ux;
        out[1] = uy;
        out[2] = uz;
        out[3] = ax;
        out[4] = ay;
        out[5] = az;
    }
}
