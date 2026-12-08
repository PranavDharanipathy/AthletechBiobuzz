package org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent;

import com.acmerobotics.dashboard.FtcDashboard;
import com.acmerobotics.dashboard.config.Config;
import com.acmerobotics.dashboard.telemetry.MultipleTelemetry;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;

import org.firstinspires.ftc.robotcore.external.Telemetry;
import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Systems.Blocker;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Intake.Dropdown;
import org.firstinspires.ftc.teamcode.Tuners.FlywheelAgent.FlywheelAgentEngine.Review;
import org.firstinspires.ftc.teamcode.Tuners.Load.MatchLoad;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.GeneralVeloMotor;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredServo;
import org.firstinspires.ftc.teamcode.Utility.Monitoring.HardwareMonitor;
import org.firstinspires.ftc.teamcode.Utility.Recording.RobotRecording;

import java.util.Locale;

@Config
@TeleOp(name = "Flywheel Agent Tuner", group = "tuning")
public class FlywheelAgentTuner extends OpMode {

    public static double SHOT_VELOCITY = ShooterConstants.FLYWHEEL_DEFAULT_SHOOT_VELOCITY;
    public static int BALLS = 3;
    public static boolean READY = false;
    public static Review REVIEW = Review.NONE;
    public static boolean SUBMIT = false;
    public static boolean SKIP_IDENTIFY = false, SKIP_TUNE = false;
    public static int TUNE_ROUNDS = 2;
    public static double INTAKE_VELOCITY = IntakeConstants.INTAKE_VELOCITY;
    public static double BAND = 25;

    private Flywheel flywheel;
    private GeneralVeloMotor intake;
    private Blocker blocker;
    private Dropdown dropdown;
    private MatchLoad load;
    private FlywheelAgentEngine engine;
    private FlywheelSession session;
    private Telemetry telemetry;
    private boolean feeding;
    private String saved = "";

    @Override
    public void init() {

        telemetry = new MultipleTelemetry(super.telemetry, FtcDashboard.getInstance().getTelemetry());
        flywheel = new Flywheel(new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotorDeviceName, false), new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotor2DeviceName, false));
        flywheel.initVoltageSensor(hardwareMap);
        flywheel.setVelocityPIDVSCoefficients(FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS);
        blocker = new Blocker(new MonitoredServo(hardwareMap, DeviceConstants.blockerServoDeviceName, false));
        intake = new GeneralVeloMotor(hardwareMap, DeviceConstants.intakeMotorDeviceName);
        intake.setDirection(IntakeConstants.INTAKE_MOTOR_DIRECTION);
        intake.setVelocityPDFCoefficients(IntakeConstants.INTAKE_PDF_COEFFICIENTS[0], IntakeConstants.INTAKE_PDF_COEFFICIENTS[1], IntakeConstants.INTAKE_PDF_COEFFICIENTS[2]);
        dropdown = new Dropdown(hardwareMap);
        load = MatchLoad.tuning(MatchLoad.Part.FLYWHEEL, MatchLoad.Part.BLOCKER, MatchLoad.Part.INTAKE, MatchLoad.Part.DROPDOWN).build(hardwareMap);
        FlywheelPlant plant = FlywheelPlant.load(FlywheelSession.LATEST_PLANT);
        engine = new FlywheelAgentEngine(flywheel, FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS, plant, open -> feeding = open, SHOT_VELOCITY);
        session = new FlywheelSession("FlywheelAgentTuner", "agent", this);
        RobotRecording.flywheel(session.recorder, flywheel);
        RobotRecording.veloMotor(session.recorder, "intake_motor", intake);
        RobotRecording.dropdown(session.recorder, dropdown);
        session.recorder.channel("agent", "stage", "", "FlywheelAgentEngine.Stage ordinal", () -> engine.stage.ordinal());
        session.recorder.channel("agent", "target", "ticks/s", "shot velocity + offset", engine::target);
        session.recorder.channel("agent", "offset", "ticks/s", "", () -> engine.targetOffset);
        session.recorder.channel("agent", "first_ball_trim", "ticks/s", "", () -> engine.firstBallTrim);
        session.recorder.channel("agent", "trial_cost", "", "", () -> engine.trialCost);
        session.recorder.flag("agent", "feeding", "blocker open + intake on", () -> feeding);
        session.recorder.watch("agent", "status", () -> engine.status);
        session.recorder.watch("agent", "review", () -> engine.lastHumanReview + " / self " + engine.selfReview);
        telemetry.addLine("FLYWHEEL AGENT TUNER. Clear of the flywheel; no balls until it asks.");
        telemetry.addLine("1) identifies the wheel (~12 s, spins up to " + Math.round(1.3 * SHOT_VELOCITY) + ") 2) tunes the PID on steps 3) shooting: load balls, READY, then REVIEW + SUBMIT.");
        telemetry.addData("Model from", plant.describe());
        telemetry.update();
    }

    @Override
    public void start() {

        engine.skipIdentify = SKIP_IDENTIFY;
        engine.skipTune = SKIP_TUNE;
        engine.tuneRounds = TUNE_ROUNDS;
        engine.ballsPerBurst = BALLS;
        engine.band = BAND;
        load.start();
        session.mark("phase.start", 0);
    }

    @Override
    public void loop() {

        session.beginLoop();
        HardwareMonitor.get().update();
        engine.shotVelocity = SHOT_VELOCITY;
        engine.ballsPerBurst = BALLS;
        if (READY) {
            engine.ready();
            READY = false;
            session.mark("ready", engine.bursts + 1);
        }
        if (SUBMIT) {
            SUBMIT = false;
            if (REVIEW != Review.NONE) {
                session.mark("review", REVIEW.ordinal());
                engine.review(REVIEW);
                REVIEW = Review.NONE;
            }
        }
        int before = engine.history.size();
        FlywheelAgentEngine.Stage stage = engine.stage;
        engine.update(Clock.seconds());
        blocker.setState(feeding ? Blocker.BlockerState.CLEAR : Blocker.BlockerState.BLOCK);
        intake.setVelocity(feeding ? INTAKE_VELOCITY : 0);
        intake.update();
        dropdown.setState(feeding ? Dropdown.DropdownState.DOWN : Dropdown.DropdownState.UP);
        load.update();
        if (engine.stage != stage) session.mark("stage." + engine.stage, engine.stage.ordinal());
        if (engine.history.size() != before) saved = session.save(engine.plant, engine.history, result());
        show();
        session.endLoop();
    }

    @Override
    public void stop() {

        engine.review(Review.NONE);
        flywheel.runMotor(Flywheel.RunningMotor.ENABLE);
        flywheel.setVelocity(0, true);
        flywheel.update();
        intake.setVelocity(0);
        intake.update();
        blocker.setState(Blocker.BlockerState.BLOCK);
        load.stop();
        saved = session.save(engine.plant, engine.history, result());
        session.close();
    }

    private String result() {

        StringBuilder b = new StringBuilder();
        b.append(String.format(Locale.US, "kp_far=%.6g%nkp_close=%.6g%nkd=%.6g%nmax_p=%.6g%nkv=%.6g%nks=%.6g%n", engine.gains.kpFar, engine.gains.kpClose, engine.gains.kd, engine.gains.maxP, engine.gains.kv, engine.gains.ks));
        b.append(String.format(Locale.US, "pre_kick=%.6g%nburst_feed=%.6g%nburst_lift=%.6g%nfirst_ball_trim=%.6g%ntarget_offset=%.6g%nshot_velocity=%.6g%n", engine.preKickVolts, engine.burstFeedShare, engine.burstLiftShare, engine.firstBallTrim, engine.targetOffset, engine.shotVelocity));
        b.append(String.format(Locale.US, "accel_per_volt=%.6g%ncoast_volts=%.6g%nobserver_lag=%.6g%nbursts=%d%nstage=%s%n", engine.plant.accelPerVolt, engine.plant.coastVolts, engine.plant.lag, engine.bursts, engine.stage));
        return b.toString();
    }

    private void show() {

        telemetry.addData("Stage", engine.stage);
        telemetry.addLine(engine.status);
        telemetry.addData("Wheel", "%.0f (ball would get %.0f) -> %.0f", flywheel.getCurrentVelocity(), flywheel.getBallSpeed(), flywheel.getTargetVelocity());
        if (engine.balls > 0) telemetry.addData("Last burst errors", engine.errorsText());
        telemetry.addData("Self-review", engine.selfReview);
        telemetry.addData("Model", engine.plant.describe());
        telemetry.addData("Gains", engine.gainsText());
        int n = engine.history.size();
        for (int k = Math.max(0, n - 6); k < n; k++) telemetry.addLine(engine.history.get(k));
        telemetry.addData("Match load", load.describe());
        telemetry.addData("Files", saved);
        telemetry.update();
    }
}
