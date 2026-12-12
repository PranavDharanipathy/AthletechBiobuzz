package org.athletech.sim.scenarios;

import org.firstinspires.ftc.teamcode.Utility.PoseOffset;
import org.junit.Test;

import static org.junit.Assert.assertEquals;

public class PoseOffsetTest {

    //06-12 12:44 TeleOp: raw Pinpoint at (-118.3, 22.7, 176.2 deg), relocalized to the blue GARDEN (134.9, 134.5, 90)
    @Test
    public void relocalizationLandsExactlyAndMotionCarriesOn() {

        PoseOffset o = new PoseOffset();
        double rx = -118.3, ry = 22.7, rh = Math.toRadians(176.2);
        o.set(rx, ry, rh, 134.9, 134.5, Math.toRadians(90));
        assertEquals(134.9, o.x(rx, ry), 1e-9);
        assertEquals(134.5, o.y(rx, ry), 1e-9);
        assertEquals(90, Math.toDegrees(o.heading(rh)), 1e-9);
        //the robot drives 10 in straight forward in its own frame: raw moves along raw heading 176.2, field along 90
        double nx = rx + 10 * Math.cos(rh), ny = ry + 10 * Math.sin(rh);
        assertEquals(134.9, o.x(nx, ny), 1e-9);
        assertEquals(144.5, o.y(nx, ny), 1e-9);
        //velocity forward at 20 in/s in raw becomes +y in the field
        double vx = 20 * Math.cos(rh), vy = 20 * Math.sin(rh);
        assertEquals(0, o.vx(vx, vy), 1e-9);
        assertEquals(20, o.vy(vx, vy), 1e-9);
    }

    @Test
    public void secondRelocalizationReplacesTheFirst() {

        PoseOffset o = new PoseOffset();
        o.set(5, 5, 0, 100, 100, 1);
        double rx = 37, ry = -12, rh = 2.5;
        o.set(rx, ry, rh, 20, 30, -0.4);
        assertEquals(20, o.x(rx, ry), 1e-9);
        assertEquals(30, o.y(rx, ry), 1e-9);
        assertEquals(-0.4, o.heading(rh), 1e-9);
        o.clear();
        assertEquals(rx, o.x(rx, ry), 1e-12);
        assertEquals(ry, o.y(rx, ry), 1e-12);
    }
}
