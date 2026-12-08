package org.athletech.sim.robotcode;

import com.qualcomm.robotcore.hardware.DcMotorEx;

public final class SimFollowerMotor implements DcMotorEx {

    private Direction direction = Direction.FORWARD;
    private RunMode mode = RunMode.RUN_WITHOUT_ENCODER;
    private double power;
    public int powerWrites;

    @Override
    public double getVelocity() {
        return 0;
    }

    @Override
    public int getCurrentPosition() {
        return 0;
    }

    @Override
    public void setPower(double power) {

        this.power = Math.max(-1, Math.min(1, power));
        powerWrites++;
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
