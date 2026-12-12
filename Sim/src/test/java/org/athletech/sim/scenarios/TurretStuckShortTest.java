package org.athletech.sim.scenarios;

import org.athletech.sim.robot.CrServoTurret;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretController;
import org.junit.Test;

import java.util.Locale;

import static org.junit.Assert.assertTrue;

//2028-06-11 autos: the preload swing to -154 deg landed 2-4 deg short and the pulse hold never got it in (pushes at breakaway + 0.17 V
//that didn't move it, jitter read as motion), so the shot waited out its 2.5 s. A stickier turret near the end must still get within
//the aim gate's 1 deg (as tuned: inside 2 s; 15-30% stickier: inside 4 s, it was never in 4 s before)
public class TurretStuckShortTest {

    static final double H = 0.0005;

    static double secondsToOnTarget(double frictionScale, long seed) {

        double tpd = TurretControllerTest.tpd();
        CrServoTurret turret = new CrServoTurret(TurretPlants.params(1, frictionScale, frictionScale), seed);
        TurretController c = new TurretController();
        c.applyConstants(tpd);
        double target = ShooterConstants.TURRET_AIM_DIRECTION * -154 * tpd, t = 0, next = 0, last = 0, insideSince = Double.NaN;
        while (t < 4) {
            if (t >= next) {
                double pos = turret.encoderPosition();
                double cmd = c.update(t - last, target, 0, pos);
                last = t;
                next += 0.03;
                double power = Math.max(-1, Math.min(1, cmd / TurretConstants.TURRET_NOMINAL_VOLTS));
                turret.command(t, power * TurretConstants.TURRET_NOMINAL_VOLTS, power * TurretConstants.TURRET_NOMINAL_VOLTS);
                if (Math.abs(target - pos) / tpd <= TurretConstants.TURRET_AIM_GATE_ENTER_DEGREES) {
                    if (insideSince != insideSince) insideSince = t;
                    if (t - insideSince >= 0.2) return insideSince;
                }
                else insideSince = Double.NaN;
            }
            turret.step(t, H);
            t += H;
        }
        return Double.POSITIVE_INFINITY;
    }

    @Test
    public void stickyTurretStillGetsOnTargetForTheShot() {

        for (double fs : new double[] {1, 1.15, 1.3}) {
            for (long seed = 1; seed <= 3; seed++) {
                double s = secondsToOnTarget(fs, seed);
                System.out.printf(Locale.ROOT, "TURRET stuck-short friction x%.2f seed %d: within 1 deg after %.2f s%n", fs, seed, s);
                //as tuned: inside 2 s (the old controller never got in within 4 s); stickier: still in, never stuck short
                assertTrue("friction x" + fs + " seed " + seed + " took " + s + " s", s < (fs == 1 ? 2.0 : 4.0));
            }
        }
    }
}
