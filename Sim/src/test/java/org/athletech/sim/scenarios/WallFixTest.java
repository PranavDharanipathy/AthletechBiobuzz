package org.athletech.sim.scenarios;

import org.firstinspires.ftc.teamcode.Utility.WallFix;
import org.junit.Test;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

//field 144 in the code's frame, walls 1.42 in, the CAD robot: 8.11 front, 7.62 back, 7.65 sides
public class WallFixTest {

    private static final double TILT = Math.toRadians(15), UP = Math.PI / 2;

    private static WallFix walls() {
        return new WallFix(144, 1.42, 8.11, 7.62, 7.65);
    }

    @Test
    public void insideTheFieldNothingMoves() {

        for (double h = -4; h < 4; h += 0.1) {
            assertEquals(0, walls().shiftX(72, h), 0);
            assertEquals(0, walls().shiftY(72, h), 0);
        }
    }

    //LM3: the pose went 4-5 in through the walls
    @Test
    public void aPoseThroughAWallComesBackIn() {

        assertEquals(4, walls().shiftX(1.42 + 7.62 - 4, 0), 1e-9);
        assertEquals(-5, walls().shiftX(144 - 1.42 - 8.11 + 5, 0), 1e-9);
        assertEquals(-5, walls().shiftY(144 - 1.42 - 8.11 + 5, UP), 1e-9);
    }

    @Test
    public void flatOnAWallFixesHeadingAndThatAxisOnly() {

        WallFix w = walls();
        assertTrue(w.snap(60, 131, UP + Math.toRadians(4), TILT, 9));
        assertEquals(60, w.x, 1e-9);
        assertEquals(144 - 1.42 - 8.11, w.y, 1e-9);
        assertEquals(UP, w.heading, 1e-9);
        //backed into the left wall
        assertTrue(w.snap(12, 60, Math.toRadians(-3), TILT, 9));
        assertEquals(1.42 + 7.62, w.x, 1e-9);
        assertEquals(60, w.y, 1e-9);
        assertEquals(0, w.heading, 1e-9);
    }

    //whole turns are kept: the pose's heading must not jump by 360
    @Test
    public void headingKeepsItsTurns() {

        WallFix w = walls();
        assertTrue(w.snap(60, 131, UP + 4 * Math.PI + 0.05, TILT, 9));
        assertEquals(UP + 4 * Math.PI, w.heading, 1e-9);
    }

    @Test
    public void refusesWhatItCantTell() {

        WallFix w = walls();
        assertFalse("mid field", w.snap(72, 72, 0, TILT, 9));
        assertFalse("tilted", w.snap(60, 131, UP + Math.toRadians(25), TILT, 9));
        assertFalse("corner: either wall", w.snap(10, 133, UP, TILT, 9));
    }
}
