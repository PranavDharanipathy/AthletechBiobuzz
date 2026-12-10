package org.athletech.sim.scenarios;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.BurstEvidence;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelAgentEngine.Review;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelDiagnosis;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelDiagnosis.Hypothesis;
import org.junit.Test;

import java.util.HashMap;
import java.util.List;
import java.util.Map;

public class FlywheelDiagnosisTest {

    static Map<String, Double> knobs() {

        Map<String, Double> m = new HashMap<>();
        m.put("kp_far", 0.0686);
        m.put("kp_close", 0.072);
        m.put("ki_close", 0.002);
        m.put("kd", 0.0003);
        m.put("kv", 0.00475);
        m.put("max_p", 8.0);
        m.put("p_switch", 110.0);
        m.put("i_switch", 110.0);
        m.put("ki_smash", 0.05);
        m.put("pre_kick", 0.0);
        m.put("burst_push", 0.0);
        m.put("burst_lift", 0.0);
        m.put("spin_settle", 0.25);
        m.put("offset", 0.0);
        return m;
    }

    static BurstEvidence burst(double... errors) {

        BurstEvidence e = new BurstEvidence();
        e.reset();
        for (int k = 0; k < errors.length; k++) e.ball(k, errors[k]);
        e.fireSeconds = 1;
        e.dipSeconds = 1;
        e.iOpen = 0;
        return e;
    }

    static List<Hypothesis> diagnose(Review r, BurstEvidence e) {

        Map<String, Double> m = knobs();
        List<Hypothesis> h = FlywheelDiagnosis.diagnose(r, e, 25, m::get);
        for (Hypothesis x : h) System.out.printf("  %-8s %-20s %.2f %s | %s%n", r, x.id, x.strength, x.change(), x.why);
        return h;
    }

    static boolean has(List<Hypothesis> h, String id) {

        for (Hypothesis x : h) if (x.id.equals(id)) return true;
        return false;
    }

    //burst 35 of the first sudoxE run (2028-06-10 01:10): 4 loaded, 2 seen, motor maxed through the dip
    @Test
    public void realSudoxEBurstIsOutOfPowerNotOnSpeed() {

        BurstEvidence e = burst(10, -112);
        e.expected = 4;
        e.sagDepth = -189;
        e.dipSeconds = 0.6;
        e.dipArea = 40;
        e.saturatedSeconds = 0.57;
        e.volts = 12.4;
        for (Review r : new Review[] {Review.TOO_LOW, Review.LAST_BALL_TOO_LOW}) {
            List<Hypothesis> h = diagnose(r, e);
            Hypothesis applied = null;
            for (Hypothesis x : h) if (x.actionable()) {
                applied = x;
                break;
            }
            assertEquals("what the engine applies", "target_up_for_sag", applied.id);
            assertTrue(has(h, "out_of_power"));
            assertTrue("2 of 4 balls seen: never 'on speed'", !has(h, "target_low") && !has(h, "last_on_speed"));
        }
    }

    @Test
    public void deepSagPastPSwitchBlamesTheWeakerFarGain() {

        BurstEvidence e = burst(-5, -30, -60, -90);
        e.sagDepth = -160;
        e.farSeconds = 0.45;
        List<Hypothesis> h = diagnose(Review.LAST_BALL_TOO_LOW, e);
        assertEquals("weak_far_gain", h.get(0).id);
        assertTrue(has(h, "p_switch_low"));
    }

    @Test
    public void clampedPushBlamesMaxP() {

        BurstEvidence e = burst(-5, -25, -40, -55);
        e.sagDepth = -80;
        e.clampSeconds = 0.6;
        List<Hypothesis> h = diagnose(Review.LAST_BALL_TOO_LOW, e);
        assertEquals("p_clamped", h.get(0).id);
    }

    @Test
    public void fullPowerIsCalledAHardwareLimit() {

        BurstEvidence e = burst(-40, -50, -60, -70);
        e.sagDepth = -90;
        e.saturatedSeconds = 0.7;
        e.volts = 11.2;
        List<Hypothesis> h = diagnose(Review.TOO_LOW, e);
        assertEquals("out_of_power", h.get(0).id);
        assertTrue(!h.get(0).actionable());
    }

    @Test
    public void steadyBiasLowBlamesFeedforwardAndIntegral() {

        BurstEvidence e = burst(-30, -32, -35, -33);
        e.preBias = -28;
        e.iPeak = 0.02;
        List<Hypothesis> h = diagnose(Review.TOO_LOW, e);
        assertTrue(has(h, "kv_low"));
        assertTrue(has(h, "integral_weak"));
        assertTrue(h.get(0).id.equals("kv_low") || h.get(0).id.equals("integral_weak"));
    }

    @Test
    public void onSpeedButHighIsTheTarget() {

        List<Hypothesis> h = diagnose(Review.TOO_HIGH, burst(4, -3, 2, 1));
        assertEquals("target_high", h.get(0).id);
        assertEquals(1, h.size());
    }

    @Test
    public void firstBallHighOnSpeedIsExplainedOrTradedForLaterRoom() {

        List<Hypothesis> noRoom = diagnose(Review.FIRST_BALL_TOO_HIGH, burst(5, -10, -12, -9));
        assertEquals("first_on_speed", noRoom.get(0).id);
        assertTrue(!noRoom.get(0).actionable());
        assertTrue(noRoom.get(0).why.contains("can't aim the first ball alone"));
        List<Hypothesis> room = diagnose(Review.FIRST_BALL_TOO_HIGH, burst(4, 14, 12, 16));
        assertEquals("first_on_speed_room", room.get(0).id);
        assertEquals("offset", room.get(0).knobs[0]);
    }

    @Test
    public void hotFirstBallFromSpinOvershoot() {

        BurstEvidence e = burst(45, 5, 0, -4);
        e.openError = 40;
        e.spinOver = 60;
        List<Hypothesis> h = diagnose(Review.FIRST_BALL_TOO_HIGH, e);
        assertEquals("spin_overshoot", h.get(0).id);
        assertTrue(has(h, "fire_too_soon"));
    }

    @Test
    public void huntingWheelGetsDampedAndSteadyWheelIsNotBlamed() {

        BurstEvidence e = burst(30, -25, 28, -30);
        e.settleFlips = 4;
        e.settleOver = 30;
        List<Hypothesis> h = diagnose(Review.EVERYTHING_INACCURATE, e);
        assertEquals("hunting", h.get(0).id);
        List<Hypothesis> steady = diagnose(Review.EVERYTHING_INACCURATE, burst(3, -2, 4, 0));
        assertEquals("not_flywheel", steady.get(0).id);
        assertTrue(!steady.get(0).actionable());
    }
}
