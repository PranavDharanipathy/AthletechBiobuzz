package org.athletech.sim.scenarios;

import org.athletech.sim.utility.Csv;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelEncoderCheck;
import org.junit.Test;

import java.io.File;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

//2028-06-10 23:45 WIPTest: the flywheel read 1500 then exactly 0 from 130.53 s (current unchanged: the wheel kept spinning) and the
//controller pushed full power blind for 50 s. FlywheelEncoderCheck on every logged run's raw reading, power and target
public class FlywheelEncoderReplayTest {

    static FlywheelEncoderCheck check() {
        return new FlywheelEncoderCheck(FlywheelConstants.FLYWHEEL_DEAD_DROP, FlywheelConstants.FLYWHEEL_DEAD_STILL, FlywheelConstants.FLYWHEEL_DEAD_POWER, FlywheelConstants.FLYWHEEL_DEAD_SECONDS, FlywheelConstants.FLYWHEEL_DEAD_BACK, FlywheelConstants.FLYWHEEL_DEAD_BACK_SECONDS);
    }

    //time of the first death in a run, NaN if none, or null if the run has no flywheel channels
    static Double firstDeath(File dir) throws Exception {

        File channels = new File(dir, "channels.tsv");
        if (!channels.isFile()) return null;
        List<String> names = new ArrayList<>();
        for (String line : Files.readAllLines(channels.toPath(), StandardCharsets.UTF_8)) {
            String[] p = line.split("\t");
            if (!p[0].equals("index") && p.length > 2) names.add(p[1] + "." + p[2]);
        }
        int n = names.size(), t = names.indexOf("time.t"), raw = names.indexOf("flywheel.raw_velocity"), power = names.indexOf("flywheel.power"), target = names.indexOf("flywheel.target");
        if (t < 0 || raw < 0 || power < 0 || target < 0) return null;
        ByteBuffer data = ByteBuffer.wrap(Csv.readBytes(new File(dir, "frames.bin").toPath())).order(ByteOrder.LITTLE_ENDIAN);
        int rows = data.capacity() / (8 * n);
        FlywheelEncoderCheck c = check();
        double lastPower = 0, end = data.getDouble((rows - 1) * n * 8 + 8 * t);
        //the hub zeroes the count when the OpMode stops: a run's last frames read 0 with the wheel still spinning
        for (int r = 0; r < rows; r++) {
            if (data.getDouble(r * n * 8 + 8 * t) > end - 0.2) break;
            int base = r * n * 8;
            double now = data.getDouble(base + 8 * t), reading = data.getDouble(base + 8 * raw), tg = data.getDouble(base + 8 * target);
            if (reading == reading && c.update(now, reading, lastPower, tg == tg ? tg : 0)) return now; //exact ok: NaN test
            double pw = data.getDouble(base + 8 * power);
            lastPower = pw == pw ? pw : 0; //exact ok: NaN test
        }
        return Double.NaN;
    }

    @Test
    public void the2345DeathIsCaughtAndNoOtherRunTrips() throws Exception {

        File[] runs = new File("../logs/RobotLog").listFiles(File::isDirectory);
        Arrays.sort(runs);
        int checked = 0;
        List<String> trips = new ArrayList<>();
        double caught = Double.NaN;
        for (File run : runs) {
            Double at = firstDeath(run);
            if (at == null) continue;
            checked++;
            if (run.getName().equals("20280610-234544-WIPTest")) caught = at;
            else if (!at.isNaN()) trips.add(run.getName() + " at " + at);
        }
        System.out.println("FLYWHEEL encoder replay: " + checked + " runs, 23:45 caught at " + caught + " s, other trips " + trips);
        assertTrue("23:45 must be caught within 0.15 s of 130.53 s: " + caught, caught >= 130.5 && caught <= 130.7);
        //real ones only: a one-reading dropout (05-12 22:01 spin-up: 1060 -> 0 -> 1620) and two hub resets on a flat battery (06-11 01:07 /
        //01:12: a 0.3-0.6 s stall, then every count 0); 06-29 16:01, new shooter's first run: `shooter` counted nothing all 19 s at 0.56 power
        assertEquals("only the real reading deaths", "[20280512-220135-RedTeleOp at 0.9779587230000001, 20280611-010729-WIPTest at 109.31226152500001, 20280611-011255-WIPTest at 137.885688063, 20280611-213906-EasyBlueTeleOp at 566.3224443610001, 20280612-004738-BlueTeleOp at 234.33889112900002, 20280629-160102-WIPTest at 0.784718162]", trips.toString());
    }

    @Test
    public void ballsAndSpinUpDontTripAndAReturningReadingRecovers() {

        FlywheelEncoderCheck c = check();
        double t = 0, v = 0;
        for (; t < 1.5; t += 0.04) {
            v = Math.min(1489, v + 1500 * 0.04);
            assertTrue("spin-up from rest", !c.update(t, t < 0.08 ? 0 : v, 1.0, 1489));
        }
        for (int ball = 0; ball < 4; ball++, t += 0.04) assertTrue("ball dips", !c.update(t, 1489 - 80 * (ball + 1), 1.0, 1489));
        assertTrue("1400 -> 0 in one reading", c.update(t += 0.04, 0, 1.0, 1489));
        for (double end = t + 0.4; t < end; t += 0.04) assertTrue("still dead", c.update(t, 0, 0.6, 1489));
        for (double end = t + 0.6; t < end; t += 0.04) c.update(t, 1470, 0.6, 1489);
        assertTrue("reading back near target for 0.5 s: closed loop again", !c.isDead());
    }
}
