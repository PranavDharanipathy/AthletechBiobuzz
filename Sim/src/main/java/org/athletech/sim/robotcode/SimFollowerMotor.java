package org.athletech.sim.robotcode;

import org.firstinspires.ftc.teamcode.Systems.Flywheel.FlywheelActuator;
import com.qualcomm.robotcore.hardware.DcMotorEx;

//the second flywheel motor, on the first one's wheel (the wheel's physics already has both motors' torque, from the first one's
//power). Its encoder turns with the wheel, half a tick apart; its direction is taken as set right
public final class SimFollowerMotor implements DcMotorEx {

    private static final double PHASE = 0.5;

    private final SimFlywheelMotor first;
    private Direction direction = Direction.FORWARD;
    private RunMode mode = RunMode.RUN_WITHOUT_ENCODER;
    private double power;

    public SimFollowerMotor(SimFlywheelMotor first) {
        this.first = first;
    }

    @Override
    public double getVelocity() {
        return FlywheelActuator.secondEncoderSign() * first.speed(PHASE);
    }

    @Override
    public int getCurrentPosition() {
        return FlywheelActuator.secondEncoderSign() * (int) first.count(PHASE);
    }

    @Override
    public void setPower(double power) {
        this.power = Math.max(-1, Math.min(1, power));
    }

    @Override
    public double getPower() {
        return power;
    }

    @Override
    public void setDirection(Direction direction) {
        this.direction = direction;
    }

    @Override
    public Direction getDirection() {
        return direction;
    }

    @Override
    public void setMode(RunMode mode) {
        this.mode = mode;
    }

    @Override
    public RunMode getMode() {
        return mode;
    }

    @Override
    public void setZeroPowerBehavior(ZeroPowerBehavior zeroPowerBehavior) {}
}
