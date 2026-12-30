package org.athletech.sim.scenarios;

import org.firstinspires.ftc.teamcode.Systems.Flywheel.ShotLaunchGrid;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.ShotTableFit;
import org.junit.Test;

import java.util.Random;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

//a person with 4-ball bursts at 45, 66 and 33 in (study_flight.md). Truth uses the grid's own flight, so the rates are optimistic
public class ShotTableFitTest {

    static final double SURFACE = 2 * Math.PI * (36 / 25.4) / 28;

    static class Robot {

        final Random random;
        final double angle, gain, exponent, pivot;

        Robot(long seed) {

            //mixed: the first number of close seeds is nearly the same, so every robot had the same hood
            random = new Random(seed * 0x9E3779B97F4A7C15L);
            angle = 60 + 16 * random.nextDouble();
            gain = 0.42 + 0.11 * random.nextDouble();
            exponent = 1 + 0.07 * random.nextGaussian();
            pivot = launch(45, 0);
        }

        //launch in/s of aim (0), low (1), high (2)
        double launch(double distance, int which) {

            double x = (angle - ShotLaunchGrid.ANGLE_MIN) / ShotLaunchGrid.ANGLE_STEP;
            double y = (distance - ShotLaunchGrid.DISTANCE_MIN) / ShotLaunchGrid.DISTANCE_STEP;
            int a = (int) x, d = Math.min((int) y, ShotLaunchGrid.LAUNCH[0].length - 2);
            double u = x - a, v = y - d;
            double[][][] g = ShotLaunchGrid.LAUNCH;
            return (1 - u) * ((1 - v) * g[a][d][which] + v * g[a][d + 1][which]) + u * ((1 - v) * g[a + 1][d][which] + v * g[a + 1][d + 1][which]);
        }

        //true wheel ticks/s of a window edge
        double edge(double distance, int which) {
            return pivot / (SURFACE * gain) * Math.pow(launch(distance, which) / pivot, 1 / exponent);
        }

        int[] shoot(double distance, double wheel) {

            double low = edge(distance, 1), high = edge(distance, 2);
            int[] counts = new int[3];
            double burst = 6 * random.nextGaussian();
            for (int ball = 0; ball < 4; ball++) {
                double speed = wheel * (1 + 0.01 * random.nextGaussian()) + burst + 12 * random.nextGaussian();
                int k = speed < low ? 0 : speed > high ? 2 : 1;
                if (random.nextDouble() < 0.04) k = k == 1 ? (random.nextBoolean() ? 0 : 2) : 1;
                counts[k]++;
            }
            return counts;
        }

        //chance of the worst distance 33..66 going in with a table
        double worst(ShotTableFit fit) {

            double worst = 1;
            for (int distance = 33; distance <= 66; distance += 3) {
                double wheel = fit.velocity(distance);
                double sd = Math.hypot(0.01 * wheel, 13.4);
                double low = edge(distance, 1), high = edge(distance, 2);
                double in = 0, total = 0;
                for (double z = -3; z <= 3; z += 0.25) {
                    double p = Math.exp(-0.5 * z * z);
                    double speed = wheel + sd * z;
                    total += p;
                    if (speed >= low && speed <= high) in += p;
                }
                worst = Math.min(worst, in / total);
            }
            return worst;
        }
    }

    //the tuning rule: at each station until 3 of 4 went in and sd < 1.8%, 8 bursts at most
    static int tune(Robot robot, ShotTableFit fit) {

        int bursts = 0;
        for (double station : new double[]{45, 66, 33}) {
            int[] last = null;
            for (int b = 0; b < 8; b++) {
                if (b > 0 && fit.sd(station) < 0.018 && last[1] >= 3) break;
                double wheel = fit.next(station);
                last = robot.shoot(station, wheel);
                assertTrue(fit.add(station, wheel, last[0], last[1], last[2]));
                bursts++;
            }
        }
        return bursts;
    }

    @Test
    public void threeStationsGiveAGoodTable() {

        ShotTableFit fit = new ShotTableFit();
        int robots = 200, good = 0, bursts = 0, untuned = 0;
        for (int i = 0; i < robots; i++) {
            Robot robot = new Robot(1000 + i);
            fit.reset();
            if (robot.worst(fit) >= 0.8) untuned++;
            bursts += tune(robot, fit);
            assertFalse(fit.atEdge());
            if (robot.worst(fit) >= 0.8) good++;
        }
        System.out.println("ShotTableFit: good " + good + "/" + robots + " untuned " + untuned + " bursts " + bursts / (double) robots);
        assertTrue("good robots " + good + "/" + robots, good >= 0.85 * robots);
    }

    @Test
    public void startingTableAndReset() {

        ShotTableFit fit = new ShotTableFit();
        double first = fit.velocity(45);
        assertTrue(first > 1350 && first < 1650);
        assertTrue(fit.sd(45) > 0.05);
        assertTrue(fit.add(45, first, 4, 0, 0));
        assertTrue(fit.next(45) > first);
        fit.reset();
        assertEquals(first, fit.velocity(45), 1e-9);
    }

    @Test
    public void badBurstsChangeNothing() {

        ShotTableFit fit = new ShotTableFit();
        double first = fit.velocity(45);
        assertFalse(fit.add(20, 1500, 4, 0, 0));
        assertFalse(fit.add(45, Double.NaN, 4, 0, 0));
        assertFalse(fit.add(45, 0, 4, 0, 0));
        assertFalse(fit.add(45, 1500, 0, 0, 0));
        assertFalse(fit.add(45, 1500, -1, 4, 0));
        assertEquals(first, fit.velocity(45), 1e-9);
    }

    @Test
    public void impossibleCountsAreFlagged() {

        ShotTableFit fit = new ShotTableFit();
        for (int i = 0; i < 6; i++) {
            fit.add(45, 2600, 4, 0, 0);
        }
        assertTrue(fit.atEdge());
    }
}
