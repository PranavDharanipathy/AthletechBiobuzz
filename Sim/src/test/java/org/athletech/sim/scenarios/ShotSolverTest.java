package org.athletech.sim.scenarios;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.BallFlight;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelVelocityModel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.ShotSolver;
import org.junit.After;
import org.junit.Before;
import org.junit.Test;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

public class ShotSolverTest {

    static final java.util.List<Double> D = java.util.Arrays.asList(36.0, 42.0, 51.0, 53.0, 58.8, 66.0, 76.0);
    static final java.util.List<Double> V = java.util.Arrays.asList(1450.0, 1450.0, 1460.0, 1485.0, 1520.0, 1560.0, 1620.0);

    private FlywheelVelocityModel model;
    private ShotSolver solver;
    private static final double EXTRAPOLATE = 12;
    private boolean sotmBefore, physicsBefore;
    private double liftBefore, dragBefore;

    @Before
    public void setUp() {

        sotmBefore = ShooterConstants.SOTM_ENABLED;
        physicsBefore = ShooterConstants.SHOT_PHYSICS;
        liftBefore = ShooterConstants.SHOT_LIFT_MAX;
        dragBefore = ShooterConstants.SHOT_DRAG_COEFF;
        ShooterConstants.SOTM_ENABLED = true;
        ShooterConstants.SHOT_PHYSICS = true;
        model = new FlywheelVelocityModel();
        model.velocity(D, V, 1, EXTRAPOLATE, 50);
        solver = new ShotSolver(model);
    }

    @After
    public void restore() {

        ShooterConstants.SOTM_ENABLED = sotmBefore;
        ShooterConstants.SHOT_PHYSICS = physicsBefore;
        ShooterConstants.SHOT_LIFT_MAX = liftBefore;
        ShooterConstants.SHOT_DRAG_COEFF = dragBefore;
    }

    @Test
    public void movingShotsComeDownOnTheGoal() {

        double worst = 0;
        int solved = 0, unsolvable = 0;
        BallFlight check = new BallFlight();
        for (double dist = 36; dist <= 70; dist += 8) {
            for (int a = 0; a < 360; a += 30) {
                for (double speed = 0; speed <= 60; speed += 20) {
                    double vx = speed * Math.cos(Math.toRadians(a)), vy = speed * Math.sin(Math.toRadians(a));
                    solver.equivalentDistance(dist, 0, vx, vy);
                    if (!solver.converged) {
                        double best = closestAnyLaunch(check, dist, vx, vy, check.stillSpeed(model.maxDistance() + EXTRAPOLATE));
                        assertTrue("no solution at " + dist + " in, " + a + " deg, " + speed + " in/s, but a launch comes down " + best + " in away", best > 0.25);
                        unsolvable++;
                        continue;
                    }
                    assertTrue(check.toHeight(solver.launchSpeed, solver.heading, vx, vy, check.aimZ));
                    worst = Math.max(worst, Math.hypot(check.x - dist, check.y));
                    solved++;
                }
            }
        }
        assertTrue("worst landing error " + worst + " in", worst < 0.05);
        assertTrue(solved + " solved, " + unsolvable + " not", solved > 150);
    }

    private static double closestAnyLaunch(BallFlight f, double dist, double vx, double vy, double fastest) {

        double best = Double.POSITIVE_INFINITY, bs = 0, bd = 0, slowest = f.slowestSpeed;
        for (double s = slowest; s <= fastest; s += 4) {
            for (double deg = -90; deg <= 90; deg += 2) {
                if (f.toHeight(s, Math.toRadians(deg), vx, vy, f.aimZ) && Math.hypot(f.x - dist, f.y) < best) {
                    best = Math.hypot(f.x - dist, f.y);
                    bs = s;
                    bd = deg;
                }
            }
        }
        for (double span = 4; span > 0.01; span /= 4) {
            double cs = bs, cd = bd;
            for (double s = Math.max(slowest, cs - span); s <= Math.min(fastest, cs + span); s += span / 8) {
                for (double deg = cd - span / 2; deg <= cd + span / 2; deg += span / 16) {
                    if (f.toHeight(s, Math.toRadians(deg), vx, vy, f.aimZ) && Math.hypot(f.x - dist, f.y) < best) {
                        best = Math.hypot(f.x - dist, f.y);
                        bs = s;
                        bd = deg;
                    }
                }
            }
        }
        return best;
    }

    @Test
    public void flywheelSpeedFollowsTheMotion() {

        double still = solver.equivalentDistance(55, 0, 0, 0);
        assertEquals(55, still, 1e-9);
        double toward = solver.equivalentDistance(55, 0, 40, 0), away = solver.equivalentDistance(55, 0, -40, 0), across = solver.equivalentDistance(55, 0, 0, 40);
        assertTrue(toward + " " + still, toward < still - 20);
        assertTrue(away + " " + still, away > still + 20);
        assertTrue(across + " " + still, across > still + 5);
        solver.equivalentDistance(55, 0, 0, 40);
        assertTrue(Math.toDegrees(solver.heading) + " deg", solver.heading < -0.05);
    }

    @Test
    public void missMatchesWhereTheBallReallyComesDown() {

        double vx = 25, vy = -30, gx = 50, gy = 20;
        double d = solver.equivalentDistance(gx, gy, vx, vy);
        double right = model.velocity(D, V, 1, EXTRAPOLATE, d);
        BallFlight check = new BallFlight();
        double g = Math.hypot(gx, gy);
        for (double off = -60; off <= 60; off += 20) {
            double miss = solver.missInches(gx, gy, vx, vy, right + off, EXTRAPOLATE);
            double s = check.stillSpeed(model.distanceFor(right + off, EXTRAPOLATE));
            assertTrue(check.toHeight(s, solver.heading, vx, vy, check.aimZ));
            assertEquals("off " + off, ((check.x - gx) * gx + (check.y - gy) * gy) / g, miss, 1e-6);
            double sideways = ((check.x - gx) * -gy + (check.y - gy) * gx) / g;
            //moving robot: a speed error also shifts it sideways (flight time), but far less than along the line
            assertTrue("off " + off + " sideways " + sideways + " vs miss " + miss, Math.abs(sideways) <= 0.25 * Math.abs(miss) + 0.05);
            if (off > 0) assertTrue("off " + off + " should be long: " + miss, miss > 0);
            if (off < 0) assertTrue("off " + off + " should be short: " + miss, miss < 0);
        }
        assertTrue(Math.abs(solver.missInches(gx, gy, vx, vy, right, EXTRAPOLATE)) < 0.01);
        assertTrue(Math.abs(solver.missInches(gx, gy, vx, vy, right + 40, EXTRAPOLATE)) > ShooterConstants.SHOT_MISS_TOLERANCE_INCHES);
    }

    @Test
    public void stillShotIsThePlainFit() {

        solver.equivalentDistance(50, 0, 0, 0);
        double miss = solver.missInches(50, 0, 0, 0, model.velocity(D, V, 1, EXTRAPOLATE, 50), EXTRAPOLATE);
        assertEquals(0, miss, 1e-4);
        assertTrue(Double.isNaN(solver.missInches(50, 0, 0, 0, 5000, EXTRAPOLATE)));
    }

    @Test
    public void physicsOffIsTheOldDragFreeArc() {

        ShooterConstants.SHOT_PHYSICS = false;
        BallFlight f = new BallFlight();
        double th = Math.toRadians(ShooterConstants.SHOT_LAUNCH_ANGLE_DEGREES), rise = ShooterConstants.SHOT_RISE_INCHES, g = BallFlight.G;
        for (double d = 36; d <= 80; d += 4) {
            double t = Math.sqrt(2 * (d * Math.tan(th) - rise) / g), speed = d / t / Math.cos(th);
            assertEquals("time at " + d, t, f.stillTime(d), 1e-3);
            assertEquals("speed at " + d, speed, f.stillSpeed(d), 0.1);
        }
    }

    @Test
    public void dragSlowsItAndBackspinHoldsItUp() {

        ShooterConstants.SHOT_LIFT_MAX = 0;
        ShooterConstants.SHOT_DRAG_COEFF = 0;
        BallFlight none = new BallFlight();
        ShooterConstants.SHOT_DRAG_COEFF = dragBefore;
        BallFlight drag = new BallFlight();
        ShooterConstants.SHOT_LIFT_MAX = liftBefore;
        BallFlight both = new BallFlight();
        double d = 50;
        assertTrue(drag.stillSpeed(d) + " vs " + none.stillSpeed(d), drag.stillSpeed(d) > none.stillSpeed(d) + 1);
        assertTrue(both.stillSpeed(d) + " vs " + drag.stillSpeed(d), both.stillSpeed(d) > drag.stillSpeed(d) + 1);
        assertTrue(both.stillTime(d) + " vs " + drag.stillTime(d), both.stillTime(d) > drag.stillTime(d));
        assertTrue(drag.stillTime(d) + " vs " + none.stillTime(d), drag.stillTime(d) > none.stillTime(d));
        ShooterConstants.SHOT_PHYSICS = false;
        double plain = solver.equivalentDistance(d, 0, 0, 40);
        ShooterConstants.SHOT_PHYSICS = true;
        double real = solver.equivalentDistance(d, 0, 0, 40);
        assertTrue(plain + " vs " + real, Math.abs(plain - real) > 0.2);
    }
}
