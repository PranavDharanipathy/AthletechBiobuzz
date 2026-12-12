package org.athletech.sim.scenarios;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelVelocityModel;
import org.junit.Test;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

public class FlywheelVelocityModelTest {

    static final java.util.List<Double> D = java.util.Arrays.asList(51.71503320693509, 56.29514009214838, 60.899456934836486, 68.99167060900542, 74.57368259902958, 80.60268703640344, 91.2495467341891, 100.4429764662134);
    static final java.util.List<Double> V = java.util.Arrays.asList(1300.0, 1330.0, 1380.0, 1440.0, 1455.0, 1485.0, 1590.0, 1665.0);

    //numpy.polyfit reference values
    @Test
    public void fitsTheTunedPointsLikeNumpy() {

        List<Double> d = D, v = V;
        FlywheelVelocityModel line = new FlywheelVelocityModel();
        line.fit(d, v, 1);
        for (double x : new double[] {55, 75, 95}) assertEquals(7.256031 * x + 925.236135, line.evaluate(x), 1e-3);
        assertEquals(12.6, line.rms(), 0.1);
        FlywheelVelocityModel quad = new FlywheelVelocityModel();
        quad.fit(d, v, 2);
        for (double x : new double[] {55, 75, 95}) assertEquals(0.020858 * x * x + 4.099799 * x + 1039.175660, quad.evaluate(x), 0.05);
    }

    @Test
    public void holdsPastTheExtrapolationMargin() {

        List<Double> d = D, v = V;
        FlywheelVelocityModel m = new FlywheelVelocityModel();
        double top = m.velocity(d, v, 1, 12, d.get(d.size() - 1) + 12);
        assertEquals(top, m.velocity(d, v, 1, 12, 300), 1e-9);
        double bottom = m.velocity(d, v, 1, 12, d.get(0) - 12);
        assertEquals(bottom, m.velocity(d, v, 1, 12, 0), 1e-9);
        assertTrue(bottom < v.get(0) && top > v.get(v.size() - 1));
    }

    @Test
    public void refitsOnlyWhenThePointsChange() {

        List<Double> d = new ArrayList<>(Arrays.asList(50.0, 100.0)), v = new ArrayList<>(Arrays.asList(1300.0, 1700.0));
        FlywheelVelocityModel m = new FlywheelVelocityModel();
        assertEquals(1500, m.velocity(d, v, 1, 12, 75), 1e-9);
        for (int k = 0; k < 100; k++) m.velocity(d, v, 1, 12, 60 + k * 0.1);
        assertEquals(1, m.fits);
        v.set(1, 1800.0);
        assertEquals(1550, m.velocity(d, v, 1, 12, 75), 1e-9);
        assertEquals(2, m.fits);
    }

    //a sudoxE-shaped table (the 68 deg variant): dips at ~43 in; roots and dip from numpy.polyfit(D, V, 3)
    static final List<Double> UD = Arrays.asList(33.0, 36.0, 39.0, 42.0, 45.0, 48.0, 51.0, 54.0, 57.0, 60.0, 63.0, 66.0, 69.0, 72.0);
    static final List<Double> UV = Arrays.asList(1507.0, 1475.0, 1461.0, 1458.0, 1461.0, 1470.0, 1481.0, 1495.0, 1511.0, 1527.0, 1545.0, 1563.0, 1582.0, 1601.0);

    @Test
    public void aSpeedOnBothSidesOfTheDipPicksTheShotsSide() {

        FlywheelVelocityModel m = new FlywheelVelocityModel();
        m.velocity(UD, UV, 3, 2.5, 50);
        assertEquals(36.767, m.distanceFor(1475, 2.5, 36), 0.01);
        assertEquals(50.285, m.distanceFor(1475, 2.5, 50), 0.01);
        assertEquals(34.399, m.distanceFor(1490, 2.5, 31), 0.01);
        assertEquals(53.512, m.distanceFor(1490, 2.5, 70), 0.01);
        //a ball a little under the dip lands about at the dip, far under it can't reach the aim height anywhere
        assertEquals(43.1, m.distanceFor(1459.36 - 15, 2.5, 44), 0.6);
        assertTrue(Double.isNaN(m.distanceFor(1459.36 - 60, 2.5, 44)));
        assertTrue(Double.isNaN(m.distanceFor(1700, 2.5, 50)));
    }

    @Test
    public void aRisingTableLooksUpTheSameWithOrWithoutTheHint() {

        FlywheelVelocityModel m = new FlywheelVelocityModel();
        m.velocity(D, V, 1, 12, 70);
        for (double v = 1200; v <= 1800; v += 7) {
            for (double near : new double[] {40, 70, 110}) {
                double plain = m.distanceFor(v, 12), hinted = m.distanceFor(v, 12, near);
                if (Double.isNaN(plain)) assertTrue(v + " " + near, Double.isNaN(hinted));
                else assertEquals(v + " " + near, plain, hinted, 1e-9);
            }
        }
    }

    @Test
    public void degradesSafely() {

        FlywheelVelocityModel m = new FlywheelVelocityModel();
        assertEquals(1400, m.velocity(Arrays.asList(70.0), Arrays.asList(1400.0), 2, 12, 90), 1e-9);
        assertEquals(0, m.degree());
        assertTrue(Double.isNaN(m.velocity(new ArrayList<Double>(), new ArrayList<Double>(), 1, 12, 70)));
        assertEquals(1500, m.velocity(Arrays.asList(50.0, Double.NaN, 100.0), Arrays.asList(1300.0, 1450.0, 1700.0), 1, 12, 75), 1e-9);
    }
}
