package org.athletech.sim.scenarios;

import org.athletech.sim.utility.Csv;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelObserver;
import org.junit.Test;

import java.io.File;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

//the real FlywheelObserver over real Flywheel Autotuner logs: the hub's speed, the volts sent, the feed, exactly as on the robot
public class FlywheelContactReplayTest {

    static final class Log {
        double[] t, raw, power, supply, observerLogged, contactsLogged;
        boolean[] feeding;
    }

    static Log read(String run) throws Exception {

        File dir = new File("../logs/RobotLog/" + run);
        List<String> names = new ArrayList<>();
        for (String line : Files.readAllLines(new File(dir, "channels.tsv").toPath(), StandardCharsets.UTF_8)) {
            String[] p = line.split("\t");
            if (!p[0].equals("index")) names.add(p[1] + "." + p[2]);
        }
        int n = names.size();
        int[] at = {names.indexOf("time.t"), names.indexOf("flywheel.raw_velocity"), names.indexOf("flywheel.power"), names.indexOf("flywheel.volts"), names.indexOf("agent.feeding"), names.indexOf("flywheel.observer"), names.indexOf("flywheel.contacts")};
        for (int a : at) assertTrue(run + " is missing a channel", a >= 0);
        ByteBuffer data = ByteBuffer.wrap(Csv.readBytes(new File(dir, "frames.bin").toPath())).order(ByteOrder.LITTLE_ENDIAN);
        int rows = data.capacity() / (8 * n);
        Log l = new Log();
        l.t = new double[rows];
        l.raw = new double[rows];
        l.power = new double[rows];
        l.supply = new double[rows];
        l.observerLogged = new double[rows];
        l.contactsLogged = new double[rows];
        l.feeding = new boolean[rows];
        for (int r = 0; r < rows; r++) {
            int base = r * n * 8;
            l.t[r] = data.getDouble(base + 8 * at[0]);
            l.raw[r] = data.getDouble(base + 8 * at[1]);
            l.power[r] = data.getDouble(base + 8 * at[2]);
            l.supply[r] = data.getDouble(base + 8 * at[3]);
            l.feeding[r] = data.getDouble(base + 8 * at[4]) > 0.5;
            l.observerLogged[r] = data.getDouble(base + 8 * at[5]);
            l.contactsLogged[r] = data.getDouble(base + 8 * at[6]);
        }
        return l;
    }

    static FlywheelObserver observer(double accel, double kv, double ks, double coast, double lag) {

        //the observer as the robot ran it for this log: accel x max(volts - kv w - ks - load, -coast), load learned at any power
        FlywheelObserver o = new FlywheelObserver();
        o.model.accelPerVolt = accel;
        o.model.kv = kv;
        o.model.ks = ks - coast;
        o.model.f0 = coast;
        o.model.f1 = 0;
        o.model.f2 = 0;
        o.model.softness = 0.001;
        o.loadPower = Double.NEGATIVE_INFINITY;
        o.lag = lag;
        o.gain = 0.35;
        o.loadGain = 0.0005;
        o.maxLoad = 1.5;
        o.contactDrop = 45;
        o.contactSeconds = 0.04;
        o.sameBall = 0.12;
        return o;
    }

    //contacts the observer counts in each feed (blocker open until FLYWHEEL_CONTACT_AFTER_CLOSE after it shuts), as Flywheel feeds it
    static List<Integer> perBurst(Log l, FlywheelObserver o, int[] loggedOut) {

        List<Integer> out = new ArrayList<>();
        double feedEnd = Double.NEGATIVE_INFINITY;
        int start = -1, logStart = 0;
        boolean was = false;
        for (int r = 0; r < l.t.length; r++) {
            if (l.feeding[r]) feedEnd = l.t[r];
            boolean opened = l.feeding[r] && !was;
            was = l.feeding[r];
            if (opened) {
                if (start >= 0) out.add(o.contacts - start);
                start = o.contacts;
                logStart = (int) l.contactsLogged[r];
            }
            o.update(l.t[r], l.raw[r], l.t[r] - feedEnd <= FlywheelConstants.FLYWHEEL_CONTACT_AFTER_CLOSE);
            o.setDrive(l.power[r], l.supply[r]);
        }
        if (start >= 0) out.add(o.contacts - start);
        if (loggedOut != null) loggedOut[0] = (int) l.contactsLogged[l.t.length - 1];
        return out;
    }

    static String counts(List<Integer> c) {

        int[] hist = new int[8];
        for (int k : c) hist[Math.min(7, k)]++;
        return String.format(Locale.ROOT, "%d bursts: 0:%d 1:%d 2:%d 3:%d 4:%d 5+:%d", c.size(), hist[0], hist[1], hist[2], hist[3], hist[4], hist[5] + hist[6] + hist[7]);
    }

    //robot's own per-burst counts from the logged contacts channel, so the replay can be checked against them
    static List<Integer> loggedPerBurst(Log l) {

        List<Integer> out = new ArrayList<>();
        int start = -1;
        boolean was = false;
        for (int r = 0; r < l.t.length; r++) {
            if (l.feeding[r] && !was) {
                if (start >= 0) out.add((int) l.contactsLogged[r] - start);
                start = (int) l.contactsLogged[r];
            }
            was = l.feeding[r];
        }
        if (start >= 0) out.add((int) l.contactsLogged[l.t.length - 1] - start);
        return out;
    }

    //the replay is the robot: same observer, same inputs, same count per burst. Pranav watched all 4 balls of every burst go in
    //while it counted 3: the wheel can't separate every ball (3-4 hub steps a ball, split over two readings; a threshold sweep
    //found no setting right for both 2 and 3 wheels), which is why FEED now goes by the person's count
    @Test
    public void replayMatchesTheRobotAndShowsTheUndercount() throws Exception {

        Log l = read("20280610-220149-FlywheelAutotuner");
        List<Integer> robot = loggedPerBurst(l);
        List<Integer> c = perBurst(l, observer(111.648, 0.00466279, 0.609756, 1.05390, 0.08), null);
        System.out.println("3 wheels, 22:01: replay " + c + ", robot " + robot + "; balls that went in: 4 each");
        assertEquals(robot, c);
    }
}
