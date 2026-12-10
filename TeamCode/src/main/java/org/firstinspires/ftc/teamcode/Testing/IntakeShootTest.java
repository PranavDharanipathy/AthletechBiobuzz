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

    public static double INTAKE_POWER = 1;
    public static double FLYWHEEL_POWER = 0;

    private DcMotor flywheel;
    private IntakeMotor intake;

    @Override
    public void init() {

        flywheel = hardwareMap.dcMotor.get(DeviceConstants.flywheelMotorDeviceName);
        intake = new IntakeMotor(hardwareMap);

        flywheel.setDirection(FlywheelConstants.FLYWHEEL_MOTOR_DIRECTION);
    }

    @Override
    public void loop() {

        flywheel.setPower(FLYWHEEL_POWER);
        intake.setPower(INTAKE_POWER);
    }
}
