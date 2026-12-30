package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;

public final class BallFlight {

    public static final double G = 386.09;
    private static final double DT = 0.01, MAX_T = 3;
    private static final double TABLE_TOP = 700, TABLE_NEAR = 24, TABLE_STEP = 1.5;
    private static final int TABLE = 85;
    //speed this far under the table's slowest still counts as the slowest
    private static final double UNDER_SLOWEST = 0.98;

    public boolean physics;
    public double angleDegrees, exitZ, aimZ, radius, dragK, liftK, liftSpinScale, spinRatio, spinDecay;

    public double x, y, z, vx, vy, vz, t;
    //vertical angle of the ball where heightAt / atRange stopped, + = still rising
    public double entryDegrees = Double.NaN;
    public int builds;

    private final double[] s = new double[6], k1 = new double[6], k2 = new double[6], k3 = new double[6], k4 = new double[6], w = new double[6];
    private double spinX, spinY, omega0;
    private final double[] tableSpeed = new double[TABLE], tableDistance = new double[TABLE], tableTime = new double[TABLE], tableEntry = new double[TABLE];
    private int last = -1, slowestIndex;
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

    public boolean heightAt(double speed, double distance) {
        return atRange(speed, 0, 0, 0, 1, 0, distance);
    }

    //stops where the ball is range along the unit vector (ux, uy), rising or falling
    public boolean atRange(double speed, double psi, double robotVx, double robotVy, double ux, double uy, double range) {

        launch(speed, psi, robotVx, robotVy, 0, 0);
        double before = -range;
        while (t < MAX_T) {
            double px = s[0], py = s[1], pz = s[2], pvx = s[3], pvy = s[4], pvz = s[5], pt = t;
            step();
            double after = s[0] * ux + s[1] * uy - range;
            if (after >= 0) {
                double f = before / (before - after);
                finish(px, py, pz, pt, f);
                vx = pvx + f * (s[3] - pvx);
                vy = pvy + f * (s[4] - pvy);
                vz = pvz + f * (s[5] - pvz);
                entryDegrees = Math.toDegrees(Math.atan2(vz, Math.hypot(vx, vy)));
                return true;
            }
            before = after;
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
        return lookUp(tableSpeed, distance);
    }

    public double stillTime(double distance) {
        return lookUp(tableTime, distance);
    }

    //entry angle of a still shot at this distance, + = rising
    public double stillEntry(double distance) {
        return lookUp(tableEntry, distance);
    }

    public double stillDistance(double speed) {
        return stillDistance(speed, Double.NaN);
    }

    //speed against distance is U-shaped: one speed can be two distances, take the one nearest near (no near: the far one)
    public double stillDistance(double speed, double near) {

        if (last < 2 || !(speed >= UNDER_SLOWEST * slowestSpeed)) return Double.NaN;
        if (speed <= tableSpeed[slowestIndex]) return tableDistance[slowestIndex];
        double far = branch(speed, slowestIndex, last), close = branch(speed, slowestIndex, 0);
        if (!(close == close)) return far;
        if (!(far == far)) return near == near || slowestIndex == last ? close : Double.NaN;
        return near == near && Math.abs(close - near) < Math.abs(far - near) ? close : far;
    }

    public double minDistance() {
        return last >= 0 ? tableDistance[0] : Double.NaN;
    }

    public double maxDistance() {
        return last >= 0 ? tableDistance[last] : Double.NaN;
    }

    private double branch(double speed, int slow, int end) {

        if (slow == end || !(speed <= tableSpeed[end])) return Double.NaN;
        double lo = tableDistance[slow], hi = tableDistance[end];
        for (int k = 0; k < 24; k++) {
            double mid = 0.5 * (lo + hi);
            if (lookUp(tableSpeed, mid) < speed) lo = mid;
            else hi = mid;
        }
        return 0.5 * (lo + hi);
    }

    //quadratic through three nodes
    private double lookUp(double[] table, double distance) {

        if (last < 2 || !(distance >= tableDistance[0]) || !(distance <= tableDistance[last])) return Double.NaN;
        int i = Math.min(last - 2, (int) ((distance - tableDistance[0]) / TABLE_STEP));
        double u = (distance - tableDistance[i]) / TABLE_STEP;
        return table[i] + u * (table[i + 1] - table[i]) + 0.5 * u * (u - 1) * (table[i + 2] - 2 * table[i + 1] + table[i]);
    }

    private void buildTable() {

        last = -1;
        slowestIndex = 0;
        slowestSpeed = Double.NaN;
        double speed = Double.NaN;
        for (int i = 0; i < TABLE; i++) {
            double distance = TABLE_NEAR + TABLE_STEP * i;
            speed = speedFor(distance, speed);
            if (!(speed == speed)) {
                if (last >= 0) break;
                continue;
            }
            last++;
            tableSpeed[last] = speed;
            tableDistance[last] = distance;
            tableTime[last] = t;
            tableEntry[last] = entryDegrees;
            if (speed < tableSpeed[slowestIndex]) slowestIndex = last;
        }
        if (last < 0) return;
        slowestSpeed = tableSpeed[slowestIndex];
        if (slowestIndex > 0 && slowestIndex < last) {
            double a = tableSpeed[slowestIndex - 1], b = tableSpeed[slowestIndex], c = tableSpeed[slowestIndex + 1];
            if (a - 2 * b + c > 0) slowestSpeed = b - (a - c) * (a - c) / (8 * (a - 2 * b + c));
        }
    }

    //launch speed that is at the aim height distance away (height only goes up with speed), t and entryDegrees left at it
    private double speedFor(double distance, double guess) {

        if (guess == guess) {
            double s0 = guess, e0 = heightError(s0, distance), s1 = guess + 1, e1 = heightError(s1, distance);
            for (int k = 0; k < 10 && e0 == e0 && e1 == e1 && e1 != e0; k++) {
                double s2 = s1 - e1 * (s1 - s0) / (e1 - e0);
                if (!(s2 > 1 && s2 < TABLE_TOP)) break;
                double e2 = heightError(s2, distance);
                if (Math.abs(e2) < 1e-5) return s2;
                s0 = s1;
                e0 = e1;
                s1 = s2;
                e1 = e2;
            }
        }
        double lo = 1, hi = TABLE_TOP;
        if (!(heightError(hi, distance) >= 0)) return Double.NaN;
        for (int k = 0; k < 32; k++) {
            double mid = 0.5 * (lo + hi);
            if (heightError(mid, distance) >= 0) hi = mid;
            else lo = mid;
        }
        return heightError(hi, distance) < 0.01 ? hi : Double.NaN;
    }

    private double heightError(double speed, double distance) {
        return heightAt(speed, distance) ? z - aimZ : Double.NaN;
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
