package org.firstinspires.ftc.teamcode.Tuners;

import static android.os.SystemClock.sleep;

import com.acmerobotics.dashboard.FtcDashboard;
import com.acmerobotics.dashboard.config.Config;
import com.acmerobotics.dashboard.telemetry.MultipleTelemetry;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;

import org.firstinspires.ftc.robotcore.external.Telemetry;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.TunedConstants;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretBase;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretController;
import org.firstinspires.ftc.teamcode.Tuners.Load.MatchLoad;
import org.firstinspires.ftc.teamcode.Utility.BetterGamepad;
import org.firstinspires.ftc.teamcode.Utility.Monitoring.HardwareMonitor;

@Config
@TeleOp(name = "Turret Manual Tuner", group = "tuning")
public class TurretManualTuner extends OpMode {

    public static double TARGET_DEGREES = 0;
    public static double STEP_DEGREES = 15;
    public static boolean SINE = false;
    public static double SINE_AMPLITUDE_DEGREES = 25, SINE_HZ = 0.5;
    public static long LOOP_TIME = 0;
    public static boolean VOLTAGE_COMPENSATION = TurretConstants.TURRET_VOLTAGE_COMPENSATION;

    private TurretBase turret;
    private MatchLoad load;
    private BetterGamepad controller1;
    private Telemetry telemetry;
    private double sineStart;

    @Override
    public void init() {

        telemetry = new MultipleTelemetry(super.telemetry, FtcDashboard.getInstance().getTelemetry());
        turret = new TurretBase(hardwareMap);
        load = MatchLoad.tuning(MatchLoad.Part.TURRET, MatchLoad.Part.FLYWHEEL).with(turret).build(hardwareMap);
        controller1 = new BetterGamepad(gamepad1);
        TARGET_DEGREES = 0;
        SINE = false;
        telemetry.addLine("Turret must point straight forward when you INIT. dpad left/right = turn it left/right by a step, dpad down = center, A = sine on/off, B = match load on/off, Y = re-arm after a cutoff.");
        telemetry.addLine("Degrees are the turret's own, + = left (-200..165). Edit TurretConstants on the dashboard: it applies live, except TURRET_KP_SCALE (change KP_FAR and KP_CLOSE). Nothing is saved: type what's good into TurretConstants.");
        telemetry.addLine(load.warning("START"));
        telemetry.addData("match loop time (ms)", TunedConstants.LOOP_TIME_MS);
        telemetry.update();
    }

    @Override
    public void start() {

        sineStart = time;
        load.start();
    }

    @Override
    public void loop() {

        long began = System.nanoTime();
        HardwareMonitor.get().update();
        step();
        sleep(Math.max(0, LOOP_TIME - (System.nanoTime() - began) / 1000000));
    }

    private void step() {

        controller1.getInformation();

        if (controller1.dpad_leftHasJustBeenPressed) TARGET_DEGREES += STEP_DEGREES;
        if (controller1.dpad_rightHasJustBeenPressed) TARGET_DEGREES -= STEP_DEGREES;
        if (controller1.yHasJustBeenPressed && turret.isEncoderFrozen()) turret.rearm();
        if (controller1.dpad_downHasJustBeenPressed) TARGET_DEGREES = 0;
        if (controller1.bHasJustBeenPressed) load.toggle();
        load.update();
        if (controller1.aHasJustBeenPressed) {
            SINE = !SINE;
            sineStart = time;
        }
        TARGET_DEGREES = Math.max(ShooterConstants.MIN_TURRET_POSITION_IN_DEGREES, Math.min(ShooterConstants.MAX_TURRET_POSITION_IN_DEGREES, TARGET_DEGREES));

        //the turret's degrees, not the encoder's: those run the other way, so -200 could never be reached and stopped 35 deg short (MISTAKES M20)
        double tpd = ShooterConstants.TURRET_AIM_DIRECTION * ShooterConstants.TURRET_TICKS_PER_DEGREE;
        double degrees = TARGET_DEGREES, degreesPerSecond = 0;
        if (SINE) {
            double w = 2 * Math.PI * SINE_HZ, s = time - sineStart;
            degrees += SINE_AMPLITUDE_DEGREES * Math.sin(w * s);
            degreesPerSecond = SINE_AMPLITUDE_DEGREES * w * Math.cos(w * s);
        }

        turret.setVoltageCompensation(VOLTAGE_COMPENSATION);
        turret.setPosition(degrees * tpd);
        turret.setTargetVelocity(degreesPerSecond * tpd);
        turret.update();

        TurretController c = turret.getController();
        telemetry.addData("target (deg)", degrees);
        telemetry.addData("position (deg)", turret.getPosition() / tpd);
        telemetry.addData("error (deg)", turret.getError() / tpd);
        telemetry.addData("velocity (deg/s)", turret.getVelocity() / tpd);
        telemetry.addData("PID speed (deg/s)", c.positionalVelocity / tpd);
        telemetry.addData("p / i / d (V)", "%.3f / %.3f / %.3f", turret.p, turret.i, turret.d);
        telemetry.addData("friction / hold (V)", "%.3f / %.3f", c.s, c.f);
        telemetry.addData("feedforward (V)", "%.3f", turret.v);
        telemetry.addData("sent (V)", "%.3f", turret.getVolts());
        telemetry.addData("power", "%.3f", turret.getPower());
        telemetry.addData("match load (B)", load.describe());
        telemetry.addData("on target (aim gate)", turret.isOnTarget());
        if (!turret.driverLine().isEmpty()) telemetry.addLine(turret.driverLine());
        telemetry.addData("dividing by (V)", "%.2f", turret.getCompensationVolts());
        telemetry.addData("loop (ms)", "%.1f", 1000 * turret.getLoopDt());
        telemetry.update();
    }

    @Override
    public void stop() {

        turret.setVolts(0, 0);
        load.stop();
    }
}
