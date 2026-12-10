package org.athletech.sim.scenarios;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

import org.firstinspires.ftc.teamcode.Tuners.Load.LoadSchedule;
import org.firstinspires.ftc.teamcode.Tuners.Load.LoadSchedule.Action;
import org.junit.Test;

public class LoadScheduleTest {

    @Test
    public void startsAtStartAndStopsOnce() {

        LoadSchedule s = new LoadSchedule();
        assertEquals(Action.NONE, s.update(true, 0));
        assertFalse(s.isRunning());
        assertEquals(Action.BEGIN, s.start(true, 1));
        assertEquals(Action.NONE, s.update(true, 2));
        assertTrue(s.isRunning());
        assertEquals(Action.END, s.stop());
        assertEquals(Action.NONE, s.stop());
        assertEquals(Action.NONE, s.update(true, 3));
        assertFalse(s.isRunning());
    }

    @Test
    public void dashboardOffPausesAndOnResumes() {

        LoadSchedule s = new LoadSchedule();
        s.start(true, 0);
        assertEquals(Action.END, s.update(false, 1));
        assertEquals(Action.NONE, s.update(false, 2));
        assertEquals(Action.BEGIN, s.update(true, 3));
        assertTrue(s.isRunning());
    }

    @Test
    public void disabledAtStartBeginsWhenEnabled() {

        LoadSchedule s = new LoadSchedule();
        assertEquals(Action.NONE, s.start(false, 0));
        assertFalse(s.isRunning());
        assertEquals(Action.BEGIN, s.update(true, 1));
    }

    @Test
    public void toggleStopsAndStarts() {

        LoadSchedule s = new LoadSchedule();
        s.start(true, 0);
        assertEquals(Action.END, s.toggle(true, 1));
        assertEquals(Action.NONE, s.update(true, 2));
        assertEquals(Action.BEGIN, s.toggle(true, 3));
    }

    @Test
    public void intakeRunsItsShareOfEachCycle() {

        LoadSchedule s = new LoadSchedule();
        assertFalse("not running: intake off", s.intakeOn(0, 0.5, 4));
        s.start(true, 10);
        int on = 0;
        for (int k = 0; k < 400; k++) if (s.intakeOn(10 + k * 0.02, 0.5, 4)) on++;
        assertEquals(200, on, 2);
        assertTrue(s.intakeOn(10.1, 0.5, 4));
        assertFalse(s.intakeOn(12.5, 0.5, 4));
        assertTrue(s.intakeOn(99, 1, 4));
        assertFalse(s.intakeOn(99, 0, 4));
    }
}
