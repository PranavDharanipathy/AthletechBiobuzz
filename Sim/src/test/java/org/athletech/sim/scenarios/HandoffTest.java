package org.athletech.sim.scenarios;

import org.athletech.sim.utility.Csv;
import org.firstinspires.ftc.teamcode.Utility.HandoffState;
import org.junit.Test;

import java.io.File;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.List;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

public class HandoffTest {

    //the real 2028-05-15 auto: its last frame (written at Stop) is the Pinpoint's (0, 0, 0), which TeleOp took as the start pose
    static double[][] autoPoses(String run) throws Exception {

        File dir = new File("../logs/RobotLog/" + run);
        List<String> names = new ArrayList<>();
        for (String line : Files.readAllLines(new File(dir, "channels.tsv").toPath(), StandardCharsets.UTF_8)) {
            String[] p = line.split("\t");
            if (!p[0].equals("index")) names.add(p[1] + "." + p[2]);
        }
        int n = names.size(), t = names.indexOf("time.t"), x = names.indexOf("pose.x"), y = names.indexOf("pose.y"), h = names.indexOf("pose.heading");
        ByteBuffer data = ByteBuffer.wrap(Csv.readBytes(new File(dir, "frames.bin").toPath())).order(ByteOrder.LITTLE_ENDIAN);
        int rows = data.capacity() / (8 * n);
        double[][] out = new double[rows][];
        for (int r = 0; r < rows; r++) {
            int at = r * n * 8;
            out[r] = new double[] {data.getDouble(at + 8 * t), data.getDouble(at + 8 * x), data.getDouble(at + 8 * y), Math.toRadians(data.getDouble(at + 8 * h))};
        }
        return out;
    }

    @Test
    public void realAutoStopZeroIsNotHandedToTeleOp() throws Exception {

        for (String run : new String[] {"20280515-134152-RedPreloadPark", "20280515-141055-RedPreloadPark"}) {
            double[][] p = autoPoses(run);
            double[] last = p[p.length - 1], good = p[p.length - 2];
            assertTrue(run + ": the log must end on the Stop zero this test is about", last[1] == 0 && last[2] == 0 && last[3] == 0);
            HandoffState s = new HandoffState();
            for (double[] f : p) s.offerPose(f[1], f[2], f[3], f[0]);
            System.out.println(run + ": handed (" + s.x + ", " + s.y + ", " + Math.toDegrees(s.heading) + "), " + s.rejectedPoses + " rejected: " + s.lastRejection);
            assertEquals(good[1], s.x, 1e-9);
            assertEquals(good[2], s.y, 1e-9);
            assertEquals(good[3], s.heading, 1e-9);
            assertEquals("only the Stop frame is bad in these runs", 1, s.rejectedPoses);
        }
    }

    @Test
    public void glitchJumpsAreIgnoredButRealDrivingIsNot() {

        HandoffState s = new HandoffState();
        double t = 0, x = 20, y = 20;
        for (int k = 0; k < 100; k++) {
            t += 0.03;
            x += 2.4;
            assertTrue("80 in/s driving is real", s.offerPose(x, y, 0.5, t));
        }
        assertTrue("a 60 in teleport in one loop is not", !s.offerPose(x + 60, y, 0.5, t + 0.03));
        assertTrue("a half turn in one loop is not", !s.offerPose(x, y, 0.5 + Math.PI, t + 0.03));
        assertEquals(x, s.x, 1e-9);
        assertTrue(!s.offerPose(Double.NaN, y, 0, t + 0.06));
    }

    @Test
    public void turretCountCarriesOverAndPowerCyclesAreCaught() {

        int dir = 1;
        double tpd = 4000.0 * 4 / 360, min = -215 * tpd, max = 215 * tpd;
        int rawAtAutoInit = 51234;
        int offset = -rawAtAutoInit * dir;
        HandoffState s = new HandoffState();
        int rawAtEnd = rawAtAutoInit + (int) Math.round(37 * tpd);
        s.offerTurret(rawAtEnd * dir + offset, rawAtEnd, offset, 10);
        int rawInTeleOp = rawAtEnd - (int) Math.round(12 * tpd);
        assertEquals("moved 12 deg back by hand after the auto: TeleOp must see 25 deg", 25, s.turretTicksNow(rawInTeleOp, dir, min, max) / tpd, 0.05);
        assertTrue("hub power cycled: raw reads 0, giving an impossible -1153 deg", Double.isNaN(s.turretTicksNow(0, dir, min, max)));
    }
}
