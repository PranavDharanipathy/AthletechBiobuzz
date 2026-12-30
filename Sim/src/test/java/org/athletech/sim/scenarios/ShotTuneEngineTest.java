package org.athletech.sim.scenarios;

import org.firstinspires.ftc.teamcode.Systems.Flywheel.ShotTableFit;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.ShotTuneEngine;
import org.junit.Test;

import java.util.Map;
import java.util.Random;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertNotNull;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertTrue;

public class ShotTuneEngineTest {

    private static final double[] TABLE = {33, 36, 39, 42, 45, 48, 51, 54, 57, 60, 63, 66, 69, 72};

    private double now;

    private static ShotTuneEngine engine() {
        return new ShotTuneEngine(new ShotTableFit(), TABLE);
    }

    //press, one contact per ball at `wheel` (NaN: none seen), let go, wait
    private void shoot(ShotTuneEngine e, double distance, double wheel) {

        double target = e.speed(distance);
        e.trigger(now, true, distance, target, true);
        if (wheel == wheel) for (int k = 0; k < ShotTuneEngine.BALLS; k++) e.contact(wheel);
        now += 1.5;
        e.trigger(now, true, distance, target, true);
        e.trigger(now, false, distance, target, true);
        now += 1;
        e.trigger(now, false, distance, target, true);
    }

    @Test
    public void asksForTheStationsAndRejectsOtherSpots() {

        ShotTuneEngine e = engine();
        assertEquals(45, e.wanted(), 0);
        assertTrue(e.instruction(51.2, true, true, 0, 0, 20).startsWith("DRIVE TO 45 in: now 51.2, go 6 in closer"));
        assertTrue(e.instruction(39, true, true, 0, 0, 20).contains("farther"));
        assertEquals("STOP the robot", e.instruction(45, false, true, 0, 0, 20));
        assertTrue(e.instruction(45, true, true, 1400, 1480, 20).startsWith("WAIT: wheel"));
        assertTrue(e.instruction(48.9, true, true, 1480, 1480, 20).startsWith("LOAD 4"));
        shoot(e, 51.2, 1500);
        assertEquals(ShotTuneEngine.Step.WAIT, e.step());
        assertTrue(e.note().startsWith("NOT COUNTED"));
        assertFalse(e.submit(4, 0, 0, 0, 0));
    }

    @Test
    public void countsNeedFourBallsAndKeepTheContactSpeed() {

        ShotTuneEngine e = engine();
        double target = e.speed(46);
        shoot(e, 46, target - 40);
        assertEquals(ShotTuneEngine.Step.COUNT, e.step());
        assertFalse(e.submit(1, 1, 1, 0, 0));
        assertTrue(e.submit(2, 2, 0, 0, 0));
        assertEquals(target - 40, e.bursts().get(0).wheel, 1e-9);
        assertEquals(46, e.bursts().get(0).distance, 0);
        double unseen = e.speed(46);
        shoot(e, 46, Double.NaN);
        assertTrue(e.submit(3, 1, 0, 0, 0));
        assertEquals(unseen, e.bursts().get(1).wheel, 1e-9);
    }

    @Test
    public void wideAndStayedBallsNeverMoveTheSpeed() {

        ShotTuneEngine e = engine();
        double before = e.speed(45);
        for (int k = 0; k < 3; k++) {
            shoot(e, 45, before);
            assertTrue(e.submit(0, 0, 0, 2, 2));
        }
        assertEquals(before, e.speed(45), 1e-9);
        assertEquals(0, e.stationBursts());
        assertEquals(45, e.wanted(), 0);
    }

    @Test
    public void eightBurstsWithNothingInFailsPlainly() {

        ShotTuneEngine e = engine();
        for (int k = 0; k < ShotTuneEngine.MAX_BURSTS; k++) {
            assertEquals(ShotTuneEngine.Phase.STATION, e.phase());
            shoot(e, 45, e.speed(45));
            assertTrue(e.submit(0, 4, 0, 0, 0));
        }
        assertEquals(ShotTuneEngine.Phase.FAILED, e.phase());
        assertTrue(e.instruction(45, true, true, 0, 0, 20).startsWith("FAILED"));
        assertNull(e.table());
        assertEquals("false", e.result("").get("valid"));
        assertTrue(e.undo());
        assertEquals(ShotTuneEngine.Phase.STATION, e.phase());
    }

    //stations go in, then nothing does
    @Test
    public void aTableThatMissesTheCheckIsNeverValid() {

        ShotTuneEngine e = engine();
        int total = 0;
        while (e.phase() != ShotTuneEngine.Phase.FAILED && total++ < 40) {
            shoot(e, e.wanted(), e.speed(e.wanted()));
            assertTrue(e.stationsDone() ? e.submit(0, 2, 2, 0, 0) : e.submit(4, 0, 0, 0, 0));
        }
        assertEquals(ShotTuneEngine.Phase.FAILED, e.phase());
        assertTrue(e.failure(), e.failure().contains("missed the check"));
        assertEquals("false", e.result("").get("valid"));
        assertNull(e.table());
    }

    @Test
    public void shotsTheFitCannotUseAreRefusedBeforeCounting() {

        ShotTuneEngine e = engine();
        while (e.wanted() != 33) {
            shoot(e, e.wanted(), e.speed(e.wanted()));
            assertTrue(e.submit(4, 0, 0, 0, 0));
        }
        assertFalse(e.inRange(30.5));
        assertTrue(e.inRange(32));
        shoot(e, 30.5, 1450);
        assertEquals(ShotTuneEngine.Step.WAIT, e.step());
    }

    //a robot whose ball flight isn't the fit's: other drag, lift, mass, exit height, distance and wheel-to-ball law, slower later balls
    private static final class OtherRobot {

        final Random random;
        final double angle, gain, exit, drag, lift, mass, exponent, offset;

        OtherRobot(long seed) {

            random = new Random(seed * 0x9E3779B97F4A7C15L);
            random.nextDouble();
            angle = 60 + 16 * random.nextDouble();
            gain = 0.42 + 0.11 * random.nextDouble();
            exit = 10.24 + 2.7 * Math.cos(Math.toRadians(angle)) + spread(0.7);
            drag = 0.5 * (1 + spread(0.3));
            lift = 0.35 + spread(0.15);
            mass = 14 + 16 * random.nextDouble();
            exponent = 1 + spread(0.07);
            offset = 1.5 * random.nextGaussian();
        }

        double spread(double half) {
            return half * (2 * random.nextDouble() - 1);
        }

        //-1 short / low, 0 in, 1 long / high. Own midpoint integrator, not BallFlight
        int fly(double wheel, double distance) {

            double speed = gain * 2 * Math.PI * (36 / 25.4) / 28 * 1500 * Math.pow(wheel / 1500, exponent);
            double k = 0.5 * 1.2 * Math.PI * Math.pow(1.4 * 0.0254, 2) / (mass / 1000) * 0.0254, h = 0.005;
            double x = 0, z = exit, vx = speed * Math.cos(Math.toRadians(angle)), vz = speed * Math.sin(Math.toRadians(angle));
            double cos = Math.cos(Math.toRadians(30)), sin = 0.5, lipX = distance + offset - 7.61 * sin, spin = 0.8 * speed;
            double before = (lipX - x) * cos + (z - 53.5) * sin;
            for (double t = 0; t < 3 && z > 0; t += h) {
                double ax = accelX(vx, vz, k, spin), az = accelZ(vx, vz, k, spin);
                double mx = vx + 0.5 * h * ax, mz = vz + 0.5 * h * az, ox = x, oz = z;
                x += h * mx;
                z += h * mz;
                vx += h * accelX(mx, mz, k, spin);
                vz += h * accelZ(mx, mz, k, spin);
                double after = (lipX - x) * cos + (z - 53.5) * sin;
                if (before > 0 && after <= 0) {
                    double f = before / (before - after), px = ox + f * (x - ox), pz = oz + f * (z - oz);
                    double up = (px - lipX) * sin + (pz - 53.5) * cos, into = vx * cos - vz * sin;
                    if (up * into < 1.4 * Math.hypot(vx, vz)) return -1;
                    return (14 - up) * 10 / Math.hypot(10, 6.39) < 1.4 ? 1 : 0;
                }
                before = after;
            }
            return -1;
        }

        double lifted(double v, double k, double spin) {
            return k * lift * (1 - Math.exp(-spin / v / 0.3)) * v;
        }

        double accelX(double vx, double vz, double k, double spin) {

            double v = Math.hypot(vx, vz) + 1e-9;
            return -k * drag * v * vx - lifted(v, k, spin) * vz;
        }

        double accelZ(double vx, double vz, double k, double spin) {

            double v = Math.hypot(vx, vz) + 1e-9;
            return -386.09 - k * drag * v * vz + lifted(v, k, spin) * vx;
        }

        double chance(double wheel, double distance) {

            double in = 0, total = 0;
            for (double s = -2.5; s <= 2.5; s += 0.5) {
                double p = Math.exp(-0.5 * s * s);
                total += p;
                if (fly(wheel + s * Math.hypot(0.01 * wheel, 13.4), distance) == 0) in += p;
            }
            return in / total;
        }
    }

    //one whole session. swapped = the person calls every short ball long and the other way round
    private void play(ShotTuneEngine e, OtherRobot robot, boolean swapped) {

        Random r = robot.random;
        for (int burst = 0; burst < 60 && e.phase() != ShotTuneEngine.Phase.DONE && e.phase() != ShotTuneEngine.Phase.FAILED; burst++) {
            double distance = e.wanted() + 3 * r.nextDouble() - 1.5, target = e.speed(distance);
            int[] counts = new int[3];
            e.trigger(now, true, distance, target, true);
            for (int ball = 0; ball < ShotTuneEngine.BALLS; ball++) {
                double wheel = target + 12 * r.nextGaussian() - (ball > 0 ? 50 * r.nextDouble() : 0);
                e.contact(wheel + 8 * r.nextGaussian());
                int where = robot.fly(wheel * (1 + 0.01 * r.nextGaussian()), distance);
                if (r.nextDouble() < 0.04) where = where == 0 ? 1 : 0;
                counts[(swapped ? -where : where) + 1]++;
            }
            now += 1;
            e.trigger(now, false, distance, target, true);
            now += 1;
            e.trigger(now, false, distance, target, true);
            assertTrue(e.submit(counts[1], counts[0], counts[2], 0, 0));
        }
    }

    @Test
    public void robotsWithOtherPhysicsGetAGoodTable() {

        int robots = 100, done = 0, good = 0;
        for (int i = 0; i < robots; i++) {
            OtherRobot robot = new OtherRobot(i + 1);
            ShotTuneEngine e = engine();
            play(e, robot, false);
            if (e.phase() != ShotTuneEngine.Phase.DONE) continue;
            done++;
            double worst = 1;
            for (int k = 0; k < e.table().length; k++) {
                double d = e.tableDistances()[k];
                if (d >= 36 && d <= 66) worst = Math.min(worst, robot.chance(e.table()[k], d));
            }
            if (worst >= 0.75) good++;
        }
        System.out.println("ShotTuneEngine, other physics: done " + done + ", good " + good + " of " + robots);
        assertTrue("done " + done, done >= 90);
        assertTrue("good " + good, good >= 80);
    }

    @Test
    public void swappedShortAndLongRarelyGetsThrough() {

        int valid = 0;
        for (int i = 0; i < 60; i++) {
            ShotTuneEngine e = engine();
            play(e, new OtherRobot(i + 1), true);
            if ("true".equals(e.result("").get("valid"))) valid++;
        }
        assertTrue("valid " + valid, valid <= 6);
    }

    @Test
    public void threeStationsThenVerifyGiveATable() {

        ShotTuneEngine e = engine();
        ShotTableFit prior = new ShotTableFit();
        int total = 0;
        while (e.phase() != ShotTuneEngine.Phase.DONE && total < 30) {
            double d = e.wanted(), truth = 1.04 * prior.velocity(d), wheel = e.speed(d);
            assertEquals("false", e.result("").get("valid"));
            assertFalse(e.result("").get("failure").isEmpty());
            shoot(e, d, wheel);
            boolean low = wheel < 0.975 * truth, high = wheel > 1.025 * truth;
            assertTrue(e.submit(low || high ? 0 : 4, low ? 4 : 0, high ? 4 : 0, 0, 0));
            total++;
        }
        assertEquals(ShotTuneEngine.Phase.DONE, e.phase());
        assertEquals(12, e.verifyBalls());
        assertNotNull(e.table());
        Map<String, String> r = e.result("run1");
        assertEquals("two_motor_1_2", r.get("shooter"));
        assertEquals("shots", r.get("kind"));
        assertEquals("true", r.get("valid"));
        assertEquals("run1", r.get("wheel_run"));
        assertEquals("45.0,66.0,33.0", r.get("stations"));
        assertEquals(TABLE.length, r.get("velocities").split(",").length);
        assertEquals(total, r.get("shots").split(";").length);
    }
}
