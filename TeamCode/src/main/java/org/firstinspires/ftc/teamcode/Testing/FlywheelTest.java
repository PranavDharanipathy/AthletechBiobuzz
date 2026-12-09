package org.firstinspires.ftc.teamcode.Testing;

import com.acmerobotics.dashboard.FtcDashboard;
import com.acmerobotics.dashboard.config.Config;
import com.acmerobotics.dashboard.telemetry.MultipleTelemetry;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;
import com.qualcomm.robotcore.hardware.DcMotorEx;

import org.firstinspires.ftc.robotcore.external.Telemetry;
import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;

@Config
@TeleOp(group = "testing")
public class FlywheelTest extends OpMode {

    public static double LEFT_POWER = 1;
    public static double RIGHT_POWER = 1;

    private DcMotorEx flywheel1;
    private DcMotorEx flywheel2;

    private Telemetry telemetry;

    @Override
    public void init() {

        telemetry = new MultipleTelemetry(super.telemetry, FtcDashboard.getInstance().getTelemetry());

        flywheel1 = hardwareMap.get(DcMotorEx.class, DeviceConstants.flywheelMotorDeviceName);
        flywheel2 = hardwareMap.get(DcMotorEx.class, DeviceConstants.flywheelMotor2DeviceName);

        flywheel1.setDirection(FlywheelConstants.FLYWHEEL_MOTOR_DIRECTION);
        flywheel2.setDirection(FlywheelConstants.FLYWHEEL_MOTOR_2_DIRECTION);
    }

    @Override
    public void loop() {

        flywheel1.setPower(LEFT_POWER);
        flywheel2.setPower(RIGHT_POWER);

        telemetry.addData("Raw velocity", flywheel1.getVelocity());
        telemetry.update();
    }
}
