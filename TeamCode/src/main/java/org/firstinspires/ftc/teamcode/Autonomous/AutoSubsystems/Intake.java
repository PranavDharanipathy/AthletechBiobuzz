package org.firstinspires.ftc.teamcode.Autonomous.AutoSubsystems;

import com.pedropathing.ivy.Command;
import com.qualcomm.robotcore.hardware.HardwareMap;

import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Systems.Intake.IntakeMotor;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;

import dev.nextftc.robot.Mechanism;

public final class Intake implements Mechanism {

    public final IntakeMotor motor;
    private double velocity;

    public Intake(HardwareMap hardwareMap) {

        motor = new IntakeMotor(hardwareMap);
    }

    @Override
    public void periodic() {

        motor.setVelocity(velocity);
        motor.update();
    }

    public void setVelocity(double velocity) {
        this.velocity = velocity;
    }

    public Command run() {
        return instant(() -> setVelocity(IntakeConstants.INTAKE_VELOCITY));
    }

    public Command stop() {
        return instant(() -> setVelocity(0));
    }

    public void stopNow() {

        setVelocity(0);
        motor.setVelocity(0);
        motor.update();
    }
}
