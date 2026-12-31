package org.firstinspires.ftc.teamcode.Testing;

import com.acmerobotics.dashboard.config.Config;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;
import com.qualcomm.robotcore.hardware.DcMotor;
import com.qualcomm.robotcore.hardware.DcMotorSimple;

import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Constants.GeneralConstants;
import org.firstinspires.ftc.teamcode.Constants.BlockerConstants;
import com.qualcomm.robotcore.hardware.Servo;
import org.firstinspires.ftc.teamcode.Systems.Intake.IntakeMotor;
import org.firstinspires.ftc.teamcode.Systems.Drivetrain.plain.RobotCentricDrive;
import org.firstinspires.ftc.teamcode.Utility.BetterGamepad;

@Config
@TeleOp(group = "testing")
public class DriveIntakeShoot extends OpMode {

    public static double POWER = 0.75;

    private RobotCentricDrive drive;

    private DcMotor flywheel;
    private IntakeMotor intake;
    private Servo blocker;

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

        motors[0].setZeroPowerBehavior(DcMotor.ZeroPowerBehavior.BRAKE);
        motors[1].setZeroPowerBehavior(DcMotor.ZeroPowerBehavior.BRAKE);
        motors[2].setZeroPowerBehavior(DcMotor.ZeroPowerBehavior.BRAKE);
        motors[3].setZeroPowerBehavior(DcMotor.ZeroPowerBehavior.BRAKE);

        motors[1].setDirection(DcMotorSimple.Direction.REVERSE);
        motors[3].setDirection(DcMotorSimple.Direction.REVERSE);

        drive = new RobotCentricDrive(
                motors[0],
                motors[1],
                motors[2],
                motors[3],
                controller1
        );

        flywheel = hardwareMap.dcMotor.get(DeviceConstants.flywheelMotorDeviceName);
        intake = new IntakeMotor(hardwareMap);
        blocker = hardwareMap.servo.get(DeviceConstants.blockerServoDeviceName);
        blocker.setDirection(BlockerConstants.BLOCKER_SERVO_DIRECTION);
        blocker.setPosition(BlockerConstants.BLOCKER_BLOCK_POSITION);

        flywheel.setDirection(FlywheelConstants.FLYWHEEL_MOTOR_DIRECTION);

    }

    @Override
    public void loop() {

        controller1.getInformation();

        flywheel.setPower(POWER);
        intake.setPower(1);
        boolean shoot = controller1.right_trigger(GeneralConstants.TRIGGER_THRESHOLD);
        blocker.setPosition(shoot ? BlockerConstants.BLOCKER_CLEAR_POSITION : BlockerConstants.BLOCKER_BLOCK_POSITION);
        telemetry.addData("Right trigger", "%.2f", gamepad1.right_trigger);
        telemetry.addData("Blocker", "%s, sent %.2f (port %d)", shoot ? "CLEAR" : "BLOCK", blocker.getPosition(), blocker.getPortNumber());
        telemetry.update();

        drive.update();

    }
}
