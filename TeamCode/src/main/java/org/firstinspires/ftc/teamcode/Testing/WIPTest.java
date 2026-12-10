package org.firstinspires.ftc.teamcode.Testing;

import com.acmerobotics.dashboard.config.Config;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;
import com.qualcomm.robotcore.hardware.DcMotor;
import com.qualcomm.robotcore.hardware.DcMotorSimple;
import com.qualcomm.robotcore.hardware.Servo;

import org.firstinspires.ftc.teamcode.Constants.BlockerConstants;
import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.GeneralConstants;
import org.firstinspires.ftc.teamcode.Constants.ShooterConstants;
import org.firstinspires.ftc.teamcode.Systems.Drivetrain.plain.RobotCentricDrive;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.Flywheel;
import org.firstinspires.ftc.teamcode.Systems.Intake.Dropdown;
import org.firstinspires.ftc.teamcode.Systems.Intake.FIArm;
import org.firstinspires.ftc.teamcode.Systems.Intake.IntakeMotor;
import org.firstinspires.ftc.teamcode.Utility.BetterGamepad;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;
import org.firstinspires.ftc.teamcode.Utility.Monitoring.HardwareMonitor;

@Config
@TeleOp(group = "testing")
public class WIPTest extends OpMode {

    public static double FLYWHEEL_VELOCITY = ShooterConstants.FLYWHEEL_VELOCITIES.get(0);
    public static double INTAKE_POWER = 1, REVERSE_INTAKE_POWER = -0.6;

    private RobotCentricDrive drive;
    private Flywheel flywheel;
    private IntakeMotor intake;
    private Servo blocker;
    private Dropdown dropdown;
    private FIArm fiArm;

    private BetterGamepad controller1;

    @Override
    public void init() {

        controller1 = new BetterGamepad(gamepad1);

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

        flywheel = new Flywheel(new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotorDeviceName, false));
        flywheel.initVoltageSensor(hardwareMap);
        flywheel.setVelocityPIDVSCoefficients(FlywheelConstants.FLYWHEEL_PIDVS_COEFFICIENTS);
        flywheel.reset();

        intake = new IntakeMotor(hardwareMap);

        blocker = hardwareMap.servo.get(DeviceConstants.blockerServoDeviceName);
        blocker.setDirection(BlockerConstants.BLOCKER_SERVO_DIRECTION);
        blocker.setPosition(BlockerConstants.BLOCKER_BLOCK_POSITION);

        dropdown = new Dropdown(hardwareMap);
        dropdown.setState(Dropdown.DropdownState.UP);
        fiArm = new FIArm(hardwareMap);
        fiArm.setState(FIArm.FIArmState.RETRACT);
    }

    @Override
    public void loop() {

        HardwareMonitor.get().update();
        controller1.getInformation();

        boolean in = controller1.right_trigger(GeneralConstants.TRIGGER_THRESHOLD);
        boolean out = !in && controller1.right_bumper();
        boolean shoot = controller1.left_trigger(GeneralConstants.TRIGGER_THRESHOLD);
        FIArm.FIArmState armState = FIArm.stateFor(controller1);

        flywheel.setFeeding(shoot);
        flywheel.setVelocity(FLYWHEEL_VELOCITY, false);
        flywheel.update();
        intake.setPower(in ? INTAKE_POWER : out ? REVERSE_INTAKE_POWER : 0);
        blocker.setPosition(shoot ? BlockerConstants.BLOCKER_CLEAR_POSITION : BlockerConstants.BLOCKER_BLOCK_POSITION);
        fiArm.setState(armState);
        dropdown.setState((in || out) && armState != FIArm.FIArmState.DEPLOY ? Dropdown.DropdownState.DOWN : Dropdown.DropdownState.UP);

        drive.update();

        telemetry.addData("Flywheel", "%.0f / %.0f ticks/s, power %.2f", flywheel.getCurrentVelocity(), flywheel.getTargetVelocity(), flywheel.getPower());
        telemetry.addData("Intake", in ? "IN" : out ? "OUT" : "OFF");
        telemetry.addData("Blocker", shoot ? "CLEAR" : "BLOCK");
        telemetry.addData("FIArm / dropdown", "%s / %s", armState, dropdown.getState());
        telemetry.update();
    }
}
