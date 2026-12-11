package org.athletech.sim.scenarios;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

import org.firstinspires.ftc.teamcode.Tuners.Load.AimProfile;
import org.firstinspires.ftc.teamcode.Tuners.Load.MatchLoadMeter;
import org.junit.Test;

import java.util.Map;

public class AimProfileTest {

    //the load's aim against the 2028-05-15 match TeleOps (9 runs, 2317 s), both measured by MatchLoadMeter
    static final double LOOP = 0.0285;

    static AimProfile profile() {
        return new AimProfile(1);
    }

    static void step(AimProfile a, double t) {
        a.update(t, 0, 170, 0.32, 0.32, 72, 1.2, 360);
    }

    @Test
    public void measuredLikeAMatchLogItLooksLikeTheMatch() throws Exception {

        MatchLoadMeter real = new MatchLoadMeter(10, 50, 1, 0.02, 0.04);
        for (String run : MatchLoadMeterTest.MATCHES) MatchLoadMeterTest.feed(real, run);
        Map<String, String> want = real.finish();
        for (long seed = 1; seed <= 3; seed++) {
            AimProfile a = new AimProfile(seed);
            MatchLoadMeter m = new MatchLoadMeter(10, 50, 1, 0.02, 0.04);
            for (double t = 0; t < 1800; t += LOOP) {
                step(a, t);
                m.t = t;
                m.turretTarget = a.angle();
                m.turretPosition = a.angle();
                m.add();
            }
            Map<String, String> r = m.finish();
            close(want, r, "duty.turret_moving_share", 0.04);
            close(want, r, "duty.turret_rate_median", 8);
            close(want, r, "duty.turret_rate_sigma", 0.2);
            close(want, r, "duty.turret_move_seconds", 0.1);
            close(want, r, "duty.turret_still_seconds", 0.08);
        }
    }

    static void close(Map<String, String> want, Map<String, String> got, String key, double tolerance) {
        assertEquals(key, Double.parseDouble(want.get(key)), Double.parseDouble(got.get(key)), tolerance);
    }

    @Test
    public void staysInsideItsSpanAndUnderItsTopRate() {

        AimProfile a = profile();
        boolean moved = false;
        for (double t = 0; t < 1800; t += LOOP) {
            step(a, t);
            assertTrue(Math.abs(a.angle()) <= 170 + 1e-9);
            assertTrue(Math.abs(a.rate()) <= 360 + 1e-9);
            moved |= a.isMoving();
        }
        assertTrue(moved);
    }

    @Test
    public void sameSeedSameTraceAndResetReplays() {

        AimProfile a = profile(), b = profile();
        double[] first = new double[2000];
        for (int k = 0; k < 2000; k++) {
            step(a, k * LOOP);
            step(b, k * LOOP);
            assertEquals(a.angle(), b.angle(), 0);
            first[k] = a.angle();
        }
        a.reset(1000, 0);
        for (int k = 0; k < 2000; k++) {
            step(a, 1000 + k * LOOP);
            assertEquals(first[k], a.angle(), 1e-6);
        }
    }

    @Test
    public void noMoveTimeOrNoSpanHoldsTheCenter() {

        AimProfile a = profile();
        for (double t = 0; t < 60; t += LOOP) {
            a.update(t, 12, 170, 0, 0.32, 56, 1.2, 360);
            assertEquals(12, a.angle(), 0);
            assertFalse(a.isMoving());
        }
        AimProfile b = profile();
        for (double t = 0; t < 60; t += LOOP) {
            b.update(t, -30, 0, 0.5, 0.32, 56, 1.2, 360);
            assertEquals(-30, b.angle(), 0);
            assertEquals(0, b.rate(), 0);
        }
    }

    @Test
    public void aLongGapIsCaughtUpWithoutLeavingTheSpan() {

        AimProfile a = profile();
        step(a, 0);
        step(a, 600);
        assertTrue(Math.abs(a.angle()) <= 170 + 1e-9);
    }
}
