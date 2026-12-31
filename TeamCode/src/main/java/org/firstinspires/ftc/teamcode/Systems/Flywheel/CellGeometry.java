package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Utility.Clock;

import java.util.Arrays;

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
    //how much slower / faster than the table's speed still goes in from here, as a share of it (- = the table's speed itself misses from
    //this side). The table is for straight on and in the middle of what goes in there. open: some speed goes in
    public double below = Double.NaN, above = Double.NaN;
    public boolean open;

    public CellGeometry() {
        this(new BallFlight());
    }

    //the middles at INIT: ~10 of the loop's own solves, too many for one loop
    public CellGeometry(BallFlight flight) {

        this.flight = flight;
        for (int d = READY_FROM; d < READY_TO; d++) straightMiddle(d);
        aimSpeed = Double.NaN;
    }

    private double tx, ty, gx, psi, by, bz, ny, nz, hy, hz;
    private double lastGoalX = Double.NaN, lastGoalY, lastTx, lastTy, lastExit, lastAngle, lastSolve = Double.NEGATIVE_INFINITY;
    private boolean lastSide, lastResult;
    private int lastBuild = -1;
    //middle of what goes in straight on, launch speed, by whole inches, worked out when first needed
    private static final int MIDDLE_FROM = 24, MIDDLES = 60, READY_FROM = 30, READY_TO = 74;
    private final double[] middle = new double[MIDDLES];
    private int middleBuild = -1;
    private double slowest, fastest;
    private static final double LOOK_STEP = 0.01;
    private static final int LOOK_FASTER = 10, LOOK_SLOWER = 5;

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

        slow = fast = aimSpeed = entryDegrees = below = above = Double.NaN;
        steepRise = open = false;
        double reach = Math.hypot(goalX - turretX, goalY - turretY);
        double center = reach > 1e-6 ? straightMiddle(reach) : Double.NaN;
        place(goalX, goalY, scoringSide ? 1 : -1, turretX, turretY);
        approachDegrees = Math.toDegrees(Math.atan2(Math.abs(goalX - turretX), Math.abs(goalY - turretY)));
        if (!(reach > 1e-6)) return false;
        aimSpeed = flight.stillSpeed(reach);
        entryDegrees = flight.stillEntry(reach);
        steepRise = entryDegrees > STEEP_RISE_DEGREES;
        if (!(aimSpeed == aimSpeed)) return false;
        boolean straight = goesIn(1);
        open = findEdges(straight);
        if (open && center == center) {
            below = 1 - aimSpeed * slowest / center;
            above = aimSpeed * fastest / center - 1;
        }
        if (!straight) return false;
        slow = 1 - slowest;
        fast = fastest - 1;
        return true;
    }

    //feed gate bands in wheel ticks/s
    public double bandBelow(double target) {
        return open && below == below ? band(target * below) : FlywheelConstants.FEED_GATE_DEFAULT_BELOW;
    }

    public double bandAbove(double target) {
        return open && above == above ? band(target * above) : FlywheelConstants.FEED_GATE_DEFAULT_ABOVE;
    }

    private static double band(double all) {
        return Math.max(FlywheelConstants.FEED_GATE_MIN_BAND, Math.min(FlywheelConstants.FEED_GATE_MAX_BAND, FlywheelConstants.FEED_GATE_WINDOW_SCALE * all));
    }

    private double straightMiddle(double reach) {

        double x = reach - MIDDLE_FROM;
        int i = (int) x;
        if (!(x >= 0) || i + 1 >= MIDDLES) return Double.NaN;
        if (middleBuild != flight.builds) {
            Arrays.fill(middle, 0);
            middleBuild = flight.builds;
        }
        for (int k = i; k <= i + 1; k++) {
            if (middle[k] != 0) continue; //exact ok: 0 = not worked out yet
            double d = MIDDLE_FROM + k;
            place(0, 0, 1, 0, d);
            aimSpeed = flight.stillSpeed(d);
            middle[k] = aimSpeed == aimSpeed && findEdges(goesIn(1)) ? 0.5 * aimSpeed * (slowest + fastest) : Double.NaN;
        }
        return middle[i] + (x - i) * (middle[i + 1] - middle[i]);
    }

    //the slowest and fastest that go in, as a share of aimSpeed. Up close a ball at the aim point's height still hits the lip: look around
    private boolean findEdges(boolean aimGoesIn) {

        double in = aimGoesIn ? 1 : Double.NaN;
        for (int k = 1; k <= LOOK_FASTER && in != in; k++) if (goesIn(1 + k * LOOK_STEP)) in = 1 + k * LOOK_STEP;
        for (int k = 1; k <= LOOK_SLOWER && in != in; k++) if (goesIn(1 - k * LOOK_STEP)) in = 1 - k * LOOK_STEP;
        if (in != in) return false;
        slowest = edge(in, -1);
        fastest = edge(in, 1);
        return true;
    }

    private void place(double goalX, double goalY, double out, double turretX, double turretY) {

        double t = Math.toRadians(TILT_DEGREES);
        ny = out * Math.cos(t);
        nz = Math.sin(t);
        hy = -out * Math.sin(t);
        hz = Math.cos(t);
        by = goalY + out * AIM_H * Math.sin(t);
        bz = OPENING_BOTTOM_Z;
        tx = turretX;
        ty = turretY;
        gx = goalX;
        psi = Math.atan2(goalY - turretY, goalX - turretX);
    }

    private double edge(double from, int direction) {

        double in = from, outside = from + 0.3 * direction;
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
