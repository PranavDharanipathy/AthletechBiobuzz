package org.athletech.sim.scenarios;

import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.junit.After;
import org.junit.Test;

import static org.junit.Assert.assertTrue;

//4-ball bursts on sudoxE's measured wheel and feed: the gate that waits for the dip against the one that didn't. Seeds 701-705
//weren't used to pick its numbers
public class FeedGateTest {

    private final boolean wait = FlywheelConstants.FEED_GATE_WAIT_FOR_DIP;

    interface Change {
        void apply(FlywheelBursts.Config c);
    }

    @After
    public void restore() {
        FlywheelConstants.FEED_GATE_WAIT_FOR_DIP = wait;
    }

    //misses / balls, balls in / balls asked for, trigger seconds a ball, balls out / asked, seconds an auto's shot takes
    static double[] play(boolean gate, boolean waitForDip, Change change) {

        FlywheelConstants.FEED_GATE_WAIT_FOR_DIP = waitForDip;
        double out = 0, misses = 0, trigger = 0, asked = 0, shots = 0;
        for (int seed = 701; seed <= 705; seed++) {
            FlywheelBursts.Config c = new FlywheelBursts.Config();
            c.gate = gate;
            c.balls = 4;
            c.seconds = 240;
            c.seed = seed;
            change.apply(c);
            FlywheelBursts.Result r = FlywheelBursts.run(c, (f, g) -> g.maxHold = FlywheelConstants.FEED_GATE_MAX_HOLD_SECONDS, null);
            out += r.balls.size();
            misses += r.misses();
            trigger += r.triggerSeconds;
            asked += 4 * r.bursts;
            shots += r.shotSeconds;
        }
        return new double[] {misses / out, (out - misses) / asked, trigger / out, out / asked, 4 * shots / asked};
    }

    static final String[] NAMES = {"as measured", "past the blocker 0.06 s", "past the blocker 0.18 s", "reopens 0.14 s", "reopens 0.30 s", "first ball 0.42 s", "10 V", "balls +37%", "accel -27%", "loops 50 ms", "balls scatter 14"};
    static final Change[] CHANGES = {
            c -> {},
            c -> c.commit = 0.06,
            c -> c.commit = 0.18,
            c -> c.reopenContact = 0.14,
            c -> c.reopenContact = 0.30,
            c -> c.firstContact = 0.42,
            c -> {
                c.startVolts = 10.3;
                c.endVolts = 9.6;
            },
            c -> c.ballDrop *= 1.37,
            c -> c.accel *= 0.73,
            c -> c.loopMedian = 0.05,
            c -> c.ballSpread = 14
    };

    @Test
    public void waitingForTheDipPutsMoreBallsIn() {

        StringBuilder worse = new StringBuilder();
        for (int k = 0; k < NAMES.length; k++) {
            double[] free = play(false, false, CHANGES[k]), old = play(true, false, CHANGES[k]), now = play(true, true, CHANGES[k]);
            String line = String.format("%-24s miss %.1f%% free, %.1f%% old, %.1f%% now | in of asked %.1f / %.1f / %.1f%% | s a ball %.2f / %.2f / %.2f", NAMES[k], 100 * free[0], 100 * old[0], 100 * now[0], 100 * free[1], 100 * old[1], 100 * now[1], free[2], old[2], now[2]);
            System.out.println("GATE " + line);
            if (!(now[0] < old[0]) || !(now[1] > old[1])) worse.append(line).append('\n');
            if (k == 0) assertTrue(line, now[0] < 0.7 * old[0] && now[2] < 0.5);
        }
        assertTrue(worse.toString(), worse.length() == 0);
    }

    //AthletechRobot.shoot ends a shot after SHOT_FEED_SECONDS (1.5, 2 Tips) with the blocker open, or FEED_GATE_AUTO_EXTRA_SECONDS past it.
    //A ball left inside plus the next 4 is a G407 foul. Autos run the waiting gate too since 2026-12-29
    @Test
    public void anAutosShotGetsTheBallsOut() {

        final double feed = 1.5;
        Change shot = c -> {
            c.openSeconds = feed;
            c.press = feed + FlywheelConstants.FEED_GATE_AUTO_EXTRA_SECONDS;
        };
        double[] old = play(true, false, shot), now = play(true, true, shot);
        System.out.println(String.format("GATE auto shot: out %.1f%% old, %.1f%% now, in %.1f%% / %.1f%%, %.2f / %.2f s", 100 * old[3], 100 * now[3], 100 * old[1], 100 * now[1], old[4], now[4]));
        assertTrue("in " + now[1] + " old " + old[1], now[1] > old[1]);
        assertTrue("out " + now[3], now[3] >= 0.99);
        assertTrue("seconds " + now[4], now[4] < 2.5);
    }
}
