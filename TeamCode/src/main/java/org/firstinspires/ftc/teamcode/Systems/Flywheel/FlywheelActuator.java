package org.firstinspires.ftc.teamcode.Systems.Flywheel;

import com.qualcomm.robotcore.hardware.DcMotor;
import com.qualcomm.robotcore.hardware.DcMotorEx;

import org.firstinspires.ftc.teamcode.Constants.FlywheelConstants;

//both motors on the one wheel
public final class FlywheelActuator {

    private final DcMotorEx motor, motor2;
    private double power;

    public FlywheelActuator(DcMotorEx motor, DcMotorEx motor2) {

        if (motor == null || motor2 == null) throw new IllegalArgumentException("the flywheel needs both motors (shooter and shooter2)");
        if (motor == motor2) throw new IllegalArgumentException("shooter and shooter2 must be two different motors");
        this.motor = motor;
        this.motor2 = motor2;
        motor.setDirection(FlywheelConstants.FLYWHEEL_MOTOR_DIRECTION);
        motor2.setDirection(FlywheelConstants.FLYWHEEL_MOTOR_2_DIRECTION);
        motor.setZeroPowerBehavior(DcMotor.ZeroPowerBehavior.FLOAT);
        motor2.setZeroPowerBehavior(DcMotor.ZeroPowerBehavior.FLOAT);
        motor.setMode(DcMotor.RunMode.RUN_WITHOUT_ENCODER);
        motor2.setMode(DcMotor.RunMode.RUN_WITHOUT_ENCODER);
    }

    //shooter2's encoder as the wheel sees it, whatever the motor directions are set to
    public static int secondEncoderSign() {
        return (FlywheelConstants.FLYWHEEL_MOTOR_DIRECTION == FlywheelConstants.FLYWHEEL_MOTOR_2_DIRECTION) == FlywheelConstants.FLYWHEEL_ENCODERS_MIRRORED ? -1 : 1;
    }

    public void setPower(double power) {
        setPowers(power, power);
    }

    public void setPowers(double power1, double power2) {

        motor.setPower(power1);
        motor2.setPower(power2);
        power = (power1 + power2) / 2;
    }

    //last commanded, mean of the two
    public double getPower() {
        return power;
    }

    public DcMotorEx getEncoderMotor() {
        return motor;
    }

    public DcMotorEx getSecondMotor() {
        return motor2;
    }
}
