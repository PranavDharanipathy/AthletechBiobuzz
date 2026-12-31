package org.firstinspires.ftc.teamcode.Testing;

import com.acmerobotics.dashboard.config.Config;
import com.pedropathing.follower.Follower;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;
import com.qualcomm.robotcore.hardware.DcMotor;
import com.qualcomm.robotcore.hardware.DcMotorSimple;
import com.qualcomm.robotcore.hardware.Servo;

import org.firstinspires.ftc.teamcode.Constants.BlockerConstants;
import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.DrivetrainConstants;
import org.firstinspires.ftc.teamcode.Constants.FieldConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.GeneralConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Systems.Alliance.Alliance;
import org.firstinspires.ftc.teamcode.Systems.Alliance.AllianceState;
import org.firstinspires.ftc.teamcode.Systems.Drivetrain.plain.RobotCentricDrive;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Intake.Dropdown;
import org.firstinspires.ftc.teamcode.Systems.Intake.FIArm;
import org.firstinspires.ftc.teamcode.Systems.Intake.IntakeMotor;
import org.firstinspires.ftc.teamcode.Systems.Shooter;
import org.firstinspires.ftc.teamcode.Systems.Turret.TurretBase;
import org.firstinspires.ftc.teamcode.Utility.AutoHandoff;
import org.firstinspires.ftc.teamcode.Utility.BetterGamepad;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;
import org.firstinspires.ftc.teamcode.Utility.Monitoring.HardwareMonitor;
import org.firstinspires.ftc.teamcode.Utility.Recording.Recorder;
import org.firstinspires.ftc.teamcode.Utility.Recording.RobotRecording;

@Config
@TeleOp(group = "testing")
public class WIPTest extends OpMode {

    //the table's slowest (its dip, ~42 in); the first entry is now the 33 in end
    public static double FLYWHEEL_VELOCITY = java.util.Collections.min(ShooterConstants.FLYWHEEL_VELOCITIES);
    public static double AIM_TRIM_STEP = 0.5;
    private int aimMarks;
    public static Alliance ALLIANCE = Alliance.RED;

    private RobotCentricDrive drive;
    private Follower follower;
    private Flywheel flywheel;
    private TurretBase turret;
    private final Shooter shooter = new Shooter();
    private IntakeMotor intake;
    private Servo blocker;
    private Dropdown dropdown;
    private FIArm fiArm;
    private Recorder recorder;
    private boolean shooting;

    private BetterGamepad controller1, controller2;

    private double lastLoop = Double.NaN;

    @Override
    public void init() {

        controller1 = new BetterGamepad(gamepad1);
        controller2 = new BetterGamepad(gamepad2);

        DcMotor[] motors = {
                hardwareMap.dcMotor.get(DeviceConstants.leftFrontMotorDeviceName),
                hardwareMap.dcMotor.get(DeviceConstants.rightFrontMotorDeviceName),
                hardwareMap.dcMotor.get(DeviceConstants.leftBackMotorDeviceName),
                hardwareMap.dcMotor.get(DeviceConstants.rightBackMotorDeviceName)
        };

        for (DcMotor motor : motors) motor.setZeroPowerBehavior(DcMotor.ZeroPowerBehavior.BRAKE);
        motors[1].setDirection(DcMotorSimple.Direction.REVERSE);
        motors[3].setDirection(DcMotorSimple.Direction.REVERSE);

        drive = new RobotCentricDrive(
                motors[0],
                motors[1],
                motors[2],
                motors[3],
                controller1
        );

        //pose for the turret's aim: from an auto if one just ran, else START_POSE and the turret holds home until relocalized
        follower = DrivetrainConstants.createFollower(hardwareMap);
        boolean fromAuto = AutoHandoff.take();
        org.firstinspires.ftc.teamcode.Utility.PoseGuard.set(follower, fromAuto ? AutoHandoff.pose() : FieldConstants.START_POSE);

        flywheel = new Flywheel(new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotorDeviceName, false), new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotor2DeviceName, false));
        flywheel.initVoltageSensor(hardwareMap);
        flywheel.setVelocityPIDVSCoefficients(FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS);

        turret = new TurretBase(hardwareMap);
        if (AutoHandoff.turretFresh()) AutoHandoff.lastResult += "; turret " + turret.continueFrom(AutoHandoff.state);
        shooter.provideComponents(flywheel, turret, follower, controller1, controller2);
        org.firstinspires.ftc.teamcode.Utility.HubRecovery.start(hardwareMap);
        lastLoop = Double.NaN;

        intake = new IntakeMotor(hardwareMap);

        blocker = hardwareMap.servo.get(DeviceConstants.blockerServoDeviceName);
        blocker.setDirection(BlockerConstants.BLOCKER_SERVO_DIRECTION);
        blocker.setPosition(BlockerConstants.BLOCKER_BLOCK_POSITION);

        dropdown = new Dropdown(hardwareMap);
        dropdown.setState(Dropdown.stateFor(false));
        fiArm = new FIArm(hardwareMap);
        fiArm.setState(FIArm.FIArmState.RETRACT);

        recorder = RobotRecording.open(getClass().getSimpleName());
        RobotRecording.context(recorder, getClass().getSimpleName(), ALLIANCE.toString(), hardwareMap);
        RobotRecording.loop(recorder);
        RobotRecording.gamepad(recorder, "gamepad1", controller1);
        RobotRecording.gamepad(recorder, "gamepad2", controller2);
        RobotRecording.pose(recorder, follower);
        RobotRecording.turret(recorder, turret);
        RobotRecording.flywheel(recorder, flywheel);
        RobotRecording.shooter(recorder, shooter);
        RobotRecording.intakeMotor(recorder, intake);
        RobotRecording.fiArm(recorder, fiArm);
        RobotRecording.dropdown(recorder, dropdown);
        recorder.flag("blocker", "clear", "open: balls go to the flywheel", () -> shooting);

        telemetry.addData("Start", AutoHandoff.lastResult);
        telemetry.addData("Turret encoder", turret.encoderStatus());
        telemetry.update();
    }

    @Override
    public void start() {
        shooter.start(new AllianceState(ALLIANCE));
    }

    @Override
    public void loop() {

        HardwareMonitor.get().update();
        double now = org.firstinspires.ftc.teamcode.Utility.Clock.seconds();
        if (lastLoop > 0) org.firstinspires.ftc.teamcode.Utility.HubRecovery.watch(flywheel.getRawVelocity(), 1000 * (now - lastLoop));
        lastLoop = now;
        controller1.getInformation();
        controller2.getInformation();

        boolean in = controller1.left_trigger(GeneralConstants.TRIGGER_THRESHOLD);
        boolean out = !in && controller1.right_bumper();
        shooting = controller1.right_trigger(GeneralConstants.TRIGGER_THRESHOLD);
        FIArm.FIArmState armState = FIArm.stateFor(controller1);

        follower.update();
        flywheel.setFeeding(shooting);
        shooter.manualFlywheelVelocity = FLYWHEEL_VELOCITY;
        //aim marks: gamepad 2 X / B trim the aim 0.5 deg left / right until it's dead on the goal, A records "on target here"
        if (controller2.xHasJustBeenPressed) shooter.aimTrimDegrees += AIM_TRIM_STEP;
        if (controller2.bHasJustBeenPressed) shooter.aimTrimDegrees -= AIM_TRIM_STEP;
        if (controller2.aHasJustBeenPressed) {
            aimMarks++;
            Recorder.note("aim", "on target", shooter.aimTrimDegrees);
            controller2.rumble(GeneralConstants.NORMAL_CONTROLLER_RUMBLE_TIME);
        }
        //aims the turret, gamepad 1 main button relocalizes, Y locks the turret home; runs the flywheel at FLYWHEEL_VELOCITY
        shooter.update();
        //speed-controlled like the match: the shooting feed (860) as open-loop power was 0.37, which can stall on balls
        intake.setVelocity(in ? (shooting ? IntakeConstants.SHOOT_INTAKE_VELOCITY : IntakeConstants.INTAKE_VELOCITY) : out ? IntakeConstants.REVERSE_INTAKE_VELOCITY : 0);
        intake.update();
        blocker.setPosition(shooting ? BlockerConstants.BLOCKER_CLEAR_POSITION : BlockerConstants.BLOCKER_BLOCK_POSITION);
        fiArm.setState(armState);
        dropdown.setState(Dropdown.stateFor(armState == FIArm.FIArmState.DEPLOY));

        drive.update();
        recorder.sample();

        telemetry.addData("Flywheel", "%.0f / %.0f ticks/s, power %.2f", flywheel.getCurrentVelocity(), flywheel.getTargetVelocity(), flywheel.getPower());
        if (!flywheel.getWheelFault().isEmpty()) telemetry.addData("Flywheel fault", flywheel.getWheelFault());
        if (!flywheel.getPowerLine().isEmpty()) telemetry.addLine("!! " + flywheel.getPowerLine());
        if (flywheel.isEncoderDead()) telemetry.addData("Flywheel", "NO ENCODER READING (cable / battery): feedforward only");
        telemetry.addData("Aim trim", "%+.1f deg, %d marks (gamepad 2 X left / B right, A = on target)", shooter.aimTrimDegrees, aimMarks);
        telemetry.addData("Turret", !turret.driverLine().isEmpty() ? turret.driverLine() : shooter.isTurretLocked() ? "LOCKED home (Y)" : !shooter.isPoseKnown() ? "HOLDING HOME: relocalize (gamepad 1 main button)" : "aiming");
        telemetry.addData("Turret deg", "%.1f -> %.1f", turret.getPosition() / ShooterConstants.TURRET_TICKS_PER_DEGREE, turret.getTargetPosition() / ShooterConstants.TURRET_TICKS_PER_DEGREE);
        telemetry.addData("Pose", "%.1f, %.1f, %.0f deg (relocalized %dx)", follower.pose().x(), follower.pose().y(), Math.toDegrees(follower.pose().heading()), shooter.getRelocalizations());
        telemetry.addData("Intake", in ? "IN" : out ? "OUT" : "OFF");
        if (!intake.driverLine().isEmpty()) telemetry.addLine("!! " + intake.driverLine());
        telemetry.addData("Blocker", shooting ? "CLEAR" : "BLOCK");
        telemetry.addData("FIArm / dropdown", "%s / %s", armState, dropdown.getState());
        telemetry.update();
    }

    @Override
    public void stop() {

        turret.setVolts(0, 0);
        if (recorder != null) {
            recorder.sample();
            recorder.close();
            recorder = null;
        }
    }
}
