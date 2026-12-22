package org.athletech.sim.scenarios;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Systems.Drivetrain.DriveController;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FeedGate;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretRoute;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretSafety;
import org.junit.Test;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

//LM3 (2026-12-12) audit: one test per logic bug found
public class MatchFixesTest {

    //an aim resting 3 deg past the end sat clamped there "on target": it must swing to the same way round, once
    @Test
    public void anAimParkedPastAnEndSwings() {

        for (double past = 0.6; past < 30; past += 0.7) {
            TurretRoute route = new TurretRoute();
            double turret = 195, target = 0, t = 0;
            int swings = 0;
            double last = Double.NaN;
            for (int i = 0; i < 300; i++) {
                double aim = i < 20 ? 195 : 200 + past;
                target = route.update(aim > 180 ? aim - 360 : aim, 0, turret, -165, 200, 5, t);
                double to = Math.max(-165, Math.min(200, target));
                if (last == last && Math.abs(to - last) > 90) swings++;
                last = to;
                turret += Math.max(-9, Math.min(9, to - turret));
                t += 0.03;
            }
            assertEquals("past " + past, 1, swings);
            assertEquals("past " + past, 200 + past - 360, turret, 0.01);
        }
    }

    //a wheel that never gets into the window: the gate lets one ball go after maxHold instead of eating the trigger press
    @Test
    public void theFeedGateNeverHoldsForever() {

        FeedGate g = new FeedGate();
        g.maxHold = 0.8;
        double first = Double.NaN;
        for (double t = 0; t < 3; t += 0.03) {
            boolean open = g.update(t, true, 1500, (s, hits, balls) -> 1350, Double.NaN, 0.34, 0.15, 40, 40);
            if (open && first != first) first = t;
        }
        assertEquals(0.8, first, 0.07);
        assertTrue(g.forced >= 1);
        FeedGate judged = new FeedGate();
        for (double t = 0; t < 3; t += 0.03) assertFalse(judged.update(t, true, 1500, (s, hits, balls) -> 1350, Double.NaN, 0.34, 0.15, 40, 40));
    }

    //full sticks: no wheel past full power
    @Test
    public void wheelsNeverPassFullPower() {

        for (double f = -1; f <= 1; f += 0.25) for (double l = -1; l <= 1; l += 0.25) for (double w = -1; w <= 1; w += 0.25) {
            double d = DriveController.divisor(f, l, w);
            assertTrue(d >= 1);
            assertTrue((Math.abs(f) + Math.abs(l) + Math.abs(w)) / d <= 1 + 1e-9);
        }
        assertEquals(1, DriveController.divisor(0.3, 0.2, 0.1), 0);
    }

    //a turret learned to be 0.5 V stickier, pushed 0.7 V over the constant: not a jam. A real jam is still cut
    @Test
    public void aStickierTurretIsNotCutAsJammed() {

        TurretSafety s = new TurretSafety();
        s.learnedFriction = 0.5;
        assertFalse(cut(s, 0.7, 1));
        assertTrue(cut(new TurretSafety(), 0.7, 1));
        s = new TurretSafety();
        s.learnedFriction = 0.5;
        assertTrue(cut(s, 2, 0.4));
    }

    private static boolean cut(TurretSafety s, double over, double seconds) {

        for (int i = 0; i < 200; i++) s.apply(i * 0.03, i > 60 ? 2 : 0, i * 20, 0);
        double at = 200 * 0.03;
        for (double t = 0; t < seconds; t += 0.03) s.apply(at + t, TurretConstants.TURRET_BREAKAWAY_FRICTION + over, 4000, 0);
        return s.frozen;
    }

    //the pulses must end before the cutoff calls them a jam
    @Test
    public void pulsesAreShorterThanTheCutoff() {

        double hardest = TurretConstants.TURRET_PULSE_OVER_BREAKAWAY_VOLTS * TurretConstants.TURRET_PULSE_MAX_SCALE;
        assertTrue("only the slow cutoff may count them: " + hardest, hardest < TurretConstants.TURRET_FROZEN_ENCODER_FAST_OVER_BREAKAWAY_VOLTS);
        assertTrue("plus a slow loop", TurretConstants.TURRET_PULSE_LONGEST_SECONDS + 0.05 < TurretConstants.TURRET_FROZEN_ENCODER_SECONDS);
    }

    @Test
    public void turretScaleIsTheGearsWhenTheCalibrationAgrees() {
        assertEquals(4000 * 4 / 360.0, ShooterConstants.TURRET_TICKS_PER_DEGREE, 0.02 * 44.44);
    }
}
