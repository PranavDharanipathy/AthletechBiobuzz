package org.firstinspires.ftc.teamcode.Systems.Intake;

import com.qualcomm.robotcore.hardware.HardwareMap;
import com.qualcomm.robotcore.hardware.Servo;

import org.firstinspires.ftc.teamcode.Constants.DeviceConstants;
import org.firstinspires.ftc.teamcode.Constants.IntakeConstants;
import org.firstinspires.ftc.teamcode.Utility.BetterGamepad;
import org.firstinspires.ftc.teamcode.Utility.Hardware.MonitoredServo;
import org.firstinspires.ftc.teamcode.Utility.Subsystem;

public class FIArm extends Subsystem {

    private boolean isSubsystem;

    private Servo servo;

    private FIArm parent;

    private BetterGamepad controller1;

    public FIArm(Servo servo) {

        isSubsystem = false;
        this.servo = servo;
    }

    public FIArm(HardwareMap hardwareMap) {
        this(new MonitoredServo(hardwareMap, DeviceConstants.fiArmServoDeviceName, false));
    }

    public FIArm() {}

    public FIArm asSubsystem() {

        isSubsystem = true;
        return this;
    }

    public enum FIArmState {
        DEPLOY, RETRACT
    }

    public static double position(FIArmState state) {

        double deploy = IntakeConstants.FIARM_DEPLOY;
        if (state == FIArmState.DEPLOY) return deploy;
        return Math.max(0, Math.min(1, deploy + IntakeConstants.FIARM_RAISE_SERVO_DEGREES / IntakeConstants.FIARM_SERVO_RANGE_DEGREES));
    }

    private FIArmState state;

    public void setState(FIArmState state) {

        if (this.state == state) return;

        this.state = state;

        if (isSubsystem) {

            parent.setState(state);
        }
        else {
            servo.setPosition(position(state));
        }
    }

    public FIArmState getState() {
        return state;
    }

    public void provideComponents(FIArm fiArm, BetterGamepad controller1) {

        this.parent = fiArm;

        this.controller1 = controller1;
    }

    @Override
    public void update() {
        setState(controller1.left_bumper() ? FIArmState.DEPLOY : FIArmState.RETRACT);
    }
}
