package org.firstinspires.ftc.teamcode.Systems.Intake;

import com.qualcomm.robotcore.hardware.DcMotor;
import com.qualcomm.robotcore.hardware.DcMotorEx;
import com.qualcomm.robotcore.hardware.HardwareMap;

import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Utility.Clock;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotor;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredDcMotorEx;
import org.firstinspires.ftc.teamcode.Utility.MathUtil;

public class IntakeMotor {

    private final DcMotorEx left, right;

    public double kp, kd, kff;
    public double p, d, ff;
    private double target, velocity, power, error, prevError, lastTime = Double.NaN;
    private boolean closedLoop = true;
    private final IntakeEncoderCheck encoderCheck = new IntakeEncoderCheck(IntakeConstants.INTAKE_DEAD_ENCODER_POWER, IntakeConstants.INTAKE_DEAD_ENCODER_SECONDS);
    private final IntakePowerCheck powerCheck = new IntakePowerCheck();

    public IntakeMotor(DcMotorEx left, DcMotorEx right) {

        this.left = left;
        this.right = right;

        left.setDirection(IntakeConstants.LEFT_INTAKE_MOTOR_DIRECTION);
        right.setDirection(IntakeConstants.RIGHT_INTAKE_MOTOR_DIRECTION);
        left.setMode(DcMotor.RunMode.RUN_WITHOUT_ENCODER);
        right.setMode(DcMotor.RunMode.RUN_WITHOUT_ENCODER);

        setCoefficients(IntakeConstants.INTAKE_PDF_COEFFICIENTS[0], IntakeConstants.INTAKE_PDF_COEFFICIENTS[1], IntakeConstants.INTAKE_PDF_COEFFICIENTS[2]);
    }

    public IntakeMotor(HardwareMap hardwareMap) {
        this(new MonitoredDcMotorEx(hardwareMap, DeviceConstants.leftIntakeMotorDeviceName, false), new MonitoredDcMotorEx(hardwareMap, DeviceConstants.rightIntakeMotorDeviceName, false));
    }

    public void setCoefficients(double kp, double kd, double kff) {

        this.kp = kp;
        this.kd = kd;
        this.kff = kff;
    }

    public void setVelocity(double velocity) {

        closedLoop = true;
        target = velocity;
    }

    public void setPower(double power) {

        closedLoop = false;
        target = 0;
        write(power);
    }

    public void update() {

        double now = Clock.seconds();
        velocity = left.getVelocity();
        if (left instanceof MonitoredDcMotor && right instanceof MonitoredDcMotor) {
            MonitoredDcMotor l = (MonitoredDcMotor) left, r = (MonitoredDcMotor) right;
            powerCheck.update(now, power, l.getObservedCurrentAmps(), l.getObservedCurrentNs() / 1e9, r.getObservedCurrentAmps(), r.getObservedCurrentNs() / 1e9);
        }
        double dt = MathUtil.isFinite(lastTime) ? now - lastTime : 0;
        lastTime = now;
        if (!closedLoop) return;
        if (target == 0) {
            p = d = ff = 0;
            error = prevError = 0;
            write(0);
            return;
        }
        if (encoderCheck.update(now, power, velocity)) {
            //no counts while pushed: speed loop would sit at full power, so feedforward only
            p = d = 0;
            ff = kff * target;
            write(ff);
            return;
        }
        prevError = error;
        error = target - velocity;
        p = kp * error;
        d = dt > 0 ? kd * (error - prevError) / dt : 0;
        ff = kff * target;
        write(p + d + ff);
    }

    private void write(double power) {

        this.power = MathUtil.isFinite(power) ? MathUtil.clamp(power, -1, 1) : 0;
        left.setPower(this.power);
        right.setPower(this.power);
    }

    public double getVelocity() {
        return velocity;
    }

    public double getTargetVelocity() {
        return target;
    }

    public boolean isEncoderDead() {
        return encoderCheck.isDead();
    }

    public double getPower() {
        return power;
    }

    //"" when both motors pull
    public String driverLine() {
        return powerCheck.line();
    }

    public DcMotorEx getEncoderMotor() {
        return left;
    }
}
