package org.athletech.sim.scenarios;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

import org.athletech.sim.utility.Csv;
import org.firstinspires.ftc.teamcode.Tuners.Load.MatchLoadMeter;
import org.junit.Test;

import java.io.File;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

public class MatchLoadMeterTest {

    static final double LOOP = 0.025;

    static double num(Map<String, String> r, String key) {
        return Double.parseDouble(r.get(key));
    }

    static MatchLoadMeter meter() {
        return new MatchLoadMeter(20000, 50, 1, 0.026, 0.04);
    }

    @Test
    public void intakeDutyAndCycleComeOutOfThePlay() {

        MatchLoadMeter m = meter();
        for (double t = 0; t < 130; t += LOOP) {
            m.t = t;
            m.intakeOn = t % 6.5 < 4.75;
            m.blockerOpen = t % 8 > 7;
            m.add();
        }
        Map<String, String> r = m.finish();
        assertEquals(4.75 / 6.5, num(r, "duty.INTAKE_DUTY"), 0.01);
        assertEquals(6.5, num(r, "duty.INTAKE_CYCLE_SECONDS"), 0.1);
        assertEquals(1 / 8.0, num(r, "duty.blocker_open_share"), 0.01);
        assertEquals(60 / 8.0, num(r, "duty.blocker_opens_per_min"), 0.5);
        assertTrue(Boolean.parseBoolean(r.get("valid")));
    }

    @Test
    public void flywheelHoldLeavesOutBallsAndSpinUp() {

        MatchLoadMeter m = meter();
        for (double t = 0; t < 90; t += LOOP) {
            m.t = t;
            m.flywheelTarget = 1500;
            boolean feeding = t % 10 >= 5 && t % 10 < 5.5;
            boolean dip = t % 10 >= 5 && t % 10 < 5.9;
            m.blockerOpen = feeding;
            m.flywheelVelocity = t < 2 ? 1500 * t / 2 - 400 : dip ? 1350 : 1515;
            m.add();
        }
        Map<String, String> r = m.finish();
        assertEquals(15, num(r, "flywheel.mean_error"), 0.5);
        assertEquals(15, num(r, "flywheel.rms_error"), 0.5);
        assertEquals(0, num(r, "flywheel.fast_pct"), 0);
        assertTrue(num(r, "flywheel.worst_slow") > -20);
        assertEquals(1500, num(r, "duty.FLYWHEEL_VELOCITY"), 1);
    }

    @Test
    public void turretHoldingAndTrackingAreScoredApart() {

        MatchLoadMeter m = meter();
        for (double t = 0; t < 100; t += LOOP) {
            boolean moving = t % 4 < 2;
            double aim = moving ? 60 * (t % 4) : 120;
            m.t = t;
            m.turretTarget = aim;
            m.turretPosition = aim - (moving ? 3 : 0.5);
            m.turretVolts = moving ? 2 : (((int) (t / LOOP)) % 2 == 0 ? 0.3 : -0.3);
            m.add();
        }
        Map<String, String> r = m.finish();
        assertEquals(0.5, num(r, "turret.hold_rms_deg"), 0.05);
        assertEquals(0, num(r, "turret.hold_off_pct"), 0);
        //the 0.1 s rate window keeps calling the aim moving for 0.1 s after it stops (error 0.5 there)
        assertEquals(Math.sqrt((2 * 9 + 0.1 * 0.25) / 2.1), num(r, "turret.track_rms_deg"), 0.02);
        assertEquals(100 * 2 / 2.1, num(r, "turret.track_off_pct"), 0.5);
        assertEquals(60, num(r, "duty.turret_rate_median"), 3);
        assertTrue(num(r, "turret.hold_flips_per_s") > 30);
    }

    @Test
    public void aTurretThatIsOffOrDeadIsNotScored() {

        MatchLoadMeter m = meter();
        for (double t = 0; t < 70; t += LOOP) {
            m.t = t;
            m.turretActive = false;
            m.turretTarget = 50 * t;
            m.turretPosition = 0;
            m.add();
        }
        Map<String, String> r = m.finish();
        assertEquals(0, num(r, "turret.track_seconds"), 0);
        assertEquals(0, num(r, "turret.hold_seconds"), 0);
    }

    @Test
    public void voltageFilterIsFittedFromTheHubReadings() {

        MatchLoadMeter m = meter();
        java.util.Random noise = new java.util.Random(3);
        for (double t = 0; t < 80; t += LOOP) {
            m.t = t;
            m.hubVolts = 12.5 - 1.5 * (0.5 + 0.5 * Math.sin(t * 0.7)) + 0.05 * noise.nextGaussian();
            m.hubReadSeconds = 0.0015;
            m.add();
        }
        Map<String, String> r = m.finish();
        assertTrue(num(r, "fit.samples") > 3000);
        assertEquals(1.5, num(r, "fit.read_ms"), 0.01);
        assertTrue(num(r, "fit.sag_v") > 1);
        assertTrue(num(r, "fit.FLYWHEEL_VOLTAGE_SAMPLE_PERIOD") > 0);
        assertTrue(num(r, "fit.FLYWHEEL_VOLTAGE_FILTER_TAU") >= 0);
    }

    @Test
    public void aShortRunIsNotUsedForDuty() {

        MatchLoadMeter m = meter();
        for (double t = 0; t < 30; t += LOOP) {
            m.t = t;
            m.intakeOn = true;
            m.add();
        }
        Map<String, String> r = m.finish();
        assertFalse(Boolean.parseBoolean(r.get("valid")));
        assertEquals("NaN", r.get("fit.FLYWHEEL_VOLTAGE_FILTER_TAU"));
        assertFalse(Boolean.parseBoolean(r.get("fit.trusted")));
    }

    @Test
    public void loopStatsAndPausesDoNotCountAsPlay() {

        MatchLoadMeter m = meter();
        double t = 0;
        for (int k = 0; k < 2000; k++) {
            t += LOOP;
            if (k == 1000) t += 30;
            m.t = t;
            m.loopMs = k % 20 == 0 ? 80 : 25;
            m.batteryVolts = 12.6 - k * 0.0005;
            m.add();
        }
        Map<String, String> r = m.finish();
        assertEquals(1999 * LOOP, num(r, "seconds"), 0.1);
        assertEquals(80, num(r, "loop.worst_ms"), 0);
        assertEquals(26, num(r, "loop.p95_ms"), 0);
        assertEquals(1.0, num(r, "battery.sag_v"), 0.01);
    }

    static final String[] MATCHES = {"20280514-234043-RedTeleOp", "20280515-000918-RedTeleOp", "20280515-001755-RedTeleOp", "20280515-005013-BlueTeleOp", "20280515-095912-BlueTeleOp", "20280515-105714-RedTeleOp", "20280515-115950-RedTeleOp", "20280515-130635-BlueTeleOp", "20280515-134314-RedTeleOp"};

    static void feed(MatchLoadMeter m, String run) throws Exception {

        File dir = new File("../logs/RobotLog/" + run);
        List<String> names = new ArrayList<>();
        for (String line : Files.readAllLines(new File(dir, "channels.tsv").toPath(), StandardCharsets.UTF_8)) {
            String[] p = line.split("	");
            if (!p[0].equals("index")) names.add(p[1] + "." + p[2]);
        }
        int n = names.size();
        String[] want = {"time.t", "intake.state", "blocker.clear", "fiarm.deployed", "flywheel.target", "flywheel.velocity", "turret.target", "turret.position", "turret.velocity", "turret.volts"};
        int[] c = new int[want.length];
        for (int k = 0; k < want.length; k++) c[k] = names.indexOf(want[k]);
        ByteBuffer data = ByteBuffer.wrap(Csv.readBytes(new File(dir, "frames.bin").toPath())).order(ByteOrder.LITTLE_ENDIAN);
        int rows = data.capacity() / (8 * n);
        for (int r = 0; r < rows; r++) {
            int at = r * n * 8;
            m.t = data.getDouble(at + 8 * c[0]);
            m.intakeOn = data.getDouble(at + 8 * c[1]) == 1;
            m.blockerOpen = data.getDouble(at + 8 * c[2]) > 0.5;
            m.fiArmDown = data.getDouble(at + 8 * c[3]) > 0.5;
            m.flywheelTarget = data.getDouble(at + 8 * c[4]);
            m.flywheelVelocity = data.getDouble(at + 8 * c[5]);
            m.turretTarget = data.getDouble(at + 8 * c[6]);
            m.turretPosition = data.getDouble(at + 8 * c[7]);
            m.turretVelocity = data.getDouble(at + 8 * c[8]);
            m.turretVolts = data.getDouble(at + 8 * c[9]);
            m.add();
        }
    }

    //independent source: tools/robot_log.py read of the same 9 runs (2317 s) in Python: intake on 0.729, blocker open 0.105,
    //aim moving 0.59 at a median 56 deg/s, flywheel target median 1468. MatchLoadConstants' duty comes from these numbers
    @Test
    public void realMatchesGiveTheDutyMatchLoadUses() throws Exception {

        MatchLoadMeter m = new MatchLoadMeter(10, 50, 1, 0.026, 0.04);
        for (String run : MATCHES) feed(m, run);
        Map<String, String> r = m.finish();
        System.out.println("real match duty: " + r);
        assertEquals(2317, num(r, "seconds"), 30);
        assertEquals(0.729, num(r, "duty.INTAKE_DUTY"), 0.02);
        assertEquals(0.105, num(r, "duty.blocker_open_share"), 0.01);
        assertEquals(0.59, num(r, "duty.turret_moving_share"), 0.03);
        assertEquals(56, num(r, "duty.turret_rate_median"), 8);
        assertEquals(1468, num(r, "duty.FLYWHEEL_VELOCITY"), 25);
    }
}
