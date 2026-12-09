package org.firstinspires.ftc.teamcode.Testing;

import com.acmerobotics.dashboard.config.Config;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;
import com.qualcomm.robotcore.hardware.DcMotor;

import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;
import org.firstinspires.ftc.teamcode.Systems.Intake.IntakeMotor;

@Config
@TeleOp(group = "testing")
public class IntakeShootTest extends OpMode {

    public static double INTAKE_POWER = 0;
    public static double FLYWHEEL_POWER = 0;

    private DcMotor flywheel, flywheel2;
    private IntakeMotor intake;

    @Override
    public void init() {

        flywheel = hardwareMap.dcMotor.get(DeviceConstants.flywheelMotorDeviceName);
        flywheel2 = hardwareMap.dcMotor.get(DeviceConstants.flywheelMotor2DeviceName);
        intake = new IntakeMotor(hardwareMap);

        flywheel.setDirection(FlywheelConstants.FLYWHEEL_MOTOR_DIRECTION);
        flywheel2.setDirection(FlywheelConstants.FLYWHEEL_MOTOR_2_DIRECTION);
    }

    @Override
    public void loop() {

        flywheel.setPower(FLYWHEEL_POWER);
        flywheel2.setPower(FLYWHEEL_POWER);
        intake.setPower(INTAKE_POWER);
    }
}
