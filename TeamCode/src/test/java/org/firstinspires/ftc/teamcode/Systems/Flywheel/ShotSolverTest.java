package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import org.junit.Test;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

//ShotSolver on the robot's own constants (the Sim's ShotSolverTest covers the physics; this keeps the class honest in TeamCode)
public class ShotSolverTest {

    @Test
    public void standingStillAimsStraightAtTheGoal() {

        ShotSolver s = new ShotSolver(new FlywheelVelocityModel());
        double d = s.equivalentDistance(40, 30, 0, 0);
        assertEquals("distance to the goal", 50, d, 1e-9);
        assertEquals("heading at the goal", Math.atan2(30, 40), s.heading, 1e-12);
        assertTrue(s.converged);
        assertEquals(40, s.aimX, 1e-9);
        assertEquals(30, s.aimY, 1e-9);
    }

    @Test
    public void noFittedWheelModelGivesNoMissEstimate() {

        ShotSolver s = new ShotSolver(new FlywheelVelocityModel());
        assertTrue("no data, no claim", Double.isNaN(s.missInches(40, 30, 0, 0, 1500, 12)));
    }
}
