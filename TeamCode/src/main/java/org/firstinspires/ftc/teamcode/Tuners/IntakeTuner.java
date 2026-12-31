package org.firstinspires.ftc.teamcode.Tuners;

import static android.os.SystemClock.sleep;

import com.acmerobotics.dashboard.FtcDashboard;
import com.acmerobotics.dashboard.config.Config;
import com.acmerobotics.dashboard.telemetry.MultipleTelemetry;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;

import org.firstinspires.ftc.robotcore.external.Telemetry;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Systems.Intake.IntakeMotor;
import org.firstinspires.ftc.teamcode.Tuners.Load.MatchLoad;

@Config
@TeleOp(name = "Intake Tuner", group = "tuning")
public class IntakeTuner extends OpMode {

    public static long LOOP_TIME = 60;

    public static double VELOCITY = 0;

    public static double KP = IntakeConstants.INTAKE_PDF_COEFFICIENTS[0];
    public static double KD = IntakeConstants.INTAKE_PDF_COEFFICIENTS[1];
    public static double KFF = IntakeConstants.INTAKE_PDF_COEFFICIENTS[2];

    private IntakeMotor intake;

    private MatchLoad load;

    private Telemetry telemetry;

    @Override
    public void init() {

        intake = new IntakeMotor(hardwareMap);

        load = MatchLoad.tuning(MatchLoad.Part.INTAKE).build(hardwareMap);

        telemetry = new MultipleTelemetry(super.telemetry, FtcDashboard.getInstance().getTelemetry());

        telemetry.setMsTransmissionInterval(50);
        telemetry.addLine(load.warning("START"));
        telemetry.update();
    }

    @Override
    public void stop() {

        intake.setVelocity(0);
        intake.update();
        load.stop();
    }

    @Override
    public void start() {
        load.start();
    }

    @Override
    public void loop() {

        long began = System.nanoTime();
        intake.setCoefficients(KP, KD, KFF);
        intake.setVelocity(VELOCITY);
        intake.update();
        load.update();

        telemetry.addData("velocity", intake.getVelocity());
        telemetry.addData("power", intake.getPower());
        telemetry.addData("p", intake.p);
        telemetry.addData("d", intake.d);
        telemetry.addData("ff", intake.ff);
        telemetry.addData("match load", load.describe());
        telemetry.update();

        //what is left of it: on top of the work it made 75-85 ms loops, and the loaded turret coasts further in those
        sleep(Math.max(0, LOOP_TIME - (System.nanoTime() - began) / 1000000));
    }
}
