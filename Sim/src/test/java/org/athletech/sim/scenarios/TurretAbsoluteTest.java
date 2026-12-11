package org.athletech.sim.scenarios;

import org.firstinspires.ftc.teamcode.Systems.Turret.TurretAbsolute;
import org.junit.Test;

import java.util.Random;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

//the encoder's analog output, 4 shaft turns per turret turn: home exact from it, whatever the turret's angle at INIT (by eye moved
//5-10 deg run to run, 2028-06-10/11). Calibrated once by tracking it against the counts while CALIBRATE jogs the turret
public class TurretAbsoluteTest {

    static final double MAX = 3.3, TPD = 44.4444, CPR = 4000;

    //what the analog reads with the turret at code-frame degrees deg: shaft = analogDir * aim * 4 * deg + frontShaft
    static double volts(double deg, double analogDir, double aim, double frontShaft, Random noise) {

        double shaft = analogDir * aim * 4 * deg + frontShaft;
        double w = shaft - 360 * Math.floor(shaft / 360);
        return w / 360 * MAX + 0.004 * noise.nextGaussian();
    }

    @Test
    public void calibratedThenEveryInitIsExact() {

        Random noise = new Random(3);
        for (double aim : new double[] {-1, 1}) {
            for (double analogDir : new double[] {-1, 1}) {
                for (double frontShaft : new double[] {10, 200, 355}) {
                    TurretAbsolute.Tracker t = new TurretAbsolute.Tracker();
                    //CALIBRATE: from INIT (8 deg off by eye) jog to LEFT (+90), RIGHT (-90 via front) and FRONT; ticks = aim * deg * tpd from INIT
                    double init = 8, ticks0 = 0;
                    double[] path = new double[400];
                    for (int k = 0; k < path.length; k++) path[k] = k < 100 ? 8 + (90 - 8) * k / 100.0 : k < 300 ? 90 - 180 * (k - 100) / 200.0 : -90 + 90 * (k - 300) / 100.0;
                    for (double deg : path) t.update(volts(deg, analogDir, aim, frontShaft, noise), MAX, aim * (deg - init) * TPD + ticks0);
                    double frontTicks = aim * (0 - init) * TPD;
                    assertEquals("shaft deg per tick is the encoder's own", analogDir * 360 / CPR / TPD * 44.4444 * (CPR / 4000), Math.abs(t.slope()) * Math.signum(analogDir), 0.005);
                    double frontVolts = t.frontVolts(frontTicks, MAX), sign = Math.signum(t.slope()) * aim;
                    for (double at : new double[] {-40, -12.5, -3, 0, 2.2, 7, 31, 44}) {
                        double sum = 0;
                        for (int k = 0; k < 25; k++) sum += volts(at, analogDir, aim, frontShaft, noise);
                        double got = TurretAbsolute.turretDegrees(sum / 25, MAX, frontVolts, sign);
                        assertTrue(String.format("aim %+.0f analog %+.0f front %.0f: INIT at %.1f read %.2f", aim, analogDir, frontShaft, at, got), Math.abs(got - at) < 0.3);
                    }
                }
            }
        }
    }
}
