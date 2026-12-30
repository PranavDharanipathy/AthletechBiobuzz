package org.firstinspires.ftc.teamcode.Testing;

import com.acmerobotics.dashboard.config.Config;
import com.qualcomm.robotcore.eventloop.opmode.OpMode;
import com.qualcomm.robotcore.eventloop.opmode.TeleOp;
import com.qualcomm.robotcore.hardware.DcMotorEx;

import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelActuator;
import org.firstinspires.ftc.teamcode.Systems.Intake.IntakeMotor;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;

@Config
@TeleOp(group = "testing")
public class IntakeShootTest extends OpMode {

    public static double INTAKE_POWER = 1;
    public static double FLYWHEEL_POWER = 0;

    //two motors geared up 2x: the same power spins the wheel about twice as fast as before
    private static final double MAX_FLYWHEEL_POWER = 0.3;

    private FlywheelActuator flywheel;
    private IntakeMotor intake;

    @Override
    public void init() {

        DcMotorEx first = new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotorDeviceName, false);
        DcMotorEx second = new MonitoredDcMotorEx(hardwareMap, DeviceConstants.flywheelMotor2DeviceName, false);
        flywheel = new FlywheelActuator(first, second);
        intake = new IntakeMotor(hardwareMap);
    }

    @Override
    public void loop() {

        flywheel.setPower(MathUtil.clamp(FLYWHEEL_POWER, -MAX_FLYWHEEL_POWER, MAX_FLYWHEEL_POWER));
        intake.setPower(INTAKE_POWER);
    }
}
