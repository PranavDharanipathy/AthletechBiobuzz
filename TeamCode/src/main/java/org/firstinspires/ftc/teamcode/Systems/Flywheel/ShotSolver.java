package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;

public class ShotSolver {

    public static final double GRAVITY = BallFlight.G;
    private static final double CLOSE_ENOUGH = 0.002;
    //entry flatter than this (tan 15): where it comes down says nothing, the height at the goal does
    private static final double FLAT_ENTRY = 0.268;
    private static final double[] SEEDS = {1, 0, 0.5, 1.5, 0.25};
    private double solvedSpeed, solvedHeading;
    private boolean warm, rising, mayRise;
    private double ux, uy, range;

    private final FlywheelVelocityModel model;
    public final BallFlight flight = new BallFlight();
    public double time, heading = Double.NaN, launchSpeed = Double.NaN, aimX, aimY;
    public int iterations;
    public boolean converged;

    public ShotSolver(FlywheelVelocityModel model) {
        this.model = model;
    }

    public double equivalentDistance(double gx, double gy, double vx, double vy) {

        flight.configure(Double.NaN);
        iterations = 0;
        double d = Math.hypot(gx, gy);
        double scale = ShooterConstants.SOTM_ENABLED ? ShooterConstants.SOTM_TIME_SCALE : 0;
        vx *= scale;
        vy *= scale;
        if ((vx == 0 && vy == 0) || !(d > 0)) return still(gx, gy, d);
        double t0 = flight.stillTime(d), slowest = flight.slowestSpeed + 0.01;
        if (!(t0 == t0) || !(slowest == slowest)) return still(gx, gy, d);
        converged = false;
        rising = false;
        mayRise = flight.stillEntry(d) > 0;
        if (warm) newton(Math.max(solvedSpeed, slowest), solvedHeading, gx, gy, vx, vy);
        for (int k = 0; k < SEEDS.length && !converged && !rising; k++) {
            double lead = SEEDS[k] * t0, px = gx - vx * lead, py = gy - vy * lead, p = Math.hypot(px, py);
            double psi = p > 1 ? Math.atan2(py, px) : Math.atan2(gy, gx);
            double s = flight.stillSpeed(Math.max(flight.minDistance(), Math.min(flight.maxDistance(), p)));
            if (s == s) newton(Math.max(s, slowest), psi, gx, gy, vx, vy);
        }
        if (!converged && !rising) scan(slowest, gx, gy, vx, vy);
        warm = converged;
        double s = solvedSpeed, psi = solvedHeading;
        double eq = converged ? flight.stillDistance(s, Math.hypot(gx - vx * time, gy - vy * time)) : Double.NaN;
        if (!(eq == eq)) {
            still(gx, gy, d);
            converged = false;
            return d;
        }
        heading = psi;
        launchSpeed = s;
        aimX = eq * Math.cos(psi);
        aimY = eq * Math.sin(psi);
        return eq;
    }

    private void scan(double slowest, double gx, double gy, double vx, double vy) {

        double fastest = flight.stillSpeed(flight.maxDistance()), toward = Math.atan2(gy, gx);
        if (!(fastest > slowest)) return;
        double best = Double.POSITIVE_INFINITY, bestS = 0, bestP = 0;
        for (int i = 0; i < 8; i++) {
            double s = slowest + (fastest - slowest) * Math.pow(i / 7.0, 1.5);
            for (int j = -4; j <= 4; j++) {
                double psi = toward + j * Math.toRadians(20);
                if (!flight.toHeight(s, psi, vx, vy, flight.aimZ)) continue;
                double e = Math.hypot(flight.x - gx, flight.y - gy);
                if (e < best) {
                    best = e;
                    bestS = s;
                    bestP = psi;
                }
            }
        }
        if (best < Double.POSITIVE_INFINITY) newton(bestS, bestP, gx, gy, vx, vy);
    }

    //residuals where the ball is at the goal's distance: ez inches high, ey inches to the side
    private boolean miss(double s, double psi, double vx, double vy) {
        return flight.atRange(s, psi, vx, vy, ux, uy, range);
    }

    private double side() {
        return flight.y * ux - flight.x * uy;
    }

    private void newton(double s, double psi, double gx, double gy, double vx, double vy) {

        range = Math.hypot(gx, gy);
        ux = gx / range;
        uy = gy / range;
        if (!miss(s, psi, vx, vy)) return;
        double ez = flight.z - flight.aimZ, ey = side(), tt = flight.t, vz = flight.vz;
        for (int k = 0; k < 15; k++) {
            iterations++;
            double err = Math.hypot(ez, ey);
            if (err < CLOSE_ENOUGH) {
                //moving shots only come in rising where standing still already does
                if (vz > 0 && !mayRise) {
                    rising = true;
                    return;
                }
                converged = true;
                time = tt;
                solvedSpeed = s;
                solvedHeading = psi;
                return;
            }
            double ds = 0.5, dp = 0.001;
            if (!miss(s + ds, psi, vx, vy)) ds = -ds;
            if (!miss(s + ds, psi, vx, vy)) return;
            double zs = (flight.z - flight.aimZ - ez) / ds, ys = (side() - ey) / ds;
            if (!miss(s, psi + dp, vx, vy)) return;
            double zp = (flight.z - flight.aimZ - ez) / dp, yp = (side() - ey) / dp;
            double det = zs * yp - zp * ys;
            if (Math.abs(det) < 1e-9) return;
            double stepS = clamp((yp * ez - zp * ey) / det, 80), stepP = clamp((-ys * ez + zs * ey) / det, 0.4);
            boolean better = false;
            for (int half = 0; half < 8 && !better; half++, stepS *= 0.5, stepP *= 0.5) {
                if (!miss(s - stepS, psi - stepP, vx, vy)) continue;
                double nz = flight.z - flight.aimZ, ny = side();
                if (Math.hypot(nz, ny) < err) {
                    better = true;
                    s -= stepS;
                    psi -= stepP;
                    ez = nz;
                    ey = ny;
                    tt = flight.t;
                    vz = flight.vz;
                }
            }
            if (!better) return;
        }
    }

    private double still(double gx, double gy, double d) {

        converged = true;
        time = flight.stillTime(d);
        heading = Math.atan2(gy, gx);
        launchSpeed = flight.stillSpeed(d);
        aimX = gx;
        aimY = gy;
        return d;
    }

    public double missInches(double gx, double gy, double vx, double vy, double flywheelVelocity, double extrapolate) {

        double g = Math.hypot(gx, gy), eq = Math.hypot(aimX, aimY);
        double d = model.distanceFor(flywheelVelocity, extrapolate, eq > 0 ? eq : g);
        if (!(d == d) || !(g > 0)) return Double.NaN;
        flight.configure(Double.NaN);
        double s = flight.stillSpeed(d);
        double scale = ShooterConstants.SOTM_ENABLED ? ShooterConstants.SOTM_TIME_SCALE : 0;
        vx *= scale;
        vy *= scale;
        boolean still = vx == 0 && vy == 0;
        if (!(s == s)) return still ? d - g : Double.NaN;
        if (still && flight.stillEntry(d) < -Math.toDegrees(Math.atan(FLAT_ENTRY))) return d - g;
        double psi = heading == heading ? heading : Math.atan2(gy, gx);
        //flat or rising at the goal: inches high (+) / low there instead of inches long / short
        if (flight.atRange(s, psi, vx, vy, gx / g, gy / g, g) && flight.vz > -FLAT_ENTRY * Math.hypot(flight.vx, flight.vy)) return flight.z - flight.aimZ;
        if (!flight.toHeight(s, psi, vx, vy, flight.aimZ)) return Double.NaN;
        return ((flight.x - gx) * gx + (flight.y - gy) * gy) / g;
    }

    private static double clamp(double v, double limit) {
        return Math.max(-limit, Math.min(limit, v));
    }
}
