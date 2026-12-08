package org.firstinspires.ftc.teamcode.Tuners;

import com.acmerobotics.dashboard.FtcDashboard;
import com.acmerobotics.dashboard.config.Config;
import com.acmerobotics.dashboard.telemetry.MultipleTelemetry;
import com.qualcomm.robotcore.eventloop.opmode.LinearOpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;
import com.qualcomm.robotcore.hardware.DcMotorEx;
import com.qualcomm.robotcore.hardware.VoltageSensor;

import org.firstinspires.ftc.robotcore.external.Telemetry;
import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Constants.TunedConstants;
import org.firstinspires.ftc.teamcode.Systems.Blocker;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelPIDVSCoefficients;
import org.firstinspires.ftc.teamcode.Systems.Intake.Dropdown;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelIdentifier;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelModelCheck;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelPlant;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelSession;
import org.firstinspires.ftc.teamcode.Tuners.Load.MatchLoad;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.Recording.RobotRecording;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import org.firstinspires.ftc.teamcode.Utility.GeneralVeloMotor;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredServo;
import org.firstinspires.ftc.teamcode.Utility.Monitoring.HardwareMonitor;

@Config
@TeleOp (group = "tuning")
public class FlywheelHumanTuner extends LinearOpMode {

    public static boolean SHOOT = false;

    public static boolean RUN_INTAKE = true;
    public static double INTAKE_VELOCITY = IntakeConstants.INTAKE_VELOCITY;

    public static int LOOP_TIME = (int) Math.round(TunedConstants.LOOP_TIME_MS);

    public enum TUNING_STAGES {

        PIDVS, STABILITY
    }

    public static TUNING_STAGES TUNING_STAGE = TUNING_STAGES.PIDVS;

    public static double KP_FAR = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.kpFar;
    public static double KP_CLOSE = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.kpClose;
    public static double KI_FAR = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.kiFar;
    public static double KI_CLOSE = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.kiClose;
    public static double KD = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.kd;
    public static double KV = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.kv;
    public static double KS = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.ks;
    public static double KS_SIGN_WIDTH = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.ksSignWidth;
    public static double KI_SMASH = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.kISmash;
    public static double I_SWITCH = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.iSwitch;
    public static double P_SWITCH = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.pSwitch;

    public static double D_MIN = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.minD, D_MAX = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.maxD;
    public static double I_MIN = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.minI, I_MAX = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.maxI;
    public static double P_MIN = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.minP, P_MAX = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS.maxP;

    public static double VOLTAGE_SAMPLE_PERIOD = FlywheelConstants.FLYWHEEL_VOLTAGE_SAMPLE_PERIOD;
    public static double VOLTAGE_FILTER_TAU = FlywheelConstants.FLYWHEEL_VOLTAGE_FILTER_TAU;

    public static double VELOCITY;

    private Flywheel flywheel;

    private MatchLoad load;

    private FlywheelSession session;

    private FlywheelPlant plant;

    private FlywheelModelCheck check;

    private final FlywheelIdentifier identifier = new FlywheelIdentifier();

    private Blocker blocker;

    private GeneralVeloMotor intake;

    private Dropdown dropdown;

    private FlywheelPIDVSCoefficients coefficients;

    private VoltageSensor batteryVoltageSensor;

    private double lastShoot = Double.NEGATIVE_INFINITY;

    @Override
    public void runOpMode() {

        Telemetry telemetry = new MultipleTelemetry(this.telemetry, FtcDashboard.getInstance().getTelemetry());

        telemetry.setMsTransmissionInterval(12);

        blocker = new Blocker(new MonitoredServo(hardwareMap, DeviceConstants.blockerServoDeviceName, false));

        intake = new GeneralVeloMotor(hardwareMap, DeviceConstants.intakeMotorDeviceName);
        intake.setDirection(IntakeConstants.INTAKE_MOTOR_DIRECTION);
        intake.setVelocityPDFCoefficients(IntakeConstants.INTAKE_PDF_COEFFICIENTS[0], IntakeConstants.INTAKE_PDF_COEFFICIENTS[1], IntakeConstants.INTAKE_PDF_COEFFICIENTS[2]);
        dropdown = new Dropdown(hardwareMap);

        batteryVoltageSensor = hardwareMap.voltageSensor.iterator().next();

        DcMotorEx flywheelMotor = new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotorDeviceName, false);

        flywheel = new Flywheel(flywheelMotor, new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotor2DeviceName, false));
        flywheel.initVoltageSensor(hardwareMap);

        coefficients = FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS;
        flywheel.setVelocityPIDVSCoefficients(coefficients);

        plant = FlywheelPlant.load(FlywheelSession.LATEST_PLANT);
        check = new FlywheelModelCheck(plant);
        session = new FlywheelSession("FlywheelHumanTuner", "human", this);
        RobotRecording.flywheel(session.recorder, flywheel);
        RobotRecording.veloMotor(session.recorder, "intake_motor", intake);
        RobotRecording.dropdown(session.recorder, dropdown);
        RobotRecording.blocker(session.recorder, blocker, false);
        session.recorder.flag("human", "shoot", "dashboard SHOOT: blocker open", () -> SHOOT);
        session.recorder.flag("human", "run_intake", "dashboard RUN_INTAKE", () -> RUN_INTAKE);
        session.recorder.channel("human", "intake_velocity", "ticks/s", "dashboard INTAKE_VELOCITY", () -> INTAKE_VELOCITY);
        session.recorder.channel("human", "velocity", "ticks/s", "dashboard VELOCITY", () -> VELOCITY);
        session.recorder.channel("human", "kp_far", "", "", () -> KP_FAR);
        session.recorder.channel("human", "kp_close", "", "", () -> KP_CLOSE);
        session.recorder.channel("human", "kd", "", "", () -> KD);
        session.recorder.channel("human", "kv", "", "", () -> KV);
        session.recorder.channel("human", "ks", "", "", () -> KS);
        session.recorder.channel("model", "predicted", "ticks/s", "one loop ahead from the stored model", () -> check.predicted);
        session.recorder.channel("model", "residual", "ticks/s", "measured - predicted", () -> check.residual);
        session.recorder.channel("model", "accel", "ticks/s^2", "what the model says the wheel does now", () -> check.modelAccel);
        telemetry.addData("Model", plant.describe());
        telemetry.update();

        load = MatchLoad.tuning(MatchLoad.Part.FLYWHEEL, MatchLoad.Part.BLOCKER, MatchLoad.Part.INTAKE, MatchLoad.Part.DROPDOWN).build(hardwareMap);

        if (isStopRequested()) return;
        waitForStart();

        flywheel.reset();

        load.start();

        session.mark("phase.start", 0);
        boolean wasShooting = false;

        while (opModeIsActive()) {

            session.beginLoop();
            HardwareMonitor.get().update();
            if (SHOOT != wasShooting) session.mark(SHOOT ? "shoot.open" : "shoot.close", flywheel.getContacts());
            wasShooting = SHOOT;
            coefficients.updateCoefficients(
                    KP_FAR, KP_CLOSE,
                    KI_FAR, KI_CLOSE,
                    KD,
                    KV,
                    KS,
                    KS_SIGN_WIDTH,
                    I_SWITCH,
                    P_SWITCH,
                    KI_SMASH,
                    P_MIN, P_MAX,
                    I_MIN, I_MAX,
                    D_MIN, D_MAX
            );

            telemetry.addData("voltage", batteryVoltageSensor.getVoltage());

            flywheel.setVelocityPIDVSCoefficients(coefficients);
            flywheel.setVoltageFilter(VOLTAGE_SAMPLE_PERIOD, VOLTAGE_FILTER_TAU);

            flywheel.setVelocity(VELOCITY, true);

            blocker.setState(SHOOT ? Blocker.BlockerState.CLEAR : Blocker.BlockerState.BLOCK);
            flywheel.setFeeding(SHOOT);
            double intakeVelocity = RUN_INTAKE ? INTAKE_VELOCITY : 0;
            intake.setVelocity(intakeVelocity);
            intake.update();
            dropdown.setState(intakeVelocity == 0 ? Dropdown.DropdownState.UP : Dropdown.DropdownState.DOWN);
            flywheel.update();
            load.update();
            double now = Clock.seconds(), sent = flywheel.getMotorPower() * flywheel.getFilteredVolts();
            boolean ballPossible = SHOOT || now - lastShoot <= FlywheelConstants.FLYWHEEL_CONTACT_AFTER_CLOSE;
            if (SHOOT) lastShoot = now;
            check.update(now, sent, flywheel.getRawVelocity(), ballPossible);
            identifier.add(now, sent, flywheel.getRawVelocity(), ballPossible);
            telemetry.addData("model vs wheel", "residual %.0f, rms %.1f quiet / %.1f bursts", check.residual, check.quietRms, check.burstRms);
            telemetry.addData("match load", load.describe());
            telemetry.addData("SHOOT (blocker)", SHOOT ? "open" : "shut");
            telemetry.addData("intake target / actual", "%.0f / %.0f", intakeVelocity, intake.getVelocity());
            telemetry.addData("balls seen", flywheel.getContacts());
            telemetry.addData("last ball speed / error", "%.0f / %+.0f", flywheel.lastContactSpeed, flywheel.lastContactError);

            telemetry.addData("filtered voltage", flywheel.getFilteredVolts());
            telemetry.addData("Target Velocity", flywheel.getTargetVelocity());
            telemetry.addData("Current Velocity", flywheel.getCurrentVelocity());
            telemetry.addData("Velocity Estimate", flywheel.getVelocityEstimate());
            telemetry.addData("Raw Velocity", flywheel.getRawVelocity());
            telemetry.addData("Filter Hz", flywheel.getEncoder().getFilterBandwidth());
            telemetry.addData("Error", flywheel.getError());
            telemetry.addData("ki", flywheel.ki);
            telemetry.addData("p", flywheel.getPIDVS()[0]);
            telemetry.addData("i", flywheel.getPIDVS()[1]);
            telemetry.addData("d", flywheel.getPIDVS()[2]);
            telemetry.addData("v", flywheel.getPIDVS()[3]);
            telemetry.addData("s", flywheel.getPIDVS()[4]);

            if (TUNING_STAGE == TUNING_STAGES.STABILITY) {
                telemetry.addData("Is At Velocity And Stable", flywheel.isAtVelocityAndStable(FlywheelConstants.FLYWHEEL_VELOCITY_MARGIN_OF_ERROR, FlywheelConstants.FLYWHEEL_STABILITY_MARGIN_OF_ERROR));
            }

            telemetry.addData("Flywheel motor power", flywheel.getMotorPower());
            telemetry.addData("Is motor enabled", flywheel.getPIDEnabled());
            telemetry.update();

            session.endLoop();
            sleep(LOOP_TIME);
        }
        FlywheelPlant fitted = FlywheelPlant.load(FlywheelSession.LATEST_PLANT);
        boolean fit = identifier.fit(fitted);
        fitted.ballDrop = flywheel.observer.ballDrop;
        fitted.ballInterval = flywheel.ballIntervalSeconds;
        fitted.firstContact = flywheel.firstContactSeconds;
        List<String> lines = new ArrayList<>();
        lines.add("stored model: " + plant.describe());
        lines.add(String.format(Locale.US, "stored model vs the wheel: %.1f ticks/s rms quiet, %.1f in bursts", check.quietRms, check.burstRms));
        lines.add((fit ? "fitted from this session: " + fitted.describe() : "no fit: ") + " (" + identifier.status + ")");
        if (!fit) fitted.source = "not fitted";
        session.save(fitted, lines, null);
        session.close();
        intake.setVelocity(0);
        intake.update();
        blocker.setState(Blocker.BlockerState.BLOCK);
        load.stop();
    }
}
