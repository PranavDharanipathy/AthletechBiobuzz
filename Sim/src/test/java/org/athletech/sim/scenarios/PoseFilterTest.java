package org.athletech.sim.scenarios;

import org.athletech.sim.utility.Csv;
import org.firstinspires.ftc.teamcode.Utility.PoseFilter;
import org.junit.Test;

import java.io.File;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.List;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

public class PoseFilterTest {

    private static void drive(PoseFilter f, double[] raw, double[] t, double forward, double left, double turn, double seconds) {

        double dt = 0.03;
        for (int i = 0; i < Math.round(seconds / dt); i++) {
            double c = Math.cos(raw[2] + turn * dt / 2), s = Math.sin(raw[2] + turn * dt / 2);
            raw[0] += (c * forward - s * left) * dt;
            raw[1] += (s * forward + c * left) * dt;
            raw[2] += turn * dt;
            t[0] += dt;
            f.update(raw[0], raw[1], raw[2], Math.cos(raw[2]) * forward - Math.sin(raw[2]) * left, Math.sin(raw[2]) * forward + Math.cos(raw[2]) * left, turn, t[0]);
        }
    }

    //no skew, no glitches: what goes in comes out
    @Test
    public void cleanReadsPassThrough() {

        PoseFilter f = new PoseFilter(0, 0);
        double[] raw = {0, 0, 0}, t = {0};
        f.update(0, 0, 0, 0, 0, 0, 0);
        drive(f, raw, t, 40, 10, 2, 3);
        assertEquals(raw[0], f.x(), 0.01);
        assertEquals(raw[1], f.y(), 0.01);
        assertEquals(raw[2], f.heading(), 1e-9);
        assertEquals(0, f.glitches());
    }

    //the measured pod skew: 100 in forward really went 1.8 in left, whichever way the robot faces
    @Test
    public void podSkewIsTakenOut() {

        for (double h = -3; h <= 3; h += 0.5) {
            PoseFilter f = new PoseFilter(0.018, 0.027);
            double[] raw = {20, 30, h}, t = {0};
            f.update(20, 30, h, 0, 0, 0, 0);
            drive(f, raw, t, 50, 0, 0, 1.98);
            double dx = f.x() - 20, dy = f.y() - 30;
            assertEquals(99, Math.cos(h) * dx + Math.sin(h) * dy, 1e-6);
            assertEquals(99 * 0.018, -Math.sin(h) * dx + Math.cos(h) * dy, 1e-6);
        }
    }

    //one axis or all of them read exactly 0 for a loop or two (I2C): held, and what it drove meanwhile isn't lost
    @Test
    public void zeroReadsAreHeld() {

        PoseFilter f = new PoseFilter(0, 0);
        double[] raw = {0, 0, 0}, t = {0};
        f.update(0, 0, 0, 0, 0, 0, 0);
        drive(f, raw, t, 40, 0, 0.5, 2);
        double x = f.x(), y = f.y();
        f.update(0, 0, 0, 0, 0, 0, t[0] + 0.03);
        assertTrue(f.isBad());
        assertEquals(x, f.x(), 1e-9);
        f.update(raw[0], 0, raw[2], 40, 0, 0.5, t[0] + 0.06);
        assertEquals(y, f.y(), 1e-9);
        t[0] += 0.09;
        drive(f, raw, t, 40, 0, 0.5, 1);
        assertFalse(f.isBad());
        assertFalse(f.isLost());
        assertEquals(raw[0], f.x(), 0.02);
        assertEquals(raw[1], f.y(), 0.02);
    }

    //the Pinpoint rebooted: it counts from 0 again. The pose carries on from where it was and says it's only approximate
    @Test
    public void aRebootedPinpointCarriesOn() {

        PoseFilter f = new PoseFilter(0, 0);
        double[] raw = {0, 0, 0}, t = {0};
        f.update(0, 0, 0, 0, 0, 0, 0);
        drive(f, raw, t, 40, 0, 0, 2);
        double x = f.x();
        double[] again = {0.4, 0.1, 0.01};
        drive(f, again, t, 10, 0, 0, 1);
        assertTrue(f.isLost());
        assertEquals(1, f.rebases());
        assertTrue("it moves on from the last good pose: " + x + " -> " + f.x(), f.x() > x && f.x() < x + 12);
        f.found();
        assertFalse(f.isLost());
    }

    //dead (all zeros forever) never becomes a pose
    @Test
    public void aDeadPinpointIsNeverBelieved() {

        PoseFilter f = new PoseFilter(0, 0);
        double[] raw = {0, 0, 0}, t = {0};
        f.update(0, 0, 0, 0, 0, 0, 0);
        drive(f, raw, t, 40, 0, 0.3, 2);
        double x = f.x();
        for (int i = 0; i < 300; i++) f.update(0, 0, 0, 0, 0, 0, t[0] += 0.03);
        assertTrue(f.isBad());
        assertEquals(x, f.x(), 1e-9);
        assertEquals(0, f.vx(), 1e-9);
        assertTrue(f.badSeconds(t[0]) > 8);
    }

    //the robot's own logs: every one of these had zeroed or jumped reads that went straight into the aim
    @Test
    public void loggedGlitchesNeverReachThePose() throws Exception {

        String[] runs = {"20280612-025052", "20280611-230041", "20280611-233921", "20280612-003103", "20280612-094156", "20280612-010729"};
        int seen = 0, held = 0;
        for (String run : runs) {
            File dir = find(run);
            if (dir == null) continue;
            seen++;
            held += replay(dir);
        }
        assertTrue("logs must be in the repo", seen >= 4);
        assertTrue("the logged glitches must be caught: " + held, held >= 4);
    }

    private static File find(String run) {

        File[] dirs = new File("../logs/RobotLog").listFiles();
        if (dirs != null) for (File d : dirs) if (d.getName().startsWith(run)) return d;
        return null;
    }

    private static int replay(File dir) throws Exception {

        List<String> names = new ArrayList<>();
        for (String line : Files.readAllLines(new File(dir, "channels.tsv").toPath(), StandardCharsets.UTF_8)) {
            String[] p = line.split("\t");
            if (!p[0].equals("index")) names.add(p[1] + "." + p[2]);
        }
        int n = names.size();
        int[] at = {names.indexOf("time.t"), names.indexOf("pose.x"), names.indexOf("pose.y"), names.indexOf("pose.heading"), names.indexOf("pose.vx"), names.indexOf("pose.vy"), names.indexOf("pose.omega")};
        ByteBuffer data = ByteBuffer.wrap(Csv.readBytes(new File(dir, "frames.bin").toPath())).order(ByteOrder.LITTLE_ENDIAN);
        int rows = data.capacity() / (8 * n);
        PoseFilter f = new PoseFilter(0, 0);
        double lastX = 0, lastY = 0, lastT = 0, worst = 0;
        for (int r = 0; r < rows; r++) {
            double[] v = new double[7];
            for (int k = 0; k < 7; k++) v[k] = data.getDouble(8 * (r * n + at[k]));
            f.update(v[1], v[2], Math.toRadians(v[3]), v[4], v[5], Math.toRadians(v[6]), v[0]);
            //real steps run up to 6.3 in over 100 in/s x dt (the read's own timing jitter, seen on clean driving); glitches are 40+ in
            if (r > 0) worst = Math.max(worst, Math.hypot(f.x() - lastX, f.y() - lastY) - 100 * (v[0] - lastT));
            lastX = f.x();
            lastY = f.y();
            lastT = v[0];
        }
        System.out.println("POSE FILTER " + dir.getName() + ": " + f.glitches() + " glitches, " + f.rebases() + " restarts, worst step over 100 in/s " + worst);
        assertTrue(dir.getName() + " let a jump through: " + worst + " in", worst < 7);
        assertTrue(dir.getName() + ": clean driving mustn't be thrown away, " + f.glitches(), f.glitches() <= 8);
        return f.glitches();
    }
}
