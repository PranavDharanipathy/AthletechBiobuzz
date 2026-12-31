package org.firstinspires.ftc.teamcode.TeleOp;

import com.pedropathing.follower.Follower;
import com.pedropathing.math.Pose;
import com.qualcomm.hardware.lynx.LynxModule;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.hardware.DcMotor;
import com.qualcomm.robotcore.hardware.DcMotorSimple;

import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.DrivetrainConstants;
import org.firstinspires.ftc.teamcode.Constants.FieldConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.GeneralConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Field.Garden;
import org.firstinspires.ftc.teamcode.Systems.Alliance.Alliance;
import org.firstinspires.ftc.teamcode.Systems.Alliance.AllianceState;
import org.firstinspires.ftc.teamcode.Systems.Blocker;
import org.firstinspires.ftc.teamcode.Systems.Drivetrain.Drivetrain;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Intake.Dropdown;
import org.firstinspires.ftc.teamcode.Systems.Intake.FIArm;
import org.firstinspires.ftc.teamcode.Systems.Shooter;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretBase;
import org.firstinspires.ftc.teamcode.Utility.BetterGamepad;
import org.firstinspires.ftc.teamcode.Systems.Intake.Intake;
import org.firstinspires.ftc.teamcode.Systems.Intake.IntakeMotor;
import org.firstinspires.ftc.teamcode.Constants.TurretConstants;
import org.firstinspires.ftc.teamcode.Utility.AutoHandoff;
import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;
import org.firstinspires.ftc.teamcode.Utility.Recording.RobotRecording;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotor;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredServo;
import org.firstinspires.ftc.teamcode.Utility.Monitoring.HardwareMonitor;
import org.firstinspires.ftc.teamcode.Utility.TickRateChecker;
import org.firstinspires.ftc.teamcode.Utility.HubReads;
import org.firstinspires.ftc.teamcode.Utility.HubRecovery;
import org.firstinspires.ftc.teamcode.Utility.SoftPoseLocalizer;
import org.firstinspires.ftc.teamcode.Utility.Clock;

import java.util.List;
import java.util.Locale;

public abstract class TeleOpBaseOpMode extends OpMode {

    public AllianceState alliance;

    public BetterGamepad controller1;
    public BetterGamepad controller2;

    public Follower follower;

    public DcMotor left_front, right_front, left_back, right_back;

    public IntakeMotor intake;

    public Blocker blocker;

    public FIArm fiArm;

    public Dropdown dropdown;

    public TurretBase turret;

    public Flywheel flywheel;

    private List<LynxModule> robotHubs;

    public boolean fromAuto;

    protected Recorder recorder;

    protected final TickRateChecker tickRate = new TickRateChecker();

    @Override
    public void stop() {

        if (recorder != null) {
            recorder.sample();
            recorder.close();
        }
    }

    public void addDriverTelemetry(final Shooter shooter) {

        telemetry.setAutoClear(false);
        telemetry.addData("Pose", () -> {

            Pose pose = follower.pose();
            return String.format(Locale.US, "x %.1f  y %.1f  heading %.0f deg", pose.x(), pose.y(), Math.toDegrees(pose.heading()));
        });
        telemetry.addData("Position", () -> SoftPoseLocalizer.problem() != null ? SoftPoseLocalizer.problem() : shooter.isPoseKnown() ? "ok (gamepad 1 A flat against a wall fixes it)" : "UNKNOWN: relocalize before shooting");
        telemetry.addData("SHOT", () -> !shooter.isPoseKnown() ? "position unknown" : shooter.shotProblem().isEmpty() ? String.format(Locale.US, "ok, %.0f in", shooter.shotDistance) : shooter.shotProblem());
        telemetry.addData("Auto aim", () -> shooter.isAutoAimOn() ? "on" : "OFF (gamepad 2 right bumper turns it on)");
        telemetry.addData("Start", () -> AutoHandoff.lastResult);
        telemetry.addData("Log", () -> recorder != null ? recorder.status() : "off");
        telemetry.addData("Turret", () -> !TurretConstants.TURRET_ENABLED ? "DISABLED (TurretConstants.TURRET_ENABLED)" : turret.isEncoderFrozen() ? turret.driverLine() : shooter.isTurretLocked() ? "LOCKED at 0 (gamepad 1 Y to aim again)" : !shooter.isPoseKnown() ? "HOLDING HOME: pose unknown (no auto). Relocalize (gamepad 1 PS) to aim" : "aiming (gamepad 1 Y locks it at 0)");
        telemetry.addData("Turret encoder", turret::encoderStatus);
        telemetry.addData("Turret servos", () -> turret.driverLine().isEmpty() ? "ok" : turret.driverLine());
        telemetry.addData("Flywheel encoder", () -> flywheel != null && !flywheel.getWheelFault().isEmpty() ? flywheel.getWheelFault() : flywheel != null && flywheel.isOverspeed() ? "OVERSPEED, power cut" : flywheel != null && flywheel.isEncoderDead() ? "NO READING (cable / battery): running feedforward only, speed not checked" : flywheel != null && !flywheel.getSpeedReader().driverLine().isEmpty() ? flywheel.getSpeedReader().driverLine() : "ok");
        telemetry.addData("Flywheel motors", () -> flywheel == null || flywheel.getPowerLine().isEmpty() ? "ok" : flywheel.getPowerLine());
        telemetry.addData("Intake encoder", () -> intake != null && intake.isEncoderDead() ? "NO COUNTS (leftintake cable): running feedforward only" : intake != null && !intake.driverLine().isEmpty() ? intake.driverLine() : "ok");
        telemetry.addData("Relocalize (gamepad 1 PS/guide)", () -> (controller1.curr_main_button ? "button DOWN" : "button up") + ", done " + shooter.getRelocalizations() + "x, to the " + Garden.forAlliance(alliance.getAlliance()) + " GARDEN corner");
    }

    @Override
    public void init_loop() {

        clearCaches();
        if (turret != null) turret.readSensors();
    }

    private void clearCaches() {

        if (robotHubs == null) return;
        for (LynxModule hub : robotHubs) HubReads.clear(hub);
    }

    public void addLoopTimeTelemetry() {
        telemetry.addData("Loop", tickRate::describe);
    }

    public void setUpLynxModule() {

        robotHubs = hardwareMap.getAll(LynxModule.class);

        for (LynxModule hub : robotHubs) {
            hub.setBulkCachingMode(GeneralConstants.BULK_CACHING_MODE);
        }
    }

    private double lastLoop = Double.NaN;

    public void clearCacheOfLynxModule() {

        if (robotHubs != null) for (LynxModule hub : robotHubs) HubReads.refresh(hub);
        tickRate.tick();

        HardwareMonitor.get().update();
        double now = Clock.seconds();
        if (flywheel != null && lastLoop == lastLoop) HubRecovery.watch(flywheel.getRawVelocity(), 1000 * (now - lastLoop));
        lastLoop = now;
        if (recorder != null) recorder.sample();
    }

    public void initializeComponents(Alliance alliance) {

        this.alliance = new AllianceState(alliance);

        left_front = new MonitoredDcMotor(hardwareMap, DeviceConstants.leftFrontMotorDeviceName, false);
        right_front = new MonitoredDcMotor(hardwareMap, DeviceConstants.rightFrontMotorDeviceName, false);
        left_back = new MonitoredDcMotor(hardwareMap, DeviceConstants.leftBackMotorDeviceName, false);
        right_back = new MonitoredDcMotor(hardwareMap, DeviceConstants.rightBackMotorDeviceName, false);

        follower = DrivetrainConstants.createFollower(hardwareMap);

        intake = new IntakeMotor(hardwareMap);

        blocker = new Blocker(new MonitoredServo(hardwareMap, DeviceConstants.blockerServoDeviceName, false));

        fiArm = new FIArm(hardwareMap);
        dropdown = new Dropdown(hardwareMap);

        flywheel = new Flywheel(new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotorDeviceName, false), new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotor2DeviceName, false));

        fromAuto = AutoHandoff.take();
        turret = new TurretBase(hardwareMap);
        if (AutoHandoff.turretFresh()) AutoHandoff.lastResult += "; turret " + turret.continueFrom(AutoHandoff.state);

        controller1 = new BetterGamepad(gamepad1);
        controller2 = new BetterGamepad(gamepad2);

        recorder = RobotRecording.open(getClass().getSimpleName());
        RobotRecording.context(recorder, getClass().getSimpleName(), alliance.toString(), hardwareMap);
        RobotRecording.loop(recorder);
        RobotRecording.gamepad(recorder, "gamepad1", controller1);
        RobotRecording.gamepad(recorder, "gamepad2", controller2);
        RobotRecording.pose(recorder, follower);
        RobotRecording.turret(recorder, turret);
        RobotRecording.flywheel(recorder, flywheel);
        RobotRecording.intakeMotor(recorder, intake); //read by: each OpMode's loop (Intake.update, MatchLoad, intake.update)
        RobotRecording.fiArm(recorder, fiArm);
        RobotRecording.dropdown(recorder, dropdown);
    }

    protected void record(Shooter shooter, Blocker blocker, Intake intake, Drivetrain drivetrain) {

        RobotRecording.shooter(recorder, shooter);
        RobotRecording.blocker(recorder, blocker != null ? blocker : this.blocker, blocker != null);
        RobotRecording.intake(recorder, intake);
        RobotRecording.drivetrain(recorder, drivetrain);
    }

    public Drivetrain createDrivetrain() {
        return new Drivetrain(left_front, right_front, left_back, right_back, follower, controller1, flywheel.getVoltageSensor());
    }

    public void applyComponentTraits() {

        left_front.setZeroPowerBehavior(DcMotor.ZeroPowerBehavior.BRAKE);
        right_front.setZeroPowerBehavior(DcMotor.ZeroPowerBehavior.BRAKE);
        left_back.setZeroPowerBehavior(DcMotor.ZeroPowerBehavior.BRAKE);
        right_back.setZeroPowerBehavior(DcMotor.ZeroPowerBehavior.BRAKE);

        right_front.setDirection(DcMotorSimple.Direction.REVERSE);
        right_back.setDirection(DcMotorSimple.Direction.REVERSE);

        org.firstinspires.ftc.teamcode.Utility.PoseGuard.set(follower, fromAuto ? AutoHandoff.pose() : FieldConstants.START_POSE);


        HubRecovery.start(hardwareMap);
        flywheel.initVoltageSensor(hardwareMap);
        flywheel.setVelocityPIDVSCoefficients(FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS);
    }

}
