package org.athletech.sim.scenarios;

import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

import org.firstinspires.ftc.teamcode.Systems.Intake.IntakeEncoderCheck;
import org.junit.Test;

public class IntakeEncoderCheckTest {

    @Test
    public void readsZeroWhilePushedFullIsDead() {

        IntakeEncoderCheck c = new IntakeEncoderCheck(0.4, 0.5);
        boolean dead = false;
        for (double t = 0; t < 0.45; t += 0.04) dead = c.update(t, 1.0, 0);
        assertFalse("dead before 0.5 s", dead);
        for (double t = 0.45; t < 0.6; t += 0.04) dead = c.update(t, 1.0, 0);
        assertTrue("2028-06-10: leftintake read 0 at power 1", dead);
        assertTrue("latches", c.update(1.0, 1.0, 2300));
    }

    @Test
    public void countingOrIdleIsNotDead() {

        IntakeEncoderCheck c = new IntakeEncoderCheck(0.4, 0.5);
        for (double t = 0; t < 5; t += 0.04) assertFalse(c.update(t, 1.0, 2100 + 50 * Math.sin(t)));
        for (double t = 5; t < 10; t += 0.04) assertFalse("stopped, not pushed", c.update(t, 0.1, 0));
        for (double t = 10; t < 15; t += 0.04) assertFalse("short stalls reset", c.update(t, 1.0, ((int) (t / 0.04)) % 10 == 0 ? 300 : 0));
    }
}
