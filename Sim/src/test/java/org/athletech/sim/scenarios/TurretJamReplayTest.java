package org.athletech.sim.scenarios;

import org.athletech.sim.utility.Csv;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretSafety;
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

//2028-06-10 22:45 WIPTest: the turret hit a hard stop twice (20.47 s: 275 deg/s to dead still at -5.3 deg under -2.2 V; 27.6 s:
//-9.5 deg under -5.7 V for 3+ s) and the dead-encoder cutoff never fired (the encoder flickered +-1 tick). Before 20.4 s it moved
//freely (0 -> -49 -> +100 deg). TurretSafety on the logged position and commanded volts
public class TurretJamReplayTest {

    @Test
    public void realJamIsCutAndNormalMovingIsNot() throws Exception {

        File dir = new File("../logs/RobotLog/20280610-224527-WIPTest");
        List<String> names = new ArrayList<>();
        for (String line : Files.readAllLines(new File(dir, "channels.tsv").toPath(), StandardCharsets.UTF_8)) {
            String[] p = line.split("\t");
            if (!p[0].equals("index")) names.add(p[1] + "." + p[2]);
        }
        int n = names.size(), t = names.indexOf("time.t"), pos = names.indexOf("turret.position"), volts = names.indexOf("turret.volts");
        ByteBuffer data = ByteBuffer.wrap(Csv.readBytes(new File(dir, "frames.bin").toPath())).order(ByteOrder.LITTLE_ENDIAN);
        int rows = data.capacity() / (8 * n);
        TurretSafety s = new TurretSafety();
        double tpd = ShooterConstants.TURRET_TICKS_PER_DEGREE, start = Double.NaN, cutAt = Double.NaN;
        for (int r = 0; r < rows; r++) {
            int base = r * n * 8;
            double now = data.getDouble(base + 8 * t);
            if (start != start) start = now;
            //the log's turret.position is in degrees, its volts are what was sent (no cutoff fired, so = the controller's)
            s.apply(now - start + 10, data.getDouble(base + 8 * volts), Math.round(data.getDouble(base + 8 * pos) * tpd), 0);
            if (s.frozen && cutAt != cutAt) cutAt = now;
        }
        System.out.println("TURRET jam replay: cut at " + cutAt + " s (first jam from 20.47 s)");
        assertTrue("the first jam must be cut within ~0.5 s: " + cutAt, cutAt == cutAt && cutAt <= 21.0);
        assertTrue("it must not cut while the turret moved freely before it: " + cutAt, cutAt >= 20.47);
    }

    //re-arming into a jam that is still there must be cut again just as fast: the driver's Y can't turn into blind pushing
    @Test
    public void rearmIntoAStillJammedTurretIsCutAgain() {

        TurretSafety s = new TurretSafety();
        double tpd = ShooterConstants.TURRET_TICKS_PER_DEGREE, t = 0;
        for (; t < 2; t += 0.03) s.apply(t, 0, 0, 0);
        double cut = Double.NaN;
        for (; t < 4 && !s.frozen; t += 0.03) s.apply(t, -5, Math.round(27 * tpd + (Math.random() < 0.5 ? 1 : 0)), 0);
        cut = t;
        assertTrue("the jam is cut", s.frozen);
        s.rearm();
        assertTrue("re-armed", !s.frozen);
        double again = t;
        for (; t < again + 2 && !s.frozen; t += 0.03) s.apply(t, -5, Math.round(27 * tpd + (Math.random() < 0.5 ? 1 : 0)), 0);
        System.out.println(String.format("TURRET re-arm: first cut after %.2f s, cut again %.2f s after the re-arm", cut - 2, t - again));
        assertTrue("cut again after the re-arm within 0.5 s: " + (t - again), s.frozen && t - again <= 0.5);
    }

    //2028-06-11 00:44 WIPTest: a stall at -179.4 deg latched the cutoff for 90 s while the robot's spin dragged the turret 7 deg
    //(the encoder was alive). Moved >= 2 deg with no push: back on, but not pushing into the jam until 10 deg clear
    @Test
    public void aliveEncoderReArmsItselfAndStaysOutOfTheJam() {

        TurretSafety s = new TurretSafety();
        double tpd = ShooterConstants.TURRET_TICKS_PER_DEGREE, dir = ShooterConstants.TURRET_AIM_DIRECTION, t = 0;
        //the real stall was at -179.4, 4.4 deg past the then -175 end (inside the hard-limit margin): kept relative to the end
        double jam = dir * (ShooterConstants.MIN_TURRET_POSITION_IN_DEGREES - 4.4) * tpd, push = dir * -2.3;
        for (; t < 2; t += 0.04) s.apply(t, 0, dir * -150 * tpd, 0);
        for (; t < 4 && !s.frozen; t += 0.04) s.apply(t, push, jam, 0);
        assertTrue("the stall is cut", s.frozen);
        for (double end = t + 1; t < end; t += 0.04) s.apply(t, push, jam + (Math.random() < 0.5 ? 1 : 0), 0);
        assertTrue("still cut while nothing moves it", s.frozen);
        double moved = jam + dir * 2.5 * tpd;
        s.apply(t += 0.04, 0, moved, 0);
        assertTrue("moved 2.5 deg with no push: alive, re-armed by itself", !s.frozen && s.autoRearms == 1);
        assertEquals("won't push back into the jam", 0, s.apply(t += 0.04, push, moved, 0), 1e-9);
        assertEquals("pushes away from it", -push, s.apply(t += 0.04, -push, moved, 0), 1e-9);
        double clear = jam + dir * 12 * tpd;
        s.apply(t += 0.04, 0, clear, 0);
        assertEquals("12 deg clear: the fence is gone", push, s.apply(t += 0.04, push, clear, 0), 1e-9);
    }

    @Test
    public void deadEncoderStaysCut() {

        TurretSafety s = new TurretSafety();
        double t = 0;
        for (; t < 2; t += 0.04) s.apply(t, 0, 0, 0);
        for (; t < 4 && !s.frozen; t += 0.04) s.apply(t, 3, 0, 0);
        for (double end = t + 5; t < end; t += 0.04) s.apply(t, 3, 0, 0);
        assertTrue("no counts ever: never re-armed", s.frozen && s.autoRearms == 0);
    }
}
