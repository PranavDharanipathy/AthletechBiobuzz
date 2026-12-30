package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import org.firstinspires.ftc.teamcode.Utility.Clock;

public final class CellGeometry {

    public static final double POLLEN_RADIUS = 1.4, TILT_DEGREES = 30, OPENING_BOTTOM_Z = 53.5, AIM_H = 7.61;
    private static final double[] PU = {-10, 10, 10, 0, -10}, PH = {0, 0, 7.61, 14, 7.61};
    public static final double STEEP_RISE_DEGREES = 15;
    private static final int STEPS = 9;
    private static final double REUSE_INCHES = 1, REUSE_MAX_INCHES = 6, REUSE_SECONDS = 0.1;

    public double slow = Double.NaN, fast = Double.NaN, approachDegrees = Double.NaN, aimSpeed = Double.NaN;
    public final BallFlight flight;
    //the aim-speed shot's vertical angle at the goal (+ = rising), steepRise = past what's trusted
    public double entryDegrees = Double.NaN;
    public boolean steepRise;

    public CellGeometry() {
        this(new BallFlight());
    }

    public CellGeometry(BallFlight flight) {
        this.flight = flight;
    }

    private double tx, ty, gx, psi, by, bz, ny, nz, hy, hz;
    private double lastGoalX = Double.NaN, lastGoalY, lastTx, lastTy, lastExit, lastAngle, lastSolve = Double.NEGATIVE_INFINITY;
    private boolean lastSide, lastResult;
    private int lastBuild = -1;

    public static double aimZ() {
        return OPENING_BOTTOM_Z + AIM_H * Math.cos(Math.toRadians(TILT_DEGREES));
    }

    public boolean update(double goalX, double goalY, boolean scoringSide, double turretX, double turretY, double exitHeight, double launchDegrees) {

        flight.configure(exitHeight, launchDegrees);
        double now = Clock.seconds();
        boolean same = flight.builds == lastBuild && goalX == lastGoalX && goalY == lastGoalY && scoringSide == lastSide && exitHeight == lastExit && launchDegrees == lastAngle;
        double moved = Math.hypot(turretX - lastTx, turretY - lastTy);
        if (same && (moved < REUSE_INCHES || (moved < REUSE_MAX_INCHES && now - lastSolve < REUSE_SECONDS))) return lastResult;
        lastSolve = now;
        lastBuild = flight.builds;
        lastGoalX = goalX;
        lastGoalY = goalY;
        lastSide = scoringSide;
        lastExit = exitHeight;
        lastAngle = launchDegrees;
        lastTx = turretX;
        lastTy = turretY;
        lastResult = solve(goalX, goalY, scoringSide, turretX, turretY);
        return lastResult;
    }

    private boolean solve(double goalX, double goalY, boolean scoringSide, double turretX, double turretY) {

        slow = fast = aimSpeed = entryDegrees = Double.NaN;
        steepRise = false;
        double t = Math.toRadians(TILT_DEGREES), out = scoringSide ? 1 : -1;
        ny = out * Math.cos(t);
        nz = Math.sin(t);
        hy = -out * Math.sin(t);
        hz = Math.cos(t);
        by = goalY + out * AIM_H * Math.sin(t);
        bz = OPENING_BOTTOM_Z;
        tx = turretX;
        ty = turretY;
        gx = goalX;
        double dx = goalX - turretX, dy = goalY - turretY, reach = Math.hypot(dx, dy);
        approachDegrees = Math.toDegrees(Math.atan2(Math.abs(dx), Math.abs(dy)));
        if (!(reach > 1e-6)) return false;
        psi = Math.atan2(dy, dx);
        aimSpeed = flight.stillSpeed(reach);
        entryDegrees = flight.stillEntry(reach);
        steepRise = entryDegrees > STEEP_RISE_DEGREES;
        if (!(aimSpeed == aimSpeed) || !goesIn(1)) return false;
        slow = 1 - edge(-1);
        fast = edge(1) - 1;
        return true;
    }

    private double edge(int direction) {

        double in = 1, outside = 1 + 0.3 * direction;
        for (int k = 0; k < STEPS; k++) {
            double mid = 0.5 * (in + outside);
            if (goesIn(mid)) in = mid;
            else outside = mid;
        }
        return in;
    }

    private boolean goesIn(double ratio) {

        if (!flight.toPlane(aimSpeed * ratio, psi, tx, ty, gx, by, bz, 0, ny, nz)) return false;
        double h = hy * (flight.y - by) + hz * (flight.z - bz);
        //a rising ball comes at the bottom lip on a slant: its center has to cross higher to clear it
        if (flight.vz > 0) {
            double into = -(ny * flight.vy + nz * flight.vz), up = hy * flight.vy + hz * flight.vz;
            if (h * into < POLLEN_RADIUS * Math.hypot(into, up)) return false;
        }
        return inside(flight.x - gx, h, POLLEN_RADIUS);
    }

    static boolean inside(double u, double h, double margin) {

        for (int k = 0; k < PU.length; k++) {
            int n = (k + 1) % PU.length;
            double ex = PU[n] - PU[k], ey = PH[n] - PH[k];
            if (((u - PU[k]) * -ey + (h - PH[k]) * ex) / Math.hypot(ex, ey) < margin) return false;
        }
        return true;
    }
}
