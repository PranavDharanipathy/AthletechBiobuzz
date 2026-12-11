package org.firstinspires.ftc.teamcode.Utility;

import org.junit.Test;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

//flywheel units: a gain tuned in volts becomes motor power only through the battery (2144ebc: gains tuned as power, applied as volts)
public class VoltageCompensatorTest {

    @Test
    public void voltsBecomePowerThroughTheBattery() {

        VoltageCompensator c = new VoltageCompensator(0.02, 0, 12);
        assertEquals("nominal battery before any sample", 0.5, c.toPower(6), 1e-12);
        c.addSample(10, 0);
        assertEquals("6 V of a 10 V battery", 0.6, c.toPower(6), 1e-12);
        assertEquals("never past full power", 1, c.toPower(12), 0);
        assertEquals("never past full reverse", -1, c.toPower(-12), 0);
        assertEquals("a bad command is no power", 0, c.toPower(Double.NaN), 0);
    }

    @Test
    public void aBrownedOutReadingIsNotTrusted() {

        VoltageCompensator c = new VoltageCompensator(0.02, 0, 12);
        //4.7 V: the end of a run in MISTAKES.md M8; a hub reading that low is not a battery to scale by
        c.addSample(4.7, 0);
        assertFalse(c.hasSample());
        assertEquals(1, c.rejectedSamples());
        assertEquals("falls back to nominal", 12, c.volts(), 0);
    }

    @Test
    public void filterFollowsTheBatteryAtItsTimeConstant() {

        VoltageCompensator c = new VoltageCompensator(0.02, 0.04, 12);
        c.addSample(12, 0);
        c.addSample(11, 0.04);
        double expected = 12 - (1 - Math.exp(-1));
        assertEquals("1 time constant later: 63% of the step", expected, c.volts(), 1e-9);
        assertTrue("a sample period after the last one", c.shouldSample(0.07));
        assertFalse("not before", c.shouldSample(0.05));
    }
}
