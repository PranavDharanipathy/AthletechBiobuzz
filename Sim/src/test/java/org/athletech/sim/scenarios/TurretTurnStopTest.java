package org.athletech.sim.scenarios;

import org.athletech.sim.robot.CrServoTurret;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretController;
import org.junit.Test;

import java.util.Locale;
import java.util.Random;

import static org.junit.Assert.assertTrue;

//"turns too much": after a robot turn-stop the turret ran 6-16 deg past (median 5.6-12.4 over 132-182 turns, WIPTests 23:00-23:45).
//The robot turns, then stops at ROBOT_ACCEL; the aim holds a field direction; the controller gets the aim rate fed forward as the Shooter does
public class TurretTurnStopTest {

    static final double H = 0.0005, LOOP = 0.040, ROBOT_ACCEL = 1400;
    //aim rate noise from the Pinpoint while still (WIPTest 23:45): readings step ~2.5 deg/s apart, wander sd ~9
    static final double RATE_STEP = 2.5, RATE_WANDER = 9;
    static CrServoTurret.Params plant = TurretPlants.params(1, 1);
    static final double[][] CASES = {{70, 300}, {-45, 200}, {30, 150}, {90, 340}, {-120, 250}, {20, 100}, {-60, 340}, {180, 320}};

    interface Tweak {
        void apply(TurretController c);
    }

    static double[] robot(double u, double dist, double top, double ramp, double cruise) {

        if (u <= 0) return new double[] {0, 0};
        if (u < ramp) return new double[] {0.5 * ROBOT_ACCEL * u * u, ROBOT_ACCEL * u};
        if (u < ramp + cruise) return new double[] {0.5 * top * ramp + top * (u - ramp), top};
        if (u < 2 * ramp + cruise) {
            double r = 2 * ramp + cruise - u;
            return new double[] {dist - 0.5 * ROBOT_ACCEL * r * r, ROBOT_ACCEL * r};
        }
        return new double[] {dist, 0};
    }

    //{overshoot deg past the final aim, s from the stop to within 2 deg for good, rms deg during the turn}
    static double[] turnStop(double degrees, double rate, Tweak tweak) {

        double tpd = ShooterConstants.TURRET_TICKS_PER_DEGREE;
        CrServoTurret turret = new CrServoTurret(plant, 1);
        TurretController c = new TurretController();
        c.applyConstants(tpd);
        if (tweak != null) tweak.apply(c);
        double sgn = Math.signum(degrees), dist = Math.abs(degrees), top = Math.min(rate, Math.sqrt(ROBOT_ACCEL * dist)), ramp = top / ROBOT_ACCEL;
        double cruise = (dist - top * ramp) / top, start = 1.5, stop = start + 2 * ramp + cruise;
        double t = 0, next = 0, last = 0, overshoot = 0, settled = Double.NaN, sq = 0, wander = 0;
        int n = 0;
        Random rnd = new Random(7);
        while (t < stop + 2) {
            double[] now = robot(t - start, dist, top, ramp, cruise);
            double aim = -sgn * now[0] * tpd;
            if (t >= next) {
                wander += -0.1 * wander + RATE_STEP * rnd.nextGaussian();
                double volts = c.update(t - last, aim, (-sgn * now[1] + Math.max(-RATE_WANDER, Math.min(RATE_WANDER, wander))) * tpd, turret.encoderPosition());
                last = t;
                next += LOOP;
                turret.command(t, volts, volts);
                if (t >= start && t < stop) {
                    double e = (aim - turret.position()) / tpd;
                    sq += e * e;
                    n++;
                }
            }
            turret.step(t, H);
            if (t >= stop) {
                double past = sgn * (-sgn * dist * tpd - turret.position()) / tpd;
                overshoot = Math.max(overshoot, past);
                if (Math.abs(past) > 2) settled = Double.NaN;
                else if (Double.isNaN(settled)) settled = t - stop;
            }
            t += H;
        }
        return new double[] {overshoot, settled, Math.sqrt(sq / Math.max(1, n))};
    }

    //10 s holding a still aim with a noisy fed-forward rate: {rms deg, volt sign flips per s, largest swing deg}
    static double[] hold(Tweak tweak) {

        double tpd = ShooterConstants.TURRET_TICKS_PER_DEGREE;
        CrServoTurret turret = new CrServoTurret(plant, 3);
        TurretController c = new TurretController();
        c.applyConstants(tpd);
        if (tweak != null) tweak.apply(c);
        turret.place(-0.6 * tpd);
        Random rnd = new Random(11);
        double t = 0, next = 0, last = 0, wander = 0, sq = 0, lastVolts = 0, flips = 0, worst = 0;
        int n = 0;
        while (t < 12) {
            if (t >= next) {
                wander += -0.1 * wander + RATE_STEP * rnd.nextGaussian();
                double volts = c.update(t - last, 0, Math.max(-RATE_WANDER, Math.min(RATE_WANDER, wander)) * tpd, turret.encoderPosition());
                last = t;
                next += LOOP;
                turret.command(t, volts, volts);
                if (t > 2) {
                    double e = turret.position() / tpd;
                    sq += e * e;
                    n++;
                    worst = Math.max(worst, Math.abs(e));
                    if (volts * lastVolts < 0) flips++;
                }
                if (volts != 0) lastVolts = volts; //exact ok: 0 = not pushing
            }
            turret.step(t, H);
            t += H;
        }
        return new double[] {Math.sqrt(sq / n), flips / 10, worst};
    }

    static String summary(Tweak tweak) {

        double o = 0, worst = 0, s = 0, rms = 0;
        int unsettled = 0;
        for (double[] k : CASES) {
            double[] r = turnStop(k[0], k[1], tweak);
            o += r[0] / CASES.length;
            worst = Math.max(worst, r[0]);
            if (Double.isNaN(r[1])) unsettled++;
            else s += r[1];
            rms += r[2] / CASES.length;
        }
        int settledCount = CASES.length - unsettled;
        double[] h = hold(tweak);
        return String.format(Locale.ROOT, "overshoot mean %4.1f worst %4.1f deg, within 2 deg %.2f s (%d never), rms in the turn %.1f deg | hold rms %.2f deg, flips %.1f/s, worst %.1f", o, worst, settledCount > 0 ? s / settledCount : Double.NaN, unsettled, rms, h[0], h[1], h[2]);
    }

    static double[] stats(Tweak tweak) {

        double o = 0, worst = 0;
        for (double[] k : CASES) {
            double[] r = turnStop(k[0], k[1], tweak);
            o += r[0] / CASES.length;
            worst = Math.max(worst, r[0]);
        }
        double[] h = hold(tweak);
        return new double[] {o, worst, h[0], h[1]};
    }

    @Test
    public void leadHalvesTheTurnStopOvershootAndLeavesHoldingAlone() {

        Tweak off = c -> c.feedLead = 0;
        double[] before = stats(off), now = stats(null);
        System.out.println("TURNSTOP lead off: " + summary(off));
        System.out.println("TURNSTOP as built: " + summary(null));
        assertTrue("mean overshoot at most 60% of no lead: " + now[0] + " vs " + before[0], now[0] <= 0.6 * before[0]);
        assertTrue("worst overshoot better: " + now[1] + " vs " + before[1], now[1] < before[1]);
        assertTrue("holding no worse: rms " + now[2] + " vs " + before[2] + ", flips " + now[3] + " vs " + before[3], now[2] <= before[2] + 0.05 && now[3] <= before[3] + 0.2);
    }

    @Test
    public void robust() {

        if (System.getenv("TURNSTOP_SWEEP") == null) return;
        Tweak lead = c -> {
            c.feedLead = 0.12;
            c.feedLeadFilter = 1.0;
        };
        String[] names = {"gain x0.85", "gain x1.15", "sticky x1.25", "slow start 0.15 s"};
        CrServoTurret.Params[] ps = {TurretPlants.params(0.85, 1), TurretPlants.params(1.15, 1), TurretPlants.params(1, 1.25), TurretPlants.params(1, 1)};
        ps[3].startDelay = 0.15;
        try {
            for (int k = 0; k < ps.length; k++) {
                plant = ps[k];
                System.out.println("TURNSTOP " + names[k] + " now : " + summary(null));
                System.out.println("TURNSTOP " + names[k] + " lead: " + summary(lead));
            }
        }
        finally {
            plant = TurretPlants.params(1, 1);
        }
    }

    @Test
    public void sweep() {

        if (System.getenv("TURNSTOP_SWEEP") == null) return;
        for (double lead : new double[] {0, 0.04, 0.08, 0.12, 0.16}) {
            for (double filter : new double[] {0.3, 0.6, 1}) {
                final double l = lead, f = filter;
                System.out.println(String.format(Locale.ROOT, "TURNSTOP lead %.2f filter %.1f: ", lead, filter) + summary(c -> {
                    c.feedLead = l;
                    c.feedLeadFilter = f;
                }));
                if (lead == 0) break; //exact ok: the off case once
            }
        }
    }
}
