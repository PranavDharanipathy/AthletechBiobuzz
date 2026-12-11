package org.firstinspires.ftc.teamcode.Systems.Turret;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.junit.Test;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

//TurretSafety on the robot's own constants: a jam read through a flickering encoder is cut (MISTAKES.md M1), the hard limit holds
public class TurretSafetyTest {

    private static final double DT = 0.02;

    @Test
    public void jamWithAFlickeringEncoderIsCutOff() {

        TurretSafety s = new TurretSafety();
        double t = 0, position = 0, jamAt = Double.NaN, out = 0;
        //drives freely until awake and counted, then jams at 5.7 V while the encoder flickers +-1 count (2028-06-10 WIPTest)
        for (; t < TurretConstants.TURRET_SERVO_WAKE_SECONDS + 0.5; t += DT) {
            position -= 4;
            s.apply(t, 5.7, position, 0);
        }
        assertTrue("turned enough to count", s.counted);
        assertFalse("not cut while moving", s.frozen);
        double jam = position;
        for (int k = 0; t < TurretConstants.TURRET_SERVO_WAKE_SECONDS + 2.5; t += DT, k++) {
            out = s.apply(t, 5.7, jam + (k % 2), 0);
            if (s.frozen && jamAt != jamAt) jamAt = t; //exact ok: NaN test
        }
        assertTrue("cut off while jammed", s.frozen);
        double cutAfter = jamAt - (TurretConstants.TURRET_SERVO_WAKE_SECONDS + 0.5);
        assertTrue("cut within 0.5 s of the jam, took " + cutAfter, cutAfter <= 0.5);
        assertEquals("no volts once cut", 0, out, 0);
    }

    @Test
    public void pushPastTheHardLimitGetsNoVolts() {

        double tpd = ShooterConstants.TURRET_TICKS_PER_DEGREE, dir = ShooterConstants.TURRET_AIM_DIRECTION;
        double past = ShooterConstants.MAX_TURRET_POSITION_IN_DEGREES + TurretConstants.TURRET_HARD_LIMIT_MARGIN_DEGREES + 5;
        double position = past * tpd / dir;
        TurretSafety outward = new TurretSafety();
        assertEquals("outward past the limit", 0, outward.apply(0, 3 * dir, position, 0), 0);
        TurretSafety inward = new TurretSafety();
        assertTrue("inward past the limit still moves", Math.abs(inward.apply(0, -3 * dir, position, 0)) > 0);
    }
}
