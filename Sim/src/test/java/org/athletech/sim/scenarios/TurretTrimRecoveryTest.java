package org.athletech.sim.scenarios;

import org.athletech.sim.robot.CrServoTurret;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretController;
import org.junit.Test;

import java.util.Locale;

import static org.junit.Assert.assertTrue;

//2028-06-12 02:24 auto: a sticky spell near +155 deg drove the friction trim to its 0.6 V max and the push length to 0.6 s; back on
//normal friction every pulse threw the turret ~10 deg and it rang +-10 deg ("tweaking" after the park): an overshooting push that left the
//pulse zone was never judged, so never shortened (before the fix: mean 5.9 deg, 12 deg throws over and over). After a sticky spell the
//first push may still throw once; from then on, holding small hops must not lurch
public class TurretTrimRecoveryTest {

    static final double H = 0.0005;

    //{biggest swing past the target deg, mean |err| deg} on the normal turret after the sticky spell
    static double[] run(long seed) {

        double tpd = TurretControllerTest.tpd(), dir = ShooterConstants.TURRET_AIM_DIRECTION;
        CrServoTurret sticky = new CrServoTurret(TurretPlants.params(1, 2.5, 2.5), seed);
        TurretController c = new TurretController();
        c.applyConstants(tpd);
        double t = 0, next = 0, last = 0, target = dir * 30 * tpd;
        sticky.place(target - dir * 3 * tpd);
        CrServoTurret turret = sticky;
        double over = 0, errSum = 0, trimAtSwitch = 0, lengthAtSwitch = 0;
        int n = 0;
        java.util.Random r = new java.util.Random(seed);
        double hopAt = 5, hopped = -9;
        while (t < 12) {
            if (t >= 4 && turret == sticky) {
                CrServoTurret normal = new CrServoTurret(TurretPlants.params(1, 1, 1), seed);
                normal.place(sticky.position());
                trimAtSwitch = c.frictionTrim;
                lengthAtSwitch = c.pulseLength;
                turret = normal;
            }
            if (t >= next) {
                if (t >= 4.5 && t > hopAt) {
                    target += (r.nextBoolean() ? 1 : -1) * (0.5 + 2.5 * r.nextDouble()) * tpd;
                    hopAt = t + 0.8 + 0.6 * r.nextDouble();
                    hopped = t;
                }
                double pos = turret.encoderPosition();
                double cmd = c.update(t - last, target, 0, pos);
                last = t;
                next += 0.03;
                double power = Math.max(-1, Math.min(1, cmd / TurretConstants.TURRET_NOMINAL_VOLTS));
                turret.command(t, power * TurretConstants.TURRET_NOMINAL_VOLTS, power * TurretConstants.TURRET_NOMINAL_VOLTS);
                //the first push after the switch still carries what the jam taught (one throw); what must not happen is it repeating
                if (t > 5.5 && t - hopped > 0.3) {
                    over = Math.max(over, Math.abs(target - pos) / tpd);
                    errSum += Math.abs(target - pos) / tpd;
                    n++;
                }
            }
            turret.step(t, H);
            t += H;
        }
        return new double[] {over, errSum / Math.max(1, n), trimAtSwitch, lengthAtSwitch};
    }

    @Test
    public void noLurchesAfterAStickySpell() {

        for (long seed = 1; seed <= 3; seed++) {
            double[] x = run(seed);
            System.out.printf(Locale.ROOT, "TURRET after sticky spell seed %d: trim %.2f V, push %.2f s at the switch; biggest miss %.1f deg, mean %.2f deg%n", seed, x[2], x[3], x[0], x[1]);
            //before the fix (no judging of a throw that leaves the zone): biggest 12.2 deg, mean 5.92 on seed 1; bounds set from that, not tuned to pass
            assertTrue("seed " + seed + " lurched " + x[0] + " deg", x[0] < 8);
            assertTrue("seed " + seed + " mean " + x[1] + " deg", x[1] < 1.5);
        }
    }
}
