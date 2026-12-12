package org.athletech.sim.scenarios;

import org.athletech.sim.robot.CrServoTurret;
import org.firstinspires.ftc.teamcode.Tuners.TurretAutotuneEngine;
import org.junit.Test;

import java.util.Locale;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

//the Turret Autotuner's CALIBRATE with a person who jogs (DPAD) until the turret really points left / right / back and presses A
public class TurretCalibrationTest {

    static final double H = 0.001;

    static final class Run {
        TurretAutotuneEngine engine;
        double worstDegrees;
        double seconds;
    }

    //trueTpd: the encoder's real ticks per turret degree (the code assumes TurretAutotuneTest.tpd()); aim: +1 = more ticks is
    //counterclockwise (seen from above); encoderSign: the encoder counts against the servos when -1
    static Run run(double trueTpd, double aim, double encoderSign, double limit) {
        return run(trueTpd, aim, encoderSign, limit, org.firstinspires.ftc.teamcode.Constants.ShooterConstants.TURRET_HOME_HEADING_DEGREES);
    }

    //physicalHome: where the turret really points at INIT (the code's TURRET_HOME_HEADING_DEGREES may differ)
    static Run run(double trueTpd, double aim, double encoderSign, double limit, double physicalHome) {

        double codeTpd = TurretAutotuneTest.tpd(), ratio = trueTpd / codeTpd;
        CrServoTurret turret = new CrServoTurret(TurretPlants.params(1, 1), 5);
        turret.encoderSign = encoderSign;
        TurretAutotuneEngine e = new TurretAutotuneEngine(codeTpd, TurretAutotuneTest.BAD, 8000, 1.0, 1.2);
        e.calibrate = true;
        Run r = new Run();
        r.engine = e;
        //left / right side of the robot (+90 / -90 from its front) seen from home, then home
        double home = physicalHome;
        double[] goals = {Math.IEEEremainder(90 - home, 360), Math.IEEEremainder(-90 - home, 360), Math.IEEEremainder(-home, 360)};
        double t = 0, next = 0, onGoalSince = Double.NaN, lookAgain = 0;
        int mark = 0;
        while (t < limit && !e.isDone() && !e.isFaulted() && !e.isCalibrationStop()) {
            //counterclockwise turret degrees from home, what the person sees
            double physical = aim * turret.position() / codeTpd;
            r.worstDegrees = Math.max(r.worstDegrees, Math.abs(physical));
            if (t >= next) {
                next += 0.03;
                int jog = 0;
                boolean press = false;
                if ("CALIBRATE".equals(e.getStage()) && mark < goals.length) {
                    //hold the pad while far, single taps (one loop, then watch it settle) when close, A once it's lined up
                    double err = goals[mark] - physical;
                    if (Math.abs(err) > 6) {
                        jog = (int) Math.signum(err * aim);
                        onGoalSince = Double.NaN;
                    }
                    else if (Math.abs(err) > 0.8) {
                        onGoalSince = Double.NaN;
                        if (t >= lookAgain) {
                            jog = (int) Math.signum(err * aim);
                            lookAgain = t + 0.45;
                        }
                    }
                    else if (Double.isNaN(onGoalSince)) onGoalSince = t;
                    else if (t - onGoalSince > 0.3) {
                        press = true;
                        mark++;
                        onGoalSince = Double.NaN;
                    }
                }
                e.input(jog, press);
                e.update(t, Math.round(turret.encoderPosition() * ratio));
                double v = t < TurretPlants.SERVO_WAKE ? 0 : e.getVolts();
                turret.command(t, v, v);
            }
            turret.step(t, H);
            t += H;
        }
        r.seconds = t;
        System.out.printf(Locale.ROOT, "CALIBRATE true %.2f ticks/deg, aim %+.0f, encoder %+.0f: %s after %.0f s, worst %.0f deg%n", trueTpd, aim, encoderSign, e.getStage(), t, r.worstDegrees);
        for (String h : e.getHistory()) System.out.println("    " + h);
        return r;
    }

    @Test
    public void a1000CprEncoderIsMeasuredAndStopsBeforeBigMoves() {

        double trueTpd = 1000.0 * 4 / 360;
        Run r = run(trueTpd, 1, 1, 600);
        assertTrue(r.engine.getStatus(), r.engine.isCalibrationStop());
        assertEquals(trueTpd, r.engine.getResults().get("calibrated_ticks_per_degree"), 0.02 * trueTpd);
        assertTrue("it must not swing past the marks with a wrong scale: " + r.worstDegrees, r.worstDegrees < 110);
    }

    //2028-06-12 03:59: 43.48 vs the code's 44.44 (2.2%) stopped the run for a rebuild; a small scale error now tunes on the measured scale
    @Test
    public void aSmallScaleErrorKeepsTuningOnTheMeasuredScale() {

        double trueTpd = 0.97 * TurretAutotuneTest.tpd();
        Run r = run(trueTpd, 1, 1, 60);
        for (String h : r.engine.getHistory()) System.out.println("  " + h);
        assertTrue("must not stop for a rebuild: " + r.engine.getStatus(), !r.engine.isCalibrationStop() && !r.engine.isFaulted());
        assertEquals(trueTpd, r.engine.getResults().get("calibrated_ticks_per_degree"), 0.02 * trueTpd);
        assertEquals(r.engine.getResults().get("calibrated_ticks_per_degree"), r.engine.getTicksPerDegree(), 1e-9);
    }

    @Test
    public void aReversedEncoderIsFixedNotFaulted() {

        Run r = run(TurretAutotuneTest.tpd(), 1, -1, 600);
        assertTrue(r.engine.getStatus(), r.engine.isCalibrationStop());
        assertEquals(-1, r.engine.getResults().get("calibrated_encoder_sign"), 0);
        assertEquals(TurretAutotuneTest.tpd(), r.engine.getResults().get("calibrated_ticks_per_degree"), 0.02 * TurretAutotuneTest.tpd());
    }

    @Test
    public void aReversedAimIsFound() {

        Run r = run(TurretAutotuneTest.tpd(), -1, 1, 600);
        assertTrue(r.engine.getStatus(), r.engine.isCalibrationStop());
        assertEquals(-1, r.engine.getResults().get("calibrated_aim_direction"), 0);
    }

    //2028-06-10: marks taken on a forward turret were read as home-back, flipping the aim; the turret turned with the robot
    @Test
    public void directionComesFromTheMarksNotTheCodesHome() {

        double saved = org.firstinspires.ftc.teamcode.Constants.ShooterConstants.TURRET_HOME_HEADING_DEGREES;
        try {
            org.firstinspires.ftc.teamcode.Constants.ShooterConstants.TURRET_HOME_HEADING_DEGREES = 180;
            for (double aim : new double[]{1, -1}) {
                Run r = run(TurretAutotuneTest.tpd(), aim, 1, 600, 0);
                assertEquals("aim from the marks", aim, r.engine.getResults().get("calibrated_aim_direction"), 0);
                assertEquals("INIT heading measured", 0, r.engine.getResults().get("calibrated_home_heading"), 3);
                assertTrue("a turret not at the code's home must stop: " + r.engine.getStatus(), r.engine.isCalibrationStop() && r.engine.getStatus().startsWith("STOP"));
            }
        }
        finally {
            org.firstinspires.ftc.teamcode.Constants.ShooterConstants.TURRET_HOME_HEADING_DEGREES = saved;
        }
    }

    @Test
    public void rightCodeCalibratesThenTunesToTheEnd() {

        Run r = run(TurretAutotuneTest.tpd(), 1, 1, 3000);
        assertTrue(r.engine.getStatus(), r.engine.isDone());
        assertEquals(TurretAutotuneTest.tpd(), r.engine.getResults().get("calibrated_ticks_per_degree"), 0.02 * TurretAutotuneTest.tpd());
        assertEquals(0, r.engine.getResults().get("home_mark_degrees"), 1);
        assertTrue("dead time measured", r.engine.getResults().get("delay_seconds") > 0);
        assertTrue(r.engine.getResults().containsKey("kp_far"));
    }
}
